// usertag.go is the one place a plugin asks the host to draw a username.
//
// WHY IT EXISTS. A member's cosmetics -- name effect, role colour, the link to
// their profile -- reach every listing the HOST draws, because the host has a
// `user-tag` partial and uses it. A plugin fragment does not use host
// templates: each plugin parses its own set, deliberately, so what a username
// LOOKS like stays the host's decision rather than eighteen plugins' decision.
//
// The consequence was that every plugin either reinvented the chip or did
// without. Counted on 23 Aug 2026: eighteen plugins render a username and four
// applied the effects, by four DIFFERENT mechanisms -- forum with four template
// funcs over a package-level Core, comments by resolving a class into its view
// model, playlists through a callback in its own Deps that only it declares,
// cosmetics on its own page. The other fourteen showed a plain name, so a
// member who bought a name effect saw it in some places and not others with no
// pattern they could learn.
//
// This is the seam playlists already had, moved somewhere every plugin can
// reach. It needs NO per-plugin wiring by the host: like the cosmetics helpers
// beside it, the call takes the Core and finds its own way.
package pluginapi

import (
	"context"
	"html/template"
	"net/url"
	"strings"
	"time"

	"github.com/the-loon-clan/loon/core"
)

// UserTagName is the Core extension-registry key under which a host publishes
// its username renderer.
const UserTagName = "usertag.render"

// UserTag renders one member's name as this host draws it: role colour, any
// equipped name effect, and a link to their profile.
//
// A FUNC and not a string, for the reason IconCatalogue is: the answer changes
// when the member equips something, and a value read once at Provision would
// draw yesterday's cosmetics for the life of the process.
type UserTag func(name string) template.HTML

// UserTagRenderer resolves the host's renderer, if it published one.
func UserTagRenderer(c *core.Core) (UserTag, bool) {
	if c == nil {
		return nil, false
	}
	v, ok := c.Lookup(UserTagName)
	if !ok {
		return nil, false
	}
	switch fn := v.(type) {
	case UserTag:
		return fn, true
	// The bare signature too, the way Icons tolerates func() []string: a
	// Lookup asserts on the EXACT type, so a named type and its underlying
	// type are two different registrations.
	case func(string) template.HTML:
		return UserTag(fn), true
	}
	return nil, false
}

// RenderUserTag is the call a plugin makes. Never fails, never panics, and
// always returns something a reader can click.
//
// THE FALLBACK IS THE POINT, not an afterthought. A host that publishes no
// renderer -- or one whose template errors -- still gets the chip, built here
// by BuildUserTag from core's user lookup and the worn effect (and with no Core
// at all, a member-coloured chip: the information without the decoration). The
// alternative, returning "", makes a plugin that trusted this seam silently
// drop the author's name off its own page, which is a worse failure than a
// missing colour and one nobody would attribute to a cosmetics contract.
//
// New code should prefer RenderUserTagWith or, in templates, UserTagFuncs.
func RenderUserTag(c *core.Core, name string) template.HTML {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	// One path for every name: the options-aware renderer, then this host's
	// older one, then the built-in chip (see RenderUserTagWith).
	return RenderUserTagWith(c, UserTagOptions{Name: name})
}

// plainUserTag is the no-host, no-cosmetics form. Escaped by hand because it is
// assembled as a string: a username is member-controlled input, and the whole
// value of this function is that it is safe to drop into any plugin's markup.
func plainUserTag(name string) template.HTML {
	safeText := template.HTMLEscapeString(name)
	safeHref := template.HTMLEscapeString("/u/" + name)
	return template.HTML(`<a class="user-tag__link" href="` + safeHref + `">` + safeText + `</a>`)
}

// ---------------------------------------------------------------------------
// One widget for every name (2026-12-11).
//
// The seam above takes only a name and always draws a link, which is why most
// plugins never adopted it: a forum row is already one big <a>, a post card
// wants a heading-sized name, and a listing that JOINed the role should not pay
// a lookup per name. So each plugin drew names its own way, with its own role
// colours, and a member's bought name effect showed in some places and not
// others. UserTagOptions carries what those places need, BuildUserTag is the
// one definition of the markup, and UserTagFuncs is how a plugin adopts it with
// a single FuncMap merge.
//
// THE COLOUR RULE lives in the host's stylesheet, keyed by the classes
// BuildUserTag emits: the role sets the ink (user-tag--<role>); a worn name
// effect REPLACES it (user-tag--fx: the member ink, operator decision
// 2026-12-11), and a tinted effect brings its own colour on top. Plugins draw
// no name colours of their own.
// ---------------------------------------------------------------------------

