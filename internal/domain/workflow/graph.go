package workflow

import (
	"fmt"
	"slices"

	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
)

type Wire struct{ From, Output, Input string }
type Graph map[string][]string

func field(s c.Schema, name string) (c.Field, bool) {
	for _, f := range s.Fields {
		if f.Key == name {
			return f, true
		}
	}
	return c.Field{}, false
}

func artifactSlot(s c.Schema, name string) (d.Input, bool) {
	for _, a := range s.Artifacts {
		if a.Name == name {
			return a, true
		}
	}
	return d.Input{}, false
}

func (w Wire) compatible(src, dst c.Schema) bool {
	if in, ok := field(dst, w.Input); ok {
		out, ok := field(src, w.Output)
		if !ok || out.Type != in.Type || (out.Optional && !in.Optional) {
			return false
		}
		for _, v := range out.Choices {
			if !slices.Contains(in.Choices, v) {
				return false
			}
		}
		return true
	}
	in, i := artifactSlot(dst, w.Input)
	out, o := artifactSlot(src, w.Output)
	return i && o && (!out.Optional || in.Optional) && in.Kind == out.Kind && in.Format == out.Format && (in.Platform == "" || in.Platform == out.Platform)
}

func (n Node) parents(nodes map[string]Node, bindings map[string]c.Binding) ([]string, error) {
	b := bindings[n.ID]
	if err := n.validate(b); err != nil {
		return nil, err
	}
	deps := map[string]bool{}
	for _, id := range n.After {
		if nodes[id].ID == "" || deps[id] {
			return nil, ErrInvalid
		}
		deps[id] = true
	}
	used := map[string]bool{}
	for name := range n.Values {
		used[name] = true
	}
	for _, p := range n.Pins {
		used[p.Input] = true
	}
	schema := b.Definition.Inputs
	for _, w := range n.Wires {
		if nodes[w.From].ID == "" || used[w.Input] || !w.compatible(bindings[w.From].Definition.Outputs, schema) {
			return nil, ErrInvalid
		}
		used[w.Input] = true
		deps[w.From] = true
	}
	for _, f := range schema.Fields {
		if !f.Optional && !used[f.Key] {
			return nil, ErrInvalid
		}
	}
	for _, a := range schema.Artifacts {
		if !a.Optional && !used[a.Name] {
			return nil, ErrInvalid
		}
	}
	if cond := n.When; cond != nil {
		f, ok := field(bindings[cond.From].Definition.Outputs, cond.Output)
		if !ok || f.Optional || (c.Schema{Fields: []c.Field{f}}).ValidateValues(map[string]string{cond.Output: cond.Equals}, nil) != nil {
			return nil, ErrInvalid
		}
		deps[cond.From] = true
	}
	var ids []string
	for id := range deps {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, nil
}

func (w Definition) dependencies(bindings map[string]c.Binding) (Graph, error) {
	nodes, err := w.index()
	if err != nil || len(nodes) != len(bindings) {
		return nil, ErrInvalid
	}
	g := Graph{}
	for _, n := range w.Nodes {
		g[n.ID], err = n.parents(nodes, bindings)
		if err != nil {
			return nil, fmt.Errorf("node %s: %w", n.ID, err)
		}
	}
	return g, nil
}
