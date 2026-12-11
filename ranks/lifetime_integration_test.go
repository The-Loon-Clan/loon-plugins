//go:build integration

package ranks

import (
	"context"
	"testing"
)

// Lifetime ranks (operator, 2026-12-10): earned from donations, granted for
// life by slug; a member can still buy ABOVE one, and the store will not sell
// one they have for life, or any rank below it.
func TestLifetimeRankBySlug(t *testing.T) {
	s, _ := storeFixture(t)
	g := &rankGranter{store: s}
	ctx := context.Background()
	const u = 4242

	if covered, err := g.CoveredForLife(ctx, u); err != nil || len(covered) != 0 {
		t.Fatalf("nothing held: covered %v %v", covered, err)
	}
	if _, err := g.GrantRankBySlug(ctx, u, "nope", 0); err == nil {
		t.Error("an unknown slug was granted")
	}
	// A bought month of Arashi, then Samidare for life underneath it.
	if _, err := g.GrantRankBySlug(ctx, u, "arashi", 30); err != nil {
		t.Fatal(err)
	}
	if name, err := g.GrantRankBySlug(ctx, u, "samidare", 0); err != nil || name != "Samidare" {
		t.Fatalf("lifetime grant: %q %v", name, err)
	}
	mem, err := s.MembershipsOfUsers(ctx, []int{u})
	if err != nil {
		t.Fatal(err)
	}
	var lifetime, timed int
	for _, m := range mem {
		switch {
		case m.GroupID == 4 && m.ExpiresAt == nil:
			lifetime++
		case m.GroupID == 5 && m.ExpiresAt != nil:
			timed++
		}
	}
	if lifetime != 1 || timed != 1 {
		t.Errorf("memberships %+v: want Samidare for life and Arashi timed", mem)
	}
	// The higher, bought rank shows while it lasts.
	if a, _ := s.ActiveMembership(ctx, u); a == nil || a.GroupID != 5 {
		t.Errorf("active = %+v, want Arashi on top", a)
	}
	// Samidare and everything below it is covered; Arashi is still for sale.
	covered, err := g.CoveredForLife(ctx, u)
	if err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int]bool{1: true, 2: true, 3: true, 4: true, 5: false} {
		if covered[id] != want {
			t.Errorf("covered[%d] = %v, want %v", id, covered[id], want)
		}
	}
	// A timed purchase of the lifetime rank never shortens it.
	if _, err := g.GrantRankBySlug(ctx, u, "samidare", 30); err != nil {
		t.Fatal(err)
	}
	mem, _ = s.MembershipsOfUsers(ctx, []int{u})
	for _, m := range mem {
		if m.GroupID == 4 && m.ExpiresAt != nil {
			t.Error("a timed grant put an end date on a lifetime rank")
		}
	}
}
