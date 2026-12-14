package delivery

import (
	"cmp"
	"slices"

	"gos/internal/domain/artifact"
)

// Selection is either a planned output on the current build, or an exact
// origin chosen from the catalog. An artifact ID alone is not a selection.
type Selection struct {
	Input    string
	Output   string
	OriginID string
}

func MapInputs(spec []Input, picks []Selection, outputs []string) ([]Selection, error) {
	if err := ValidateInputs(spec); err != nil {
		return nil, err
	}
	if len(picks) > len(spec) {
		return nil, ErrInvalid
	}
	available := map[string]bool{}
	for _, n := range outputs {
		if !ValidID(n) || available[n] {
			return nil, ErrInvalid
		}
		available[n] = true
	}
	byName := map[string]Selection{}
	for _, p := range picks {
		if !ValidID(p.Input) || byName[p.Input].Input != "" {
			return nil, ErrInvalid
		}
		if len(outputs) > 0 {
			if p.OriginID != "" || !available[p.Output] {
				return nil, ErrInvalid
			}
		} else if p.Output != "" || !ValidID(p.OriginID) {
			return nil, ErrInvalid
		}
		byName[p.Input] = p
	}
	for _, i := range spec {
		if !i.Optional && byName[i.Name].Input == "" {
			return nil, artifact.ErrMissingOutput
		}
		delete(byName, i.Name)
	}
	if len(byName) > 0 {
		return nil, ErrInvalid
	}
	sorted := slices.Clone(picks)
	slices.SortFunc(sorted, func(a, b Selection) int { return cmp.Compare(a.Input, b.Input) })
	return sorted, nil
}

func SelectOrigins(mapped []Selection, results map[string]artifact.Origin) ([]Selection, error) {
	resolved := slices.Clone(mapped)
	for j, p := range resolved {
		if p.Output == "" {
			continue
		}
		o, ok := results[p.Output]
		if !ok || o.ID == "" || o.Output.Name != p.Output || o.Source.Kind != artifact.CI {
			return nil, artifact.ErrMissingOutput
		}
		resolved[j] = Selection{Input: p.Input, OriginID: o.ID}
	}
	return resolved, nil
}
