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
	Rollback   Mode = "rollback"
)

type State string

const (
	Created     State = "created"
	Building    State = "building"
	Built       State = "built"
	Pending     State = "pending_approval"
	Approved    State = "approved"
	Rejected    State = "rejected"
	Revoked     State = "revoked"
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
	Decisions   []Decision
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Decision struct {
	Actor       string
	State       State
	Fingerprint string
	At          time.Time
}

func (o Order) RollbackNotice() string {
	if o.Request.Mode != Rollback {
		return ""
	}
	return "仅重新部署历史制品；使用本次明确选择的配置，不自动恢复原配置、数据库或外部状态。"
}

// Store returns detached records. Create is idempotent per app, owner and
// request key. Save must atomically compare the previous version and advance
// it before any external call. No caller may overwrite a newer state.
type Store interface {
	Create(context.Context, Order) (Order, error)
	Get(ctx context.Context, app, id string) (Order, error)
	Save(context.Context, Order) (Order, error)
	Produced(ctx context.Context, app string, p Pin) (bool, error)
	History(ctx context.Context, t Target, before int64, limit int) ([]Deployment, error)
	Environment(ctx context.Context, t Target) (Environment, error)
}

type Deployment struct {
	Generation int64
	Order      Order
}

// Desired is the latest submitted intent and includes its observed state.
// LastSuccess remains empty until the first confirmed successful deployment.
type Environment struct {
	Desired     Deployment
	LastSuccess Deployment
}
