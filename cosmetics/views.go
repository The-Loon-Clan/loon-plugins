package cosmetics

import (
	"bytes"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

// czItem is one choice on the Appearance page: an owned effect or title, or
// "None".
type czItem struct {
	Value    string // the slug, "" for None
	Label    string
	Class    string // the effect's class for the preview
	Rarity   string // titles only
	Note     string // "Got 3 Dec 2026", "Yours until 9 Jan 2027"
	Tinted   bool
	Animated bool
	Selected bool
}

// czTab is one category of the Appearance page (operator, 2026-12-10: "list
// what you have, but like the store"). Field is the form field the choice is
// saved under: "fx-<slot>" for an effect slot, "title" for the worn title.
type czTab struct {
	Key, Label, Field string
	// Shape is how a card previews: name (the member's name), title, avatar,
	// ground.
	Shape string
	Items []czItem // None first, then what the member owns
	Count int      // owned, for the tab's count
}

func (p *Plugin) page(c *gin.Context) (template.HTML, error) {
	u, ok := p.core.Auth.CurrentUser(c)
	if !ok || u == nil {
		c.Redirect(http.StatusSeeOther, "/login")
		return "", nil
	}
	ctx := c.Request.Context()

	owned, err := p.st.OwnedBy(ctx, u.ID)
	if err != nil {
		return "", err
	}
	have := make(map[string]Owned, len(owned))
	for _, o := range owned {
		have[o.Slug] = o
	}

	worn := map[string]string{}
	for _, slot := range pluginapi.Slots {
		w, err := p.st.EquippedBy(ctx, u.ID, slot)
		if err != nil {
			return "", err
		}
		worn[slot] = w
	}

	effectTab := func(slot, key, label, shape string) czTab {
		t := czTab{Key: key, Label: label, Field: "fx-" + slot, Shape: shape}
		t.Items = append(t.Items, czItem{Label: "None", Note: "The site's default look", Selected: worn[slot] == ""})
		for _, e := range pluginapi.EffectsFor(slot) {
			o, mine := have[e.Slug]
			if !mine {
				continue
			}
			note := "Yours for good"
			if o.ExpiresAt != nil {
				note = "Yours until " + o.ExpiresAt.Format("2 Jan 2006")
			} else if !o.GrantedAt.IsZero() {
				note = "Got " + o.GrantedAt.Format("2 Jan 2006")
			}
			t.Items = append(t.Items, czItem{
				Value: e.Slug, Label: e.Label, Class: pluginapi.EffectClass(e.Slug),
				Note: note, Tinted: e.Tinted, Animated: e.Animated, Selected: worn[slot] == e.Slug,
			})
			t.Count++
		}
		return t
	}

	titles, err := p.st.ListTitles(ctx, false)
	if err != nil {
		return "", err
	}
	held, err := p.st.HeldTitles(ctx, u.ID)
	if err != nil {
		return "", err
	}
	wornTitle, err := p.st.WornTitle(ctx, u.ID)
	if err != nil {
		return "", err
	}
	titleTab := czTab{Key: "titles", Label: "Title", Field: "title", Shape: "title"}
	titleTab.Items = append(titleTab.Items, czItem{Label: "None", Note: "No title under your name", Selected: wornTitle == ""})
	var wearing czItem
	for _, d := range titles {
		h, mine := held[d.Slug]
		if !mine {
			continue
		}
		it := czItem{Value: d.Slug, Label: d.Text, Rarity: d.Rarity,
			Note: "Got " + h.GrantedAt.Format("2 Jan 2006"), Selected: d.Slug == wornTitle}
		if it.Selected {
			wearing = it
		}
		titleTab.Items = append(titleTab.Items, it)
		titleTab.Count++
	}

	tabs := []czTab{
		effectTab(pluginapi.SlotName, "name", "Name style", "name"),
		titleTab,
		effectTab(pluginapi.SlotTitle, "title-style", "Title style", "title"),
		effectTab(pluginapi.SlotAvatar, "avatar", "Avatar frame", "avatar"),
		effectTab(pluginapi.SlotProfile, "ground", "Background", "ground"),
	}
	cls := func(slot string) string {
		if worn[slot] == "" {
			return ""
		}
		return pluginapi.EffectClass(worn[slot])
	}

	return p.render("cosmetics_page.html", map[string]any{
		"CSRF": pluginapi.CSRFToken(p.core, c),
		// The viewer's OWN name in every preview, because a swatch of the word
		// "Sparkle" tells you nothing about what your name will look like — and
		// the length of a name is most of how an effect reads.
		"Name": u.Username,
		// The role, because every name preview is the site's name widget:
		// the role colour with no effect, the member colour once one is worn
		// (or the effect's own, for a tinted one) — what everyone else sees.
		"Role":        pluginapi.UserTagRoleOf(u.Role),
		"Tabs":        tabs,
		"Title":       wearing,
		"NameClass":   cls(pluginapi.SlotName),
		"TitleClass":  cls(pluginapi.SlotTitle),
		"AvatarClass": cls(pluginapi.SlotAvatar),
		"GroundClass": cls(pluginapi.SlotProfile),
		"Err":         c.Query("err"),
		"Saved":       c.Query("saved") == "1",
	})
}

// save applies every choice on the Appearance page at once: each effect slot
// and the worn title. Each is checked against what the member holds by the
// store (Equip and WearTitle refuse anything else), so a forged value changes
// nothing.
func (p *Plugin) save(c *gin.Context) (template.HTML, error) {
	u, ok := p.core.Auth.CurrentUser(c)
	if !ok || u == nil {
		c.Redirect(http.StatusSeeOther, "/login")
		return "", nil
	}
	ctx := c.Request.Context()
	refused := false
	for _, slot := range pluginapi.Slots {
		v, sent := c.GetPostForm("fx-" + slot)
		if !sent {
			continue
		}
		ok, err := p.st.Equip(ctx, u.ID, slot, strings.TrimSpace(v))
		if err != nil {
			return "", err
		}
		refused = refused || !ok
	}
	if v, sent := c.GetPostForm("title"); sent {
		ok, err := p.st.WearTitle(ctx, u.ID, strings.TrimSpace(v))
		if err != nil {
			return "", err
		}
		refused = refused || !ok
	}
	if refused {
		c.Redirect(http.StatusSeeOther, pagePath+"?err=notowned")
		return "", nil
	}
	c.Redirect(http.StatusSeeOther, pagePath+"?saved=1")
	return "", nil
}

// equip puts one on or takes it off.
func (p *Plugin) equip(c *gin.Context) (template.HTML, error) {
	u, ok := p.core.Auth.CurrentUser(c)
	if !ok || u == nil {
		c.Redirect(http.StatusSeeOther, "/login")
		return "", nil
	}
	fail := func(key string) (template.HTML, error) {
		c.Redirect(http.StatusSeeOther, pagePath+"?err="+key)
		return "", nil
	}
	slot := strings.TrimSpace(c.PostForm("slot"))
	slug := strings.TrimSpace(c.PostForm("slug"))
	if !knownSlot(slot) {
		return fail("unknown")
	}
	// Empty is "take it off" and is always allowed. Anything else is checked
	// against the catalogue AND against the slot here, and against OWNERSHIP in
	// the statement — so a forged post can neither store an effect that does
	// not exist nor put an avatar frame on somebody's username.
	if slug != "" {
		e, ok := pluginapi.EffectBySlug(slug)
		if !ok || !e.FitsSlot(slot) {
			return fail("unknown")
		}
	}
	done, err := p.st.Equip(c.Request.Context(), u.ID, slot, slug)
	switch {
	case err != nil:
		return fail("failed")
	case !done && slug != "":
		// The statement wrote nothing, which means they do not own it (or it
		// lapsed between the page rendering and the click). Said plainly: this
		// is the one refusal a member can act on.
		return fail("notowned")
	}
	// The ON leg only — see events.go on why taking one off announces nothing.
	if slug != "" {
		p.emit(c.Request.Context(), EventEquipped, u.ID, Equipped{Slot: slot, Slug: slug})
	}
	c.Redirect(http.StatusSeeOther, pagePath)
	return "", nil
}

// knownSlot refuses anything the contract does not name.
func knownSlot(slot string) bool {
	for _, s := range pluginapi.Slots {
		if s == slot {
			return true
		}
	}
	return false
}

// wearTitle puts a held title on, or takes the title off (an empty slug).
func (p *Plugin) wearTitle(c *gin.Context) (template.HTML, error) {
	u, ok := p.core.Auth.CurrentUser(c)
	if !ok || u == nil {
		c.Redirect(http.StatusSeeOther, "/login")
		return "", nil
	}
	ok, err := p.st.WearTitle(c.Request.Context(), u.ID, strings.TrimSpace(c.PostForm("slug")))
	if err != nil {
		return "", err
	}
	if !ok {
		c.Redirect(http.StatusSeeOther, pagePath+"?err=nottitle")
		return "", nil
	}
	c.Redirect(http.StatusSeeOther, pagePath+"#titles")
	return "", nil
}

func (p *Plugin) render(name string, data any) (template.HTML, error) {
	var buf bytes.Buffer
	if err := p.tmpl.ExecuteTemplate(&buf, name, data); err != nil {
		return "", err
	}
	return template.HTML(buf.String()), nil
}

func tmplFuncs() template.FuncMap {
	return template.FuncMap{
		// nameChip is the member's name as the site's name widget draws it,
		// wearing the effect class given rather than the one they have on:
		// each preview is "your name, with THIS". Unlinked, because every
		// preview sits inside the form, where a profile link would take the
		// member off the page in the middle of choosing.
		"nameChip": func(name, role, fxClass string) template.HTML {
			return pluginapi.BuildUserTag(pluginapi.UserTagOptions{Name: name, Plain: true}, role, fxClass)
		},
		"date": func(t *time.Time) string {
			if t == nil {
				return ""
			}
			return t.Format("2 Jan 2006")
		},
		// The site's own relative-time helper is not reachable from a plugin's
		// template set, so this is the small version — enough for a queue where
		// the only question is "how long has this been sitting here".
		"ago": func(t time.Time) string {
			d := time.Since(t)
			switch {
			case d < time.Minute:
				return "just now"
			case d < time.Hour:
				return strconv.Itoa(int(d.Minutes())) + "m ago"
			case d < 24*time.Hour:
				return strconv.Itoa(int(d.Hours())) + "h ago"
			case d < 7*24*time.Hour:
				return strconv.Itoa(int(d.Hours()/24)) + "d ago"
			default:
				return t.Format("2 Jan 2006")
			}
		},
		// The first letter of a name, for the avatar-frame previews. A plugin
		// template set has no access to the host's initials helper, and one
		// character is all a 64px circle holds.
		"firstRune": func(s string) string {
			for _, r := range s {
				return strings.ToUpper(string(r))
			}
			return "?"
		},
	}
}
