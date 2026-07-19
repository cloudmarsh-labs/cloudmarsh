package service

import (
	"context"
	"testing"
	"time"

	"k8s.io/client-go/util/workqueue"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestClaimManualBackfillRunningForJobTargetsDirectAndDAGRuntimes(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repository := store.NewRepository(db)
	now := time.Now()

	directBatch := manualBackfillTestBatch("mbf-event-direct", "tenant-backfill-test", 1, now)
	directInstance := manualBackfillTestInstance("mbfi-event-direct", directBatch, 1, "2026-07-01", now)
	if _, err := repository.CreateManualBackfillBatch(directBatch, []domain.ManualBackfillInstance{directInstance}); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&domain.ManualBackfillInstance{}).
		Where("id = ?", directInstance.ID).
		Updates(map[string]any{
			"status":       domain.ManualBackfillInstanceRunning,
			"clone_job_id": "job-direct",
			"next_poll_at": now.Add(time.Hour),
		}).Error; err != nil {
		t.Fatal(err)
	}

	claimed, err := repository.ClaimManualBackfillRunningForJob("job-direct", "event-direct", 10, 60)
	if err != nil {
		t.Fatal(err)
	}
	if len(claimed) != 1 || claimed[0].ID != directInstance.ID {
		t.Fatalf("direct event claims = %#v, want %s", claimed, directInstance.ID)
	}

	dagBatch := manualBackfillTestBatch("mbf-event-dag", "tenant-backfill-test", 1, now)
	dagBatch.TargetType = domain.ManualBackfillTargetDAG
	dagInstance := manualBackfillTestInstance("mbfi-event-dag", dagBatch, 1, "2026-07-02", now)
	if _, err := repository.CreateManualBackfillBatch(dagBatch, []domain.ManualBackfillInstance{dagInstance}); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&domain.ManualBackfillInstance{}).
		Where("id = ?", dagInstance.ID).
		Updates(map[string]any{
			"status":       domain.ManualBackfillInstanceRunning,
			"dag_run_id":   "dag-run-event",
			"next_poll_at": now.Add(time.Hour),
		}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SaveDAGNodeRun(domain.DAGNodeRun{
		ID:            "dag-node-run-event",
		DAGRunID:      "dag-run-event",
		TenantID:      dagBatch.TenantID,
		ResourceScope: dagBatch.ResourceScope,
		DAGNodeID:     "dag-node-event",
		JobID:         "job-in-dag",
		Status:        domain.DAGNodeRunStatusRunning,
		CreatedAt:     now,
		UpdatedAt:     now,
	}); err != nil {
		t.Fatal(err)
	}

	claimed, err = repository.ClaimManualBackfillRunningForJob("job-in-dag", "event-dag", 10, 60)
	if err != nil {
		t.Fatal(err)
	}
	if len(claimed) != 1 || claimed[0].ID != dagInstance.ID {
		t.Fatalf("DAG event claims = %#v, want %s", claimed, dagInstance.ID)
	}
}

func TestReconcileRuntimeChangedEnqueuesAffectedInstance(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repository := store.NewRepository(db)
	now := time.Now()
	batch := manualBackfillTestBatch("mbf-event-queue", "tenant-backfill-test", 1, now)
	instance := manualBackfillTestInstance("mbfi-event-queue", batch, 1, "2026-07-01", now)
	if _, err := repository.CreateManualBackfillBatch(batch, []domain.ManualBackfillInstance{instance}); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&domain.ManualBackfillInstance{}).
		Where("id = ?", instance.ID).
		Updates(map[string]any{
			"status":       domain.ManualBackfillInstanceRunning,
			"clone_job_id": "job-event-queue",
		}).Error; err != nil {
		t.Fatal(err)
	}

	queue := workqueue.NewNamedRateLimitingQueue(workqueue.DefaultControllerRateLimiter(), "backfill-event-test")
	defer queue.ShutDown()
	service := &ManualBackfillService{store: repository, reconcile: queue}
	if err := service.ReconcileRuntimeChanged(context.Background(), "job-event-queue"); err != nil {
		t.Fatal(err)
	}
	if queue.Len() != 1 {
		t.Fatalf("reconcile queue length = %d, want 1", queue.Len())
	}
}

func TestDAGRuntimeChangedEnqueuesBackfillInstanceWithoutKubernetesEvent(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repository := store.NewRepository(db)
	now := time.Now()
	batch := manualBackfillTestBatch("mbf-dag-event-queue", "tenant-backfill-test", 1, now)
	batch.TargetType = domain.ManualBackfillTargetDAG
	instance := manualBackfillTestInstance("mbfi-dag-event-queue", batch, 1, "2026-07-01", now)
	if _, err := repository.CreateManualBackfillBatch(batch, []domain.ManualBackfillInstance{instance}); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&domain.ManualBackfillInstance{}).
		Where("id = ?", instance.ID).
		Updates(map[string]any{
			"status":     domain.ManualBackfillInstanceRunning,
			"dag_run_id": "dagrun-event-queue",
		}).Error; err != nil {
		t.Fatal(err)
	}

	queue := workqueue.NewNamedRateLimitingQueue(workqueue.DefaultControllerRateLimiter(), "backfill-dag-event-test")
	defer queue.ShutDown()
	service := &ManualBackfillService{store: repository, reconcile: queue}
	if err := service.ReconcileDAGRuntimeChanged(context.Background(), domain.DAGRun{ID: "dagrun-event-queue"}); err != nil {
		t.Fatal(err)
	}
	if queue.Len() != 1 {
		t.Fatalf("DAG reconcile queue length = %d, want 1", queue.Len())
	}
}
