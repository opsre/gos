// Package execution resolves platform-owned executor instances. It does not
// schedule work or create production connections.
package execution

import (
	"sync"

	c "gos/internal/domain/capability"
	e "gos/internal/domain/execution"
)

type entry struct {
	instance c.Instance
	executor e.Executor
	enabled  bool
}

type Registry struct {
	mu      sync.RWMutex
	entries map[c.Ref]entry
}

func (r *Registry) Register(in c.Instance, adapter string, executor e.Executor) error {
	if !in.Ref.Valid() || adapter == "" || adapter != in.Adapter || in.CredentialRef == "" || executor == nil {
		return e.ErrUnavailable
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.entries == nil {
		r.entries = map[c.Ref]entry{}
	}
	if _, ok := r.entries[in.Ref]; ok {
		return e.ErrConflict
	}
	r.entries[in.Ref] = entry{in, executor, true}
	return nil
}

func (r *Registry) Disable(ref c.Ref) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.entries[ref]
	if !ok {
		return e.ErrUnavailable
	}
	v.enabled = false
	r.entries[ref] = v
	return nil
}

func (r *Registry) Resolve(in c.Instance) (e.Executor, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	v, ok := r.entries[in.Ref]
	if !ok || !v.enabled || v.instance != in {
		return nil, e.ErrUnavailable
	}
	return v.executor, nil
}
