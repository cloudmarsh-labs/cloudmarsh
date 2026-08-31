package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"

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

func TestSaveJobRunRejectsLateRunningAfterSuccess(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repository := store.NewRepository(db)
	triggeredAt := time.Now().Add(-time.Minute)
	finishedAt := time.Now()
	runKey := manualRunKey("rel-terminal-guard")

	succeeded, err := repository.SaveJobRun(domain.JobRun{
		ID:          "run-terminal-guard",
		JobID:       "job-terminal-guard",
		TenantID:    "tenant-backfill-test",
		RunKey:      runKey,
		Status:      domain.JobRunStatusSuccess,
		TriggeredAt: triggeredAt,
		FinishedAt:  &finishedAt,
		CreatedAt:   triggeredAt,
		UpdatedAt:   finishedAt,
	})
	if err != nil {
		t.Fatalf("SaveJobRun(success) error = %v", err)
	}

	lateAt := finishedAt.Add(time.Second)
	saved, err := repository.SaveJobRun(domain.JobRun{
		ID:          "run-terminal-guard-late",
		JobID:       succeeded.JobID,
		TenantID:    succeeded.TenantID,
		RunKey:      runKey,
		Status:      domain.JobRunStatusRunning,
		TriggeredAt: lateAt,
		StartedAt:   &lateAt,
		CreatedAt:   lateAt,
		UpdatedAt:   lateAt,
	})
	if err != nil {
		t.Fatalf("SaveJobRun(late running) error = %v", err)
	}
	if saved.Status != domain.JobRunStatusSuccess || saved.FinishedAt == nil {
		t.Fatalf("late running regressed terminal JobRun: %+v", saved)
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

func TestShouldApplyObservedToManualRunRejectsPreviousJobDuringRestart(t *testing.T) {
	triggeredAt := time.Now()
	previousStartedAt := triggeredAt.Add(-time.Minute)
	releaseID := "rel-1781760000123456789"
	run := domain.JobRun{
		RunKey:      manualRunKey(releaseID),
		TriggeredAt: triggeredAt,
	}
	observed := &FlinkObservedJob{
		JobID:     "previous-job",
		State:     "FINISHED",
		StartedAt: &previousStartedAt,
	}
	deployment := reconciledReleaseObservation(releaseID, 12)

	if shouldApplyObservedToManualRun(run, observed, deployment) {
		t.Fatal("shouldApplyObservedToManualRun() = true, want false for previous Flink job")
	}
}

func TestShouldApplyObservedToManualRunWaitsForCurrentGeneration(t *testing.T) {
	triggeredAt := time.Now()
	startedAt := triggeredAt.Add(time.Minute)
	releaseID := "rel-1781760000123456789"
	run := domain.JobRun{
		RunKey:      manualRunKey(releaseID),
		TriggeredAt: triggeredAt,
	}
	observed := &FlinkObservedJob{
		JobID:     "current-job",
		State:     "RUNNING",
		StartedAt: &startedAt,
	}
	deployment := reconciledReleaseObservation(releaseID, 12)
	deployment.ObservedGeneration = 11

	if shouldApplyObservedToManualRun(run, observed, deployment) {
		t.Fatal("shouldApplyObservedToManualRun() = true, want false before current generation is observed")
	}
}

func TestShouldApplyObservedToManualRunRequiresCurrentReleaseIdentity(t *testing.T) {
	triggeredAt := time.Now()
	startedAt := triggeredAt.Add(time.Minute)
	releaseID := "rel-1781760000123456789"
	run := domain.JobRun{
		RunKey:      manualRunKey(releaseID),
		TriggeredAt: triggeredAt,
	}
	observed := &FlinkObservedJob{
		JobID:     "current-job",
		State:     "RUNNING",
		StartedAt: &startedAt,
	}

	wrongRelease := reconciledReleaseObservation("rel-previous", 12)
	if shouldApplyObservedToManualRun(run, observed, wrongRelease) {
		t.Fatal("shouldApplyObservedToManualRun() = true, want false for previous release marker")
	}

	wrongNonce := reconciledReleaseObservation(releaseID, 12)
	wrongNonce.RestartNonce++
	if shouldApplyObservedToManualRun(run, observed, wrongNonce) {
		t.Fatal("shouldApplyObservedToManualRun() = true, want false for different restart nonce")
	}
}

func TestShouldApplyObservedToManualRunBindsCurrentJob(t *testing.T) {
	triggeredAt := time.Now()
	startedAt := triggeredAt.Add(time.Minute)
	releaseID := "rel-1781760000123456789"
	run := domain.JobRun{
		RunKey:      manualRunKey(releaseID),
		TriggeredAt: triggeredAt,
	}
	observed := &FlinkObservedJob{
		JobID:     "current-job",
		State:     "RUNNING",
		StartedAt: &startedAt,
	}

	if !shouldApplyObservedToManualRun(run, observed, reconciledReleaseObservation(releaseID, 12)) {
		t.Fatal("shouldApplyObservedToManualRun() = false, want true for current reconciled Flink job")
	}
}

func TestShouldApplyObservedToManualRunAcceptsFastCurrentJobCompletion(t *testing.T) {
	triggeredAt := time.Now()
	startedAt := triggeredAt.Add(10 * time.Second)
	finishedAt := startedAt.Add(time.Second)
	releaseID := "rel-1781760000123456789"
	run := domain.JobRun{
		RunKey:      manualRunKey(releaseID),
		TriggeredAt: triggeredAt,
	}
	observed := &FlinkObservedJob{
		JobID:      "fast-current-job",
		State:      "FINISHED",
		StartedAt:  &startedAt,
		FinishedAt: &finishedAt,
	}

	if !shouldApplyObservedToManualRun(run, observed, reconciledReleaseObservation(releaseID, 12)) {
		t.Fatal("shouldApplyObservedToManualRun() = false, want true for current job that completed before RUNNING was observed")
	}
}

func TestShouldApplyObservedToManualRunKeepsBoundJobIdentity(t *testing.T) {
	triggeredAt := time.Now()
	releaseID := "rel-1781760000123456789"
	run := domain.JobRun{
		RunKey:      manualRunKey(releaseID),
		TriggeredAt: triggeredAt,
		FlinkJobID:  "current-job",
	}
	deployment := reconciledReleaseObservation(releaseID, 12)

	if !shouldApplyObservedToManualRun(run, &FlinkObservedJob{JobID: "current-job", State: "FINISHED"}, deployment) {
		t.Fatal("shouldApplyObservedToManualRun() = false, want true for bound Flink job")
	}
	if shouldApplyObservedToManualRun(run, &FlinkObservedJob{JobID: "different-job", State: "RUNNING"}, deployment) {
		t.Fatal("shouldApplyObservedToManualRun() = true, want false for different Flink job")
	}
}

func reconciledReleaseObservation(releaseID string, generation int64) *FlinkDeploymentObservation {
	return &FlinkDeploymentObservation{
		ReleaseID:          releaseID,
		RestartNonce:       flinkDeploymentReleaseNonce(releaseID),
		Generation:         generation,
		ObservedGeneration: generation,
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

func TestShouldNotifyScheduledFailureOnlyForLatestRun(t *testing.T) {
	failed := domain.JobRun{Status: domain.JobRunStatusFailed}
	running := domain.JobRun{Status: domain.JobRunStatusRunning}

	if !shouldNotifyScheduledFailure(0, failed, nil) {
		t.Fatal("latest newly failed run should notify")
	}
	if shouldNotifyScheduledFailure(1, failed, nil) {
		t.Fatal("historical failed run must not notify")
	}
	if shouldNotifyScheduledFailure(0, failed, &failed) {
		t.Fatal("already failed latest run must not notify again")
	}
	if shouldNotifyScheduledFailure(0, running, nil) {
		t.Fatal("latest non-failed run must not notify")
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
