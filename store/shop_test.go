package store

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
	"github.com/the-loon-clan/loon/core"
)

var t0 = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

// shelf builds the shop for a fixed clock. describe answers per item: a
// non-nil info makes the item a contributed type.
func shelf(items []*Item, q shopQuery, infos map[int]*pluginapi.StoreItemTypeInfo, owned map[string]bool) shopView {
	return buildShop(items, q, t0, shopViewer{Name: "alice"},
		func(it *Item) *pluginapi.StoreItemTypeInfo { return infos[it.ID] },
		func(string) map[string]bool { return owned })
}

func labels(v shopView) []string {
	var out []string
	for _, c := range v.Categories {
		out = append(out, c.Label)
	}
	return out
}

func cardIDs(cards []*shopCard) []int {
	var out []int
	for _, c := range cards {
		out = append(out, c.ID)
	}
	return out
}

func eqInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func frameInfo() *pluginapi.StoreItemTypeInfo {
	return &pluginapi.StoreItemTypeInfo{Kind: "cosmetic", Category: pluginapi.StoreCategoryAvatarFrames,
		Preview: &pluginapi.StorePreview{Shape: pluginapi.StorePreviewAvatar, Class: "fx-frame-gold"}}
}

// The sidebar is the shared sections in their fixed order, with Featured as an
// extra shelf on top — and a featured item stays on its own shelf too, or
// featuring something would make it vanish from where people look for it.
func TestShopShelvesItemsBySectionInAFixedOrder(t *testing.T) {
	items := []*Item{
		{ID: 1, Name: "Invite", PointsCost: 50000, RewardType: "invite", Stock: -1},
		{ID: 2, Name: "VIP", PointsCost: 100, RewardType: "rank", Stock: -1},
		{ID: 3, Name: "Gold frame", PointsCost: 10000, RewardType: "cosmetic", Stock: -1, Featured: true},
		{ID: 4, Name: "Mystery", PointsCost: 5, RewardType: "charity", Stock: -1},
	}
	v := shelf(items, shopQuery{}, map[int]*pluginapi.StoreItemTypeInfo{
		3: frameInfo(), 4: {Kind: "charity"}, // no category: Other
	}, nil)

	want := []string{"Everything", "Featured", "Avatar frames", "Ranks", "Invites", "Other"}
	if got := labels(v); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("sections = %v, want %v", got, want)
	}
	if v.Categories[0].Count != 4 || v.Categories[1].Count != 1 {
		t.Errorf("counts: everything=%d featured=%d, want 4 and 1", v.Categories[0].Count, v.Categories[1].Count)
	}
	// Everything: Featured first, then every section — the frame on both.
	if len(v.Sections) != 5 || v.Sections[0].Label != "Featured" || v.Sections[1].Cards[0].ID != 3 {
		t.Fatalf("everything view shelves wrong: %+v", v.Sections)
	}
	if v.Sections[1].Cards[0].Preview == nil || v.Sections[1].Cards[0].Initial != "A" {
		t.Error("a cosmetic card lost its preview or the viewer's initial")
	}
}

func TestShopShowsOneSectionAndNothingForAStaleOne(t *testing.T) {
	items := []*Item{
		{ID: 1, Name: "VIP", PointsCost: 100, RewardType: "rank", Stock: -1},
		{ID: 2, Name: "Invite", PointsCost: 50, RewardType: "invite", Stock: -1},
	}
	v := shelf(items, shopQuery{Cat: "ranks"}, nil, nil)
	if len(v.Sections) != 1 || !eqInts(cardIDs(v.Sections[0].Cards), []int{1}) {
		t.Fatalf("ranks view = %+v", v.Sections)
	}
	for _, c := range v.Categories {
		if c.Active != (c.Key == "ranks") {
			t.Errorf("section %q active=%v", c.Label, c.Active)
		}
	}
	// A section that no longer has anything in it shows nothing rather than
	// quietly showing everything under the wrong highlight.
	if v := shelf(items, shopQuery{Cat: "avatar-frames"}, nil, nil); v.Sections != nil {
		t.Errorf("a stale section rendered shelves: %+v", v.Sections)
	}
}

