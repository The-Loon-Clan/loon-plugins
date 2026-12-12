package chat

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
	"github.com/the-loon-clan/loon/core"
)

// A Core whose users service knows two accounts, and counts its lookups.
func namesCore(lookups *int32) *core.Core {
	accounts := map[string]*core.User{
		"alice":    {ID: 5, Username: "Alice", Role: core.RoleMod},
		"<b>x</b>": {ID: 9, Username: "<b>x</b>", Role: core.RoleUser},
	}
	return &core.Core{Users: core.NewUsers(core.UsersAdapter{
		GetByUsernameFn: func(_ context.Context, name string) (*core.User, error) {
			if lookups != nil {
				atomic.AddInt32(lookups, 1)
			}
			return accounts[strings.ToLower(name)], nil
		},
	})}
}

// Who is drawn as a member. The envelope vouches (a linked bridge account, or
// a line typed on the site), and the account must still exist.
func TestOnlyMembersAreDrawnAsMembers(t *testing.T) {
	h := NewHandlers().WithCore(namesCore(nil))
	for _, tc := range []struct {
		why    string
		m      pluginapi.ChatMessage
		member bool
	}{
		{"a Discord account linked to a member", pluginapi.ChatMessage{Author: "Alice", Source: "discord", Role: "mod"}, true},
		{"a linked IRC nick", pluginapi.ChatMessage{Author: "Alice", Source: "irc", Role: "mod"}, true},
		{"typed on the site", pluginapi.ChatMessage{Author: "Alice", Source: "site"}, true},
		{"an unlinked Discord name", pluginapi.ChatMessage{Author: "Alice", Source: "discord"}, false},
		{"an unlinked IRC nick", pluginapi.ChatMessage{Author: "Alice", Source: "irc"}, false},
		// Source "site" is every webhook in the guild, not only this site's.
		{"another integration's webhook", pluginapi.ChatMessage{Author: "GitHub", Source: "site"}, false},
		{"a linked account renamed since", pluginapi.ChatMessage{Author: "OldName", Source: "discord", Role: "user"}, false},
	} {
		got := string(h.line(tc.m).AuthorHTML)
		if tc.member != (got != "") {
			t.Errorf("%s: author_html = %q, want member=%v", tc.why, got, tc.member)
		}
	}

	// The chip is the widget's markup, in the account's own spelling.
	chip := string(h.line(pluginapi.ChatMessage{Author: "alice", Source: "site"}).AuthorHTML)
	for _, want := range []string{`class="user-tag user-tag--mod"`, `href="/u/Alice"`, `>Alice</a>`} {
		if !strings.Contains(chip, want) {
			t.Errorf("member chip lacks %q (the account's own spelling): %s", want, chip)
		}
	}
	// An old line carries the role the bridge copied into it then; the chip
	// shows the role the member holds now, as every other page does.
	promoted := string(h.line(pluginapi.ChatMessage{Author: "Alice", Source: "discord", Role: "user"}).AuthorHTML)
	if !strings.Contains(promoted, "user-tag--mod") {
		t.Errorf("an old line drew a stale role: %s", promoted)
	}
	// A member's name is escaped inside the chip.
	odd := string(h.line(pluginapi.ChatMessage{Author: "<b>x</b>", Source: "site"}).AuthorHTML)
	if odd == "" || strings.Contains(odd, "<b>") {
		t.Errorf("markup in a username survived into the chip: %s", odd)
	}
}

// The page inserts author_html as markup, so nothing may arrive under that key
// except the chip this plugin drew.
func TestAuthorHTMLIsOnlyEverOurs(t *testing.T) {
	h := NewHandlers().WithCore(namesCore(nil))
	forged := `{"id":"1","author":"stranger","source":"discord","body":"hi",` +
		`"author_html":"<img src=x onerror=alert(1)>"}`
	out := h.frame([]byte(forged))
	if out == nil {
		t.Fatal("a well-formed message was dropped")
	}
	if strings.Contains(string(out), "onerror") || strings.Contains(string(out), "author_html") {
		t.Errorf("a foreign author_html rode through: %s", out)
	}

	member := h.frame([]byte(`{"id":"2","author":"Alice","source":"site","body":"hi",` +
		`"author_html":"<img src=x onerror=alert(1)>"}`))
	var got map[string]any
	if err := json.Unmarshal(member, &got); err != nil {
		t.Fatal(err)
	}
	if html, _ := got["author_html"].(string); !strings.HasPrefix(html, `<span class="user-tag`) {
		t.Errorf("author_html = %q, want this plugin's chip", html)
	}

	// Not a message: not forwarded.
	for _, junk := range []string{`"a string"`, `[1,2]`, `{not json`} {
		if h.frame([]byte(junk)) != nil {
			t.Errorf("frame %s was forwarded", junk)
		}
	}
}

