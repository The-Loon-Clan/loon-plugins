package dailyreward

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
	"github.com/the-loon-clan/loon/core"
)

// The streak calendar (operator, 2026-12-10): the home card opens a calendar
// of the days you kept. A missed day can be filled with an attendance card,
// bought in the store and spent by clicking that day. Filling is a deliberate
// act rather than an automatic saver, and it re-joins the run around the day.
//
// Which days can be filled is bounded: never today or later, never further
// back than the operator's window, and never before the member's history
// begins (their first kept day). The history begins with migration 002; it
// was back-filled with each member's run at that moment, which is the only
// part of the past the old one-row record can vouch for.

const dayLayout = "2006-01-02"

// calendarStore is the history half of the store. Split from Store so the
// claim's test doubles need not grow methods they never call.
type calendarStore interface {
	// Days returns the member's kept days between from and to inclusive
	// (day -> "claim" | "card"), and their first kept day ever ("" for none).
	Days(ctx context.Context, userID int64, from, to string) (map[string]string, string, error)
	// Fill spends one card on day. A refusal the member can act on is a
	// fillRefusal; anything else is a failure.
	Fill(ctx context.Context, userID int64, day, today string, window int) error
	// AddCards gives a member n cards, refusing to take them past max (0 is
	// no limit). Returns how many they now hold.
	AddCards(ctx context.Context, userID int64, n, max int) (int, error)
	Settings(ctx context.Context) (Config, error)
	SaveSetting(ctx context.Context, key, value string) error
}

// Config is the operator's knobs, already typed.
type Config struct {
	// FillWindow is how many days back a missed day may still be filled.
	FillWindow int
	// MaxCards is the most attendance cards one member may hold; 0 is no
	// limit.
	MaxCards int
}

func defaultConfig() Config { return Config{FillWindow: 30, MaxCards: 20} }

// applySetting overrides one knob from its stored text. An unreadable value
// keeps the default: a typo in the admin form must not break the calendar.
func (c *Config) applySetting(key, value string) {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || n < 0 {
		return
	}
	switch key {
	case "fill_window_days":
		if n >= 1 {
			c.FillWindow = n
		}
	case "max_cards":
		c.MaxCards = n
	}
}

// fillRefusal is a CODE the calendar turns into words (streak_page.html).
type fillRefusal string

func (r fillRefusal) Error() string { return "dailyreward: fill refused: " + string(r) }

const (
	refuseBadDate  fillRefusal = "baddate"
	refuseNotPast  fillRefusal = "notpast"
	refuseTooOld   fillRefusal = "tooold"
	refuseTooEarly fillRefusal = "beforestart"
	refuseKept     fillRefusal = "kept"
	refuseNoCards  fillRefusal = "nocards"
)

// checkFill decides whether day may be filled. first is the member's first
// kept day; kept holds the days already kept.
func checkFill(day, today, first string, window int, kept map[string]bool, cards int) error {
	d, err := time.Parse(dayLayout, day)
	if err != nil {
		return refuseBadDate
	}
	t, err := time.Parse(dayLayout, today)
	if err != nil {
		return refuseBadDate
	}
	switch {
	case !d.Before(t):
		return refuseNotPast
	case t.Sub(d) > time.Duration(window)*24*time.Hour:
		return refuseTooOld
	case first == "" || day < first:
		return refuseTooEarly
	case kept[day]:
		return refuseKept
	case cards <= 0:
		return refuseNoCards
	}
	return nil
}

// runsOf reads a member's kept days (sorted, unique): the last day, the run
// ending on it, and the longest run anywhere.
func runsOf(days []string) (last string, current, longest int) {
	var prev time.Time
	run := 0
	for _, s := range days {
		d, err := time.Parse(dayLayout, s)
		if err != nil {
			continue
		}
		if run > 0 && d.Sub(prev) == 24*time.Hour {
			run++
		} else {
			run = 1
		}
		if run > longest {
			longest = run
		}
		prev, last = d, s
	}
	return last, run, longest
}

// sortedDays is the keys of a kept-day set, in order.
func sortedDays(kept map[string]bool) []string {
	out := make([]string, 0, len(kept))
	for d := range kept {
		out = append(out, d)
	}
	sort.Strings(out)
	return out
}

// ── the page ────────────────────────────────────────────────────────────

