package ranks

import (
	"context"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon/core"
)

// membersPlugin is an admin-viewed plugin with real entitlement resolution and
// a users service that knows one member, "nami" (id 42).
func membersPlugin(t *testing.T, role core.Role) (*Plugin, *MemStore, core.EntitlementsService) {
	t.Helper()
	st := NewMemStore()
	st.SetUsername(42, "nami")
	ents := core.NewEntitlements(core.EntitlementsConfig{Store: core.NewMemEntitlementStore()})
	users := core.NewUsers(core.UsersAdapter{
		GetByUsernameFn: func(_ context.Context, name string) (*core.User, error) {
			if strings.EqualFold(name, "nami") {
				return &core.User{ID: 42, Username: "nami", Role: core.RoleUser}, nil
			}
			return nil, nil
		},
	})
	p := &Plugin{
		store: st,
		ents:  &entSync{ents: ents, store: st},
		errs:  core.NewErrorReporter(core.ErrorAdapter{}),
		auth: core.NewAuth(core.AuthAdapter{
			CurrentUserFn: func(*gin.Context) (*core.User, bool) {
				return &core.User{ID: 1, Username: "boss", Role: role}, true
			},
		}),
		core: &core.Core{Users: users},
	}
	return p, st, ents
}

func post(t *testing.T, action func(*gin.Context) (string, error), form url.Values) string {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/admin/p/groups/x", strings.NewReader(form.Encode()))
	c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := action(c); err != nil {
		t.Fatalf("action: %v", err)
	}
	return w.Header().Get("Location")
}

// The tracker beta: a hidden assigned group conferring tracker.access. Adding
// a member grants it at once; removing them takes it away.
func TestAssignedGroupMembershipGrantsAndRevokes(t *testing.T) {
	p, st, ents := membersPlugin(t, core.RoleAdmin)
	g := seedGroup(t, st, &Group{Name: "Trackers", Kind: "assigned", Visible: false, DurationDays: 30,
		Grants: map[string]int64{"tracker.access": 1}})
	id := strconv.Itoa(g.ID)
	ctx := context.Background()

	loc := post(t, func(c *gin.Context) (string, error) { h, err := p.actionAddMember(c); return string(h), err },
		url.Values{"id": {id}, "username": {"Nami"}})
	if !strings.Contains(loc, "ok=1") {
		t.Fatalf("add redirected to %q, want ok", loc)
	}
	if !ents.Has(ctx, 42, "tracker.access") {
		t.Fatal("member added but tracker.access not granted")
	}
	if roster, _ := st.Roster(ctx, []int{g.ID}); len(roster) != 1 || roster[0].UserID != 42 {
		t.Fatalf("roster = %+v, want nami", roster)
	}

	loc = post(t, func(c *gin.Context) (string, error) { h, err := p.actionRemoveMember(c); return string(h), err },
		url.Values{"id": {id}, "user_id": {"42"}})
	if !strings.Contains(loc, "ok=1") {
		t.Fatalf("remove redirected to %q, want ok", loc)
	}
	ents.Invalidate(42)
	if ents.Has(ctx, 42, "tracker.access") {
		t.Fatal("member removed but still holds tracker.access")
	}
	if roster, _ := st.Roster(ctx, []int{g.ID}); len(roster) != 0 {
		t.Fatalf("roster after remove = %+v, want empty", roster)
	}
}

// Handing out an entitlement is authorisation: a mod is refused, and nothing
// is granted.
func TestAddMemberIsAdminOnly(t *testing.T) {
	p, st, ents := membersPlugin(t, core.RoleMod)
	g := seedGroup(t, st, &Group{Name: "Trackers", Kind: "assigned", DurationDays: 30,
		Grants: map[string]int64{"tracker.access": 1}})
	loc := post(t, func(c *gin.Context) (string, error) { h, err := p.actionAddMember(c); return string(h), err },
		url.Values{"id": {strconv.Itoa(g.ID)}, "username": {"nami"}})
	if !strings.Contains(loc, "error=") {
		t.Fatalf("mod add redirected to %q, want an error", loc)
	}
	if ents.Has(context.Background(), 42, "tracker.access") {
		t.Fatal("a mod granted tracker.access")
	}
}

// Only assigned groups: this must not become a free way into a paid tier.
func TestAddMemberRefusesPaidGroups(t *testing.T) {
	p, st, _ := membersPlugin(t, core.RoleAdmin)
	g := seedGroup(t, st, &Group{Name: "Arashi", Kind: "paid", Visible: true, CostPoints: 45000, DurationDays: 30})
	loc := post(t, func(c *gin.Context) (string, error) { h, err := p.actionAddMember(c); return string(h), err },
		url.Values{"id": {strconv.Itoa(g.ID)}, "username": {"nami"}})
	if !strings.Contains(loc, "error=") {
		t.Fatalf("paid add redirected to %q, want an error", loc)
	}
	if roster, _ := st.Roster(context.Background(), []int{g.ID}); len(roster) != 0 {
		t.Fatal("member added to a paid group by hand")
	}
}

