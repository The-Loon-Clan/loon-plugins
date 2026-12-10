package achievements

import (
	"testing"
	"time"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

func TestBoardGroupsTiersAndWords(t *testing.T) {
	earned := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	defs := []AchievementDef{
		{Slug: "s7", Metric: "dailyreward.best", Threshold: 7, Enabled: true, RewardSlug: "streak-7"},
		{Slug: "s30", Metric: "dailyreward.best", Threshold: 30, Enabled: true},
		{Slug: "s100", Metric: "dailyreward.best", Threshold: 100, Enabled: true},
		{Slug: "s365", Metric: "dailyreward.best", Threshold: 365, Enabled: true},
		{Slug: "s1000", Metric: "dailyreward.best", Threshold: 1000, Enabled: true},
		{Slug: "post", Metric: "forum.post.created", Threshold: 1, Enabled: true},
		{Slug: "retired", Metric: "forum.post.created", Threshold: 5, Enabled: false},
		{Slug: "gone", Metric: "forum.post.created", Threshold: 9, Enabled: false},
		{Slug: "secret", Trigger: "x", Enabled: true, Hidden: true},
		{Slug: "odd", Metric: "nobody.knows", Threshold: 3, Enabled: true},
	}
	all := []Achievement{
		{Slug: "s7", Name: "Drizzle", Metric: "dailyreward.best", Threshold: 7, Progress: 7, State: AchievementUnlocked, EarnedAt: earned},
		{Slug: "s30", Name: "Steady", Metric: "dailyreward.best", Threshold: 30, Progress: 12, State: AchievementLocked},
		{Slug: "s100", Metric: "dailyreward.best", Threshold: 100, Progress: 12, State: AchievementLocked},
		{Slug: "s365", Metric: "dailyreward.best", Threshold: 365, Progress: 12, State: AchievementLocked},
		{Slug: "s1000", Metric: "dailyreward.best", Threshold: 1000, Progress: 12, State: AchievementLocked},
		{Slug: "post", Name: "First post", Metric: "forum.post.created", Threshold: 1, Progress: 0, State: AchievementLocked},
		{Slug: "retired", Name: "Old", Metric: "forum.post.created", Threshold: 5, Progress: 5, State: AchievementUnlocked, EarnedAt: earned},
		{Slug: "gone", Name: "Gone", Metric: "forum.post.created", Threshold: 9, Progress: 1, State: AchievementLocked},
		{Slug: "secret", Name: "Secret", Hidden: true, State: AchievementLocked},
		{Slug: "odd", Name: "Odd", Metric: "nobody.knows", Threshold: 3, Progress: 9, State: AchievementLocked},
	}
	labels := map[string]pluginapi.SourceLabel{
		"dailyreward.best":   {Key: "dailyreward.best", Label: "Best login streak", Group: "Account", Unit: "day", Units: "days"},
		"forum.post.created": {Key: "forum.post.created", Label: "Forum posts", Group: "Forum", Unit: "post", Units: "posts"},
	}
	vm := buildBoard(all, defs, labels, time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC))

	if len(vm.Groups) != 4 || vm.Groups[0].Label != "Account" || vm.Groups[1].Label != "Forum" || vm.Groups[2].Label != "Other" || vm.Groups[3].Label != "Secret" {
		t.Fatalf("groups = %+v", vm.Groups)
	}
	acct := vm.Groups[0].Cards
	wantTiers := []string{"common", "rare", "legendary", "mythic", "mythic"}
	for i, c := range acct {
		if c.Tier != wantTiers[i] {
			t.Errorf("streak step %d tier = %q, want %q", i, c.Tier, wantTiers[i])
		}
	}
	if !acct[0].Earned || !acct[0].Pays || !acct[0].EarnedAt.Equal(earned) {
		t.Errorf("earned card = %+v", acct[0])
	}
	if c := acct[1]; c.Progress != 12 || c.Threshold != 30 || c.Percent != 40 || c.Units != "days" || c.Description != "Best login streak" {
		t.Errorf("in-progress card = %+v", c)
	}
	forum := vm.Groups[1].Cards
	if len(forum) != 2 || forum[0].Units != "post" {
		t.Errorf("forum cards = %+v (a disabled, unearned badge must go; a disabled earned one must stay; threshold 1 is singular)", forum)
	}
	if odd := vm.Groups[2].Cards[0]; odd.Progress != 3 || odd.Percent != 100 {
		t.Errorf("progress past the threshold is not capped: %+v", odd)
	}
	for _, g := range vm.Groups {
		for _, c := range g.Cards {
			if c.Name == "Secret" {
				t.Error("an unearned secret badge is on the board")
			}
		}
	}
	// The unearned secret is a "?" in the Secret group, counted in the total.
	if sec := vm.Groups[3]; sec.Locked != 1 || len(sec.Cards) != 0 || sec.Total != 1 {
		t.Errorf("secret group = %+v", sec)
	}
	if vm.Earned != 2 || vm.Total != 9 {
		t.Errorf("score = %d of %d, want 2 of 9", vm.Earned, vm.Total)
	}
	// Next up: the closest unearned badge with progress (Steady, 40%).
	if vm.NextUp == nil || vm.NextUp.Name != "Steady" || vm.NextUp.Remaining() != 18 {
		t.Errorf("next up = %+v", vm.NextUp)
	}
	// Latest unlocks, and both landed this month.
	if len(vm.Latest) != 2 || vm.ThisMonth != 2 || !vm.LatestAt.Equal(earned) {
		t.Errorf("latest = %d, this month = %d, at %v", len(vm.Latest), vm.ThisMonth, vm.LatestAt)
	}
	vm.withTab("forum")
	if vm.Active == nil || vm.Active.Label != "Forum" || vm.Groups[1].Href != "/p/achievements?cat=forum" {
		t.Errorf("tab = %+v", vm.Active)
	}
}
