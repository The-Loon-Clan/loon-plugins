package pluginapi

import (
	"context"

	"github.com/the-loon-clan/loon/core"
)

// Earned ranks are shown only with the member's consent (operator,
// 2026-12-10). On ameNZB the earned ladder is Uploader / Power / Elite /
// Master Uploader, earned from releases contributed — anonymous ones
// included — so a visible earned rank says "this member uploads". A member
// must opt in before anyone else sees it: badge, name colour, rosters, chat
// roles. The rank itself still counts.
//
// The HOST owns the preference (it lives with the member's other privacy
// settings) and registers this before Boot. The ranks plugin asks it when it
// draws an earned rank. A host that registers none has chosen not to gate,
// and earned ranks show as before.

// EarnedRankConsentName is where the host registers its EarnedRankConsent.
const EarnedRankConsentName = "ranks.earned.consent"

// EarnedRankConsent reports which of these members have agreed to show an
// earned rank. Members absent from the map have not.
type EarnedRankConsent func(ctx context.Context, userIDs []int64) (map[int64]bool, error)

// LookupEarnedRankConsent resolves the host's consent check; ok is false when
// the host registered none (earned ranks then show without asking).
func LookupEarnedRankConsent(c *core.Core) (EarnedRankConsent, bool) {
	if c == nil {
		return nil, false
	}
	v, ok := c.Lookup(EarnedRankConsentName)
	if !ok {
		return nil, false
	}
	f, ok := v.(EarnedRankConsent)
	return f, ok
}
