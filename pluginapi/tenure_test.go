package pluginapi

import (
	"testing"
	"time"
)

func TestTenureOf(t *testing.T) {
	now := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	ago := func(y, m, d int) time.Time { return now.AddDate(-y, -m, -d) }
	for _, tc := range []struct {
		b           Badge
		short, long string
		lifetime    bool
	}{
		{Badge{Name: "Arashi", Kind: "paid", Since: now.Add(-2 * time.Hour), ExpiresAt: &now}, "new", "since today", false},
		{Badge{Name: "Arashi", Kind: "paid", Since: ago(0, 0, 12), ExpiresAt: &now}, "12 d", "12 days", false},
		{Badge{Name: "Arashi", Kind: "paid", Since: ago(0, 7, 3), ExpiresAt: &now}, "7 mo", "7 months", false},
		{Badge{Name: "Arashi", Kind: "paid", Since: ago(0, 1, 0), ExpiresAt: &now}, "1 mo", "1 month", false},
		{Badge{Name: "Arashi", Kind: "paid", Since: ago(2, 3, 0), ExpiresAt: &now}, "2 yr", "2 years, 3 months", false},
		{Badge{Name: "Arashi", Kind: "paid", Since: ago(1, 0, 0), ExpiresAt: &now}, "1 yr", "1 year", false},
		// A permanent paid rank is a lifetime rank.
		{Badge{Name: "Samidare", Kind: "paid", Since: ago(0, 2, 0)}, "for life", "for life", true},
		// A permanent earned rank is not "for life"; it counts its time.
		{Badge{Name: "Regular", Kind: "earned", Since: ago(0, 4, 0)}, "4 mo", "4 months", false},
	} {
		got := TenureOf(tc.b, now)
		if got.Short != tc.short || got.Long != tc.long || got.Lifetime != tc.lifetime || got.Name != tc.b.Name {
			t.Errorf("%s since %s: got %+v, want %q / %q lifetime=%v", tc.b.Name, tc.b.Since.Format("2006-01-02"), got, tc.short, tc.long, tc.lifetime)
		}
	}
}

// No core (a host or test without one) draws no badge rather than panicking
// mid-render.
func TestRankTenureWithoutACore(t *testing.T) {
	if got := RankTenure(nil, 7); got.Name != "" {
		t.Errorf("got %+v", got)
	}
}
