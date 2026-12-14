package artifact

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func sample() Registration {
	size := int64(0)
	return Registration{ApplicationID: "shop", ActorID: "build-bot", RequestKey: "req-42", Source: Source{Kind: CI, ID: "build-42"},
		Outputs: []Output{
			{Name: "server-jar", Kind: File, Location: Location{RepositoryID: "packages", Path: "builds/server.jar"}, Format: "jar", SizeBytes: &size, SHA256: strings.Repeat("A", 64)},
			{Name: "server-image", Kind: Image, Location: Location{RepositoryID: "images", Path: "shop/server"}, Platform: "linux/amd64", SHA256: strings.Repeat("a", 64)},
		}}
}

func TestNormalizeNamedOutputs(t *testing.T) {
	raw := sample()
	r, err := raw.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if r.Outputs[0].Name != "server-image" || r.Outputs[1].SHA256 != strings.Repeat("a", 64) {
		t.Fatalf("outputs = %+v", r.Outputs)
	}
	if !reflect.DeepEqual(raw, sample()) {
		t.Fatal("modified caller inputs")
	}
	*raw.Outputs[0].SizeBytes = 8
	if *r.Outputs[1].SizeBytes != 0 {
		t.Fatal("retained size pointer")
	}
	reversed := sample()
	slices.Reverse(reversed.Outputs)
	again, err := reversed.Normalize()
	if err != nil || !reflect.DeepEqual(r, again) {
		t.Fatal("order changed normalized registration")
	}
}

func TestArtifactIdentity(t *testing.T) {
	r, err := sample().Normalize()
	if err != nil {
		t.Fatal(err)
	}
	image, file := r.Outputs[0], r.Outputs[1]
	a, ok := image.ContentKey(r.ApplicationID)
	b, _ := file.ContentKey(r.ApplicationID)
	c, _ := image.ContentKey("other")
	if !ok || a == b || a == c {
		t.Fatal("content identity must include app and type")
	}
	copy := image
	copy.Version = "latest"
	copy.Location.RepositoryID = "mirror"
	if d, _ := copy.ContentKey(r.ApplicationID); a != d {
		t.Fatal("location or version changed content identity")
	}
	external := r
	external.Source.Kind = External
	if r.OriginKey(image.Name) == external.OriginKey(image.Name) || r.OriginKey(image.Name) == r.OriginKey(file.Name) {
		t.Fatal("colliding producer or output")
	}
	external.Outputs[0].SHA256 = ""
	normalized, err := external.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := normalized.Outputs[0].ContentKey(r.ApplicationID); ok {
		t.Fatal("claim without digest has content identity")
	}
}

func TestRejectInvalidRegistration(t *testing.T) {
	for name, mutate := range map[string]func(*Registration){
		"empty batch":             func(r *Registration) { r.Outputs = nil },
		"batch limit":             func(r *Registration) { r.Outputs = make([]Output, 101) },
		"missing app":             func(r *Registration) { r.ApplicationID = "" },
		"missing actor":           func(r *Registration) { r.ActorID = "" },
		"missing key":             func(r *Registration) { r.RequestKey = "" },
		"missing attempt":         func(r *Registration) { r.Source.ID = "" },
		"unknown producer":        func(r *Registration) { r.Source.Kind = "order" },
		"duplicate name":          func(r *Registration) { r.Outputs[1].Name = r.Outputs[0].Name },
		"no repository":           func(r *Registration) { r.Outputs[0].Location.RepositoryID = "" },
		"traversal":               func(r *Registration) { r.Outputs[0].Location.Path = "../server.jar" },
		"url":                     func(r *Registration) { r.Outputs[0].Location.Path = "https://files.invalid/app" },
		"encoded path":            func(r *Registration) { r.Outputs[0].Location.Path = "a/%2e%2e/b" },
		"short hash":              func(r *Registration) { r.Outputs[0].SHA256 = "f00d" },
		"non hex":                 func(r *Registration) { r.Outputs[0].SHA256 = strings.Repeat("g", 64) },
		"negative size":           func(r *Registration) { *r.Outputs[0].SizeBytes = -1 },
		"file lacks format":       func(r *Registration) { r.Outputs[0].Format = "" },
		"image with file version": func(r *Registration) { r.Outputs[1].Location.ObjectVersion = "v1" },
		"unknown type":            func(r *Registration) { r.Outputs[0].Kind = "folder" },
	} {
		t.Run(name, func(t *testing.T) {
			r := sample()
			mutate(&r)
			if _, err := r.Normalize(); !errors.Is(err, ErrInvalid) {
				t.Fatalf("got %v, want ErrInvalid", err)
			}
		})
	}
}
