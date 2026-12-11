package dailyreward

import (
	"html/template"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

// The home card carries the best streak's milestone track when the
// achievements plugin offers one, and stands alone when it does not.
func TestWidgetDrawsTheMilestoneTrack(t *testing.T) {
	p, _ := calendarFixture(t)
	render := func() string {
		gc, _ := gin.CreateTestContext(httptest.NewRecorder())
		gc.Request = httptest.NewRequest(http.MethodGet, "/", nil)
		out, err := p.renderWidget(gc)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	if page := render(); strings.Contains(page, "dr-card__track") || !strings.Contains(page, "day streak") {
		t.Errorf("without achievements the card should stand alone: %s", page)
	}
	var asked string
	if err := p.core.Register(pluginapi.MilestoneTrackName, pluginapi.MilestoneTrack(
		func(_ *gin.Context, metric string) (template.HTML, error) {
			asked = metric
			return `<ol class="ach-track">7 30 365</ol>`, nil
		})); err != nil {
		t.Fatal(err)
	}
	page := render()
	if asked != "dailyreward.best" || !strings.Contains(page, `<div class="dr-card__track"><ol class="ach-track">`) {
		t.Errorf("the track for dailyreward.best is not in the card (asked %q): %s", asked, page)
	}
}
