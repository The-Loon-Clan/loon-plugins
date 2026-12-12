package forum

import (
	"html/template"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"

	"github.com/the-loon-clan/loon/core"

	"github.com/the-loon-clan/loon-plugins/pluginapi"
)

// Every member name on the forum is the one shared name widget. These pin it
// from both sides: each name site asks the host's renderer for the right FORM
// (a link of its own or plain inside a row link, the role passed when the row
// has it, inline or heading-sized), and with no host at all the pages still
// draw pluginapi's chip -- never a link inside a link, never a name colour of
// the forum's own.

// nameFixtures is one page of data per template, with a DISTINCT username at
// every name site, so a failure can say which site it is about.
func nameFixtures() map[string]map[string]any {
	now := time.Now()
	sp := func(s string) *string { return &s }
	ip := func(i int) *int { return &i }
	i64 := func(i int64) *int64 { return &i }

	thread := threadData(42, false) // the viewer is signed in, so the Quote button renders
	thread["Thread"] = &ForumThread{ID: 5, CategoryID: 1, UserID: 42, Username: "op-name", Role: "admin",
		Title: "how do I", CreatedAt: now, CategoryName: "General"}
	thread["Posts"] = []*forumPostView{{
		ForumPost: &ForumPost{ID: 9, ThreadID: 5, UserID: 7, Username: "poster", UserRole: "mod",
			Body: "raw", CreatedAt: now, QuotedPostID: i64(3), QuotedUsername: sp("quoted")},
		BodyHTML: template.HTML("<p>rendered</p>"),
	}}

	cat := sampleCategory()
	cat.LastThreadTitle, cat.LastPostUser = sp("latest thread"), sp("cat-latest")
	forums := map[string]any{
		"Categories": []*ForumCategory{cat},
		"Activity": []*ForumActivityItem{{PostID: 9, ThreadID: 5, ThreadTitle: "how do I",
			UserID: 7, Username: "replier", Role: "contributor", CategoryID: 1, CreatedAt: now}},
		"Contributors": []*ForumContributor{{UserID: 42, Username: "top-poster", Role: "admin", PostCount: 3}},
		"TotalThreads": 1, "TotalPosts": 1,
		"CurrentUserID": 42, "IsAdmin": false, "CSRFToken": "test-csrf",
	}

	category := map[string]any{
		"Category": sampleCategory(),
		"Threads": []*ForumThread{
			{ID: 5, CategoryID: 1, UserID: 9, Username: "starter", Role: "mod", Title: "replied to",
				ReplyCount: 1, LastPostAt: now, CreatedAt: now,
				LastPostUserID: ip(11), LastPostUsername: sp("last-replier"), LastPostRole: sp("user")},
			// No reply yet: the last-post column falls back to the OP.
			{ID: 6, CategoryID: 1, UserID: 12, Username: "solo", Role: "banned", Title: "no replies",
				LastPostAt: now, CreatedAt: now},
		},
		"Total": 2, "Page": 1, "TotalPages": 1,
		"PaginationHTML": template.HTML(""),
		"CurrentUserID":  42, "IsAdmin": false, "CSRFToken": "test-csrf",
	}

	return map[string]map[string]any{
		"community_thread.html":   thread,
		"community_forums.html":   forums,
		"community_category.html": category,
	}
}

// tagCall is one request a name site made of the renderer.
type tagCall struct {
	Role  string
	Plain bool
	Size  string
}

// recordTags points the plugin's Core at one whose host renderer records each
// name it is asked to draw and answers with a marker naming it.
func recordTags(t *testing.T) map[string][]tagCall {
	t.Helper()
	calls := map[string][]tagCall{}
	c := &core.Core{}
	if err := c.Register(pluginapi.UserTagWithName, pluginapi.UserTagWith(func(o pluginapi.UserTagOptions) template.HTML {
		calls[o.Name] = append(calls[o.Name], tagCall{Role: o.Role, Plain: o.Plain, Size: o.Size})
		return template.HTML(`<span data-name-widget="` + template.HTMLEscapeString(o.Name) + `"></span>`)
	})); err != nil {
		t.Fatal(err)
	}
	prev := fxCore
	fxCore = c
	t.Cleanup(func() { fxCore = prev })
	return calls
}

