package workflow

import d "gos/internal/domain/delivery"

// The conflict key is the business target, not the chosen provider. Review
// holds the lock even after the worker's reconciliation lease expires.
func (p Plan) Locks(r *Run) (map[d.Target]string, error) {
	if !p.matches(r) || len(r.Nodes) != len(p.nodes) {
		return nil, ErrInvalid
	}
	locks := map[d.Target]string{}
	for id, n := range r.Nodes {
		node, ok := p.nodes[id]
		if n == nil || !ok {
			return nil, ErrInvalid
		}
		if n.Phase.InFlight() {
			a := n.Current()
			if a == nil || !d.ValidID(a.ID) {
				return nil, ErrInvalid
			}
			if locks[node.Target] != "" {
				return nil, ErrBlocked
			}
			locks[node.Target] = a.ID
		}
	}
	return locks, nil
}
