package cosmetics

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/jmoiron/sqlx"
)

// Titles (operator, 2026-12-10). A member has a username, a role, a rank, a
// community and a TITLE: one line under the name, picked from the titles they
// hold. Titles are a catalogue the operator defines. Most are earned from
// achievements (the reward's "title" payout), some are sold in the store, and
// an admin can grant one. Each has its own colour from the store's rarity
// ladder, and wearing one is optional.
//
// This replaced the custom title: the right to type your own words, reviewed
// by staff in a queue. Nobody held one when it went (2026-12-10), and the old
// table (cosmetic_titles) is left in place because migrations are append-only.

// titleMax bounds a title's text. Short enough to sit under a username without
// becoming the page.
const titleMax = 48

// titleRarities is the colour ladder, the store's.
var titleRarities = []string{"common", "rare", "legendary", "mythic"}

func validRarity(r string) bool {
	for _, x := range titleRarities {
		if x == r {
			return true
		}
	}
	return false
}

var titleSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)

// TitleDef is one catalogue title.
type TitleDef struct {
	Slug        string `db:"slug"`
	Text        string `db:"text"`
	Rarity      string `db:"rarity"`
	Description string `db:"description"`
	Active      bool   `db:"active"`
	Ordinal     int    `db:"ordinal"`
}

// HeldTitle is one title in a member's collection.
type HeldTitle struct {
	Slug      string    `db:"slug"`
	Source    string    `db:"source"`
	GrantedAt time.Time `db:"granted_at"`
}

// errUnknownTitle is a grant naming a title that does not exist or is
// retired.
var errUnknownTitle = errors.New("cosmetics: no such active title")

// cleanTitleDef validates an admin's title, returning it normalised, or a
// sentence saying what is wrong.
func cleanTitleDef(d TitleDef) (TitleDef, string) {
	d.Slug = strings.TrimSpace(strings.ToLower(d.Slug))
	if !titleSlugRe.MatchString(d.Slug) {
		return d, "the slug must be lower-case letters, digits and dashes, up to 40"
	}
	text, ok := cleanTitle(d.Text)
	if !ok {
		return d, fmt.Sprintf("the title must be readable text, up to %d characters", titleMax)
	}
	d.Text = text
	if !validRarity(d.Rarity) {
		return d, "pick a rarity: common, rare, legendary or mythic"
	}
	d.Description = strings.TrimSpace(d.Description)
	return d, ""
}

// TitleStore is the titles half of the store.
type TitleStore interface {
	// ListTitles is the catalogue in display order; retired ones only when
	// asked (the admin page).
	ListTitles(ctx context.Context, includeRetired bool) ([]TitleDef, error)
	// SaveTitle creates or updates one, by slug.
	SaveTitle(ctx context.Context, d TitleDef) error
	// GrantTitle adds an active title to a member's collection; false when
	// they already hold it, errUnknownTitle when there is no such active
	// title.
	GrantTitle(ctx context.Context, userID int64, slug, source string) (bool, error)
	// HeldTitles is a member's collection, by slug.
	HeldTitles(ctx context.Context, userID int64) (map[string]HeldTitle, error)
	// WearTitle puts one on, or takes it off when slug is empty. False when
	// the member does not hold that active title.
	WearTitle(ctx context.Context, userID int64, slug string) (bool, error)
	// WornTitle is the slug a member wears, "" for none.
	WornTitle(ctx context.Context, userID int64) (string, error)
	// WornTitles is the renderer's query: user_id -> the active title worn.
	WornTitles(ctx context.Context) (map[int64]TitleDef, error)
}

var _ TitleStore = (*PGStore)(nil)

const titleDefCols = `slug, text, rarity, description, active, ordinal`

func (s *PGStore) ListTitles(ctx context.Context, includeRetired bool) ([]TitleDef, error) {
	var out []TitleDef
	if err := s.sel(ctx, &out, `SELECT `+titleDefCols+` FROM title_catalog
		 WHERE active OR $1 ORDER BY ordinal, text`, includeRetired); err != nil {
		return nil, fmt.Errorf("list titles: %w", err)
	}
	return out, nil
}

