package cosmetics

import (
	"html/template"
	"strings"
	"testing"
)

// The Appearance page's title section: held titles are choices (with "No
// title"), each in its rarity colour; the rest are listed with how to get
// them; the old make-your-own form is gone.
func TestPageDrawsTheTitlePicker(t *testing.T) {
	tmpl, err := template.New("cosmetics").Funcs(tmplFuncs()).ParseFS(tmplFS, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	err = tmpl.ExecuteTemplate(&sb, "cosmetics_page.html", map[string]any{
		"CSRF": "tok", "Name": "kanri",
		"Titles": []titleVM{
			{Slug: "monsoon", Text: "Monsoon", Rarity: "legendary", Held: true, Worn: true},
			{Slug: "kami", Text: "Kami", Rarity: "mythic", Description: "In the store."},
		},
		"WearingTitle": true, "ToCollect": 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	page := sb.String()
	for _, want := range []string{
		`action="/p/cosmetics/wear-title"`,
		`value="monsoon" checked`,
		`title-rarity-legendary">Monsoon`,
		`title-rarity-mythic">Kami`,
		"In the store.",
		`value=""`, // "No title"
	} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(page, "/p/cosmetics/title\"") || strings.Contains(page, "Send to staff") {
		t.Error("the make-your-own title form is still on the page")
	}
}
