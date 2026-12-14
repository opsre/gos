// Package workflow describes typed graphs and their executions, not a scripting language.
package workflow

import (
	"errors"

	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
)

var (
	ErrInvalid  = errors.New("invalid workflow")
	ErrConflict = errors.New("workflow conflict")
	ErrNotFound = errors.New("workflow not found")
	ErrBlocked  = errors.New("workflow blocked")
)

type Definition struct {
	App   string
	Ref   c.Ref
	Nodes []Node
}

type Node struct {
	ID         string
	Target     d.Target
	Capability c.Ref
	Values     map[string]string
	Pins       []d.Pin
	Failure    FailurePolicy
	After      []string
	Wires      []Wire
	When       *Condition
}

// Start identifies one trigger, independent of the version it will execute.
// A replay may have a new proposed run ID but must match the original intent.
type Start struct {
	App, OrderID, ActorID, RequestKey string
	NotBefore                         int64
}

func (s Start) Valid() bool {
	return s.NotBefore >= 0 && d.ValidID(s.App) && len(s.App) <= 64 && d.ValidID(s.OrderID) && len(s.OrderID) <= 64 && d.ValidID(s.ActorID) && d.ValidID(s.RequestKey)
}

type Run struct {
	Start           Start
	ID              string
	Definition      c.Ref
	PlanHash        string
	Version         int64
	Nodes           map[string]*Progress
	CancelRequested bool
	Paused          bool
	Notices         map[string]Notice
}

func (w Definition) index() (map[string]Node, error) {
	if !d.ValidID(w.App) || len(w.App) > 64 || !w.Ref.Valid() || len(w.Nodes) == 0 || len(w.Nodes) > 256 {
		return nil, ErrInvalid
	}
	nodes := make(map[string]Node, len(w.Nodes))
	for _, n := range w.Nodes {
		if !d.ValidID(n.ID) || nodes[n.ID].ID != "" || !n.Target.Valid() || n.Target.App != w.App || !n.Capability.Valid() {
			return nil, ErrInvalid
		}
		nodes[n.ID] = n
	}
	return nodes, nil
}
