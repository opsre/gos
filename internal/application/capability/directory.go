package capability

import (
	"context"
	"maps"
	"slices"
	"strings"

	"gos/internal/domain/artifact"
	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
	e "gos/internal/domain/execution"
	"gos/internal/domain/user"
)

type Entry struct {
	Contract c.Definition
	Bindings []BindingView
	Adapters []AdapterView
}
type AdapterView struct {
	Name     string
	Features e.Features
}
type BindingView struct {
	Target         d.Target
	Implementation string
	Instance       string
	Adapter        string
	Features       e.Features
}

// ConfiguredBinding is a read-only declaration, not connection material.
// It cannot create clients or enable dispatch.
type ConfiguredBinding struct {
	Target         d.Target
	Implementation c.Implementation
	Instance       c.Ref
	CredentialRef  string `json:"credential_ref"`
	Mapping        []c.Mapping
}

type Directory struct {
	catalog  c.Catalog
	bindings []c.Binding
	adapters map[string]Adapter
}

type Adapter struct {
	Features  e.Features
	Contracts []string
}

// Builtins are catalog contracts, not preconfigured native jobs.
func Builtins() []c.Definition {
	return []c.Definition{
		{Ref: c.Ref{Key: "build.app", Version: "v1"}, Category: c.Build, Title: "构建应用", Inputs: c.Schema{Fields: []c.Field{{Key: "revision", Type: c.Text}}}, Outputs: c.Schema{Artifacts: []d.Input{{Name: "server-jar", Kind: artifact.File, Format: "jar", Optional: true}, {Name: "server-image", Kind: artifact.Image, Optional: true}}}},
		{Ref: c.Ref{Key: "deploy.image", Version: "v1"}, Category: c.Deploy, Title: "部署镜像", Inputs: c.Schema{Artifacts: []d.Input{{Name: "image", Kind: artifact.Image}}}},
		{Ref: c.Ref{Key: "deploy.jar", Version: "v1"}, Category: c.Deploy, Title: "部署 JAR", Inputs: c.Schema{Artifacts: []d.Input{{Name: "package", Kind: artifact.File, Format: "jar"}}}},
		{Ref: c.Ref{Key: "review", Version: "v1"}, Category: c.Approval, Title: "发布审批", Inputs: c.Schema{Fields: []c.Field{{Key: "fingerprint", Type: c.Text}}}, Outputs: c.Schema{Fields: []c.Field{{Key: "decision", Type: c.Choice, Choices: []string{"approved", "rejected", "revoked"}}}}},
		{Ref: c.Ref{Key: "notify", Version: "v1"}, Category: c.Notification, Title: "发送通知", Inputs: c.Schema{Fields: []c.Field{{Key: "event", Type: c.Text}, {Key: "channel", Type: c.Text}}}},
	}
}
func NewDirectory(config []ConfiguredBinding, adapters map[string]Adapter) (*Directory, error) {
	dir := &Directory{adapters: maps.Clone(adapters)}
	for id, a := range dir.adapters {
		a.Contracts = slices.Clone(a.Contracts)
		dir.adapters[id] = a
	}
	for _, def := range Builtins() {
		if err := dir.catalog.Publish(def); err != nil {
			return nil, err
		}
	}
	for _, cfg := range config {
		impl := cfg.Implementation
		if !slices.Contains(dir.adapters[impl.Adapter].Contracts, impl.Contract.String()) || strings.Contains(cfg.Target.App, ":") || strings.Contains(cfg.Target.Environment, ":") {
			return nil, c.ErrInvalid
		}
		if _, err := dir.catalog.Resolve(cfg.Target, impl.Contract); err == nil {
			return nil, c.ErrConflict
		}
		in := c.Instance{Ref: cfg.Instance, Adapter: impl.Adapter, CredentialRef: cfg.CredentialRef}
		b, err := dir.catalog.Bind(cfg.Target, impl, in, cfg.Mapping)
		if err != nil {
			return nil, err
		}
		dir.bindings = append(dir.bindings, b)
	}
	return dir, nil
}

type ViewPermissions interface {
	HasPermission(context.Context, user.User, string, string, string) (bool, error)
}

func (dir *Directory) List(ctx context.Context, u user.User, p ViewPermissions) ([]Entry, error) {
	if dir == nil || p == nil || u.Status != user.StatusActive || u.ID == "" {
		return nil, c.ErrDenied
	}
	allowed, err := p.HasPermission(ctx, u, string(View), "global", "")
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, c.ErrDenied
	}
	items := []Entry{}
	for _, def := range dir.catalog.List("") {
		item := Entry{Contract: def, Bindings: []BindingView{}, Adapters: []AdapterView{}}
		for _, k := range slices.Sorted(maps.Keys(dir.adapters)) {
			if slices.Contains(dir.adapters[k].Contracts, def.Ref.String()) {
				item.Adapters = append(item.Adapters, AdapterView{k, dir.adapters[k].Features})
			}
		}
		for _, b := range dir.bindings {
			if b.Definition.Ref != def.Ref {
				continue
			}
			t := b.Target
			ok, err := p.HasPermission(ctx, u, "release.view", "application_env", t.App+"::"+t.Environment)
			if err != nil {
				return nil, err
			}
			if ok {
				item.Bindings = append(item.Bindings, BindingView{t, b.Implementation.Ref.String(), b.Instance.Ref.String(), b.Instance.Adapter, dir.adapters[b.Instance.Adapter].Features})
			}
		}
		items = append(items, item)
	}
	return items, nil
}