// The page shows an assigned group's members, what else it grants, and the
// add/remove controls to an admin only.
func TestGroupsPageShowsAssignedRoster(t *testing.T) {
	p, st, _ := membersPlugin(t, core.RoleAdmin)
	g := seedGroup(t, st, &Group{Name: "Trackers", Kind: "assigned", DurationDays: 30,
		Grants: map[string]int64{"tracker.access": 1}})
	if err := st.AddMember(context.Background(), 42, g.ID, 0); err != nil {
		t.Fatal(err)
	}
	html := renderPage(t, p)
	for _, want := range []string{"<code class=\"ms-1\">tracker.access</code>", "nami",
		`action="/admin/p/groups/add-member"`, `action="/admin/p/groups/remove-member"`,
		// The member is the site's name widget (role looked up through
		// core.Users, since this roster row carries none); the confirm text and
		// the remove button's label stay text.
		`<span class="user-tag user-tag--member"><a class="user-tag__link" href="/u/nami" title="Member">nami</a></span>`,
		`aria-label="Remove nami from Trackers"`} {
		if !strings.Contains(html, want) {
			t.Errorf("admin page missing %q", want)
		}
	}

	mod, st2, _ := membersPlugin(t, core.RoleMod)
	seedGroup(t, st2, &Group{Name: "Trackers", Kind: "assigned", DurationDays: 30})
	if html := renderPage(t, mod); strings.Contains(html, "add-member") {
		t.Error("a mod is handed the add-member control")
	}
}

// A mod must not be able to hand out authorisation by structure: moving an
// ordinary rung under a group that confers tracker.access would grant it to
// every member of the rung, and deleting that group would end the beta.
func TestModCannotRestructureAnAuthorityGroup(t *testing.T) {
	p, st, _ := membersPlugin(t, core.RoleMod)
	trackers := seedGroup(t, st, &Group{Name: "Trackers", Kind: "assigned", Visible: false, DurationDays: 30,
		Grants: map[string]int64{"tracker.access": 1}})
	uploader := seedGroup(t, st, &Group{Name: "Uploader", Kind: "earned", Visible: true, DurationDays: 30})
	ctx := context.Background()

	loc := post(t, func(c *gin.Context) (string, error) { h, err := p.actionUpdate(c); return string(h), err },
		url.Values{"id": {strconv.Itoa(uploader.ID)}, "name": {"Uploader"}, "kind": {"earned"},
			"visible": {"1"}, "parent_id": {strconv.Itoa(trackers.ID)}})
	if !strings.Contains(loc, "error=") {
		t.Fatalf("mod re-parent under Trackers redirected to %q, want an error", loc)
	}
	if g, _ := st.Group(ctx, uploader.ID); g.ParentID != nil {
		t.Fatalf("Uploader was moved under group %d by a mod", *g.ParentID)
	}

	loc = post(t, func(c *gin.Context) (string, error) { h, err := p.actionDelete(c); return string(h), err },
		url.Values{"id": {strconv.Itoa(trackers.ID)}})
	if !strings.Contains(loc, "error=") {
		t.Fatalf("mod delete of Trackers redirected to %q, want an error", loc)
	}
	if _, err := st.Group(ctx, trackers.ID); err != nil {
		t.Fatalf("Trackers deleted by a mod: %v", err)
	}

	// Re-kinding it to paid is ignored, like a mod's visibility change.
	post(t, func(c *gin.Context) (string, error) { h, err := p.actionUpdate(c); return string(h), err },
		url.Values{"id": {strconv.Itoa(trackers.ID)}, "name": {"Trackers"}, "kind": {"paid"}})
	if g, _ := st.Group(ctx, trackers.ID); g.Kind != "assigned" {
		t.Fatalf("mod changed Trackers' kind to %q", g.Kind)
	}
}

// An admin keeps every power over it.
func TestAdminCanDeleteAnAuthorityGroup(t *testing.T) {
	p, st, _ := membersPlugin(t, core.RoleAdmin)
	trackers := seedGroup(t, st, &Group{Name: "Trackers", Kind: "assigned", Visible: false, DurationDays: 30,
		Grants: map[string]int64{"tracker.access": 1}})
	loc := post(t, func(c *gin.Context) (string, error) { h, err := p.actionDelete(c); return string(h), err },
		url.Values{"id": {strconv.Itoa(trackers.ID)}})
	if !strings.Contains(loc, "ok=1") {
		t.Fatalf("admin delete redirected to %q, want ok", loc)
	}
}
