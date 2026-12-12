//go:build integration

package roadmap

import (
	"context"
	"net/url"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"

	"github.com/the-loon-clan/loon-plugins/pluginapi/pgtest"
)

// SearchSimilarProposals against a real Postgres: what a member types into a
// title has to match LITERALLY.
//
// The text always reached the query as a bound parameter, so this was never
// SQL injection. But inside ILIKE a '%' or '_' is still a wildcard and a '\' is
// still the escape character, and only the database decides what a pattern
// matches — a unit test of the Go string would restate what its author
// believed about LIKE.
//
// The flow tables belong to the host's migrations, not this plugin's, so the
// test builds the columns the query reads in a scratch schema of its own.
//
//	go test -tags=integration -count=1 -run LikePlg ./roadmap/
//
// with LOON_TEST_DSN pointing at a throwaway Postgres (`make itest` sets it).

// likePlgSchema is a scratch schema, never a real one, so this cannot touch
// flow_nodes or users rows in a shared test database.
const likePlgSchema = "roadmap_like_escape_test"

// likePlgPinnedDSN adds search_path to dsn as a run-time parameter. lib/pq
// sends it in the startup packet of EVERY connection the pool opens, so the
// store's unqualified table names resolve to the scratch schema whichever
// connection a query lands on. A session-level SET would reach only the one
// pooled connection that happened to run it.
func likePlgPinnedDSN(t *testing.T, dsn string) string {
	t.Helper()
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			t.Fatalf("parse test DSN: %v", err)
		}
		q := u.Query()
		q.Set("search_path", likePlgSchema)
		u.RawQuery = q.Encode()
		return u.String()
	}
	return dsn + " search_path=" + likePlgSchema
}

// likePlgFlowStore returns a PGFlowStore over a fresh scratch schema holding
// the columns SearchSimilarProposals reads, plus the handle to seed it with.
// The schema is dropped before the run as well as after, so a killed run
// cannot poison the next one, and every row a test inserts goes with it.
func likePlgFlowStore(t *testing.T) (*PGFlowStore, *sqlx.DB) {
	t.Helper()
	db, err := sqlx.Connect("postgres", likePlgPinnedDSN(t, pgtest.DSN(t)))
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	drop := "DROP SCHEMA IF EXISTS " + likePlgSchema + " CASCADE"
	if _, err := db.Exec(drop); err != nil {
		t.Fatalf("reset schema: %v", err)
	}
	// Registered after Close, so it runs before it.
	t.Cleanup(func() { _, _ = db.Exec(drop) })

	// The host's users table, cut down to what the query joins, and its
	// flow_nodes as the host migrations leave it.
	for _, stmt := range []string{
		"CREATE SCHEMA " + likePlgSchema,
		`CREATE TABLE users (
			id          SERIAL PRIMARY KEY,
			username    TEXT NOT NULL,
			avatar_path TEXT,
			role        TEXT NOT NULL DEFAULT 'user'
		)`,
		`CREATE TABLE flow_nodes (
			id             BIGSERIAL   PRIMARY KEY,
			kind           TEXT        NOT NULL DEFAULT 'user-proposal',
			label          TEXT        NOT NULL DEFAULT '',
			description    TEXT        NOT NULL DEFAULT '',
			x              REAL        NOT NULL DEFAULT 0,
			y              REAL        NOT NULL DEFAULT 0,
			data_json      JSONB       NOT NULL DEFAULT '{}'::jsonb,
			created_by     INT         REFERENCES users(id) ON DELETE SET NULL,
			locked         BOOLEAN     NOT NULL DEFAULT FALSE,
			created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			deleted_at     TIMESTAMPTZ NULL,
			parent_node_id BIGINT      NULL REFERENCES flow_nodes(id) ON DELETE SET NULL,
			merged_into_id BIGINT      NULL REFERENCES flow_nodes(id) ON DELETE SET NULL,
			vote_count     INT         NOT NULL DEFAULT 0,
			tag            TEXT        NOT NULL DEFAULT '',
			status         TEXT        NOT NULL DEFAULT 'open'
		)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("build scratch schema: %v", err)
		}
	}
	return NewPGFlowStore(db), db
}

// likePlgSeed inserts one live, member-authored proposal per label — the only
// kind of row SearchSimilarProposals may return — and the member who owns them.
func likePlgSeed(t *testing.T, db *sqlx.DB, labels ...string) {
	t.Helper()
	var author int
	if err := db.QueryRow(
		`INSERT INTO users (username) VALUES ('likeplg-author') RETURNING id`).Scan(&author); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	for _, label := range labels {
		if _, err := db.Exec(
			`INSERT INTO flow_nodes (label, created_by) VALUES ($1, $2)`, label, author); err != nil {
			t.Fatalf("seed %q: %v", label, err)
		}
	}
}

// likePlgLabels runs the search and returns the matched labels, sorted, so a
// case compares sets rather than the ORDER BY's tie-breaks.
func likePlgLabels(t *testing.T, s *PGFlowStore, q string) []string {
	t.Helper()
	rows, err := s.SearchSimilarProposals(context.Background(), q, 10)
	if err != nil {
		t.Fatalf("SearchSimilarProposals(%q): %v", q, err)
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.Label)
	}
	sort.Strings(out)
	return out
}

// Each metacharacter is seeded twice: once as the literal character, and once
// as a row only the WILDCARD reading of the query matches. Before the fix every
// one of the first four cases returned the decoy, and "%%%" returned the lot.
func TestLikePlgSimilarProposalsMatchTypedTextLiterally(t *testing.T) {
	s, db := likePlgFlowStore(t)
	likePlgSeed(t, db,
		"Re_Zero subtitles", // literal '_'
		"ReXZero subtitles", // what "Re_Zero" matched with '_' as a wildcard
		"100% uptime",       // literal '%'
		"1000 uptime",       // what "100%" matched with '%' as a wildcard
		`C:\Temp path`,      // literal '\'
		"C:Temp path",       // what `C:\Temp` matched: an escaped 'T' is just 'T'
	)

	cases := []struct {
		name, q string
		want    []string
	}{
		{"underscore is not a one-character wildcard", "Re_Zero", []string{"Re_Zero subtitles"}},
		{"percent is not an any-length wildcard", "100%", []string{"100% uptime"}},
		{"backslash is not the escape character", `C:\Temp`, []string{`C:\Temp path`}},
		{"only wildcards matches nothing rather than everything", "%%%", nil},

		// Ordinary text behaves as it did: a case-insensitive substring.
		{"ordinary query, case-insensitive", "zero", []string{"Re_Zero subtitles", "ReXZero subtitles"}},
		{"ordinary query across rows", "uptime", []string{"100% uptime", "1000 uptime"}},
		{"blank query returns nothing", "   ", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := slices.Clone(tc.want)
			sort.Strings(want)
			if got := likePlgLabels(t, s, tc.q); !slices.Equal(got, want) {
				t.Errorf("SearchSimilarProposals(%q) = %q, want %q", tc.q, got, want)
			}
		})
	}
}
