package httpapi

import (
	"context"
	"github.com/gin-gonic/gin"
	"net/http/httptest"
	"strings"
	"testing"

	ac "gos/internal/application/capability"
	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
	e "gos/internal/domain/execution"
	"gos/internal/domain/user"
)

type directoryGrant struct{ read, env bool }

func (g *directoryGrant) HasPermission(_ context.Context, _ user.User, code, scope, id string) (bool, error) {
	return g.read && code == "capability.view" && scope == "global" || g.env && code == "release.view" && scope == "application_env" && id == "shop::prod", nil
}
func TestCapabilityDirectory(t *testing.T) {
	cfg := ac.ConfiguredBinding{
		Target:         d.Target{App: "shop", Environment: "prod", Resource: "api"},
		Implementation: c.Implementation{Ref: c.Ref{Key: "job", Version: "v1"}, Contract: c.Ref{Key: "build.app", Version: "v1"}, Adapter: "jenkins", Operation: "sensitive-op"},
		Instance:       c.Ref{Key: "private-instance", Version: "v1"}, CredentialRef: "private-ref", Mapping: []c.Mapping{{Key: "revision", Native: "BRANCH"}},
	}
	dir, err := ac.NewDirectory([]ac.ConfiguredBinding{cfg}, map[string]ac.Adapter{"jenkins": {Features: e.Features{Observe: true, Logs: true}, Contracts: []string{"build.app:v1"}}})
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(authMiddleware(&artifactSession{actor: user.User{ID: "test", Status: user.StatusActive}}))
	g := &directoryGrant{}
	NewCapabilityHandler(dir, g).RegisterRoutes(router)
	call := func(auth bool, status int) string {
		req := httptest.NewRequest("GET", "/api/v2/capabilities", nil)
		if auth {
			req.Header.Set("Authorization", "Bearer test")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status || strings.Contains(w.Body.String(), "private-ref") || strings.Contains(w.Body.String(), "sensitive-op") {
			t.Fatal("unexpected response", w.Code)
		}
		return w.Body.String()
	}
	call(false, 401)
	call(true, 403)
	g.read = true
	if body := call(true, 200); strings.Contains(body, "private-instance") || !strings.Contains(body, "build.app") {
		t.Fatal("scope")
	}
	g.env = true
	if !strings.Contains(call(true, 200), "private-instance") {
		t.Fatal("missing binding")
	}
}
