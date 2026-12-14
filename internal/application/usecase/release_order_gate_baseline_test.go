package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	domain "gos/internal/domain/release"
)

func TestReleaseOrderScheduleDecisionBaseline(t *testing.T) {
	for _, action := range []string{"reject", "cancel_after_approval"} {
		t.Run(action, func(t *testing.T) {
			ctx := context.Background()
			manager, repo := newReleaseOrderManagerForCancelTest(t)
			now := time.Date(2026, 5, 2, 10, 0, 0, 0, time.UTC)
			manager.now = func() time.Time { return now }
			createScheduleTemplate(t, repo, ctx, now, true, []string{"reviewer"})
			order := testReleaseOrder("gate", "RO-GATE", domain.OrderStatusPending, now)
			order.TemplateID = "rt-schedule"
			cd := testReleaseExecution(order.ID, "cd", domain.PipelineScopeCD, domain.ExecutionStatusPending, now)
			if err := repo.Create(ctx, order, []domain.ReleaseOrderExecution{cd}, nil, nil); err != nil {
				t.Fatal(err)
			}
			due := now.Add(time.Hour)
			s, err := manager.CreateSchedule(ctx, order.ID, CreateReleaseOrderScheduleInput{
				ScheduleMode: domain.ScheduleModeDeploy, DeployScheduledAt: &due, CreatorUserID: "owner", CreatorName: "Owner",
			})
			if err != nil {
				t.Fatal(err)
			}
			approve := func(user string) error {
				_, err := manager.ApproveSchedule(ctx, s.ID, user, user, "ok")
				return err
			}
			if err := approve("outsider"); !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("non-approver error = %v", err)
			}
			wantStatus := domain.ScheduleStatusRejected
			wantDecision := domain.ReleaseOrderApprovalActionReject
			if action == "reject" {
				if _, err := manager.RejectSchedule(ctx, s.ID, "reviewer", "Reviewer", "hold"); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := approve("reviewer"); err != nil {
					t.Fatal(err)
				}
				if err := approve("reviewer"); !errors.Is(err, ErrInvalidStatus) {
					t.Fatalf("duplicate approval error = %v", err)
				}
				if _, err := manager.CancelSchedule(ctx, s.ID, "Owner"); err != nil {
					t.Fatal(err)
				}
				wantStatus = domain.ScheduleStatusCancelled
				wantDecision = domain.ReleaseOrderApprovalActionApprove
			}
			if err := approve("reviewer"); !errors.Is(err, ErrInvalidStatus) {
				t.Fatalf("late approval error = %v", err)
			}
			now = due.Add(time.Minute)
			output, err := manager.RunDueSchedules(ctx, 10)
			if err != nil || output.Scanned != 0 || output.Dispatched != 0 {
				t.Fatalf("due scan = %+v, err = %v", output, err)
			}
			saved, err := manager.GetScheduleByID(ctx, s.ID)
			if err != nil || saved.Status != wantStatus {
				t.Fatalf("status = %s, want %s; err = %v", saved.Status, wantStatus, err)
			}
			records, err := manager.ListScheduleApprovalRecords(ctx, s.ID)
			if err != nil || len(records) != 2 {
				t.Fatalf("approval record count = %d, want 2; err = %v", len(records), err)
			}
			decisions := 0
			for _, record := range records {
				if record.OperatorUserID == "reviewer" && record.Action == wantDecision {
					decisions++
				}
			}
			if decisions != 1 {
				t.Fatalf("decisions = %d, want 1", decisions)
			}
		})
	}
}
