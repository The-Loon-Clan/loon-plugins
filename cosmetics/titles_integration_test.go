//go:build integration

package cosmetics

import (
	"context"
	"errors"
	"testing"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

func seedTitles(t *testing.T, s *PGStore) {
	t.Helper()
	ctx := context.Background()
	for _, d := range []TitleDef{
		{Slug: "drizzle", Text: "Drizzle", Rarity: "common", Active: true, Ordinal: 1},
		{Slug: "monsoon", Text: "Monsoon", Rarity: "legendary", Active: true, Ordinal: 2},
		{Slug: "retired", Text: "Old", Rarity: "rare", Active: false, Ordinal: 3},
	} {
		if err := s.SaveTitle(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
}

// A grant is idempotent and refuses a title that does not exist or is
// retired, so a reward pointing at a typo stays pending.
func TestGrantTitle(t *testing.T) {
	s := testStore(t)
	seedTitles(t, s)
	ctx := context.Background()
	if ok, err := s.GrantTitle(ctx, member, "drizzle", "reward"); err != nil || !ok {
		t.Fatalf("first grant: %v %v", ok, err)
	}
	if ok, err := s.GrantTitle(ctx, member, "drizzle", "reward"); err != nil || ok {
		t.Errorf("second grant = %v %v, want a no-op", ok, err)
	}
	for _, slug := range []string{"nope", "retired"} {
		if _, err := s.GrantTitle(ctx, member, slug, "reward"); !errors.Is(err, errUnknownTitle) {
			t.Errorf("grant %s = %v, want errUnknownTitle", slug, err)
		}
	}
	held, _ := s.HeldTitles(ctx, member)
	if len(held) != 1 || held["drizzle"].Source != "reward" {
		t.Errorf("held = %+v", held)
	}
}

// You can only wear what you hold; wearing nothing is allowed; the renderer
// sees only active titles.
func TestWearTitle(t *testing.T) {
	s := testStore(t)
	seedTitles(t, s)
	ctx := context.Background()
	if ok, err := s.WearTitle(ctx, member, "monsoon"); err != nil || ok {
		t.Errorf("wore a title not held: %v %v", ok, err)
	}
	if _, err := s.GrantTitle(ctx, member, "monsoon", "store"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GrantTitle(ctx, other, "drizzle", "grant"); err != nil {
		t.Fatal(err)
	}
	if ok, err := s.WearTitle(ctx, member, "drizzle"); err != nil || ok {
		t.Errorf("wore somebody else's title: %v %v", ok, err)
	}
	if ok, err := s.WearTitle(ctx, member, "monsoon"); err != nil || !ok {
		t.Fatalf("wear held title: %v %v", ok, err)
	}
	worn, _ := s.WornTitles(ctx)
	if worn[member].Text != "Monsoon" || worn[member].Rarity != "legendary" {
		t.Errorf("renderer sees %+v", worn[member])
	}
	// Retiring it stops it rendering, and it cannot be put back on, but the
	// member keeps it.
	if err := s.SaveTitle(ctx, TitleDef{Slug: "monsoon", Text: "Monsoon", Rarity: "legendary", Active: false}); err != nil {
		t.Fatal(err)
	}
	if worn, _ := s.WornTitles(ctx); worn[member].Text != "" {
		t.Error("a retired title still renders")
	}
	if held, _ := s.HeldTitles(ctx, member); len(held) != 1 {
		t.Error("retiring a title took it out of the collection")
	}
	if ok, err := s.WearTitle(ctx, member, ""); err != nil || !ok {
		t.Errorf("take off: %v %v", ok, err)
	}
	if slug, _ := s.WornTitle(ctx, member); slug != "" {
		t.Errorf("still wearing %q", slug)
	}
}

// The store item and the granter, end to end against the real schema.
func TestTitleItemAndGranter(t *testing.T) {
	s := testStore(t)
	seedTitles(t, s)
	p := &Plugin{st: s}
	ctx := context.Background()
	item := titleItemType{p}
	if err := item.Validate(ctx, "monsoon", 0); err != nil {
		t.Errorf("valid item refused: %v", err)
	}
	if item.Validate(ctx, "nope", 0) == nil || item.Validate(ctx, "monsoon", 30) == nil {
		t.Error("an unknown title or a duration was accepted")
	}
	if _, err := item.Grant(ctx, pluginapi.StorePurchase{UserID: member, Ref: "monsoon"}); err != nil {
		t.Fatal(err)
	}
	_, err := item.Grant(ctx, pluginapi.StorePurchase{UserID: member, Ref: "monsoon"})
	var r pluginapi.StoreRefusal
	if !errors.As(err, &r) {
		t.Errorf("buying a held title again = %v, want a refusal (the store refunds)", err)
	}
	owned, _ := item.OwnedRefs(ctx, member)
	if !owned["monsoon"] {
		t.Error("a bought title is not marked owned in the store")
	}
	g := titleGranter{p}
	list, err := g.Titles(ctx)
	if err != nil || len(list) != 2 {
		t.Errorf("granter lists %v %v (retired titles are not offered)", list, err)
	}
	if ok, err := g.GrantTitle(ctx, other, "drizzle", ""); err != nil || !ok {
		t.Errorf("granter: %v %v", ok, err)
	}
}
