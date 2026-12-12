package roadmap

import (
	"context"
	"encoding/json"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/the-loon-clan/loon/core"
)

// Every member's name on these pages is drawn by the site's one name widget,
// so a role colour or worn name effect looks the same here as everywhere else.
// The pages that build names in JavaScript get the widget's markup in their
// JSON (username_html), drawn server-side, beside the fields they always had.

// withNameCore points the widget at a Core whose user lookup knows the given
// roles, and returns a count of the lookups it was asked for.
func withNameCore(t *testing.T, roles map[string]core.Role) *int {
	t.Helper()
	lookups := new(int)
	prev := fxCore
	fxCore = &core.Core{Users: core.NewUsers(core.UsersAdapter{
		GetByUsernameFn: func(_ context.Context, name string) (*core.User, error) {
			*lookups++
			if r, ok := roles[name]; ok {
				return &core.User{Username: name, Role: r}, nil
			}
			return nil, nil
		},
	})}
	t.Cleanup(func() { fxCore = prev })
	return lookups
}

// nameChip is the widget's markup for one member with no name effect worn.
func nameChip(name, slug, title string) string {
	return `<span class="user-tag user-tag--` + slug + `"><a class="user-tag__link" href="/u/` + name +
		`" title="` + title + `">` + name + `</a></span>`
}

// A request row already JOINed its author's role, so the widget is handed it:
// the row's role is drawn, and nothing is looked up per row.
func TestProposalRowDrawsItsAuthorWithTheRowsRole(t *testing.T) {
	lookups := withNameCore(t, map[string]core.Role{"tester": core.RoleAdmin})
	d := proposalsData()
	p := sampleProposal()
	p.UserRole = "mod"
	d["Proposals"] = []*FlowProposal{p}

	out := testRender(t, "flow_proposals.html", d)
	if want := nameChip("tester", "mod", "Moderator"); !strings.Contains(out, want) {
		t.Errorf("the request row did not draw its author with the row's role:\nwant %s", want)
	}
	if *lookups != 0 {
		t.Errorf("the row carried its author's role and the widget still looked it up %d time(s)", *lookups)
	}
	// The role pill is not a name and stays beside it.
	if !strings.Contains(out, `<span class="role-badge role-mod ms-1">Mod</span>`) {
		t.Error("the Mod pill beside the author went missing")
	}
	// The two names this page builds in script read the server-drawn chip.
	for _, want := range []string{
		"(m.username_html || escapeHtml(m.username))",
		"(c.username_html || escapeHtml(c.username))",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("a script-built name does not use username_html: %q", want)
		}
	}
}

func TestMockupNamesUseTheNameWidget(t *testing.T) {
	withNameCore(t, map[string]core.Role{"tester": core.RoleContributor})
	want := nameChip("tester", "contributor", "Contributor")

	mockups := func(author string) gin.H {
		return gin.H{
			"ActiveNav": "community",
			"Mockups": []*MockupSummary{{ID: 1, Label: "Login mock", HTML: "<div>m</div>",
				VoteCount: 1, CreatedAt: time.Now(), AuthorName: author}},
			"Sort": "newest", "Scope": "all",
		}
	}
	if out := testRender(t, "flow_mockups.html", mockups("tester")); !strings.Contains(out, "by "+want) {
		t.Error("a mockup card did not draw its author with the name widget")
	}
	// No author is not a member: the placeholder stays text.
	if out := testRender(t, "flow_mockups.html", mockups("")); !strings.Contains(out, "anon") || strings.Contains(out, "user-tag") {
		t.Error("an authorless mockup should read anon, with no name chip")
	}

	out := testRender(t, "flow_mockup_detail.html", gin.H{
		"ActiveNav": "community", "Node": sampleNode(2), "Parent": nil,
		"Comments":   []*FlowComment{{ID: 1, UserID: 7, Username: "tester", Body: "nice", CreatedAt: time.Now()}},
		"Voted":      false,
		"MockupHTML": template.HTML("<div>mock</div>"), "MockupNotesHTML": template.HTML(""),
		"ParentHTML": template.HTML(""), "ParentNotesHTML": template.HTML(""),
	})
	if !strings.Contains(out, want) {
		t.Error("a mockup comment did not draw its author with the name widget")
	}
}

