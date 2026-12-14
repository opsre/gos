package delivery

import (
	"context"
	"errors"
	"testing"

	"gos/internal/domain/artifact"
	"gos/internal/domain/user"
)

type outputs map[string]artifact.Origin

func (o outputs) BuildOutputs(context.Context, user.User, string, string, []string) (map[string]artifact.Origin, error) {
	return o, nil
}

func TestResolveBuild(t *testing.T) {
	ok := BuildResult{"shop", "a1", "commit", true}
	resolve := func(m outputs, r BuildResult, names ...string) (map[string]artifact.Origin, error) {
		return ResolveBuild(t.Context(), m, user.User{}, "shop", "a1", "commit", names, r)
	}
	if got, err := resolve(outputs{}, ok); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	m := outputs{}
	for _, n := range []string{"jar", "image"} {
		m[n] = artifact.Origin{ID: n, ArtifactID: "art-" + n, LocationID: "loc-" + n, ApplicationID: "shop", Source: artifact.Source{Kind: artifact.CI, ID: "a1", Revision: "commit"}, Output: artifact.Output{Name: n}}
	}
	if got, err := resolve(m, ok, "image", "jar"); err != nil || got["jar"].ID != "jar" {
		t.Fatal(got, err)
	}
	for _, bad := range []BuildResult{{"other", "a1", "commit", true}, {"shop", "a2", "commit", true}, {"shop", "a1", "other", true}, {"shop", "a1", "commit", false}} {
		if _, err := resolve(m, bad, "image", "jar"); !errors.Is(err, ErrBuild) {
			t.Fatal(err)
		}
	}
	if _, err := resolve(m, ok, "image", "image"); !errors.Is(err, artifact.ErrInvalid) {
		t.Fatal(err)
	}
	if _, err := resolve(m, ok, "image", "zip"); !errors.Is(err, artifact.ErrMissingOutput) {
		t.Fatal(err)
	}
	o := m["jar"]
	o.Source.Kind = artifact.External
	m["jar"] = o
	if got, err := resolve(m, ok, "image", "jar"); !errors.Is(err, artifact.ErrMissingOutput) || got != nil {
		t.Fatal(got, err)
	}
}
