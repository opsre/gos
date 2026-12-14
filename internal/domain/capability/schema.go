package capability

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gos/internal/domain/artifact"
	d "gos/internal/domain/delivery"
)

type FieldType string

const (
	Text    FieldType = "string"
	Boolean FieldType = "bool"
	Integer FieldType = "integer"
	Choice  FieldType = "choice"
)

type Field struct {
	Key      string
	Type     FieldType
	Optional bool
	Choices  []string
}

// Artifacts are a distinct typed channel, never accepted as scalar URLs.
type Schema struct {
	Fields    []Field
	Artifacts []d.Input
}

func (s Schema) clone() Schema {
	s.Fields = slices.Clone(s.Fields)
	for i := range s.Fields {
		s.Fields[i].Choices = slices.Clone(s.Fields[i].Choices)
	}
	s.Artifacts = slices.Clone(s.Artifacts)
	return s
}
func clean(s string) bool {
	return s != "" && len(s) <= 4096 && utf8.ValidString(s) && strings.IndexFunc(s, unicode.IsControl) < 0
}
func (s Schema) validate() error {
	if len(s.Fields) > 100 || len(s.Artifacts) > 100 {
		return ErrInvalid
	}
	names := map[string]bool{}
	for _, f := range s.Fields {
		if !key.MatchString(f.Key) || names[f.Key] {
			return ErrInvalid
		}
		names[f.Key] = true
		switch f.Type {
		case Text, Boolean, Integer:
			if len(f.Choices) > 0 {
				return ErrInvalid
			}
		case Choice:
			if len(f.Choices) == 0 || len(f.Choices) > 100 {
				return ErrInvalid
			}
			seen := map[string]bool{}
			for _, v := range f.Choices {
				if !clean(v) || seen[v] {
					return ErrInvalid
				}
				seen[v] = true
			}
		default:
			return ErrInvalid
		}
	}
	for _, a := range s.Artifacts {
		if names[a.Name] {
			return ErrInvalid
		}
		names[a.Name] = true
		// Optional-only production is allowed, e.g. diagnostic attachments.
		a.Optional = false
		if d.ValidateInputs([]d.Input{a}) != nil {
			return ErrInvalid
		}
	}
	return nil
}

func (f Field) accepts(v string) bool {
	if !clean(v) {
		return false
	}
	switch f.Type {
	case Boolean:
		return v == "true" || v == "false"
	case Integer:
		n, err := strconv.ParseInt(v, 10, 64)
		return err == nil && strconv.FormatInt(n, 10) == v
	case Choice:
		return slices.Contains(f.Choices, v)
	default:
		return f.Type == Text
	}
}

func (s Schema) ValidateValues(values map[string]string, pins []d.Pin) error {
	if err := s.validate(); err != nil {
		return err
	}
	remaining := len(values)
	for _, f := range s.Fields {
		v, ok := values[f.Key]
		if !ok && f.Optional {
			continue
		}
		if !ok || !f.accepts(v) {
			return fmt.Errorf("%w: field %s", ErrInvalid, f.Key)
		}
		remaining--
	}
	if remaining != 0 {
		return ErrInvalid
	}
	matched := map[string]bool{}
	for _, p := range pins {
		if matched[p.Input] || p.OriginID == "" || p.LocationID == "" || p.ArtifactID == "" || p.SHA256 == "" {
			return ErrInvalid
		}
		matched[p.Input] = true
		i := slices.IndexFunc(s.Artifacts, func(i d.Input) bool { return i.Name == p.Input })
		if i < 0 {
			return ErrInvalid
		}
		a := s.Artifacts[i]
		if a.Kind != p.Kind || a.Format != p.Format || a.Platform != "" && a.Platform != p.Platform {
			return ErrInvalid
		}
		o := artifact.Output{Name: p.Output, Kind: p.Kind, Location: p.Location, Platform: p.Platform, Format: p.Format, SHA256: p.SHA256}
		if p.Kind == artifact.Image {
			if _, err := o.ImagePin(); err != nil {
				return ErrInvalid
			}
		} else if _, err := o.FilePin(); err != nil {
			return ErrInvalid
		}
	}
	for _, a := range s.Artifacts {
		if !a.Optional && !matched[a.Name] {
			return fmt.Errorf("%w: artifact %s", ErrInvalid, a.Name)
		}
	}
	return nil
}
