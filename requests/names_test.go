package requests

import (
	"context"
	"strings"
	"testing"

	"github.com/the-loon-clan/loon/core"
)

// Who filed a request is drawn by the site's one name widget, so a member's
// role colour and worn name effect look the same here as everywhere else. An
// automated row's Username is an importer's label, not a member, and must stay
// text: a chip would colour a bot as a member and link a profile that does not
// exist. The exception is a bulk import, filed under the clicking member's own
// name.

// withNameCore points the widget at a Core whose user lookup knows the given
// roles, and puts the previous Core back afterwards.
func withNameCore(t *testing.T, roles map[string]core.Role) {
	t.Helper()
	prev := fxCore
	fxCore = &core.Core{Users: core.NewUsers(core.UsersAdapter{
		GetByUsernameFn: func(_ context.Context, name string) (*core.User, error) {
			if r, ok := roles[name]; ok {
				return &core.User{Username: name, Role: r}, nil
			}
			return nil, nil
		},
	})}
	t.Cleanup(func() { fxCore = prev })
}

// chipFor is the widget's markup for one member, as pluginapi.BuildUserTag
// draws it with no name effect worn.
func chipFor(name, slug, title string) string {
	return `<span class="user-tag user-tag--` + slug + `"><a class="user-tag__link" href="/u/` + name +
		`" title="` + title + `">` + name + `</a></span>`
}

func automatedRequest(id int64) *Request {
	r := sampleRequest(id)
	r.Origin = "feed"
	r.Username = "nyaa-bot"
	return r
}

// Every list that draws a requester: the member / auto-filed table and its
// cover grid, the backlog (which mixes origins on purpose), and needs-sourcing.
func TestRequesterNamesUseTheNameWidget(t *testing.T) {
	withNameCore(t, map[string]core.Role{"tester": core.RoleMod})
	want := chipFor("tester", "mod", "Moderator")

	t.Run("member list and cover grid", func(t *testing.T) {
		out := testRender(t, "community_requests.html", listPageData("open"))
		if !strings.Contains(out, "<span>"+want+"</span>") {
			t.Errorf("the member list did not draw the requester with the name widget:\n%s", want)
		}
		if !strings.Contains(out, `<div class="cover-date rq-card-by">`+want) {
			t.Error("a cover card did not draw the requester with the name widget")
		}
	})

	t.Run("backlog mixes members and automation", func(t *testing.T) {
		d := backlogPageData()
		bot := automatedRequest(4)
		d["Requests"] = []*Request{backlogRequest(1, "stale", 0), bot}
		out := testRender(t, "community_requests.html", d)
		if !strings.Contains(out, "<span>"+want+"</span>") {
			t.Error("the backlog's member row did not draw the name widget")
		}
		assertLabelStaysText(t, out)
	})

	t.Run("needs sourcing", func(t *testing.T) {
		d := listPageData("sourcing")
		out := testRender(t, "community_requests.html", d)
		if !strings.Contains(out, "<span>asked by "+want+"</span>") {
			t.Error("needs-sourcing did not draw who is waiting with the name widget")
		}
	})
}

// The auto-filed tab is all importer labels: nothing on it is a member.
func TestAutomatedRequesterStaysText(t *testing.T) {
	withNameCore(t, map[string]core.Role{"nyaa-bot": core.RoleAdmin})
	d := listPageData("automated")
	d["Requests"] = []*Request{automatedRequest(1), automatedRequest(2)}
	out := testRender(t, "community_requests.html", d)
	assertLabelStaysText(t, out)
	if !strings.Contains(out, "<span>nyaa-bot</span>") {
		t.Error("the auto-filed list lost its importer label")
	}
	if !strings.Contains(out, `<div class="cover-date rq-card-by">nyaa-bot &middot;`) {
		t.Error("an auto-filed cover card lost its importer label")
	}
}

// A bulk import (a release group's "request everything missing") is one
// member's click, and every row it files carries that member's own name. The
// row sits on the auto-filed side and wears the auto-filed label, and its
// requester is still a member: the name widget, on the list, the cover grid
// and the detail page alike.
func TestBulkImportNamesTheMemberWhoClicked(t *testing.T) {
	withNameCore(t, map[string]core.Role{"archivist": core.RoleContributor, "nyaa-bot": core.RoleAdmin})
	want := chipFor("archivist", "contributor", "Contributor")
	bulk := sampleRequest(1)
	bulk.Origin, bulk.Username = "bulk", "archivist"

	d := listPageData("automated")
	d["Requests"] = []*Request{bulk, automatedRequest(2)}
	out := testRender(t, "community_requests.html", d)
	if !strings.Contains(out, "<span>"+want+"</span>") {
		t.Errorf("a bulk import's row did not draw the member who filed it with the name widget:\n%s", want)
	}
	if !strings.Contains(out, `<div class="cover-date rq-card-by">`+want) {
		t.Error("a bulk import's cover card did not draw the member who filed it with the name widget")
	}
	if !strings.Contains(out, "auto: bulk import") {
		t.Error("the bulk row lost its auto-filed label")
	}
	// The feed row beside it is still an importer's label.
	assertLabelStaysText(t, out)

	dd := detailPageData()
	dd["Request"] = bulk
	out = testRender(t, "community_request_detail.html", dd)
	if !strings.Contains(out, "Requested by "+want+" on ") {
		t.Error("a bulk import's detail heading did not draw the member who filed it with the name widget")
	}
}

func assertLabelStaysText(t *testing.T, out string) {
	t.Helper()
	if strings.Contains(out, "/u/nyaa-bot") {
		t.Error("an importer label was linked to a member profile")
	}
	if strings.Contains(out, `user-tag__link" href="/u/nyaa-bot`) || strings.Contains(out, ">nyaa-bot</a>") {
		t.Error("an importer label was drawn as a member's name")
	}
}

// The detail page: the requester in the heading, and whoever proposed an edit.
func TestDetailNamesUseTheNameWidget(t *testing.T) {
	withNameCore(t, map[string]core.Role{"tester": core.RoleContributor})
	want := chipFor("tester", "contributor", "Contributor")

	out := testRender(t, "community_request_detail.html", detailPageData())
	if !strings.Contains(out, "Requested by "+want+" on ") {
		t.Error("the heading did not draw the requester with the name widget")
	}
	if !strings.Contains(out, "by "+want) || strings.Count(out, want) < 2 {
		t.Error("the proposed action did not draw its proposer with the name widget")
	}

	d := detailPageData()
	d["Request"] = automatedRequest(1)
	out = testRender(t, "community_request_detail.html", d)
	if !strings.Contains(out, "Requested by <strong>nyaa-bot</strong> on ") {
		t.Error("an auto-filed request's heading lost its importer label")
	}
	assertLabelStaysText(t, out)
}
