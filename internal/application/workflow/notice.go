package workflow

import (
	"context"
	ad "gos/internal/application/delivery"
	d "gos/internal/domain/delivery"
	w "gos/internal/domain/workflow"
)

// Notify is called by a trusted outbox consumer. Load the durable event
// instead of accepting arbitrary order, payload or endpoint from a callback.
func (rt Runtime) Notify(ctx context.Context, app, run, event, channel string, j d.Journal, receiver ad.Receiver) (d.Result, error) {
	_, r, err := rt.Store.LoadRun(ctx, app, run)
	if err != nil {
		return "", err
	}
	if _, ok := r.Notices[event]; !ok {
		return "", w.ErrNotFound
	}
	return ad.Notify(ctx, j, receiver, d.Notice{App: app, Order: r.Start.OrderID, Event: event, Channel: channel})
}
