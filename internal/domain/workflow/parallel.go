package workflow

// Candidates is a read-only view. A worker must still win the persisted
// version check for each claim before contacting an executor.
func (p Plan) Candidates(r *Run) []string {
	if !p.matches(r) || r.Paused || r.CancelRequested {
		return nil
	}
	var ids []string
	for _, id := range p.order {
		if n := r.Nodes[id]; n != nil && n.Phase == Ready {
			ids = append(ids, id)
		}
	}
	return ids
}
