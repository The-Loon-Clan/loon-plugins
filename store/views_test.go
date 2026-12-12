package store

import (
	"context"
	"html/template"
	"strings"
	"testing"
	"time"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
	"github.com/the-loon-clan/loon/core"
)

// Lifted markup, so executing it is the only thing that proves the data these
// handlers pass still matches what it reads. html/template streams: a field
// the markup wants and the data lacks aborts the render part way through, and
// the caller gets a 200 carrying half a page with nothing logged.

func render(t *testing.T, name string, data map[string]any) string {
	t.Helper()
	data["CSRFToken"] = "test-csrf"
	var sb strings.Builder
	if err := pageTmpl.ExecuteTemplate(&sb, name, data); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	s := sb.String()
	if strings.TrimSpace(s) == "" {
		t.Fatalf("%s rendered empty", name)
	}
	// Body content only — the host wrapper owns the document.
	for _, unwanted := range []string{"<!DOCTYPE", "<html", `template "navbar"`, `template "footer"`} {
		if strings.Contains(s, unwanted) {
			t.Errorf("%s carries host chrome it should not: %q", name, unwanted)
		}
	}
	return s
}

// shopData is the store page's data as StorePage builds it, with item `open`'s
// buy panel showing.
func shopData(items []*Item, open, balance int,
	describe func(*Item) *pluginapi.StoreItemTypeInfo, owned map[string]bool) map[string]any {
	if describe == nil {
		describe = func(*Item) *pluginapi.StoreItemTypeInfo { return nil }
	}
	v := buildShop(items, shopQuery{Open: open}, time.Now(), shopViewer{Name: "alice"}, describe,
		func(string) map[string]bool { return owned })
	return map[string]any{"Shop": v, "Balance": balance}
}

func TestStorePageRenders(t *testing.T) {
	got := render(t, "store.html", shopData([]*Item{
		{ID: 1, Name: "Shiny Badge", Description: "it shines", PointsCost: 500,
			RewardType: "rank", Active: true, Stock: -1, Rarity: "legendary"},
	}, 1, 1200, nil, nil))
	for _, want := range []string{"Shiny Badge", "500 pts", "test-csrf", "shop-card--legendary", "Legendary", "Ranks"} {
		if !strings.Contains(got, want) {
			t.Errorf("store page missing %q", want)
		}
	}
}

func TestStoreHistoryRenders(t *testing.T) {
	got := render(t, "store_history.html", map[string]any{
		"Entries":        []core.LedgerEntry{{Amount: -500, Balance: 700, Type: "spend_store_purchase", Description: "bought a badge"}},
		"Total":          1,
		"Balance":        700,
		"PaginationHTML": template.HTML(`<nav id="pg"></nav>`),
	})
	for _, want := range []string{"bought a badge", `<nav id="pg">`} {
		if !strings.Contains(got, want) {
			t.Errorf("history page missing %q", want)
		}
	}
}

func TestAdminStoreRenders(t *testing.T) {
	got := render(t, "admin_store.html", map[string]any{
		"Items": []Item{
			{ID: 1, Name: "Shiny Badge", PointsCost: 500, Active: true, Stock: -1},
		},
	})
	for _, want := range []string{"Shiny Badge", "test-csrf"} {
		if !strings.Contains(got, want) {
			t.Errorf("admin store missing %q", want)
		}
	}
}

// A contributed type's buy control, drawn by the store from what the provider
// declared. The absent-key case is covered by every other test in this file:
// none of them pass Widgets, and a template that indexed it straight would
// abort mid-card with a 200.
func TestStorePageDrawsAContributedBuyControl(t *testing.T) {
	info := (&fakeItemType{}).Describe(context.Background(), "")
	got := render(t, "store.html", shopData([]*Item{{ID: 7, Name: "Charity", PointsCost: 1,
		RewardType: "charity", Active: true, Stock: -1}}, 7, 20000,
		func(*Item) *pluginapi.StoreItemTypeInfo { return &info }, nil))
	for _, want := range []string{
		`name="f_amount"`, `min="1000"`, `max="50000"`, // the bounds the form must show
		`name="f_band"`, `value="0.5" selected`, // the closed set, at its default
		`for="f-7-amount"`,   // the label is attached to its input
		"Give", "You choose", // the type's own words, not "Buy for 1 pts"
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the buy control is missing %q", want)
		}
	}
	// The def's own price must not appear as a figure the member will pay.
	if strings.Contains(got, "Buy for 1 pts") {
		t.Error("a variable-cost item advertised the def's placeholder price")
	}
}

