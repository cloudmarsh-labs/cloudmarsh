package service

import "testing"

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
