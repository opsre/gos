package workflow

// Restore revalidates the stored graph, binding sidecar and canonical encoding.
// The expected hash comes from the pinned run, not the current template.
func Restore(data, expected string) (Version, error) {
	if len(data) > 8<<20 || len(expected) != 64 {
		return Version{}, ErrInvalid
	}
	s, err := (Version{data, expected}).unpack()
	if err != nil {
		return Version{}, err
	}
	v, err := Freeze(s.Workflow, s.Bindings)
	if err != nil || v.hash != expected || v.data != data {
		return Version{}, ErrInvalid
	}
	return v, nil
}
