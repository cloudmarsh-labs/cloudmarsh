package service

import (
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestLakehouseAssetServiceListUsesDatabasePagingAndFiltering(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)
	fixture.lakehouseAssets.cfg.AmoroRestURI = ""
	fixture.lakehouseAssets.cfg.AmoroWarehouse = ""

	seedLakehouseAssetListJob(t, fixture.repo, fixture.auth, "job-asset-orders", "analytics", "orders", time.Date(2026, 7, 4, 8, 0, 0, 0, time.UTC))
	seedLakehouseAssetListJob(t, fixture.repo, fixture.auth, "job-asset-payments", "analytics", "payments", time.Date(2026, 7, 4, 8, 5, 0, 0, time.UTC))
	seedLakehouseAssetListJob(t, fixture.repo, fixture.auth, "job-asset-servers", "ops", "servers", time.Date(2026, 7, 4, 8, 10, 0, 0, time.UTC))

	pageOne, err := fixture.lakehouseAssets.List(fixture.auth, LakehouseAssetListFilter{
		Page:     1,
		PageSize: 1,
	})
	if err != nil {
		t.Fatalf("List(page one) error = %v", err)
	}
	if pageOne.Total != 3 {
		t.Fatalf("pageOne.Total = %d, want 3", pageOne.Total)
	}
	if len(pageOne.Items) != 1 {
		t.Fatalf("len(pageOne.Items) = %d, want 1", len(pageOne.Items))
	}
	if got := pageOne.Items[0].Path; got != "analytics.orders" {
		t.Fatalf("pageOne.Items[0].Path = %q, want analytics.orders", got)
	}

	pageTwo, err := fixture.lakehouseAssets.List(fixture.auth, LakehouseAssetListFilter{
		Page:     2,
		PageSize: 1,
	})
	if err != nil {
		t.Fatalf("List(page two) error = %v", err)
	}
	if pageTwo.Total != 3 {
		t.Fatalf("pageTwo.Total = %d, want 3", pageTwo.Total)
	}
	if len(pageTwo.Items) != 1 {
		t.Fatalf("len(pageTwo.Items) = %d, want 1", len(pageTwo.Items))
	}
	if got := pageTwo.Items[0].Path; got != "analytics.payments" {
		t.Fatalf("pageTwo.Items[0].Path = %q, want analytics.payments", got)
	}

	filtered, err := fixture.lakehouseAssets.List(fixture.auth, LakehouseAssetListFilter{
		Query:    "payment",
		Page:     1,
		PageSize: 10,
	})
	if err != nil {
		t.Fatalf("List(filtered) error = %v", err)
	}
	if filtered.Total != 1 {
		t.Fatalf("filtered.Total = %d, want 1", filtered.Total)
	}
	if len(filtered.Items) != 1 {
		t.Fatalf("len(filtered.Items) = %d, want 1", len(filtered.Items))
	}
	if got := filtered.Items[0].Path; got != "analytics.payments" {
		t.Fatalf("filtered.Items[0].Path = %q, want analytics.payments", got)
	}
}

func TestLakehouseAssetServiceListPrefersSuccessfulWriteForSameTable(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)
	fixture.lakehouseAssets.cfg.AmoroRestURI = ""
	fixture.lakehouseAssets.cfg.AmoroWarehouse = ""

	successAt := time.Date(2026, 7, 4, 8, 0, 0, 0, time.UTC)
	failedAt := successAt.Add(30 * time.Minute)
	successJob := seedLakehouseAssetListJob(t, fixture.repo, fixture.auth, "job-asset-orders-success", "analytics", "orders", successAt)
	failedJob := seedLakehouseAssetListJob(t, fixture.repo, fixture.auth, "job-asset-orders-failed", "analytics", "orders", failedAt)
	seedLakehouseAssetRun(t, fixture.repo, fixture.auth, successJob.ID, "run-asset-orders-success", domain.JobRunStatusSuccess, successAt, nil, &successAt)
	seedLakehouseAssetRun(t, fixture.repo, fixture.auth, failedJob.ID, "run-asset-orders-failed", domain.JobRunStatusFailed, failedAt, nil, &failedAt)

	list, err := fixture.lakehouseAssets.List(fixture.auth, LakehouseAssetListFilter{
		Query:    "orders",
		Page:     1,
		PageSize: 20,
	})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("List() total/items = %d/%d, want 1/1", list.Total, len(list.Items))
	}
	if list.Items[0].Status != string(domain.JobRunStatusSuccess) {
		t.Fatalf("asset status = %q, want success", list.Items[0].Status)
	}
	if list.Items[0].LatestWrite == nil || list.Items[0].LatestWrite.JobID != successJob.ID {
		t.Fatalf("latest write = %#v, want successful job %s", list.Items[0].LatestWrite, successJob.ID)
	}
	if list.Items[0].SourceName != successJob.Name {
		t.Fatalf("source name = %q, want successful job %q", list.Items[0].SourceName, successJob.Name)
	}
	if list.Items[0].Quality != LakehouseAssetQualityHealthy {
		t.Fatalf("asset quality = %q, want healthy when one writer succeeds", list.Items[0].Quality)
	}

	detail, err := fixture.lakehouseAssets.GetByTable(fixture.auth, "lakehouse", "analytics", "orders")
	if err != nil {
		t.Fatalf("GetByTable() error = %v", err)
	}
	if detail.Quality != LakehouseAssetQualityHealthy {
		t.Fatalf("asset detail quality = %q, want healthy when one writer succeeds", detail.Quality)
	}
}

