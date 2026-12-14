package sqlrepo

import (
	"database/sql"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"gos/internal/domain/artifact"
)

// A1 exercises only independent tables; no release, pipeline or user fixture.
func TestArtifactAcceptanceA1(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			ctx := t.Context()
			db, err := sql.Open(driver, artifactTestDSN(t, driver))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			r := NewArtifactRegistry(db, driver)
			if err := r.InitSchema(ctx); err != nil {
				t.Fatal(err)
			}
			req := testRegistration()
			if err := r.BindArtifactAttempt(ctx, req.ApplicationID, req.ActorID, req.Source); err != nil {
				t.Fatal(err)
			}
			if allowed, err := r.AllowsArtifactAttempt(ctx, "app", "other", req.Source); err != nil || allowed {
				t.Fatal(allowed, err)
			}
			rec := registerArtifacts(t, r, req)
			slices.Reverse(req.Outputs)
			if again := registerArtifacts(t, r, req); !reflect.DeepEqual(rec, again) {
				t.Fatal("not idempotent")
			}
			checkRegistryRows(t, r, [5]int{1, 2, 2, 2, 2})
			for _, o := range req.Outputs {
				orig, err := r.FindOutput(ctx, req.OriginKey(o.Name))
				if err != nil || orig.Source != req.Source || orig.Output.Kind != o.Kind {
					t.Fatal(orig, err)
				}
			}
			key := req.OriginKey("image")
			ci, err := r.FindOutput(ctx, key)
			if err != nil {
				t.Fatal(err)
			}
			req.Source = artifact.Source{Kind: artifact.External, ID: req.Source.ID}
			req.RequestKey = "external"
			req.ActorID = "operator"
			registerArtifacts(t, r, req)
			ext, err := r.FindOutput(ctx, req.OriginKey("image"))
			if err != nil || ext.ArtifactID != ci.ArtifactID || ext.ID == ci.ID {
				t.Fatal(ext, err)
			}
			initial, err := r.CurrentCheck(ctx, "app", ci.ID)
			if err != nil || initial.Allows(ci, time.Now()) {
				t.Fatal(initial, err)
			}
			check := artifact.Check{OriginID: ci.ID, LocationID: ci.LocationID, State: artifact.ContentMatched, CheckedBy: "reviewer", ObservedSHA256: ci.Output.SHA256, ObservedSize: 123}
			match, err := r.AppendCheck(ctx, "app", initial.ID, check)
			if err != nil || match.Allows(ci, time.Now()) {
				t.Fatal(match, err)
			}
			check.State, check.EvidenceID, check.ExpiresAt = artifact.Verified, "proof", time.Now().UTC().Add(time.Hour)
			verified, err := r.AppendCheck(ctx, "app", match.ID, check)
			if err != nil || !verified.Allows(ci, time.Now()) || verified.Allows(ext, time.Now()) {
				t.Fatal(verified, err)
			}
			ids := []string{ci.ID, ext.ID}
			states, err := r.OriginStates(ctx, "app", ids, time.Now())
			if err != nil || states[ci.ID] != "verified" || states[ext.ID] != "pending" {
				t.Fatal(states, err)
			}
			states, err = r.OriginStates(ctx, "app", ids, check.ExpiresAt)
			if err != nil || states[ci.ID] != "expired" {
				t.Fatal(states, err)
			}
			if err := r.Disable(ctx, "other", ci.ArtifactID, "manager"); !errors.Is(err, artifact.ErrNotFound) {
				t.Fatal(err)
			}
			if err := r.Disable(ctx, "app", ci.ArtifactID, "manager"); err != nil {
				t.Fatal(err)
			}
			states, err = r.OriginStates(ctx, "app", ids, time.Now())
			if err != nil || states[ci.ID] != "disabled" || states[ext.ID] != "disabled" {
				t.Fatal(states, err)
			}
			page, err := r.ListDeclarations(ctx, "app", artifact.Filter{Kind: artifact.Image, Source: artifact.CI, Limit: 20})
			if err != nil || len(page) != 1 || page[0].ID != ci.ID {
				t.Fatal(page, err)
			}
			history, err := r.ListOrigins(ctx, "app", ci.ArtifactID, "", 20)
			if err != nil || len(history) != 2 {
				t.Fatal(history, err)
			}
		})
	}
}
