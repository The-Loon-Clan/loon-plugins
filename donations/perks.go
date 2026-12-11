package donations

import (
	"context"
	"strings"
)

// Which donor perks are actually delivered on this site.
//
// /help/donate lists eight perks and used to promise all of them as "granted
// automatically". Whether a perk exists is a property of the HOST — bonus
// points need the host to wire a rewards source, a profile border needs a
// cosmetics item — and this plugin cannot see any of that. So the host's
// operator says which are live, in donate_perks_live, and every perk not
// listed renders "Coming soon". Empty (the default) means none: a site that
// never configured this promises nothing it does not do.

// donorPerkKeys are the perk cards on /help/donate, in page order. The keys
// are what donate_perks_live holds. "lifetime" replaced "permanent"
// (2026-12-11): badges are permanent by default, so the card now speaks for
// ranks, which are not; a stale "permanent" in the setting is dropped on read.
var donorPerkKeys = []string{"immunity", "avatar", "border", "effects", "badge", "lifetime", "points", "extra"}

const settingPerksLive = "donate_perks_live"

// normalizePerksLive keeps only known keys, lowercased, deduplicated, in page
// order, so a typo is dropped on save rather than silently never matching.
func normalizePerksLive(csv string) string {
	want := map[string]bool{}
	for _, p := range strings.Split(csv, ",") {
		want[strings.ToLower(strings.TrimSpace(p))] = true
	}
	out := make([]string, 0, len(donorPerkKeys))
	for _, k := range donorPerkKeys {
		if want[k] {
			out = append(out, k)
		}
	}
	return strings.Join(out, ",")
}

// perksLive reads the live set. A read error renders as "nothing live", the
// direction that over-promises nothing.
func perksLive(ctx context.Context, s Settings) map[string]bool {
	live := map[string]bool{}
	if s == nil {
		return live
	}
	v, _ := s.GetSetting(ctx, settingPerksLive)
	for _, k := range strings.Split(normalizePerksLive(v), ",") {
		if k != "" {
			live[k] = true
		}
	}
	return live
}
