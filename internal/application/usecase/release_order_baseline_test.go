package usecase

import (
	"context"
	"slices"
	"testing"
	"time"

	pipelinedomain "gos/internal/domain/pipeline"
	domain "gos/internal/domain/release"
)

// P0：模拟外部提交而非 HTTP 请求次数。不同 Job 可区分 CI、CD；不连接真实 Jenkins。
type baselinePipelines struct{ segmentedReleasePipelineRepo }

func (baselinePipelines) GetPipelineByID(_ context.Context, id string) (pipelinedomain.Pipeline, error) {
	return pipelinedomain.Pipeline{ID: id, JobFullName: id, Provider: pipelinedomain.ProviderJenkins, Status: pipelinedomain.StatusActive}, nil
}

type baselineJenkins struct {
	segmentedReleaseNoopJenkinsExecutor
	jobs      []string
	failedJob string
}

func (j *baselineJenkins) TriggerBuild(_ context.Context, job string, _ map[string]string) (string, error) {
	j.jobs = append(j.jobs, job)
	return "https://jenkins.invalid/queue/" + job, nil
}

func (*baselineJenkins) GetQueueItem(_ context.Context, queue string) (string, bool, string, error) {
	return queue + "/1/", false, "", nil
}

func (j *baselineJenkins) GetBuildStatus(_ context.Context, url string) (bool, string, error) {
	if url == "https://jenkins.invalid/queue/"+j.failedJob+"/1/" {
		return false, "FAILURE", nil
	}
	return false, "SUCCESS", nil
}

type baselineRelease struct {
	*ReleaseOrderManager
	order   domain.ReleaseOrder
	jobs    *baselineJenkins
	tracker *TrackReleaseExecution
	clock   time.Time
}

func newBaselineRelease(t *testing.T, scopes ...domain.PipelineScope) *baselineRelease {
	t.Helper()
	manager, repo := newReleaseOrderManagerForCancelTest(t)
	now := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	f := &baselineRelease{ReleaseOrderManager: manager, clock: now, jobs: &baselineJenkins{}}
	manager.now = func() time.Time { return f.clock }
	manager.pipelineRepo, manager.jenkins = baselinePipelines{}, f.jobs
	f.order = testReleaseOrder("ro-baseline", "RO-BASELINE", domain.OrderStatusPending, now)
	f.order.TemplateID = ""
	var executions []domain.ReleaseOrderExecution
	for _, scope := range scopes {
		executions = append(executions, testReleaseExecution(f.order.ID, "exec-"+string(scope), scope, domain.ExecutionStatusPending, now))
	}
	steps := defaultReleaseOrderSteps(f.order.ID, executions, now, "", nil, f.order.EnvCode)
	if err := repo.Create(t.Context(), f.order, executions, nil, steps); err != nil {
		t.Fatal(err)
	}
	f.tracker = NewTrackReleaseExecution(manager, f.jobs)
	f.tracker.now = manager.now
	return f
}

func TestReleaseFlowBaseline(t *testing.T) {
	const ci, cd = domain.PipelineScopeCI, domain.PipelineScopeCD
	both := []domain.PipelineScope{ci, cd}
	for _, tc := range []struct {
		name       string
		scopes     []domain.PipelineScope
		action     ReleaseOrderDispatchAction
		failedJob  string
		wantStatus domain.OrderStatus
		wantJobs   []string
	}{
		{"continuous without artifacts", both, ReleaseOrderDispatchActionExecute, "", domain.OrderStatusSuccess, []string{"pipeline-ci", "pipeline-cd"}},
		{"standalone CI", []domain.PipelineScope{ci}, ReleaseOrderDispatchActionExecute, "", domain.OrderStatusSuccess, []string{"pipeline-ci"}},
		{"standalone CD", []domain.PipelineScope{cd}, ReleaseOrderDispatchActionExecute, "", domain.OrderStatusSuccess, []string{"pipeline-cd"}},
		{"build waits for deploy", both, ReleaseOrderDispatchActionBuild, "", domain.OrderStatusBuiltWaitingDeploy, []string{"pipeline-ci"}},
		{"failed CI skips CD", both, ReleaseOrderDispatchActionExecute, "pipeline-ci", domain.OrderStatusFailed, []string{"pipeline-ci"}},
		{"failed CD", both, ReleaseOrderDispatchActionExecute, "pipeline-cd", domain.OrderStatusFailed, []string{"pipeline-ci", "pipeline-cd"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			manager := newBaselineRelease(t, tc.scopes...)
			order, repo, jobs, tracker := manager.order, manager.repo, manager.jobs, manager.tracker
			jobs.failedJob = tc.failedJob
			if _, err := manager.dispatchOrder(ctx, order.ID, tc.action, "tester", "tester"); err != nil {
				t.Fatal(err)
			}
			if len(jobs.jobs) != 0 {
				t.Fatal("dispatch must not submit synchronously")
			}
			check := func(want domain.OrderStatus, calls []string) {
				t.Helper()
				// 每次提交下一轮即返回结果。额外同步验证稳定状态不重复派发。
				for range 6 {
					if err := tracker.SyncOrder(ctx, order.ID); err != nil {
						t.Fatal(err)
					}
				}
				got, err := repo.GetByID(ctx, order.ID)
				if err != nil {
					t.Fatal(err)
				}
				if got.Status != want || !slices.Equal(calls, jobs.jobs) {
					t.Fatalf("got %s %v, want %s %v", got.Status, jobs.jobs, want, calls)
				}
			}
			check(tc.wantStatus, tc.wantJobs)
			if tc.failedJob == "pipeline-ci" {
				stored, err := repo.ListExecutions(ctx, order.ID)
				if err != nil || findExecutionByScopeAndStatus(stored, cd, domain.ExecutionStatusSkipped) == nil {
					t.Fatalf("CD should be skipped after CI failure: %v", err)
				}
			}
			if tc.wantStatus == domain.OrderStatusBuiltWaitingDeploy {
				if _, err := manager.Deploy(ctx, order.ID, "tester", "tester"); err != nil {
					t.Fatal(err)
				}
				check(domain.OrderStatusSuccess, []string{"pipeline-ci", "pipeline-cd"})
			}
			artifacts, err := manager.ListArtifactMetadata(ctx, order.ID)
			if err != nil || len(artifacts) != 0 {
				t.Fatalf("unexpected artifact metadata: count=%d err=%v", len(artifacts), err)
			}
		})
	}
}

