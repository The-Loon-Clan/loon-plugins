package pluginapi

import (
	"context"
	"fmt"
	"html/template"
	"strings"
	"testing"

	"github.com/the-loon-clan/loon/core"
)

// No host renderer, no panic, and never nothing. A plugin that trusted this
// seam and got "" back would silently drop the author's name off its own page
// -- a worse failure than a missing colour, and one nobody would attribute to
// a cosmetics contract.
func TestRenderUserTagFallsBackToAPlainLink(t *testing.T) {
	out := string(RenderUserTag(nil, "alice"))
	if !strings.Contains(out, `href="/u/alice"`) || !strings.Contains(out, ">alice<") {
		t.Fatalf("nil core produced %q, want a plain link to the profile", out)
	}
	if RenderUserTag(nil, "") != "" {
		t.Error("an empty name produced markup; there is nobody to link to")
	}
	if RenderUserTag(nil, "   ") != "" {
		t.Error("a whitespace name produced markup")
	}
}

// A username is member-controlled input and this returns template.HTML, which
// tells the caller's template not to escape it. So the escaping has to happen
// here or every plugin that adopts the seam gains an XSS.
func TestPlainUserTagEscapes(t *testing.T) {
	out := string(RenderUserTag(nil, `bob"><script>alert(1)</script>`))
	// `"><` alone is not the tell: the chip legitimately closes its span and
	// opens its link (`"><a`). The injection would be the name's own quote
	// closing an attribute and opening a tag.
	for _, bad := range []string{"<script", `"><script`} {
		if strings.Contains(out, bad) {
			t.Fatalf("unescaped %q survived into %q", bad, out)
		}
	}
	if !strings.Contains(out, "&lt;script") {
		t.Errorf("expected the tag escaped into text, got %q", out)
	}
}

// A host whose renderer returns nothing -- a template error, a name it cannot
// resolve -- must still leave the reader something to click.
func TestAnEmptyHostRenderIsNotTheAnswer(t *testing.T) {
	var fn UserTag = func(string) template.HTML { return "" }
	if got := renderWith(fn, "carol"); !strings.Contains(string(got), `href="/u/carol"`) {
		t.Fatalf("an empty host render produced %q, want the plain fallback", got)
	}
}

// renderWith is RenderUserTag's tail, exercised without a Core: constructing a
// real registry here would test core.Lookup rather than this file.
func renderWith(fn UserTag, name string) template.HTML {
	if fn != nil {
		if out := fn(name); out != "" {
			return out
		}
	}
	return plainUserTag(name)
}

// The one markup definition: every renderer — the host's and the fallback —
// builds through this, so the stylesheet's classes are pinned here.
func TestBuildUserTagMarkup(t *testing.T) {
	linked := string(BuildUserTag(UserTagOptions{Name: "alice"}, "admin", "fx-pulse"))
	for _, want := range []string{
		`<span class="user-tag user-tag--admin user-tag--fx">`,
		`<a class="user-tag__link fx-pulse" href="/u/alice" title="Administrator">alice</a></span>`,
	} {
		if !strings.Contains(linked, want) {
			t.Errorf("linked chip lacks %q:\n%s", want, linked)
		}
	}
	plain := string(BuildUserTag(UserTagOptions{Name: "bob", Plain: true}, "moderator", ""))
	if want := `<span class="user-tag user-tag--mod"><span class="user-tag__link" title="Moderator">bob</span></span>`; plain != want {
		t.Errorf("plain chip = %s\nwant %s", plain, want)
	}
	if strings.Contains(plain, "<a") || strings.Contains(plain, "href") {
		t.Errorf("a plain chip carries a link: %s", plain)
	}
	lg := string(BuildUserTag(UserTagOptions{Name: "x", Size: "lg"}, "", ""))
	if !strings.Contains(lg, `class="user-tag user-tag--member user-tag--lg"`) {
		t.Errorf("large chip = %s", lg)
	}
	for role, slug := range map[string]string{"": "member", "user": "member", "Admin": "admin", "MOD": "mod",
		"contributor": "contributor", "banned": "banned", "disabled": "disabled", "weird": "member"} {
		if got := string(BuildUserTag(UserTagOptions{Name: "n"}, role, "")); !strings.Contains(got, "user-tag--"+slug+`"`) {
			t.Errorf("role %q drew %s, want slug %s", role, got, slug)
		}
	}
	// A name with path characters links to the right profile; markup in a name
	// stays text.
	odd := string(BuildUserTag(UserTagOptions{Name: `a b?c/d<i>`}, "", ""))
	if !strings.Contains(odd, `href="/u/a%20b%3Fc%2Fd%3Ci%3E"`) || strings.Contains(odd, "<i>") {
		t.Errorf("odd name rendered %s", odd)
	}
	if BuildUserTag(UserTagOptions{Name: "  "}, "admin", "") != "" {
		t.Error("a blank name produced markup")
	}
}