// UserTagOptions describes one name to draw.
type UserTagOptions struct {
	// Name is the member's username, as stored.
	Name string
	// Role is an optional hint the caller already holds — "admin", "mod",
	// "contributor", "banned", "disabled" or "member" (also "user",
	// "administrator", "moderator"). Empty: the renderer looks the member up.
	Role string
	// Plain draws the name without a link, for a name inside an element that
	// is already a link (a whole-row <a>, a dropdown toggle).
	Plain bool
	// Size is "" for an inline name, or "lg" for a heading-sized one (a post
	// card, a profile header).
	Size string
}

// UserTagWithName is the registry key for a host renderer that understands
// UserTagOptions. A host may publish both this and UserTagName.
const UserTagWithName = "usertag.render.with"

// UserTagWith renders one name as the host draws it, honouring the options.
type UserTagWith func(UserTagOptions) template.HTML

// UserTagWithRenderer resolves the host's options-aware renderer, if any.
func UserTagWithRenderer(c *core.Core) (UserTagWith, bool) {
	if c == nil {
		return nil, false
	}
	v, ok := c.Lookup(UserTagWithName)
	if !ok {
		return nil, false
	}
	switch fn := v.(type) {
	case UserTagWith:
		return fn, true
	case func(UserTagOptions) template.HTML:
		return UserTagWith(fn), true
	}
	return nil, false
}

// RenderUserTagWith draws one name. Same promise as RenderUserTag: never
// fails, never panics, never drops the name. The order is the host's
// options-aware renderer; then, for the default inline link, the host's older
// renderer (a host that only publishes that one); then BuildUserTag here, with
// the role from the hint or core's user lookup and the effect from NameClass —
// the same markup, so a host that wires nothing still gets a correct chip.
func RenderUserTagWith(c *core.Core, o UserTagOptions) template.HTML {
	o.Name = strings.TrimSpace(o.Name)
	if o.Name == "" {
		return ""
	}
	if fn, ok := UserTagWithRenderer(c); ok && fn != nil {
		if out := fn(o); out != "" {
			return out
		}
	}
	if !o.Plain && o.Size == "" {
		if fn, ok := UserTagRenderer(c); ok && fn != nil {
			if out := fn(o.Name); out != "" {
				return out
			}
		}
	}
	role := o.Role
	if role == "" {
		role = lookupUserTagRole(c, o.Name)
	}
	return BuildUserTag(o, role, NameClass(c, o.Name))
}

// lookupUserTagRole asks core's user service for the member's role; "member"
// when there is no core, no service, or no such member.
func lookupUserTagRole(c *core.Core, name string) string {
	if c == nil || c.Users == nil {
		return "member"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	u, err := c.Users.GetByUsername(ctx, name)
	if err != nil || u == nil {
		return "member"
	}
	return UserTagRoleOf(u.Role)
}

// UserTagRoleOf names a core role the way UserTagOptions.Role spells it, for a
// caller that holds the member's account and so need not pay the widget's
// lookup.
func UserTagRoleOf(r core.Role) string {
	switch {
	case r >= core.RoleAdmin:
		return "admin"
	case r >= core.RoleMod:
		return "mod"
	case r >= core.RoleContributor:
		return "contributor"
	case r == core.RoleBanned:
		return "banned"
	case r == core.RoleDisabled:
		return "disabled"
	}
	return "member"
}

// NormalizeUserTagRole maps a role name to the slug the stylesheet knows:
// admin, mod, contributor, banned, disabled or member.
func NormalizeUserTagRole(role string) string {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "admin", "administrator", "owner", "superadmin":
		return "admin"
	case "mod", "moderator", "staff":
		return "mod"
	case "contributor", "uploader":
		return "contributor"
	case "banned":
		return "banned"
	case "disabled":
		return "disabled"
	}
	return "member"
}

