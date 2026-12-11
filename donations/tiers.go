package donations

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
)

// DonorTier is one rung of the donor ladder as the donate page renders it.
//
// Icon is a short string — an emoji, or nothing. The plugin does not care what
// it is and will not validate it: a site that wants no icons leaves it empty
// and the column collapses.
type DonorTier struct {
	Icon  string `json:"icon"`
	Name  string `json:"name"`
	Perks string `json:"perks"`
	Price string `json:"price"`
}

// defaultDonorTiers is the ladder a host gets when it has configured none.
//
// It used to be five hardcoded cards in help_donate.html named Rain, Storm,
// Monsoon, Typhoon and Legendary Supporter — a weather ladder, which is the
// motif of the site this plugin was lifted out of (ame, rain) and means
// nothing anywhere else. The template's own comment already knew: "Tiers are
// currently static. To make them admin-editable wire them to `donate_tiers`
// settings (TODO)."
//
// forum's RepBadge seam states the rule this follows: "what the earned tiers
// are called... is the operator's decision, and a plugin that hardcoded one
// site's ladder would ship those words to every adopter."
//
// So the default is deliberately plain. It is a starting point an operator
// replaces, not a theme they inherit.
var defaultDonorTiers = []DonorTier{
	{Icon: "", Name: "Supporter", Perks: "Badge · Bonus Points", Price: "$5+"},
	{Icon: "", Name: "Patron", Perks: "Badge · Border · Bonus Points", Price: "$25+"},
	{Icon: "", Name: "Benefactor", Perks: "Badge · Border · Effects · Bonus Points", Price: "$50+"},
	{Icon: "", Name: "Champion", Perks: "All Perks · Exclusive Theme · More", Price: "$100+"},
	{Icon: "", Name: "Founder", Perks: "All Perks · Custom Flair · Hall of Fame", Price: "$250+"},
}

// donorTiers reads the operator's ladder, or returns the default.
//
// The setting is a JSON array of DonorTier. Malformed JSON falls back to the
// default rather than rendering an empty section: a donate page with no tiers
// looks like a site that offers nothing for donating, which is a worse answer
// to a typo than showing the defaults.
//
// An EMPTY array is honoured, though — a site that deliberately has no tiers
// says so with [], and that is different from having never configured any.
func donorTiers(ctx context.Context, s Settings) []DonorTier {
	if s == nil {
		return defaultDonorTiers
	}
	raw, err := s.GetSetting(ctx, "donate_tiers")
	if err != nil || strings.TrimSpace(raw) == "" {
		return defaultDonorTiers
	}
	var out []DonorTier
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return defaultDonorTiers
	}
	return out
}

// tierStep is one rung of the vertical tier track on the donate page
// (operator, 2026-12-11: fill a line like the achievements track, but
// vertical): the tier, the dollars it starts at, its colour, whether the
// viewer has reached it, and how far the rail below it is filled toward the
// next tier.
type tierStep struct {
	DonorTier
	Min     float64
	Color   string
	Reached bool
	// Current marks the highest tier reached: its star is the one the
	// member wears now, so it is drawn a little louder.
	Current bool
	Fill    int // 0-100, the rail from this tier to the next
	// NextColor is the next tier's colour; the rail fades into it.
	NextColor string
	Last      bool
}

// tierColors colours the steps in order, on the store's rarity ladder.
var tierColors = []string{"common", "rare", "legendary", "mythic"}

// tierPriceMin reads the dollars out of a price label ("$25+" is 25).
func tierPriceMin(price string) (float64, bool) {
	num := strings.TrimFunc(price, func(r rune) bool { return (r < '0' || r > '9') && r != '.' })
	v, err := strconv.ParseFloat(num, 64)
	return v, err == nil && v > 0
}

// tierTrack lays the tiers out against what the viewer has donated in
// total. Tiers whose price has no number still show, unfilled.
func tierTrack(tiers []DonorTier, donated float64) []tierStep {
	out := make([]tierStep, 0, len(tiers))
	for i, t := range tiers {
		c := tierColors[len(tierColors)-1]
		if i < len(tierColors) {
			c = tierColors[i]
		}
		// The top tier wears the store's multi-coloured Mythic gradient
		// (operator, 2026-12-11).
		if i == len(tiers)-1 {
			c = "prism"
		}
		min, _ := tierPriceMin(t.Price)
		out = append(out, tierStep{DonorTier: t, Min: min, Color: c, Reached: min > 0 && donated >= min})
	}
	for i := range out {
		out[i].Current = out[i].Reached && (i == len(out)-1 || !out[i+1].Reached)
		if i == len(out)-1 {
			out[i].Last = true
			break
		}
		out[i].NextColor = out[i+1].Color
		lo, hi := out[i].Min, out[i+1].Min
		switch {
		case hi <= lo || donated <= lo:
			out[i].Fill = 0
		case donated >= hi:
			out[i].Fill = 100
		default:
			out[i].Fill = int((donated - lo) * 100 / (hi - lo))
		}
	}
	return out
}

// nextTier is the first tier the viewer has not reached, and how many
// dollars are left to it.
func nextTier(steps []tierStep, donated float64) (*tierStep, float64) {
	for i := range steps {
		if !steps[i].Reached && steps[i].Min > 0 {
			return &steps[i], steps[i].Min - donated
		}
	}
	return nil, 0
}
