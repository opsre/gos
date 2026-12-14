package delivery

import (
	"context"
	"time"
)

type Mode string

const (
	Full       Mode = "full"
	BuildOnly  Mode = "build_only"
	DeployOnly Mode = "deploy_only"
	Promote    Mode = "promote"
)

type State string

const (
	Created     State = "created"
	Building    State = "building"
	Built       State = "built"
	Pending     State = "pending_approval"
	Approved    State = "approved"
	Submitting  State = "submitting"
	Succeeded   State = "succeeded"
	Failed      State = "failed"
	Unknown     State = "unknown"
	Invalidated State = "approval_invalidated"
)

type Request struct {
	Key        string
	Mode       Mode
	Target     Target
	Config     string
	Revision   string
	Outputs    []string
	Selections []Selection
	FromOrder  string
}

type Order struct {
	ID          string
	Owner       string
	Request     Request
	Version     int64
	State       State
	Attempt     string
	Deployment  string
	Snapshot    Snapshot
	Fingerprint string
	Approver    string
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Store returns detached records. Create is idempotent per app, owner and
// request key. Save must atomically compare the previous version and advance
// it before any external call. No caller may overwrite a newer state.
type Store interface {
	Create(context.Context, Order) (Order, error)
	Get(ctx context.Context, app, id string) (Order, error)
	Save(context.Context, Order) (Order, error)
}
