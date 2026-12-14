package sqlrepo

import (
	"context"
	"database/sql"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	mysql "github.com/go-sql-driver/mysql"
	"gos/internal/domain/artifact"
)

func TestArtifactRegistry(t *testing.T) {
	for _, driver := range []string{"sqlite", "mysql"} {
		t.Run(driver, func(t *testing.T) {
			dsn := artifactTestDSN(t, driver)
			open := func() *ArtifactRegistry {
				db, err := sql.Open(driver, dsn)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = db.Close() })
				db.SetMaxOpenConns(8)
				repo := NewArtifactRegistry(db, driver)
				if err := repo.InitSchema(t.Context()); err != nil {
					t.Fatal(err)
				}
				return repo
			}
			r := open()
			if err := r.InitSchema(t.Context()); err != nil {
				t.Fatal(err)
			}
			req := testRegistration()
			got := registerArtifacts(t, r, req)
			if len(got.Results) != 2 || got.Results[0].Name != "image" || got.Results[1].Name != "jar" || got.Results[0].ArtifactID == got.Results[1].ArtifactID {
				t.Fatal(got)
			}
			for _, out := range got.Results {
				if out.State != artifact.Pending || out.ArtifactID == "" || out.OriginID == "" || out.LocationID == "" {
					t.Fatal(out)
				}
				orig, err := r.GetOrigin(t.Context(), req.ApplicationID, out.OriginID)
				if err != nil || orig.Source != req.Source || orig.ActorID != req.ActorID || orig.Output.Name != out.Name || orig.CreatedAt.IsZero() {
					t.Fatalf("origin: %+v err=%v", orig, err)
				}
				if _, err := r.GetOrigin(t.Context(), "other", out.OriginID); !errors.Is(err, artifact.ErrNotFound) {
					t.Fatalf("cross-app read: %v", err)
				}
			}
			if err := r.db.Close(); err != nil {
				t.Fatal(err)
			}
			r = open()
			slices.Reverse(req.Outputs)
			if repeated := registerArtifacts(t, r, req); !reflect.DeepEqual(repeated, got) {
				t.Fatalf("replay changed receipt: %+v", repeated)
			}
			req.RequestKey = "same-source"
			if repeated := registerArtifacts(t, r, req); !reflect.DeepEqual(repeated.Results, got.Results) {
				t.Fatal("new key duplicated outputs")
			}
			checkRegistryRows(t, r, [5]int{2, 2, 2, 2, 2})

			t.Run("atomic-conflict", func(t *testing.T) { testRegistryConflict(t, r) })
			t.Run("concurrent-replay", func(t *testing.T) { testRegistryConcurrent(t, r) })
			t.Run("competing-declarations", func(t *testing.T) { testCompetingDeclarations(t, r) })
			t.Run("source-isolation", func(t *testing.T) { testRegistrySources(t, r, got) })
			t.Run("moving-tag", func(t *testing.T) { testMovingTag(t, r) })
			t.Run("replaced-object", func(t *testing.T) { testReplacedObject(t, r) })
			t.Run("check-history", func(t *testing.T) {
				id := got.Results[0].OriginID
				initial, err := r.CurrentCheck(t.Context(), "app", id)
				if err != nil || initial.State != artifact.Pending {
					t.Fatal(initial, err)
				}
				check := artifact.Check{OriginID: id, LocationID: initial.LocationID, CheckedBy: "verifier", State: artifact.Mismatch, ObservedSHA256: strings.Repeat("a", 64), ObservedSize: 52}
				saved, err := r.AppendCheck(t.Context(), "app", initial.ID, check)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := r.AppendCheck(t.Context(), "app", initial.ID, check); !errors.Is(err, artifact.ErrConflict) {
					t.Fatal(err)
				}
				got, err := r.CurrentCheck(t.Context(), "app", id)
				if err != nil || saved != got {
					t.Fatal(saved, got, err)
				}
			})
		})
	}
}

