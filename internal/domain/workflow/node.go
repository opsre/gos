package workflow

import (
	c "gos/internal/domain/capability"
	d "gos/internal/domain/delivery"
)

// Zero means stop on failure. Only explicitly retryable failures may
// consume an additional attempt, never an unknown submission.
type FailurePolicy struct {
	Retries        int
	TimeoutSeconds int
}

func (n Node) validate(b c.Binding) error {
	if !n.Capability.Valid() || n.Capability != b.Definition.Ref || n.Target != b.Target || b.Validate() != nil ||
		n.Failure.Retries < 0 || n.Failure.Retries > 10 || n.Failure.TimeoutSeconds < 0 || n.Failure.TimeoutSeconds > 604800 {
		return ErrInvalid
	}
	// Check literals now. Required slots may still come from other nodes.
	schema := b.Clone().Definition.Inputs
	for i := range schema.Fields {
		schema.Fields[i].Optional = true
	}
	for i := range schema.Artifacts {
		schema.Artifacts[i].Optional = true
	}
	return schema.ValidateValues(n.Values, n.Pins)
}

type Inputs struct {
	Values map[string]string
	Pins   []d.Pin
}
