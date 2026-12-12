package store

import (
	"embed"
	"html/template"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

// The store's three pages, owned by the plugin that owns the store.
//
// The HOST used to carry this markup, so the plugin could not change its own
// pages without editing the site — and the site could not drop them, which is
// why the store still looked present in prod after the Go moved out.
//
// Embedded, so a missing template is a build error here rather than a 500 at
// runtime in the host.

//go:embed templates/*.html
var pageFS embed.FS

// The one host helper this markup calls. Reimplemented rather than crossed
// the seam: it is pure and three lines, and unlike a shared hash there is
// nothing here that could drift into a different ANSWER.
var pageTmpl = template.Must(template.New("store").Funcs(template.FuncMap{
	"deref64": func(p *int64) int64 {
		if p == nil {
			return 0
		}
		return *p
	},
	"points": formatPoints,
	// day is a card badge's date: "1 Jan". No year, because a limited item
	// ends within weeks, and the badge has the width of a price tag.
	"day": func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.Format("2 Jan")
	},
	// lastDayInput is an <input type="date"> value for available_until, which
	// is stored as the instant the last day ENDS — so the day shown is the one
	// before it, the same day the admin typed.
	"lastDayInput": func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.Add(-time.Nanosecond).Format("2006-01-02")
	},
	"rarities":    func() []Rarity { return Rarities },
	"rarityLabel": rarityLabel,
	"perks":       Perks,
	// nameChip is a member's name as the site's name widget draws it, wearing
	// the effect class given: a name preview is "your name, with THIS".
	// Unlinked, because every card it appears on is a link already.
	"nameChip": func(name, role, fxClass string) template.HTML {
		return pluginapi.BuildUserTag(pluginapi.UserTagOptions{Name: name, Plain: true}, role, fxClass)
	},
}).ParseFS(pageFS, "templates/*.html"))

// page renders one fragment and hands it to the host for chrome.
//
// CSRFToken is injected here rather than left to each caller: two of the three
// pages post forms, it comes from host middleware, and a page that forgot it
// would render a form that silently fails to submit.
// Named renderPage, not page: the history handler has a local `page`
// holding the page NUMBER, and a helper that shadows it compiles into
// something confusing rather than failing.
func renderPage(c *gin.Context, title, name string, data gin.H) {
	if data == nil {
		data = gin.H{}
	}
	data["CSRFToken"] = deps.CSRFToken(c)
	// Set here rather than in each handler: the tab strip is on every store
	// page, and a handler that forgot would drop the host's tabs on one page
	// only — the kind of gap you find by clicking, not by reading.
	data["ExtraTabs"] = extraTabs(c)
	// Named for the OFF state, and read as {{if not .HideTabs}}, so that a
	// missing key produces the default rather than the opt-in: html/template
	// reads an absent field as false, and false here means the strip renders,
	// which is what a host that never set the seam expects. A positive
	// ShowTabs would have made a typo in a template look exactly like a host
	// that asked for the strip to go.
	data["HideTabs"] = deps.SuppressTabs

	var sb strings.Builder
	if err := pageTmpl.ExecuteTemplate(&sb, name, data); err != nil {
		// html/template streams, so a half-rendered page must not go out as a
		// 200 carrying its own top half.
		c.String(500, "this page failed to render")
		return
	}
	deps.RenderPage(c, title, template.HTML(sb.String()))
}
