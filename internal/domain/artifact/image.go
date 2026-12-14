package artifact

import (
	"fmt"
	"regexp"
	"strings"
)

// ImageDeclaration is relative to a configured registry. The tag is a
// display/search attribute, never a substitute for the manifest digest.
type ImageDeclaration struct {
	Name         string
	RepositoryID string
	Path         string
	Tag          string
	Digest       string
	Platform     string
}

var (
	imageSegment  = regexp.MustCompile(`^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*$`)
	imageTag      = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$`)
	imagePlatform = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]*/[a-z0-9][a-z0-9_.-]*(?:/[a-z0-9][a-z0-9_.-]*)?$`)
)

func (d ImageDeclaration) Output() (Output, error) {
	hash := ""
	if d.Digest != "" {
		var ok bool
		hash, ok = strings.CutPrefix(d.Digest, "sha256:")
		if !ok || hash == "" {
			return Output{}, fmt.Errorf("%w: expected sha256 image digest", ErrInvalid)
		}
	}
	o := Output{Name: d.Name, Kind: Image, Location: Location{RepositoryID: d.RepositoryID, Path: d.Path}, Version: d.Tag, SHA256: hash, Platform: d.Platform}
	if err := o.normalize(); err != nil {
		return Output{}, fmt.Errorf("%w: %s", ErrInvalid, err)
	}
	return o, nil
}

// ValidImagePlatform accepts the optional OS/architecture[/variant] constraint.
func ValidImagePlatform(s string) bool {
	return s == "" || (len(s) <= 64 && imagePlatform.MatchString(s))
}

func (o Output) validateImage() error {
	if o.Location.ObjectVersion != "" || o.SizeBytes != nil || o.Format != "" || len(o.Location.Path) > 255 {
		return fmt.Errorf("invalid image attributes")
	}
	for _, part := range strings.Split(o.Location.Path, "/") {
		if !imageSegment.MatchString(part) {
			return fmt.Errorf("invalid image path")
		}
	}
	if o.Version != "" && !imageTag.MatchString(o.Version) {
		return fmt.Errorf("invalid image tag")
	}
	if !ValidImagePlatform(o.Platform) {
		return fmt.Errorf("invalid image platform")
	}
	return nil
}

// ImagePin addresses the declaration for verification. It does not grant
// permission to deploy or certify that the image is available.
type ImagePin struct {
	RepositoryID string
	Reference    string
	Platform     string
}

func (o Output) ImagePin() (ImagePin, error) {
	if o.Kind != Image || o.SHA256 == "" || o.normalize() != nil {
		return ImagePin{}, fmt.Errorf("%w: image cannot be pinned", ErrInvalid)
	}
	return ImagePin{RepositoryID: o.Location.RepositoryID, Reference: o.Location.Path + "@sha256:" + o.SHA256, Platform: o.Platform}, nil
}
