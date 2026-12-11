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
		"CSRF": "tok", "Name": "kanri",
		"Tabs": []czTab{
			{Key: "name", Label: "Name style", Field: "fx-name", Shape: "name", Count: 1, Items: []czItem{
				{Label: "None", Note: "The site's default look"},
				{Value: "glow-gold", Label: "Gold glow", Class: "fx-glow-gold", Note: "Yours for good", Selected: true},
			}},
			{Key: "titles", Label: "Title", Field: "title", Shape: "title", Count: 1, Items: []czItem{
				{Label: "None", Selected: true},
				{Value: "monsoon", Label: "Monsoon", Rarity: "legendary", Note: "Got 10 Dec 2026"},
			}},
			{Key: "avatar", Label: "Avatar frame", Field: "fx-avatar", Shape: "avatar", Items: []czItem{{Label: "None", Selected: true}}},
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
		`Name style <span class="tab-count">1</span>`,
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
}
