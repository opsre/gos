package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"gos/internal/application/usecase"
	"gos/internal/domain/application"
	"gos/internal/domain/artifact"
	"gos/internal/domain/user"
	"gos/internal/infrastructure/persistence/sqlrepo"
)

type artifactSession struct {
	actor      user.User
	permission string
}

func (s *artifactSession) ResolveUserByToken(_ context.Context, token string) (user.User, user.UserSession, error) {
	if token != "test" {
		return user.User{}, user.UserSession{}, errors.New("invalid token")
	}
	return s.actor, user.UserSession{}, nil
}

func (s *artifactSession) HasPermission(_ context.Context, u user.User, code, scope, id string) (bool, error) {
	return u.ID == s.actor.ID && code == s.permission && scope == "application" && id == "shop", nil
}
func (s *artifactSession) GetByID(_ context.Context, id string) (application.Application, error) {
	return application.Application{ID: id, Status: application.StatusActive}, nil
}

func artifactTestAPI(t *testing.T) (*gin.Engine, *artifactSession, *sqlrepo.ArtifactRegistry, *sql.DB) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	registry := sqlrepo.NewArtifactRegistry(db, "sqlite")
	if err := registry.InitSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	s := &artifactSession{actor: user.User{ID: "bot", Status: user.StatusActive}, permission: "artifact.register"}
	m := usecase.NewArtifactManager(registry, s, s, registry, []artifact.Binding{
		{ApplicationID: "shop", Kind: artifact.Image, RepositoryID: "images", Prefix: "shop"},
		{ApplicationID: "shop", Kind: artifact.File, RepositoryID: "packages", Prefix: "42"},
	})
	router := gin.New()
	router.Use(authMiddleware(s))
	NewArtifactHandler(m).RegisterRoutes(router)
	return router, s, registry, db
}

func artifactPOST(t *testing.T, router http.Handler, app, token, key, body string, want int) string {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/v2/apps/"+app+"/artifact-registrations", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("got %d, want %d: %s", w.Code, want, w.Body.String())
	}
	return w.Body.String()
}

