package tickets

import (
	"context"
	"errors"
	"html/template"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon/core"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

// Lifted markup, so executing it is the only proof the data still matches what
// it reads. html/template streams: a field the markup wants and the data lacks
// aborts the render part way through and returns half a page silently.

// Templates bind the markdown seam at Provision, so a test that renders has
// to stand in for it. Deliberately NOT a real markdown renderer: these tests
// are about the markup, and a second sanitiser here would be the very thing
// the seam exists to prevent.
func withTemplates(t *testing.T) {
	t.Helper()
	SetDeps(Deps{Markdown: func(s string) template.HTML { return template.HTML(s) }})
	parseTemplates()
	t.Cleanup(func() { deps = nil })
}

func render1(t *testing.T, name string, data map[string]any) string {
	t.Helper()
	// Bound every time: a previous test's cleanup nils deps while leaving
	// pageTmpl set, and the markdown closure would then deref nil.
	withTemplates(t)
	var sb strings.Builder
	if err := pageTmpl.ExecuteTemplate(&sb, name, data); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	s := sb.String()
	if strings.TrimSpace(s) == "" {
		t.Fatalf("%s rendered empty", name)
	}
	for _, unwanted := range []string{"<!DOCTYPE", "<html", `template "navbar"`, `template "footer"`} {
		if strings.Contains(s, unwanted) {
			t.Errorf("%s carries host chrome it should not: %q", name, unwanted)
		}
	}
	return s
}

func sampleTicket() *SupportTicket {
	return &SupportTicket{
		ID: 7, UserID: 42, Username: "kirisame", Subject: "cannot download",
		Body: "it fails", Status: "open", CreatedAt: time.Now(),
	}
}

func TestSupportPageRenders(t *testing.T) {
	got := render1(t, "support.html", map[string]any{
		"Tickets":    []*SupportTicket{sampleTicket()},
		"EditorHTML": template.HTML(`<div id="md-ed"></div>`),
	})
	for _, want := range []string{"cannot download", `<div id="md-ed">`} {
		if !strings.Contains(got, want) {
			t.Errorf("support page missing %q", want)
		}
	}
}

// The owner-only visibility toggle is GONE (the public-tickets experiment was
// retired 2026-08-16) — owner, stranger and anonymous now render the same
// page, and none of them may see the old toggle. Who can LOAD the page at all
// is ticketVisibleTo's job, tested in tickets_test.go.
func TestTicketPageHasNoVisibilityToggle(t *testing.T) {
	data := func(viewer int) map[string]any {
		return map[string]any{
			"Ticket": sampleTicket(), "Replies": []replyView{},
			"OwnerRole": roleFallback{Name: "user", DisplayName: "user", Color: "secondary"}, "OwnerRoleName": "user",
			"EditorHTML": template.HTML(`<div id="md-ed"></div>`),
			"ViewerID":   viewer,
		}
	}
	for _, viewer := range []int{42, 999, 0} {
		got := render1(t, "support_ticket.html", data(viewer))
		if strings.Contains(got, "/visibility") || strings.Contains(got, "Make public") {
			t.Errorf("viewer %d still sees the retired visibility toggle", viewer)
		}
	}
}

func TestAdminListRenders(t *testing.T) {
	got := render1(t, "admin_tickets.html", map[string]any{
		"Tickets":        []*SupportTicket{sampleTicket()},
		"Total":          1,
		"PaginationHTML": template.HTML(`<nav id="pg"></nav>`),
	})
	if !strings.Contains(got, `<nav id="pg">`) {
		t.Error("admin_tickets.html did not place the host-rendered pager")
	}
	if !strings.Contains(got, "cannot download") {
		t.Error("admin_tickets.html missing the ticket")
	}
	// The row itself opens the ticket, so the name is the widget's no-link
	// form: a profile link inside a clickable row races the row's own click.
	if !strings.Contains(got, `<span class="user-tag__link" title="Member">kirisame</span>`) {
		t.Errorf("the requester is not the plain name chip:\n%s", got)
	}
	if strings.Contains(got, `<a class="user-tag__link`) {
		t.Error("the clickable ticket row carries a profile link inside it")
	}
}

// Every author on a ticket is the site's name widget with THEIR OWN role.
// The page used to paint every staff reply one fixed red and colour a
// member's reply with the ticket OWNER's role whoever wrote it — a third
// palette, separate from the one every other page uses.
func TestTicketThreadDrawsEveryAuthorWithTheirOwnRole(t *testing.T) {
	calls := map[int]int{}
	h := &Handlers{deps: Deps{
		OwnerRole: func(_ context.Context, uid int) (string, error) {
			calls[uid]++
			switch uid {
			case 42:
				return "user", nil
			case 2:
				return "mod", nil
			case 1:
				return "admin", nil
			case 9:
				return "contributor", nil
			}
			return "", errors.New("no such member")
		},
		RoleBadge: func(_ context.Context, role string) any {
			return roleFallback{Name: role, DisplayName: "pill-" + role, Color: "secondary"}
		},
	}}
	ticket := sampleTicket()
	replies := []*TicketReply{
		{ID: 1, TicketID: 7, UserID: 2, Username: "bob", Body: "looking", IsAdmin: true, CreatedAt: time.Now()},
		{ID: 2, TicketID: 7, UserID: 42, Username: "kirisame", Body: "thanks", CreatedAt: time.Now()},
		{ID: 3, TicketID: 7, UserID: 1, Username: "alice", Body: "fixed", IsAdmin: true, CreatedAt: time.Now()},
		// A non-staff reply by somebody who is not the owner. ReplyTicket only
		// lets the owner or staff write one today, but the row names its
		// author, and the page draws that author — not the owner's role.
		{ID: 4, TicketID: 7, UserID: 9, Username: "helper", Body: "me too", CreatedAt: time.Now()},
		{ID: 5, TicketID: 7, UserID: 2, Username: "bob", Body: "closing", IsAdmin: true, CreatedAt: time.Now()},
		// An author the host cannot resolve: the widget looks them up itself.
		{ID: 6, TicketID: 7, UserID: 77, Username: "gone", Body: "?", CreatedAt: time.Now()},
	}
	ownerRole, ownerBadge, views := h.threadAuthors(context.Background(), ticket, replies)
	for uid, n := range calls {
		if n != 1 {
			t.Errorf("author %d resolved %d times; one lookup per distinct author", uid, n)
		}
	}

	got := render1(t, "support_ticket.html", map[string]any{
		"Ticket": ticket, "Replies": views,
		"OwnerRole": ownerBadge, "OwnerRoleName": ownerRole,
		"EditorHTML": template.HTML(""), "ViewerID": 42,
	})
	for _, want := range []string{
		`<span class="user-tag user-tag--member"><a class="user-tag__link" href="/u/kirisame" title="Member">kirisame</a></span>`,
		`<span class="user-tag user-tag--mod"><a class="user-tag__link" href="/u/bob" title="Moderator">bob</a></span>`,
		`<span class="user-tag user-tag--admin"><a class="user-tag__link" href="/u/alice" title="Administrator">alice</a></span>`,
		`<span class="user-tag user-tag--contributor"><a class="user-tag__link" href="/u/helper" title="Contributor">helper</a></span>`,
		`<span class="user-tag user-tag--member"><a class="user-tag__link" href="/u/gone" title="Member">gone</a></span>`,
		"pill-contributor", // the helper's pill is THEIR role, not the owner's
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ticket thread missing %q", want)
		}
	}
	// No name colour of this plugin's own survives: not the inline role
	// colours, not the staff red.
	for _, gone := range []string{`style="color:`, "var(--bs-danger)", "var(--bs-"} {
		if strings.Contains(got, gone) {
			t.Errorf("the ticket page still colours a name itself (%q)", gone)
		}
	}
	// Staff replies are marked by the tag, once each.
	if n := strings.Count(got, ">Staff</span>"); n != 3 {
		t.Errorf("%d Staff tags for three staff replies", n)
	}
}

