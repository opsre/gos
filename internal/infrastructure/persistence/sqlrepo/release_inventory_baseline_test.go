package sqlrepo

import (
	"context"
	_ "embed"
	"testing"
	"time"

	domain "gos/internal/domain/release"
)

//go:embed testdata/p0_artifact_inventory.sql
var inventorySQL string

func TestArtifactInventoryBaseline(t *testing.T) {
	for _, seeded := range []bool{false, true} {
		name := "empty"
		if seeded {
			name = "mixed"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := newTestReleaseRepository(t)
			repo.db.SetMaxOpenConns(1)
			var want [6]int
			if seeded {
				now := time.Now().UTC()
				for _, id := range []string{"first", "other"} {
					order := newTestReleaseOrder(id, "RO-"+id, "app", "dev", domain.OrderStatusSuccess, now)
					execution := domain.ReleaseOrderExecution{ID: "ci-" + id, ReleaseOrderID: id, PipelineScope: "ci", BindingID: "binding-1", CreatedAt: now, UpdatedAt: now}
					if err := repo.Create(ctx, order, []domain.ReleaseOrderExecution{execution}, nil, nil); err != nil {
						t.Fatal(err)
					}
				}
				for _, row := range []struct{ id, order, execution, algo, sum, repository string }{
					{"complete", "first", "ci-first", "sha256", "example", "repo"},
					{"no-run", "first", "", "", "example", ""},
					{"wrong-order", "first", "ci-other", "sha256", "", "repo"},
					{"orphan", "missing", "ci-missing", "", "", ""},
				} {
					_, err := repo.UpsertArtifactMetadata(ctx, domain.ReleaseOrderArtifactMetadata{
						ID: row.id, ReleaseOrderID: row.order, ExecutionID: row.execution, ArtifactURL: "https://files.invalid/" + row.id,
						ChecksumType: row.algo, Checksum: row.sum, RepositoryID: row.repository, MetadataJSON: "{}", CreatedAt: now, UpdatedAt: now,
					})
					if err != nil {
						t.Fatal(err)
					}
				}
				want = [6]int{4, 1, 1, 2, 3, 2}
			}
			if _, err := repo.db.ExecContext(ctx, "PRAGMA query_only = ON"); err != nil {
				t.Fatal(err)
			}
			var got [6]int
			if err := repo.db.QueryRowContext(ctx, inventorySQL).Scan(&got[0], &got[1], &got[2], &got[3], &got[4], &got[5]); err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Fatalf("inventory = %v, want %v", got, want)
			}
		})
	}
}
