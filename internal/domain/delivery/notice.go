package delivery

import "context"

// Notice is a trusted event reference. No callback URL or payload is
// accepted here; the transport resolves its channel and template internally.
type Notice struct{ App, Order, Event, Channel string }
type Result string

const (
	Sending     Result = "sending"
	Sent        Result = "sent"
	Undelivered Result = "undelivered"
	Unconfirmed Result = "unknown"
)

type Journal interface {
	ClaimNotice(context.Context, Notice) (Result, bool, error)
	FinishNotice(context.Context, Notice, Result) error
}
