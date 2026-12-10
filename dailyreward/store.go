package dailyreward

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jmoiron/sqlx"

	"github.com/the-loon-clan/loon/core"
)

// Store is dailyreward's persistence contract. The plugin logic depends on this
// interface, never a concrete database, so the backend is swappable and the
// logic is testable against a double (PGStore is the Postgres impl; the
// in-memory mock lives in store_test.go).
type Store interface {
	Get(ctx context.Context, userID int64) (State, error)
	Claim(ctx context.Context, userID int64, today, yesterday string) (streak, reward int, claimed bool, err error)
}

// State is a user's current reward standing. LastClaim is a civil date string
// ("YYYY-MM-DD") or "" if never claimed — kept as a string so streak arithmetic
// never depends on the process/DB timezone.
type State struct {
	LastClaim   string
	Streak      int
	Longest     int
	TotalClaims int
	// Cards is how many attendance cards the member holds.
	Cards int
}

// PGStore is the Postgres implementation of Store. Every query goes through
// SchemaDB.WithTx, which sets search_path to the plugin's schema so unqualified
// table names resolve there (the raw .DB() pool runs under the default
// search_path and would not find daily_rewards).
type PGStore struct{ db *core.SchemaDB }

// NewPGStore builds the Postgres-backed store over a plugin-scoped SchemaDB.
func NewPGStore(db *core.SchemaDB) *PGStore { return &PGStore{db: db} }

var _ Store = (*PGStore)(nil)

func (s *PGStore) Get(ctx context.Context, userID int64) (State, error) {
	var st State
	err := s.db.WithTx(ctx, func(tx *sqlx.Tx) error {
		var lc sql.NullString
		e := tx.QueryRowContext(ctx,
			`SELECT to_char(last_claim,'YYYY-MM-DD'), streak, longest, total_claims, cards
			   FROM daily_rewards WHERE user_id = $1`, userID).
			Scan(&lc, &st.Streak, &st.Longest, &st.TotalClaims, &st.Cards)
		if e == sql.ErrNoRows {
			return nil // no row yet: leave st zero
		}
		st.LastClaim = lc.String
		return e
	})
	return st, err
}

// Claim records today's claim if not already done, atomically (read + write in
// one scoped tx). Returns the new streak, the reward granted, and claimed=false
// (unchanged streak) if the user already claimed today.
func (s *PGStore) Claim(ctx context.Context, userID int64, today, yesterday string) (streak, reward int, claimed bool, err error) {
	err = s.db.WithTx(ctx, func(tx *sqlx.Tx) error {
		var lc sql.NullString
		var cur State
		e := tx.QueryRowContext(ctx,
			`SELECT to_char(last_claim,'YYYY-MM-DD'), streak, longest, total_claims
			   FROM daily_rewards WHERE user_id = $1 FOR UPDATE`, userID).
			Scan(&lc, &cur.Streak, &cur.Longest, &cur.TotalClaims)
		if e != nil && e != sql.ErrNoRows {
			return e
		}
		cur.LastClaim = lc.String

		if cur.LastClaim == today {
			streak, claimed = cur.Streak, false
			return nil
		}
		streak = 1
		if cur.LastClaim == yesterday {
			streak = cur.Streak + 1
		}
		longest := cur.Longest
		if streak > longest {
			longest = streak
		}
		if _, e := tx.ExecContext(ctx,
			`INSERT INTO daily_rewards (user_id, last_claim, streak, longest, total_claims)
			 VALUES ($1, $2::date, $3, $4, $5)
			 ON CONFLICT (user_id) DO UPDATE
			   SET last_claim = $2::date, streak = $3, longest = $4, total_claims = $5`,
			userID, today, streak, longest, cur.TotalClaims+1); e != nil {
			return e
		}
		// The day, for the calendar. Same transaction, so a claim the row
		// counts is a claim the calendar shows.
		if _, e := tx.ExecContext(ctx,
			`INSERT INTO daily_claims (user_id, day, kind) VALUES ($1, $2::date, 'claim')
			 ON CONFLICT (user_id, day) DO NOTHING`, userID, today); e != nil {
			return e
		}
		reward, claimed = rewardFor(streak), true
		return nil
	})
	return streak, reward, claimed, err
}

// rewardFor is the points granted for a claim at the given streak length:
// 10 on day 1, +5 per consecutive day, capped at 40 (day 7+).
func rewardFor(streak int) int {
	bonus := streak - 1
	if bonus < 0 {
		bonus = 0
	}
	if bonus > 6 {
		bonus = 6
	}
	return 10 + bonus*5
}

var _ calendarStore = (*PGStore)(nil)

