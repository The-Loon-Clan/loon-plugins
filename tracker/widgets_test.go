package tracker

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon/core"
)

// widgetsFor registers the tracker's widgets on a bare core whose viewer is
// user 7, entitled or not, with a passkey and a torrent so every widget has
// something it COULD show.
func widgetsFor(t *testing.T, entitled bool) (*core.Core, *gin.Context) {
	t.Helper()
	ctx := context.Background()
	m := NewMemStore()
	if err := m.SetPasskey(ctx, 7, "pk7"); err != nil {
		t.Fatal(err)
	}
	if err := m.UpsertTorrent(ctx, &Torrent{InfoHash: strings.Repeat("a", 40), Name: "x", Size: 1, InfoBytes: []byte("x")}); err != nil {
		t.Fatal(err)
	}
	if err := m.ApplyAnnounceDelta(ctx, 7, strings.Repeat("a", 40), 10, 5, 0, true); err != nil {
		t.Fatal(err)
	}
	c := &core.Core{Auth: core.NewAuth(core.AuthAdapter{
		CurrentUserFn: func(*gin.Context) (*core.User, bool) { return &core.User{ID: 7, Role: core.RoleUser}, true },
	})}
	gate := Gate{
		Entitled: func(context.Context, int64) bool { return entitled },
		Active:   func(context.Context, int64) bool { return true },
	}
	p := &Plugin{core: c, store: m, cfg: Config{SiteURL: "https://example.test"}}
	p.h = NewHandlers(m, nil, gate, c.Auth, p.cfg.SiteURL)
	p.registerWidgets(c)

	gc, _ := gin.CreateTestContext(httptest.NewRecorder())
	gc.Request = httptest.NewRequest("GET", "/profile", nil)
	return c, gc
}

// A member outside the tracker's group sees none of it: not the swarm, not an
// "Open the tracker" link that would bounce them, and not an announce URL
// left over from before they were removed.
func TestTrackerWidgetsAreForEntitledMembersOnly(t *testing.T) {
	c, gc := widgetsFor(t, false)
	for _, w := range c.Widgets() {
		if w.Public {
			t.Errorf("widget %q is Public: anonymous viewers would be offered tracker data", w.Slug)
		}
		html, err := w.Render(gc)
		if err != nil {
			t.Fatalf("%s: %v", w.Slug, err)
		}
		if html != "" {
			t.Errorf("widget %q rendered for a member without tracker.access: %q", w.Slug, html)
		}
	}
}

func TestTrackerWidgetsRenderForEntitledMembers(t *testing.T) {
	c, gc := widgetsFor(t, true)
	w, ok := c.WidgetBySlug("tracker-announce")
	if !ok {
		t.Fatal("tracker-announce not registered")
	}
	html, err := w.Render(gc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(html), "https://example.test/api/tracker/announce/pk7") {
		t.Errorf("entitled member's announce widget = %q, want their announce URL", html)
	}
	if w, _ := c.WidgetBySlug("tracker-swarm"); w.Render != nil {
		if html, _ := w.Render(gc); html == "" {
			t.Error("entitled member's swarm widget rendered nothing")
		}
	}
}
