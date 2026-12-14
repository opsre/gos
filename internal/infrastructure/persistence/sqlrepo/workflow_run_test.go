package sqlrepo

import (
	e "gos/internal/domain/execution"
	w "gos/internal/domain/workflow"
	"testing"
)

func claimOne(p w.Plan, r *w.Run) error {
	_, err := p.Claim(r, "one")
	return err
}

func TestWorkflowTransaction(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			dsn := artifactTestDSN(t, driver)
			ctx := t.Context()
			first := workflowDB(t, driver, dsn)
			second := workflowDB(t, driver, dsn)
			v := testWorkflow(t, "v1")
			if err := first.Publish(ctx, v); err != nil {
				t.Fatal(err)
			}
			for _, id := range []string{"r1", "r2"} {
				if _, err := first.CreateRun(ctx, v, id, w.Start{App: "demo", ActorID: "actor", OrderID: id, RequestKey: id}); err != nil {
					t.Fatal(err)
				}
			}
			// Ensure both connections read the same revision before either writes.
			started := make(chan struct{}, 2)
			release := make(chan struct{})
			results := make(chan error, 2)
			for _, store := range []*WorkflowStore{first, second} {
				go func() {
					_, err := store.Update(ctx, "demo", "r1", 1, func(p w.Plan, r *w.Run) error {
						started <- struct{}{}
						<-release
						return claimOne(p, r)
					})
					results <- err
				}()
			}
			for range 2 {
				select {
				case <-started:
				case err := <-results:
					close(release)
					t.Fatal(err)
				}
			}
			close(release)
			a, b := <-results, <-results
			if !(a == nil && b == w.ErrConflict || a == w.ErrConflict && b == nil) {
				t.Fatal(a, b)
			}
			var ref e.Reference
			_, err := first.Update(ctx, "demo", "r1", 2, func(p w.Plan, r *w.Run) error {
				key := r.Nodes["one"].Current().ID
				ref = (e.Request{Attempt: key, Binding: p.Binding("one")}).Reference("job-1", "")
				return p.Submitted(r, "one", key, e.Submission{Outcome: e.Unknown, Ref: ref})
			})
			if err != nil {
				t.Fatal(err)
			}
			if err = first.db.Close(); err != nil {
				t.Fatal(err)
			}
			if err = second.db.Close(); err != nil {
				t.Fatal(err)
			}
			s := workflowDB(t, driver, dsn)
			_, r, err := s.LoadRun(ctx, "demo", "r1")
			if err != nil || r.Version != 3 || r.Start.RequestKey != "r1" || len(r.Nodes["one"].Attempts) != 1 || r.Nodes["one"].Current().Observation.Ref != ref || r.Nodes["one"].Phase != w.Review {
				t.Fatal("reopen", err)
			}
			if _, err = s.Update(ctx, "demo", "r2", 1, claimOne); err != w.ErrBlocked {
				t.Fatal("resource conflict", err)
			}
			_, r, err = s.LoadRun(ctx, "demo", "r2")
			if err != nil || r.Version != 1 || r.Nodes["one"].Current() != nil {
				t.Fatal("partial write", err)
			}
			if _, err = s.Update(ctx, "demo", "r1", 3, func(p w.Plan, r *w.Run) error {
				return p.Observe(r, "one", ref, e.Observation{Ref: ref, State: e.Succeeded}, w.Inputs{})
			}); err != nil {
				t.Fatal(err)
			}
			if _, err = s.Update(ctx, "demo", "r2", 1, claimOne); err != nil {
				t.Fatal(err)
			}
			if _, err = s.db.ExecContext(ctx, "UPDATE workflow_run SET record_json='{}' WHERE run_id='r2'"); err != nil {
				t.Fatal(err)
			}
			if _, _, err = s.LoadRun(ctx, "demo", "r2"); err != w.ErrInvalid {
				t.Fatal("corrupt run")
			}
		})
	}
}
