package pluginapi

import (
	"context"
	"sync"
	"time"

	"github.com/the-loon-clan/loon/core"
)

// The donor badge (operator, 2026-12-11: "a simple donator badge, just change
// the color"): one star beside a member's name, its colour stepping up the
// donate page's tiers. The HOST knows who donated what and whether they hid
// it, and registers DonorBadges; anything drawing a member asks MemberDonorBadge.

// DonorBadgesName is where the host registers its DonorBadges.
const DonorBadgesName = "donations.badges"

// DonorBadge is one member's donor standing. Tier is empty for a member with
// none, or one who hid it.
type DonorBadge struct {
	Tier string // the tier's name, for the tooltip ("Patron")
	// Color is the badge colour on the store's rarity ladder: common, rare,
	// legendary or mythic.
	Color string
}

// DonorBadges reports the badge for each of these members; absent members
// have none.
type DonorBadges func(ctx context.Context, userIDs []int64) (map[int64]DonorBadge, error)

// LookupDonorBadges resolves the host's implementation.
func LookupDonorBadges(c *core.Core) (DonorBadges, bool) {
	if c == nil {
		return nil, false
	}
	v, ok := c.Lookup(DonorBadgesName)
	if !ok {
		return nil, false
	}
	f, ok := v.(DonorBadges)
	return f, ok
}

// donorTTL is how stale a drawn badge may be: a donation or a hide is seen
// within a minute.
const donorTTL = time.Minute

var donorCache struct {
	mu   sync.Mutex
	byID map[int64]donorEntry
}

type donorEntry struct {
	b  DonorBadge
	at time.Time
}

// MemberDonorBadge is one member's badge, cached briefly because the callers
// are template helpers drawing one author per post.
func MemberDonorBadge(c *core.Core, userID int64) DonorBadge {
	if c == nil || userID <= 0 {
		return DonorBadge{}
	}
	now := time.Now()
	donorCache.mu.Lock()
	if e, ok := donorCache.byID[userID]; ok && now.Sub(e.at) < donorTTL {
		donorCache.mu.Unlock()
		return e.b
	}
	donorCache.mu.Unlock()

	var b DonorBadge
	if f, ok := LookupDonorBadges(c); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		got, err := f(ctx, []int64{userID})
		cancel()
		if err == nil {
			b = got[userID]
		}
	}
	donorCache.mu.Lock()
	if donorCache.byID == nil || len(donorCache.byID) > 10000 {
		donorCache.byID = map[int64]donorEntry{}
	}
	donorCache.byID[userID] = donorEntry{b: b, at: now}
	donorCache.mu.Unlock()
	return b
}