func TestEveryForumNameAsksTheHostRenderer(t *testing.T) {
	calls := recordTags(t)
	out := map[string]string{}
	for name, data := range nameFixtures() {
		out[name] = render1(t, name, data)
	}

	want := map[string][]tagCall{
		// Thread page.
		"op-name": {{Role: "admin"}}, // "Started by": a link of its own
		"poster": {
			{Role: "mod", Size: "lg"},   // the post card's heading-sized name
			{Role: "mod", Plain: true}}, // the reply preview's copy, beside the Quote button
		"quoted": {{Plain: true}}, // inside the quote's link; the row has no role, so it is looked up

		// Forum index.
		"cat-latest": {{Plain: true}}, // inside the category row's link; the rollup has no role
		"replier": {
			{Role: "contributor", Plain: true},  // "Latest reply by", inside the row's link
			{Role: "contributor", Plain: true}}, // the last-post column of the same row
		"top-poster": {{Role: "admin"}}, // the contributors rail: a link of its own

		// Category page: every name sits inside the thread row's link.
		"starter":      {{Role: "mod", Plain: true}},
		"last-replier": {{Role: "user", Plain: true}},
		"solo": {
			{Role: "banned", Plain: true},  // the byline
			{Role: "banned", Plain: true}}, // the last-post column's fallback to the OP
	}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("name renderer calls:\n got %v\nwant %v", calls, want)
	}

	// And each answer lands where its name belongs.
	marker := func(name string) string { return `<span data-name-widget="` + name + `"></span>` }
	for page, wants := range map[string][]string{
		"community_thread.html": {
			"Started by " + marker("op-name"),
			`<span class="forum-post-author-name">` + marker("poster") + `</span>`,
			"In reply to " + marker("quoted") + "</a>",
			`<template id="quote-user-9">` + marker("poster") + `</template>`,
		},
		"community_forums.html": {
			"by " + marker("cat-latest"),
			"Latest reply by " + marker("replier") + "</small>",
			`<span class="forum-contrib-name">` + marker("top-poster") + `</span>`,
		},
	} {
		for _, w := range wants {
			if !strings.Contains(out[page], w) {
				t.Errorf("%s does not place %q", page, w)
			}
		}
	}
}

// The reply preview is filled by script, which cannot call a template
// function, so it clones the chip rendered beside the Quote button. The two
// halves meet on an id; renaming either one alone would leave the preview
// showing the bare fallback name with nothing to say why.
func TestReplyPreviewClonesTheRenderedChip(t *testing.T) {
	got := render1(t, "community_thread.html", nameFixtures()["community_thread.html"])
	for _, want := range []string{
		`<template id="quote-user-9">`,
		`document.getElementById('quote-user-' + id)`,
		`<strong id="reply-quote-user"></strong>`,
		`document.getElementById('reply-quote-user')`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the thread page lacks %q", want)
		}
	}
	if strings.Contains(got, `getElementById('reply-quote-user').textContent = user`) {
		t.Error("the preview still writes the bare name instead of the chip")
	}

	// No Quote button, no copy: a locked thread offers nothing to quote.
	locked := nameFixtures()["community_thread.html"]
	locked["Thread"].(*ForumThread).Locked = true
	if got := render1(t, "community_thread.html", locked); strings.Contains(got, `<template id="quote-user-`) {
		t.Error("a locked thread still renders the reply preview's chip")
	}
}

// With no host renderer (a Core that publishes none, or none at all) every
// name is still the widget: pluginapi's built-in chip, same markup.
func TestForumNamesAreTheChipWithNoHost(t *testing.T) {
	prev := fxCore
	fxCore = nil
	t.Cleanup(func() { fxCore = prev })

	chip := func(name, role string, plain bool, size string) string {
		return string(pluginapi.BuildUserTag(pluginapi.UserTagOptions{Name: name, Plain: plain, Size: size}, role, ""))
	}
	want := map[string][]string{
		"community_thread.html": {
			"Started by " + chip("op-name", "admin", false, ""),
			chip("poster", "mod", false, "lg"),
			"In reply to " + chip("quoted", "member", true, "") + "</a>",
			`<template id="quote-user-9">` + chip("poster", "mod", true, "") + `</template>`,
		},
		"community_forums.html": {
			"by " + chip("cat-latest", "member", true, ""),
			"Latest reply by " + chip("replier", "contributor", true, ""),
			chip("top-poster", "admin", false, ""),
		},
		"community_category.html": {
			chip("starter", "mod", true, ""),
			chip("last-replier", "member", true, ""),
			chip("solo", "banned", true, ""),
		},
	}
	for page, data := range nameFixtures() {
		t.Run(page, func(t *testing.T) {
			got := render1(t, page, data)
			for _, w := range want[page] {
				if !strings.Contains(got, w) {
					t.Errorf("missing the chip %s", w)
				}
			}
			if strings.Contains(got, "role-name") {
				t.Error("a name still carries the forum's own role-colour classes")
			}
			assertNoNestedLinks(t, got)
		})
	}
}