func TestLakehouseAssetOverviewCountsHealthyAndErrorTables(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)
	fixture.lakehouseAssets.cfg.AmoroRestURI = ""
	fixture.lakehouseAssets.cfg.AmoroWarehouse = ""

	base := time.Date(2026, 7, 4, 8, 0, 0, 0, time.UTC)
	ordersSuccess := seedLakehouseAssetListJob(t, fixture.repo, fixture.auth, "job-overview-orders-success", "analytics", "orders", base)
	ordersFailed := seedLakehouseAssetListJob(t, fixture.repo, fixture.auth, "job-overview-orders-failed", "analytics", "orders", base.Add(time.Minute))
	paymentsFailed := seedLakehouseAssetListJob(t, fixture.repo, fixture.auth, "job-overview-payments-failed", "analytics", "payments", base.Add(2*time.Minute))
	seedLakehouseAssetRun(t, fixture.repo, fixture.auth, ordersSuccess.ID, "run-overview-orders-success", domain.JobRunStatusSuccess, base, nil, &base)
	seedLakehouseAssetRun(t, fixture.repo, fixture.auth, ordersFailed.ID, "run-overview-orders-failed", domain.JobRunStatusFailed, base.Add(time.Minute), nil, timePointer(base.Add(time.Minute)))
	seedLakehouseAssetRun(t, fixture.repo, fixture.auth, paymentsFailed.ID, "run-overview-payments-failed", domain.JobRunStatusFailed, base.Add(2*time.Minute), nil, timePointer(base.Add(2*time.Minute)))

	overview, err := fixture.lakehouseAssets.Overview(fixture.auth, true)
	if err != nil {
		t.Fatalf("Overview() error = %v", err)
	}
	if overview.TableCount != 2 {
		t.Fatalf("overview.TableCount = %d, want 2", overview.TableCount)
	}
	if overview.ErrorTableCount != 1 {
		t.Fatalf("overview.ErrorTableCount = %d, want 1", overview.ErrorTableCount)
	}
}

func TestLakehouseAssetTodayIncrementUsesStartOfDayBaseline(t *testing.T) {
	location := time.FixedZone("Asia/Shanghai", 8*60*60)
	beforeToday := time.Date(2026, 7, 21, 23, 50, 0, 0, location)
	today := time.Date(2026, 7, 22, 9, 30, 0, 0, location)
	metadata := map[string]any{
		"current-snapshot-id": int64(2),
		"snapshots": []any{
			map[string]any{
				"snapshot-id":  int64(1),
				"timestamp-ms": beforeToday.UnixMilli(),
				"summary":      map[string]any{"total-records": "100"},
			},
			map[string]any{
				"snapshot-id":        int64(2),
				"parent-snapshot-id": int64(1),
				"timestamp-ms":       today.UnixMilli(),
				"summary":            map[string]any{"total-records": "135", "added-records": "40", "deleted-records": "5"},
			},
		},
	}

	got := lakehouseAssetTodayIncrement(metadata, today.Add(time.Hour), "Asia/Shanghai")
	if got == nil || *got != 35 {
		t.Fatalf("lakehouseAssetTodayIncrement() = %v, want 35", got)
	}
}

