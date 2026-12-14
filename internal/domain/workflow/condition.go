package workflow

// Equality compares canonical schema values; no expression interpreter.
type Condition struct{ From, Output, Equals string }
type Decision struct {
	Condition Condition
	Actual    string
	Matched   bool
	Reason    string
}

func (n Node) evaluate(r *Run) Phase {
	c := n.When
	if c == nil {
		return Ready
	}
	decision := &Decision{Condition: *c}
	r.Nodes[n.ID].Decision = decision
	source := r.Nodes[c.From]
	if source.Phase == Skipped {
		decision.Reason = "source_skipped"
		return Skipped
	}
	a := source.Current()
	if a == nil || a.Outputs.Values[c.Output] == "" {
		decision.Reason = "missing_output"
		return Blocked
	}
	decision.Actual = a.Outputs.Values[c.Output]
	decision.Matched = decision.Actual == c.Equals
	if !decision.Matched {
		decision.Reason = "condition_false"
		return Skipped
	}
	return Ready
}
