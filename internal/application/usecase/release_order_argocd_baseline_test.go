package usecase

import (
	"context"
	"testing"
	"time"

	argocddomain "gos/internal/domain/argocdapp"
	pipelinedomain "gos/internal/domain/pipeline"
	domain "gos/internal/domain/release"
)

type baselineArgoInstances struct{ argocddomain.Repository }

func (baselineArgoInstances) ResolveInstanceByEnv(context.Context, string) (argocddomain.Instance, error) {
	return argocddomain.Instance{ID: "demo"}, nil
}

type baselineArgoClient struct {
	recordingArgoCDClient
	snapshot argoCDApplicationSnapshotAdapter
}

func (c *baselineArgoClient) Build(argocddomain.Instance) ArgoCDApplicationClient { return c }
func (c *baselineArgoClient) GetApplication(context.Context, string) (ArgoCDApplicationSnapshot, error) {
	return c.snapshot, nil
}

type baselineArgoBindings struct{ segmentedReleasePipelineRepo }

func (baselineArgoBindings) GetBindingByID(context.Context, string) (pipelinedomain.PipelineBinding, error) {
	return pipelinedomain.PipelineBinding{ID: "binding-cd", Provider: pipelinedomain.ProviderArgoCD, ExternalRef: "demo"}, nil
}

// 仅描述旧顺序：旧 Healthy 与失败的操作冲突时，v2 不能照搬这里的成功判定。
func TestArgoHealthBaseline(t *testing.T) {
	for _, tc := range []struct {
		name                string
		step                domain.StepStatus
		sync, health, phase string
		want                domain.ExecutionStatus
	}{
		{"before sync", domain.StepStatusPending, "Synced", "Healthy", "Succeeded", domain.ExecutionStatusRunning},
		{"still running", domain.StepStatusSuccess, "Synced", "Healthy", "Running", domain.ExecutionStatusRunning},
		{"confirmed", domain.StepStatusSuccess, "Synced", "Healthy", "Succeeded", domain.ExecutionStatusSuccess},
		{"degraded", domain.StepStatusSuccess, "OutOfSync", "Degraded", "Failed", domain.ExecutionStatusFailed},
		{"contradictory phase", domain.StepStatusSuccess, "Synced", "Healthy", "Failed", domain.ExecutionStatusSuccess},
		{"missing sync status", domain.StepStatusSuccess, "", "Healthy", "", domain.ExecutionStatusSuccess},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			manager, repo := newReleaseOrderManagerForCancelTest(t)
			now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
			createScheduleTemplate(t, repo, ctx, now, false, nil)
			order := testReleaseOrder("ro-argo", "RO-ARGO", domain.OrderStatusDeploying, now)
			order.TemplateID = "rt-schedule"
			exec := testReleaseExecution(order.ID, "cd", domain.PipelineScopeCD, domain.ExecutionStatusRunning, now)
			exec.Provider = string(pipelinedomain.ProviderArgoCD)
			steps := []domain.ReleaseOrderStep{
				testReleaseStep(order.ID, "sync", domain.StepScopeCD, "cd:argocd_sync", tc.step, 1, now),
				testReleaseStep(order.ID, "health", domain.StepScopeCD, "cd:health_check", domain.StepStatusRunning, 2, now),
				testReleaseStep(order.ID, "finish", domain.StepScopeGlobal, "global:release_finish", domain.StepStatusPending, 3, now),
			}
			if err := repo.Create(ctx, order, []domain.ReleaseOrderExecution{exec}, nil, steps); err != nil {
				t.Fatal(err)
			}
			manager.pipelineRepo = baselineArgoBindings{}
			manager.argocdRepo = baselineArgoInstances{}
			client := &baselineArgoClient{snapshot: argoCDApplicationSnapshotAdapter{Name: "demo", SyncStatus: tc.sync, HealthStatus: tc.health, OperationPhase: tc.phase}}
			manager.argocdFactory = client
			tracker := NewTrackReleaseExecution(manager, nil)
			if err := tracker.SyncOrder(ctx, order.ID); err != nil {
				t.Fatal(err)
			}
			got, err := repo.GetExecutionByScope(ctx, order.ID, domain.PipelineScopeCD)
			if err != nil || got.Status != tc.want || len(client.syncs) != 0 {
				t.Fatalf("got %s, want %s, syncs=%d err=%v", got.Status, tc.want, len(client.syncs), err)
			}
		})
	}
}
