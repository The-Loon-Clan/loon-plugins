package achievements

import (
	"context"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

// The member page (operator, 2026-12-10): an overview — how far along you
// are, the badge you are closest to, each category as a row of badges, your
// latest unlocks — with a tab per category for the full cards.
//
// Plain words come from the rewards plugin's source catalogue
// (pluginapi.SourceLabelsName) — the same labels its admin dropdowns use. A
// host without it gets the achievement's own description and one group.
//
// Badge tiers reuse the store's ladder and colours, so a Mythic badge and a
// Mythic item read as the same thing. Within one series (achievements that
// measure the same metric) the steps climb it in threshold order.
var boardTiers = []string{"common", "rare", "legendary", "mythic"}

// secretGroup is where hidden achievements are shelved: shown once earned,
// counted as "?" until then.
const secretGroup = "Secret"

type badgeCard struct {
	Name        string
	Description string
	Tier        string
	Icon        string
	ImagePath   string
	Earned      bool
	Pending     bool
	EarnedAt    time.Time
	// HasProgress: a metric badge (a trigger badge completes in one go and
	// has no "4 of 10" to show).
	HasProgress bool
	Progress    int64
	Threshold   int64
	Percent     int
	Units       string
	Pays        bool
	Group       string

	metric  string
	ordinal int
}

// Remaining is what is left to the threshold.
func (c badgeCard) Remaining() int64 { return c.Threshold - c.Progress }

type badgeGroup struct {
	Key, Label    string
	Cards         []badgeCard
	Earned, Total int
	// Locked is how many hidden badges in a group are still "?" — only the
	// Secret group has any.
	Locked int
	Href   string
}

// Percent is the group's share earned, 0-100.
func (g badgeGroup) Percent() int {
	if g.Total == 0 {
		return 0
	}
	return g.Earned * 100 / g.Total
}

type boardVM struct {
	SignedIn      bool
	Earned, Total int
	Groups        []badgeGroup
	// Tab is the open category's key; empty is the overview. Active is that
	// category, nil on the overview or for a key that matches none.
	Tab    string
	Active *badgeGroup
	// NextUp is the unearned badge the viewer is closest to; nil when none
	// has progress.
	NextUp *badgeCard
	// Latest is the viewer's most recent unlocks, newest first.
	Latest    []badgeCard
	ThisMonth int
	LatestAt  time.Time
	OverHref  string

	Hidden    bool
	CSRFToken string
	Msg, Err  string
}

// Percent is the share earned, 0-100.
func (v boardVM) Percent() int {
	if v.Total == 0 {
		return 0
	}
	return v.Earned * 100 / v.Total
}

// groupKey is a category's URL key: "Uploads & requests" → "uploads-requests".
func groupKey(label string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(label) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
			continue
		}
		if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

// buildBoard turns achievements (with the viewer's standing, or none) into
// the board. defs supplies what Achievement does not carry: the reward, the
// trigger and the ordinal. labels maps a metric or trigger key to its
// member-facing words. now dates "this month".
func buildBoard(all []Achievement, defs []AchievementDef, labels map[string]pluginapi.SourceLabel, now time.Time) boardVM {
	bySlug := make(map[string]AchievementDef, len(defs))
	secretTotal := 0
	for _, d := range defs {
		bySlug[d.Slug] = d
		if d.Enabled && d.Hidden {
			secretTotal++
		}
	}
	var cards []badgeCard
	secretEarned := 0
	for _, a := range all {
		d, ok := bySlug[a.Slug]
		// A disabled badge stays on the board for whoever earned it — it is
		// still theirs — and leaves it for everyone else.
		if !ok || (!d.Enabled && !a.Earned()) {
			continue
		}
		// A secret badge shows only once earned; until then it is a "?".
		if a.Hidden && !a.Earned() {
			continue
		}
		key := a.Metric
		if key == "" {
			key = d.Trigger
		}
		lbl := labels[key]
		c := badgeCard{
			Name: a.Name, Description: a.Description,
			Icon: a.Icon, ImagePath: a.ImagePath,
			Earned: a.Earned(), Pending: a.State == AchievementPending, EarnedAt: a.EarnedAt,
			HasProgress: a.Metric != "" && a.Threshold > 0,
			Progress:    a.Progress, Threshold: a.Threshold,
			Pays:  d.RewardSlug != "",
			Group: lbl.Group, metric: a.Metric, ordinal: d.Ordinal,
		}
		if a.Hidden {
			c.Group = secretGroup
			if d.Enabled {
				secretEarned++
			}
		}
		if c.Name == "" {
			c.Name = a.Slug
		}
		if c.Description == "" {
			c.Description = lbl.Label
		}
		c.Units = lbl.Units
		if a.Threshold == 1 && lbl.Unit != "" {
			c.Units = lbl.Unit
		}
		if c.HasProgress {
			p := c.Progress
			if p > c.Threshold {
				p = c.Threshold
			}
			if p < 0 {
				p = 0
			}
			c.Progress = p
			c.Percent = int(p * 100 / c.Threshold)
		}
		if c.Group == "" {
			c.Group = "Other"
		}
		cards = append(cards, c)
	}

	// Tiers: a series is the badges sharing a metric, climbed by threshold.
	series := map[string][]int{}
	for i, c := range cards {
		cards[i].Tier = boardTiers[0]
		if c.metric != "" {
			series[c.metric] = append(series[c.metric], i)
		}
	}
	for _, idx := range series {
		sort.SliceStable(idx, func(a, b int) bool { return cards[idx[a]].Threshold < cards[idx[b]].Threshold })
		for step, i := range idx {
			if step >= len(boardTiers) {
				step = len(boardTiers) - 1
			}
			cards[i].Tier = boardTiers[step]
		}
	}

	// Groups alphabetically, with Other and then Secret last.
	rank := func(g string) int {
		switch g {
		case secretGroup:
			return 2
		case "Other":
			return 1
		}
		return 0
	}
	sort.SliceStable(cards, func(i, j int) bool {
		if cards[i].Group != cards[j].Group {
			if ri, rj := rank(cards[i].Group), rank(cards[j].Group); ri != rj {
				return ri < rj
			}
			return cards[i].Group < cards[j].Group
		}
		if cards[i].metric != cards[j].metric {
			return cards[i].metric < cards[j].metric
		}
		if cards[i].Threshold != cards[j].Threshold {
			return cards[i].Threshold < cards[j].Threshold
		}
		return cards[i].ordinal < cards[j].ordinal
	})

	var vm boardVM
	for _, c := range cards {
		if n := len(vm.Groups); n == 0 || vm.Groups[n-1].Label != c.Group {
			vm.Groups = append(vm.Groups, badgeGroup{Label: c.Group, Key: groupKey(c.Group)})
		}
		g := &vm.Groups[len(vm.Groups)-1]
		g.Cards = append(g.Cards, c)
		g.Total++
		if c.Earned {
			g.Earned++
		}
	}
	// The Secret group exists while any secret does, earned or not: its "?"s
	// are the point.
	if locked := secretTotal - secretEarned; locked > 0 {
		n := len(vm.Groups)
		if n == 0 || vm.Groups[n-1].Label != secretGroup {
			vm.Groups = append(vm.Groups, badgeGroup{Label: secretGroup, Key: groupKey(secretGroup)})
			n++
		}
		g := &vm.Groups[n-1]
		g.Locked = locked
		g.Total += locked
	}
	for _, g := range vm.Groups {
		vm.Earned += g.Earned
		vm.Total += g.Total
	}

	// Next up: the closest unearned badge with progress, by share done, then
	// by the least left.
	var best *badgeCard
	for i := range cards {
		c := &cards[i]
		// At 100% it is met and waiting on the next evaluation, not "next".
		if c.Earned || !c.HasProgress || c.Progress <= 0 || c.Percent >= 100 {
			continue
		}
		if best == nil || c.Percent > best.Percent ||
			(c.Percent == best.Percent && c.Remaining() < best.Remaining()) {
			best = c
		}
	}
	if best != nil {
		nu := *best
		vm.NextUp = &nu
	}

	// Latest unlocks, newest first; this month's count; the latest date.
	for _, c := range cards {
		if c.Earned && !c.EarnedAt.IsZero() {
			vm.Latest = append(vm.Latest, c)
			if c.EarnedAt.Year() == now.Year() && c.EarnedAt.Month() == now.Month() {
				vm.ThisMonth++
			}
		}
	}
	sort.SliceStable(vm.Latest, func(i, j int) bool { return vm.Latest[i].EarnedAt.After(vm.Latest[j].EarnedAt) })
	if len(vm.Latest) > 0 {
		vm.LatestAt = vm.Latest[0].EarnedAt
	}
	if len(vm.Latest) > 8 {
		vm.Latest = vm.Latest[:8]
	}
	return vm
}

// withTab sets the open category and every link the page draws.
func (v *boardVM) withTab(tab string) {
	v.OverHref = "/p/achievements"
	for i := range v.Groups {
		g := &v.Groups[i]
		g.Href = "/p/achievements?" + url.Values{"cat": {g.Key}}.Encode()
		if g.Key == tab {
			v.Tab, v.Active = tab, g
		}
	}
}

// sourceLabels resolves the rewards catalogue's words, keyed by source.
// Absent capability or a failed read is an empty map: the board then says
// each badge's own description, ungrouped.
func (p *Plugin) sourceLabels(ctx context.Context) map[string]pluginapi.SourceLabel {
	out := map[string]pluginapi.SourceLabel{}
	if p.core == nil {
		return out
	}
	v, ok := p.core.Lookup(pluginapi.SourceLabelsName)
	if !ok {
		return out
	}
	fn, ok := v.(pluginapi.SourceLabelsFunc)
	if !ok {
		return out
	}
	list, err := fn(ctx)
	if err != nil {
		return out
	}
	for _, l := range list {
		out[l.Key] = l
	}
	return out
}

// boardFor builds the board for a viewer (0 = signed out: every badge,
// locked, no progress).
func (p *Plugin) boardFor(gc *gin.Context, userID int64) (boardVM, error) {
	ctx := gc.Request.Context()
	defs, err := p.store.ListAchievementDefs(ctx)
	if err != nil {
		return boardVM{}, err
	}
	var all []Achievement
	if userID > 0 {
		all, err = p.store.Achievements(ctx, userID)
		if err != nil {
			return boardVM{}, err
		}
	} else {
		for _, d := range defs {
			all = append(all, Achievement{
				ID: d.ID, Slug: d.Slug, Name: d.Name, Description: d.Description,
				Metric: d.Metric, Threshold: d.Threshold, Hidden: d.Hidden,
				Icon: d.Icon, ImagePath: d.ImagePath,
				TitleSlug: d.TitleSlug, DescriptionSlug: d.DescriptionSlug,
				State: AchievementLocked,
			})
		}
	}
	for i := range all {
		all[i].Name = p.localizedName(gc, all[i])
	}
	vm := buildBoard(all, defs, p.sourceLabels(ctx), time.Now())
	vm.withTab(gc.Query("cat"))
	return vm, nil
}
