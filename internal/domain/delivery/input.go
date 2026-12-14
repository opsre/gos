// Package delivery defines the vendor-independent, immutable inputs to a deployment.
package delivery

import (
	"errors"
	"regexp"
	"strings"

	"gos/internal/domain/artifact"
)

var (
	ErrInvalid      = errors.New("invalid delivery plan")
	ErrIncompatible = errors.New("incompatible deployment input")
	ErrConflict     = errors.New("delivery already changed")
	ErrNotFound     = errors.New("delivery not found")
	identifier      = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]*$`)
)

func ValidID(s string) bool { return len(s) <= 128 && identifier.MatchString(s) }

// Each named input accepts exactly one item, or zero or one if optional.
// Collections are modeled by multiple names, never by an implicit list order.
type Input struct {
	Name     string
	Kind     artifact.Kind
	Format   string
	Platform string
	Optional bool
}

func ValidateInputs(inputs []Input) error {
	if len(inputs) == 0 || len(inputs) > 100 {
		return ErrInvalid
	}
	seen := map[string]bool{}
	required := false
	for _, i := range inputs {
		if !ValidID(i.Name) || seen[i.Name] {
			return ErrInvalid
		}
		seen[i.Name] = true
		required = required || !i.Optional
		switch i.Kind {
		case artifact.File:
			if i.Platform != "" || !artifact.ValidFileFormat(i.Format) || strings.ToLower(i.Format) != i.Format {
				return ErrInvalid
			}
		case artifact.Image:
			if i.Format != "" || !artifact.ValidImagePlatform(i.Platform) {
				return ErrInvalid
			}
		default:
			return ErrInvalid
		}
	}
	if !required {
		return ErrInvalid
	}
	return nil
}

// Pin is a value-only snapshot. Version is for display; executors must read
// Location by SHA256, never resolve a moving tag. Size -1 means undeclared.
type Pin struct {
	Input      string
	ArtifactID string
	OriginID   string
	LocationID string
	Location   artifact.Location
	Source     artifact.Source
	Output     string
	Kind       artifact.Kind
	SHA256     string
	Format     string
	Platform   string
	Size       int64
	Version    string
}

func PinOrigin(app string, i Input, o artifact.Origin) (Pin, error) {
	d := o.Output
	if !ValidID(app) || o.ApplicationID != app || o.ID == "" || o.LocationID == "" || o.ArtifactID == "" || d.SHA256 == "" ||
		d.Kind != i.Kind || i.Format != d.Format || (i.Platform != "" && i.Platform != d.Platform) {
		return Pin{}, ErrIncompatible
	}
	// Reuse artifact normalization: reject malformed locations, sources and hashes.
	r, err := (artifact.Registration{ApplicationID: app, ActorID: o.ActorID, RequestKey: "pin", Source: o.Source, Outputs: []artifact.Output{d}}).Normalize()
	if err != nil || r.Outputs[0].SHA256 != d.SHA256 {
		return Pin{}, ErrIncompatible
	}
	p := Pin{Input: i.Name, ArtifactID: o.ArtifactID, OriginID: o.ID, LocationID: o.LocationID, Location: d.Location, Source: o.Source, Output: d.Name, Kind: d.Kind, SHA256: d.SHA256, Format: d.Format, Platform: d.Platform, Size: -1, Version: d.Version}
	if d.SizeBytes != nil {
		p.Size = *d.SizeBytes
	}
	return p, nil
}
