package service

import (
	"errors"
	"testing"
	"time"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestCreateManualBackfillBatchRollsBackPartialInstanceInsert(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repo := store.NewRepository(db.Session(&gorm.Session{CreateBatchSize: 1}))
	now := time.Now()
	batch := manualBackfillTestBatch("mbf-rollback", "tenant-backfill-test", 2, now)
	instances := []domain.ManualBackfillInstance{
		manualBackfillTestInstance("mbfi-rollback-1", batch, 1, "2026-07-01", now),
		manualBackfillTestInstance("mbfi-rollback-2", batch, 1, "2026-07-02", now),
	}
	if _, err := repo.CreateManualBackfillBatch(batch, instances); err == nil {
		t.Fatal("CreateManualBackfillBatch() error = nil, want unique violation")
	}
	var batchCount int64
	if err := db.Model(&domain.ManualBackfillBatch{}).Where("id = ?", batch.ID).Count(&batchCount).Error; err != nil {
		t.Fatal(err)
	}
	var instanceCount int64
	if err := db.Model(&domain.ManualBackfillInstance{}).Where("batch_id = ?", batch.ID).Count(&instanceCount).Error; err != nil {
		t.Fatal(err)
	}
	if batchCount != 0 || instanceCount != 0 {
		t.Fatalf("rollback counts = batch %d, instances %d", batchCount, instanceCount)
	}
}

func TestManualBackfillClaimsRespectConcurrencyAndFencing(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repo := store.NewRepository(db)
	now := time.Now()
	batch := manualBackfillTestBatch("mbf-claim", "tenant-backfill-test", 3, now)
	batch.Concurrency = 2
	instances := []domain.ManualBackfillInstance{
		manualBackfillTestInstance("mbfi-claim-1", batch, 1, "2026-07-01", now),
		manualBackfillTestInstance("mbfi-claim-2", batch, 2, "2026-07-02", now),
		manualBackfillTestInstance("mbfi-claim-3", batch, 3, "2026-07-03", now),
	}
	if _, err := repo.CreateManualBackfillBatch(batch, instances); err != nil {
		t.Fatal(err)
	}

	type claimResult struct {
		items []domain.ManualBackfillInstance
		err   error
	}
	results := make(chan claimResult, 2)
	for _, token := range []string{"claim-a", "claim-b"} {
		go func(token string) {
			items, err := repo.ClaimManualBackfillDispatches(batch.ID, token, 60)
			results <- claimResult{items: items, err: err}
		}(token)
	}
	claimedIDs := map[string]struct{}{}
	for range 2 {
		result := <-results
		if result.err != nil {
			t.Fatal(result.err)
		}
		for _, item := range result.items {
			claimedIDs[item.ID] = struct{}{}
		}
	}
	if len(claimedIDs) != 2 {
		t.Fatalf("claimed IDs = %#v, want exactly 2", claimedIDs)
	}
	for id := range claimedIDs {
		if err := repo.BindManualBackfillInstanceRun(id, "stale-token", "", "", "run-id", "", time.Second); !errors.Is(err, store.ErrManualBackfillClaimLost) {
			t.Fatalf("stale bind error = %v, want claim lost", err)
		}
		break
	}
}

func TestManualBackfillBindPersistsCloneAndRunLinkage(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repo := store.NewRepository(db)
	now := time.Now()
	batch := manualBackfillTestBatch("mbf-runtime-fail", "tenant-backfill-test", 1, now)
	instance := manualBackfillTestInstance("mbfi-runtime-fail", batch, 1, "2026-07-01", now)
	if _, err := repo.CreateManualBackfillBatch(batch, []domain.ManualBackfillInstance{instance}); err != nil {
		t.Fatal(err)
	}
	claimed, err := repo.ClaimManualBackfillDispatches(batch.ID, "claim-runtime", 60)
	if err != nil {
		t.Fatal(err)
	}
	if len(claimed) != 1 {
		t.Fatalf("claimed = %d, want 1", len(claimed))
	}
	err = repo.BindManualBackfillInstanceRun(
		instance.ID,
		"claim-runtime",
		"job-clone",
		"dag-clone",
		"run-failed",
		"dag-run",
		time.Second,
	)
	if err != nil {
		t.Fatal(err)
	}
	instances, err := repo.ListManualBackfillInstances(batch.TenantID, batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(instances) != 1 {
		t.Fatalf("instances = %d, want 1", len(instances))
	}
	got := instances[0]
	if got.Status != domain.ManualBackfillInstanceRunning ||
		got.CloneJobID != "job-clone" ||
		got.CloneDAGID != "dag-clone" ||
		got.JobRunID != "run-failed" ||
		got.DAGRunID != "dag-run" {
		t.Fatalf("bound instance linkage = %+v", got)
	}
}

func TestCreateManualBackfillBatchIsIdempotentByRequestKey(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repo := store.NewRepository(db)
	now := time.Now()
	batch := manualBackfillTestBatch("mbf-idem-a", "tenant-backfill-test", 1, now)
	batch.IdempotencyKey = "request-key-a"
	batch.RequestFingerprint = "fingerprint-a"
	instances := []domain.ManualBackfillInstance{
		manualBackfillTestInstance("mbfi-idem-a", batch, 1, "2026-07-01", now),
	}
	created, err := repo.CreateManualBackfillBatch(batch, instances)
	if err != nil {
		t.Fatal(err)
	}

	retry := manualBackfillTestBatch("mbf-idem-b", batch.TenantID, 1, now)
	retry.IdempotencyKey = batch.IdempotencyKey
	retry.RequestFingerprint = batch.RequestFingerprint
	retryCreated, err := repo.CreateManualBackfillBatch(retry, []domain.ManualBackfillInstance{
		manualBackfillTestInstance("mbfi-idem-b", retry, 1, "2026-07-01", now),
	})
	if err != nil {
		t.Fatal(err)
	}
	if retryCreated.ID != created.ID {
		t.Fatalf("idempotent retry returned batch %q, want %q", retryCreated.ID, created.ID)
	}

	conflicting := manualBackfillTestBatch("mbf-idem-c", batch.TenantID, 1, now)
	conflicting.IdempotencyKey = batch.IdempotencyKey
	conflicting.RequestFingerprint = "fingerprint-b"
	if _, err := repo.CreateManualBackfillBatch(conflicting, []domain.ManualBackfillInstance{
		manualBackfillTestInstance("mbfi-idem-c", conflicting, 1, "2026-07-02", now),
	}); !errors.Is(err, store.ErrManualBackfillIdempotencyConflict) {
		t.Fatalf("conflicting idempotency error = %v, want conflict", err)
	}
}

func TestManualBackfillSubmitPersistsFrozenVariables(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)
	repo := store.NewRepository(db)
	auth := AuthContext{
		User:              AuthUser{ID: "usr-manual", Username: "manual", DisplayName: "Manual User"},
		CurrentTenantID:   "tenant-manual",
		CurrentTenantRole: domain.TenantRoleAdmin,
	}
	seedBackfillSensorTenant(t, repo, auth.CurrentTenantID)
	now := time.Now()
	job := domain.SyncJob{
		ID:             "job-manual",
		TenantID:       auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		CreatedBy:      auth.User.ID,
		JobType:        domain.JobTypeSQLSync,
		Name:           "Manual Job",
		RuntimeName:    "sync-manual",
		SourceID:       domain.LakehouseSourceID,
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "analytics",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeOverwrite,
		SQLMode:        domain.SQLModeCustom,
		Status:         domain.JobStatusPublished,
		Schedule:       domain.ScheduleSpec{Enabled: true, Cron: "0 1 * * *"},
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if _, err := repo.CreateJob(job); err != nil {
		t.Fatal(err)
	}
	jobs := &JobService{store: repo}
	dags := NewDAGService(repo, jobs)
	manual, err := NewManualBackfillService(repo, config.Config{AppTimeZone: "Asia/Shanghai"}, jobs, dags)
	if err != nil {
		t.Fatal(err)
	}
	view, err := manual.Submit(auth, ManualBackfillSubmitInput{
		TargetType:    domain.ManualBackfillTargetJob,
		TargetID:      job.ID,
		SelectionMode: domain.ManualBackfillSelectionRange,
		Granularity:   domain.ManualBackfillGranularityDay,
		Start:         "2026-07-01",
		End:           "2026-07-03",
		Concurrency:   2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if view.InstanceCount != 3 || view.Status != domain.ManualBackfillBatchQueued {
		t.Fatalf("batch view = %+v", view)
	}
	instances, err := repo.ListManualBackfillInstances(auth.CurrentTenantID, view.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(instances) != 3 {
		t.Fatalf("len(instances) = %d", len(instances))
	}
	latest := instances[0].RuntimeVariables["latest_time"]
	wantWindowEnds := []string{"2026-07-02", "2026-07-03", "2026-07-04"}
	for index, instance := range instances {
		wantDate := []string{"2026-07-01", "2026-07-02", "2026-07-03"}[index]
		if instance.RuntimeVariables["backfill_time"] != wantDate+" 00:00:00" {
			t.Fatalf("instance %d backfill_time = %q", index, instance.RuntimeVariables["backfill_time"])
		}
		if instance.RuntimeVariables["window_start"] != wantDate+" 00:00:00" {
			t.Fatalf("instance %d window_start = %q", index, instance.RuntimeVariables["window_start"])
		}
		if instance.RuntimeVariables["window_end"] != wantWindowEnds[index]+" 00:00:00" {
			t.Fatalf("instance %d window_end = %q", index, instance.RuntimeVariables["window_end"])
		}
		if instance.RuntimeVariables["latest_time"] != latest || len(instance.RuntimeVariables) != 5 {
			t.Fatalf("instance %d latest variables = %#v", index, instance.RuntimeVariables)
		}
	}
}

func manualBackfillTestBatch(id, tenantID string, count int, now time.Time) domain.ManualBackfillBatch {
	return domain.ManualBackfillBatch{
		ID:                id,
		TenantID:          tenantID,
		ResourceScope:     domain.ResourceScopeTenantPrivate,
		CreatedBy:         "usr-test",
		SubmittedBy:       "Test User",
		TargetType:        domain.ManualBackfillTargetJob,
		TargetID:          "job-test",
		TargetName:        "Test Job",
		TargetLabel:       "analytics.orders",
		PartitionVariable: "backfill_time",
		SelectionMode:     domain.ManualBackfillSelectionSpecific,
		Granularity:       domain.ManualBackfillGranularityDay,
		RangeLabel:        "test",
		ExecutionTime:     now,
		Concurrency:       1,
		InstanceCount:     count,
		QueuedCount:       count,
		Status:            domain.ManualBackfillBatchQueued,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
}

func manualBackfillTestInstance(
	id string,
	batch domain.ManualBackfillBatch,
	sequence int,
	partition string,
	now time.Time,
) domain.ManualBackfillInstance {
	return domain.ManualBackfillInstance{
		ID:               id,
		BatchID:          batch.ID,
		TenantID:         batch.TenantID,
		ResourceScope:    batch.ResourceScope,
		Sequence:         sequence,
		ExecutionKey:     "manual-backfill:" + id,
		PartitionValue:   partition,
		RuntimeVariables: map[string]string{"backfill_time": partition},
		Status:           domain.ManualBackfillInstanceQueued,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
}
