package sqlrepo

import (
	"database/sql"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	d "gos/internal/domain/delivery"
)

func TestDeliveryStore(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			ctx := t.Context()
			dsn := artifactTestDSN(t, driver)
			open := func() *DeliveryStore {
				db, err := sql.Open(driver, dsn)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { db.Close() })
				if err := NewArtifactRegistry(db, driver).InitSchema(ctx); err != nil {
					t.Fatal(err)
				}
				r := NewDeliveryStore(db, driver)
				if err := r.InitSchema(ctx); err != nil {
					t.Fatal(err)
				}
				return r
			}
			r := open()
			art := NewArtifactRegistry(r.db, driver)
			receipt := registerArtifacts(t, art, testRegistration())
			target := d.Target{App: "app", Environment: "stage", Resource: "server"}
			now := time.Now().UTC()
			create := func(key string) d.Order {
				req := d.Request{Key: key, Target: target, Mode: d.DeployOnly, Config: "c1", Selections: []d.Selection{{Input: "server", OriginID: receipt.Results[0].OriginID}}}
				o, err := r.Create(ctx, d.Order{Request: req, State: d.Created, ID: artifactID("order"), Owner: "actor", CreatedAt: now, UpdatedAt: now, Version: 1})
				if err != nil {
					t.Fatal(err)
				}
				return o
			}
			save := func(o d.Order, state d.State) d.Order {
				o.State = state
				next, err := r.Save(ctx, o)
				if err != nil {
					t.Fatal(err)
				}
				return next
			}
			a := create("a")
			notice := d.Notice{App: "app", Order: a.ID, Event: "created", Channel: "audit"}
			if _, claimed, err := r.ClaimNotice(ctx, notice); err != nil || !claimed {
				t.Fatal(err)
			}
			if err := r.FinishNotice(ctx, notice, d.Unconfirmed); err != nil {
				t.Fatal(err)
			}
			if err := r.db.Close(); err != nil {
				t.Fatal(err)
			}
			r = open()
			if result, claimed, err := r.ClaimNotice(ctx, notice); err != nil || claimed || result != d.Unconfirmed {
				t.Fatal("notice replay", result, err)
			}
			if replay := create("a"); replay.ID != a.ID {
				t.Fatal("duplicate after reopen")
			}
			art = NewArtifactRegistry(r.db, driver)
			o, err := art.GetOrigin(ctx, "app", receipt.Results[0].OriginID)
			if err != nil {
				t.Fatal(err)
			}
			input := d.Input{Name: "server", Kind: o.Output.Kind}
			pin, err := d.PinOrigin("app", input, o)
			if err != nil {
				t.Fatal(err)
			}
			pending := func(o d.Order) d.Order {
				o.Deployment = artifactID("deployment")
				o.State = d.Pending
				o.Snapshot = d.Snapshot{Rules: d.Rules{Target: target, Config: "c1", Inputs: []d.Input{input}}, Pins: []d.Pin{pin}}
				o.Fingerprint = o.Snapshot.Fingerprint(o.ID)
				return o
			}
			bad := pending(a)
			bad.Snapshot.Pins = append(bad.Snapshot.Pins, pin)
			bad.Fingerprint = bad.Snapshot.Fingerprint(bad.ID)
			if _, err := r.Save(ctx, bad); err == nil {
				t.Fatal("partial write")
			}
			var n int
			if err := r.db.QueryRow("SELECT COUNT(*) FROM delivery_input").Scan(&n); err != nil || n != 0 {
				t.Fatal(n, err)
			}
			approve := func(o d.Order) d.Order {
				o = save(pending(o), d.Pending)
				o.Approver = "reviewer"
				return save(o, d.Approved)
			}
			a = approve(a)
			var wins atomic.Int32
			var wg sync.WaitGroup
			for range 8 {
				wg.Go(func() {
					attempt := a
					attempt.State = d.Submitting
					if _, err := r.Save(ctx, attempt); err == nil {
						wins.Add(1)
					} else if !errors.Is(err, d.ErrConflict) {
						t.Error(err)
					}
				})
			}
			wg.Wait()
			if wins.Load() != 1 {
				t.Fatal(wins.Load())
			}
			stale, err := r.Get(ctx, "app", a.ID)
			if err != nil {
				t.Fatal(err)
			}
			save(stale, d.Succeeded)
			b := save(approve(create("b")), d.Submitting)
			save(b, d.Failed)
			stale.State = d.Failed
			if _, err := r.Save(ctx, stale); !errors.Is(err, d.ErrConflict) {
				t.Fatal(err)
			}
			r.db.Close()
			r = open()
			env, err := r.Environment(ctx, target)
			if err != nil || env.Desired.Order.ID != b.ID || env.LastSuccess.Order.ID != a.ID {
				t.Fatal(env, err)
			}
			items, err := r.History(ctx, target, 0, 10)
			if err != nil || len(items) != 2 || items[0].Generation != 2 || items[1].Order.ID != a.ID {
				t.Fatal(items, err)
			}
		})
	}
}
