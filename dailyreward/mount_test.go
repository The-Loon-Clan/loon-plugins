package dailyreward

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/the-loon-clan/loon/core"
)

// prodShapedCore is a host whose CurrentUser reports ONLY the member its
// Authenticate chain attached — nothing engine-wide attaches anyone. That is
// ameNZB's wiring, and the one the claim route broke on: mounted without the
// chain, the handler saw every member as anonymous.
func prodShapedCore(engine *gin.Engine, signedIn bool) *core.Core {
	return &core.Core{
		Router: core.NewRouter(core.RouterAdapter{Engine: engine}),
		Auth: core.NewAuth(core.AuthAdapter{
			AuthenticateFn: func() gin.HandlersChain {
				return gin.HandlersChain{func(gc *gin.Context) {
					if signedIn {
						gc.Set("member", &core.User{ID: 7, Username: "tester", Role: core.RoleUser})
					}
				}}
			},
			CurrentUserFn: func(gc *gin.Context) (*core.User, bool) {
				v, ok := gc.Get("member")
				if !ok {
					return nil, false
				}
				return v.(*core.User), true
			},
		}),
	}
}

func TestClaimRouteSeesTheSignedInMember(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, signedIn := range []bool{true, false} {
		engine := gin.New()
		c := prodShapedCore(engine, signedIn)
		var reached bool
		var saw *core.User
		mountClaim(c, func(gc *gin.Context) {
			reached = true
			saw, _ = c.Auth.CurrentUser(gc)
			gc.Status(http.StatusNoContent)
		})

		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/plugin/dailyreward/claim", nil))
		if !reached {
			t.Fatalf("signedIn=%v: POST /plugin/dailyreward/claim never reached the handler (status %d)", signedIn, w.Code)
		}
		switch {
		case signedIn && (saw == nil || saw.ID != 7):
			t.Errorf("the claim handler did not see the signed-in member — the route is missing the host's Authenticate chain")
		case !signedIn && saw != nil:
			t.Errorf("an anonymous request was handed a member")
		}
	}
}
