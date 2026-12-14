package delivery

import (
	"errors"
	d "gos/internal/domain/delivery"
	"slices"
	"testing"
)

func TestOrderDetail(t *testing.T) {
	sim := setup(t)
	ctx := t.Context()
	s := sim.Service
	req := sim.multi()
	built := sim.built(t, req)
	pending := sim.prepare(t, built)
	slices.Reverse(req.Outputs)
	slices.Reverse(req.Selections)
	replay := sim.create(t, req)
	if replay.ID != built.ID || replay.Fingerprint != pending.Fingerprint {
		t.Fatal("duplicate order")
	}
	req.Revision = "other"
	if _, err := s.Create(ctx, operator, req); !errors.Is(err, d.ErrConflict) {
		t.Fatal(err)
	}
	detail, err := s.Detail(ctx, operator, "shop", built.ID)
	if err != nil || detail.Order.Request.Mode != d.Full || len(detail.Outputs) != 2 || len(detail.Order.Snapshot.Pins) != 2 || detail.Outputs["image"].ID != detail.Order.Snapshot.Pins[1].OriginID {
		t.Fatal(err, detail)
	}
	detail.Order.Snapshot.Pins[0].SHA256 = "changed"
	again, err := s.Detail(ctx, operator, "shop", built.ID)
	if err != nil || again.Order.Snapshot.Pins[0].SHA256 == "changed" || sim.deploys.Load() != 0 || sim.builds.Load() != 1 {
		t.Fatal(err)
	}
	if _, err := s.Detail(ctx, operator, "other", built.ID); !errors.Is(err, d.ErrNotFound) {
		t.Fatal(err)
	}
	sim.deny = View
	if _, err := s.Detail(ctx, operator, "shop", built.ID); !errors.Is(err, ErrDenied) {
		t.Fatal(err)
	}
}