// Only create/drop a random database on an explicitly configured loopback test server.
func artifactTestDSN(t *testing.T, driver string) string {
	t.Helper()
	if driver == "sqlite" {
		return filepath.Join(t.TempDir(), "test.db") + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(2000)"
	}
	raw := os.Getenv("GOS_ARTIFACT_TEST_MYSQL_DSN")
	if raw == "" {
		t.Skip("set GOS_ARTIFACT_TEST_MYSQL_DSN to run against an isolated local MySQL instance")
	}
	cfg, err := mysql.ParseDSN(raw)
	if err != nil {
		t.Fatal("invalid test DSN")
	}
	host, _, err := net.SplitHostPort(cfg.Addr)
	if err != nil || !net.ParseIP(host).IsLoopback() || cfg.DBName != "" || cfg.Net != "tcp" {
		t.Fatal("test DSN must use loopback TCP and no database name")
	}
	admin, err := sql.Open("mysql", raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	name := artifactID("gos_artifact_test")
	name = strings.ReplaceAll(name, "-", "_")
	if _, err := admin.ExecContext(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := admin.Exec("DROP DATABASE " + name); err != nil {
			t.Error(err)
		}
	})
	cfg.DBName = name
	return cfg.FormatDSN()
}

func testRegistration() artifact.Registration {
	return artifact.Registration{ApplicationID: "app", ActorID: "bot", RequestKey: "req", Source: artifact.Source{Kind: artifact.CI, ID: "attempt-1", Revision: "abc123"},
		Outputs: []artifact.Output{
			{Name: "image", Kind: artifact.Image, SHA256: strings.Repeat("a", 64), Location: artifact.Location{RepositoryID: "registry", Path: "shop/server"}},
			{Name: "jar", Kind: artifact.File, SHA256: strings.Repeat("a", 64), Format: "jar", Location: artifact.Location{RepositoryID: "packages", Path: "builds/应用.jar"}},
		}}
}

