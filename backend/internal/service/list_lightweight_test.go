package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestJobListOmitsLargeFieldsAndKeepsDetailComplete(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateLightweightListTestTables(t, db)

	repo := store.NewRepository(db)
	auth := lightweightListAuth()
	seedBackfillSensorTenant(t, repo, auth.CurrentTenantID)

	now := time.Now()
	created, err := repo.CreateJob(domain.SyncJob{
		ID:                      "job-list-lightweight",
		TenantID:                auth.CurrentTenantID,
		ResourceScope:           domain.ResourceScopeTenantPrivate,
		CreatedBy:               auth.User.ID,
		JobType:                 domain.JobTypeCDCYAML,
		Name:                    "List Lightweight Job",
		RuntimeName:             "runtime-list-lightweight",
		SourceID:                "source-list-lightweight",
		SourceTableID:           "table-list-lightweight",
		SourceCatalog:           "mysql",
		SourceDatabase:          "sales",
		SourceTable:             "orders",
		TargetSourceID:          domain.LakehouseSourceID,
		TargetCatalog:           "lakehouse",
		TargetDatabase:          "analytics",
		TargetTable:             "orders",
		SyncMode:                domain.SyncModeCDC,
		SQLMode:                 domain.SQLModeCustom,
		Status:                  domain.JobStatusDraft,
		Schedule:                domain.ScheduleSpec{Enabled: true, Cron: "0 * * * *"},
		Resources:               domain.ResourceSpec{Parallelism: 2},
		ClickHouseSink:          domain.ClickHouseSinkConfig{ColumnsSQL: "`id` UInt64"},
		SQLOverride:             "source:\n  type: mysql",
		FlinkDeploymentOverride: "apiVersion: flink.apache.org/v1beta1\nkind: FlinkDeployment",
		CronJobOverride:         "apiVersion: batch/v1\nkind: CronJob",
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			ID:                   "cdc-yaml-list-lightweight",
			TenantID:             auth.CurrentTenantID,
			ResourceScope:        domain.ResourceScopeTenantPrivate,
			SourceTableIDs:       []string{"table-list-lightweight"},
			RouteMode:            domain.CDCYAMLRouteSameName,
			SchemaEvolution:      domain.CDCYAMLSchemaEvolutionLenient,
			IcebergFormatVersion: "2",
			CheckpointInterval:   "60s",
		},
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("CreateJob() error = %v", err)
	}

	jobs, err := repo.ListJobs(auth.CurrentTenantID)
	if err != nil {
		t.Fatalf("ListJobs() error = %v", err)
	}
	if len(jobs) != 1 {
		t.Fatalf("ListJobs() len = %d, want 1", len(jobs))
	}
	assertLightweightJobListItem(t, jobs[0], created)

	pageJobs, total, err := repo.ListJobsPage(auth.CurrentTenantID, 1, 20, store.JobListFilter{})
	if err != nil {
		t.Fatalf("ListJobsPage() error = %v", err)
	}
	if total != 1 || len(pageJobs) != 1 {
		t.Fatalf("ListJobsPage() total/len = %d/%d, want 1/1", total, len(pageJobs))
	}
	assertLightweightJobListItem(t, pageJobs[0], created)

	filteredPageJobs, filteredTotal, err := repo.ListJobsPage(auth.CurrentTenantID, 1, 20, store.JobListFilter{
		SyncMode: domain.SyncModeCDC,
	})
	if err != nil {
		t.Fatalf("ListJobsPage(sync mode) error = %v", err)
	}
	if filteredTotal != 1 || len(filteredPageJobs) != 1 || filteredPageJobs[0].ID != created.ID {
		t.Fatalf("ListJobsPage(sync mode) total/len = %d/%d, want CDC job", filteredTotal, len(filteredPageJobs))
	}

	filteredPageJobs, filteredTotal, err = repo.ListJobsPage(auth.CurrentTenantID, 1, 20, store.JobListFilter{
		SyncMode: domain.SyncModeOverwrite,
	})
	if err != nil {
		t.Fatalf("ListJobsPage(other sync mode) error = %v", err)
	}
	if filteredTotal != 0 || len(filteredPageJobs) != 0 {
		t.Fatalf("ListJobsPage(other sync mode) total/len = %d/%d, want empty", filteredTotal, len(filteredPageJobs))
	}

	detail, err := repo.GetJob(auth.CurrentTenantID, created.ID)
	if err != nil {
		t.Fatalf("GetJob() error = %v", err)
	}
	if detail.SQLOverride == "" || detail.FlinkDeploymentOverride == "" || detail.CronJobOverride == "" {
		t.Fatalf("GetJob() should keep override fields: sql=%q flink=%q cron=%q", detail.SQLOverride, detail.FlinkDeploymentOverride, detail.CronJobOverride)
	}
	if detail.CDCYAMLConfig == nil {
		t.Fatal("GetJob() should preload CDC YAML config")
	}

	release, err := repo.RecordRelease(created, domain.JobRelease{
		ID:                  "release-list-lightweight",
		JobID:               created.ID,
		TenantID:            auth.CurrentTenantID,
		ResourceScope:       domain.ResourceScopeTenantPrivate,
		CreatedBy:           auth.User.ID,
		Version:             1,
		SQL:                 "INSERT INTO sink SELECT * FROM source",
		FlinkDeploymentYAML: "apiVersion: flink.apache.org/v1beta1\nkind: FlinkDeployment",
		CronJobYAML:         "apiVersion: batch/v1\nkind: CronJob",
		CreatedAt:           now,
	})
	if err != nil {
		t.Fatalf("RecordRelease() error = %v", err)
	}
	releases, err := repo.ListReleases(auth.CurrentTenantID, created.ID)
	if err != nil {
		t.Fatalf("ListReleases() error = %v", err)
	}
	if len(releases) != 1 {
		t.Fatalf("ListReleases() len = %d, want 1", len(releases))
	}
	if releases[0].SQL != "" || releases[0].FlinkDeploymentYAML != "" || releases[0].CronJobYAML != "" {
		t.Fatalf("ListReleases() should omit artifacts: sql=%q flink=%q cron=%q", releases[0].SQL, releases[0].FlinkDeploymentYAML, releases[0].CronJobYAML)
	}
	releaseDetail, err := repo.GetRelease(auth.CurrentTenantID, created.ID, release.ID)
	if err != nil {
		t.Fatalf("GetRelease() error = %v", err)
	}
	if releaseDetail.SQL == "" || releaseDetail.FlinkDeploymentYAML == "" || releaseDetail.CronJobYAML == "" {
		t.Fatalf("GetRelease() should keep artifacts: sql=%q flink=%q cron=%q", releaseDetail.SQL, releaseDetail.FlinkDeploymentYAML, releaseDetail.CronJobYAML)
	}
}

