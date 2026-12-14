package workflow

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Walk sorted predecessors to give both plans and diagnostics a stable order.
func (g Graph) order() ([]string, error) {
	var order, path []string
	done := map[string]bool{}
	var visit func(string) error
	visit = func(id string) error {
		if done[id] {
			return nil
		}
		if i := slices.Index(path, id); i >= 0 {
			return fmt.Errorf("%w: cycle %s -> %s", ErrInvalid, strings.Join(path[i:], " -> "), id)
		}
		path = append(path, id)
		for _, prev := range g[id] {
			if err := visit(prev); err != nil {
				return err
			}
		}
		path = path[:len(path)-1]
		done[id] = true
		order = append(order, id)
		return nil
	}
	for _, id := range slices.Sorted(maps.Keys(g)) {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	return order, nil
}
