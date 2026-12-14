package delivery

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	d "gos/internal/domain/delivery"
	"gos/internal/infrastructure/persistence/sqlrepo"
)

type sink struct {
	calls atomic.Int32
	fail  bool
}

func (s *sink) Send(context.Context, d.Notice) (d.Result, error) {
	s.calls.Add(1)
	if s.fail {
		return "", ErrUnknown
	}
	return d.Sent, nil
}
func TestNoticeReplay(t *testing.T) {
	for _, fail := range []bool{false, true} {
		sim := setup(t)
		o := sim.create(t, sim.full())
		n := d.Notice{App: "shop", Order: o.ID, Event: "created", Channel: "reviewers"}
		receiver := &sink{fail: fail}
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() {
				if _, err := Notify(t.Context(), sqlrepo.NewDeliveryStore(sim.db, "sqlite"), receiver, n); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		want := d.Sent
		if fail {
			want = d.Unconfirmed
		}
		got, err := Notify(t.Context(), sqlrepo.NewDeliveryStore(sim.db, "sqlite"), receiver, n)
		if err != nil || got != want || receiver.calls.Load() != 1 {
			t.Fatal(got, err, receiver.calls.Load())
		}
	}
}
