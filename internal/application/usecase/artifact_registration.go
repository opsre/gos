package usecase

import (
	"context"
	"errors"
	"strings"

	"gos/internal/domain/application"
	"gos/internal/domain/artifact"
	"gos/internal/domain/user"
)

var ErrArtifactForbidden = errors.New("artifact operation denied")

type ArtifactPermissions interface {
	HasPermission(context.Context, user.User, string, string, string) (bool, error)
}
type ArtifactApplications interface {
	GetByID(context.Context, string) (application.Application, error)
}
type ArtifactAttempts interface {
	AllowsArtifactAttempt(context.Context, string, string, artifact.Source) (bool, error)
}

type ArtifactManager struct {
	registry    artifact.Registry
	apps        ArtifactApplications
	permissions ArtifactPermissions
	attempts    ArtifactAttempts
	bindings    []artifact.Binding
}

func NewArtifactManager(registry artifact.Registry, apps ArtifactApplications, permissions ArtifactPermissions, attempts ArtifactAttempts, bindings []artifact.Binding) *ArtifactManager {
	return &ArtifactManager{registry: registry, apps: apps, permissions: permissions, attempts: attempts, bindings: bindings}
}

func (m *ArtifactManager) authorize(ctx context.Context, actor user.User, appID, action string) error {
	if actor.ID == "" || actor.Status != user.StatusActive || appID == "" || m.permissions == nil || m.apps == nil {
		return ErrArtifactForbidden
	}
	allowed, err := m.permissions.HasPermission(ctx, actor, action, "application", appID)
	if err != nil {
		return err
	}
	if !allowed {
		return ErrArtifactForbidden
	}
	app, err := m.apps.GetByID(ctx, appID)
	if errors.Is(err, application.ErrNotFound) {
		return artifact.ErrNotFound
	}
	if err != nil {
		return err
	}
	if app.ID != appID || app.Status != application.StatusActive {
		return ErrArtifactForbidden
	}
	return nil
}

func (m *ArtifactManager) Register(ctx context.Context, actor user.User, req artifact.Registration) (artifact.Receipt, error) {
	req.ActorID = actor.ID
	req, err := req.Normalize()
	if err != nil {
		return artifact.Receipt{}, err
	}
	action := "artifact.register"
	if req.Source.Kind == artifact.External {
		action = "artifact.import"
	}
	if err := m.authorize(ctx, actor, req.ApplicationID, action); err != nil {
		return artifact.Receipt{}, err
	}
	if req.Source.Kind == artifact.CI {
		if m.attempts == nil {
			return artifact.Receipt{}, ErrArtifactForbidden
		}
		allowed, err := m.attempts.AllowsArtifactAttempt(ctx, req.ApplicationID, actor.ID, req.Source)
		if err != nil {
			return artifact.Receipt{}, err
		}
		if !allowed {
			return artifact.Receipt{}, ErrArtifactForbidden
		}
	}
	for _, o := range req.Outputs {
		if !m.hasBinding(req.ApplicationID, o) {
			return artifact.Receipt{}, ErrArtifactForbidden
		}
	}
	return m.registry.Register(ctx, req)
}

func (m *ArtifactManager) hasBinding(app string, o artifact.Output) bool {
	for _, b := range m.bindings {
		if b.ApplicationID == app && b.RepositoryID == o.Location.RepositoryID && b.Kind == o.Kind &&
			(b.Prefix == "" || strings.HasPrefix(o.Location.Path, b.Prefix+"/")) {
			return true
		}
	}
	return false
}

// BuildOutputs resolves only explicitly named outputs. It does not certify
// deployment eligibility. An empty list represents a check-only capability.
func (m *ArtifactManager) BuildOutputs(ctx context.Context, actor user.User, appID, attempt string, names []string) (map[string]artifact.Origin, error) {
	if err := m.authorize(ctx, actor, appID, "artifact.view"); err != nil {
		return nil, err
	}
	if attempt == "" || len(names) > 100 {
		return nil, artifact.ErrInvalid
	}
	out := make(map[string]artifact.Origin, len(names))
	for _, name := range names {
		if _, exists := out[name]; exists || name == "" {
			return nil, artifact.ErrInvalid
		}
		o, err := m.registry.FindOutput(ctx, artifact.OriginKey{ApplicationID: appID, SourceKind: artifact.CI, SourceID: attempt, Name: name})
		if errors.Is(err, artifact.ErrNotFound) {
			return nil, artifact.ErrMissingOutput
		}
		if err != nil {
			return nil, err
		}
		if o.ArtifactID == "" {
			return nil, artifact.ErrMissingOutput
		}
		out[name] = o
	}
	return out, nil
}

func (m *ArtifactManager) Origins(ctx context.Context, actor user.User, appID, id, after string, limit int) ([]artifact.Origin, string, error) {
	if err := m.authorize(ctx, actor, appID, "artifact.view"); err != nil {
		return nil, "", err
	}
	if id == "" || len(id) > 64 || len(after) > 64 || limit < 1 || limit > 100 {
		return nil, "", artifact.ErrInvalid
	}
	items, err := m.registry.ListOrigins(ctx, appID, id, after, limit+1)
	if err != nil {
		return nil, "", err
	}
	if len(items) == 0 && after == "" {
		return nil, "", artifact.ErrNotFound
	}
	if len(items) > limit {
		return items[:limit], items[limit-1].ID, nil
	}
	return items, "", nil
}

func (m *ArtifactManager) Disable(ctx context.Context, actor user.User, appID, id string) error {
	if err := m.authorize(ctx, actor, appID, "artifact.disable"); err != nil {
		return err
	}
	return m.registry.Disable(ctx, appID, id, actor.ID)
}

func (m *ArtifactManager) CatalogApps(ctx context.Context, actor user.User) (map[string]string, error) {
	apps := map[string]string{}
	seen := map[string]bool{}
	for _, binding := range m.bindings {
		id := binding.ApplicationID
		if seen[id] {
			continue
		}
		seen[id] = true
		err := m.authorize(ctx, actor, id, "artifact.view")
		if errors.Is(err, ErrArtifactForbidden) || errors.Is(err, artifact.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		app, err := m.apps.GetByID(ctx, id)
		if err != nil {
			return nil, err
		}
		apps[id] = app.Name
	}
	return apps, nil
}

func (m *ArtifactManager) Catalog(ctx context.Context, actor user.User, app string, f artifact.Filter) ([]artifact.Origin, string, error) {
	if err := m.authorize(ctx, actor, app, "artifact.view"); err != nil {
		return nil, "", err
	}
	if (f.Kind != "" && f.Kind != artifact.Image && f.Kind != artifact.File) || (f.Source != "" && f.Source != artifact.External && f.Source != artifact.CI) || len(f.Version) > 128 || len(f.After) > 64 || f.Limit < 1 || f.Limit > 100 {
		return nil, "", artifact.ErrInvalid
	}
	items, err := m.registry.ListDeclarations(ctx, app, f)
	if err != nil {
		return nil, "", err
	}
	if len(items) > f.Limit {
		return items[:f.Limit], items[f.Limit-1].ID, nil
	}
	return items, "", nil
}
