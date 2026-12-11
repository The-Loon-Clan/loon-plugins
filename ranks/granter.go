package ranks

import (
	"context"
	"fmt"
	"time"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
	"github.com/the-loon-clan/loon/core"
)

// rankGranter implements pluginapi.RankGranter over the groups store.
// Published on the core extension registry at Provision (under
// pluginapi.RankGranterName) so the store — and any future donation-reward
// orchestrator — can award ranks without importing this package. Grant-only:
// the caller debits currency first.
//
// The (userID, rankID) contract is unchanged by the groups move because group
// ids were preserved from user_ranks: store.items.reward_ref holds those ids as
// unvalidated free text, so renumbering would have silently granted the wrong
// thing. rankID is a group id.
type rankGranter struct {
	store Store
	ents  *entSync
	errs  core.ErrorReporter
}

var _ pluginapi.RankGranter = (*rankGranter)(nil)
var _ pluginapi.RankLifetime = (*rankGranter)(nil)

// GrantRankBySlug is pluginapi.RankLifetime: a rank by slug, for days or, at
// days <= 0, for life. The rewards "rank" payout comes through here, which is
// how a donation achievement hands over a lifetime rank.
func (g *rankGranter) GrantRankBySlug(ctx context.Context, userID int, slug string, days int) (string, error) {
	groups, err := g.store.Groups(ctx)
	if err != nil {
		return "", err
	}
	var grp *Group
	for i := range groups {
		if groups[i].Slug == slug {
			grp = &groups[i]
			break
		}
	}
	if grp == nil {
		return "", fmt.Errorf("rank %q not found", slug)
	}
	if days > 0 {
		return g.GrantRank(ctx, userID, grp.ID, time.Duration(days)*24*time.Hour)
	}
	// For life: AddMember with no duration writes a NULL expiry (and upgrades
	// a timed membership of the same rank to permanent).
	if err := g.store.AddMember(ctx, userID, grp.ID, 0); err != nil {
		return "", fmt.Errorf("subscribe for life: %w", err)
	}
	// The entitlements for THIS membership, written now even when a higher
	// rank is active. Grants are kept per group, so they sit beside the
	// higher rank's, and they are what the member falls back to when a
	// bought month above runs out (GrantRank leaves that to the boot
	// rebuild; a lifetime rank should not wait for a restart).
	if g.ents != nil && g.ents.ents != nil {
		if err := g.ents.grantMembership(ctx, userID, grp.ID, nil); err != nil {
			g.errs.Report(ctx, "ranks/grant-entitlements", err)
		}
	}
	id := grp.ID
	_ = g.store.RecordHistory(ctx, userID, &id, "lifetime",
		fmt.Sprintf("%s rank granted for life", grp.Name))
	return grp.Name, nil
}

// CoveredForLife is pluginapi.RankLifetime: the paid ranks at or below the
// highest paid rank this member holds for life.
func (g *rankGranter) CoveredForLife(ctx context.Context, userID int) (map[int]bool, error) {
	groups, err := g.store.Groups(ctx)
	if err != nil {
		return nil, err
	}
	mem, err := g.store.MembershipsOfUsers(ctx, []int{userID})
	if err != nil {
		return nil, err
	}
	byID := make(map[int]Group, len(groups))
	for _, gr := range groups {
		byID[gr.ID] = gr
	}
	top, found := 0, false
	for _, m := range mem {
		gr, ok := byID[m.GroupID]
		if !ok || m.ExpiresAt != nil || gr.Kind != "paid" {
			continue
		}
		if !found || gr.SortOrder > top {
			top, found = gr.SortOrder, true
		}
	}
	out := map[int]bool{}
	if !found {
		return out, nil
	}
	for _, gr := range groups {
		if gr.Kind == "paid" && gr.SortOrder <= top {
			out[gr.ID] = true
		}
	}
	return out, nil
}

func (g *rankGranter) GrantRank(ctx context.Context, userID, rankID int, dur time.Duration) (string, error) {
	grp, err := g.store.Group(ctx, rankID)
	if err != nil {
		return "", fmt.Errorf("rank %d not found: %w", rankID, err)
	}
	// A non-positive duration would subscribe the user to a rank that has
	// already expired: the caller has taken their points and they receive
	// nothing. Fall back to the group's own configured duration, and to 30
	// days if that is unset too.
	//
	// This guard used to live in the profile's buy-rank handler, which is
	// gone now that the store owns the purchase path — the store passes an
	// item's reward_days, which a mis-typed catalog row can leave at 0. It
	// belongs here rather than in the store: this capability owns what a
	// rank subscription means, and every caller gets it.
	if dur <= 0 {
		days := grp.DurationDays
		if days < 1 {
			days = 30
		}
		dur = time.Duration(days) * 24 * time.Hour
	}

	// "extended" when the user already holds this exact rank, mirroring
	// the label the old profile buy-flow recorded.
	action := "purchased"
	if existing, err := g.store.ActiveMembership(ctx, userID); err == nil && existing != nil && existing.GroupID == rankID {
		action = "extended"
	}
	if err := g.store.AddMember(ctx, userID, rankID, dur); err != nil {
		return "", fmt.Errorf("subscribe: %w", err)
	}
	// Grant the group's entitlements to match the new membership. This is how
	// the purchase actually takes effect for the buyer: since Stage 3.2 the
	// daily download and API quotas are READ from these rows, so a miss means
	// the user paid and stayed on the free tier. It is still best-effort — the
	// membership is written and the boot rebuild repairs a gap, so failing the
	// whole grant here would be worse — but it is reported, because a silent
	// miss is invisible until the user complains.
	//
	// Granting also invalidates core's cached resolution for this user, which
	// is what replaced the host limits-cache invalidation that used to live
	// here.
	if g.ents != nil && g.ents.ents != nil {
		if err := g.syncGrants(ctx, userID, rankID); err != nil {
			g.errs.Report(ctx, "ranks/grant-entitlements", err)
		}
	}
	_ = g.store.RecordHistory(ctx, userID, &rankID, action,
		fmt.Sprintf("%s rank granted (%s)", grp.Name, dur))
	return grp.Name, nil
}

// syncGrants writes the entitlements the new membership confers, reading the
// authoritative expiry back from the store because AddMember stacks onto an
// unexpired subscription rather than replacing it — the caller's duration is
// not the resulting expiry.
func (g *rankGranter) syncGrants(ctx context.Context, userID, rankID int) error {
	m, err := g.store.ActiveMembership(ctx, userID)
	if err != nil {
		return fmt.Errorf("read back membership: %w", err)
	}
	// A higher-sort_order membership outranks the one just bought, so
	// ActiveMembership returns that instead. Its grants are already in place
	// and are the more generous ones; the new membership's own grants land at
	// the next boot rebuild. Not an error, and not silent either — this is the
	// documented gap in granting from a single active membership.
	if m == nil || m.GroupID != rankID {
		return nil
	}
	return g.ents.grantMembership(ctx, userID, rankID, m.ExpiresAt)
}