// Days reads the member's kept days in [from, to] and their first ever.
func (s *PGStore) Days(ctx context.Context, userID int64, from, to string) (map[string]string, string, error) {
	out := map[string]string{}
	var first sql.NullString
	err := s.db.WithTx(ctx, func(tx *sqlx.Tx) error {
		if e := tx.QueryRowContext(ctx,
			`SELECT to_char(min(day),'YYYY-MM-DD') FROM daily_claims WHERE user_id = $1`, userID).
			Scan(&first); e != nil {
			return e
		}
		rows, e := tx.QueryContext(ctx,
			`SELECT to_char(day,'YYYY-MM-DD'), kind FROM daily_claims
			  WHERE user_id = $1 AND day BETWEEN $2::date AND $3::date`, userID, from, to)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var d, k string
			if e := rows.Scan(&d, &k); e != nil {
				return e
			}
			out[d] = k
		}
		return rows.Err()
	})
	return out, first.String, err
}

// Fill spends one card on day and re-derives the run from the history, in
// one transaction holding the member's row, so two clicks cannot spend one
// card twice or fill one day twice.
func (s *PGStore) Fill(ctx context.Context, userID int64, day, today string, window int) error {
	return s.db.WithTx(ctx, func(tx *sqlx.Tx) error {
		var cards, longest int
		e := tx.QueryRowContext(ctx,
			`SELECT cards, longest FROM daily_rewards WHERE user_id = $1 FOR UPDATE`, userID).
			Scan(&cards, &longest)
		if e == sql.ErrNoRows {
			return refuseNoCards
		}
		if e != nil {
			return e
		}
		rows, e := tx.QueryContext(ctx,
			`SELECT to_char(day,'YYYY-MM-DD') FROM daily_claims WHERE user_id = $1`, userID)
		if e != nil {
			return e
		}
		kept := map[string]bool{}
		for rows.Next() {
			var d string
			if e := rows.Scan(&d); e != nil {
				rows.Close()
				return e
			}
			kept[d] = true
		}
		rows.Close()
		if e := rows.Err(); e != nil {
			return e
		}
		days := sortedDays(kept)
		first := ""
		if len(days) > 0 {
			first = days[0]
		}
		if e := checkFill(day, today, first, window, kept, cards); e != nil {
			return e
		}
		if _, e := tx.ExecContext(ctx,
			`INSERT INTO daily_claims (user_id, day, kind) VALUES ($1, $2::date, 'card')`,
			userID, day); e != nil {
			return e
		}
		kept[day] = true
		last, current, runLongest := runsOf(sortedDays(kept))
		// The stored best can predate the history (runs before migration
		// 002 left no days behind), so it only ever rises here.
		if runLongest > longest {
			longest = runLongest
		}
		_, e = tx.ExecContext(ctx,
			`UPDATE daily_rewards
			    SET cards = cards - 1, last_claim = $2::date, streak = $3, longest = $4
			  WHERE user_id = $1`, userID, last, current, longest)
		return e
	})
}

// AddCards credits n cards, refusing to pass max (0 = no limit). The refusal
// is the buyer's to read, so it is a sentence.
func (s *PGStore) AddCards(ctx context.Context, userID int64, n, max int) (int, error) {
	var held int
	err := s.db.WithTx(ctx, func(tx *sqlx.Tx) error {
		if _, e := tx.ExecContext(ctx,
			`INSERT INTO daily_rewards (user_id) VALUES ($1) ON CONFLICT (user_id) DO NOTHING`, userID); e != nil {
			return e
		}
		if e := tx.QueryRowContext(ctx,
			`SELECT cards FROM daily_rewards WHERE user_id = $1 FOR UPDATE`, userID).Scan(&held); e != nil {
			return e
		}
		if max > 0 && held+n > max {
			return cardLimitRefusal(held, max)
		}
		held += n
		_, e := tx.ExecContext(ctx, `UPDATE daily_rewards SET cards = $2 WHERE user_id = $1`, userID, held)
		return e
	})
	return held, err
}

// Settings reads the operator's knobs over the defaults.
func (s *PGStore) Settings(ctx context.Context) (Config, error) {
	cfg := defaultConfig()
	err := s.db.WithTx(ctx, func(tx *sqlx.Tx) error {
		rows, e := tx.QueryContext(ctx, `SELECT key, value FROM settings`)
		if e != nil {
			return e
		}
		defer rows.Close()
		for rows.Next() {
			var k, v string
			if e := rows.Scan(&k, &v); e != nil {
				return e
			}
			cfg.applySetting(k, v)
		}
		return rows.Err()
	})
	return cfg, err
}

// SaveSetting writes one knob.
func (s *PGStore) SaveSetting(ctx context.Context, key, value string) error {
	return s.db.WithTx(ctx, func(tx *sqlx.Tx) error {
		_, e := tx.ExecContext(ctx,
			`INSERT INTO settings (key, value) VALUES ($1, $2)
			 ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, key, value)
		return e
	})
}

// cardLimitRefusal is the buyer's sentence for a pack that would pass the cap.
func cardLimitRefusal(held, max int) error {
	return cardRefusal(fmt.Sprintf("You can hold at most %d attendance cards, and you have %d. Use some on your streak calendar first.", max, held))
}