func registerArtifacts(t *testing.T, r *ArtifactRegistry, req artifact.Registration) artifact.Receipt {
	t.Helper()
	got, err := r.Register(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func checkRegistryRows(t *testing.T, r *ArtifactRegistry, want [5]int) {
	t.Helper()
	var got [5]int
	for i, table := range []string{"registration", "content", "location", "origin", "check"} {
		if err := r.db.QueryRow("SELECT COUNT(*) FROM artifact_" + table + " WHERE application_id='app'").Scan(&got[i]); err != nil {
			t.Fatal(err)
		}
	}
	if got != want {
		t.Fatalf("registry row counts: %v want %v", got, want)
	}
}

func testRegistryConflict(t *testing.T, r *ArtifactRegistry) {
	req := testRegistration()
	req.Outputs[1].SHA256 = strings.Repeat("b", 64)
	if _, err := r.Register(t.Context(), req); !errors.Is(err, artifact.ErrConflict) {
		t.Fatalf("same request key, different payload: %v", err)
	}
	// The first output is new. The second conflicts with a committed origin.
	req.RequestKey = "batch"
	req.Outputs[0].Name = "added"
	if _, err := r.Register(t.Context(), req); !errors.Is(err, artifact.ErrConflict) {
		t.Fatalf("same origin, different digest: %v", err)
	}
	checkRegistryRows(t, r, [5]int{2, 2, 2, 2, 2})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.Register(ctx, req); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func testRegistryConcurrent(t *testing.T, r *ArtifactRegistry) {
	req := testRegistration()
	req.RequestKey = "concurrent"
	req.Source.ID = "attempt-2"
	req.Outputs[0].SHA256 = strings.Repeat("b", 64)
	type result struct {
		receipt artifact.Receipt
		err     error
	}
	const writers = 8
	ready := make(chan struct{})
	results := make(chan result, writers)
	for range writers {
		go func() {
			<-ready
			receipt, err := r.Register(t.Context(), req)
			results <- result{receipt, err}
		}()
	}
	close(ready)
	var first artifact.Receipt
	for i := range writers {
		got := <-results
		if got.err != nil {
			t.Error(got.err)
			continue
		}
		if i == 0 {
			first = got.receipt
		}
		if !reflect.DeepEqual(got.receipt, first) {
			t.Error("inconsistent replay")
		}
	}
	checkRegistryRows(t, r, [5]int{3, 3, 3, 4, 4})
}

func testCompetingDeclarations(t *testing.T, r *ArtifactRegistry) {
	type outcome struct {
		receipt artifact.Receipt
		err     error
	}
	for _, conflict := range []bool{false, true} {
		app := "new-keys"
		if conflict {
			app = "new-keys-conflicting"
		}
		start := make(chan struct{})
		results := make(chan outcome, 2)
		for _, key := range []string{"left", "right"} {
			go func() {
				req := testRegistration()
				req.ApplicationID, req.RequestKey = app, key
				if conflict && key == "left" {
					req.Outputs[1].SHA256 = strings.Repeat("f", 64)
				}
				<-start
				receipt, err := r.Register(t.Context(), req)
				results <- outcome{receipt, err}
			}()
		}
		close(start)
		a, b := <-results, <-results
		if a.err != nil {
			a, b = b, a
		}
		if a.err != nil {
			t.Fatal(a.err)
		}
		if conflict {
			if !errors.Is(b.err, artifact.ErrConflict) {
				t.Fatalf("second writer: %v", b.err)
			}
		} else if b.err != nil || !reflect.DeepEqual(a.receipt.Results, b.receipt.Results) {
			t.Fatalf("expected shared outputs: %+v, %+v", a, b)
		}
		for _, table := range []string{"content", "location", "origin", "check"} {
			var count int
			err := r.db.QueryRow("SELECT COUNT(*) FROM artifact_"+table+" WHERE application_id=?", app).Scan(&count)
			if err != nil || count != 2 {
				t.Fatalf("table %s: count=%d, err=%v", table, count, err)
			}
		}
	}
}

func testReplacedObject(t *testing.T, r *ArtifactRegistry) {
	req := testRegistration()
	req.ApplicationID = "files"
	req.Outputs = req.Outputs[1:]
	size := int64(0)
	req.Outputs[0].SizeBytes = &size
	req.Outputs[0].Location.ObjectVersion = "first"
	old := registerArtifacts(t, r, req).Results[0]
	req.RequestKey = "r2"
	req.Source.ID = "next-attempt"
	req.Outputs[0].SHA256 = strings.Repeat("b", 64)
	req.Outputs[0].Location.ObjectVersion = "second"
	req.Outputs[0].SizeBytes = nil
	current := registerArtifacts(t, r, req).Results[0]
	if old.ArtifactID == current.ArtifactID || old.LocationID == current.LocationID {
		t.Fatal("reused replaced object")
	}
	orig, err := r.GetOrigin(t.Context(), req.ApplicationID, old.OriginID)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := orig.Output.FilePin()
	if err != nil || pin.Location.ObjectVersion != "first" || pin.SHA256 != strings.Repeat("a", 64) || pin.SizeBytes == nil || *pin.SizeBytes != 0 {
		t.Fatalf("old file pin=%+v err=%v", pin, err)
	}
}

func testMovingTag(t *testing.T, r *ArtifactRegistry) {
	req := testRegistration()
	req.ApplicationID = "tags"
	req.Outputs = req.Outputs[:1]
	req.Outputs[0].Version = "stable"
	old := registerArtifacts(t, r, req).Results[0]
	req.RequestKey = "r2"
	req.Source.ID = "next-attempt"
	req.Outputs[0].SHA256 = strings.Repeat("c", 64)
	current := registerArtifacts(t, r, req).Results[0]
	if old.ArtifactID == current.ArtifactID {
		t.Fatal("moving tag reused content")
	}
	origin, err := r.GetOrigin(t.Context(), req.ApplicationID, old.OriginID)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := origin.Output.ImagePin()
	if err != nil || pin.Reference != "shop/server@sha256:"+strings.Repeat("a", 64) {
		t.Fatalf("historical pin=%+v err=%v", pin, err)
	}
}

func testRegistrySources(t *testing.T, r *ArtifactRegistry, first artifact.Receipt) {
	req := testRegistration()
	req.Source.Kind = artifact.External
	req.RequestKey = "import-1"
	req.Outputs[0].Location.RepositoryID = "mirror"
	req.Outputs[1].SHA256 = ""
	got := registerArtifacts(t, r, req)
	a, b := got.Results[0], first.Results[0]
	if a.ArtifactID != b.ArtifactID || a.LocationID == b.LocationID || a.OriginID == b.OriginID {
		t.Fatalf("expected distinct source and location: %+v", a)
	}
	claim := got.Results[1]
	if claim.OriginID == "" || claim.ArtifactID != "" || claim.LocationID != "" || claim.State != artifact.MissingDigest {
		t.Fatal(claim)
	}
	req.ApplicationID = "App"
	other := registerArtifacts(t, r, req)
	if other.Results[0].ArtifactID == a.ArtifactID {
		t.Fatal("case-sensitive application IDs must be isolated")
	}
}
