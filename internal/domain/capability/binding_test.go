package capability

import (
	d "gos/internal/domain/delivery"
	"testing"
)

func TestRebind(t *testing.T) {
	var c Catalog
	def := sample()
	def.Inputs.Fields = []Field{{Key: "ref", Type: Text}}
	if err := c.Publish(def); err != nil {
		t.Fatal(err)
	}
	target := d.Target{App: "store", Environment: "stage", Resource: "api"}
	impl := Implementation{Ref: Ref{"native", "v1"}, Contract: def.Ref, Adapter: "job", Operation: "compile"}
	inst := Instance{Ref: Ref{"build", "v1"}, Adapter: "job", CredentialRef: "secret-ref"}
	m := []Mapping{{"ref", "BRANCH"}}
	original, err := c.Bind(target, impl, inst, m)
	if err != nil {
		t.Fatal(err)
	}
	m[0].Native = "REF"
	selected, _ := c.Resolve(target, def.Ref)
	if selected.Revision() != original.Revision() {
		t.Fatal("alias")
	}
	impl.Adapter = "other"
	if _, err := c.Bind(target, impl, inst, m); err == nil {
		t.Fatal("mismatch")
	}
	impl.Ref.Version = "v2"
	inst.Adapter = "other"
	inst.Ref.Version = "v2"
	if _, err := c.Bind(target, impl, inst, m); err != nil {
		t.Fatal(err)
	}
	next, err := c.Resolve(target, def.Ref)
	if err != nil || next.Revision() == original.Revision() || original.Mapping[0].Native != "BRANCH" {
		t.Fatal("not pinned")
	}
	inst.CredentialRef = "other-ref"
	if _, err := c.Bind(target, impl, inst, m); err != ErrConflict {
		t.Fatal("changed instance in place")
	}
}
