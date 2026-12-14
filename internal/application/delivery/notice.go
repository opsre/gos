package delivery

import (
	"context"

	d "gos/internal/domain/delivery"
)

type Receiver interface {
	Send(context.Context, d.Notice) (d.Result, error)
}

// Notify receives an authorized event from the platform, not user input.
// A missing acknowledgement (including a failed result write) leaves the
// claim in place. No transport call is made on subsequent deliveries.
func Notify(ctx context.Context, j d.Journal, r Receiver, n d.Notice) (d.Result, error) {
	if j == nil || r == nil || !d.ValidID(n.App) || len(n.App) > 64 || !d.ValidID(n.Order) || len(n.Order) > 64 || !d.ValidID(n.Event) || !d.ValidID(n.Channel) {
		return "", d.ErrInvalid
	}
	state, claimed, err := j.ClaimNotice(ctx, n)
	if err != nil || !claimed {
		return state, err
	}
	result, err := r.Send(ctx, n)
	if err != nil || result != d.Sent && result != d.Undelivered {
		result = d.Unconfirmed
	}
	if err := j.FinishNotice(ctx, n, result); err != nil {
		return d.Unconfirmed, err
	}
	return result, nil
}