// The canvas builds its comment list in script, so it reads username_html and
// keeps the viewer's own chip for the comment it echoes locally.
func TestCanvasCommentsUseTheServerDrawnName(t *testing.T) {
	withNameCore(t, map[string]core.Role{"tester": core.RoleMod})
	out := testRender(t, "flow.html", gin.H{"ActiveNav": "community"})
	// html/template writes the chip into script as a JSON string literal.
	lit, err := json.Marshal(nameChip("tester", "mod", "Moderator"))
	if err != nil {
		t.Fatal(err)
	}
	if want := "const VIEWER_TAG = " + string(lit) + ";"; !strings.Contains(out, want) {
		t.Errorf("the viewer's chip is not in the page script: want %s", want)
	}
	for _, want := range []string{
		"username_html: c.username_html",
		"(c.username_html || escapeText(c.username || 'user'))",
		"username_html: VIEWER_TAG",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the canvas comment list does not use the server-drawn name: %q", want)
		}
	}
}

// ── The JSON the scripts render ─────────────────────────────────────────────

// nameFlowStore implements only what these handlers call; the embedded nil
// interface makes any other call panic.
type nameFlowStore struct {
	FlowStore
	node     *FlowNode
	comments []*FlowComment
	similar  []*FlowProposal
}

func (s *nameFlowStore) GetFlowNode(context.Context, int64) (*FlowNode, error) { return s.node, nil }
func (s *nameFlowStore) GetFlowComments(context.Context, int64) ([]*FlowComment, error) {
	return s.comments, nil
}
func (s *nameFlowStore) SearchSimilarProposals(context.Context, string, int) ([]*FlowProposal, error) {
	return s.similar, nil
}
func (s *nameFlowStore) AddFlowComment(_ context.Context, nodeID int64, userID int, username, body string) (*FlowComment, error) {
	return &FlowComment{ID: 9, NodeID: nodeID, UserID: userID, Username: username, Body: body, CreatedAt: time.Now()}, nil
}

type nameStore struct{ Store }

func (nameStore) ListRoadmapItemsByFlowNode(context.Context, int64) ([]*RoadmapItem, error) {
	return nil, nil
}
func (nameStore) ListChangelogEntriesByFlowNode(context.Context, int64) ([]*ChangelogEntry, error) {
	return nil, nil
}

func nameHandlers(flow FlowStore) *Handlers {
	return &Handlers{
		deps: Deps{
			Viewer: func(*gin.Context) *Viewer { return &Viewer{ID: 7, Username: "tester"} },
			RenderForumMarkdown: func(src string) template.HTML {
				return template.HTML(template.HTMLEscapeString(src))
			},
		},
		store: nameStore{},
		flow:  flow,
	}
}

// nameServe runs one handler and decodes its JSON reply into out.
func nameServe(t *testing.T, h gin.HandlerFunc, method, target, body string, params gin.Params, out any) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	var rdr io.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	}
	c.Request = httptest.NewRequest(method, target, rdr)
	if body != "" {
		c.Request.Header.Set("Content-Type", "application/json")
	}
	c.Params = params
	h(c)
	if w.Code != http.StatusOK {
		t.Fatalf("%s %s = %d: %s", method, target, w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
		t.Fatalf("decode %s: %v\n%s", target, err, w.Body.String())
	}
}

type nameCommentJSON struct {
	ID           int64  `json:"id"`
	UserID       int    `json:"user_id"`
	Username     string `json:"username"`
	Body         string `json:"body"`
	BodyHTML     string `json:"body_html"`
	UsernameHTML string `json:"username_html"`
}