// A banned or disabled account keeps its struck-through grey even while it
// wears an effect: the chip carries no effect for it at all. A tinted effect
// sets the name's colour on the link itself, so a class left on the link
// would outrank the wrapper's grey, and a halo or motes would still draw
// round a name moderation has struck out.
func TestBuildUserTagDropsTheEffectForBannedAndDisabled(t *testing.T) {
	for _, role := range []string{"banned", "disabled", "Banned"} {
		for _, o := range []UserTagOptions{{Name: "carol"}, {Name: "carol", Plain: true}, {Name: "carol", Size: "lg"}} {
			got := string(BuildUserTag(o, role, "fx-glow-gold"))
			if strings.Contains(got, "fx-") || strings.Contains(got, "user-tag--fx") {
				t.Errorf("role %q %+v kept the effect: %s", role, o, got)
			}
			if !strings.Contains(got, "user-tag--"+strings.ToLower(role)) || !strings.Contains(got, ">carol<") {
				t.Errorf("role %q %+v lost the name or its role: %s", role, o, got)
			}
		}
	}
	// Every other role still wears it.
	for _, role := range []string{"admin", "mod", "contributor", "member", ""} {
		if got := string(BuildUserTag(UserTagOptions{Name: "carol"}, role, "fx-glow-gold")); !strings.Contains(got, `class="user-tag__link fx-glow-gold"`) {
			t.Errorf("role %q lost its effect: %s", role, got)
		}
	}
}

// UserTagRoleOf spells each core role the way the widget's Role option does,
// so a caller holding the account passes it straight through.
func TestUserTagRoleOf(t *testing.T) {
	for r, want := range map[core.Role]string{
		core.RoleAdmin: "admin", core.RoleMod: "mod", core.RoleContributor: "contributor",
		core.RoleUser: "member", core.RoleBanned: "banned", core.RoleDisabled: "disabled",
	} {
		if got := UserTagRoleOf(r); got != want {
			t.Errorf("UserTagRoleOf(%d) = %q, want %q", r, got, want)
		}
		if NormalizeUserTagRole(UserTagRoleOf(r)) != want {
			t.Errorf("UserTagRoleOf(%d) is not a slug the widget keeps", r)
		}
	}
}

