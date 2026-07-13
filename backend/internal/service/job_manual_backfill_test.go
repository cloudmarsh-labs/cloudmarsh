package service

import (
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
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
