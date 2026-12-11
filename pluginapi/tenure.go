package pluginapi

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/the-loon-clan/loon/core"
)

// Rank tenure (operator, 2026-12-10): a member's rank, beside their name on
// their profile and on forum posts, with how long they have held it — "Arashi
// · 7 mo", or "for life" for a lifetime rank. Continuous: a lapse starts the
// count again (Badge.Since).
//
// Resolved through GroupDisplay with a short per-member cache, for the same
// reason the cosmetics cache exists: the callers are template helpers drawing
// one author per post, with no request context to memoise against.

// Tenure is one member's most prominent rank and how long they have held it.
// Name is empty when they hold no visible rank.
type Tenure struct {
	Name  string
	Color string // the badge colour class suffix, as Badge.Color
	// Lifetime is a paid rank held for good.
	Lifetime bool
	Since    time.Time
	// Short is the compact span for a badge ("12 d", "7 mo", "2 yr");
	// Long is the tooltip's ("7 months").
	Short, Long string
}

// tenureTTL is how stale a drawn tenure may be. A rank changes when it is
// bought or lapses, and a minute's lag on a badge is invisible.
const tenureTTL = time.Minute

var tenureCache struct {
	mu   sync.Mutex
	byID map[int64]tenureEntry
}

type tenureEntry struct {
	t  Tenure
	at time.Time
}

// RankTenure returns a member's tenure, the zero value without a rank or a
// ranks plugin.
func RankTenure(c *core.Core, userID int64) Tenure {
	if c == nil || userID <= 0 {
		return Tenure{}
	}
	now := time.Now()
	tenureCache.mu.Lock()
	if e, ok := tenureCache.byID[userID]; ok && now.Sub(e.at) < tenureTTL {
		tenureCache.mu.Unlock()
		return e.t
	}
	tenureCache.mu.Unlock()

	var t Tenure
	if gd, ok := LookupGroupDisplay(c); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		badges, err := gd.BadgesFor(ctx, userID)
		cancel()
		if err == nil && len(badges) > 0 {
			t = TenureOf(badges[0], now)
		}
	}
	tenureCache.mu.Lock()
	if tenureCache.byID == nil || len(tenureCache.byID) > 10000 {
		tenureCache.byID = map[int64]tenureEntry{}
	}
	tenureCache.byID[userID] = tenureEntry{t: t, at: now}
	tenureCache.mu.Unlock()
	return t
}

// TenureOf describes one badge at now.
func TenureOf(b Badge, now time.Time) Tenure {
	t := Tenure{Name: b.Name, Color: b.Color, Since: b.Since}
	if b.ExpiresAt == nil && b.Kind == "paid" {
		t.Lifetime = true
		t.Short, t.Long = "for life", "for life"
		return t
	}
	if b.Since.IsZero() {
		return t
	}
	t.Short, t.Long = spanWords(b.Since, now)
	return t
}

// spanWords renders the time since a start, short and long.
func spanWords(since, now time.Time) (string, string) {
	days := int(now.Sub(since).Hours() / 24)
	if days < 1 {
		return "new", "since today"
	}
	months := monthsBetween(since, now)
	switch {
	case months < 1:
		return fmt.Sprintf("%d d", days), plural(days, "day")
	case months < 12:
		return fmt.Sprintf("%d mo", months), plural(months, "month")
	}
	years, rest := months/12, months%12
	long := plural(years, "year")
	if rest > 0 {
		long += ", " + plural(rest, "month")
	}
	return fmt.Sprintf("%d yr", years), long
}

// monthsBetween counts whole calendar months from a to b.
func monthsBetween(a, b time.Time) int {
	m := (b.Year()-a.Year())*12 + int(b.Month()) - int(a.Month())
	if b.Day() < a.Day() {
		m--
	}
	if m < 0 {
		return 0
	}
	return m
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}
