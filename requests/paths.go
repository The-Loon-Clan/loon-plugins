package requests

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// Base is where the board lives: the list is Base+"/requests", one request
// is Base+"/request/<id>", and every action hangs off the plural form.
//
// It moved from LegacyBase to /community/v2 on 2026-12-07, and the reason is
// evidential rather than technical. Automated DMCA notices were citing
// request-form prefill URLs (/community/requests?title=<release name>) that a
// crawler harvested while the site was publicly readable. A versioned path
// dates every URL a notice can cite: a LegacyBase URL was collected before
// the move, a v2 one after it. The host's links stopped carrying release
// names at the same time (nzb_id / anime_id prefill, below), so a v2 URL has
// no title in it to cite in the first place.
//
// Moving again (v3) is: change Base, turn this LegacyBase into the redirect
// group for the old v2 prefix as well, and add the host's page-policy rules
// for the new prefix — page-audit -check fails until the last one is done.
const Base = "/community/v2"

// LegacyBase is the board's original prefix. Every route is still registered
// there, but only ever answers with a redirect to Base (see legacyRedirect),
// so bookmarks, open tabs and in-flight forms keep working while no page is
// served at a URL that predates the move.
//
// The calendar's torrent search is the one exception: it was never a request
// page, it only shares the board's search backends, so it stays put.
const LegacyBase = "/community"

const (
	// listURL is the board itself.
	listURL = Base + "/requests"
)

// detailURL is one request's page.
func detailURL(id int64) string {
	return Base + "/request/" + strconv.FormatInt(id, 10)
}

// legacyPageRedirect answers a GET for an old page URL — the list or a
// detail page — with the same page under Base.
//
// `title` is dropped on the way. A legacy URL carrying a release name is
// exactly the shape the harvester collected, and forwarding the name onto v2
// would launder a pre-move URL into a post-move one, which is the one thing
// the version exists to tell apart. Everything else (tab, page, anime_id,
// season, ...) carries over, so a member's bookmark lands where it pointed.
func legacyPageRedirect(c *gin.Context) {
	q := c.Request.URL.Query()
	q.Del("title")
	legacyRedirect(c, http.StatusFound, q)
}

// legacyMethodRedirect answers everything else under LegacyBase — the POST
// actions and the JSON helpers — with 307, which makes the client repeat the
// same method with the same body. A form posted from a page rendered before
// the deploy therefore still lands, CSRF token and all.
func legacyMethodRedirect(c *gin.Context) {
	legacyRedirect(c, http.StatusTemporaryRedirect, c.Request.URL.Query())
}

// legacyRedirect is temporary (302/307), never permanent. A browser caches a
// 301 indefinitely, and a rollback to a build that only knows LegacyBase
// would then strand every member who had followed one.
func legacyRedirect(c *gin.Context, status int, q url.Values) {
	target := Base + strings.TrimPrefix(c.Request.URL.Path, LegacyBase)
	if enc := q.Encode(); enc != "" {
		target += "?" + enc
	}
	c.Redirect(status, target)
}
