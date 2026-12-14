package execution

import (
	"context"
	e "gos/internal/domain/execution"
	"strings"
	"testing"
)

type gitFake struct {
	change            Change
	base              string
	denied, ambiguous bool
	writes            int
}

func (f *gitFake) ApprovedChange(context.Context, e.Request) (Change, error) {
	if f.denied {
		return Change{}, e.ErrUnavailable
	}
	return f.change, nil
}
func (f *gitFake) Head(context.Context, string) (string, error) { return f.base, nil }
func (f *gitFake) Commit(_ context.Context, _, _ string, c Change) (string, error) {
	f.writes++
	if f.ambiguous || f.change != c {
		return "", e.ErrUnavailable
	}
	return strings.Repeat("c", 40), nil
}

func TestGitOps(t *testing.T) {
	for _, tc := range []struct {
		scenario      string
		outcome       e.Outcome
		writes, syncs int
	}{
		{"denied", e.Rejected, 0, 0}, {"drift", e.Rejected, 0, 0}, {"push-unknown", e.Unknown, 1, 0}, {"sync-unknown", e.Unknown, 1, 1}, {"auto", e.Accepted, 1, 0}, {"manual", e.Accepted, 1, 1},
	} {
		f := &gitFake{base: strings.Repeat("a", 40)}
		f.change = Change{Base: f.base, Tree: strings.Repeat("b", 40), AutoSync: tc.scenario == "auto" || tc.scenario == "denied"}
		api := &argoFake{}
		switch tc.scenario {
		case "denied":
			f.denied = true
		case "drift":
			f.base = "other"
		case "push-unknown":
			f.ambiguous = true
		case "sync-unknown":
			api.err = e.ErrUnavailable
		}
		g := &GitOps{Policy: f, Repo: f, Argo: &Argo{API: api, Applications: map[string]string{"op": "store"}}}
		r := request("gitops")
		result := g.Submit(t.Context(), r).Normalize(r)
		if result.Outcome != tc.outcome || f.writes != tc.writes || api.syncs != tc.syncs {
			t.Fatal(tc, result)
		}
		if tc.syncs > 0 && api.status.OperationRevision != result.Ref.Revision {
			t.Fatal("not pinned")
		}
		if result.Ref.ID != "" {
			g.Reconcile(t.Context(), result.Ref)
		}
		if f.writes != tc.writes || api.syncs != tc.syncs {
			t.Fatal("reposted")
		}
	}
}
