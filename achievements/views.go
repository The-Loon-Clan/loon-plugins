package achievements

import (
	"embed"
	"html/template"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon/core"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

//go:embed templates/*.html
var viewFS embed.FS

// parseTemplates is split out so a test can render the pages without a Core.
func (p *Plugin) parseTemplates() error {
	t, err := template.New("").Funcs(template.FuncMap{
		"ts": func(t time.Time) string {
			if t.IsZero() {
				return "—"
			}
			return t.UTC().Format("2006-01-02 15:04")
		},
		// ringDash is the summary ring's filled arc for a 0-100 share, on a
		// circle of radius 42 (circumference 263.9).
		"ringDash": func(pct int) string {
			return strconv.FormatFloat(263.9*float64(pct)/100, 'f', 1, 64)
		},
		// slots ranges n times, for the "?" of each secret not yet earned.
		"slots": func(n int) []struct{} { return make([]struct{}, max(n, 0)) },
		// ago is "18 hours ago" for the latest-unlocks list.
		"ago": agoFrom(time.Now),
		// day is a card's "Earned 2 Dec 2026".
		"day": func(t time.Time) string {
			if t.IsZero() {
				return ""
			}
			return t.UTC().Format("2 Jan 2006")
		},
	}).ParseFS(viewFS, "templates/*.html")
	if err != nil {
		return err
	}
	p.tmpl = t
	return nil
}

// registerViews mounts the admin page.
//
// The view MOVED here from rewards with its slug, title and nav group intact,
// so the hub link and every bookmark keep working: achievements got their own
// page there because a definition page is a destination, and it stays one.
func (p *Plugin) registerViews(c *core.Core) error {
	return c.RegisterView(core.View{
		Slug: "achievements", Title: "Achievements", Slot: core.SlotAdminPage,
		Description: "Define what can be earned: criterion, value, and what the badge looks like.",
		Nav:         core.NavHint{Group: "Operations"},
		Render: func(gc *gin.Context) (template.HTML, error) {
			// The token rides in the ctx: renderAdminPage takes a
			// context.Context, and its two POST forms had none at all — so
			// creating and toggling an achievement each answered 403.
			return p.renderAdminPage(
				pluginapi.WithCSRF(gc.Request.Context(), pluginapi.CSRFToken(p.core, gc)),
				gc.Query("msg"), gc.Query("err"))
		},
		Actions: map[string]func(*gin.Context) (template.HTML, error){
			// Create and enable are SEPARATE actions on purpose: enabling
			// backfills the achievement to everyone already past the
			// threshold, so one click must not both define and award it.
			"achievement-create": p.actionCreateAchievement,
			"achievement-update": p.actionUpdateAchievement,
			"achievement-toggle": p.actionToggleAchievement,
		},
	})
}

// agoFrom says how long ago t was, in the largest whole unit: "just now",
// "5 minutes ago", "18 hours ago", "3 days ago", "2 weeks ago", "4 months
// ago". now is a parameter so a test can pin it.
func agoFrom(now func() time.Time) func(time.Time) string {
	return func(t time.Time) string {
		if t.IsZero() {
			return ""
		}
		d := now().Sub(t)
		unit := func(n int, one string) string {
			if n == 1 {
				return "1 " + one + " ago"
			}
			return strconv.Itoa(n) + " " + one + "s ago"
		}
		switch {
		case d < time.Minute:
			return "just now"
		case d < time.Hour:
			return unit(int(d/time.Minute), "minute")
		case d < 24*time.Hour:
			return unit(int(d/time.Hour), "hour")
		case d < 14*24*time.Hour:
			return unit(int(d/(24*time.Hour)), "day")
		case d < 60*24*time.Hour:
			return unit(int(d/(7*24*time.Hour)), "week")
		case d < 365*24*time.Hour:
			return unit(int(d/(30*24*time.Hour)), "month")
		}
		return unit(int(d/(365*24*time.Hour)), "year")
	}
}
