package dailyreward

import (
	"context"
	"errors"
	"html/template"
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

func TestRunsOf(t *testing.T) {
	for _, tc := range []struct {
		days             []string
		last             string
		current, longest int
	}{
		{nil, "", 0, 0},
		{[]string{"2026-12-01"}, "2026-12-01", 1, 1},
		{[]string{"2026-12-01", "2026-12-02", "2026-12-03", "2026-12-05", "2026-12-06"}, "2026-12-06", 2, 3},
		// Across a month end.
		{[]string{"2026-11-29", "2026-11-30", "2026-12-01"}, "2026-12-01", 3, 3},
	} {
		last, cur, long := runsOf(tc.days)
		if last != tc.last || cur != tc.current || long != tc.longest {
			t.Errorf("runsOf(%v) = %q %d %d, want %q %d %d", tc.days, last, cur, long, tc.last, tc.current, tc.longest)
		}
	}
}

func TestCheckFill(t *testing.T) {
	kept := map[string]bool{"2026-11-20": true, "2026-12-08": true}
	const today, first = "2026-12-10", "2026-11-20"
	for _, tc := range []struct {
		day   string
		cards int
		want  error
	}{
		{"2026-12-09", 1, nil},
		{"2026-12-10", 1, refuseNotPast},  // today is claimed, not filled
		{"2026-12-11", 1, refuseNotPast},  // the future
		{"2026-11-09", 1, refuseTooOld},   // 31 days back, window 30
		{"2026-11-19", 1, refuseTooEarly}, // before the history begins
		{"2026-12-08", 1, refuseKept},
		{"2026-12-09", 0, refuseNoCards},
		{"12/09/2026", 1, refuseBadDate},
	} {
		err := checkFill(tc.day, today, first, 30, kept, tc.cards)
		if !errors.Is(err, tc.want) && err != tc.want {
			t.Errorf("checkFill(%s, cards %d) = %v, want %v", tc.day, tc.cards, err, tc.want)
		}
	}
	// A member with no history at all has nothing to fill.
	if err := checkFill("2026-12-09", today, "", 30, nil, 5); err != refuseTooEarly {
		t.Errorf("no history: %v", err)
	}
}

func TestMonthGrid(t *testing.T) {
	month := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC) // a Tuesday
	kept := map[string]string{"2026-12-02": "claim", "2026-12-04": "card"}
	weeks, keptN := monthGrid(month, "2026-12-10", "2026-12-02", 5, kept, 1)
	if keptN != 2 {
		t.Errorf("kept = %d, want 2", keptN)
	}
	if len(weeks[0]) != 7 || weeks[0][0].State != "pad" || weeks[0][1].Day != 1 {
		t.Fatalf("week one must start Monday with Dec 1 on Tuesday: %+v", weeks[0])
	}
	state := map[int]string{}
	for _, w := range weeks {
		for _, c := range w {
			if c.Day > 0 {
				state[c.Day] = c.State
			}
		}
	}
	want := map[int]string{
		1: "before", 2: "claim", 3: "missed", 4: "card",
		5: "fill", 9: "fill", 10: "today", 11: "future",
	}
	for d, s := range want {
		if state[d] != s {
			t.Errorf("Dec %d = %q, want %q", d, state[d], s)
		}
	}
}

func TestPageMonthClamps(t *testing.T) {
	m, lo, hi := pageMonth("2020-01", "2026-12-10", "2026-10-03")
	if m.Format("2006-01") != "2026-10" || lo.Format("2006-01") != "2026-10" || hi.Format("2006-01") != "2026-12" {
		t.Errorf("clamp low: %v %v %v", m, lo, hi)
	}
	if m, _, _ := pageMonth("2030-05", "2026-12-10", "2026-10-03"); m.Format("2006-01") != "2026-12" {
		t.Errorf("clamp high: %v", m)
	}
	if m, _, _ := pageMonth("", "2026-12-10", ""); m.Format("2006-01") != "2026-12" {
		t.Errorf("default: %v", m)
	}
}

