package capability

import (
	"gos/internal/domain/artifact"
	d "gos/internal/domain/delivery"
	"strings"
	"testing"
)

func TestMapping(t *testing.T) {
	s := Schema{Fields: []Field{{Key: "branch", Type: Text}}, Artifacts: []d.Input{{Name: "image", Kind: artifact.Image}}}
	p := d.Pin{Input: "image", Output: "image", Kind: artifact.Image, OriginID: "o", ArtifactID: "a", LocationID: "l", Location: artifact.Location{RepositoryID: "r", Path: "app"}, SHA256: strings.Repeat("a", 64)}
	m := []Mapping{{"branch", "GIT_REF"}, {"image", "IMAGE"}}
	a, err := s.Map(m, map[string]string{"branch": "main"}, []d.Pin{p})
	if err != nil || a.Artifacts["IMAGE"] != p || a.Values["GIT_REF"] != "main" {
		t.Fatal(a, err)
	}
	if _, err := s.Map(m, map[string]string{"branch": "main", "image": "latest"}, nil); err == nil {
		t.Fatal("scalar image")
	}
	for _, bad := range [][]Mapping{nil, {m[0], m[0]}, {{"branch", "IMAGE"}, m[1]}, {{"other", "BRANCH"}, m[1]}} {
		if s.ValidateMapping(bad) == nil {
			t.Fatal(bad)
		}
	}
}
