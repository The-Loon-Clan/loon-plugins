// Package tickets is the support-ticket system — user submission,
// replies, and admin triage. Twelfth
// pkg/core plugin, carved from the handlers.go / admin_handler.go
// god-files. The staff notification fan-out (OnNewTicket /
// OnTicketReply, which also email admins) stays on the host
// NotificationService and arrives via Deps.
package tickets

import (
	"context"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon/core"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

// Deps carries the shared app-domain dependencies. Set from
// cmd/main.go before core.Boot. The ticket tables are
// plugin-private — the plugin builds its own Store at Provision.
// Handlers serves the /support* + /admin/tickets* surfaces.
type Handlers struct {
	deps  Deps
	store Store
	errs  core.ErrorReporter
	// core is held only to Emit; nil in tests, so emits go through h.emit.
	core *core.Core
}

func (h *Handlers) SupportPage(c *gin.Context) {
	user := deps.Viewer(c)
	if user == nil {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	tickets, _ := h.store.GetTicketsByUser(c.Request.Context(), user.ID)
	render(c, http.StatusOK, "Support", "support.html", gin.H{
		"EditorHTML": editor(newTicketEditor),
		"Tickets":    tickets,
		"Submitted":  c.Query("submitted"),
	})
}

func (h *Handlers) SubmitTicket(c *gin.Context) {
	user := deps.Viewer(c)
	if user == nil {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	ctx := c.Request.Context()

	subject := strings.TrimSpace(c.PostForm("subject"))
	body := strings.TrimSpace(c.PostForm("body"))
	priority := normalizePriority(c.PostForm("priority"))

	if subject == "" || body == "" {
		tickets, _ := h.store.GetTicketsByUser(ctx, user.ID)
		render(c, http.StatusBadRequest, "Support", "support.html", gin.H{
			"EditorHTML": editor(newTicketEditor),
			"Error":      "Subject and description are required.",
			"Tickets":    tickets,
		})
		return
	}
	subject = clampSubject(subject)

	ticket, err := h.store.CreateTicket(ctx, user.ID, user.Username, subject, body, priority)
	if err != nil {
		render(c, http.StatusInternalServerError, "Support", "support.html", gin.H{
			"EditorHTML": editor(newTicketEditor),
			"Error":      "Failed to submit ticket. Please try again.",
		})
		return
	}
	if ticket != nil {
		h.emit(ctx, EventTicketCreated, user.ID,
			TicketCreated{TicketID: ticket.ID, Subject: subject, Priority: priority})
	}
	if h.deps.NotifyNewTicket != nil && ticket != nil {
		h.deps.NotifyNewTicket(ctx, int(ticket.ID), user.Username, subject, body, user.ID)
	}
	c.Redirect(http.StatusFound, "/support?submitted=1")
}

func (h *Handlers) TicketDetail(c *gin.Context) {
	user := deps.Viewer(c)
	if user == nil {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.String(http.StatusBadRequest, "invalid id")
		return
	}
	ctx := c.Request.Context()
	ticket, err := h.store.GetTicketByID(ctx, id)
	visible := err == nil && ticketVisibleTo(ticket, user.ID, user.Admin)
	if !visible {
		h.fail(c, http.StatusNotFound, "noticket")
		return
	}
	replies, _ := h.store.GetTicketReplies(ctx, id)

	// Every author's name is drawn with THAT author's role, resolved by user
	// id. A member's reply used to borrow the ticket owner's colour whoever
	// wrote it, and every staff reply was painted one fixed red.
	ownerRoleName, ownerRole, replyViews := h.threadAuthors(ctx, ticket, replies)
	viewerRole := h.roleData(ctx, user.Role)

	render(c, http.StatusOK, "Ticket", "support_ticket.html", gin.H{
		"EditorHTML": editor(replyEditor),
		// The reply page hides "delete" from anyone but the ticket owner; the
		// comparison used to read $.User off the host page data, which stops
		// existing once the markup lives here.
		"ViewerID": viewerID(c),
		"Ticket":   ticket,
		"Replies":  replyViews,
		// OwnerRole is the pill beside the owner's name; OwnerRoleName is the
		// same role as a name, for the name widget.
		"OwnerRole":     ownerRole,
		"OwnerRoleName": ownerRoleName,
		"ViewerRole":    viewerRole,
	})
}

// replyView is one reply as the thread draws it: the stored row, plus its
// author's own role for the name widget and, on a member's reply, the role
// pill beside it. A staff reply carries the Staff tag instead of a pill.
type replyView struct {
	*TicketReply
	// AuthorRole is the author's role name, "" when the host could not say —
	// the widget then looks the member up by name itself.
	AuthorRole string
	// AuthorBadge is that role's display data (see roleData); nil on a staff
	// reply.
	AuthorBadge any
}

// threadAuthors resolves every author on a ticket page by user id: the
// owner's role name and pill, and each reply author's own. One OwnerRole call
// per distinct author and one RoleBadge call per distinct role — a thread is
// usually its owner and one or two staff.
//
// By id rather than by the stored username, because that column is a
// snapshot: a member renamed since they wrote keeps their colour here.
func (h *Handlers) threadAuthors(ctx context.Context, t *SupportTicket, replies []*TicketReply) (ownerRole string, ownerBadge any, views []replyView) {
	roles := map[int]string{}
	roleOf := func(uid int) string {
		if r, ok := roles[uid]; ok {
			return r
		}
		r := ""
		if h.deps.OwnerRole != nil {
			if role, err := h.deps.OwnerRole(ctx, uid); err == nil {
				r = role
			}
		}
		roles[uid] = r
		return r
	}
	badges := map[string]any{}
	badgeOf := func(role string) any {
		if role == "" {
			role = defaultRoleName
		}
		if b, ok := badges[role]; ok {
			return b
		}
		b := h.roleData(ctx, role)
		badges[role] = b
		return b
	}

	ownerRole = roleOf(t.UserID)
	ownerBadge = badgeOf(ownerRole)
	views = make([]replyView, 0, len(replies))
	for _, r := range replies {
		v := replyView{TicketReply: r, AuthorRole: roleOf(r.UserID)}
		if !r.IsAdmin {
			v.AuthorBadge = badgeOf(v.AuthorRole)
		}
		views = append(views, v)
	}
	return ownerRole, ownerBadge, views
}

func (h *Handlers) ReplyTicket(c *gin.Context) {
	user := deps.Viewer(c)
	if user == nil {
		c.Redirect(http.StatusFound, "/login")
		return
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.String(http.StatusBadRequest, "invalid id")
		return
	}
	ctx := c.Request.Context()
	ticket, err := h.store.GetTicketByID(ctx, id)
	if err != nil || !replyReachable(ticket, user) {
		h.fail(c, http.StatusNotFound, "noticket")
		return
	}
	body := strings.TrimSpace(c.PostForm("body"))
	if body == "" {
		c.Redirect(http.StatusFound, "/support/"+c.Param("id"))
		return
	}
	isAdmin := user.Staff
	// A MEMBER replying to a closed ticket reopens it. Staff replying does not:
	// the common staff reply is the one that closes a thread out, and having
	// that immediately reopen it would make closing impossible.
	//
	// This is what makes closing safe to do liberally. Support tickets get
	// closed on the assumption the member can come back if it is not actually
	// resolved — but ReplyTicket wrote the reply and left status alone, so
	// "closed" was a one-way door and a member's follow-up landed in a thread
	// that no staff view lists. Answering into silence is worse than never
	// having replied.
	if !isAdmin {
		if reopened, rerr := h.store.ReopenTicketOnMemberReply(ctx, id); rerr != nil {
			// Best-effort: the reply itself is written below regardless. A
			// failure here costs visibility, not the member's words.
			log.Printf("tickets: reopen on member reply (ticket %d): %v", id, rerr)
		} else if reopened {
			ticket.Status = "open"
		}
	}
	// The error was discarded. Capturing it matters now: emitting after a
	// swallowed failure would announce a reply that does not exist, and a
	// subscriber counting staff replies would credit somebody for it.
	if _, err := h.store.CreateTicketReply(ctx, id, user.ID, user.Username, body, isAdmin); err == nil && isAdmin {
		// STAFF only. The achievement subscriber does not filter -- it adds
		// one for every countable event -- so firing on every reply would
		// badge whoever answered their own ticket most.
		h.emit(ctx, EventStaffReplied, user.ID,
			StaffReplied{TicketID: id, OwnerID: ticket.UserID})
	}
	if h.deps.NotifyReply != nil {
		h.deps.NotifyReply(ctx, int(id), ticket.UserID, ticket.UserID, user.ID, user.Username, ticket.Subject, isAdmin)
	}
	c.Redirect(http.StatusFound, "/support/"+c.Param("id"))
}

func (h *Handlers) Tickets(c *gin.Context) {
	ctx := c.Request.Context()
	statusFilter := c.DefaultQuery("status", "")
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	offset := deps.PageOffset(page, ticketsPageSize)

	tickets, total, err := h.store.GetTickets(ctx, statusFilter, ticketsPageSize, offset)
	if err != nil {
		h.fail(c, http.StatusInternalServerError, "loadfailed")
		return
	}
	ticketBaseURL := "/admin/tickets?"
	if statusFilter != "" {
		ticketBaseURL = "/admin/tickets?status=" + statusFilter + "&"
	}
	pag := deps.RenderPagination(page, ticketsPageSize, total, ticketBaseURL)
	render(c, http.StatusOK, "Tickets — admin", "admin_tickets.html", gin.H{
		"Tickets": tickets,
		"Total":   total,
		// Computed here rather than read back off the opaque pagination
		// value: the plugin already knows the page and the total, and
		// reaching into the host's type is what would tie this to its shape.
		"Page":         page,
		"TotalPages":   totalPages(total, ticketsPageSize),
		"StatusFilter": statusFilter,
		"Pagination":   pag,
	})
}

func (h *Handlers) UpdateTicket(c *gin.Context) {
	ctx := c.Request.Context()
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.Redirect(http.StatusFound, "/admin/tickets")
		return
	}
	status := c.PostForm("status")
	adminNote := strings.TrimSpace(c.PostForm("admin_note"))
	_ = h.store.UpdateTicketStatus(ctx, id, status, adminNote)
	// Redirect back to ticket detail if that's where the request came from.
	ref := c.GetHeader("Referer")
	if strings.Contains(ref, "/support/") {
		c.Redirect(http.StatusFound, fmt.Sprintf("/support/%d", id))
		return
	}
	c.Redirect(http.StatusFound, "/admin/tickets")
}

func (h *Handlers) DeleteTicket(c *gin.Context) {
	ctx := c.Request.Context()
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.Redirect(http.StatusFound, "/admin/tickets")
		return
	}
	_ = h.store.DeleteTicket(ctx, id)
	c.Redirect(http.StatusFound, "/admin/tickets")
}

// ── System info ───────────────────────────────────────────────────────────────

const ticketsPageSize = 50 // mirrors the host admin_handler const

// normalizePriority clamps a user-supplied priority to the CHECK-constrained
// set {low,normal,high}; anything else (empty, typo, hostile input) falls back
// to normal. Mirrors the support_tickets.priority CHECK from migration 41.
func normalizePriority(p string) string {
	switch p {
	case "low", "normal", "high":
		return p
	default:
		return "normal"
	}
}

// clampSubject truncates an already-trimmed subject to the 200-byte column
// budget. Byte-based to match the original slice; ASCII subjects are untouched.
func clampSubject(s string) string {
	if len(s) > 200 {
		return s[:200]
	}
	return s
}

// replyReachable — the owner, or STAFF. The Viewer contract has always said
// "Staff may reply on any ticket" while the reply path checked Admin — so a
// mod handed the support queue 404'd on every ticket in it, and the host's
// staff-reply capability documented its ticket surface as inert for exactly
// this reason. Aligned with the stated contract 2026-08-24, operator-
// approved. READING someone else's ticket (ticketVisibleTo below) stays
// Admin-only; Staff and Admin are split in Viewer precisely so each gate
// can say which one it means.
func replyReachable(t *SupportTicket, v *Viewer) bool {
	return pluginapi.VisibleTo(t.UserID, v.ID, v.Admin || v.Staff)
}

// ticketVisibleTo — owner and admin only. The opt-in public-visibility
// experiment (host migration 207, retired 2026-08-16) briefly widened this;
// the `public` column it read still exists in old databases but is dead.
func ticketVisibleTo(t *SupportTicket, viewerID int, isAdmin bool) bool {
	// pluginapi.VisibleTo rather than `t.UserID == viewerID || isAdmin`:
	// viewerID is 0 for an anonymous request, and a support ticket is the
	// last thing that should be handed to one. It keeps privilege as a
	// separate argument for the same reason — encoding staff as a magic id
	// is what made comments.Delete remove anybody's comment.
	return pluginapi.VisibleTo(t.UserID, viewerID, isAdmin)
}

// roleData resolves the role PILL for the ticket detail chrome, falling back
// to a neutral badge when the host offers none. Only the pill: the name beside
// it is the site's name widget, which owns name colour.
//
// The value is opaque here and rendered by the host's own template: role
// display — colour, label, precedence — is host policy, and a plugin that
// built its own badge would diverge from every other place a role appears on
// the site.
func (h *Handlers) roleData(ctx context.Context, roleName string) any {
	if h.deps.RoleBadge == nil {
		return roleFallback{Name: roleName, DisplayName: roleName, Color: "secondary"}
	}
	if badge := h.deps.RoleBadge(ctx, roleName); badge != nil {
		return badge
	}
	return roleFallback{Name: roleName, DisplayName: roleName, Color: "secondary"}
}

// roleFallback carries the same field names the host's role type does, so the
// template renders identically whether or not RoleBadge is wired.
type roleFallback struct {
	Name        string
	DisplayName string
	Color       string
}

// defaultRoleName is the role assumed for a ticket whose author can no longer
// be resolved — a deleted account must not blank the page.
const defaultRoleName = "user"

// totalPages mirrors the host helper's clamp: always at least one page, so an
// empty list still renders as "page 1 of 1" rather than "1 of 0".
func totalPages(totalItems, pageSize int) int {
	if pageSize < 1 {
		pageSize = 1
	}
	n := (totalItems + pageSize - 1) / pageSize
	if n < 1 {
		n = 1
	}
	return n
}

// viewerID is the signed-in member's id, or 0. Small helper because the reply
// page's owner check needs it and a nil Viewer must compare as "not the
// owner" rather than panicking.
func viewerID(c *gin.Context) int {
	if v := deps.Viewer(c); v != nil {
		return v.ID
	}
	return 0
}

// editor and paginate pick whichever contract the host wired. Both return
// empty on the legacy path, where the host's own template supplies these
// itself and the extra keys are simply unused.
func editor(opts map[string]any) template.HTML {
	if deps.RenderEditor == nil {
		return ""
	}
	return deps.RenderEditor(opts)
}

func paginate(page, pageSize, total int, baseURL string) template.HTML {
	if deps.RenderPagination == nil {
		return ""
	}
	return deps.RenderPagination(page, pageSize, total, baseURL)
}