// Ended items leave the shop; owned ones are marked, offered again only when
// timed (buying extends them), and hidden on request.
func TestShopEndsOwnsAndHides(t *testing.T) {
	ended := t0.Add(-time.Hour)
	later := t0.Add(48 * time.Hour)
	items := []*Item{
		{ID: 1, Name: "Gone", PointsCost: 1, RewardType: "rank", Stock: -1, AvailableUntil: &ended},
		{ID: 2, Name: "Soon gone", PointsCost: 1, RewardType: "rank", Stock: -1, AvailableUntil: &later},
		{ID: 3, Name: "Owned forever", PointsCost: 1, RewardType: "cosmetic", RewardRef: "a", Stock: -1},
		{ID: 4, Name: "Owned for a month", PointsCost: 1, RewardType: "cosmetic", RewardRef: "b", Stock: -1, RewardDays: 30},
	}
	infos := map[int]*pluginapi.StoreItemTypeInfo{3: frameInfo(), 4: frameInfo()}
	owned := map[string]bool{"a": true, "b": true}

	v := shelf(items, shopQuery{Open: 3}, infos, owned)
	if v.Categories[0].Count != 3 {
		t.Fatalf("an ended item is still listed: %d cards", v.Categories[0].Count)
	}
	var soon, forever, month *shopCard
	for _, s := range v.Sections {
		for _, c := range s.Cards {
			switch c.ID {
			case 2:
				soon = c
			case 3:
				forever = c
			case 4:
				month = c
			}
		}
	}
	if soon.LastDay == nil || soon.LastDay.Day() != 12 {
		t.Errorf("last day = %v, want the 12th (the instant the sale ends is the 12th, noon)", soon.LastDay)
	}
	if !forever.Owned || forever.Rebuy || forever.Buyable() {
		t.Errorf("a permanent owned item is offered again: %+v", forever)
	}
	if !month.Owned || !month.Rebuy || !month.Buyable() {
		t.Errorf("a timed owned item cannot be extended: %+v", month)
	}
	if v.Open == nil || v.Open.ID != 3 {
		t.Error("?item= did not open the panel")
	}

	v = shelf(items, shopQuery{HideOwned: true}, infos, owned)
	if v.Categories[0].Count != 1 {
		t.Errorf("hide owned left %d cards, want 1", v.Categories[0].Count)
	}
}

func TestShopSortsBreakTiesOnTheShopsOwnOrder(t *testing.T) {
	items := []*Item{
		{ID: 1, PointsCost: 500, Rarity: "rare", RewardType: "rank", Stock: -1, CreatedAt: t0},
		{ID: 2, PointsCost: 100, Rarity: "mythic", RewardType: "rank", Stock: -1, CreatedAt: t0.Add(time.Hour)},
		{ID: 3, PointsCost: 500, Rarity: "", RewardType: "rank", Stock: -1, CreatedAt: t0},
		{ID: 4, PointsCost: 900, Rarity: "mythic", RewardType: "rank", Stock: -1, CreatedAt: t0.Add(-time.Hour)},
	}
	for key, want := range map[string][]int{
		"":           {1, 2, 3, 4},
		"price-asc":  {2, 1, 3, 4},
		"price-desc": {4, 1, 3, 2},
		"rarity":     {2, 4, 1, 3},
		"new":        {2, 1, 3, 4},
	} {
		v := shelf(items, shopQuery{Sort: key, Cat: "ranks"}, nil, nil)
		if got := cardIDs(v.Sections[0].Cards); !eqInts(got, want) {
			t.Errorf("sort %q = %v, want %v", key, got, want)
		}
	}
}

// Changing section keeps the order and the filter; the panel's link keeps the
// section, so closing it lands where the member was.
func TestShopLinksKeepTheView(t *testing.T) {
	q := shopQuery{Cat: "ranks", Sort: "price-asc", HideOwned: true}
	if got, want := q.href("ranks", 3), "/store?cat=ranks&hide=owned&item=3&sort=price-asc"; got != want {
		t.Errorf("href = %q, want %q", got, want)
	}
	if got := (shopQuery{}).href("", 0); got != "/store" {
		t.Errorf("bare href = %q", got)
	}
}

func testContext(method, target string, form url.Values) *gin.Context {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}
	c.Request = httptest.NewRequest(method, target, body)
	if form != nil {
		c.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return c
}

