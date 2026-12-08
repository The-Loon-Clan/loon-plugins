package rewards

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/the-loon-clan/loon/core"
)

// Same failure as dailyreward's claim (see its mount_test.go): on a host whose
// CurrentUser reports only what Authenticate attached, a route mounted without
// the chain sees every member as anonymous.
func TestMemberClaimRouteSeesTheSignedInMember(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	c := &core.Core{
		Router: core.NewRouter(core.RouterAdapter{Engine: engine}),
		Auth: core.NewAuth(core.AuthAdapter{
			AuthenticateFn: func() gin.HandlersChain {
				return gin.HandlersChain{func(gc *gin.Context) {
					gc.Set("member", &core.User{ID: 7, Username: "tester", Role: core.RoleUser})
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
	var saw *core.User
	mountMemberClaim(c, func(gc *gin.Context) {
		saw, _ = c.Auth.CurrentUser(gc)
		gc.Status(http.StatusNoContent)
	})

	w := httptest.NewRecorder()
	engine.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/plugin/rewards/claim", nil))
	if saw == nil || saw.ID != 7 {
		t.Fatalf("the member claim handler did not see the signed-in member (status %d) — the route is missing the host's Authenticate chain", w.Code)
	}
}