// dayCell is one square of the month grid.
type dayCell struct {
	Day  int
	Date string
	// State: "pad" (another month), "claim", "card", "fill" (missed, and a
	// card could fill it), "missed", "today" (not claimed yet), "future",
	// "before" (before the history began).
	State string
	Today bool
}

type streakVM struct {
	Streak, Best, Claims, Cards int
	// Live is false when the stored run has lapsed: the next claim starts
	// over, and the page should not call it current.
	Live      bool
	MaxCards  int
	Window    int
	Month     string
	PrevHref  string
	NextHref  string
	Weekdays  []string
	Weeks     [][]dayCell
	KeptMonth int
	StoreHref string
	CSRFToken string
	Msg, Err  string
}

// cardShelf is the store section attendance cards are listed under.
const cardShelf = "Attendance"

// storeHref is the shelf's link. The store derives a section's key from its
// name the same way (lower case, runs of anything else to one dash).
func storeHref() string { return "/store?" + url.Values{"cat": {strings.ToLower(cardShelf)}}.Encode() }

// monthGrid lays one month out Monday-first.
func monthGrid(month time.Time, today, first string, window int, kept map[string]string, cards int) ([][]dayCell, int) {
	start := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC)
	lead := (int(start.Weekday()) + 6) % 7 // Monday = 0
	t, _ := time.Parse(dayLayout, today)
	var cells []dayCell
	for i := 0; i < lead; i++ {
		cells = append(cells, dayCell{State: "pad"})
	}
	keptN := 0
	for d := start; d.Month() == start.Month(); d = d.AddDate(0, 0, 1) {
		s := d.Format(dayLayout)
		c := dayCell{Day: d.Day(), Date: s, Today: s == today}
		switch kind := kept[s]; {
		case kind != "":
			c.State = kind
			keptN++
		case s == today:
			c.State = "today"
		case d.After(t):
			c.State = "future"
		case first == "" || s < first:
			c.State = "before"
		case t.Sub(d) <= time.Duration(window)*24*time.Hour:
			c.State = "fill"
		default:
			c.State = "missed"
		}
		cells = append(cells, c)
	}
	for len(cells)%7 != 0 {
		cells = append(cells, dayCell{State: "pad"})
	}
	var weeks [][]dayCell
	for i := 0; i < len(cells); i += 7 {
		weeks = append(weeks, cells[i:i+7])
	}
	return weeks, keptN
}

// pageMonth reads ?m=YYYY-MM, clamped to [the first kept month, this month].
func pageMonth(q, today, first string) (month, lo, hi time.Time) {
	t, _ := time.Parse(dayLayout, today)
	hi = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	lo = hi
	if f, err := time.Parse(dayLayout, first); err == nil {
		lo = time.Date(f.Year(), f.Month(), 1, 0, 0, 0, 0, time.UTC)
	}
	month = hi
	if m, err := time.Parse("2006-01", q); err == nil {
		month = m
	}
	if month.Before(lo) {
		month = lo
	}
	if month.After(hi) {
		month = hi
	}
	return month, lo, hi
}

func monthHref(m time.Time) string { return "/p/streak?m=" + m.Format("2006-01") }

func (p *Plugin) renderStreakPage(gc *gin.Context) (template.HTML, error) {
	u, ok := p.core.Auth.CurrentUser(gc)
	if !ok || u == nil {
		return "", nil // the view is members-only; the host gates before this
	}
	ctx := gc.Request.Context()
	st, err := p.st.Get(ctx, u.ID)
	if err != nil {
		return "", err
	}
	cfg, err := p.cal.Settings(ctx)
	if err != nil {
		return "", err
	}
	td := today()
	// first is needed before the month is known, so read it with an empty
	// range, then the month itself.
	_, first, err := p.cal.Days(ctx, u.ID, td, td)
	if err != nil {
		return "", err
	}
	month, lo, hi := pageMonth(gc.Query("m"), td, first)
	end := month.AddDate(0, 1, -1)
	kept, _, err := p.cal.Days(ctx, u.ID, month.Format(dayLayout), end.Format(dayLayout))
	if err != nil {
		return "", err
	}
	weeks, keptN := monthGrid(month, td, first, cfg.FillWindow, kept, st.Cards)
	vm := streakVM{
		Streak: st.Streak, Best: st.Longest, Claims: st.TotalClaims, Cards: st.Cards,
		Live:     Status{Streak: st.Streak, LastClaim: st.LastClaim}.LiveStreak(time.Now()) > 0,
		MaxCards: cfg.MaxCards, Window: cfg.FillWindow,
		Month:    month.Format("January 2006"),
		Weekdays: []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"},
		Weeks:    weeks, KeptMonth: keptN,
		StoreHref: storeHref(),
		CSRFToken: pluginapi.CSRFToken(p.core, gc),
		Msg:       gc.Query("msg"), Err: gc.Query("err"),
	}
	if vm.Err == "" && gc.Query("error") != "" {
		vm.Err = "failed" // the host's own marker after an action returned an error
	}
	if month.After(lo) {
		vm.PrevHref = monthHref(month.AddDate(0, -1, 0))
	}
	if month.Before(hi) {
		vm.NextHref = monthHref(month.AddDate(0, 1, 0))
	}
	var buf bytes.Buffer
	if err := p.tmpl.ExecuteTemplate(&buf, "streak_page.html", vm); err != nil {
		return "", err
	}
	return template.HTML(buf.String()), nil
}

