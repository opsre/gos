package capability

import (
	"cmp"
	"slices"
	"sync"
)

// Catalog is a process-local index of trusted published definitions, not a
// writable user endpoint. It returns detached, deterministically ordered data.
type Catalog struct {
	mu          sync.RWMutex
	definitions map[Ref]Definition
}

func (c *Catalog) Publish(d Definition) error {
	if err := d.Validate(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.definitions == nil {
		c.definitions = map[Ref]Definition{}
	}
	if _, exists := c.definitions[d.Ref]; exists {
		return ErrConflict
	}
	c.definitions[d.Ref] = d.clone()
	return nil
}

func (d Definition) clone() Definition { return d }

func (c *Catalog) Lookup(ref Ref) (Definition, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	d, ok := c.definitions[ref]
	if !ok {
		return Definition{}, ErrUnavailable
	}
	return d.clone(), nil
}

func (c *Catalog) List(category Category) []Definition {
	c.mu.RLock()
	defer c.mu.RUnlock()
	result := []Definition{}
	for _, d := range c.definitions {
		if category == "" || category == d.Category {
			result = append(result, d.clone())
		}
	}
	slices.SortFunc(result, func(a, b Definition) int { return cmp.Compare(a.Ref.String(), b.Ref.String()) })
	return result
}