func TestLakehouseAssetServiceListOmitsDetailOnlyAccelerationPayload(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)
	fixture.lakehouseAssets.cfg.AmoroRestURI = ""
	fixture.lakehouseAssets.cfg.AmoroWarehouse = ""

	job := seedLakehouseAssetListJob(t, fixture.repo, fixture.auth, "job-asset-accel-summary", "analytics", "orders", time.Date(2026, 7, 4, 8, 0, 0, 0, time.UTC))
	seedAccelerationConfigAndStatus(t, fixture.repo, fixture.auth, job.ID, "analytics", "orders")

	list, err := fixture.lakehouseAssets.List(fixture.auth, LakehouseAssetListFilter{
		Query:    "orders",
		Page:     1,
		PageSize: 10,
	})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(list.Items) != 1 {
		t.Fatalf("len(list.Items) = %d, want 1", len(list.Items))
	}
	item := list.Items[0]
	if len(item.RelatedTasks) != 0 {
		t.Fatalf("list item includes related task detail payload: %#v", item.RelatedTasks)
	}
	if item.Acceleration == nil || !item.Acceleration.Enabled {
		t.Fatalf("list item acceleration = %#v, want enabled summary", item.Acceleration)
	}
	if item.Acceleration.DDLPreview != "" || item.Acceleration.EnginePreview != "" || len(item.Acceleration.RecentRuns) != 0 {
		t.Fatalf("list item includes detail-only acceleration payload: %#v", item.Acceleration)
	}

	detail, err := fixture.lakehouseAssets.GetByTable(fixture.auth, "lakehouse", "analytics", "orders")
	if err != nil {
		t.Fatalf("GetByTable() error = %v", err)
	}
	if len(detail.RelatedJobs) == 0 {
		t.Fatal("detail should still include related jobs")
	}
	if detail.Acceleration == nil || detail.Acceleration.DDLPreview == "" {
		t.Fatalf("detail acceleration should still include DDL preview: %#v", detail.Acceleration)
	}
}

func TestLakehouseAssetServiceTreatsRunningCDCAssetAsHealthy(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)
	fixture.lakehouseAssets.cfg.AmoroRestURI = ""
	fixture.lakehouseAssets.cfg.AmoroWarehouse = ""

	triggeredAt := time.Date(2026, 7, 4, 9, 0, 0, 0, time.UTC)
	startedAt := triggeredAt.Add(15 * time.Second)
	job := seedLakehouseAssetListJob(t, fixture.repo, fixture.auth, "job-cdc-running-asset", "analytics", "cdc_orders", triggeredAt)
	job.SyncMode = domain.SyncModeCDC
	job.JobType = domain.JobTypeCDCYAML
	if err := fixture.repo.UpdateJob(job); err != nil {
		t.Fatalf("UpdateJob(cdc) error = %v", err)
	}
	seedLakehouseAssetRun(t, fixture.repo, fixture.auth, job.ID, "run-cdc-running-asset", domain.JobRunStatusRunning, triggeredAt, &startedAt, nil)

	list, err := fixture.lakehouseAssets.List(fixture.auth, LakehouseAssetListFilter{
		Query:    "cdc_orders",
		Page:     1,
		PageSize: 10,
	})
	if err != nil {
		t.Fatalf("List(cdc running) error = %v", err)
	}
	if len(list.Items) != 1 {
		t.Fatalf("len(list.Items) = %d, want 1", len(list.Items))
	}
	if list.Items[0].Quality != LakehouseAssetQualityHealthy || list.Items[0].QualityLabel != "正常" {
		t.Fatalf("CDC running quality = %q/%q, want healthy/正常", list.Items[0].Quality, list.Items[0].QualityLabel)
	}

	detail, err := fixture.lakehouseAssets.GetByTable(fixture.auth, "lakehouse", "analytics", "cdc_orders")
	if err != nil {
		t.Fatalf("GetByTable(cdc running) error = %v", err)
	}
	if detail.Quality != LakehouseAssetQualityHealthy || detail.QualityLabel != "正常" {
		t.Fatalf("CDC running detail quality = %q/%q, want healthy/正常", detail.Quality, detail.QualityLabel)
	}
}