func userTagRoleLabel(slug string) string {
	switch slug {
	case "admin":
		return "Administrator"
	case "mod":
		return "Moderator"
	case "contributor":
		return "Contributor"
	case "banned":
		return "Banned"
	case "disabled":
		return "Disabled"
	}
	return "Member"
}

// BuildUserTag is THE markup for a name — the one definition every renderer
// uses, the host's included, so two renderers cannot drift:
//
//	<span class="user-tag user-tag--<role>[ user-tag--fx][ user-tag--lg]">
//	  <a class="user-tag__link[ fx-<slug>]" href="/u/<name>" title="<role>">name</a>
//	</span>
//
// (a <span class="user-tag__link …"> instead of the <a> when Plain). role is
// normalised; fxClass is the worn name effect's class or "". The name is
// escaped and the link path-escaped here, because the result is template.HTML.
//
// A banned or disabled account is drawn without its effect, whatever it wears:
// its name is struck through in grey, and a bought glow on that would read as
// an endorsement the moderation has withdrawn. Dropped here, in the markup,
// because a tinted effect sets the name's colour on the link itself and would
// otherwise outrank the grey the wrapper sets.
func BuildUserTag(o UserTagOptions, role, fxClass string) template.HTML {
	name := strings.TrimSpace(o.Name)
	if name == "" {
		return ""
	}
	slug := NormalizeUserTagRole(role)
	outer := "user-tag user-tag--" + slug
	inner := "user-tag__link"
	if slug == "banned" || slug == "disabled" {
		fxClass = ""
	}
	if fxClass = strings.TrimSpace(fxClass); fxClass != "" {
		outer += " user-tag--fx"
		inner += " " + fxClass
	}
	if o.Size == "lg" {
		outer += " user-tag--lg"
	}
	var b strings.Builder
	b.WriteString(`<span class="`)
	b.WriteString(template.HTMLEscapeString(outer))
	b.WriteString(`">`)
	if o.Plain {
		b.WriteString(`<span class="`)
	} else {
		b.WriteString(`<a class="`)
	}
	b.WriteString(template.HTMLEscapeString(inner))
	b.WriteString(`"`)
	if !o.Plain {
		b.WriteString(` href="/u/`)
		b.WriteString(template.HTMLEscapeString(url.PathEscape(name)))
		b.WriteString(`"`)
	}
	b.WriteString(` title="`)
	b.WriteString(userTagRoleLabel(slug))
	b.WriteString(`">`)
	b.WriteString(template.HTMLEscapeString(name))
	if o.Plain {
		b.WriteString(`</span></span>`)
	} else {
		b.WriteString(`</a></span>`)
	}
	return template.HTML(b.String())
}

// UserTagFuncs is the template-function pack a plugin merges into its FuncMap
// to draw every name through the one renderer:
//
//	{{userTag .Name}}                 linked chip, role looked up
//	{{userTagPlain .Name}}            no link (inside an existing <a>)
//	{{userTagRole .Name .Role}}       linked, with a role the row already has
//	{{userTagPlainRole .Name .Role}}  no link, with a role
//	{{userTagLg .Name .Role}}         heading-sized, linked ("" role = look up)
//
// It takes a getter because a plugin builds its FuncMap before core.Boot hands
// it the Core; the getter is read on every call.
func UserTagFuncs(getCore func() *core.Core) template.FuncMap {
	get := func() *core.Core {
		if getCore == nil {
			return nil
		}
		return getCore()
	}
	return template.FuncMap{
		"userTag": func(name string) template.HTML {
			return RenderUserTagWith(get(), UserTagOptions{Name: name})
		},
		"userTagPlain": func(name string) template.HTML {
			return RenderUserTagWith(get(), UserTagOptions{Name: name, Plain: true})
		},
		"userTagRole": func(name, role string) template.HTML {
			return RenderUserTagWith(get(), UserTagOptions{Name: name, Role: role})
		},
		"userTagPlainRole": func(name, role string) template.HTML {
			return RenderUserTagWith(get(), UserTagOptions{Name: name, Role: role, Plain: true})
		},
		"userTagLg": func(name, role string) template.HTML {
			return RenderUserTagWith(get(), UserTagOptions{Name: name, Role: role, Size: "lg"})
		},
	}
}
