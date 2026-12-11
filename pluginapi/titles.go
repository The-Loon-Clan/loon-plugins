package pluginapi

import (
	"context"

	"github.com/the-loon-clan/loon/core"
)

// Titles are a catalogue the operator defines (cosmetics plugin), collected by
// members and worn one at a time (operator, 2026-12-10: "most will come from
// achievements with a medal; we could add some in the store"). This is how
// anything outside the cosmetics plugin hands one over: the rewards "title"
// payout, which is how an achievement pays a title, and anything else that
// grants.

// TitleGranterName is where the cosmetics plugin registers its TitleGranter.
const TitleGranterName = "cosmetics.titles.granter"

// TitleInfo is one catalogue title, for a picker.
type TitleInfo struct {
	Slug   string
	Text   string
	Rarity string
}

// TitleGranter hands a catalogue title to a member.
type TitleGranter interface {
	// GrantTitle adds the title to the member's collection. Idempotent:
	// granting a title they hold is a no-op reported as granted=false. An
	// unknown or retired slug is an error, so a payout pointing at a typo
	// stays pending where the operator can see it rather than settling having
	// handed over nothing.
	GrantTitle(ctx context.Context, userID int64, slug, source string) (granted bool, err error)
	// Titles lists the active catalogue, for a picker (the rewards admin's
	// title line).
	Titles(ctx context.Context) ([]TitleInfo, error)
}

// LookupTitleGranter resolves the registered granter. Absent is normal on a
// host without the cosmetics plugin.
func LookupTitleGranter(c *core.Core) (TitleGranter, bool) {
	if c == nil {
		return nil, false
	}
	v, ok := c.Lookup(TitleGranterName)
	if !ok {
		return nil, false
	}
	g, ok := v.(TitleGranter)
	return g, ok
}
