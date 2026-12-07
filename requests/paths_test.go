package requests

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// ── Legacy redirects ────────────────────────────────────────────────────────

func legacyRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET(LegacyBase+"/requests", legacyPageRedirect)
	r.GET(LegacyBase+"/request/:id", legacyPageRedirect)
	r.POST(LegacyBase+"/requests/:id/vote", legacyMethodRedirect)
	r.GET(LegacyBase+"/requests/existing", legacyMethodRedirect)
	return r
}

// A legacy URL is never served, only forwarded — and a page URL loses its
// ?title= on the way, because forwarding a harvested release name onto v2
// would make a pre-move URL indistinguishable from a post-move one.
func TestLegacyPageRedirectDropsTitleKeepsTheRest(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"/community/requests", "/community/v2/requests"},
		{"/community/requests?tab=backlog&page=2", "/community/v2/requests?page=2&tab=backlog"},
		{"/community/requests?title=%5BGrp%5D+Show+-+01&anime_id=7", "/community/v2/requests?anime_id=7"},
		{"/community/request/41?private=1", "/community/v2/request/41?private=1"},
		{"/community/request/41?title=x", "/community/v2/request/41"},
	} {
		w := httptest.NewRecorder()
		legacyRouter().ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.in, nil))
		if w.Code != http.StatusFound {
			t.Errorf("%s: status %d, want 302 (temporary: a cached 301 strands members on rollback)", tc.in, w.Code)
		}
		if got := w.Header().Get("Location"); got != tc.want {
			t.Errorf("%s: Location %q, want %q", tc.in, got, tc.want)
		}
	}
}

// Actions and JSON helpers keep everything, method and body included: a form
// posted from a page rendered before the deploy must still land.
func TestLegacyMethodRedirectKeepsMethodAndQuery(t *testing.T) {
	w := httptest.NewRecorder()
	legacyRouter().ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/community/requests/5/vote", strings.NewReader("csrf=x")))
	if w.Code != http.StatusTemporaryRedirect {
		t.Fatalf("POST: status %d, want 307 so the client repeats the POST", w.Code)
	}
	if got := w.Header().Get("Location"); got != "/community/v2/requests/5/vote" {
		t.Errorf("POST: Location %q", got)
	}

	w = httptest.NewRecorder()
	legacyRouter().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/community/requests/existing?title=Show&anime_id=3", nil))
	if got := w.Header().Get("Location"); got != "/community/v2/requests/existing?anime_id=3&title=Show" {
		t.Errorf("JSON helper: Location %q — its title is an XHR parameter, not a link, and must survive", got)
	}
}

// ── Id prefill ──────────────────────────────────────────────────────────────

type prefillNzbs struct{ NzbStore }

func (prefillNzbs) GetNzbByID(ctx context.Context, id int64) (*NzbInfo, error) {
	switch id {
	case 42:
		return &NzbInfo{Title: "[Grp] Show - 01 (1080p)"}, nil
	case 43:
		return &NzbInfo{Filename: "show.01.nzb"}, nil
	}
	return nil, nil
}

func prefillCtx(query string) *gin.Context {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, listURL+query, nil)
	return c
}

func TestPrefillTitleResolvesIdsServerSide(t *testing.T) {
	h := &Handlers{deps: Deps{Nzbs: prefillNzbs{}}}
	anime := &Anime{AID: 7, Title: "Show"}
	for _, tc := range []struct {
		name, query string
		anime       *Anime
		want        string
	}{
		{"explicit title wins", "?title=Typed&nzb_id=42", nil, "Typed"},
		{"release id", "?nzb_id=42", nil, "[Grp] Show - 01 (1080p)"},
		{"release with no title falls back to its filename", "?nzb_id=43", nil, "show.01.nzb"},
		{"unknown release", "?nzb_id=99", nil, ""},
		{"garbage id", "?nzb_id=abc", nil, ""},
		{"release id beats the anime", "?nzb_id=42&anime_id=7&open=1", anime, "[Grp] Show - 01 (1080p)"},
		{"anime request button", "?anime_id=7&open=1", anime, "Show"},
		// A bare anime_id is the "requests for this anime" filter. It has
		// never prefilled the form, and the form's script would auto-search
		// on any prefilled title — so it must stay empty.
		{"anime filter alone", "?anime_id=7", anime, ""},
	} {
		if got := h.prefillTitle(prefillCtx(tc.query), tc.anime); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// The point of the id links: the rendered form carries the title, and the
// URL that produced it does not.
func TestReleaseIdArrivalRendersTheTitle(t *testing.T) {
	store := scopedStore()
	h, _, body := originHandler(t, store)
	h.deps.Nzbs = prefillNzbs{}
	getRequestsPage(t, h, "?nzb_id=42")
	if !strings.Contains(*body, `value="[Grp] Show - 01 (1080p)"`) {
		t.Errorf("nzb_id arrival did not prefill the title field")
	}
}
