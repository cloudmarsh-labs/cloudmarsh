package service

import (
	"context"
	"fmt"
	"testing"
	"time"

	"k8s.io/client-go/util/workqueue"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestMissingBackfillResourceRequeuesOnlyAffectedInstance(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repository := store.NewRepository(db)
	const tenantID = "tenant-backfill-test"
	seedBackfillSensorTenant(t, repository, tenantID)
	auth := AuthContext{CurrentTenantID: tenantID}
	source := seedBackfillSensorJobTarget(t, repository, auth, "job-backfill-source", "Backfill Source")
	clone := seedBackfillSensorJobTarget(t, repository, auth, "job-backfill-clone", manualBackfillCloneName(source.Name, "manual-backfill:mbfi-missing"))
	clone.CloneSourceJobID = source.ID
	clone.CloneKind = manualBackfillCloneKind
	if err := repository.UpdateJob(clone); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	jobRun := saveEventDrivenTestJobRun(t, repository, clone, "run-backfill-missing", domain.JobRunStatusDeploying, now.Add(-20*time.Minute))

	batch := manualBackfillTestBatch("mbf-missing-resource", tenantID, 2, now)
	batch.TargetID = source.ID
	instances := []domain.ManualBackfillInstance{
		manualBackfillTestInstance("mbfi-missing", batch, 1, "2026-07-01", now),
		manualBackfillTestInstance("mbfi-completed", batch, 2, "2026-07-02", now),
	}
	if _, err := repository.CreateManualBackfillBatch(batch, instances); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&domain.ManualBackfillInstance{}).Where("id = ?", instances[0].ID).Updates(map[string]any{
		"status":       domain.ManualBackfillInstanceRunning,
		"clone_job_id": clone.ID,
		"job_run_id":   jobRun.ID,
		"started_at":   now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&domain.ManualBackfillInstance{}).Where("id = ?", instances[1].ID).Updates(map[string]any{
		"status":      domain.ManualBackfillInstanceSuccess,
		"finished_at": now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := repository.RefreshManualBackfillBatch(batch.ID); err != nil {
		t.Fatal(err)
	}

	claimed, ok, err := repository.ClaimManualBackfillRunningByID(instances[0].ID, "claim-missing", 60)
	if err != nil || !ok {
		t.Fatalf("ClaimManualBackfillRunningByID() = ok %v, err %v", ok, err)
	}
	service := &ManualBackfillService{
		store:    repository,
		jobs:     newEventDrivenTestJobService(repository),
		dags:     &DAGService{store: repository},
		location: time.Local,
	}
	if err := service.reconcileManualBackfillInstance(context.Background(), claimed, "claim-missing"); err != nil {
		t.Fatalf("reconcileManualBackfillInstance() error = %v", err)
	}

	stored, err := repository.ListManualBackfillInstances(tenantID, batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	byID := make(map[string]domain.ManualBackfillInstance, len(stored))
	for _, instance := range stored {
		byID[instance.ID] = instance
	}
	if got := byID[instances[0].ID]; got.Status != domain.ManualBackfillInstanceQueued || got.CloneJobID != clone.ID || got.JobRunID != jobRun.ID {
		t.Fatalf("missing-resource instance = %+v, want queued with retry linkage retained", got)
	}
	if got := byID[instances[1].ID]; got.Status != domain.ManualBackfillInstanceSuccess {
		t.Fatalf("completed sibling changed to %s", got.Status)
	}
}

func TestFinishingBackfillInstanceQueuesBatchAndOpensNextConcurrencySlot(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repository := store.NewRepository(db)
	now := time.Now()
	batch := manualBackfillTestBatch("mbf-next-slot", "tenant-backfill-test", 2, now)
	instances := []domain.ManualBackfillInstance{
		manualBackfillTestInstance("mbfi-next-slot-1", batch, 1, "2026-07-01", now),
		manualBackfillTestInstance("mbfi-next-slot-2", batch, 2, "2026-07-02", now),
	}
	if _, err := repository.CreateManualBackfillBatch(batch, instances); err != nil {
		t.Fatal(err)
	}
	claimed, err := repository.ClaimManualBackfillDispatches(batch.ID, "dispatch-next-slot", 60)
	if err != nil || len(claimed) != 1 {
		t.Fatalf("ClaimManualBackfillDispatches() = %d items, err %v", len(claimed), err)
	}
	if err := repository.BindManualBackfillInstanceRun(
		claimed[0].ID,
		"dispatch-next-slot",
		"clone-next-slot",
		"",
		"run-next-slot",
		"",
		time.Minute,
	); err != nil {
		t.Fatal(err)
	}
	running, ok, err := repository.ClaimManualBackfillRunningByID(claimed[0].ID, "finish-next-slot", 60)
	if err != nil || !ok {
		t.Fatalf("claim running instance = ok %v, err %v", ok, err)
	}

	dispatchQueue := workqueue.NewNamedRateLimitingQueue(workqueue.DefaultControllerRateLimiter(), "next-slot-test")
	defer dispatchQueue.ShutDown()
	service := &ManualBackfillService{store: repository, dispatch: dispatchQueue}
	if _, err := service.finishManualBackfillInstance(running.ID, "finish-next-slot", domain.ManualBackfillInstanceSuccess, ""); err != nil {
		t.Fatal(err)
	}
	if dispatchQueue.Len() != 1 {
		t.Fatalf("dispatch queue length = %d, want 1", dispatchQueue.Len())
	}

	next, err := repository.ClaimManualBackfillDispatches(batch.ID, "dispatch-next", 60)
	if err != nil {
		t.Fatal(err)
	}
	if len(next) != 1 || next[0].ID != instances[1].ID {
		t.Fatalf("next claimed instances = %+v, want %s", next, instances[1].ID)
	}
}

func TestManualBackfillStartupSeedsAllActiveRecordsBeyondOnePage(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repository := store.NewRepository(db)
	now := time.Now()
	batches := make([]domain.ManualBackfillBatch, 0, 205)
	instances := make([]domain.ManualBackfillInstance, 0, 205)
	for index := range 205 {
		batch := manualBackfillTestBatch(fmt.Sprintf("mbf-page-%03d", index), "tenant-backfill-test", 1, now)
		batch.Status = domain.ManualBackfillBatchRunning
		batch.QueuedCount = 0
		batch.RunningCount = 1
		instance := manualBackfillTestInstance(fmt.Sprintf("mbfi-page-%03d", index), batch, 1, "2026-07-01", now)
		instance.Status = domain.ManualBackfillInstanceRunning
		instance.StartedAt = &now
		batches = append(batches, batch)
		instances = append(instances, instance)
	}
	if err := db.Create(&batches).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&instances).Error; err != nil {
		t.Fatal(err)
	}

	dispatchQueue := workqueue.NewNamedRateLimitingQueue(workqueue.DefaultControllerRateLimiter(), "backfill-startup-dispatch-test")
	reconcileQueue := workqueue.NewNamedRateLimitingQueue(workqueue.DefaultControllerRateLimiter(), "backfill-startup-reconcile-test")
	defer dispatchQueue.ShutDown()
	defer reconcileQueue.ShutDown()
	service := &ManualBackfillService{
		store:     repository,
		dispatch:  dispatchQueue,
		reconcile: reconcileQueue,
	}
	if err := service.seedManualBackfillQueues(context.Background()); err != nil {
		t.Fatalf("seedManualBackfillQueues() error = %v", err)
	}
	if dispatchQueue.Len() != 205 {
		t.Fatalf("dispatch startup queue length = %d, want 205", dispatchQueue.Len())
	}
	if reconcileQueue.Len() != 205 {
		t.Fatalf("reconcile startup queue length = %d, want 205", reconcileQueue.Len())
	}
}
