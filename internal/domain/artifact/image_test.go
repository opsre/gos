package artifact

import (
	"errors"
	"strings"
	"testing"
)

func TestImagePin(t *testing.T) {
	d := ImageDeclaration{Name: "img", RepositoryID: "main", Path: "org/team__one/sample-app", Tag: "latest", Platform: "linux/arm64/v8", Digest: "sha256:" + strings.Repeat("F", 64)}
	o, err := d.Output()
	if err != nil {
		t.Fatal(err)
	}
	pin, err := o.ImagePin()
	if err != nil || pin.Reference != d.Path+"@sha256:"+strings.Repeat("f", 64) || pin.Platform != d.Platform || pin.RepositoryID != "main" {
		t.Fatalf("pin=%+v err=%v", pin, err)
	}
	d.Digest = ""
	claim, err := d.Output()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := claim.ImagePin(); !errors.Is(err, ErrInvalid) {
		t.Fatal("tag-only declaration can be pinned")
	}
}

func TestInvalidImageDeclaration(t *testing.T) {
	for name, change := range map[string]func(*ImageDeclaration){
		"url":               func(d *ImageDeclaration) { d.Path = "https://registry.invalid/app" },
		"tag in path":       func(d *ImageDeclaration) { d.Path = "shop/app:latest" },
		"digest in path":    func(d *ImageDeclaration) { d.Path = "shop/app@sha256:abc" },
		"uppercase path":    func(d *ImageDeclaration) { d.Path = "Shop/App" },
		"empty segment":     func(d *ImageDeclaration) { d.Path = "shop//app" },
		"unknown algorithm": func(d *ImageDeclaration) { d.Digest = "md5:" + strings.Repeat("a", 32) },
		"missing value":     func(d *ImageDeclaration) { d.Digest = "sha256:" },
		"short digest":      func(d *ImageDeclaration) { d.Digest = "sha256:abc123" },
		"tag":               func(d *ImageDeclaration) { d.Tag = "foo/bar" },
		"platform":          func(d *ImageDeclaration) { d.Platform = "linux/amd64/../v8" },
	} {
		t.Run(name, func(t *testing.T) {
			d := ImageDeclaration{Name: "img", RepositoryID: "main", Path: "app"}
			change(&d)
			if _, err := d.Output(); !errors.Is(err, ErrInvalid) {
				t.Fatalf("got %v", err)
			}
		})
	}
}
