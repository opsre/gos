package execution

import (
	c "gos/internal/domain/capability"
	e "gos/internal/domain/execution"
	"testing"
)

type fake struct{ e.Executor }

func TestRegistry(t *testing.T) {
	var r Registry
	inst := c.Instance{Ref: c.Ref{Key: "one", Version: "v1"}, Adapter: "test", CredentialRef: "ref"}
	if r.Register(inst, "other", fake{}) != e.ErrUnavailable || r.Register(inst, "test", fake{}) != nil || r.Register(inst, "test", fake{}) != e.ErrConflict {
		t.Fatal("registration")
	}
	if _, err := r.Resolve(inst); err != nil {
		t.Fatal(err)
	}
	if r.Disable(inst.Ref) != nil {
		t.Fatal("disable")
	}
	if _, err := r.Resolve(inst); err != e.ErrUnavailable {
		t.Fatal("disabled")
	}
}
