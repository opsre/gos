package execution

import (
	"context"
	"gos/internal/domain/agent"
	e "gos/internal/domain/execution"
	"testing"
)

type fakeTask struct {
	Task
	calls   int
	offline bool
}

func (f *fakeTask) Accept(_ context.Context, r e.Request) error {
	f.calls++
	f.Task = Task{r.Reference(r.Attempt, ""), agent.TaskStatusQueued}
	return e.ErrUnavailable
}
func (f *fakeTask) Inspect(context.Context, e.Reference) (Task, error) {
	if f.offline {
		return Task{}, e.ErrUnavailable
	}
	return f.Task, nil
}
func TestAgent(t *testing.T) {
	ctx := t.Context()
	f := &fakeTask{offline: true}
	a := Agent{Port: f}
	res := a.Submit(ctx, request("agent"))
	if res.Outcome != e.Unknown {
		t.Fatal(res)
	}
	if o, err := a.Observe(ctx, res.Ref); err == nil || o.State != e.Uncertain {
		t.Fatal(o, err)
	}
	f.offline = false
	for _, tc := range []struct {
		raw   agent.TaskStatus
		state e.State
	}{{agent.TaskStatusQueued, e.Queued}, {agent.TaskStatusClaimed, e.Running}, {"new_status", e.Uncertain}, {agent.TaskStatusSuccess, e.Succeeded}} {
		f.Status = tc.raw
		if o, err := a.Reconcile(ctx, res.Ref); err != nil || o.State != tc.state || o.Native != string(tc.raw) || f.calls != 1 {
			t.Fatal(o, err)
		}
	}
	f.Reference.Attempt = "other"
	if _, err := a.Observe(ctx, res.Ref); err != e.ErrReference {
		t.Fatal(err)
	}
}
