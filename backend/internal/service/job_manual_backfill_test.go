package service

import (
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestManualBackfillCloneNameIsStableDistinctAndBounded(t *testing.T) {
	first := manualBackfillCloneName("collector_sync", "manual-backfill:instance-a")
	second := manualBackfillCloneName("collector_sync", "manual-backfill:instance-b")
	if first == second {
		t.Fatalf("clone names collide: %q", first)
	}
	if first != manualBackfillCloneName("collector_sync", "manual-backfill:instance-a") {
		t.Fatalf("clone name is not stable: %q", first)
	}
	if len([]rune(first)) > maxClonedJobNameLength || len([]rune(second)) > maxClonedJobNameLength {
		t.Fatalf("clone names exceed %d chars: %q %q", maxClonedJobNameLength, first, second)
	}
}

func TestStartManualBackfillJobExecutionReusesExistingCompletedClone(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repository := store.NewRepository(db)
	const tenantID = "tenant-backfill-test"
	seedBackfillSensorTenant(t, repository, tenantID)
	auth := AuthContext{CurrentTenantID: tenantID}
	source := seedBackfillSensorJobTarget(t, repository, auth, "job-idempotent-source", "Idempotent Source")
	executionKey := "manual-backfill:mbfi-idempotent"
	clone := seedBackfillSensorJobTarget(t, repository, auth, "job-idempotent-clone", manualBackfillCloneName(source.Name, executionKey))
	clone.CloneSourceJobID = source.ID
	clone.CloneKind = manualBackfillCloneKind
	if err := repository.UpdateJob(clone); err != nil {
		t.Fatal(err)
	}
	run := saveEventDrivenTestJobRun(t, repository, clone, "run-idempotent-clone", domain.JobRunStatusSuccess, time.Now())

	service := &JobService{store: repository}
	runtime, err := service.StartManualBackfillJobExecution(
		auth,
		source.ID,
		executionKey,
		map[string]string{"backfill_time": "2026-07-01 00:00:00"},
	)
	if err != nil {
		t.Fatalf("StartManualBackfillJobExecution() error = %v", err)
	}
	if runtime.CloneJobID != clone.ID || runtime.Run.ID != run.ID {
		t.Fatalf("reused runtime = %+v, want clone %s run %s", runtime, clone.ID, run.ID)
	}
	var cloneCount int64
	if err := db.Model(&domain.SyncJob{}).
		Where("clone_source_job_id = ? AND clone_kind = ?", source.ID, manualBackfillCloneKind).
		Count(&cloneCount).Error; err != nil {
		t.Fatal(err)
	}
	if cloneCount != 1 {
		t.Fatalf("manual backfill clone count = %d, want 1", cloneCount)
	}
}

func TestManualBackfillDAGCloneNameIsStableDistinctAndBounded(t *testing.T) {
	first := manualBackfillDAGCloneName("collector_dag", "manual-backfill:instance-a")
	second := manualBackfillDAGCloneName("collector_dag", "manual-backfill:instance-b")
	if first == second {
		t.Fatalf("DAG clone names collide: %q", first)
	}
	if first != manualBackfillDAGCloneName("collector_dag", "manual-backfill:instance-a") {
		t.Fatalf("DAG clone name is not stable: %q", first)
	}
	if len([]rune(first)) > 128 || len([]rune(second)) > 128 {
		t.Fatalf("DAG clone names exceed 128 chars: %q %q", first, second)
	}
}

func TestValidateManualBackfillJobAllowsDraftPublishedAndPaused(t *testing.T) {
	for _, status := range []domain.JobStatus{
		domain.JobStatusDraft,
		domain.JobStatusPublished,
		domain.JobStatusPaused,
	} {
		job := domain.SyncJob{
			Name:     "collector",
			JobType:  domain.JobTypeSQLSync,
			SyncMode: domain.SyncModeOverwrite,
			Status:   status,
		}
		if err := validateManualBackfillJob(job); err != nil {
			t.Fatalf("validateManualBackfillJob(status=%q) error = %v", status, err)
		}
	}
}

func TestValidateManualBackfillDAGAllowsPausedJobNodes(t *testing.T) {
	job := domain.SyncJob{
		Name:     "collector",
		JobType:  domain.JobTypeSQLSync,
		SyncMode: domain.SyncModeOverwrite,
		Status:   domain.JobStatusPaused,
	}
	workflow := domain.DAGWorkflow{
		Status: domain.DAGStatusActive,
		Nodes: []domain.DAGNode{{
			ID:  "node-paused-job",
			Job: &job,
		}},
	}
	if err := validateManualBackfillDAG(workflow); err != nil {
		t.Fatalf("validateManualBackfillDAG() error = %v", err)
	}
}

func TestReplacementManualBackfillJobRunUsesNewerTerminalManualRun(t *testing.T) {
	triggeredAt := time.Now().Add(-time.Hour)
	bound := domain.JobRun{
		ID:          "run-bound",
		RunKey:      "manual:release-bound",
		Status:      domain.JobRunStatusRunning,
		TriggeredAt: triggeredAt,
	}
	newer := domain.JobRun{
		ID:          "run-newer",
		RunKey:      "manual:release-newer",
		Status:      domain.JobRunStatusSuccess,
		TriggeredAt: triggeredAt.Add(5 * time.Minute),
	}

	got := replacementManualBackfillJobRun(bound, []domain.JobRun{newer, bound})
	if got == nil || got.ID != newer.ID {
		t.Fatalf("replacementManualBackfillJobRun() = %#v, want run %q", got, newer.ID)
	}
}

func TestReplacementManualBackfillJobRunRejectsOlderOrScheduledRun(t *testing.T) {
	triggeredAt := time.Now().Add(-time.Hour)
	bound := domain.JobRun{
		ID:          "run-bound",
		RunKey:      "manual:release-bound",
		Status:      domain.JobRunStatusRunning,
		TriggeredAt: triggeredAt,
	}
	runs := []domain.JobRun{
		{
			ID:          "run-scheduled",
			RunKey:      "schedule:job:20260713000000",
			Status:      domain.JobRunStatusSuccess,
			TriggeredAt: triggeredAt.Add(10 * time.Minute),
		},
		{
			ID:          "run-older",
			RunKey:      "manual:release-older",
			Status:      domain.JobRunStatusSuccess,
			TriggeredAt: triggeredAt.Add(-time.Minute),
		},
		bound,
	}

	if got := replacementManualBackfillJobRun(bound, runs); got != nil {
		t.Fatalf("replacementManualBackfillJobRun() = %#v, want nil", got)
	}
}
