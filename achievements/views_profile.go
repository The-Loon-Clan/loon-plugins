package achievements

import (
	"html/template"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon/core"
)

// The achievements card on a member's public profile.
//
// It renders for the profile SUBJECT (core.ViewSubject), not the viewer — the
// same contract the daily-streak and agent-fleet cards use — so looking at
// someone else's profile shows THEIR badges.

// profileSummary is the card (operator, 2026-12-11: "the achievement
// summary, not the simple progress bar"): the newest badges as medals, the
// highest one earned, and how many of the catalogue are unlocked. Built from
// the same board as /p/achievements, so a badge's tier is the same colour in
// both places.
type profileSummary struct {
	Recent        []badgeCard // newest first, at most recentOnCard
	Highest       *badgeCard
	Earned, Total int
	Href          string
}

// recentOnCard is how many badges the card draws.
const recentOnCard = 6

func (p *Plugin) registerProfileWidget(c *core.Core) error {
	return c.RegisterView(core.View{
		Slug: "achievements", Title: "Achievements", Slot: core.SlotUserWidget,
		// Public: earned badges are a public fact about a member — that is
		// what makes them worth earning. The in-progress half is gated below.
		Public: true,
		Render: p.renderProfileAchievements,
	})
}

func (p *Plugin) renderProfileAchievements(gc *gin.Context) (template.HTML, error) {
	subject, ok := core.ViewSubject(gc)
	if !ok {
		return "", nil
	}
	if p.store == nil {
		return "", nil
	}
	ctx := gc.Request.Context()

	self := false
	if u, ok := p.viewer(gc); ok && u.ID == subject {
		self = true
	}

	// The member's opt-out, and the only place it is enforced.
	//
	// It has to be here rather than in the host, because this is the moment
	// the card decides what a non-subject viewer gets, and it is the only
	// moment every host shares — the widget is mounted on whatever profile
	// pages a host has, and a host-side filter would have to be re-added by
	// each of them. Before the query, not after: a member who said "do not
	// publish this" should not have it read either.
	//
	// Their OWN profile is unaffected, whichever page it is on. Hiding a
	// member's badges from themselves would leave them with no way to see what
	// they have earned, and nothing to decide about.
	if !self {
		hidden, err := p.store.ProfileHidden(ctx, subject)
		if err != nil {
			return "", err
		}
		if hidden {
			return "", nil
		}
	}

	return p.renderCardFor(gc, subject, self)
}

// viewer is the signed-in user, or nothing. Wrapped because the plugin runs on
// hosts and in tests where core or its auth service is absent, and every call
// site would otherwise repeat the same three nil checks before it could ask
// the only question it cares about.
func (p *Plugin) viewer(gc *gin.Context) (*core.User, bool) {
	if p.core == nil || p.core.Auth == nil {
		return nil, false
	}
	u, ok := p.core.Auth.CurrentUser(gc)
	if !ok || u == nil {
		return nil, false
	}
	return u, true
}

// renderCardFor builds one member's achievements card: the read, the
// per-viewer localization, the board, the fragment. self is accepted for the
// caller's visibility decision (already made) and kept for callers that pass
// it; the summary itself is the same for everyone.
func (p *Plugin) renderCardFor(gc *gin.Context, userID int64, self bool) (template.HTML, error) {
	_ = self
	ctx := gc.Request.Context()
	all, err := p.store.Achievements(ctx, userID)
	if err != nil {
		return "", err
	}
	defs, err := p.store.ListAchievementDefs(ctx)
	if err != nil {
		return "", err
	}
	// Localize the display names for THIS viewer before the pure build.
	for i := range all {
		all[i].Name = p.localizedName(gc, all[i])
	}
	vm := buildProfileSummary(buildBoard(all, defs, p.sourceLabels(ctx), time.Now()))

	// Nothing earned: render nothing rather than an empty card. A "no
	// achievements yet" box on every profile forever is how a card gets
	// ignored before it ever has content.
	if vm.Earned == 0 {
		return "", nil
	}
	var sb strings.Builder
	if err := p.tmpl.ExecuteTemplate(&sb, "profile_achievements.html", vm); err != nil {
		return "", err
	}
	return template.HTML(sb.String()), nil
}

// tierRank orders the tiers, common lowest.
func tierRank(t string) int {
	for i, x := range boardTiers {
		if x == t {
			return i
		}
	}
	return -1
}

// buildProfileSummary reduces a board to the card: the newest badges, the
// highest earned (by tier, then threshold, then most recent), the counts.
// Secret badges follow the board's rule: shown once earned, never before.
func buildProfileSummary(b boardVM) profileSummary {
	s := profileSummary{Earned: b.Earned, Total: b.Total, Href: "/p/achievements"}
	s.Recent = b.Latest
	if len(s.Recent) > recentOnCard {
		s.Recent = s.Recent[:recentOnCard]
	}
	for _, g := range b.Groups {
		for i := range g.Cards {
			c := g.Cards[i]
			if !c.Earned {
				continue
			}
			if s.Highest == nil ||
				tierRank(c.Tier) > tierRank(s.Highest.Tier) ||
				(tierRank(c.Tier) == tierRank(s.Highest.Tier) && c.Threshold > s.Highest.Threshold) ||
				(tierRank(c.Tier) == tierRank(s.Highest.Tier) && c.Threshold == s.Highest.Threshold && c.EarnedAt.After(s.Highest.EarnedAt)) {
				pick := c
				s.Highest = &pick
			}
		}
	}
	return s
}

// localizedName resolves an achievement's display title for this viewer: the
// catalogue slug when one is set AND the host wired a resolver, the plain
// Name otherwise. The wiki content block cannot do this — it renders from a
// bare context with no viewer to have a locale — which is why the fallback
// text stays mandatory on every definition.
func (p *Plugin) localizedName(gc *gin.Context, a Achievement) string {
	if a.TitleSlug != "" && p.l10n != nil {
		if t, ok := p.l10n(gc, a.TitleSlug); ok && t != "" {
			return t
		}
	}
	return a.Name
}
