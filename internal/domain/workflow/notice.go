package workflow

import (
	"crypto/sha256"
	"fmt"
)

// Only terminal nodes produce notifications. This is persisted in the run
// alongside its successors; delivery state is separate and channel-specific.
type Notice struct {
	Node  string
	Phase Phase
}

func (r *Run) collectNotices() {
	for id, n := range r.Nodes {
		if !n.Phase.Terminal() {
			continue
		}
		if r.Notices == nil {
			r.Notices = map[string]Notice{}
		}
		key := fmt.Sprintf("node-%x", sha256.Sum256([]byte(r.Start.App+"/"+r.ID+"/"+id)))
		if _, exists := r.Notices[key]; !exists {
			r.Notices[key] = Notice{id, n.Phase}
		}
	}
}
