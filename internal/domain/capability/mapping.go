package capability

import (
	d "gos/internal/domain/delivery"
	"regexp"
)

var nativeKey = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,95}$`)

type Mapping struct{ Key, Native string }

type Arguments struct {
	Values    map[string]string
	Artifacts map[string]d.Pin
}

// Every business input has exactly one native destination. The executor
// receives complete pins, including provenance and digest, not just paths.
func (s Schema) ValidateMapping(mapping []Mapping) error {
	if err := s.validate(); err != nil {
		return err
	}
	keys := map[string]bool{}
	for _, f := range s.Fields {
		keys[f.Key] = true
	}
	for _, a := range s.Artifacts {
		keys[a.Name] = true
	}
	seen := map[string]bool{}
	for _, m := range mapping {
		if !keys[m.Key] || !nativeKey.MatchString(m.Native) || seen[m.Native] {
			return ErrInvalid
		}
		delete(keys, m.Key)
		seen[m.Native] = true
	}
	if len(keys) != 0 {
		return ErrInvalid
	}
	return nil
}

func (s Schema) Map(mapping []Mapping, values map[string]string, pins []d.Pin) (Arguments, error) {
	if err := s.ValidateMapping(mapping); err != nil {
		return Arguments{}, err
	}
	if err := s.ValidateValues(values, pins); err != nil {
		return Arguments{}, err
	}
	names := map[string]string{}
	for _, m := range mapping {
		names[m.Key] = m.Native
	}
	out := Arguments{Values: map[string]string{}, Artifacts: map[string]d.Pin{}}
	for k, v := range values {
		out.Values[names[k]] = v
	}
	for _, p := range pins {
		out.Artifacts[names[p.Input]] = p
	}
	return out, nil
}