// The widget is drawn through the host when one is published: the FuncMap
// reads the Core at render, so a host renderer set at Provision is used.
func TestTicketNamesGoThroughTheHostRenderer(t *testing.T) {
	c := &core.Core{}
	if err := c.Register(pluginapi.UserTagWithName, pluginapi.UserTagWith(func(o pluginapi.UserTagOptions) template.HTML {
		return template.HTML(`<b class="host-chip">` + template.HTMLEscapeString(o.Name) + `</b>`)
	})); err != nil {
		t.Fatal(err)
	}
	tagCore = c
	t.Cleanup(func() { tagCore = nil })
	got := render1(t, "admin_tickets.html", map[string]any{
		"Tickets": []*SupportTicket{sampleTicket()}, "Total": 1, "PaginationHTML": template.HTML(""),
	})
	if !strings.Contains(got, `<b class="host-chip">kirisame</b>`) {
		t.Errorf("the host's renderer was not used:\n%s", got)
	}
}

// The empty state is what a fresh install shows, and a range over nothing is
// where a missing {{else}} surfaces.
func TestTicketPagesRenderEmpty(t *testing.T) {
	render1(t, "support.html", map[string]any{
		"Tickets": []*SupportTicket{}, "EditorHTML": template.HTML("")})
	render1(t, "admin_tickets.html", map[string]any{
		"Tickets": []*SupportTicket{}, "Total": 0, "PaginationHTML": template.HTML("")})
}

// The legacy contract must keep working, because loon-demo-site still uses it
// and builds against this working tree. A host that sets BaseData instead of
// RenderPage renders by template NAME from its own directory — so `ready()`
// must accept it, and nothing on the render path may assume the modern seams
// are present.
func TestLegacyContractIsStillAccepted(t *testing.T) {
	t.Cleanup(func() { deps = nil })

	SetDeps(Deps{
		Viewer:     func(*gin.Context) *Viewer { return nil },
		PageOffset: func(p, n int) int { return 0 },
		BaseData:   func(c *gin.Context, extra gin.H) gin.H { return extra },
		Pagination: func(p, n, t int, u string) any { return nil },
	})
	if !deps.ready() {
		t.Fatal("a host on the previous contract is refused — this breaks loon-demo-site")
	}
	// The optional-seam helpers must degrade rather than deref nil.
	if editor(newTicketEditor) != "" || paginate(1, 10, 0, "/x") != "" {
		t.Error("the legacy path should yield empty chrome, not panic or invent markup")
	}

	// And half of each contract is not a contract.
	SetDeps(Deps{
		Viewer:     func(*gin.Context) *Viewer { return nil },
		PageOffset: func(p, n int) int { return 0 },
		BaseData:   func(c *gin.Context, extra gin.H) gin.H { return extra },
	})
	if deps.ready() {
		t.Error("a half-wired host was accepted; it would render some pages and blank others")
	}
}
