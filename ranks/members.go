package ranks

import (
	"context"
	"errors"
	"html/template"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon/core"
)

// Assigned-group membership, by hand.
//
// Paid groups are joined by buying them and earned groups by the promotion
// sweep, but an ASSIGNED group — staff, testers, an invite-only feature — had
// no way in at all: the store could AddMember, and no admin surface called it.
// The first assigned group to need one was a tracker beta: a hidden group that
// confers tracker.access, which admins join to test and members are invited
// into.
//
// Admin-only, like the visibility lever and for the same reason: a hidden
// group can confer real entitlements with no badge, so adding someone to it is
// handing out authorisation, not moderation. Only ASSIGNED groups: putting a
// member into a paid tier from here would be a free purchase, and into an
// earned rung would fight the promotion sweep, which owns those.

// isFormKey reports whether the group form edits this entitlement key itself
// (download/api limits, the paid-tier DM ability).
func isFormKey(k string) bool {
	return k == entDownloadDaily || k == entAPIDaily || k == entDMInitiate
}

// confersAuthority reports whether a group is one whose STRUCTURE only an admin
// may change — kind, parent, existence. True when it is hidden, or when it or
// any ancestor grants a key beyond the form's own: tracker.access, say. Mods
// keep full editing of ordinary rank tiers, which is the operator's standing
// decision; what they lose is the ability to hand out authorisation by moving
// a group under one that confers it, re-kinding it, or deleting it.
//
// A catalog read that fails answers true — the direction that asks for an admin
// rather than the one that lets a mod through.
func (p *Plugin) confersAuthority(ctx context.Context, id int) bool {
	groups, err := p.store.Groups(ctx)
	if err != nil {
		return true
	}
	byID := make(map[int]*Group, len(groups))
	for i := range groups {
		byID[groups[i].ID] = &groups[i]
	}
	g, ok := byID[id]
	if !ok {
		return false
	}
	if !g.Visible {
		return true
	}
	for k := range effectiveGrants(byID, id) {
		if !isFormKey(k) {
			return true
		}
	}
	return false
}

// inheritsAuthority is confersAuthority's ancestor half over an already loaded
// catalog, for rendering a page without a read per row.
func inheritsAuthority(groups []Group, id int) bool {
	byID := make(map[int]*Group, len(groups))
	for i := range groups {
		byID[groups[i].ID] = &groups[i]
	}
	for k := range effectiveGrants(byID, id) {
		if !isFormKey(k) {
			return true
		}
	}
	return false
}

// lookupUser resolves a username through core. A host without the users
// service gets an error rather than a guess.
func (p *Plugin) lookupUser(ctx context.Context, name string) (*core.User, error) {
	if p.core == nil || p.core.Users == nil {
		return nil, errors.New("no users service")
	}
	return p.core.Users.GetByUsername(ctx, name)
}

// assignedGroup loads the posted group and refuses anything but assigned.
func (p *Plugin) assignedGroup(c *gin.Context) (*Group, string) {
	id, _ := strconv.Atoi(c.PostForm("id"))
	g, err := p.store.Group(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, ErrGroupNotFound) {
			return nil, "unknown group"
		}
		p.errs.Report(c.Request.Context(), "ranks/member-group", err)
		return nil, "lookup failed"
	}
	if g.Kind != "assigned" {
		return nil, "members are added by hand only to assigned groups"
	}
	return g, ""
}

func redirectGroupsErr(c *gin.Context, msg string) (template.HTML, error) {
	return redirectGroups(c, "?error="+url.QueryEscape(msg))
}

func (p *Plugin) actionAddMember(c *gin.Context) (template.HTML, error) {
	ctx := c.Request.Context()
	if !p.viewerIsAdmin(c) {
		return redirectGroupsErr(c, "only an admin may add members")
	}
	g, msg := p.assignedGroup(c)
	if g == nil {
		return redirectGroupsErr(c, msg)
	}
	name := strings.TrimSpace(c.PostForm("username"))
	if name == "" {
		return redirectGroupsErr(c, "username required")
	}
	u, err := p.lookupUser(ctx, name)
	if err != nil || u == nil {
		return redirectGroupsErr(c, "no member named "+name)
	}
	uid := int(u.ID)
	// Permanent (dur 0): an assigned membership lasts until an admin removes it.
	if err := p.store.AddMember(ctx, uid, g.ID, 0); err != nil {
		p.errs.Report(ctx, "ranks/add-member", err)
		return redirectGroupsErr(c, "add failed")
	}
	if p.ents != nil && p.ents.ents != nil {
		if err := p.ents.grantMembership(ctx, uid, g.ID, nil); err != nil {
			// The membership committed; the boot rebuild re-grants from it.
			// Say so rather than reporting success for access that is not live.
			p.errs.Report(ctx, "ranks/add-member-grant", err)
			return redirectGroupsErr(c, "added, but granting its entitlements failed; they apply on the next restart")
		}
	}
	gid := g.ID
	_ = p.store.RecordHistory(ctx, uid, &gid, "assigned", "added by "+p.viewerName(c))
	return redirectGroups(c, "?ok=1")
}

func (p *Plugin) actionRemoveMember(c *gin.Context) (template.HTML, error) {
	ctx := c.Request.Context()
	if !p.viewerIsAdmin(c) {
		return redirectGroupsErr(c, "only an admin may remove members")
	}
	g, msg := p.assignedGroup(c)
	if g == nil {
		return redirectGroupsErr(c, msg)
	}
	uid, _ := strconv.Atoi(c.PostForm("user_id"))
	if uid <= 0 {
		return redirectGroupsErr(c, "user required")
	}
	// Revoke first, as group delete does: once the row is gone nothing
	// remembers which grants it was responsible for.
	if p.ents != nil && p.ents.ents != nil {
		if err := p.ents.revokeMembership(ctx, uid, g.ID, nil); err != nil {
			p.errs.Report(ctx, "ranks/remove-member-revoke", err)
			return redirectGroupsErr(c, "revoking the group's entitlements failed; membership kept")
		}
	}
	if err := p.store.RemoveMember(ctx, uid, g.ID); err != nil {
		p.errs.Report(ctx, "ranks/remove-member", err)
		return redirectGroupsErr(c, "remove failed")
	}
	gid := g.ID
	_ = p.store.RecordHistory(ctx, uid, &gid, "unassigned", "removed by "+p.viewerName(c))
	return redirectGroups(c, "?ok=1")
}

func (p *Plugin) viewerName(c *gin.Context) string {
	if u, ok := p.auth.CurrentUser(c); ok && u != nil && u.Username != "" {
		return u.Username
	}
	return "an admin"
}