// The empty state is what an operator sees on a fresh install, and a range
// over nothing is where a missing {{else}} shows up.
func TestStorePagesRenderEmpty(t *testing.T) {
	render(t, "store.html", shopData(nil, 0, 0, nil, nil))
	render(t, "store_history.html", map[string]any{
		"Entries": []core.LedgerEntry{}, "Total": 0, "Balance": 0,
		"PaginationHTML": template.HTML("")})
	render(t, "admin_store.html", map[string]any{"Items": []Item{}})
}

// The tab strip, and the two ways a host can end up without one.
//
// Both pages are checked rather than one, because the strip is duplicated in
// their markup — the failure this catches is a host suppressing it and still
// getting a stray row on the page nobody re-read.
func TestTheTabStripIsOnByDefaultAndOffWhenSuppressed(t *testing.T) {
	for _, page := range []struct {
		name string
		data map[string]any
	}{
		{"store.html", shopData(nil, 0, 0, nil, nil)},
		{"store_history.html", map[string]any{
			"Entries": []core.LedgerEntry{}, "Total": 0, "Balance": 0,
			"PaginationHTML": template.HTML("")}},
	} {
		// A host that never heard of the seam. The key is ABSENT rather than
		// false on purpose: that is the state every existing caller is in, and
		// the one a positive ShowTabs would have silently broken.
		if got := render(t, page.name, page.data); !strings.Contains(got, `class="nav tabs`) {
			t.Errorf("%s: no tab strip with the seam unset — every host that "+
				"does not know about SuppressTabs just lost its navigation", page.name)
		}

		page.data["HideTabs"] = true
		got := render(t, page.name, page.data)
		if strings.Contains(got, `class="nav tabs`) {
			t.Errorf("%s: the strip rendered with HideTabs set, so a host with its "+
				"own account bar gets two rows of tabs offering the same pages", page.name)
		}
		// The page still has to work without it — the strip is navigation, not
		// content, and suppressing it must not take the page with it.
		if !strings.Contains(got, "pts") {
			t.Errorf("%s: lost its body along with the strip", page.name)
		}
	}
}

// The duration panel: one form per length, each posting to its own row, with
// the saving said — and a card price that reads "from".
func TestStorePageDrawsDurationOptions(t *testing.T) {
	got := render(t, "store.html", shopData([]*Item{
		{ID: 1, Name: "Kirisame", PointsCost: 5000, RewardType: "rank", RewardRef: "2", RewardDays: 30, Active: true, Stock: -1},
		{ID: 2, Name: "Kirisame", PointsCost: 50000, RewardType: "rank", RewardRef: "2", RewardDays: 365, Active: true, Stock: -1},
	}, 1, 60000, nil, nil))
	for _, want := range []string{
		`action="/store/buy/1"`, `action="/store/buy/2"`,
		"1 month", "12 months", "save 17%", "from 5,000 pts", "50,000 pts",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("duration panel missing %q", want)
		}
	}
}

// A "soon:" perk is listed, but apart and labelled: the panel must never draw
// it among the things the member gets today.
func TestPanelListsSoonPerksApart(t *testing.T) {
	got := render(t, "store.html", shopData([]*Item{{ID: 1, Name: "Arashi", PointsCost: 45000,
		RewardType: "rank", RewardRef: "5", RewardDays: 30, Active: true, Stock: -1,
		Description: "5,000 downloads/day\nsoon: The Mythic forum"}}, 1, 0, nil, nil))
	live := strings.Index(got, `<li class="shop-perk">5,000 downloads/day</li>`)
	soon := strings.Index(got, `shop-perk--soon">The Mythic forum <span class="shop-perk__soon">Coming soon</span>`)
	if live < 0 || soon < 0 {
		t.Fatalf("perk list missing: live %d soon %d", live, soon)
	}
	if soon < live {
		t.Error("a coming-soon perk is listed before the live ones")
	}
	// One plain line stays a sentence, not a one-item list.
	plain := render(t, "store.html", shopData([]*Item{{ID: 2, Name: "Invite", PointsCost: 1,
		RewardType: "invite", Active: true, Stock: -1, Description: "Invite a friend."}}, 2, 0, nil, nil))
	if !strings.Contains(plain, `<p class="shop-panel__desc">Invite a friend.</p>`) || strings.Contains(plain, "shop-perks") {
		t.Error("a one-line description was not drawn as plain text")
	}
}