// The section is reflected into links and a redirect, so anything that is not
// a key the shop itself generates is dropped.
func TestShopQueryAndRedirectBoundTheSection(t *testing.T) {
	q := readShopQuery(testContext(http.MethodGet, "/store?cat=%2F%2Fevil.example&sort=drop+table&item=9", nil))
	if q.Cat != "" || q.Sort != "" || q.Open != 9 {
		t.Errorf("query = %+v", q)
	}
	c := testContext(http.MethodPost, "/store/buy/1", url.Values{"cat": {"https://evil.example"}})
	if got := back(c, "ok", "VIP rank"); got != "/store?ok=VIP+rank" {
		t.Errorf("redirect = %q", got)
	}
	c = testContext(http.MethodPost, "/store/buy/1", url.Values{"cat": {"avatar-frames"}})
	if got := back(c, "error", "out of stock"); got != "/store?cat=avatar-frames&error=out+of+stock" {
		t.Errorf("redirect = %q", got)
	}
}

func TestCategoryKeyAndPoints(t *testing.T) {
	for in, want := range map[string]string{
		"Upload & freeleech": "upload-freeleech", "Avatar frames": "avatar-frames", "Other": "other",
	} {
		if got := categoryKey(in); got != want {
			t.Errorf("categoryKey(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[int]string{0: "0", 999: "999", 1000: "1,000", 1221615: "1,221,615", -2500: "-2,500"} {
		if got := formatPoints(in); got != want {
			t.Errorf("formatPoints(%d) = %q, want %q", in, got, want)
		}
	}
}

// --- the buy path ---

// ownedCharity is the charity fake plus ownership, so the refusal is tested on
// the real purchase path rather than on the page that hides the button.
type ownedCharity struct {
	*fakeItemType
	owned map[string]bool
}

func (o ownedCharity) OwnedRefs(context.Context, int64) (map[string]bool, error) { return o.owned, nil }

func TestPurchaseRefusesAPermanentItemAlreadyOwnedForFree(t *testing.T) {
	it := charityItem()
	it.RewardRef = "x"
	prov := ownedCharity{&fakeItemType{}, map[string]bool{"x": true}}
	pts := &fakePoints{balance: 20000}
	h := newHandlers(newMemStore(it), pts, &fakeGranter{})
	h.core = coreWith(t, prov)

	_, _, err := h.purchase(context.Background(), 42, it, nil)
	var r pluginapi.StoreRefusal
	if !errors.As(err, &r) {
		t.Fatalf("err = %v, want a refusal the member reads", err)
	}
	if pts.deductCalls != 0 || prov.grants != 0 {
		t.Errorf("a refused duplicate still moved: deducts=%d grants=%d", pts.deductCalls, prov.grants)
	}
}

func TestPurchaseExtendsATimedItemAlreadyOwned(t *testing.T) {
	it := charityItem()
	it.RewardRef, it.RewardDays = "x", 30
	prov := ownedCharity{&fakeItemType{}, map[string]bool{"x": true}}
	h := newHandlers(newMemStore(it), &fakePoints{balance: 20000}, &fakeGranter{})
	h.core = coreWith(t, prov)

	if _, _, err := h.purchase(context.Background(), 42, it, nil); err != nil {
		t.Fatalf("buying more time on a timed unlock was refused: %v", err)
	}
	if prov.grants != 1 {
		t.Errorf("grants = %d, want 1", prov.grants)
	}
}

// --- the admin form ---

func TestItemFromFormSellsThroughTheNamedDay(t *testing.T) {
	c := testContext(http.MethodPost, "/admin/store/create", url.Values{
		"name": {"Frost"}, "points_cost": {"10000"}, "reward_type": {"rank"}, "reward_ref": {"2"},
		"rarity": {"rare"}, "featured": {"on"}, "available_until": {"2027-01-01"},
	})
	it, err := itemFromForm(c)
	if err != nil {
		t.Fatal(err)
	}
	if it.Rarity != "rare" || !it.Featured {
		t.Errorf("rarity/featured = %q/%v", it.Rarity, it.Featured)
	}
	if want := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC); it.AvailableUntil == nil || !it.AvailableUntil.Equal(want) {
		t.Errorf("available_until = %v, want the end of 1 Jan (%v)", it.AvailableUntil, want)
	}
	if it.Ended(time.Date(2027, 1, 1, 23, 59, 0, 0, time.UTC)) || !it.Ended(time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)) {
		t.Error("the sale does not end exactly when the named day does")
	}

	c = testContext(http.MethodPost, "/admin/store/create", url.Values{"available_until": {"next friday"}})
	if _, err := itemFromForm(c); err == nil {
		t.Error("an unreadable end date was accepted, which would sell a limited item forever")
	}
}

