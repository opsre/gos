package artifact

import (
	"cmp"
	"encoding/hex"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

var identifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]*$`)

func validID(s string, max int) bool {
	return len(s) <= max && identifier.MatchString(s)
}

func cleanText(s string, max int) bool {
	return len(s) <= max && utf8.ValidString(s) && s == strings.TrimSpace(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}

// Normalize copies and sorts the named outputs so retries need not preserve list order.
// A missing digest is an explicit claim, never an empty content key.
func (r Registration) Normalize() (Registration, error) {
	if !validID(r.ApplicationID, 64) || !validID(r.ActorID, 64) || !validID(r.RequestKey, 128) {
		return Registration{}, fmt.Errorf("%w: application, actor or request key", ErrInvalid)
	}
	if (r.Source.Kind != CI && r.Source.Kind != External) || !validID(r.Source.ID, 128) ||
		(r.Source.Revision != "" && !validID(r.Source.Revision, 128)) {
		return Registration{}, fmt.Errorf("%w: source", ErrInvalid)
	}
	if len(r.Outputs) == 0 || len(r.Outputs) > 100 {
		return Registration{}, fmt.Errorf("%w: expected 1..100 outputs", ErrInvalid)
	}
	r.Outputs = slices.Clone(r.Outputs)
	slices.SortFunc(r.Outputs, func(a, b Output) int { return cmp.Compare(a.Name, b.Name) })
	for i := range r.Outputs {
		o := &r.Outputs[i]
		if !validID(o.Name, 128) || i > 0 && o.Name == r.Outputs[i-1].Name {
			return Registration{}, fmt.Errorf("%w: invalid or duplicate output name", ErrInvalid)
		}
		if err := o.normalize(); err != nil {
			return Registration{}, fmt.Errorf("%w: output %s: %s", ErrInvalid, o.Name, err)
		}
	}
	return r, nil
}

func (o *Output) normalize() error {
	l := o.Location
	if !validID(l.RepositoryID, 64) || !cleanText(l.Path, 1024) || l.Path == "." || l.Path == ".." ||
		strings.HasPrefix(l.Path, "/") || strings.HasPrefix(l.Path, "../") || path.Clean(l.Path) != l.Path ||
		strings.ContainsAny(l.Path, "\\:?#@%") || !cleanText(o.Version, 128) {
		return fmt.Errorf("invalid repository, relative path or version")
	}
	if o.SHA256 != "" {
		if len(o.SHA256) != 64 {
			return fmt.Errorf("invalid SHA-256 length")
		}
		if _, err := hex.DecodeString(o.SHA256); err != nil {
			return fmt.Errorf("invalid SHA-256")
		}
		o.SHA256 = strings.ToLower(o.SHA256)
	}
	switch o.Kind {
	case Image:
		if l.ObjectVersion != "" || o.SizeBytes != nil || o.Format != "" || !cleanText(o.Platform, 64) {
			return fmt.Errorf("invalid image attributes")
		}
	case File:
		if o.Platform != "" || !validID(o.Format, 32) || !cleanText(l.ObjectVersion, 256) {
			return fmt.Errorf("invalid file attributes")
		}
		if o.SizeBytes != nil {
			size := *o.SizeBytes
			if size < 0 {
				return fmt.Errorf("negative file size")
			}
			o.SizeBytes = &size
		}
	default:
		return fmt.Errorf("unsupported type")
	}
	return nil
}
