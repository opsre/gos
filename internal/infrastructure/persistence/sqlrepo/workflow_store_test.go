package sqlrepo

import (
	"database/sql"
	"testing"

	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
	w "gos/internal/domain/workflow"
)

func workflowDB(t *testing.T, driver, dsn string) *WorkflowStore {
	t.Helper()
	db, err := sql.Open(driver, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s := NewWorkflowStore(db, driver)
	if err = s.InitSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	return s
}

func testWorkflow(t *testing.T, version string) w.Version {
	t.Helper()
	ref := c.Ref{Key: "build", Version: "v1"}
	target := d.Target{App: "demo", Environment: "test", Resource: "api"}
	def := w.Definition{App: target.App, Ref: c.Ref{Key: "flow", Version: version}, Nodes: []w.Node{{ID: "one", Target: target, Capability: ref}}}
	b := c.Binding{Target: target, Definition: c.Definition{Ref: ref, Title: "build", Category: c.Build}, Implementation: c.Implementation{Ref: ref, Contract: ref, Operation: "build", Adapter: "fake"}, Instance: c.Instance{Ref: ref, Adapter: "fake", CredentialRef: "vault-ref"}}
	v, err := w.Freeze(def, map[string]c.Binding{"one": b})
	if err != nil {
		t.Fatal(err)
	}
	def.Nodes[0].ID = "edited"
	got, err := v.Definition()
	if err != nil || got.Nodes[0].ID != "one" {
		t.Fatal("draft changed published version")
	}
	return v
}

func TestWorkflowPublish(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			s := workflowDB(t, driver, artifactTestDSN(t, driver))
			for i, version := range []string{"v1", "v2", "v1"} {
				err := s.Publish(t.Context(), testWorkflow(t, version))
				if i == 2 && err != w.ErrConflict || i < 2 && err != nil {
					t.Fatal(version, err)
				}
			}
		})
	}
}
