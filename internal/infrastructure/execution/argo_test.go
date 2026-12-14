package execution

import (
	"context"
	e "gos/internal/domain/execution"
	"strings"
	"testing"
)

type argoFake struct {
	status ArgoStatus
	syncs  int
	err    error
}

func (f *argoFake) Sync(_ context.Context, app, commit, attempt string) error {
	f.syncs++
	f.status = ArgoStatus{Application: app, Attempt: attempt, OperationRevision: commit}
	return f.err
}
func (f *argoFake) Status(context.Context, string) (ArgoStatus, error) { return f.status, f.err }
func TestArgo(t *testing.T) {
	f := &argoFake{}
	a := &Argo{API: f, Applications: map[string]string{"op": "store"}}
	ref := request("gitops").Reference("store", strings.Repeat("a", 40))
	if a.sync(t.Context(), ref).Outcome != e.Accepted {
		t.Fatal("sync")
	}
	f.status.ActualRevision = ref.Revision
	f.status.Sync = "Synced"
	f.status.Health = "Healthy"
	for _, tc := range []struct {
		phase string
		want  e.State
	}{{"Running", e.Running}, {"Failed", e.Failed}, {"", e.Uncertain}, {"Succeeded", e.Succeeded}} {
		f.status.Phase = tc.phase
		o, err := a.Observe(t.Context(), ref)
		if err != nil || o.State != tc.want || o.Health != "Healthy" || o.Sync != "Synced" {
			t.Fatal(o, err)
		}
	}
	for _, change := range []func(*ArgoStatus){func(s *ArgoStatus) { s.Attempt = "other" }, func(s *ArgoStatus) { s.ActualRevision = "other" }, func(s *ArgoStatus) { s.Sync = "" }, func(s *ArgoStatus) { s.OperationRevision = "" }} {
		before := f.status
		change(&f.status)
		o, err := a.Reconcile(t.Context(), ref)
		if err != nil || o.State != e.Uncertain || f.syncs != 1 {
			t.Fatal(o, err)
		}
		f.status = before
	}
}
