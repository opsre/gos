package workflow

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"

	c "gos/internal/domain/capability"
)

// Version owns its bytes. Accessors never expose a mutable alias.
type Version struct {
	data string
	hash string
}

type snapshot struct {
	Format   int
	Workflow Definition
	Bindings map[string]c.Binding
	// Instance intentionally omits this reference in public JSON. This sidecar
	// is only for trusted storage and contains IDs, never credential material.
	Credentials map[string]string
}

func Freeze(def Definition, bindings map[string]c.Binding) (Version, error) {
	g, err := def.dependencies(bindings)
	if err != nil {
		return Version{}, err
	}
	if _, err = g.order(); err != nil {
		return Version{}, err
	}
	s := snapshot{1, def, bindings, map[string]string{}}
	for id, b := range bindings {
		s.Credentials[id] = b.Instance.CredentialRef
	}
	data, err := json.Marshal(s)
	if err != nil || len(data) > 8<<20 {
		return Version{}, ErrInvalid
	}
	sum := sha256.Sum256(data)
	return Version{string(data), hex.EncodeToString(sum[:])}, nil
}

func (v Version) Hash() string    { return v.hash }
func (v Version) Storage() string { return v.data }

func (v Version) unpack() (snapshot, error) {
	var s snapshot
	if json.Unmarshal([]byte(v.data), &s) != nil || s.Format != 1 {
		return snapshot{}, ErrInvalid
	}
	for id, b := range s.Bindings {
		b.Instance.CredentialRef = s.Credentials[id]
		s.Bindings[id] = b
	}
	return s, nil
}

func (v Version) Definition() (Definition, error) {
	s, err := v.unpack()
	return s.Workflow, err
}
