package achievements

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

func TestBuildTrack(t *testing.T) {
	defs := []AchievementDef{
		{Slug: "s30", Name: "Steady rain", Metric: "dailyreward.best", Threshold: 30, Enabled: true},
		{Slug: "s7", Name: "Drizzle", Metric: "dailyreward.best", Threshold: 7, Enabled: true},
		{Slug: "s365", Name: "Rainy season", Metric: "dailyreward.best", Threshold: 365, Enabled: true},
		{Slug: "off", Metric: "dailyreward.best", Threshold: 100, Enabled: false},
		{Slug: "secret", Metric: "dailyreward.best", Threshold: 50, Enabled: true, Hidden: true},
		{Slug: "posts", Metric: "forum.post.created", Threshold: 1, Enabled: true},
	}
	mine := []Achievement{
		{Slug: "s7", Name: "Drizzle", Metric: "dailyreward.best", Threshold: 7, Progress: 12, State: AchievementUnlocked},
		{Slug: "s30", Name: "Steady rain", Metric: "dailyreward.best", Threshold: 30, Progress: 12, State: AchievementLocked},
	}
	lbl := pluginapi.SourceLabel{Label: "Longest login streak", Group: "Account", Units: "days"}
	vm, ok := buildTrack(defs, mine, "dailyreward.best", lbl)
	if !ok {
		t.Fatal("no track")
	}
	if len(vm.Steps) != 3 {
		t.Fatalf("steps = %+v (a disabled or secret badge is not a stop)", vm.Steps)
	}
	want := []struct {
		th         int64
		earned     bool
		fill, grow int
		tier       string
	}{{7, true, 100, 1, "common"}, {30, false, 21, 2, "rare"}, {365, false, 0, 3, "legendary"}}
	for i, w := range want {
		s := vm.Steps[i]
		if s.Threshold != w.th || s.Earned != w.earned || s.Fill != w.fill || s.Grow != w.grow || s.Tier != w.tier {
			t.Errorf("step %d = %+v, want %+v", i, s, w)
		}
	}
	if vm.Next == nil || vm.Next.Threshold != 30 || vm.Remaining != 18 || vm.Progress != 12 {
		t.Errorf("next = %+v, remaining %d", vm.Next, vm.Remaining)
	}
	if vm.Href != "/p/achievements?cat=account" {
		t.Errorf("href = %q", vm.Href)
	}
	if _, ok := buildTrack(defs, mine, "nobody.measures", lbl); ok {
		t.Error("a series with no badges drew a track")
	}
}

// The widget reads the operator's pick, falls back to the login streak, and
// draws nothing for a member until the series has badges.
func TestTrackWidgetRendersThePickedSeries(t *testing.T) {
	p, m := pageFixture(t, 5)
	p.settings = m
	render := func() string {
		gc, _ := gin.CreateTestContext(httptest.NewRecorder())
		gc.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		out, err := p.renderTrack(gc)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	if out := render(); out != "" {
		t.Errorf("no badges yet, but the track drew: %q", out)
	}
	m.SeedAchievement(AchievementDef{Slug: "s7", Name: "Drizzle", Metric: "dailyreward.best", Threshold: 7, Enabled: true})
	m.SeedAchievement(AchievementDef{Slug: "p1", Name: "First post", Metric: "forum.post.created", Threshold: 1, Enabled: true})
	if out := render(); !strings.Contains(out, "Drizzle") || strings.Contains(out, "First post") {
		t.Errorf("default series not drawn: %q", out)
	}
	if err := m.SaveSetting(context.Background(), trackMetricKey, "forum.post.created"); err != nil {
		t.Fatal(err)
	}
	if out := render(); !strings.Contains(out, "First post") || strings.Contains(out, "Drizzle") {
		t.Errorf("picked series not drawn: %q", out)
	}
}