func TestReleaseFlowBaselineScheduleAndApproval(t *testing.T) {
	for _, gate := range []string{"schedule", "approve", "reject"} {
		t.Run(gate, func(t *testing.T) {
			ctx := context.Background()
			manager := newBaselineRelease(t, domain.PipelineScopeCI, domain.PipelineScopeCD)
			order, repo, jobs, tracker := manager.order, manager.repo, manager.jobs, manager.tracker
			now := manager.clock
			if gate == "schedule" {
				due := now.Add(time.Minute)
				if err := repo.CreateSchedule(ctx, domain.ReleaseOrderSchedule{
					ID: "schedule", ScheduleNo: "SCH-1", ReleaseOrderID: order.ID, ReleaseOrderNo: order.OrderNo,
					ApplicationID: order.ApplicationID, EnvCode: order.EnvCode, ScheduleMode: domain.ScheduleModeExecute,
					ExecuteScheduledAt: &due, Status: domain.ScheduleStatusScheduled, CreatorUserID: "tester", CreatedAt: now, UpdatedAt: now,
				}); err != nil {
					t.Fatal(err)
				}
				for i, want := range []int{0, 1, 0} {
					out, err := manager.RunDueSchedules(ctx, 10)
					if err != nil || out.Dispatched != want {
						t.Fatalf("scan %d: %+v err=%v", i, out, err)
					}
					manager.clock = due
				}
			} else {
				flow, err := manager.CreateApprovalFlowDefinition(ctx, SaveApprovalFlowDefinitionInput{
					Name: "approval", Status: domain.ApprovalFlowStatusActive,
					Nodes: []domain.ApprovalFlowNode{{Code: "review", Name: "Review", Gate: domain.ApprovalFlowGateBeforeExecute, ApprovalMode: domain.TemplateApprovalModeAny, ApproverIDs: []string{"reviewer"}}},
					Links: []domain.ApprovalFlowLink{
						{FromCode: "start", ToCode: "review", ExecutionScopes: []string{"full_release"}},
						{FromCode: "review", ToCode: "end", ExecutionScopes: []string{"full_release"}},
					},
				})
				if err != nil {
					t.Fatal(err)
				}
				if err := manager.initializeApprovalFlow(ctx, order.ID, flow.ID); err != nil {
					t.Fatal(err)
				}
				updated, err := manager.Execute(ctx, order.ID, "tester", "tester")
				if err != nil || updated.Status != domain.OrderStatusPendingApproval {
					t.Fatalf("approval: %s err=%v", updated.Status, err)
				}
				if err := tracker.SyncOrder(ctx, order.ID); err != nil || len(jobs.jobs) > 0 {
					t.Fatalf("pending approval: %v err=%v", jobs.jobs, err)
				}
				_, tasks, err := manager.GetApprovalFlowInstance(ctx, order.ID)
				if err != nil || len(tasks) != 1 {
					t.Fatalf("tasks: %d err=%v", len(tasks), err)
				}
				act := manager.ApproveApprovalFlowTask
				if gate == "reject" {
					act = manager.RejectApprovalFlowTask
				}
				if _, err := act(ctx, order.ID, tasks[0].ID, "reviewer", "reviewer", "review"); err != nil {
					t.Fatal(err)
				}
			}
			if len(jobs.jobs) != 0 {
				t.Fatal("gate must not submit jobs directly")
			}
			for range 6 {
				if err := tracker.SyncOrder(ctx, order.ID); err != nil {
					t.Fatal(err)
				}
			}
			want, calls := domain.OrderStatusSuccess, []string{"pipeline-ci", "pipeline-cd"}
			if gate == "reject" {
				want, calls = domain.OrderStatusRejected, nil
			}
			stored, err := repo.GetByID(ctx, order.ID)
			if err != nil || stored.Status != want || !slices.Equal(jobs.jobs, calls) {
				t.Fatalf("got %s %v err=%v", stored.Status, jobs.jobs, err)
			}
		})
	}
}
