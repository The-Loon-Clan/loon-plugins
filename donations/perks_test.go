package donations

import (
	"strings"
	"testing"
)

// A host that never configured donate_perks_live promises nothing: every perk
// card says Coming soon and no line claims perks are granted automatically.
func TestPerksDefaultToComingSoon(t *testing.T) {
	out := testRenderDonate(t, false, "help_donate.html", donatePageFixture())
	if n := strings.Count(out, `class="perk-soon"`); n != len(donorPerkKeys) {
		t.Errorf("Coming soon pills = %d, want %d (one per perk)", n, len(donorPerkKeys))
	}
	if strings.Contains(out, "granted automatically") {
		t.Error("page claims perks are granted automatically while none are live")
	}
	if strings.Contains(out, "Donator title") {
		t.Error("login tip still promises a Donator title")
	}
}

// With only bonus points live, that card loses its pill and the copy says the
// rest are not live yet.
func TestPerksLiveDropsThePill(t *testing.T) {
	vm := donatePageFixture()
	vm.PerksLive = map[string]bool{"points": true}
	vm.AnyPerkLive = true
	out := testRenderDonate(t, false, "help_donate.html", vm)

	if n := strings.Count(out, `class="perk-soon"`); n != len(donorPerkKeys)-1 {
		t.Errorf("Coming soon pills = %d, want %d", n, len(donorPerkKeys)-1)
	}
	if !strings.Contains(out, `<div class="perk-title">Bonus Points</div>`) {
		t.Error("Bonus Points card still carries a Coming soon pill")
	}
}

// Every perk live: no pills.
func TestPerksAllLive(t *testing.T) {
	vm := donatePageFixture()
	vm.PerksLive = map[string]bool{}
	for _, k := range donorPerkKeys {
		vm.PerksLive[k] = true
	}
	vm.AnyPerkLive, vm.AllPerksLive = true, true
	out := testRenderDonate(t, false, "help_donate.html", vm)
	if strings.Contains(out, `class="perk-soon"`) {
		t.Error("a pill rendered with every perk live")
	}
	// The note under the perks (none-live / partly-live / all-live wording)
	// was removed 2026-12-11 (operator); the pills alone say what is live.
}

func TestNormalizePerksLive(t *testing.T) {
	for in, want := range map[string]string{
		"":                              "",
		" Points, bogus ,avatar,points": "avatar,points",
		"extra,immunity":                "immunity,extra",
	} {
		if got := normalizePerksLive(in); got != want {
			t.Errorf("normalizePerksLive(%q) = %q, want %q", in, got, want)
		}
	}
}
