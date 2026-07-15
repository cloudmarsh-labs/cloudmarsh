package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestKubernetesEventSyncContextStaysUsableDuringShutdownDrain(t *testing.T) {
	parent, cancelParent := context.WithCancel(context.Background())
	cancelParent()
	drainCtx, cancelDrain := kubernetesEventSyncContext(parent)
	defer cancelDrain()
	if err := drainCtx.Err(); err != nil {
		t.Fatalf("kubernetesEventSyncContext() is already canceled: %v", err)
	}
}

func TestStatusFromCronTriggerKeepsLatestCompletedJobRunning(t *testing.T) {
	finishedAt := time.Now()
	status := statusFromCronTrigger(CronTriggeredJob{
		TriggeredAt: finishedAt.Add(-time.Minute),
		FinishedAt:  &finishedAt,
	}, true)
	if status != domain.JobRunStatusRunning {
		t.Fatalf("statusFromCronTrigger() = %q, want %q", status, domain.JobRunStatusRunning)
	}
}

func TestStatusFromCronTriggerMarksHistoricalCompletedJobAsSuccess(t *testing.T) {
	finishedAt := time.Now()
	status := statusFromCronTrigger(CronTriggeredJob{
		TriggeredAt: finishedAt.Add(-time.Minute),
		FinishedAt:  &finishedAt,
	}, false)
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

func TestShouldApplyObservedToRunAllowsTerminalFinishedAfterTrigger(t *testing.T) {
	triggeredAt := time.Now()
	finishedAt := triggeredAt.Add(5 * time.Minute)
	run := domain.JobRun{
		RunKey:      manualRunKey("rel-terminal"),
		TriggeredAt: triggeredAt,
	}
	observed := &FlinkObservedJob{
		JobID:      "job-terminal",
		State:      "FINISHED",
		FinishedAt: &finishedAt,
	}

	if !shouldApplyObservedToRun(run, observed) {
		t.Fatalf("shouldApplyObservedToRun() = false, want true for terminal job finished after trigger")
	}
}

func TestShouldApplyObservedToRunRejectsTerminalFinishedBeforeTrigger(t *testing.T) {
	triggeredAt := time.Now()
	finishedAt := triggeredAt.Add(-3 * time.Minute)
	run := domain.JobRun{
		RunKey:      manualRunKey("rel-old-terminal"),
		TriggeredAt: triggeredAt,
	}
	observed := &FlinkObservedJob{
		JobID:      "old-terminal",
		State:      "FINISHED",
		FinishedAt: &finishedAt,
	}

	if shouldApplyObservedToRun(run, observed) {
		t.Fatalf("shouldApplyObservedToRun() = true, want false for terminal job finished before trigger")
	}
}

func TestShouldContinueObservingManualRunKeepsRecentFailedRun(t *testing.T) {
	run := &domain.JobRun{
		RunKey:      manualRunKey("rel-recent-failed"),
		Status:      domain.JobRunStatusFailed,
		TriggeredAt: time.Now().Add(-5 * time.Minute),
	}

	if !shouldContinueObservingManualRun(run) {
		t.Fatal("shouldContinueObservingManualRun() = false, want true for recent failed manual run")
	}
}

func TestShouldContinueObservingManualRunStopsOldFailedRun(t *testing.T) {
	run := &domain.JobRun{
		RunKey:      manualRunKey("rel-old-failed"),
		Status:      domain.JobRunStatusFailed,
		TriggeredAt: time.Now().Add(-manualDeployingTimeout - time.Minute),
	}

	if shouldContinueObservingManualRun(run) {
		t.Fatal("shouldContinueObservingManualRun() = true, want false for expired failed manual run")
	}
}

func TestShouldMergeObservedIntoCronRunAllowsFlinkSuccessToCorrectFailedTrigger(t *testing.T) {
	triggeredAt := time.Now()
	observedStartedAt := triggeredAt.Add(30 * time.Second)
	trigger := CronTriggeredJob{
		Name:        scheduledRunKey("job-sync", triggeredAt),
		TriggeredAt: triggeredAt,
		Failed:      true,
	}
	observed := &FlinkObservedJob{
		JobID:     "job-success",
		State:     "FINISHED",
		StartedAt: &observedStartedAt,
	}

	if !shouldMergeObservedIntoCronRun(trigger, observed, nil) {
		t.Fatal("shouldMergeObservedIntoCronRun() = false, want true when Flink success matches failed trigger")
	}
}

func TestPreferObservedFlinkJobKeepsNewerRESTObservation(t *testing.T) {
	restStartedAt := time.Date(2026, 7, 4, 10, 0, 0, 0, time.UTC)
	restFinishedAt := restStartedAt.Add(2 * time.Minute)
	deploymentStartedAt := restStartedAt.Add(-20 * time.Minute)
	deploymentFinishedAt := deploymentStartedAt.Add(time.Minute)

	restObserved := &FlinkObservedJob{
		JobID:      "job-success",
		JobName:    "sync-success",
		State:      "FINISHED",
		StartedAt:  &restStartedAt,
		FinishedAt: &restFinishedAt,
	}
	deploymentObserved := &FlinkObservedJob{
		JobID:        "job-old-failed",
		JobName:      "sync-old",
		State:        "FAILED",
		StartedAt:    &deploymentStartedAt,
		FinishedAt:   &deploymentFinishedAt,
		ErrorSummary: "old failure",
	}

	selected := preferObservedFlinkJob(restObserved, deploymentObserved)
	if selected == nil {
		t.Fatal("preferObservedFlinkJob() = nil, want REST observation")
	}
	if selected.JobID != restObserved.JobID || selected.State != restObserved.State {
		t.Fatalf("preferObservedFlinkJob() = %+v, want latest REST observation %+v", selected, restObserved)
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

func TestFormatPodEventProducesCompactDiagnosisLine(t *testing.T) {
	at := metav1.NewTime(time.Date(2026, 4, 30, 10, 11, 12, 0, time.UTC))
	line := formatPodEvent(corev1.Event{
		Type:          corev1.EventTypeWarning,
		Reason:        "FailedMount",
		Message:       "MountVolume.SetUp failed\nconfigmap not found",
		Count:         2,
		LastTimestamp: at,
	})

	want := "time=2026-04-30T10:11:12Z type=Warning reason=FailedMount count=2 message=MountVolume.SetUp failed configmap not found"
	if !strings.Contains(line, want) {
		t.Fatalf("formatPodEvent() = %q, want to contain %q", line, want)
	}
}
