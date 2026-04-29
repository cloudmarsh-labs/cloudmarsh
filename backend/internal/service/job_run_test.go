package service

import (
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func TestStatusFromCronTriggerMarksCompletedJobAsSuccess(t *testing.T) {
	finishedAt := time.Now()
	status := statusFromCronTrigger(CronTriggeredJob{
		TriggeredAt: finishedAt.Add(-time.Minute),
		FinishedAt:  &finishedAt,
	})
	if status != domain.JobRunStatusSuccess {
		t.Fatalf("statusFromCronTrigger() = %q, want %q", status, domain.JobRunStatusSuccess)
	}
}

func TestShouldApplyObservedToRunRejectsOlderObservedJob(t *testing.T) {
	triggeredAt := time.Now()
	observedStartedAt := triggeredAt.Add(-3 * time.Minute)
	run := domain.JobRun{
		RunKey:      manualRunKey("rel-1"),
		TriggeredAt: triggeredAt,
	}
	observed := &FlinkObservedJob{
		JobID:     "old-job",
		StartedAt: &observedStartedAt,
	}

	if shouldApplyObservedToRun(run, observed) {
		t.Fatalf("shouldApplyObservedToRun() = true, want false for older observed job")
	}
}

func TestShouldApplyObservedToRunAllowsMatchedFlinkJobID(t *testing.T) {
	triggeredAt := time.Now()
	observedStartedAt := triggeredAt.Add(-10 * time.Minute)
	run := domain.JobRun{
		RunKey:      manualRunKey("rel-2"),
		TriggeredAt: triggeredAt,
		FlinkJobID:  "job-123",
	}
	observed := &FlinkObservedJob{
		JobID:     "job-123",
		StartedAt: &observedStartedAt,
	}

	if !shouldApplyObservedToRun(run, observed) {
		t.Fatalf("shouldApplyObservedToRun() = false, want true for matching flink job id")
	}
}

func TestIsActiveRunStatusIncludesDeployingAndRunning(t *testing.T) {
	activeStatuses := []domain.JobRunStatus{
		domain.JobRunStatusDeploying,
		domain.JobRunStatusRunning,
	}
	for _, status := range activeStatuses {
		if !isActiveRunStatus(status) {
			t.Fatalf("isActiveRunStatus(%q) = false, want true", status)
		}
	}

	inactiveStatuses := []domain.JobRunStatus{
		domain.JobRunStatusSuccess,
		domain.JobRunStatusFailed,
		domain.JobRunStatusCanceled,
		domain.JobRunStatusOffline,
	}
	for _, status := range inactiveStatuses {
		if isActiveRunStatus(status) {
			t.Fatalf("isActiveRunStatus(%q) = true, want false", status)
		}
	}
}