// The compare view draws a column per card with the full perk list, in the
// card's rarity colour.
func TestCompareViewRenders(t *testing.T) {
	v := buildShop(rankRows(), shopQuery{Cat: "ranks", Compare: true}, time.Now(), shopViewer{Name: "alice"},
		func(*Item) *pluginapi.StoreItemTypeInfo { return nil }, func(string) map[string]bool { return nil })
	got := render(t, "store.html", map[string]any{"Shop": v, "Balance": 0})
	for _, want := range []string{
		`class="shop-compare"`, "Back to cards",
		`shop-compare__col shop-card--mythic"`,
		"The Mythic forum", "Coming soon",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("compare view missing %q", want)
		}
	}
	// The shelf: hover perks on the card, live ones only plus a count.
	shelfHTML := render(t, "store.html", map[string]any{"Shop": buildShop(rankRows(), shopQuery{Cat: "ranks"}, time.Now(), shopViewer{Name: "alice"},
		func(*Item) *pluginapi.StoreItemTypeInfo { return nil }, func(string) map[string]bool { return nil }), "Balance": 0})
	if !strings.Contains(shelfHTML, `<span class="shop-card__perk">150 downloads/day</span>`) || !strings.Contains(shelfHTML, "+1 coming soon") {
		t.Error("the card's hover perk list is missing")
	}
	if !strings.Contains(shelfHTML, "Compare all") {
		t.Error("the ranks shelf offers no Compare link")
	}
}

// A name preview is the site's name widget, drawn for the viewer: their role,
// and the effect on sale in place of the one they wear — so a staff member
// sees their colour give way to the member colour, as everyone else would. A
// background card names them as they look now. Every card is a link, so no
// name in one may be.
func TestNamePreviewsAreTheNameWidget(t *testing.T) {
	items := []*Item{
		{ID: 1, Name: "Gold aura", PointsCost: 900, RewardType: "cosmetic", Stock: -1},
		{ID: 2, Name: "Aurora", PointsCost: 900, RewardType: "cosmetic", Stock: -1},
	}
	infos := map[int]*pluginapi.StoreItemTypeInfo{
		1: {Kind: "cosmetic", Category: pluginapi.StoreCategoryNameStyles,
			Preview: &pluginapi.StorePreview{Shape: pluginapi.StorePreviewName, Class: "fx-glow-gold"}},
		2: {Kind: "cosmetic", Category: pluginapi.StoreCategoryBackgrounds,
			Preview: &pluginapi.StorePreview{Shape: pluginapi.StorePreviewGround, Class: "fx-bg-aurora"}},
	}
	v := buildShop(items, shopQuery{}, time.Now(), shopViewer{Name: "alice", Role: "mod", FX: "fx-aura"},
		func(it *Item) *pluginapi.StoreItemTypeInfo { return infos[it.ID] },
		func(string) map[string]bool { return nil })
	got := render(t, "store.html", map[string]any{"Shop": v, "Balance": 0})
	for _, want := range []string{
		`<span class="shop-art shop-art--name"><span class="fx-preview"><span class="user-tag user-tag--mod user-tag--fx"><span class="user-tag__link fx-glow-gold" title="Moderator">alice</span></span></span></span>`,
		`<span class="fx-ground fx-bg-aurora"><span class="fx-ground__card"><span class="user-tag user-tag--mod user-tag--fx"><span class="user-tag__link fx-aura" title="Moderator">alice</span></span></span></span>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("store page lacks the name widget %q", want)
		}
	}
	if strings.Contains(got, `<a class="user-tag__link`) {
		t.Error("a name preview carries a profile link inside its card's link")
	}
	if strings.Contains(got, `class="fx-preview fx-glow-gold"`) {
		t.Error("the name preview wears its effect outside the name widget")
	}

	// A visitor has no name to preview.
	anon := render(t, "store.html", map[string]any{"Shop": buildShop(items, shopQuery{}, time.Now(), shopViewer{},
		func(it *Item) *pluginapi.StoreItemTypeInfo { return infos[it.ID] },
		func(string) map[string]bool { return nil }), "Balance": 0})
	if strings.Contains(anon, "user-tag") {
		t.Error("a visitor's preview drew a name chip for nobody")
	}
}
