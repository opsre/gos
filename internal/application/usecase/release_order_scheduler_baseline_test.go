package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	domain "gos/internal/domain/release"
)

// 只拦截外部提交成功后的队列地址写入，不影响之前的 SQL 认领。
type lostQueueWrite struct{ domain.Repository }

var errQueueWrite = errors.New("simulated queue reference write failure")

func (r lostQueueWrite) UpdateExecutionByScope(ctx context.Context, id string, scope domain.PipelineScope, in domain.ExecutionUpdateInput) (domain.ReleaseOrderExecution, error) {
	if in.QueueURL != "" {
		return domain.ReleaseOrderExecution{}, errQueueWrite
	}
	return r.Repository.UpdateExecutionByScope(ctx, id, scope, in)
}

func TestSchedulerBaselineRestart(t *testing.T) {
	for _, tc := range []struct {
		name      string
		loseQueue bool
	}{
		{"saved queue resumes", false},
		{"submitted but queue write failed", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			f := newBaselineRelease(t, domain.PipelineScopeCD)
			repo := f.repo
			if tc.loseQueue {
				f.repo = lostQueueWrite{repo}
			}
			if _, err := f.Execute(ctx, f.order.ID, "tester", "tester"); err != nil {
				t.Fatal(err)
			}
			if _, err := f.Execute(ctx, f.order.ID, "tester", "tester"); err == nil {
				t.Fatal("second dispatch was accepted")
			}
			err := f.tracker.SyncOrder(ctx, f.order.ID)
			if (tc.loseQueue && !errors.Is(err, errQueueWrite)) || (!tc.loseQueue && err != nil) {
				t.Fatalf("unexpected first sync result: %v", err)
			}
			exec, err := repo.GetExecutionByScope(ctx, f.order.ID, domain.PipelineScopeCD)
			if err != nil || exec.Status != domain.ExecutionStatusRunning || (exec.QueueURL == "") != tc.loseQueue || len(f.jobs.jobs) != 1 {
				t.Fatalf("after submit: status=%s queue=%q jobs=%v err=%v", exec.Status, exec.QueueURL, f.jobs.jobs, err)
			}
			// 用新管理器及跟踪器扫描同一 SQLite 库，不复用任何订单内存锁。
			manager := NewReleaseOrderManager(repo, nil, baselinePipelines{}, nil, nil, nil, f.jobs, nil, nil, nil, nil, nil, nil, nil)
			manager.now = f.now
			tracker := NewTrackReleaseExecution(manager, f.jobs)
			tracker.now = f.now
			scan := func(after time.Duration, want domain.OrderStatus) {
				t.Helper()
				f.clock = f.order.CreatedAt.Add(after)
				out, err := tracker.Execute(ctx)
				if err != nil || out.FailedOrders != 0 {
					t.Fatalf("scan: %+v err=%v", out, err)
				}
				order, err := repo.GetByID(ctx, f.order.ID)
				if err != nil || order.Status != want || len(f.jobs.jobs) != 1 {
					t.Fatalf("after %s: order=%s jobs=%v err=%v", after, order.Status, f.jobs.jobs, err)
				}
			}
			if tc.loseQueue {
				scan(119*time.Second, domain.OrderStatusDeploying)
				scan(120*time.Second, domain.OrderStatusFailed)
				scan(121*time.Second, domain.OrderStatusFailed)
			} else {
				scan(time.Second, domain.OrderStatusSuccess)
				scan(2*time.Second, domain.OrderStatusSuccess)
			}
		})
	}
}

type uncertainJenkins struct {
	*baselineJenkins
	timeout    bool
	abortCalls int
}

func (j *uncertainJenkins) TriggerBuild(ctx context.Context, job string, params map[string]string) (string, error) {
	queue, err := j.baselineJenkins.TriggerBuild(ctx, job, params)
	if j.timeout {
		return "", context.DeadlineExceeded
	}
	return queue, err
}

func (j *uncertainJenkins) AbortQueueItem(context.Context, string) error {
	j.abortCalls++
	return context.DeadlineExceeded
}

func TestSchedulerBaselineUnconfirmedExternalOutcome(t *testing.T) {
	for _, op := range []string{"submit timeout", "abort timeout"} {
		t.Run(op, func(t *testing.T) {
			ctx := t.Context()
			f := newBaselineRelease(t, domain.PipelineScopeCD)
			client := &uncertainJenkins{baselineJenkins: f.jobs, timeout: op == "submit timeout"}
			f.jenkins = client
			if _, err := f.Execute(ctx, f.order.ID, "tester", "tester"); err != nil {
				t.Fatal(err)
			}
			err := f.tracker.SyncOrder(ctx, f.order.ID)
			wantOrder, wantExec := domain.OrderStatusFailed, domain.ExecutionStatusFailed
			if client.timeout {
				if err == nil {
					t.Fatal("expected a submit error")
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if _, err := f.Cancel(ctx, f.order.ID); err != nil || client.abortCalls != 1 {
					t.Fatalf("abort calls=%d err=%v", client.abortCalls, err)
				}
				wantOrder, wantExec = domain.OrderStatusCancelled, domain.ExecutionStatusCancelled
			}
			if err := f.tracker.SyncOrder(ctx, f.order.ID); err != nil {
				t.Fatal(err)
			}
			order, err := f.repo.GetByID(ctx, f.order.ID)
			if err != nil || order.Status != wantOrder || len(f.jobs.jobs) != 1 {
				t.Fatalf("order=%s jobs=%v err=%v", order.Status, f.jobs.jobs, err)
			}
			exec, err := f.repo.GetExecutionByScope(ctx, f.order.ID, domain.PipelineScopeCD)
			if err != nil || exec.Status != wantExec {
				t.Fatalf("execution=%s err=%v", exec.Status, err)
			}
		})
	}
}