func (s *PGStore) SaveTitle(ctx context.Context, d TitleDef) error {
	return s.db.WithTx(ctx, func(tx *sqlx.Tx) error {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO title_catalog (`+titleDefCols+`) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (slug) DO UPDATE
			   SET text = EXCLUDED.text, rarity = EXCLUDED.rarity,
			       description = EXCLUDED.description, active = EXCLUDED.active,
			       ordinal = EXCLUDED.ordinal`,
			d.Slug, d.Text, d.Rarity, d.Description, d.Active, d.Ordinal)
		return err
	})
}

func (s *PGStore) GrantTitle(ctx context.Context, userID int64, slug, source string) (bool, error) {
	var granted bool
	err := s.db.WithTx(ctx, func(tx *sqlx.Tx) error {
		var active bool
		err := tx.QueryRowContext(ctx, `SELECT active FROM title_catalog WHERE slug = $1`, slug).Scan(&active)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !active) {
			return errUnknownTitle
		}
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `
			INSERT INTO member_titles (user_id, slug, source) VALUES ($1, $2, $3)
			ON CONFLICT (user_id, slug) DO NOTHING`, userID, slug, source)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		granted = n > 0
		return nil
	})
	return granted, err
}

func (s *PGStore) HeldTitles(ctx context.Context, userID int64) (map[string]HeldTitle, error) {
	var rows []HeldTitle
	if err := s.sel(ctx, &rows, `SELECT slug, source, granted_at FROM member_titles WHERE user_id = $1`, userID); err != nil {
		return nil, fmt.Errorf("held titles: %w", err)
	}
	out := make(map[string]HeldTitle, len(rows))
	for _, r := range rows {
		out[r.Slug] = r
	}
	return out, nil
}

func (s *PGStore) WearTitle(ctx context.Context, userID int64, slug string) (bool, error) {
	var ok bool
	err := s.db.WithTx(ctx, func(tx *sqlx.Tx) error {
		if slug == "" {
			_, err := tx.ExecContext(ctx, `DELETE FROM worn_titles WHERE user_id = $1`, userID)
			ok = err == nil
			return err
		}
		// Only a title the member holds and that is still active: the join is
		// the whole tampering check, in one statement.
		res, err := tx.ExecContext(ctx, `
			INSERT INTO worn_titles (user_id, slug)
			SELECT m.user_id, m.slug
			  FROM member_titles m JOIN title_catalog c ON c.slug = m.slug
			 WHERE m.user_id = $1 AND m.slug = $2 AND c.active
			ON CONFLICT (user_id) DO UPDATE SET slug = EXCLUDED.slug, updated_at = now()`, userID, slug)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		ok = n > 0
		return nil
	})
	return ok, err
}

func (s *PGStore) WornTitle(ctx context.Context, userID int64) (string, error) {
	var slugs []string
	if err := s.sel(ctx, &slugs, `SELECT slug FROM worn_titles WHERE user_id = $1`, userID); err != nil {
		return "", fmt.Errorf("worn title: %w", err)
	}
	if len(slugs) == 0 {
		return "", nil
	}
	return slugs[0], nil
}

func (s *PGStore) WornTitles(ctx context.Context) (map[int64]TitleDef, error) {
	var rows []struct {
		UserID int64 `db:"user_id"`
		TitleDef
	}
	if err := s.sel(ctx, &rows, `
		SELECT w.user_id, c.slug, c.text, c.rarity, c.description, c.active, c.ordinal
		  FROM worn_titles w JOIN title_catalog c ON c.slug = w.slug
		 WHERE c.active`); err != nil {
		return nil, fmt.Errorf("worn titles: %w", err)
	}
	out := make(map[int64]TitleDef, len(rows))
	for _, r := range rows {
		out[r.UserID] = r.TitleDef
	}
	return out, nil
}

// cleanTitle normalises what somebody typed and says whether it is usable.
//
// Titles are written by staff now, not members, but the text is still drawn
// beside other people's names on every page, so the same rules hold. What it
// does is remove the tricks that
// are about the RENDERING rather than the words: control characters, the
// bidirectional overrides that let text escape its own element and reorder the
// line around it, combining marks stacked deep enough to paint over the rows
// above, and runs of whitespace that make a short title occupy a tall one.
func cleanTitle(in string) (string, bool) {
	var b strings.Builder
	combining := 0
	lastSpace := false
	for _, r := range strings.TrimSpace(in) {
		switch {
		case r == '\n' || r == '\r' || r == '\t':
			// Folded to a single space rather than dropped: "a\nb" is two
			// words, and joining them into "ab" changes what was written.
			r = ' '
		case unicode.IsControl(r):
			continue
		case r >= 0x202A && r <= 0x202E, r >= 0x2066 && r <= 0x2069, r == 0x200F, r == 0x200E:
			// Bidi overrides and isolates. A title carrying one of these does
			// not stay inside its own element visually — it reorders whatever
			// is drawn beside it, which is somebody else's username.
			continue
		}
		if unicode.Is(unicode.Mn, r) {
			// Combining marks, capped. Three is more than any real script
			// stacks on one base character and far fewer than it takes to
			// paint over the line above.
			combining++
			if combining > 3 {
				continue
			}
		} else {
			combining = 0
		}
		if r == ' ' {
			if lastSpace || b.Len() == 0 {
				continue
			}
			lastSpace = true
		} else {
			lastSpace = false
		}
		b.WriteRune(r)
	}
	out := strings.TrimSpace(b.String())
	if out == "" || len([]rune(out)) > titleMax {
		return "", false
	}
	return out, true
}
