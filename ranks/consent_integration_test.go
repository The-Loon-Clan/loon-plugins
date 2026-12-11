//go:build integration

package ranks

import (
	"context"
	"testing"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
	"github.com/the-loon-clan/loon/core"
)

// An earned (uploader) rank shows only for members who opted in: not as a
// badge, not on the roster (operator, 2026-12-10). Paid ranks are unaffected.
func TestEarnedRanksNeedConsent(t *testing.T) {
	s, db := storeFixture(t)
	ctx := context.Background()
	if _, err := db.Exec(`INSERT INTO ` + testSchema + `.groups
		(id, slug, name, kind, visible, color, title_color, cost_points, duration_days, sort_order, min_releases)
		VALUES (20, 'uploader', 'Uploader', 'earned', TRUE, 'secondary', '', 0, 30, -40, 5)`); err != nil {
		t.Fatal(err)
	}
	const shown, hidden = 501, 502
	for _, u := range []int{shown, hidden} {
		if err := s.AddMember(ctx, u, 20, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddMember(ctx, hidden, 5, 0); err != nil { // Arashi, paid
		t.Fatal(err)
	}
	c := &core.Core{}
	if err := c.Register(pluginapi.EarnedRankConsentName, pluginapi.EarnedRankConsent(
		func(_ context.Context, ids []int64) (map[int64]bool, error) {
			return map[int64]bool{shown: true}, nil
		})); err != nil {
		t.Fatal(err)
	}
	d := &groupDisplay{store: s, core: c}
	got, err := d.BadgesForBatch(ctx, []int64{shown, hidden})
	if err != nil {
		t.Fatal(err)
	}
	if b := got[shown]; len(b) != 1 || b[0].Slug != "uploader" {
		t.Errorf("opted-in member's badges = %+v, want Uploader", b)
	}
	if b := got[hidden]; len(b) != 1 || b[0].Slug != "arashi" {
		t.Errorf("member who did not opt in = %+v, want Arashi only", b)
	}

	// No consent check registered: earned ranks show as before.
	d = &groupDisplay{store: s}
	got, _ = d.BadgesForBatch(ctx, []int64{hidden})
	if len(got[hidden]) != 2 {
		t.Errorf("without a consent check the earned rank should show: %+v", got[hidden])
	}
}
