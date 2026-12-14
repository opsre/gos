package workflow

// Pause affects new claims only, not running work or observations.
func (r *Run) SetPaused(paused bool) error {
	if r.CancelRequested || r.Finished() || r.Paused == paused {
		return ErrConflict
	}
	r.Paused = paused
	return nil
}