func TestDAGListOmitsGraphAndKeepsDetailComplete(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateLightweightListTestTables(t, db)

	repo := store.NewRepository(db)
	auth := lightweightListAuth()
	seedBackfillSensorTenant(t, repo, auth.CurrentTenantID)
	dags := NewDAGService(repo, nil)

	now := time.Now()
	workflow, err := repo.CreateDAG(domain.DAGWorkflow{
		ID:            "dag-list-lightweight",
		TenantID:      auth.CurrentTenantID,
		ResourceScope: domain.ResourceScopeTenantPrivate,
		CreatedBy:     auth.User.ID,
		Name:          "List Lightweight DAG",
		Description:   "has graph details",
		Status:        domain.DAGStatusDraft,
		Schedule:      domain.ScheduleSpec{Enabled: true, Cron: "0 1 * * *"},
		CreatedAt:     now,
		UpdatedAt:     now,
	})
	if err != nil {
		t.Fatalf("CreateDAG() error = %v", err)
	}
	if err := repo.ReplaceDAGGraph(workflow.ID, []domain.DAGNode{
		{
			ID:            "dag-node-list-lightweight",
			DAGID:         workflow.ID,
			TenantID:      auth.CurrentTenantID,
			ResourceScope: domain.ResourceScopeTenantPrivate,
			JobID:         "job-list-lightweight",
			X:             120,
			Y:             80,
			CreatedAt:     now,
			UpdatedAt:     now,
		},
	}, []domain.DAGEdge{
		{
			ID:               "dag-edge-list-lightweight",
			DAGID:            workflow.ID,
			TenantID:         auth.CurrentTenantID,
			ResourceScope:    domain.ResourceScopeTenantPrivate,
			UpstreamNodeID:   "dag-node-list-lightweight",
			DownstreamNodeID: "dag-node-list-lightweight",
			CreatedAt:        now,
			UpdatedAt:        now,
		},
	}); err != nil {
		t.Fatalf("ReplaceDAGGraph() error = %v", err)
	}
	if _, err := repo.SaveDAGRun(domain.DAGRun{
		ID:            "dag-run-list-lightweight",
		DAGID:         workflow.ID,
		TenantID:      auth.CurrentTenantID,
		ResourceScope: domain.ResourceScopeTenantPrivate,
		RunKey:        "manual:list-lightweight",
		Status:        domain.DAGRunStatusRunning,
		RunVariables:  map[string]string{"large": strings.Repeat("x", 1024)},
		TriggeredAt:   now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}); err != nil {
		t.Fatalf("SaveDAGRun() error = %v", err)
	}

	list, err := dags.List(auth)
	if err != nil {
		t.Fatalf("DAGService.List() error = %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("DAGService.List() len = %d, want 1", len(list))
	}
	if len(list[0].Nodes) != 0 || len(list[0].Edges) != 0 {
		t.Fatalf("DAGService.List() graph len = nodes:%d edges:%d, want 0/0", len(list[0].Nodes), len(list[0].Edges))
	}
	if list[0].LastRun == nil {
		t.Fatal("DAGService.List() should keep latest run summary")
	}
	if len(list[0].LastRun.RunVariables) != 0 {
		t.Fatalf("DAGService.List() should omit run variables, got %+v", list[0].LastRun.RunVariables)
	}

	detail, err := dags.Get(auth, workflow.ID)
	if err != nil {
		t.Fatalf("DAGService.Get() error = %v", err)
	}
	if len(detail.Nodes) != 1 || len(detail.Edges) != 1 {
		t.Fatalf("DAGService.Get() graph len = nodes:%d edges:%d, want 1/1", len(detail.Nodes), len(detail.Edges))
	}
}

func TestDAGRuntimeSnapshotContainsOnlyCardStatus(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateLightweightListTestTables(t, db)

	repo := store.NewRepository(db)
	auth := lightweightListAuth()
	seedBackfillSensorTenant(t, repo, auth.CurrentTenantID)
	dags := NewDAGService(repo, nil)
	now := time.Now()

	job, err := repo.CreateJob(domain.SyncJob{
		ID:             "job-dag-runtime-lightweight",
		TenantID:       auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		CreatedBy:      auth.User.ID,
		JobType:        domain.JobTypeSQLSync,
		Name:           "DAG Runtime Job",
		RuntimeName:    "dag-runtime-job",
		TargetCatalog:  "lakehouse",
		TargetDatabase: "analytics",
		TargetTable:    "runtime_target",
		SyncMode:       domain.SyncModeOverwrite,
		SQLMode:        domain.SQLModeCustom,
		Status:         domain.JobStatusPaused,
		SQLOverride:    strings.Repeat("SELECT 1;", 256),
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if err != nil {
		t.Fatalf("CreateJob() error = %v", err)
	}
	workflow, err := repo.CreateDAG(domain.DAGWorkflow{
		ID:            "dag-runtime-lightweight",
		TenantID:      auth.CurrentTenantID,
		ResourceScope: domain.ResourceScopeTenantPrivate,
		CreatedBy:     auth.User.ID,
		Name:          "Runtime Lightweight DAG",
		Status:        domain.DAGStatusActive,
		CreatedAt:     now,
		UpdatedAt:     now,
	})
	if err != nil {
		t.Fatalf("CreateDAG() error = %v", err)
	}
	if err := repo.ReplaceDAGGraph(workflow.ID, []domain.DAGNode{{
		ID:            "dag-node-runtime-lightweight",
		DAGID:         workflow.ID,
		TenantID:      auth.CurrentTenantID,
		ResourceScope: domain.ResourceScopeTenantPrivate,
		JobID:         job.ID,
		X:             120,
		Y:             80,
		CreatedAt:     now,
		UpdatedAt:     now,
	}}, nil); err != nil {
		t.Fatalf("ReplaceDAGGraph() error = %v", err)
	}
	jobRun, err := repo.SaveJobRun(domain.JobRun{
		ID:            "job-run-runtime-lightweight",
		JobID:         job.ID,
		TenantID:      auth.CurrentTenantID,
		ResourceScope: domain.ResourceScopeTenantPrivate,
		RunKey:        "manual:runtime-lightweight",
		Status:        domain.JobRunStatusFailed,
		TriggeredAt:   now,
		CreatedAt:     now,
		UpdatedAt:     now,
	})
	if err != nil {
		t.Fatalf("SaveJobRun() error = %v", err)
	}
	dagRun, err := repo.SaveDAGRun(domain.DAGRun{
		ID:            "dag-run-runtime-lightweight",
		DAGID:         workflow.ID,
		TenantID:      auth.CurrentTenantID,
		ResourceScope: domain.ResourceScopeTenantPrivate,
		RunKey:        "manual:runtime-lightweight",
		Status:        domain.DAGRunStatusRunning,
		RunVariables:  map[string]string{"large": strings.Repeat("x", 1024)},
		TriggeredAt:   now,
		CreatedAt:     now,
		UpdatedAt:     now,
	})
	if err != nil {
		t.Fatalf("SaveDAGRun() error = %v", err)
	}
	startedAt := now
	if _, err := repo.SaveDAGNodeRun(domain.DAGNodeRun{
		ID:            "dag-node-run-runtime-lightweight",
		DAGRunID:      dagRun.ID,
		TenantID:      auth.CurrentTenantID,
		ResourceScope: domain.ResourceScopeTenantPrivate,
		DAGNodeID:     "dag-node-runtime-lightweight",
		JobID:         job.ID,
		JobRunID:      jobRun.ID,
		Status:        domain.DAGNodeRunStatusRunning,
		StartedAt:     &startedAt,
		CreatedAt:     now,
		UpdatedAt:     now,
	}); err != nil {
		t.Fatalf("SaveDAGNodeRun() error = %v", err)
	}

	runtime, err := dags.Runtime(auth, workflow.ID)
	if err != nil {
		t.Fatalf("Runtime() error = %v", err)
	}
	if runtime.DAGStatus != domain.DAGStatusActive || runtime.RunStatus != domain.DAGRunStatusRunning {
		t.Fatalf("Runtime() DAG status = %s/%s, want active/running", runtime.DAGStatus, runtime.RunStatus)
	}
	if len(runtime.Nodes) != 1 || runtime.Nodes[0].JobStatus != domain.JobStatusPaused ||
		runtime.Nodes[0].RunStatus != string(domain.JobRunStatusFailed) {
		t.Fatalf("Runtime() nodes = %+v, want paused job with failed run", runtime.Nodes)
	}
	payload, err := json.Marshal(runtime)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	for _, forbidden := range []string{"sqlOverride", "runVariables", "triggeredAt", "\"x\"", "\"edges\""} {
		if strings.Contains(string(payload), forbidden) {
			t.Fatalf("runtime payload contains redundant field %q: %s", forbidden, payload)
		}
	}
}

func TestDAGListPageUsesDatabasePaging(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateLightweightListTestTables(t, db)

	repo := store.NewRepository(db)
	auth := lightweightListAuth()
	seedBackfillSensorTenant(t, repo, auth.CurrentTenantID)
	dags := NewDAGService(repo, nil)

	baseTime := time.Date(2026, 7, 5, 9, 0, 0, 0, time.UTC)
	for index, name := range []string{"Alpha Daily", "Beta Hourly", "Gamma Manual"} {
		_, err := repo.CreateDAG(domain.DAGWorkflow{
			ID:            fmt.Sprintf("dag-page-%d", index),
			TenantID:      auth.CurrentTenantID,
			ResourceScope: domain.ResourceScopeTenantPrivate,
			CreatedBy:     auth.User.ID,
			Name:          name,
			Description:   "paged dag",
			Status:        domain.DAGStatusActive,
			Schedule:      domain.ScheduleSpec{Enabled: true, Cron: "0 * * * *"},
			CreatedAt:     baseTime.Add(time.Duration(index) * time.Minute),
			UpdatedAt:     baseTime.Add(time.Duration(index) * time.Minute),
		})
		if err != nil {
			t.Fatalf("CreateDAG(%s) error = %v", name, err)
		}
	}

	page, err := dags.ListPage(auth, 2, 1, DAGPageFilter{})
	if err != nil {
		t.Fatalf("ListPage() error = %v", err)
	}
	if page.Total != 3 || page.Page != 2 || page.PageSize != 1 || len(page.Items) != 1 {
		t.Fatalf("ListPage() = total:%d page:%d pageSize:%d items:%d, want 3/2/1/1", page.Total, page.Page, page.PageSize, len(page.Items))
	}
	if page.Items[0].Name != "Beta Hourly" {
		t.Fatalf("ListPage()[0].Name = %q, want Beta Hourly", page.Items[0].Name)
	}

	filtered, err := dags.ListPage(auth, 1, 20, DAGPageFilter{Query: "gamma"})
	if err != nil {
		t.Fatalf("ListPage(filtered) error = %v", err)
	}
	if filtered.Total != 1 || len(filtered.Items) != 1 || filtered.Items[0].Name != "Gamma Manual" {
		t.Fatalf("filtered page = total:%d items:%v, want Gamma Manual only", filtered.Total, filtered.Items)
	}

	if _, err := repo.CreateDAG(domain.DAGWorkflow{
		ID:            "dag-job-search",
		TenantID:      auth.CurrentTenantID,
		ResourceScope: domain.ResourceScopeTenantPrivate,
		CreatedBy:     auth.User.ID,
		Name:          "Job ID 搜索 DAG",
		Description:   "contains a searchable job",
		Status:        domain.DAGStatusActive,
		Schedule:      domain.ScheduleSpec{Enabled: false},
		CreatedAt:     baseTime.Add(10 * time.Minute),
		UpdatedAt:     baseTime.Add(10 * time.Minute),
	}); err != nil {
		t.Fatalf("CreateDAG(job search) error = %v", err)
	}
	if err := repo.ReplaceDAGGraph("dag-job-search", []domain.DAGNode{{
		ID:            "dag-node-job-search",
		DAGID:         "dag-job-search",
		TenantID:      auth.CurrentTenantID,
		ResourceScope: domain.ResourceScopeTenantPrivate,
		JobID:         "job-searchable-123",
		CreatedAt:     baseTime,
		UpdatedAt:     baseTime,
	}}, nil); err != nil {
		t.Fatalf("ReplaceDAGGraph(job search) error = %v", err)
	}
	byJobID, err := dags.ListPage(auth, 1, 20, DAGPageFilter{Query: "searchable-123"})
	if err != nil {
		t.Fatalf("ListPage(job ID query) error = %v", err)
	}
	if byJobID.Total != 1 || len(byJobID.Items) != 1 || byJobID.Items[0].ID != "dag-job-search" {
		t.Fatalf("job ID filtered page = total:%d items:%v, want dag-job-search only", byJobID.Total, byJobID.Items)
	}
}

func TestTemporaryBackfillClonesAppearOnlyInJobManagementList(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateLightweightListTestTables(t, db)

	repo := store.NewRepository(db)
	auth := lightweightListAuth()
	seedBackfillSensorTenant(t, repo, auth.CurrentTenantID)
	now := time.Now()
	original := domain.SyncJob{
		ID:             "job-normal-visible",
		TenantID:       auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		CreatedBy:      auth.User.ID,
		JobType:        domain.JobTypeSQLSync,
		Name:           "Visible Job",
		RuntimeName:    "sync-visible",
		SourceID:       "source-visible",
		SourceTableID:  "table-visible",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "analytics",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeOverwrite,
		SQLMode:        domain.SQLModeCustom,
		Status:         domain.JobStatusPublished,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if _, err := repo.CreateJob(original); err != nil {
		t.Fatal(err)
	}
	clone := original
	clone.ID = "job-hidden-backfill-clone"
	clone.Name = "Hidden Backfill Clone"
	clone.RuntimeName = "sync-hidden-clone"
	clone.CloneSourceJobID = original.ID
	clone.CloneKind = manualBackfillCloneKind
	clone.CreatedAt = now.Add(time.Minute)
	clone.UpdatedAt = clone.CreatedAt
	if _, err := repo.CreateJob(clone); err != nil {
		t.Fatal(err)
	}

	jobs, err := repo.ListJobs(auth.CurrentTenantID)
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].ID != original.ID {
		t.Fatalf("ListJobs() = %+v, want only original job", jobs)
	}
	defaultPageJobs, defaultPageTotal, err := repo.ListJobsPage(auth.CurrentTenantID, 1, 20, store.JobListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if defaultPageTotal != 1 || len(defaultPageJobs) != 1 || defaultPageJobs[0].ID != original.ID {
		t.Fatalf("default ListJobsPage() = total %d items %+v, want only original job", defaultPageTotal, defaultPageJobs)
	}
	pageJobs, pageTotal, err := repo.ListJobsPage(auth.CurrentTenantID, 1, 20, store.JobListFilter{IncludeBackfillClones: true})
	if err != nil {
		t.Fatal(err)
	}
	if pageTotal != 2 || len(pageJobs) != 2 {
		t.Fatalf("ListJobsPage() = total %d items %+v, want original and backfill clone", pageTotal, pageJobs)
	}
	var listedClone *domain.SyncJob
	for index := range pageJobs {
		if pageJobs[index].ID == clone.ID {
			listedClone = &pageJobs[index]
			break
		}
	}
	if listedClone == nil || listedClone.CloneKind != manualBackfillCloneKind || listedClone.CloneSourceJobID != original.ID {
		t.Fatalf("listed clone = %+v, want clone metadata", listedClone)
	}

	summary, err := repo.DashboardSummary(auth.CurrentTenantID)
	if err != nil {
		t.Fatal(err)
	}
	if summary.JobCount != 1 || summary.PublishedJobs != 1 {
		t.Fatalf("DashboardSummary() counts = %d/%d, want 1/1", summary.JobCount, summary.PublishedJobs)
	}

	tenantJobCount, err := repo.CountTenantJobs(auth.CurrentTenantID)
	if err != nil {
		t.Fatal(err)
	}
	if tenantJobCount != 1 {
		t.Fatalf("CountTenantJobs() = %d, want 1", tenantJobCount)
	}

	lineageJobs, err := repo.ListLineageJobs(auth.CurrentTenantID, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(lineageJobs) != 1 || lineageJobs[0].ID != original.ID {
		t.Fatalf("ListLineageJobs() = %+v, want only original job", lineageJobs)
	}

	assets, total, err := repo.ListLakehouseAssets(auth.CurrentTenantID, store.LakehouseAssetListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if total != 1 || len(assets) != 1 || assets[0].JobCount != 1 {
		t.Fatalf("ListLakehouseAssets() total/items/jobCount = %d/%d/%v, want 1/1/1", total, len(assets), assets)
	}

	primary, err := repo.FindPrimaryJobByLakehouseTarget(
		auth.CurrentTenantID,
		original.TargetCatalog,
		original.TargetDatabase,
		original.TargetTable,
	)
	if err != nil {
		t.Fatal(err)
	}
	if primary.ID != original.ID {
		t.Fatalf("FindPrimaryJobByLakehouseTarget() = %q, want %q", primary.ID, original.ID)
	}

	originalDAG := domain.DAGWorkflow{
		ID:            "dag-normal-visible",
		TenantID:      auth.CurrentTenantID,
		ResourceScope: domain.ResourceScopeTenantPrivate,
		CreatedBy:     auth.User.ID,
		Name:          "Visible DAG",
		Status:        domain.DAGStatusActive,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if _, err := repo.CreateDAG(originalDAG); err != nil {
		t.Fatal(err)
	}
	cloneDAG := originalDAG
	cloneDAG.ID = "dag-hidden-backfill-clone"
	cloneDAG.Name = "Hidden Backfill DAG"
	cloneDAG.CloneSourceDAGID = originalDAG.ID
	cloneDAG.CloneKind = manualBackfillCloneKind
	cloneDAG.CreatedAt = now.Add(time.Minute)
	cloneDAG.UpdatedAt = cloneDAG.CreatedAt
	if _, err := repo.CreateDAG(cloneDAG); err != nil {
		t.Fatal(err)
	}

	workflows, err := repo.ListDAGs(auth.CurrentTenantID)
	if err != nil {
		t.Fatal(err)
	}
	if len(workflows) != 1 || workflows[0].ID != originalDAG.ID {
		t.Fatalf("ListDAGs() = %+v, want only original DAG", workflows)
	}
	workflowPage, workflowTotal, err := repo.ListDAGsPage(auth.CurrentTenantID, 1, 20, "")
	if err != nil {
		t.Fatal(err)
	}
	if workflowTotal != 1 || len(workflowPage) != 1 || workflowPage[0].ID != originalDAG.ID {
		t.Fatalf("ListDAGsPage() = total %d items %+v, want only original DAG", workflowTotal, workflowPage)
	}
}

func TestOperationAuditListOmitsDetailPayloadAndKeepsDetailComplete(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateLightweightListTestTables(t, db)

	repo := store.NewRepository(db)
	now := time.Now()
	audit := domain.OperationAudit{
		ID:            "audit-list-lightweight",
		TenantID:      "tenant-lightweight-list-test",
		TenantCode:    "lightweight",
		TenantName:    "Lightweight",
		ResourceScope: domain.ResourceScopeTenantPrivate,
		UserID:        "usr-lightweight-list-test",
		Username:      "lightweight-list-test",
		DisplayName:   "Lightweight List Test",
		GlobalRole:    domain.GlobalRoleSuperAdmin,
		Method:        "POST",
		Path:          "/jobs/job-list-lightweight/release",
		Route:         "/api/v1/jobs/:id/release",
		Action:        "release_job",
		ResourceType:  "job",
		ResourceID:    "job-list-lightweight",
		QueryJSON:     `{"debug":true}`,
		RequestJSON:   `{"payload":"` + strings.Repeat("x", 1024) + `"}`,
		StatusCode:    500,
		Success:       false,
		Error:         "large error detail",
		ClientIP:      "127.0.0.1",
		UserAgent:     "large user agent",
		LatencyMs:     42,
		CreatedAt:     now,
	}
	if err := repo.CreateOperationAudit(audit); err != nil {
		t.Fatalf("CreateOperationAudit() error = %v", err)
	}

	audits, total, err := repo.ListOperationAudits(1, 20, store.OperationAuditQuery{})
	if err != nil {
		t.Fatalf("ListOperationAudits() error = %v", err)
	}
	if total != 1 || len(audits) != 1 {
		t.Fatalf("ListOperationAudits() total/len = %d/%d, want 1/1", total, len(audits))
	}
	if audits[0].QueryJSON != "" || audits[0].RequestJSON != "" || audits[0].UserAgent != "" || audits[0].Error != "" {
		t.Fatalf("ListOperationAudits() should omit detail payload: query=%q request=%q userAgent=%q error=%q", audits[0].QueryJSON, audits[0].RequestJSON, audits[0].UserAgent, audits[0].Error)
	}

	detail, err := repo.GetOperationAudit(audit.ID)
	if err != nil {
		t.Fatalf("GetOperationAudit() error = %v", err)
	}
	if detail.QueryJSON == "" || detail.RequestJSON == "" || detail.UserAgent == "" || detail.Error == "" {
		t.Fatalf("GetOperationAudit() should keep detail payload: query=%q request=%q userAgent=%q error=%q", detail.QueryJSON, detail.RequestJSON, detail.UserAgent, detail.Error)
	}
}

func TestAIToolCallListOmitsOutputPayload(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateLightweightListTestTables(t, db)

	repo := store.NewRepository(db)
	auth := lightweightListAuth()
	now := time.Now()
	if _, err := repo.CreateAIToolCall(domain.AIToolCall{
		ID:             "toolcall-list-lightweight",
		ConversationID: "conversation-list-lightweight",
		MessageID:      "message-list-lightweight",
		TenantID:       auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		ToolName:       "resource_scale_up_release",
		RiskLevel:      domain.AIToolRiskMedium,
		Status:         domain.AIToolCallStatusFailed,
		InputJSON:      `{"jobName":"List Lightweight Job"}`,
		OutputJSON:     `{"payload":"` + strings.Repeat("x", 1024) + `"}`,
		Error:          "failed with visible summary",
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatalf("CreateAIToolCall() error = %v", err)
	}

	calls, err := repo.ListAIToolCalls(auth.CurrentTenantID, "conversation-list-lightweight", 20)
	if err != nil {
		t.Fatalf("ListAIToolCalls() error = %v", err)
	}
	if len(calls) != 1 {
		t.Fatalf("ListAIToolCalls() len = %d, want 1", len(calls))
	}
	if calls[0].InputJSON == "" || calls[0].Error == "" {
		t.Fatalf("ListAIToolCalls() should keep visible fields: input=%q error=%q", calls[0].InputJSON, calls[0].Error)
	}
	if calls[0].OutputJSON != "" {
		t.Fatalf("ListAIToolCalls() should omit output payload, got %q", calls[0].OutputJSON)
	}
}

func TestSourceListOmitsConnectionDetailAndKeepsDetailComplete(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateLightweightListTestTables(t, db)

	repo := store.NewRepository(db)
	auth := lightweightListAuth()
	seedBackfillSensorTenant(t, repo, auth.CurrentTenantID)
	now := time.Now()
	source, err := repo.CreateSource(domain.SourceInstance{
		ID:                  "source-list-lightweight",
		TenantID:            auth.CurrentTenantID,
		ResourceScope:       domain.ResourceScopeTenantPrivate,
		CreatedBy:           auth.User.ID,
		Name:                "List Lightweight Source",
		Type:                domain.SourceTypeClickHouse,
		Protocol:            string(domain.ClickHouseProtocolHTTP),
		Host:                "clickhouse.example",
		Port:                8123,
		DatabaseName:        "analytics",
		DiscoveredDatabases: []string{"analytics", "reporting"},
		Username:            "admin",
		Password:            "secret",
		ConnectionOptions:   "socket_timeout=1800000",
		Status:              "ready",
		CreatedAt:           now,
		UpdatedAt:           now,
	})
	if err != nil {
		t.Fatalf("CreateSource() error = %v", err)
	}

	sources, err := repo.ListSources(auth.CurrentTenantID)
	if err != nil {
		t.Fatalf("ListSources() error = %v", err)
	}
	if len(sources) != 1 {
		t.Fatalf("ListSources() len = %d, want 1", len(sources))
	}
	if sources[0].Name != source.Name || sources[0].Host != source.Host || sources[0].DatabaseName != source.DatabaseName {
		t.Fatalf("ListSources() should keep visible list fields: got %+v", sources[0])
	}
	if len(sources[0].DiscoveredDatabases) != 2 || sources[0].DiscoveredDatabases[1] != "reporting" {
		t.Fatalf("ListSources() should keep discovered databases: got %+v", sources[0].DiscoveredDatabases)
	}
	if sources[0].Username != "" || sources[0].ConnectionOptions != "" {
		t.Fatalf("ListSources() should omit connection detail: username=%q options=%q", sources[0].Username, sources[0].ConnectionOptions)
	}

	detail, err := repo.GetSource(auth.CurrentTenantID, source.ID)
	if err != nil {
		t.Fatalf("GetSource() error = %v", err)
	}
	if detail.Username == "" || detail.ConnectionOptions == "" {
		t.Fatalf("GetSource() should keep connection detail: username=%q options=%q", detail.Username, detail.ConnectionOptions)
	}
}

func assertLightweightJobListItem(t *testing.T, got domain.SyncJob, want domain.SyncJob) {
	t.Helper()

	if got.ID != want.ID || got.Name != want.Name || got.SourceID != want.SourceID || got.TargetCatalog != want.TargetCatalog {
		t.Fatalf("list job product fields changed: got %+v want id=%q name=%q source=%q targetCatalog=%q", got, want.ID, want.Name, want.SourceID, want.TargetCatalog)
	}
	if got.ClickHouseSink.ColumnsSQL != "" {
		t.Fatalf("list job should omit ClickHouseSink.ColumnsSQL, got %q", got.ClickHouseSink.ColumnsSQL)
	}
	if got.SQLOverride != "" || got.FlinkDeploymentOverride != "" || got.CronJobOverride != "" {
		t.Fatalf("list job should omit override fields: sql=%q flink=%q cron=%q", got.SQLOverride, got.FlinkDeploymentOverride, got.CronJobOverride)
	}
	if got.CDCYAMLConfig != nil {
		t.Fatalf("list job should not preload CDC YAML config: %+v", got.CDCYAMLConfig)
	}
}

func lightweightListAuth() AuthContext {
	return AuthContext{
		User: AuthUser{
			ID:          "usr-lightweight-list-test",
			Username:    "lightweight-list-test",
			DisplayName: "Lightweight List Test",
		},
		CurrentTenantID:   "tenant-lightweight-list-test",
		CurrentTenantRole: domain.TenantRoleAdmin,
	}
}

func truncateLightweightListTestTables(t *testing.T, db *gorm.DB) {
	t.Helper()

	statement := strings.Join([]string{
		"TRUNCATE TABLE",
		"dag_node_runs,",
		"dag_runs,",
		"dag_edges,",
		"dag_nodes,",
		"dag_workflows,",
		"operation_audits,",
		"ai_action_audits,",
		"ai_tool_calls,",
		"ai_messages,",
		"ai_conversations,",
		"source_tables,",
		"source_instances,",
		"job_releases,",
		"job_run_events,",
		"job_runs,",
		"cdcyaml_job_configs,",
		"sync_jobs,",
		"user_tenant_memberships,",
		"app_users,",
		"tenants",
		"RESTART IDENTITY CASCADE",
	}, " ")
	if err := db.Exec(statement).Error; err != nil {
		t.Fatalf("truncate lightweight list test tables: %v", err)
	}
}
