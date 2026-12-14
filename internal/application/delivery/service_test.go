package delivery

import (
	"context"
	"database/sql"
	"sync/atomic"
	"testing"
	"time"

	"gos/internal/application/usecase"
	"gos/internal/domain/application"
	"gos/internal/domain/artifact"
	d "gos/internal/domain/delivery"
	"gos/internal/domain/user"
	"gos/internal/infrastructure/persistence/sqlrepo"
)

type simulation struct {
	*fixture
	Service                                      Service
	db                                           *sql.DB
	repo                                         *sqlrepo.ArtifactRegistry
	catalog                                      *usecase.ArtifactManager
	builds, deploys                              atomic.Int32
	failBuild, loseBuild, loseDeploy, failDeploy bool
	produced                                     []artifact.Output
}

func (sim *simulation) HasPermission(_ context.Context, _ user.User, _ string, scope, app string) (bool, error) {
	return scope == "application" && app == "shop", nil
}
func (sim *simulation) GetByID(context.Context, string) (application.Application, error) {
	return application.Application{ID: "shop", Status: application.StatusActive}, nil
}
func (sim *simulation) VerifySource(context.Context, artifact.Origin, artifact.Check) (string, time.Time, error) {
	return "proof", time.Now().Add(time.Hour), nil
}
func (sim *simulation) Build(ctx context.Context, b BuildRequest) (BuildResult, error) {
	sim.builds.Add(1)
	if sim.loseBuild {
		return BuildResult{}, ErrUnknown
	}
	result := BuildResult{b.App, b.Attempt, b.Revision, !sim.failBuild}
	if sim.failBuild || len(sim.produced) == 0 {
		return result, nil
	}
	src := artifact.Source{Kind: artifact.CI, ID: b.Attempt, Revision: b.Revision}
	bot := user.User{ID: "bot", Status: user.StatusActive}
	if err := sim.repo.BindArtifactAttempt(ctx, b.App, bot.ID, src); err != nil {
		return BuildResult{}, err
	}
	return result, sim.register(ctx, bot, src, sim.produced)
}
func (sim *simulation) register(ctx context.Context, bot user.User, src artifact.Source, outputs []artifact.Output) error {
	req := artifact.Registration{ApplicationID: "shop", RequestKey: src.ID, Source: src, Outputs: outputs}
	receipt, err := sim.catalog.Register(ctx, bot, req)
	if err != nil {
		return err
	}
	for _, r := range receipt.Results {
		check, err := sim.catalog.VerifyOrigin(ctx, reviewer, "shop", r.OriginID, sim, sim)
		if err != nil {
			return err
		}
		if check.State != artifact.Verified {
			return ErrDenied
		}
	}
	return nil
}
func (sim *simulation) Deploy(context.Context, string, d.Snapshot) (d.State, error) {
	sim.deploys.Add(1)
	if sim.loseDeploy {
		return "", ErrUnknown
	}
	if sim.failDeploy {
		return d.Failed, nil
	}
	return d.Succeeded, nil
}

func setup(t *testing.T) *simulation {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	repo := sqlrepo.NewArtifactRegistry(db, "sqlite")
	if err := repo.InitSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	store := sqlrepo.NewDeliveryStore(db, "sqlite")
	if err := store.InitSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	sim := &simulation{fixture: newFixture(), db: db, repo: repo}
	sim.catalog = usecase.NewArtifactManager(repo, sim, sim, repo, []artifact.Binding{{ApplicationID: "shop", Kind: artifact.Image, RepositoryID: "images"}, {ApplicationID: "shop", Kind: artifact.File, RepositoryID: "files"}})
	sim.Service = Service{Store: store, Gate: Gate{Access: sim, Catalog: sim.catalog, Reader: sim}, Builder: sim, Executor: sim}
	sim.produced = []artifact.Output{sim.origins["o"].Output}
	return sim
}
func (sim *simulation) full() d.Request {
	return d.Request{Mode: d.Full, Key: "key", Target: sim.target, Revision: "abc", Config: "stage-1", Outputs: []string{"image"}, Selections: []d.Selection{{Input: "server", Output: "image"}}}
}
