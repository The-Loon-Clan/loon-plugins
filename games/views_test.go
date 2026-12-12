package games

import (
	"strings"
	"testing"
)

// The last winner is resolved from the stored winner's id and drawn by the
// site's username widget, the chip they have on every other page. Two things
// stay plain: the "member #N" placeholder, which names no account, and the
// winner named in the "filled" notice, which comes back from the redirect's
// query string where anyone can write any name.
func TestPotNamesTheWinnerWithTheSiteWidget(t *testing.T) {
	tmpl := testTemplates(t)
	render := func(vm potVM) string {
		t.Helper()
		var sb strings.Builder
		if err := tmpl.ExecuteTemplate(&sb, "pot.html", vm); err != nil {
			t.Fatalf("pot.html: %v", err)
		}
		return sb.String()
	}

	won := render(potVM{Target: 100, LastWinnerName: "Alice", LastWinnerNamed: true, LastWinnings: 40})
	if !strings.Contains(won, `<span class="user-tag user-tag--member"><a class="user-tag__link" href="/u/Alice" title="Member">Alice</a></span>`) {
		t.Errorf("the winner is not the site's username chip:\n%s", won)
	}

	gone := render(potVM{Target: 100, LastWinnerName: "member #12", LastWinnings: 40})
	if !strings.Contains(gone, "<strong>member #12</strong>") || strings.Contains(gone, "user-tag") {
		t.Errorf("the placeholder was drawn as a member's name:\n%s", gone)
	}

	forged := render(potVM{Target: 100, Msg: "filled", Pts: 5, Won: 40, Who: "Bob"})
	if strings.Contains(forged, "user-tag") || strings.Contains(forged, `href="/u/Bob"`) {
		t.Errorf("a name from the query string was drawn as a member:\n%s", forged)
	}
	if !strings.Contains(forged, "Bob takes 40 points") {
		t.Errorf("the notice lost its sentence:\n%s", forged)
	}
}