func TestLakehouseAssetServiceKeepsDeployingCDCAssetObserving(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)
	fixture.lakehouseAssets.cfg.AmoroRestURI = ""
	fixture.lakehouseAssets.cfg.AmoroWarehouse = ""

	triggeredAt := time.Date(2026, 7, 4, 9, 30, 0, 0, time.UTC)
	job := seedLakehouseAssetListJob(t, fixture.repo, fixture.auth, "job-cdc-deploying-asset", "analytics", "cdc_deploying_orders", triggeredAt)
	job.SyncMode = domain.SyncModeCDC
	job.JobType = domain.JobTypeCDCYAML
	if err := fixture.repo.UpdateJob(job); err != nil {
		t.Fatalf("UpdateJob(cdc deploying) error = %v", err)
	}
	seedLakehouseAssetRun(t, fixture.repo, fixture.auth, job.ID, "run-cdc-deploying-asset", domain.JobRunStatusDeploying, triggeredAt, nil, nil)

	list, err := fixture.lakehouseAssets.List(fixture.auth, LakehouseAssetListFilter{
		Query:    "cdc_deploying_orders",
		Page:     1,
		PageSize: 10,
	})
	if err != nil {
		t.Fatalf("List(cdc deploying) error = %v", err)
	}
	if len(list.Items) != 1 {
		t.Fatalf("len(list.Items) = %d, want 1", len(list.Items))
	}
	if list.Items[0].Quality != LakehouseAssetQualityObserving || list.Items[0].QualityLabel != "观察中" {
		t.Fatalf("CDC deploying quality = %q/%q, want observing/观察中", list.Items[0].Quality, list.Items[0].QualityLabel)
	}
}

func TestLakehouseAssetLatestWriteTimePrefersNewerMetadataTime(t *testing.T) {
	startedAt := time.Date(2026, 7, 4, 9, 0, 0, 0, time.UTC)
	metadataTime := startedAt.Add(3 * time.Hour)
	row := store.LakehouseAssetLatestWriteRow{
		JobID:       "job-cdc-running-asset",
		Status:      domain.JobRunStatusRunning,
		TriggeredAt: startedAt.Add(-time.Minute),
		StartedAt:   &startedAt,
	}

	got := lakehouseAssetLatestWriteTime(row, &metadataTime)
	if got == nil || !got.Equal(metadataTime) {
		t.Fatalf("lakehouseAssetLatestWriteTime() = %v, want metadata time %v", got, metadataTime)
	}
}

func seedLakehouseAssetListJob(
	t *testing.T,
	repo *store.Repository,
	auth AuthContext,
	jobID string,
	database string,
	table string,
	updatedAt time.Time,
) domain.SyncJob {
	t.Helper()

	tenantID, scope := auth.TenantScope()
	job, err := repo.CreateJob(domain.SyncJob{
		ID:             jobID,
		TenantID:       tenantID,
		ResourceScope:  scope,
		CreatedBy:      auth.User.ID,
		JobType:        domain.JobTypeSQLSync,
		Name:           database + "." + table + " sync",
		RuntimeName:    "rt-" + table,
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: database,
		TargetTable:    table,
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
		Status:         domain.JobStatusPublished,
		CreatedAt:      updatedAt.Add(-time.Minute),
		UpdatedAt:      updatedAt,
	})
	if err != nil {
		t.Fatalf("CreateJob(%s) error = %v", jobID, err)
	}
	return job
}

func seedLakehouseAssetRun(
	t *testing.T,
	repo *store.Repository,
	auth AuthContext,
	jobID string,
	runID string,
	status domain.JobRunStatus,
	triggeredAt time.Time,
	startedAt *time.Time,
	finishedAt *time.Time,
) domain.JobRun {
	t.Helper()

	tenantID, scope := auth.TenantScope()
	run, err := repo.SaveJobRun(domain.JobRun{
		ID:            runID,
		JobID:         jobID,
		TenantID:      tenantID,
		ResourceScope: scope,
		RunKey:        runID + "-key",
		Status:        status,
		TriggeredAt:   triggeredAt,
		StartedAt:     startedAt,
		FinishedAt:    finishedAt,
		CreatedAt:     triggeredAt,
		UpdatedAt:     triggeredAt,
	})
	if err != nil {
		t.Fatalf("SaveJobRun(%s) error = %v", runID, err)
	}
	return run
}
