package capability

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	d "gos/internal/domain/delivery"
)

type Binding struct {
	Target         d.Target
	Definition     Definition
	Implementation Implementation
	Instance       Instance
	Mapping        []Mapping
}

func (b Binding) Validate() error {
	impl, in := b.Implementation, b.Instance
	if !b.Target.Valid() || b.Definition.Validate() != nil || impl.Contract != b.Definition.Ref || !impl.Ref.Valid() ||
		!in.Ref.Valid() || !key.MatchString(in.Adapter) || in.Adapter != impl.Adapter || !d.ValidID(in.CredentialRef) || !d.ValidID(impl.Operation) {
		return ErrInvalid
	}
	return b.Definition.Inputs.ValidateMapping(b.Mapping)
}

// Revision also covers the concrete instance and mapping. P2 includes this
// value in the approval fingerprint so a rebind cannot inherit approval.
func (b Binding) Revision() string {
	data, err := json.Marshal(struct {
		Binding    Binding
		Credential string
	}{b, b.Instance.CredentialRef})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(data)
	return "binding-" + hex.EncodeToString(sum[:])
}

func (b Binding) Clone() Binding {
	b.Definition = b.Definition.clone()
	b.Mapping = slices.Clone(b.Mapping)
	return b
}

type slot struct {
	Target     d.Target
	Capability Ref
}

func (c *Catalog) Bind(target d.Target, impl Implementation, in Instance, mapping []Mapping) (Binding, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	def, ok := c.definitions[impl.Contract]
	if !ok || c.retired[impl.Contract] {
		return Binding{}, ErrUnavailable
	}
	b := Binding{Target: target, Definition: def, Implementation: impl, Instance: in, Mapping: mapping}
	if err := b.Validate(); err != nil {
		return Binding{}, err
	}
	if c.bindings == nil {
		c.bindings = map[slot]Binding{}
		c.instances = map[Ref]Instance{}
		c.implementations = map[Ref]Implementation{}
	}
	if prior, ok := c.instances[in.Ref]; ok && prior != in {
		return Binding{}, ErrConflict
	}
	if prior, ok := c.implementations[impl.Ref]; ok && prior != impl {
		return Binding{}, ErrConflict
	}
	c.instances[in.Ref] = in
	c.implementations[impl.Ref] = impl
	c.bindings[slot{target, def.Ref}] = b.Clone()
	return b.Clone(), nil
}

func (c *Catalog) Resolve(target d.Target, ref Ref) (Binding, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	b, ok := c.bindings[slot{target, ref}]
	if !ok || c.retired[ref] {
		return Binding{}, ErrUnavailable
	}
	return b.Clone(), nil
}