// The duplicate hint's rows carry the author's role, so the chip uses it.
func TestSimilarProposalsSendTheAuthorDrawn(t *testing.T) {
	lookups := withNameCore(t, map[string]core.Role{"mira": core.RoleAdmin})
	flow := &nameFlowStore{similar: []*FlowProposal{{FlowNode: *sampleNode(3), Username: "mira", UserRole: "mod"}}}
	var resp struct {
		Matches []struct {
			Username     string `json:"username"`
			UsernameHTML string `json:"username_html"`
		} `json:"matches"`
	}
	nameServe(t, nameHandlers(flow).SimilarProposals, "GET", "/flow/proposals/similar?q=better", "", nil, &resp)
	if len(resp.Matches) != 1 {
		t.Fatalf("matches = %d, want 1", len(resp.Matches))
	}
	m := resp.Matches[0]
	if m.Username != "mira" {
		t.Errorf("username = %q, the plain field must stay", m.Username)
	}
	if want := nameChip("mira", "mod", "Moderator"); m.UsernameHTML != want {
		t.Errorf("username_html = %s\nwant %s", m.UsernameHTML, want)
	}
	if *lookups != 0 {
		t.Errorf("the row carried its author's role and the widget still looked it up %d time(s)", *lookups)
	}
}

// The expanded request thread: each comment's author arrives drawn, beside the
// body_html it already carried.
func TestProposalDetailsSendCommentAuthorsDrawn(t *testing.T) {
	withNameCore(t, map[string]core.Role{"tester": core.RoleContributor})
	flow := &nameFlowStore{node: sampleNode(1),
		comments: []*FlowComment{{ID: 1, UserID: 7, Username: "tester", Body: "nice", CreatedAt: time.Now()}}}
	var resp struct {
		Comments []nameCommentJSON `json:"comments"`
	}
	nameServe(t, nameHandlers(flow).ProposalDetails, "GET", "/flow/proposals/1/details", "",
		gin.Params{{Key: "id", Value: "1"}}, &resp)
	if len(resp.Comments) != 1 {
		t.Fatalf("comments = %d, want 1", len(resp.Comments))
	}
	c := resp.Comments[0]
	if want := nameChip("tester", "contributor", "Contributor"); c.UsernameHTML != want {
		t.Errorf("username_html = %s\nwant %s", c.UsernameHTML, want)
	}
	if c.Username != "tester" || c.BodyHTML != "nice" {
		t.Errorf("the comment's own fields changed: %+v", c)
	}
}

// The canvas's comment list and the comment a post returns: the row's own
// fields are unchanged, with the author drawn beside them.
func TestCanvasCommentEndpointsSendTheAuthorDrawn(t *testing.T) {
	withNameCore(t, map[string]core.Role{"tester": core.RoleMod})
	want := nameChip("tester", "mod", "Moderator")
	flow := &nameFlowStore{node: sampleNode(1),
		comments: []*FlowComment{{ID: 1, NodeID: 1, UserID: 7, Username: "tester", Body: "nice", CreatedAt: time.Now()}}}
	h := nameHandlers(flow)

	var list struct {
		Comments []nameCommentJSON `json:"comments"`
	}
	nameServe(t, h.ListNodeComments, "GET", "/flow/node/1/comments", "", gin.Params{{Key: "id", Value: "1"}}, &list)
	if len(list.Comments) != 1 {
		t.Fatalf("comments = %d, want 1", len(list.Comments))
	}
	if c := list.Comments[0]; c.ID != 1 || c.UserID != 7 || c.Username != "tester" || c.Body != "nice" || c.UsernameHTML != want {
		t.Errorf("listed comment = %+v\nwant its own fields plus username_html %s", c, want)
	}

	var posted struct {
		Comment nameCommentJSON `json:"comment"`
	}
	nameServe(t, h.AddNodeComment, "POST", "/flow/node/1/comment", `{"body":"hello"}`, gin.Params{{Key: "id", Value: "1"}}, &posted)
	if c := posted.Comment; c.ID != 9 || c.Username != "tester" || c.Body != "hello" || c.UsernameHTML != want {
		t.Errorf("posted comment = %+v\nwant its own fields plus username_html %s", c, want)
	}
}
