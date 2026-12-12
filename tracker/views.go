package tracker

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon/core"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

//go:embed templates/*.html
var viewFS embed.FS

// The admin oversight page, as a SlotAdminPage view at /admin/p/tracker.
//
// The host had four separate routes for this — /admin/tracker, /tracker/torrents,
// /tracker/users, /tracker/users/:id — and the survey that started this extraction
// flagged three of them as unreachable from the admin hub, linked only from each
// other. One page with tabs replaces them, and it appears in the hub
// automatically because the hub ranges over registered plugin views.

type adminVM struct {
	Now      time.Time
	Msg      string
	Err      string
	Idle     bool
	Members  []memberVM
	Torrents []*Torrent
	Total    int
}

// memberVM is one oversight row: the plugin's arithmetic, plus the name and
// entitlement the plugin had to ask elsewhere for.
//
// The host got Username and TrackerAccess from a join on `users`. This plugin
// cannot join another schema, and the split turns out to be the honest shape —
// the name comes from core.Users and access is an entitlement, so neither was ever
// really the tracker's data.
type memberVM struct {
	*Aggregate
	// Username is the member's name, drawn by the site's name widget; "" when
	// core.Users could not resolve it, and the row then shows the id instead.
	Username string
	Entitled bool
	Ratio    float64
}

// registerViews publishes the admin page. Templates are already parsed by
// Provision, which needs them for the member pages too.
func (p *Plugin) registerViews(c *core.Core) error {
	return c.RegisterView(core.View{
		Slug: "tracker", Title: "Tracker", Slot: core.SlotAdminPage,
		Description: "Swarm oversight: torrents, and every member's ratio accounting.",
		MinRole:     core.RoleAdmin,
		Nav:         core.NavHint{Group: "Operations"},
		Render: func(gc *gin.Context) (template.HTML, error) {
			return p.renderAdmin(gc.Request.Context(), gc.Query("sort"), gc.Query("msg"), gc.Query("err"))
		},
	})
}

func (p *Plugin) parseTemplates() error {
	// Member names are the site's name widget (role colour, worn name effect,
	// profile link). The getter reads p.core at render, so a page drawn before
	// Provision still gets a correct chip.
	names := pluginapi.UserTagFuncs(func() *core.Core { return p.core })
	t, err := template.New("").Funcs(names).Funcs(template.FuncMap{
		"ts": func(t *time.Time) string {
			if t == nil || t.IsZero() {
				return "—"
			}
			return t.UTC().Format("2006-01-02 15:04")
		},
		// Bytes as a human figure. A tracker page is entirely about byte counts,
		// and raw integers in the billions are unreadable at a glance.
		"bytes": humanBytes,
		// ts takes a *time.Time (the nullable last_seen); ts_at takes a value.
		// Two helpers rather than one that accepts any, because a template that
		// passes the wrong shape should fail at parse rather than print an
		// address.
		"ts_at": func(t time.Time) string {
			if t.IsZero() {
				return "—"
			}
			return t.UTC().Format("2006-01-02 15:04")
		},
		"ratio": func(r float64) string {
			if r == 0 {
				return "—"
			}
			return fmt.Sprintf("%.2f", r)
		},
		// release resolves a torrent's nzb_id to the host's page for it, or ""
		// when there is no release behind this torrent or the host wired no
		// seam. A template branches on the empty string rather than the plugin
		// emitting a dead <a>, so an unlinkable name is plain text.
		//
		// Takes the *int64 straight off the row: nzb_id is nullable, and
		// requiring the template to unwrap it is how a nil gets dereferenced
		// mid-render, which truncates the page at that row.
		"release": func(id *int64) string {
			if id == nil || deps == nil || deps.ReleaseURL == nil {
				return ""
			}
			return deps.ReleaseURL(*id)
		},
		// since borrows the host's relative-time formatting so the tracker's
		// "last seen" and "added" columns read like every other one on the site.
		// Falls back to an absolute stamp rather than failing: a page is more
		// useful with an unfamiliar date format than not at all.
		"since": func(t time.Time) string {
			if t.IsZero() {
				return "—"
			}
			if deps != nil && deps.RelativeTime != nil {
				return deps.RelativeTime(t)
			}
			return t.UTC().Format("2006-01-02 15:04")
		},
	}).ParseFS(viewFS, "templates/*.html")
	if err != nil {
		return err
	}
	p.tmpl = t
	return nil
}

func (p *Plugin) renderAdmin(ctx context.Context, sort, msg, errMsg string) (template.HTML, error) {
	vm := adminVM{Now: time.Now(), Msg: msg, Err: errMsg}

	// The idle case has to be SAID. Provision returns early with no routes when
	// there is no Redis, so without this the page would render an empty table and
	// look like a tracker nobody uses rather than one that cannot run.
	if p.store == nil {
		vm.Idle = true
		return p.exec(vm)
	}

	rows, total, err := p.store.ListTorrents(ctx, 100, 0)
	if err != nil {
		return "", err
	}
	vm.Torrents, vm.Total = rows, total

	aggs, _, err := p.store.ListAggregates(ctx, sort, 100, 0)
	if err != nil {
		return "", err
	}
	for _, a := range aggs {
		row := memberVM{Aggregate: a}
		// Name and entitlement resolved per row, which is an N+1 this page can
		// afford: it is a mod-only oversight table capped at 100, and core.Users
		// caches DisplayName. The alternative — a batch lookup seam — would be
		// machinery for one admin page.
		if p.core.Users != nil {
			// The error is ignored deliberately rather than by accident: a name
			// this page cannot resolve shows as "#<id>" (the template's job, so
			// the placeholder is never drawn as a member's name), which is still
			// a usable oversight row. Failing the whole table because one member
			// lookup hiccuped would be the wrong trade.
			if name, err := p.core.Users.DisplayName(ctx, a.UserID); err == nil && name != "" {
				row.Username = name
			}
		}
		row.Entitled = p.h.gate.Entitled(ctx, a.UserID)
		row.Ratio = Totals{Uploaded: a.Uploaded, Downloaded: a.Downloaded}.Ratio()
		vm.Members = append(vm.Members, row)
	}
	return p.exec(vm)
}

func (p *Plugin) exec(vm adminVM) (template.HTML, error) {
	var sb strings.Builder
	if err := p.tmpl.ExecuteTemplate(&sb, "tracker_admin.html", vm); err != nil {
		return "", err
	}
	return template.HTML(sb.String()), nil
}

// humanBytes renders a byte count at the largest unit that keeps it under 1024.
func humanBytes(n int64) string {
	if n <= 0 {
		return "0 B"
	}
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB"}
	f := float64(n)
	i := 0
	for f >= 1024 && i < len(units)-1 {
		f /= 1024
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d %s", n, units[i])
	}
	return fmt.Sprintf("%.1f %s", f, units[i])
}