func TestConfigSettings(t *testing.T) {
	c := defaultConfig()
	c.applySetting("fill_window_days", "14")
	c.applySetting("max_cards", "0")
	c.applySetting("fill_window_days", "nope")
	c.applySetting("fill_window_days", "0") // a zero window would make cards useless
	if c.FillWindow != 14 || c.MaxCards != 0 {
		t.Errorf("config = %+v", c)
	}
}

func TestCardItemType(t *testing.T) {
	ty := cardItemType{}
	ctx := context.Background()
	for ref, ok := range map[string]bool{"": true, "3": true, "100": true, "0": false, "101": false, "x": false} {
		if err := ty.Validate(ctx, ref, 0); (err == nil) != ok {
			t.Errorf("Validate(%q) = %v, want ok=%v", ref, err, ok)
		}
	}
	if ty.Validate(ctx, "1", 30) == nil {
		t.Error("a card with a duration was accepted; cards do not expire")
	}
	info := ty.Describe(ctx, "3")
	if info.Kind != CardItemKind || info.Category != cardShelf || !strings.Contains(info.Note, "3 cards") {
		t.Errorf("describe = %+v", info)
	}
	if storeHref() != "/store?cat=attendance" {
		t.Errorf("store link = %q", storeHref())
	}
}

// memCal is an in-memory calendarStore over the same rules the PG store
// applies, so the page and the action can be exercised end to end.
type memCal struct {
	cfg   Config
	days  map[string]string
	cards int
	st    *State
}

func (m *memCal) Days(_ context.Context, _ int64, from, to string) (map[string]string, string, error) {
	out := map[string]string{}
	first := ""
	for d, k := range m.days {
		if first == "" || d < first {
			first = d
		}
		if d >= from && d <= to {
			out[d] = k
		}
	}
	return out, first, nil
}

func (m *memCal) Fill(_ context.Context, _ int64, day, today string, window int) error {
	kept := map[string]bool{}
	for d := range m.days {
		kept[d] = true
	}
	days := sortedDays(kept)
	first := ""
	if len(days) > 0 {
		first = days[0]
	}
	if err := checkFill(day, today, first, window, kept, m.cards); err != nil {
		return err
	}
	m.days[day] = "card"
	m.cards--
	kept[day] = true
	last, cur, long := runsOf(sortedDays(kept))
	m.st.LastClaim, m.st.Streak, m.st.Cards = last, cur, m.cards
	if long > m.st.Longest {
		m.st.Longest = long
	}
	return nil
}

func (m *memCal) AddCards(_ context.Context, _ int64, n, max int) (int, error) {
	if max > 0 && m.cards+n > max {
		return m.cards, cardLimitRefusal(m.cards, max)
	}
	m.cards += n
	return m.cards, nil
}
func (m *memCal) Settings(context.Context) (Config, error)          { return m.cfg, nil }
func (m *memCal) SaveSetting(context.Context, string, string) error { return nil }

// stateStore serves Get from the shared State the memCal updates.
type stateStore struct{ st *State }

func (s stateStore) Get(context.Context, int64) (State, error) { return *s.st, nil }
func (s stateStore) Claim(context.Context, int64, string, string) (int, int, bool, error) {
	return 0, 0, false, errors.New("not used")
}

func calendarFixture(t *testing.T) (*Plugin, *memCal) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	td, _ := time.Parse(dayLayout, today())
	day := func(n int) string { return td.AddDate(0, 0, -n).Format(dayLayout) }
	st := &State{LastClaim: day(1), Streak: 1, Longest: 2, TotalClaims: 3, Cards: 1}
	cal := &memCal{cfg: defaultConfig(), cards: 1, st: st,
		days: map[string]string{day(4): "claim", day(3): "claim", day(1): "claim"}}
	tmpl, err := template.ParseFS(tmplFS, "templates/*.html")
	if err != nil {
		t.Fatal(err)
	}
	p := &Plugin{st: stateStore{st}, cal: cal, tmpl: tmpl}
	p.core = &core.Core{Auth: core.NewAuth(core.AuthAdapter{
		CurrentUserFn: func(*gin.Context) (*core.User, bool) {
			return &core.User{ID: 7, Username: "tester", Role: core.RoleUser}, true
		},
	})}
	return p, cal
}

