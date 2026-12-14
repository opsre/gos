package delivery

import (
	"strings"
	"testing"

	"gos/internal/domain/artifact"
)

func imageOrigin() artifact.Origin {
	return artifact.Origin{ApplicationID: "shop", ActorID: "bot", ID: "o", LocationID: "l", ArtifactID: "a", Source: artifact.Source{Kind: artifact.CI, ID: "attempt"}, Output: artifact.Output{Name: "image", Kind: artifact.Image, Platform: "linux/amd64", Version: "latest", SHA256: strings.Repeat("a", 64), Location: artifact.Location{RepositoryID: "repo", Path: "shop/server"}}}
}

func TestInputs(t *testing.T) {
	img := Input{Name: "server", Kind: artifact.Image, Platform: "linux/amd64"}
	jar := Input{Name: "jar", Kind: artifact.File, Format: "jar", Optional: true}
	if err := ValidateInputs([]Input{img, jar}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]Input{nil, {jar}, {img, img}, {{Name: "file", Kind: artifact.File}}, {{Name: "name", Kind: "unknown"}}, {{Name: "name", Kind: artifact.Image, Platform: "linux"}}} {
		if ValidateInputs(bad) == nil {
			t.Fatal(bad)
		}
	}
	o := imageOrigin()
	p, err := PinOrigin("shop", img, o)
	if err != nil || p.SHA256 != o.Output.SHA256 || p.LocationID != "l" || p.Source != o.Source {
		t.Fatal(p, err)
	}
	for _, change := range []func(*artifact.Origin){
		func(o *artifact.Origin) { o.ApplicationID = "other" },
		func(o *artifact.Origin) { o.Output.SHA256 = "" },
		func(o *artifact.Origin) { o.Output.SHA256 = "invalid" },
		func(o *artifact.Origin) { o.Output.Platform = "linux/arm64" },
		func(o *artifact.Origin) { o.Output.Kind = artifact.File },
		func(o *artifact.Origin) { o.LocationID = "" },
	} {
		bad := o
		change(&bad)
		if _, err := PinOrigin("shop", img, bad); err == nil {
			t.Fatal(bad)
		}
	}
}
