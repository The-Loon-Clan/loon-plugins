package chat

// Every member name /chat draws is the site's one username widget.
//
// The page builds its lines in JavaScript, and a script cannot call a template
// function, so the chip is drawn HERE, on the server, by pluginapi's renderer
// (the host's own, where it publishes one) and travels beside the data it
// decorates: author_html on each message, users_html beside the online list.
// The script drops that markup in as it is and colours no name itself.
//
// It used to. The script had a role palette of its own and painted a ranked
// member's name in their rank colour inline, so a moderator was one colour in
// chat and another on every other page, and a name effect a member had bought
// never reached chat at all.

import (
	"context"
	"encoding/json"
	"html/template"
	"strings"
	"sync"
	"time"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
	"github.com/the-loon-clan/loon/core"
)

// chatLine is one message as the page receives it: the envelope's own fields,
// plus the author drawn as a member when the author is one.
//
// Decoded into pluginapi.ChatMessage (the bridge bots' shared envelope) rather
// than forwarded as bytes, which also means no key the envelope does not
// declare can ride through from the hub to a page that inserts author_html as
// markup. The only author_html a page ever receives is the one drawn below.
type chatLine struct {
	pluginapi.ChatMessage
	// AuthorHTML is the author's chip, or empty for an author with no account
	// here, whom the page draws as plain text.
	AuthorHTML template.HTML `json:"author_html,omitempty"`
}

// authorIsMember says whether the envelope vouches for its author being an
// account on this site, which is the only author drawn as a member.
//
// It says so one of two ways. Role is set when the Discord or IRC bridge
// matched the sender to a linked account, and author is then that account's
// username. Source "site" means the line was typed on /chat and came back
// through one of the site's OWN webhooks, carrying the member's username — the
// Discord bridge gives that source to no other webhook, because a webhook
// names itself. Anything else is a Discord or IRC identity with no account
// here, and stays plain text: a chip would link a stranger's chosen nickname
// to whichever member happens to own that username.
func authorIsMember(m pluginapi.ChatMessage) bool {
	return m.Role != "" || m.Source == "site"
}

// line decorates one message for the page.
func (h *Handlers) line(m pluginapi.ChatMessage) chatLine {
	l := chatLine{ChatMessage: m}
	if authorIsMember(m) {
		l.AuthorHTML = h.tags.tag(h.core, m.Author)
	}
	return l
}

// lines decorates the backlog. Recent crosses the seam as any; the reference
// host's is []pluginapi.ChatMessage, and anything else is read through its
// JSON, which is the same thing: the envelope's tags are the wire format.
func (h *Handlers) lines(msgs any) ([]chatLine, error) {
	list, ok := msgs.([]pluginapi.ChatMessage)
	if !ok {
		raw, err := json.Marshal(msgs)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, err
		}
	}
	out := make([]chatLine, 0, len(list))
	for _, m := range list {
		out = append(out, h.line(m))
	}
	return out, nil
}

// frame decorates one live message, already encoded by the host. A frame that
// does not decode as a message is dropped (nil): the page could not draw it,
// and passing on bytes this side cannot read would pass on whatever they carry.
func (h *Handlers) frame(data []byte) []byte {
	var m pluginapi.ChatMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return nil
	}
	out, err := json.Marshal(h.line(m))
	if err != nil {
		return nil
	}
	return out
}

// onlineTags draws the online list's names, index for index with users. The
// host lists only viewers who are signed in, so each is a member; an entry is
// empty only when the name no longer resolves, and the page then falls back
// to the plain name.
func (h *Handlers) onlineTags(users []string) []template.HTML {
	out := make([]template.HTML, len(users))
	for i, name := range users {
		out[i] = h.tags.tag(h.core, name)
	}
	return out
}

// memberTags draws member names and remembers each for a few seconds.
//
// The remembering is for the stream. Every open /chat page holds its own SSE
// subscription and decorates the same message, so forty readers would draw one
// author forty times, and on a host that publishes no renderer of its own each
// draw is a query. Five seconds is the window the host's renderer and the
// cosmetics helpers use: a promotion or a newly worn effect showing up within
// seconds reads as instant.
type memberTags struct {
	mu sync.Mutex
	m  map[string]memberTag
}

type memberTag struct {
	html template.HTML
	at   time.Time
}

const (
	memberTagTTL = 5 * time.Second
	// memberTagMax bounds the memory: past it the map is started again rather
	// than swept, which costs one redraw per name.
	memberTagMax = 1024
)

// tag is one name drawn as a member's chip, or "" when no account goes by it.
func (t *memberTags) tag(c *core.Core, name string) template.HTML {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	now := time.Now()
	t.mu.Lock()
	if e, ok := t.m[name]; ok && now.Sub(e.at) < memberTagTTL {
		t.mu.Unlock()
		return e.html
	}
	t.mu.Unlock()

	html := drawMember(c, name)

	t.mu.Lock()
	if t.m == nil || len(t.m) >= memberTagMax {
		t.m = make(map[string]memberTag)
	}
	t.m[name] = memberTag{html: html, at: now}
	t.mu.Unlock()
	return html
}

// drawMember draws one name through the site's username widget, or returns ""
// when no account goes by that name.
//
// The account is looked up even though the envelope already vouched for it.
// An account renamed since its lines were said would otherwise keep a chip that
// links to nobody, and a stored line is only as good as the bridge that wrote
// it: lines stored before the Discord bridge told the site's own webhooks from
// the rest carry "site" for every webhook in the guild. The lookup also gives
// the name the account's own spelling (the worn effect is keyed by the exact
// username) and the role the account holds NOW, not the one the bridge copied
// into an old line, so a member promoted last week is drawn as they are on
// every other page. Handing that role to the widget spares it a second lookup.
//
// Detached from any one request: the result is shared by every subscriber, so
// one reader closing their tab must not cancel the lookup for the rest. With
// no users service to ask, the envelope's word is taken.
func drawMember(c *core.Core, name string) template.HTML {
	role := ""
	if c != nil && c.Users != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		u, err := c.Users.GetByUsername(ctx, name)
		cancel()
		if err != nil || u == nil {
			return ""
		}
		name, role = u.Username, pluginapi.UserTagRoleOf(u.Role)
	}
	return pluginapi.RenderUserTagWith(c, pluginapi.UserTagOptions{Name: name, Role: role})
}
