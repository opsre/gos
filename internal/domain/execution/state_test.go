package execution

import "testing"

func TestMerge(t *testing.T) {
	q := Reference{Attempt: "a", ID: "queue:1", BindingRevision: "b"}
	b := q
	b.ID = "build:1"
	run, err := Merge(Observation{Ref: q, State: Queued}, q, Observation{Ref: b, State: Running})
	if err != nil {
		t.Fatal(err)
	}
	unknown, err := Merge(run, b, Observation{Ref: b, State: "new", Native: "NEW"})
	if err != nil || unknown.State != Uncertain || unknown.Native != "NEW" {
		t.Fatal(unknown)
	}
	done, err := Merge(run, b, Observation{Ref: b, State: Failed, Native: "FAILURE"})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := Merge(done, b, Observation{Ref: b, State: Succeeded}); err != ErrConflict || got.State != Failed {
		t.Fatal(got, err)
	}
	if _, err := Merge(run, q, done); err != ErrReference {
		t.Fatal("stale")
	}
}
