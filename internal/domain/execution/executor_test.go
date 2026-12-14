package execution

import "testing"

func TestSubmission(t *testing.T) {
	r := Request{Attempt: "try1"}
	ref := r.Reference("queue-7", "")
	if (Submission{Accepted, ref}).Normalize(r).Outcome != Accepted {
		t.Fatal("accepted")
	}
	for _, bad := range []Submission{{}, {Outcome: Accepted}, {Rejected, ref}, {Accepted, Reference{Attempt: "other", ID: "x"}}} {
		if bad.Normalize(r).Outcome != Unknown {
			t.Fatal(bad)
		}
	}
}