// A username is member-controlled, and the widget's answer is template.HTML,
// which the page does not escape again. Every name site has to come out as
// text.
func TestAHostileUsernameStaysText(t *testing.T) {
	prev := fxCore
	fxCore = nil
	t.Cleanup(func() { fxCore = prev })

	const evil = `x"><script>alert(1)</script>`
	sp := func(s string) *string { return &s }
	data := nameFixtures()["community_thread.html"]
	data["Thread"].(*ForumThread).Username = evil
	post := data["Posts"].([]*forumPostView)[0]
	post.Username, post.QuotedUsername = evil, sp(evil)

	got := render1(t, "community_thread.html", data)
	if strings.Contains(got, "<script>alert(1)") {
		t.Fatalf("a username became markup:\n%s", got)
	}
	if !strings.Contains(got, "&lt;script&gt;alert(1)&lt;/script&gt;") {
		t.Error("the hostile name is not on the page as text")
	}
}

// The forum colours no names. What a name looks like is decided once, by the
// host stylesheet that defines the widget; a colour here -- on the widget, or
// on per-role classes of the forum's own -- is a second copy of that decision,
// which is how a member came to look different on the forum from every other
// page. Layout on the widget (the two narrow cells) is fine.
func TestForumStylesheetColoursNoNames(t *testing.T) {
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(forumCSS, "")
	if strings.Contains(css, "role-name") {
		t.Error("forumCSS still defines the forum's own .role-name colours")
	}
	for _, block := range strings.Split(css, "}") {
		open := strings.LastIndex(block, "{")
		if open < 0 {
			continue
		}
		sel, body := block[:open], block[open+1:]
		if i := strings.LastIndexAny(sel, "{;"); i >= 0 {
			sel = sel[i+1:]
		}
		if !strings.Contains(sel, "user-tag") && !strings.Contains(sel, "forum-contrib-name") &&
			!strings.Contains(sel, "forum-post-author-name") {
			continue
		}
		for _, decl := range strings.Split(body, ";") {
			prop, _, _ := strings.Cut(decl, ":")
			switch strings.TrimSpace(prop) {
			case "color", "--name-ink", "-webkit-text-fill-color":
				t.Errorf("forumCSS colours a name: %s { %s }", strings.TrimSpace(sel), strings.TrimSpace(decl))
			}
		}
	}
}

// The post card's author column is 11rem wide. At the widget's heading size,
// ordinary 17-20 character names broke there with a letter or two left on the
// second line. Below 62rem, where the column becomes a row, a longer name
// pushed the Joined/Posts values past the card's clipped edge. Neither shows
// until a member with a long name posts, so the three rules that prevent them
// are pinned here.
func TestPostCardNameFitsItsColumn(t *testing.T) {
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(forumCSS, "")
	rule := func(within, selector string) string {
		t.Helper()
		m := regexp.MustCompile(`(?:^|[}\s,])` + regexp.QuoteMeta(selector) + `\s*\{([^}]*)\}`).FindStringSubmatch(within)
		if m == nil {
			t.Fatalf("forumCSS has no rule for %q", selector)
		}
		return m[1]
	}

	// Sized for the column, not at the widget's heading size.
	if body := rule(css, ".forum-post-author-name .user-tag--lg"); !strings.Contains(body, "font-size") {
		t.Errorf("the author column does not size the heading-sized name for itself: {%s}", body)
	}

	// A name longer than the column splits evenly. text-wrap: balance does
	// not even out overflow-wrap's emergency breaks, so it needs break-all.
	wrap := rule(css, ".forum-post-author-name .user-tag__link")
	for _, want := range []string{"word-break: break-all", "text-wrap: balance"} {
		if !strings.Contains(wrap, want) {
			t.Errorf("the author column's name wrap is missing %q: {%s}", want, wrap)
		}
	}
	if strings.Contains(wrap, "overflow-wrap: anywhere") {
		t.Error("the name wrap uses overflow-wrap: anywhere, whose breaks balance cannot even out")
	}

	// The narrow layout's row wraps rather than squeezing or clipping.
	at := strings.Index(css, "@media (max-width: 62rem)")
	if at < 0 {
		t.Fatal("forumCSS has no 62rem narrow layout")
	}
	if body := rule(css[at:], ".forum-post-author"); !strings.Contains(body, "flex-wrap: wrap") {
		t.Errorf("the narrow post card's author row does not wrap: {%s}", body)
	}
}

// assertNoNestedLinks fails on an <a> opened inside another. A linked name
// inside a whole-row link is invalid HTML, and a browser "repairs" it by
// closing the row's link early -- which breaks the row's layout and leaves
// half of it unclickable.
func assertNoNestedLinks(t *testing.T, page string) {
	t.Helper()
	z := html.NewTokenizer(strings.NewReader(page))
	depth := 0
	for {
		switch z.Next() {
		case html.ErrorToken:
			return
		case html.StartTagToken:
			raw := string(z.Raw())
			if name, _ := z.TagName(); string(name) == "a" {
				if depth > 0 {
					t.Errorf("a link opened inside another link: %s", raw)
				}
				depth++
			}
		case html.EndTagToken:
			if name, _ := z.TagName(); string(name) == "a" && depth > 0 {
				depth--
			}
		}
	}
}