// The line is the envelope plus one key. If ChatMessage ever gains its own
// MarshalJSON, embedding promotes it and author_html silently disappears;
// this is what notices.
func TestALineKeepsTheWholeEnvelope(t *testing.T) {
	m := pluginapi.ChatMessage{
		ID: "1", Author: "Alice", AvatarURL: "/a.png", Body: "hi", At: time.Unix(0, 0).UTC(),
		Source: "discord", Role: "mod", RankName: "Kirisame", RankColor: "#abc",
		ChannelID: "c", ChannelName: "general", ThreadID: "t", ThreadName: "help", Public: true,
	}
	b, err := json.Marshal(chatLine{ChatMessage: m, AuthorHTML: "<span>x</span>"})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"id", "author", "avatar_url", "body", "at", "source", "role",
		"rank_name", "rank_color", "channel_id", "channel_name", "thread_id", "thread_name",
		"public", "author_html"} {
		if _, ok := got[k]; !ok {
			t.Errorf("the line lost %q: %s", k, b)
		}
	}
	// A stranger's line carries no author_html key at all.
	b, _ = json.Marshal(chatLine{ChatMessage: m})
	if strings.Contains(string(b), "author_html") {
		t.Errorf("an empty chip was sent: %s", b)
	}
}

// One message, forty open pages: the name is drawn once, not forty times.
func TestAMemberIsDrawnOncePerWindowNotPerReader(t *testing.T) {
	var lookups int32
	h := NewHandlers().WithCore(namesCore(&lookups))
	for i := 0; i < 40; i++ {
		_ = h.frame([]byte(`{"id":"1","author":"Alice","source":"site","body":"hi"}`))
	}
	if n := atomic.LoadInt32(&lookups); n != 1 {
		t.Errorf("drew one author %d times for forty readers", n)
	}
}

// The handlers send the chips the page reads: author_html on member lines,
// users_html beside users.
func TestRecentAndOnlineCarryTheChips(t *testing.T) {
	old := deps
	t.Cleanup(func() { deps = old })
	SetDeps(Deps{
		Viewer: func(*gin.Context) *Viewer { return nil },
		Recent: func(context.Context, int, string, string) (any, error) {
			return []pluginapi.ChatMessage{
				{ID: "1", Author: "Alice", Source: "site", Body: "hello"},
				{ID: "2", Author: "someone", Source: "discord", Body: "hi"},
			}, nil
		},
		Subscribe:   func(string) (<-chan []byte, func()) { return nil, func() {} },
		OnlineCount: func() int { return 1 },
		OnlineUsers: func() []string { return []string{"Alice"} },
		WebhookURL:  func(context.Context) string { return "" },
		InviteURL:   func(context.Context) string { return "" },
		JSONOK:      func(c *gin.Context, _ gin.H) { c.JSON(http.StatusOK, gin.H{"ok": true}) },
		JSONError:   func(c *gin.Context, code int, msg string) { c.JSON(code, gin.H{"error": msg}) },
	})
	h := NewHandlers().WithCore(namesCore(nil))
	gin.SetMode(gin.TestMode)

	call := func(handler gin.HandlerFunc) map[string]json.RawMessage {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/chat/x", nil)
		handler(c)
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
		}
		var out map[string]json.RawMessage
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}

	recent := call(h.Recent)
	var msgs []map[string]any
	if err := json.Unmarshal(recent["messages"], &msgs); err != nil || len(msgs) != 2 {
		t.Fatalf("messages = %s (%v)", recent["messages"], err)
	}
	if html, _ := msgs[0]["author_html"].(string); !strings.Contains(html, "user-tag--mod") {
		t.Errorf("the member's line has no chip: %v", msgs[0])
	}
	if _, ok := msgs[1]["author_html"]; ok {
		t.Errorf("an unlinked Discord name was drawn as a member: %v", msgs[1])
	}

	for name, payload := range map[string]map[string]json.RawMessage{"recent": recent, "online": call(h.Online)} {
		var users []string
		var tags []string
		_ = json.Unmarshal(payload["users"], &users)
		_ = json.Unmarshal(payload["users_html"], &tags)
		if len(tags) != len(users) || len(tags) != 1 || !strings.Contains(tags[0], `href="/u/Alice"`) {
			t.Errorf("%s: users=%v users_html=%v, want one chip per name", name, users, tags)
		}
	}

	var frame map[string]any
	if err := json.Unmarshal(h.onlineFrame(), &frame); err != nil {
		t.Fatal(err)
	}
	if tags, _ := frame["users_html"].([]any); len(tags) != 1 {
		t.Errorf("the stream's online event carries no chips: %v", frame)
	}
}

// The script and the stylesheet colour no name. The chat used to keep its own
// role palette (a moderator was one colour here and another everywhere else)
// and to paint a ranked member's name in the rank colour inline.
func TestThePageColoursNoName(t *testing.T) {
	page := render(t, testVM())
	for _, gone := range []string{"chat-author role-", "authorStyle", "'color:' + escapeHTML(m.rank_color)"} {
		if strings.Contains(page, gone) {
			t.Errorf("the page still colours names itself (%q)", gone)
		}
	}
	for _, want := range []string{"m.author_html", "data.users_html", "users_html: d.users_html"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page does not use the server-drawn chip (%q missing)", want)
		}
	}
	if strings.Contains(chatCSS, ".chat-author.role-") {
		t.Error("the chat stylesheet still carries a role palette for names")
	}
}
