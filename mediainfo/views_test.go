package mediainfo

import (
	"strings"
	"testing"
	"time"

	"github.com/the-loon-clan/loon/core"
)

// Every contributor is drawn by the site's username widget, the chip a member
// has on every other page; the placeholder for an unresolved name is plain,
// because it names nobody. The widget's data is built the way the handler
// builds it, keys and all, since html/template only finds a missing field when
// the page is drawn.
func TestContributorsAreTheSiteUsernameWidget(t *testing.T) {
	tmpl, err := parseTemplates(func() *core.Core { return nil })
	if err != nil {
		t.Fatalf("templates: %v", err)
	}
	var sb strings.Builder
	if err := tmpl.ExecuteTemplate(&sb, "mediainfo_widget.html", map[string]any{
		"CSRF": "tok", "ReleaseID": int64(7), "Back": "/release/7",
		"Reports": []reportVM{
			{ID: 1, Author: "Alice", Named: true, When: time.Now(), Summary: "HEVC"},
			{ID: 2, Author: "a member", When: time.Now()},
		},
		"Shots": []shotVM{
			{ID: 3, URL: "/s/1.png", Author: "Alice", Named: true},
			{ID: 4, URL: "/s/2.png", Author: "a member"},
		},
		"CanPost": true, "Mine": "", "Max": rawMax, "ShotsLeft": 2, "Err": "",
	}); err != nil {
		t.Fatalf("mediainfo_widget.html: %v", err)
	}
	out := sb.String()

	chip := `<span class="user-tag user-tag--member"><a class="user-tag__link" href="/u/Alice" title="Member">Alice</a></span>`
	for _, want := range []string{
		`<span class="mi__author">` + chip,       // a report's author
		`<span class="small text-muted">` + chip, // a screenshot's, inside the muted span
		`<strong class="mi__author">a member</strong>`,
		`<span class="small text-muted">a member</span>`,
		`alt="Screenshot posted by Alice"`, // an attribute stays text
	} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered widget lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, `href="/u/a`) {
		t.Error("the placeholder was drawn as a member's name")
	}
}