func TestValidItemRefusesAnUnknownRarity(t *testing.T) {
	it := rankItem()
	it.Rarity = "MEGA"
	if err := validItem(it); err == nil {
		t.Error("an unknown rarity was accepted — it would render as an unstyled word")
	}
	it.Rarity = "mythic"
	if err := validItem(it); err != nil {
		t.Errorf("mythic refused: %v", err)
	}
}

// Inactive items are an admin's preview: marked Hidden on the card, and only an
// admin qualifies — a mod could otherwise spend points on something members
// cannot buy, and a member must never see it at all.
func TestInactiveItemsAreAnAdminPreview(t *testing.T) {
	items := []*Item{
		{ID: 1, Name: "Live", PointsCost: 1, RewardType: "rank", Stock: -1, Active: true},
		{ID: 2, Name: "Not yet", PointsCost: 1, RewardType: "rank", Stock: -1, Active: false},
	}
	v := shelf(items, shopQuery{Cat: "ranks"}, nil, nil)
	got := map[int]bool{}
	for _, c := range v.Sections[0].Cards {
		got[c.ID] = c.Hidden
	}
	if got[1] || !got[2] {
		t.Errorf("hidden flags = %v, want only the inactive item hidden", got)
	}

	for role, want := range map[core.Role]bool{
		core.RoleUser: false, core.RoleMod: false, core.RoleAdmin: true,
	} {
		if got := previewer(&core.User{ID: 1, Role: role}); got != want {
			t.Errorf("previewer(%v) = %v, want %v", role, got, want)
		}
	}
	if previewer(nil) {
		t.Error("an anonymous viewer is a previewer")
	}
}

// A rank sold for a month and for a year is ONE card with two buttons, its
// face taken from the month, its price the cheapest, and the year's saving
// worked out per day.
func TestDurationsOfOneRewardShareACard(t *testing.T) {
	items := []*Item{
		{ID: 1, Name: "Kirisame", PointsCost: 5000, RewardType: "rank", RewardRef: "2", RewardDays: 30,
			Stock: -1, Active: true, Rarity: "common"},
		{ID: 2, Name: "Kirisame (year)", PointsCost: 50000, RewardType: "rank", RewardRef: "2", RewardDays: 365,
			Stock: -1, Active: true},
		{ID: 3, Name: "Shigure", PointsCost: 10000, RewardType: "rank", RewardRef: "3", RewardDays: 30,
			Stock: -1, Active: true},
		// Same reward, same length: two items, not two durations of one.
		{ID: 4, Name: "Invite", PointsCost: 50000, RewardType: "invite", RewardRef: "1", RewardDays: 30, Stock: -1, Active: true},
		{ID: 5, Name: "Invite again", PointsCost: 60000, RewardType: "invite", RewardRef: "1", RewardDays: 30, Stock: -1, Active: true},
	}
	v := shelf(items, shopQuery{Open: 2}, nil, nil)
	if v.Categories[0].Count != 4 {
		t.Fatalf("cards = %d, want 4 (the two Kirisame rows on one card)", v.Categories[0].Count)
	}
	var kiri *shopCard
	for _, s := range v.Sections {
		for _, c := range s.Cards {
			if c.ID == 1 {
				kiri = c
			}
		}
	}
	if kiri == nil || kiri.Name != "Kirisame" || kiri.Rarity != "common" || kiri.Cost != 5000 {
		t.Fatalf("merged card = %+v, want the month's face and price", kiri)
	}
	if len(kiri.Options) != 2 || kiri.Options[0].Label() != "1 month" || kiri.Options[1].Label() != "12 months" {
		t.Fatalf("options = %+v", kiri.Options)
	}
	// 50000/365 per day against 5000/30: 17.8% cheaper, rounded down.
	if kiri.Options[0].Saving != 0 || kiri.Options[1].Saving != 17 {
		t.Errorf("savings = %d, %d; want 0 and 17", kiri.Options[0].Saving, kiri.Options[1].Saving)
	}
	if v.Open == nil || v.Open.ID != 1 {
		t.Error("?item= with the YEAR's id did not open the merged card")
	}
}

