package delivery

import (
	d "gos/internal/domain/delivery"
	"reflect"
	"slices"
	"testing"
)

func TestRollbackA4(t *testing.T) {
	sim := setup(t)
	ctx := t.Context()
	p := sim.approve(t, sim.prepare(t, sim.deployOnly(t)))
	sim.rules.Config = "stage-1"
	req := d.Request{Mode: d.Rollback, Key: "rollback", FromOrder: p.ID, Target: sim.target, Config: "stage-1"}
	if _, err := sim.Service.Create(ctx, operator, req); err == nil {
		t.Fatal("unconfirmed source")
	}
	old := sim.execute(t, p)
	sim.rules.Config = "stage-2"
	if _, err := sim.Service.Create(ctx, operator, req); err == nil {
		t.Fatal("stale config")
	}
	req.Config = sim.rules.Config
	for _, bad := range []func(*d.Request){
		func(r *d.Request) { r.Target.Resource = "other" },
		func(r *d.Request) { r.Target.Environment = "prod" },
		func(r *d.Request) { r.Selections = selections(old.Snapshot.Pins) },
		func(r *d.Request) { r.Config = "" },
	} {
		r := req
		bad(&r)
		if _, err := sim.Service.Create(ctx, operator, r); err == nil {
			t.Fatal(r)
		}
	}
	sim.deny = View
	if _, err := sim.Service.Create(ctx, operator, req); err == nil {
		t.Fatal("missing history permission")
	}
	sim.deny = Build
	rollback := sim.execute(t, sim.approve(t, sim.prepare(t, sim.create(t, req))))
	prior, err := sim.Service.Store.Get(ctx, "shop", p.ID)
	if err != nil || !reflect.DeepEqual(old, prior) || !slices.Equal(rollback.Snapshot.Pins, old.Snapshot.Pins) || rollback.Deployment == old.Deployment || rollback.ID == old.ID || rollback.RollbackNotice() == "" || rollback.Snapshot.Rules.Config != "stage-2" || sim.builds.Load() != 1 {
		t.Fatal(err, rollback)
	}
}
