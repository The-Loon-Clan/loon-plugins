package achievements

import (
	"strings"
	"testing"
	"time"
)

// The card's rules are about what a VIEWER may see, so they are worth pinning
// separately from whether the achievement was earned.
func profileFixture(t *testing.T) (*Plugin, *MemStore) {
	t.Helper()
	m := NewMemStore()
	p := &Plugin{store: m}
	if err := p.parseTemplates(); err != nil {
		t.Fatal(err)
	}
	return p, m
}

// summaryFixture is a member who earned three badges on one series and one
// elsewhere, with a secret still to find.
func summaryFixture() ([]Achievement, []AchievementDef) {
	day := func(d int) time.Time { return time.Date(2026, 12, d, 12, 0, 0, 0, time.UTC) }
	defs := []AchievementDef{
		{Slug: "s7", Metric: "dailyreward.best", Threshold: 7, Enabled: true},
		{Slug: "s30", Metric: "dailyreward.best", Threshold: 30, Enabled: true},
		{Slug: "s100", Metric: "dailyreward.best", Threshold: 100, Enabled: true},
		{Slug: "post", Metric: "forum.post.created", Threshold: 1, Enabled: true},
		{Slug: "secret", Trigger: "x", Enabled: true, Hidden: true},
	}
	all := []Achievement{
		{Slug: "s7", Name: "Drizzle", Metric: "dailyreward.best", Threshold: 7, Progress: 40, State: AchievementUnlocked, EarnedAt: day(1)},
		{Slug: "s30", Name: "Steady rain", Metric: "dailyreward.best", Threshold: 30, Progress: 40, State: AchievementUnlocked, EarnedAt: day(3)},
		{Slug: "s100", Name: "Monsoon", Metric: "dailyreward.best", Threshold: 100, Progress: 40, State: AchievementLocked},
		{Slug: "post", Name: "First words", Metric: "forum.post.created", Threshold: 1, Progress: 1, State: AchievementUnlocked, EarnedAt: day(5)},
		{Slug: "secret", Name: "Secret Handshake", Hidden: true, State: AchievementLocked},
	}
	return all, defs
}

// The summary: newest first, the highest by tier (Steady rain is Rare on its
// series; First words is Common), counts with the secret in the total.
func TestProfileSummary(t *testing.T) {
	all, defs := summaryFixture()
	s := buildProfileSummary(buildBoard(all, defs, nil, time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)))
	if len(s.Recent) != 3 || s.Recent[0].Name != "First words" || s.Recent[2].Name != "Drizzle" {
		t.Errorf("recent = %+v", s.Recent)
	}
	if s.Highest == nil || s.Highest.Name != "Steady rain" || s.Highest.Tier != "rare" {
		t.Errorf("highest = %+v", s.Highest)
	}
	if s.Earned != 3 || s.Total != 5 {
		t.Errorf("counts = %d of %d, want 3 of 5", s.Earned, s.Total)
	}
	for _, c := range s.Recent {
		if c.Name == "Secret Handshake" {
			t.Error("an unearned secret badge is on the card")
		}
	}
}

// The fragment must execute against the real view model. html/template
// streams, so a field the model lacks truncates the card mid-row and returns
// 200.
func TestProfileCardRendersTheSummary(t *testing.T) {
	p, _ := profileFixture(t)
	all, defs := summaryFixture()
	s := buildProfileSummary(buildBoard(all, defs, nil, time.Now()))
	var sb strings.Builder
	if err := p.tmpl.ExecuteTemplate(&sb, "profile_achievements.html", s); err != nil {
		t.Fatal(err)
	}
	out := sb.String()
	for _, want := range []string{
		"Recent achievements", `<span class="tab-count">3</span>`, "All achievements",
		"First words", "Highest: <strong>Steady rain</strong>", "3 of 5 unlocked", "ach-hex",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("card is missing %q", want)
		}
	}
	if strings.Contains(out, "progress-bar") || strings.Contains(out, "In progress") {
		t.Error("the card still draws progress bars; it is a summary now")
	}
}
