package pluginapi

import (
	"context"
	"testing"
	"time"

	"github.com/the-loon-clan/loon/core"
)

// caseResolver is a cosmetics plugin whose one member wears a name effect and
// a title, stored under the account's current spelling.
type caseResolver struct{}

func (caseResolver) Equipped(context.Context) (map[string]Worn, error) {
	return map[string]Worn{"Alice": {SlotName: "glow-gold"}}, nil
}

func (caseResolver) WornTitles(context.Context) (map[string]Title, error) {
	return map[string]Title{"Alice": {Text: "Founder", Rarity: "rare"}}, nil
}

// expireFXCache makes the next lookup reload, now and after the test: the cache
// is package state shared by every core, so a copy another test loaded must not
// answer for this one, nor this one's for the next.
func expireFXCache(t *testing.T) {
	t.Helper()
	expire := func() {
		fxCache.mu.Lock()
		fxCache.loadedAt = time.Time{}
		fxCache.mu.Unlock()
	}
	expire()
	t.Cleanup(expire)
}

// A member's effect and title are found whatever case their name is drawn in.
// Rows keep the spelling they were written under, an admin may rename "alice"
// to "Alice", and the widget's role lookup already ignores case; an
// exact-spelling effect lookup drew the same member with their effect on one
// page and in their role colour on the next.
func TestCosmeticsLookupIgnoresCase(t *testing.T) {
	c := &core.Core{}
	if err := c.Register(CosmeticsName, CosmeticResolver(caseResolver{})); err != nil {
		t.Fatal(err)
	}
	expireFXCache(t)

	want := EffectClass("glow-gold")
	if want == "" {
		t.Fatal("glow-gold is not in the catalogue")
	}
	for _, name := range []string{"Alice", "alice", "ALICE"} {
		if got := NameClass(c, name); got != want {
			t.Errorf("NameClass(%q) = %q, want %q", name, got, want)
		}
		if got := MemberTitle(c, name); got.Text != "Founder" || got.Rarity != "rare" {
			t.Errorf("MemberTitle(%q) = %+v, want the Founder title", name, got)
		}
	}
	if got := NameClass(c, "bob"); got != "" {
		t.Errorf("NameClass(bob) = %q, want nothing for a member wearing nothing", got)
	}
}