// The page draws the kept days, offers the missed one inside the window as a
// fill, and the fill spends a card and re-joins the run around the day.
func TestCalendarFillRejoinsTheRun(t *testing.T) {
	p, cal := calendarFixture(t)
	td, _ := time.Parse(dayLayout, today())
	gap := td.AddDate(0, 0, -2).Format(dayLayout)

	gc, _ := gin.CreateTestContext(httptest.NewRecorder())
	gc.Request = httptest.NewRequest(http.MethodGet, "/p/streak?m="+gap[:7], nil)
	out, err := p.renderStreakPage(gc)
	if err != nil {
		t.Fatal(err)
	}
	page := string(out)
	if !strings.Contains(page, `name="day" value="`+gap+`"`) {
		t.Error("the missed day inside the window is not offered as a fill")
	}
	if !strings.Contains(page, "is-claim") || !strings.Contains(page, "/store?cat=attendance") {
		t.Error("the page lacks the kept days or the link to buy cards")
	}

	w := httptest.NewRecorder()
	gc, _ = gin.CreateTestContext(w)
	gc.Request = httptest.NewRequest(http.MethodPost, "/p/streak/fill",
		strings.NewReader(url.Values{"day": {gap}}.Encode()))
	gc.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := p.actionFill(gc); err != nil {
		t.Fatal(err)
	}
	if loc := w.Header().Get("Location"); !strings.Contains(loc, "msg=filled") {
		t.Fatalf("fill redirect = %q", loc)
	}
	if cal.cards != 0 || cal.days[gap] != "card" {
		t.Errorf("cards = %d, day = %q", cal.cards, cal.days[gap])
	}
	// Four days in a row now end yesterday: the run is whole again.
	if cal.st.Streak != 4 || cal.st.Longest != 4 {
		t.Errorf("after fill: streak %d best %d, want 4 and 4", cal.st.Streak, cal.st.Longest)
	}

	// A second fill with no card left is refused with a code, not a 500.
	w = httptest.NewRecorder()
	gc, _ = gin.CreateTestContext(w)
	gc.Request = httptest.NewRequest(http.MethodPost, "/p/streak/fill",
		strings.NewReader(url.Values{"day": {td.AddDate(0, 0, -5).Format(dayLayout)}}.Encode()))
	gc.Request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if _, err := p.actionFill(gc); err != nil {
		t.Fatal(err)
	}
	if loc := w.Header().Get("Location"); !strings.Contains(loc, "err=") {
		t.Errorf("refused fill redirect = %q", loc)
	}
}

// Grant credits the pack and refuses past the hold limit with a sentence the
// buyer reads (the store refunds on any error).
func TestCardGrantRespectsTheLimit(t *testing.T) {
	p, cal := calendarFixture(t)
	cal.cfg.MaxCards = 3
	ty := cardItemType{p}
	label, err := ty.Grant(context.Background(), pluginapi.StorePurchase{UserID: 7, Ref: "2"})
	if err != nil || cal.cards != 3 || !strings.Contains(label, "2 attendance cards") {
		t.Fatalf("grant = %q %v, cards %d", label, err, cal.cards)
	}
	_, err = ty.Grant(context.Background(), pluginapi.StorePurchase{UserID: 7, Ref: "1"})
	var r pluginapi.StoreRefusal
	if !errors.As(err, &r) || cal.cards != 3 {
		t.Errorf("over the limit: %v, cards %d", err, cal.cards)
	}
}