func TestRegisterArtifactsHTTP(t *testing.T) {
	router, s, r, db := artifactTestAPI(t)
	hash := strings.Repeat("a", 64)
	body := `{"source":{"kind":"ci","attemptId":"run42"},"outputs":[
 {"name":"server-jar","type":"file","format":"jar","repositoryId":"packages","objectKey":"42/app.jar","sha256":"` + hash + `"},
 {"name":"server-image","type":"image","repositoryId":"images","path":"shop/app","digest":"sha256:` + hash + `"}]}`
	post := func(key, data string, status int) string {
		return artifactPOST(t, router, "shop", "test", key, data, status)
	}
	artifactPOST(t, router, "shop", "", "key", body, 401)
	artifactPOST(t, router, "other", "test", "key", body, 403)
	post("key", body, 403)
	grant := artifact.Source{Kind: artifact.CI, ID: "run42"}
	for i := 0; i < 2; i++ {
		if err := r.BindArtifactAttempt(t.Context(), "shop", "bot", grant); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.BindArtifactAttempt(t.Context(), "shop", "other", grant); !errors.Is(err, artifact.ErrConflict) {
		t.Fatal(err)
	}
	s.actor.ID = "other"
	post("key", body, 403)
	s.actor.ID = "bot"
	post("", body, 400)
	post("key", body+"{}", 400)
	post("key", strings.Replace(body, "shop/app", "shop-other/app", 1), 403)
	post("key", strings.Replace(body, "images", "wrong", 1), 403)
	post("key", strings.Replace(body, "sha256:", "md5:", 1), 400)
	post("key", strings.Replace(body, `"source"`, `"state":"verified","source"`, 1), 400)
	post("key", strings.Replace(body, `"source"`, `"actorId":"admin","source"`, 1), 400)

	var n int
	if err := db.QueryRow("SELECT count(*) FROM artifact_registration").Scan(&n); err != nil || n != 0 {
		t.Fatalf("denied batch persisted: %d err=%v", n, err)
	}
	first := post("key", body, 200)
	if post("key", body, 200) != first {
		t.Fatal("changed replay")
	}
	var got ArtifactRegistrationResponse
	if err := json.Unmarshal([]byte(first), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Outputs) != 2 || got.ID == "" {
		t.Fatal(first)
	}
	for _, name := range []string{"server-jar", "server-image"} {
		out := got.Outputs[name]
		if out.State != "pending" || out.ArtifactID == "" || out.OriginID == "" {
			t.Fatal(out)
		}
	}
	post("key", strings.Replace(body, "app.jar", "new.jar", 1), 409)
	post("another-key", strings.Replace(body, "app.jar", "new.jar", 1), 409)
	post("another-key", body, 200)
	if err := db.QueryRow("SELECT count(*) FROM artifact_origin").Scan(&n); err != nil || n != 2 {
		t.Fatalf("origins: %d err=%v", n, err)
	}
	s.permission = "artifact.import"
	post("key", body, 403)
}

func TestArtifactBuildOutputs(t *testing.T) {
	_, s, r, _ := artifactTestAPI(t)
	s.permission = "artifact.view"
	m := usecase.NewArtifactManager(r, s, s, r, nil)
	req := artifact.Registration{ApplicationID: "shop", ActorID: "bot", RequestKey: "results", Source: artifact.Source{Kind: artifact.CI, ID: "ci-2"}, Outputs: []artifact.Output{
		{Name: "server-jar", Kind: artifact.File, Location: artifact.Location{RepositoryID: "packages", Path: "42/app.jar"}, Format: "jar", SHA256: strings.Repeat("b", 64)},
		{Name: "server-image", Kind: artifact.Image, Location: artifact.Location{RepositoryID: "images", Path: "shop/server"}, SHA256: strings.Repeat("a", 64)},
	}}
	if _, err := r.Register(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	resolve := func(names ...string) (map[string]artifact.Origin, error) {
		return m.BuildOutputs(t.Context(), s.actor, "shop", "ci-2", names)
	}
	for _, names := range [][]string{nil, {"server-jar"}, {"server-image"}, {"server-image", "server-jar"}, {"server-jar", "server-image"}} {
		items, err := resolve(names...)
		if err != nil || len(items) != len(names) {
			t.Fatal(err, items)
		}
		for _, n := range names {
			if items[n].Output.Name != n || items[n].ArtifactID == "" {
				t.Fatal(items)
			}
		}
	}
	if items, err := resolve("server-jar", "missing"); !errors.Is(err, artifact.ErrMissingOutput) || items != nil {
		t.Fatal("partial results", items, err)
	}
	if _, err := resolve("server-jar", "server-jar"); !errors.Is(err, artifact.ErrInvalid) {
		t.Fatal(err)
	}
	s.permission = "artifact.register"
	if _, err := resolve("server-jar"); !errors.Is(err, usecase.ErrArtifactForbidden) {
		t.Fatal(err)
	}
}

func TestExternalArtifactRegistration(t *testing.T) {
	router, s, repo, db := artifactTestAPI(t)
	body := `{"source":{"kind":"external","batchId":"batch-1"},"outputs":[
 {"name":"app","type":"file","format":"jar","repositoryId":"packages","objectKey":"42/app.jar"},
 {"name":"image","type":"image","repositoryId":"images","path":"shop/app","digest":"sha256:` + strings.Repeat("a", 64) + `"}]}`
	post := func(key, b string, status int) string { return artifactPOST(t, router, "shop", "test", key, b, status) }
	post("import", body, 403)
	s.permission = "artifact.import"
	post("import", strings.Replace(body, `"batchId"`, `"attemptId":"spoof","batchId"`, 1), 400)
	first := post("import", body, 200)
	if post("import", body, 200) != first {
		t.Fatal("replay changed response")
	}
	var got ArtifactRegistrationResponse
	if err := json.Unmarshal([]byte(first), &got); err != nil {
		t.Fatal(err)
	}
	claim := got.Outputs["app"]
	if claim.ArtifactID != "" || claim.State != "missing_digest" || got.Outputs["image"].State != "pending" {
		t.Fatal(got)
	}
	orig, err := repo.GetOrigin(t.Context(), "shop", claim.OriginID)
	if err != nil || orig.Source.Kind != artifact.External || orig.Source.ID != "batch-1" || orig.ActorID != "bot" {
		t.Fatal(orig, err)
	}
	post("new", body, 200)
	s.actor.ID = "other"
	post("reassign", strings.Replace(body, `"name":"app"`, `"name":"new"`, 1), 409)
	var n int
	if err := db.QueryRow("SELECT count(*) FROM artifact_attempt").Scan(&n); err != nil || n != 0 {
		t.Fatal("fake CI attempt", n, err)
	}
	if err := db.QueryRow("SELECT count(*) FROM artifact_origin").Scan(&n); err != nil || n != 2 {
		t.Fatal("unexpected origins", n, err)
	}
}

func TestArtifactOriginsHTTP(t *testing.T) {
	router, s, r, _ := artifactTestAPI(t)
	req := artifact.Registration{ApplicationID: "shop", ActorID: "bot", RequestKey: "key", Source: artifact.Source{Kind: artifact.CI, ID: "attempt", Revision: "rev-1"}, Outputs: []artifact.Output{
		{Name: "server", Kind: artifact.Image, Location: artifact.Location{RepositoryID: "images", Path: "shop/server"}, Version: "old", SHA256: strings.Repeat("b", 64)},
	}}
	ci, err := r.Register(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	req.ActorID = "operator"
	req.Source = artifact.Source{Kind: artifact.External, ID: "batch"}
	req.Outputs[0].Version = "new"
	req.Outputs[0].Location.RepositoryID = "mirror"
	external, err := r.Register(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	id := ci.Results[0].ArtifactID
	get := func(app, id, query string, want int) ArtifactOriginsPage {
		t.Helper()
		request := httptest.NewRequest("GET", "/api/v2/apps/"+app+"/artifacts/"+id+"/origins"+query, nil)
		request.Header.Set("Authorization", "Bearer test")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, request)
		if w.Code != want {
			t.Fatalf("got %d want %d: %s", w.Code, want, w.Body)
		}
		var page ArtifactOriginsPage
		if want == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
		}
		return page
	}
	get("shop", id, "", 403)
	s.permission = "artifact.view"
	get("other", id, "", 403)
	get("shop", "unknown", "", 404)
	get("shop", id, "?limit=101", 400)
	first := get("shop", id, "?limit=1", 200)
	if len(first.Items) != 1 || first.Next == "" {
		t.Fatal(first)
	}
	last := get("shop", id, "?limit=1&after="+first.Next, 200)
	if len(last.Items) != 1 || last.Next != "" {
		t.Fatal(last)
	}
	byID := map[string]ArtifactOriginResponse{first.Items[0].ID: first.Items[0], last.Items[0].ID: last.Items[0]}
	a, b := byID[ci.Results[0].OriginID], byID[external.Results[0].OriginID]
	if a.Source.AttemptID != "attempt" || a.Source.Revision != "rev-1" || a.Output.Version != "old" || a.Output.RepositoryID != "images" || b.Source.BatchID != "batch" || b.ActorID != "operator" || b.Output.RepositoryID != "mirror" || b.Output.Version != "new" {
		t.Fatalf("lost source snapshots: %+v", byID)
	}
}

func TestArtifactCatalog(t *testing.T) {
	router, s, r, _ := artifactTestAPI(t)
	req := artifact.Registration{ApplicationID: "shop", ActorID: "bot", RequestKey: "req", Source: artifact.Source{Kind: artifact.External, ID: "batch"},
		Outputs: []artifact.Output{{Name: "server", Kind: artifact.Image, Location: artifact.Location{RepositoryID: "images", Path: "shop/server"}, Version: "stable"}}}
	if _, err := r.Register(t.Context(), req); err != nil {
		t.Fatal(err)
	}
	get := func(path string, code int) string {
		t.Helper()
		request := httptest.NewRequest("GET", path, nil)
		request.Header.Set("Authorization", "Bearer test")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, request)
		if w.Code != code {
			t.Fatal(w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	const path = "/api/v2/apps/shop/artifacts"
	get(path, 403)
	s.permission = "artifact.view"
	if !strings.Contains(get("/api/v2/artifact-apps", 200), "shop") {
		t.Fatal("missing app")
	}
	for _, q := range []string{"?type=file", "?version=other", "?source=ci"} {
		if got := get(path+q, 200); got != `{"items":[]}` {
			t.Fatal(got)
		}
	}
	get(path+"?limit=0", 400)
	get(path+"?source=unknown", 400)
	got := get(path+"?type=image&source=external&version=stable", 200)
	if !strings.Contains(got, "missing_digest") || strings.Contains(got, "sha256:") {
		t.Fatal(got)
	}
}
