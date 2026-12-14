package capability

import (
	"cmp"
	"slices"
	"sync"
)

// Catalog is a process-local index of trusted published definitions, not a
// writable user endpoint. It returns detached, deterministically ordered data.
type Catalog struct {
	mu              sync.RWMutex
	definitions     map[Ref]Definition
	bindings        map[slot]Binding
	instances       map[Ref]Instance
	implementations map[Ref]Implementation
	retired         map[Ref]bool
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

func (d Definition) clone() Definition {
	d.Inputs = d.Inputs.clone()
	d.Outputs = d.Outputs.clone()
	return d
}

func (c *Catalog) Lookup(ref Ref) (Definition, error) {
	return c.lookup(ref, false)
}

// Historical is for read-only inspection, never for planning a new run.
func (c *Catalog) Historical(ref Ref) (Definition, error) { return c.lookup(ref, true) }

func (c *Catalog) Retire(ref Ref) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.definitions[ref]; !ok {
		return ErrUnavailable
	}
	if c.retired == nil {
		c.retired = map[Ref]bool{}
	}
	c.retired[ref] = true
	return nil
}

func (c *Catalog) lookup(ref Ref, history bool) (Definition, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	d, ok := c.definitions[ref]
	if !ok || !history && c.retired[ref] {
		return Definition{}, ErrUnavailable
	}
	return d.clone(), nil
}

func (c *Catalog) List(category Category) []Definition {
	c.mu.RLock()
	defer c.mu.RUnlock()
	result := []Definition{}
	for _, d := range c.definitions {
		if !c.retired[d.Ref] && (category == "" || category == d.Category) {
			result = append(result, d.clone())
		}
	}
	slices.SortFunc(result, func(a, b Definition) int { return cmp.Compare(a.Ref.String(), b.Ref.String()) })
	return result
}
