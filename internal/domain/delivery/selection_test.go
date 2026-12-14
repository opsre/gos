package delivery

import (
	"gos/internal/domain/artifact"
	"testing"
)

func TestMapInputs(t *testing.T) {
	spec := []Input{{Name: "server", Kind: artifact.Image}, {Name: "plugin", Kind: artifact.File, Format: "jar", Optional: true}}
	byName := Selection{Input: "server", Output: "image"}
	explicit := Selection{Input: "server", OriginID: "o"}
	outputs := []string{"jar", "image"}
	plan, err := MapInputs(spec, []Selection{byName}, outputs)
	if err != nil {
		t.Fatal(err)
	}
	selected, err := SelectOrigins(plan, map[string]artifact.Origin{"image": imageOrigin()})
	if err != nil || selected[0] != explicit || plan[0] != byName {
		t.Fatal(selected, err)
	}
	if _, err := MapInputs(spec, selected, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := SelectOrigins(plan, nil); err == nil {
		t.Fatal("silent missing output")
	}
	for _, bad := range [][]Selection{nil, {byName, byName}, {explicit}, {{Input: "server", Output: "latest"}}, {{Input: "server", Output: "image", OriginID: "o"}}, {byName, {Input: "other", Output: "jar"}}} {
		if _, err := MapInputs(spec, bad, outputs); err == nil {
			t.Fatal(bad)
		}
	}
	if _, err := MapInputs(spec, []Selection{byName}, nil); err == nil {
		t.Fatal("no build")
	}
}
