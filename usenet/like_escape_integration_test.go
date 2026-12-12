//go:build integration

package usenet

import (
	"context"
	"slices"
	"sort"
	"testing"
)

// allGroups' name filter against a real Postgres: what an admin types into the
// newsgroup search has to match LITERALLY.
//
// The text always reached the query as a bound parameter, so this was never SQL
// injection. But inside ILIKE a '%' or '_' is still a wildcard and a '\' is
// still the escape character, and only the database decides what a pattern
// matches. testStore gives each test a private schema with the shipped
// migrations and drops it afterwards, so the groups seeded here go with it.
//
//	go test -tags=integration -count=1 -run LikePlg ./usenet/
//
// with USENET_TEST_DSN pointing at a throwaway Postgres.

// likePlgGroupNames runs the picker's search and returns the matched names,
// sorted, so a case compares sets rather than the crawl-order ORDER BY.
func likePlgGroupNames(t *testing.T, s *PGStore, q string) []string {
	t.Helper()
	groups, err := s.allGroups(context.Background(), q, "", 50)
	if err != nil {
		t.Fatalf("allGroups(%q): %v", q, err)
	}
	names := make([]string, 0, len(groups))
	for _, g := range groups {
		names = append(names, g.Name)
	}
	sort.Strings(names)
	return names
}

// Each metacharacter is seeded twice: once as the literal character, and once
// as a group only the WILDCARD reading of the query matches. Before the fix
// every one of the first four cases returned the decoy, and "%%%" returned the
// whole catalog.
func TestLikePlgGroupSearchMatchesTypedTextLiterally(t *testing.T) {
	s := testStore(t)
	seeded := []string{
		"a.b.show_1", // literal '_'
		"a.b.showx1", // what "show_1" matched with '_' as a wildcard
		"a.b.50%off", // literal '%'
		"a.b.50xoff", // what "50%off" matched with '%' as a wildcard
		`a.b.dir\x`,  // literal '\'
		"a.b.dirx",   // what `dir\x` matched: an escaped 'x' is just 'x'
	}
	if _, err := s.upsertGroups(context.Background(), seeded); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name, q string
		want    []string
	}{
		{"underscore is not a one-character wildcard", "show_1", []string{"a.b.show_1"}},
		{"percent is not an any-length wildcard", "50%off", []string{"a.b.50%off"}},
		{"backslash is not the escape character", `dir\x`, []string{`a.b.dir\x`}},
		{"only wildcards matches nothing rather than everything", "%%%", nil},

		// Ordinary text behaves as it did: a case-insensitive substring.
		{"ordinary query, case-insensitive", "SHOW", []string{"a.b.show_1", "a.b.showx1"}},
		// The same $1 is the empty check: escaping "" must still mean no filter.
		{"empty query is no filter", "", seeded},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			want := slices.Clone(tc.want)
			sort.Strings(want)
			if got := likePlgGroupNames(t, s, tc.q); !slices.Equal(got, want) {
				t.Errorf("allGroups(%q) = %q, want %q", tc.q, got, want)
			}
		})
	}
}