// A type with a buy control stays one card per row: a merged card could show
// only one row's fields.
func TestRowsWithABuyControlAreNotMerged(t *testing.T) {
	info := (&fakeItemType{}).Describe(context.Background(), "x")
	items := []*Item{
		{ID: 1, Name: "Give", PointsCost: 1, RewardType: "charity", RewardRef: "x", RewardDays: 30, Stock: -1, Active: true},
		{ID: 2, Name: "Give more", PointsCost: 1, RewardType: "charity", RewardRef: "x", RewardDays: 365, Stock: -1, Active: true},
	}
	v := shelf(items, shopQuery{}, map[int]*pluginapi.StoreItemTypeInfo{1: &info, 2: &info}, nil)
	if v.Categories[0].Count != 2 {
		t.Errorf("cards = %d, want 2", v.Categories[0].Count)
	}
}

func TestDurationLabels(t *testing.T) {
	for days, want := range map[int]string{30: "1 month", 31: "1 month", 365: "12 months", 90: "3 months", 1: "1 day", 7: "7 days"} {
		if got := (shopOption{Days: days}).Label(); got != want {
			t.Errorf("%d days = %q, want %q", days, got, want)
		}
	}
}

func TestPerksReadsOnePerLineAndMarksSoon(t *testing.T) {
	got := Perks("150 downloads/day\n\n  Start private messages  \nSOON: Duration badge\nsoon:\n")
	want := []Perk{{Text: "150 downloads/day"}, {Text: "Start private messages"}, {Text: "Duration badge", Soon: true}}
	if len(got) != len(want) {
		t.Fatalf("perks = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("perk %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if len(Perks("")) != 0 || len(Perks("  \n ")) != 0 {
		t.Error("an empty description produced perks")
	}
}

func TestValidItemBoundsTheDescription(t *testing.T) {
	it := rankItem()
	it.Description = strings.Repeat("x", maxDescription+1)
	if err := validItem(it); err == nil {
		t.Error("an oversize description was accepted")
	}
}

func rankRows() []*Item {
	return []*Item{
		{ID: 1, Name: "Kirisame", PointsCost: 5000, RewardType: "rank", RewardRef: "2", RewardDays: 30, Stock: -1, Active: true,
			Rarity: "common", Description: "150 downloads/day\nStart private messages\nsoon: Duration badge"},
		{ID: 2, Name: "Arashi", PointsCost: 45000, RewardType: "rank", RewardRef: "5", RewardDays: 30, Stock: -1, Active: true,
			Rarity: "mythic", Description: "5,000 downloads/day\nStart private messages\nsoon: The Mythic forum"},
		{ID: 3, Name: "Invite", PointsCost: 50000, RewardType: "invite", Stock: -1, Active: true, Description: "Invite a friend."},
	}
}

// A section offers Compare only when two of its cards list perks, and the
// links keep the rest of the view.
func TestCompareIsOfferedWhereItSaysSomething(t *testing.T) {
	v := shelf(rankRows(), shopQuery{Sort: "price-asc"}, nil, nil)
	var ranks, invites *shopSection
	for i := range v.Sections {
		switch v.Sections[i].Label {
		case "Ranks":
			ranks = &v.Sections[i]
		case "Invites":
			invites = &v.Sections[i]
		}
	}
	if ranks == nil || !ranks.Comparable {
		t.Fatalf("ranks section not comparable: %+v", ranks)
	}
	if invites == nil || invites.Comparable {
		t.Error("a section with one plain item offered Compare")
	}
	if ranks.CompareHref != "/store?cat=ranks&sort=price-asc&view=compare" || ranks.CardsHref != "/store?cat=ranks&sort=price-asc" {
		t.Errorf("compare links = %q / %q", ranks.CompareHref, ranks.CardsHref)
	}
	q := readShopQuery(testContext(http.MethodGet, "/store?cat=ranks&view=compare", nil))
	if !q.Compare {
		t.Error("?view=compare was not read")
	}
}
