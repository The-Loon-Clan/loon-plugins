package cosmetics

import (
	"html/template"
	"strings"
	"testing"
)

// The Appearance page ("Customize profile"): a preview, a tab per category
// with the owned count, owned items only as store-like cards with None first,
// and one form that saves every tab at once. The make-your-own title form is
// gone.
func TestPageListsWhatYouOwnLikeTheStore(t *testing.T) {
	tmpl, err := template.New("cosmetics").Funcs(tmplFuncs()).ParseFS(tmplFS, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	err = tmpl.ExecuteTemplate(&sb, "cosmetics_page.html", map[string]any{
		"CSRF": "tok", "Name": "alice", "Role": "mod",
		"Tabs": []czTab{
			{Key: "name", Label: "Name style", Field: "fx-name", Shape: "name", Count: 2, Items: []czItem{
				{Label: "None", Note: "The site's default look"},
				{Value: "glow-gold", Label: "Gold glow", Class: "fx-glow-gold", Note: "Yours for good", Selected: true},
				{Value: "aura", Label: "Aura", Class: "fx-aura", Note: "Yours for good"},
			}},
			{Key: "titles", Label: "Title", Field: "title", Shape: "title", Count: 1, Items: []czItem{
				{Label: "None", Selected: true},
				{Value: "monsoon", Label: "Monsoon", Rarity: "legendary", Note: "Got 10 Dec 2026"},
			}},
			{Key: "avatar", Label: "Avatar frame", Field: "fx-avatar", Shape: "avatar", Items: []czItem{{Label: "None", Selected: true}}},
			{Key: "ground", Label: "Background", Field: "fx-profile", Shape: "ground", Count: 1, Items: []czItem{
				{Label: "None", Selected: true},
				{Value: "bg-aurora", Label: "Aurora", Class: "fx-bg-aurora"},
			}},
		},
		"Title":     czItem{},
		"NameClass": "fx-glow-gold",
	})
	if err != nil {
		t.Fatal(err)
	}
	page := sb.String()
	for _, want := range []string{
		`action="/p/cosmetics/save"`,
		`name="fx-name" value="glow-gold" checked`,
		`name="title" value="" checked`,
		`title-rarity-legendary">Monsoon`,
		`Name style <span class="tab-count">2</span>`,
		`Get more in the store`,
		`type="reset"`,
		`Nothing here yet`, // the avatar tab holds nothing yet
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(page, "Send to staff") || strings.Contains(page, "/p/cosmetics/title\"") {
		t.Error("the make-your-own title form is still on the page")
	}

	// Every name preview is the site's name widget with the viewer's role, so
	// it shows what everyone else sees: the worn effect in place of the role
	// colour. The preview at the top and the background cards wear what is
	// on; each name card wears its own effect. Unlinked: they sit in a form.
	wearing := func(class string) string {
		return `<span class="user-tag user-tag--mod user-tag--fx"><span class="user-tag__link ` + class + `" title="Moderator">alice</span></span>`
	}
	for _, want := range []string{
		`<strong class="cz-preview__name" data-cz-show="fx-name" data-cz-chip>` + wearing("fx-glow-gold") + `</strong>`,
		`<span class="fx-preview">` + wearing("fx-glow-gold") + `</span>`,
		`<span class="fx-preview">` + wearing("fx-aura") + `</span>`,
		`<span class="fx-ground fx-bg-aurora"><span class="fx-ground__card">` + wearing("fx-glow-gold") + `</span></span>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks the name widget %q", want)
		}
	}
	if strings.Contains(page, `<a class="user-tag__link`) {
		t.Error("a name preview links away from the form")
	}
	if strings.Contains(page, `cz-preview__name fx-`) || strings.Contains(page, `class="fx-preview fx-glow-gold"`) {
		t.Error("a name preview wears its effect outside the name widget")
	}

	// With nothing worn, the preview is the plain role-coloured chip.
	sb.Reset()
	if err := tmpl.ExecuteTemplate(&sb, "cosmetics_page.html", map[string]any{
		"CSRF": "tok", "Name": "alice", "Role": "mod", "Title": czItem{}, "NameClass": "",
	}); err != nil {
		t.Fatal(err)
	}
	if want := `data-cz-chip><span class="user-tag user-tag--mod"><span class="user-tag__link" title="Moderator">alice</span></span></strong>`; !strings.Contains(sb.String(), want) {
		t.Errorf("the bare preview is not the role-coloured chip; want %s", want)
	}
}