// The host's options-aware renderer wins; the older renderer is only asked for
// the default inline link (it cannot draw the others); the built-in chip covers
// the rest.
func TestRenderUserTagWithOrder(t *testing.T) {
	c := &core.Core{}
	if err := c.Register(UserTagName, UserTag(func(n string) template.HTML { return template.HTML("V1:" + n) })); err != nil {
		t.Fatal(err)
	}
	if got := RenderUserTagWith(c, UserTagOptions{Name: "a"}); got != "V1:a" {
		t.Errorf("default with only the old renderer = %s", got)
	}
	if got := string(RenderUserTagWith(c, UserTagOptions{Name: "a", Plain: true})); strings.HasPrefix(got, "V1:") || !strings.Contains(got, `class="user-tag__link"`) {
		t.Errorf("plain must not use the link-only renderer: %s", got)
	}
	if err := c.Register(UserTagWithName, UserTagWith(func(o UserTagOptions) template.HTML {
		if o.Size == "lg" {
			return "" // a renderer that declines falls through to the chip
		}
		return template.HTML(fmt.Sprintf("V2:%s:%v", o.Name, o.Plain))
	})); err != nil {
		t.Fatal(err)
	}
	if got := RenderUserTagWith(c, UserTagOptions{Name: "a", Plain: true}); got != "V2:a:true" {
		t.Errorf("options renderer not preferred: %s", got)
	}
	if got := RenderUserTag(c, "a"); got != "V2:a:false" {
		t.Errorf("RenderUserTag does not go through the options renderer: %s", got)
	}
	if got := string(RenderUserTagWith(c, UserTagOptions{Name: "a", Size: "lg"})); !strings.Contains(got, "user-tag--lg") {
		t.Errorf("declined render did not fall back to the chip: %s", got)
	}
}

// With no host renderer, the fallback chip takes the role from the caller's
// hint, else from core's user lookup.
func TestUserTagFallbackRole(t *testing.T) {
	lookups := 0
	c := &core.Core{Users: core.NewUsers(core.UsersAdapter{
		GetByUsernameFn: func(_ context.Context, name string) (*core.User, error) {
			lookups++
			if name == "bob" {
				return &core.User{Username: name, Role: core.RoleMod}, nil
			}
			return nil, nil
		},
	})}
	if got := string(RenderUserTagWith(c, UserTagOptions{Name: "bob"})); !strings.Contains(got, "user-tag--mod") {
		t.Errorf("looked-up role not drawn: %s", got)
	}
	if got := string(RenderUserTagWith(c, UserTagOptions{Name: "someone"})); !strings.Contains(got, "user-tag--member") {
		t.Errorf("unknown member: %s", got)
	}
	before := lookups
	if got := string(RenderUserTagWith(c, UserTagOptions{Name: "bob", Role: "admin"})); !strings.Contains(got, "user-tag--admin") {
		t.Errorf("role hint ignored: %s", got)
	}
	if lookups != before {
		t.Error("a role hint still cost a lookup")
	}
}

// The FuncMap pack draws through the same renderer, read at call time.
func TestUserTagFuncs(t *testing.T) {
	var c *core.Core
	fm := UserTagFuncs(func() *core.Core { return c })
	for _, k := range []string{"userTag", "userTagPlain", "userTagRole", "userTagPlainRole", "userTagLg"} {
		if fm[k] == nil {
			t.Fatalf("missing %s", k)
		}
	}
	tpl := template.Must(template.New("t").Funcs(fm).Parse(
		`{{userTag "a"}}|{{userTagPlain "b"}}|{{userTagRole "c" "mod"}}|{{userTagPlainRole "d" "admin"}}|{{userTagLg "e" ""}}`))
	var b strings.Builder
	if err := tpl.Execute(&b, nil); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(b.String(), "|")
	if len(parts) != 5 || !strings.Contains(parts[0], `href="/u/a"`) || strings.Contains(parts[1], "href") ||
		!strings.Contains(parts[2], "user-tag--mod") || !strings.Contains(parts[3], "user-tag--admin") || strings.Contains(parts[3], "href") ||
		!strings.Contains(parts[4], "user-tag--lg") {
		t.Errorf("rendered %q", b.String())
	}
	// The getter is read per call: a Core set after the FuncMap was built is used.
	c = &core.Core{}
	_ = c.Register(UserTagWithName, UserTagWith(func(o UserTagOptions) template.HTML { return "late" }))
	b.Reset()
	_ = template.Must(template.New("u").Funcs(fm).Parse(`{{userTag "z"}}`)).Execute(&b, nil)
	if b.String() != "late" {
		t.Errorf("getter not read at call time: %q", b.String())
	}
}
