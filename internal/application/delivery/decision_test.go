package delivery

import (
	d "gos/internal/domain/delivery"
	"testing"
)

func TestDecisionAudit(t *testing.T) {
	for _, revoke := range []bool{false, true} {
		sim := setup(t)
		ctx := t.Context()
		s := sim.Service
		p := sim.prepare(t, sim.deployOnly(t))
		if _, err := s.Reject(ctx, operator, "shop", p.ID, p.Fingerprint); err == nil {
			t.Fatal("self reject")
		}
		decide := s.Reject
		n := 1
		want := d.Rejected
		if revoke {
			sim.approve(t, p)
			decide = s.Revoke
			n = 2
			want = d.Revoked
		}
		if _, err := decide(ctx, reviewer, "shop", p.ID, p.Fingerprint); err != nil {
			t.Fatal(err)
		}
		if _, err := decide(ctx, reviewer, "shop", p.ID, p.Fingerprint); err == nil {
			t.Fatal("duplicate")
		}
		detail, err := s.Detail(ctx, operator, "shop", p.ID)
		history := detail.Order.Decisions
		if err != nil || len(history) != n || history[n-1].State != want || history[0].Actor != reviewer.ID || history[0].Fingerprint != p.Fingerprint || history[0].At.IsZero() {
			t.Fatal(history, err)
		}
		if _, err := s.Execute(ctx, operator, "shop", p.ID); err == nil || sim.deploys.Load() != 0 {
			t.Fatal("executed")
		}
	}
}