// actionFill spends a card on the day the member clicked.
func (p *Plugin) actionFill(gc *gin.Context) (template.HTML, error) {
	u, ok := p.core.Auth.CurrentUser(gc)
	if !ok || u == nil {
		gc.Redirect(http.StatusSeeOther, "/login")
		return "", nil
	}
	ctx := gc.Request.Context()
	day := strings.TrimSpace(gc.PostForm("day"))
	back := "/p/streak"
	if len(day) >= 7 {
		back = "/p/streak?m=" + url.QueryEscape(day[:7])
	}
	sep := "?"
	if strings.Contains(back, "?") {
		sep = "&"
	}
	cfg, err := p.cal.Settings(ctx)
	if err != nil {
		return "", err
	}
	if err := p.cal.Fill(ctx, u.ID, day, today(), cfg.FillWindow); err != nil {
		var r fillRefusal
		if errors.As(err, &r) {
			gc.Redirect(http.StatusSeeOther, back+sep+"err="+url.QueryEscape(string(r)))
			return "", nil
		}
		return "", err
	}
	gc.Redirect(http.StatusSeeOther, back+sep+"msg=filled")
	return "", nil
}

// ── admin settings ─────────────────────────────────────────────────────

type settingsVM struct {
	Config
	CSRFToken string
	Msg       string
}

func (p *Plugin) renderSettings(gc *gin.Context) (template.HTML, error) {
	cfg, err := p.cal.Settings(gc.Request.Context())
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	if err := p.tmpl.ExecuteTemplate(&buf, "streak_settings.html", settingsVM{
		Config: cfg, CSRFToken: pluginapi.CSRFToken(p.core, gc), Msg: gc.Query("msg"),
	}); err != nil {
		return "", err
	}
	return template.HTML(buf.String()), nil
}

func (p *Plugin) actionSaveSettings(gc *gin.Context) (template.HTML, error) {
	ctx := gc.Request.Context()
	for _, key := range []string{"fill_window_days", "max_cards"} {
		if v, ok := gc.GetPostForm(key); ok {
			if err := p.cal.SaveSetting(ctx, key, strings.TrimSpace(v)); err != nil {
				return "", err
			}
		}
	}
	gc.Redirect(http.StatusSeeOther, "/admin/settings/dailyreward?msg=saved")
	return "", nil
}

// registerCalendar adds the page, its fill action and the admin section.
func (p *Plugin) registerCalendar(c *core.Core) error {
	pluginapi.RegisterStylesheet(c, "dailyreward", streakCSS)
	if err := c.RegisterView(core.View{
		Slug: "streak", Title: "Login streak", Slot: core.SlotSitePage,
		Description: "The days you kept, and the ones a card can fill.",
		MinRole:     core.RoleUser,
		Render:      p.renderStreakPage,
		Actions: map[string]func(*gin.Context) (template.HTML, error){
			"fill": p.actionFill,
		},
	}); err != nil {
		return err
	}
	if err := c.RegisterView(core.View{
		Slug: "dailyreward", Title: "Daily reward", Slot: core.SlotAdminSettings,
		MinRole: core.RoleAdmin,
		Render:  p.renderSettings,
		Actions: map[string]func(*gin.Context) (template.HTML, error){
			"save": p.actionSaveSettings,
		},
	}); err != nil {
		return err
	}
	if err := c.Register(pluginapi.StoreItemTypePrefix+CardItemKind, cardItemType{p}); err != nil {
		return fmt.Errorf("dailyreward: register attendance card: %w", err)
	}
	return nil
}
