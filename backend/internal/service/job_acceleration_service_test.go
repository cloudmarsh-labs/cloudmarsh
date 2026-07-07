package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type jobAccelerationTestFixture struct {
	repo            *store.Repository
	service         *JobAccelerationService
	lakehouseAssets *LakehouseAssetService
	auth            AuthContext
}

func TestJobAccelerationServiceGetBuildsDetailFromStoredConfigAndStatus(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)

	sourceTable := seedJobAccelerationSourceTable(t, fixture.repo, fixture.auth, "src-job-accel", "tbl-job-accel-orders")
	job := seedJobAccelerationLakehouseJob(t, fixture.repo, fixture.auth, sourceTable.SourceID, sourceTable.ID)
	target := seedJobAccelerationClickHouseSource(t, fixture.repo, fixture.auth, "src-clickhouse-accel", "lakehouse-ck-ha(湖仓内部对外加速ck)")

	createdAt := time.Date(2026, 6, 30, 9, 0, 0, 0, time.UTC)
	updatedAt := time.Date(2026, 6, 30, 9, 30, 0, 0, time.UTC)
	lastSyncAt := time.Date(2026, 6, 30, 10, 5, 0, 0, time.UTC)
	if _, err := fixture.repo.CreateJobAccelerationConfig(domain.JobAccelerationConfig{
		JobID:               job.ID,
		TenantID:            fixture.auth.CurrentTenantID,
		ResourceScope:       domain.ResourceScopeTenantPrivate,
		CreatedBy:           fixture.auth.User.ID,
		Catalog:             "lakehouse",
		DatabaseName:        "analytics",
		Table:               "orders",
		Enabled:             true,
		TargetSourceID:      target.ID,
		TargetCluster:       "lakehouse-ck-ha",
		EngineMode:          domain.JobAccelerationEngineModeReplacingMergeTree,
		VersionField:        "biz_time",
		PartitionEnabled:    true,
		PartitionExpression: "toYYYYMMDD(biz_time)",
		TTLDays:             7,
		CreatedAt:           createdAt,
		UpdatedAt:           updatedAt,
	}); err != nil {
		t.Fatalf("CreateJobAccelerationConfig() error = %v", err)
	}
	if _, err := fixture.repo.CreateJobAccelerationStatus(domain.JobAccelerationStatus{
		JobID:          job.ID,
		TenantID:       fixture.auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		Catalog:        "lakehouse",
		DatabaseName:   "analytics",
		Table:          "orders",
		Enabled:        true,
		State:          domain.JobAccelerationStateHealthy,
		StatusMessage:  "运行健康",
		LastSyncAt:     &lastSyncAt,
		LastSnapshotID: "snap-20260630-1005",
		LagSeconds:     120,
		LastRunID:      "accel-run-001",
		LastRunStatus:  domain.JobRunStatusSuccess,
		LastRowsSynced: 12345,
		RecentRuns: []domain.JobAccelerationRun{
			{
				ID:         "accel-run-001",
				Label:      "10:05 同步",
				State:      domain.JobAccelerationStateHealthy,
				FinishedAt: &lastSyncAt,
				SnapshotID: "snap-20260630-1005",
				RowsSynced: 12345,
				LagSeconds: 120,
			},
		},
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}); err != nil {
		t.Fatalf("CreateJobAccelerationStatus() error = %v", err)
	}

	detail, err := fixture.service.Get(fixture.auth, job.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	if detail.JobID != job.ID {
		t.Fatalf("detail.JobID = %q, want %q", detail.JobID, job.ID)
	}
	if detail.AssetID != EncodeLakehouseAssetID("lakehouse", "analytics", "orders") {
		t.Fatalf("detail.AssetID = %q", detail.AssetID)
	}
	if len(detail.Fields) != 3 {
		t.Fatalf("len(detail.Fields) = %d, want 3", len(detail.Fields))
	}
	fieldsByName := make(map[string]LakehouseAssetField, len(detail.Fields))
	for _, field := range detail.Fields {
		fieldsByName[field.Name] = field
	}
	if field, ok := fieldsByName["order_id"]; !ok || !field.IsPrimaryKey {
		t.Fatalf("detail.Fields missing primary key order_id: %+v", detail.Fields)
	}
	if _, ok := fieldsByName["biz_time"]; !ok {
		t.Fatalf("detail.Fields missing biz_time: %+v", detail.Fields)
	}
	if detail.Config.Enabled != true {
		t.Fatal("detail.Config.Enabled = false, want true")
	}
	if detail.Config.TargetSourceID != target.ID {
		t.Fatalf("detail.Config.TargetSourceID = %q, want %q", detail.Config.TargetSourceID, target.ID)
	}
	if detail.Config.TargetCluster != "{cluster}" {
		t.Fatalf("detail.Config.TargetCluster = %q, want ClickHouse cluster macro", detail.Config.TargetCluster)
	}
	if detail.Config.EngineMode != JobAccelerationEngineReplacingMergeTree {
		t.Fatalf("detail.Config.EngineMode = %q, want %q", detail.Config.EngineMode, JobAccelerationEngineReplacingMergeTree)
	}
	if detail.Config.VersionField != "biz_time" {
		t.Fatalf("detail.Config.VersionField = %q, want biz_time", detail.Config.VersionField)
	}
	if detail.Config.TTLDays != 7 {
		t.Fatalf("detail.Config.TTLDays = %d, want 7", detail.Config.TTLDays)
	}
	if detail.TargetSource == nil {
		t.Fatal("detail.TargetSource = nil, want matched ClickHouse target")
	}
	if detail.TargetSource.ID != target.ID {
		t.Fatalf("detail.TargetSource.ID = %q, want %q", detail.TargetSource.ID, target.ID)
	}
	if detail.TargetSource.Name != target.Name {
		t.Fatalf("detail.TargetSource.Name = %q, want %q", detail.TargetSource.Name, target.Name)
	}
	if detail.Preview.TargetDatabase != "analytics" {
		t.Fatalf("detail.Preview.TargetDatabase = %q, want analytics", detail.Preview.TargetDatabase)
	}
	if detail.Preview.TargetTable != "orders" {
		t.Fatalf("detail.Preview.TargetTable = %q, want orders", detail.Preview.TargetTable)
	}
	if detail.Preview.EngineLabel != "主键合并" {
		t.Fatalf("detail.Preview.EngineLabel = %q, want 主键合并", detail.Preview.EngineLabel)
	}
	if detail.Preview.FlinkSQL == "" {
		t.Fatal("detail.Preview.FlinkSQL = empty, want generated Flink SQL when target source exists")
	}
	if !strings.Contains(detail.Preview.FlinkSQL, "jdbc:clickhouse://clickhouse.example:8123/analytics?compress=0&decompress=0") {
		t.Fatalf("detail.Preview.FlinkSQL missing ClickHouse sink URL:\n%s", detail.Preview.FlinkSQL)
	}
	if !strings.Contains(detail.Preview.FlinkSQL, "OPTIONS('streaming'='true', 'monitor-interval'='30s')") {
		t.Fatalf("detail.Preview.FlinkSQL missing Iceberg streaming read hint:\n%s", detail.Preview.FlinkSQL)
	}
	if strings.Contains(detail.Preview.FlinkSQL, "SET execution.runtime-mode") {
		t.Fatalf("detail.Preview.FlinkSQL should rely on acceleration runner injected config, not SQL SET:\n%s", detail.Preview.FlinkSQL)
	}
	if strings.Contains(detail.Preview.FlinkSQL, "SET table.dynamic-table-options.enabled") {
		t.Fatalf("detail.Preview.FlinkSQL should rely on acceleration runner injected config, not SQL SET:\n%s", detail.Preview.FlinkSQL)
	}
	if !strings.Contains(detail.Preview.DDL, "CREATE TABLE IF NOT EXISTS `analytics`.`orders`") {
		t.Fatalf("detail.Preview.DDL missing target table DDL:\n%s", detail.Preview.DDL)
	}
	if !strings.Contains(detail.Preview.DDL, "CREATE TABLE IF NOT EXISTS `analytics`.`orders_local`") {
		t.Fatalf("detail.Preview.DDL missing local table DDL:\n%s", detail.Preview.DDL)
	}
	if !strings.Contains(detail.Preview.DDL, "ENGINE = ReplicatedReplacingMergeTree") {
		t.Fatalf("detail.Preview.DDL missing replicated replacing engine:\n%s", detail.Preview.DDL)
	}
	if !strings.Contains(detail.Preview.DDL, "ENGINE = Distributed(") {
		t.Fatalf("detail.Preview.DDL missing distributed table engine:\n%s", detail.Preview.DDL)
	}
	if !strings.Contains(detail.Preview.DDL, "cityHash64(`order_id`, `biz_time`)") {
		t.Fatalf("detail.Preview.DDL missing stable distributed sharding key:\n%s", detail.Preview.DDL)
	}
	if !strings.Contains(detail.Preview.DDL, "ON CLUSTER '{cluster}'") {
		t.Fatalf("detail.Preview.DDL missing ClickHouse cluster macro:\n%s", detail.Preview.DDL)
	}
	if !strings.Contains(detail.Preview.DDL, "ORDER BY (`order_id`, `biz_time`)") {
		t.Fatalf("detail.Preview.DDL missing stable order by:\n%s", detail.Preview.DDL)
	}
	if detail.Preview.FlinkDeploymentYAML == "" {
		t.Fatal("detail.Preview.FlinkDeploymentYAML = empty, want generated runtime manifest")
	}
	if !strings.Contains(detail.Preview.FlinkDeploymentYAML, `execution.runtime-mode: "streaming"`) {
		t.Fatalf("detail.Preview.FlinkDeploymentYAML missing streaming runtime mode:\n%s", detail.Preview.FlinkDeploymentYAML)
	}
	if !strings.Contains(detail.Preview.FlinkDeploymentYAML, `table.dynamic-table-options.enabled: "true"`) {
		t.Fatalf("detail.Preview.FlinkDeploymentYAML missing dynamic table options:\n%s", detail.Preview.FlinkDeploymentYAML)
	}
	if !strings.Contains(detail.Preview.FlinkDeploymentYAML, `lakehouse-acceleration-runner-ci.jar`) {
		t.Fatalf("detail.Preview.FlinkDeploymentYAML missing acceleration runner jar:\n%s", detail.Preview.FlinkDeploymentYAML)
	}
	if !strings.Contains(detail.Preview.FlinkDeploymentYAML, `USRLIB_DIR=${SHARED_ROOT}/acceleration-usrlib`) {
		t.Fatalf("detail.Preview.FlinkDeploymentYAML should download acceleration runner into isolated usrlib:\n%s", detail.Preview.FlinkDeploymentYAML)
	}
	if !strings.Contains(detail.Preview.FlinkDeploymentYAML, `subPath: acceleration-usrlib`) {
		t.Fatalf("detail.Preview.FlinkDeploymentYAML should mount isolated acceleration usrlib:\n%s", detail.Preview.FlinkDeploymentYAML)
	}
	if strings.Contains(detail.Preview.FlinkDeploymentYAML, `USRLIB_DIR=${SHARED_ROOT}/usrlib`) {
		t.Fatalf("detail.Preview.FlinkDeploymentYAML should not download acceleration runner into shared ordinary usrlib:\n%s", detail.Preview.FlinkDeploymentYAML)
	}
	if strings.Contains(detail.Preview.FlinkDeploymentYAML, `subPath: usrlib`) {
		t.Fatalf("detail.Preview.FlinkDeploymentYAML should not mount ordinary usrlib for acceleration runner:\n%s", detail.Preview.FlinkDeploymentYAML)
	}
	if !strings.Contains(detail.Preview.FlinkDeploymentYAML, `entryClass: com.lakehouse.flink.acceleration.AccelerationSqlRunner`) {
		t.Fatalf("detail.Preview.FlinkDeploymentYAML missing acceleration runner entryClass:\n%s", detail.Preview.FlinkDeploymentYAML)
	}
	if strings.Contains(detail.Preview.FlinkDeploymentYAML, `org.apache.flink.examples.SqlRunner`) {
		t.Fatalf("detail.Preview.FlinkDeploymentYAML should not use example SqlRunner:\n%s", detail.Preview.FlinkDeploymentYAML)
	}
	if !strings.Contains(detail.Preview.FlinkDeploymentYAML, `/rendered-sql/config.yaml`) {
		t.Fatalf("detail.Preview.FlinkDeploymentYAML missing runner config path:\n%s", detail.Preview.FlinkDeploymentYAML)
	}
	if !strings.Contains(detail.Preview.FlinkDeploymentYAML, `/rendered-sql/statements.sql`) {
		t.Fatalf("detail.Preview.FlinkDeploymentYAML missing rendered statements path:\n%s", detail.Preview.FlinkDeploymentYAML)
	}
	if !strings.Contains(detail.Preview.RunnerConfigYAML, `mode: "upsert_latest"`) {
		t.Fatalf("detail.Preview.RunnerConfigYAML missing upsert mode:\n%s", detail.Preview.RunnerConfigYAML)
	}
	if !strings.Contains(detail.Preview.RunnerConfigYAML, `sqlFile: "/rendered-sql/statements.sql"`) {
		t.Fatalf("detail.Preview.RunnerConfigYAML missing external SQL file path:\n%s", detail.Preview.RunnerConfigYAML)
	}
	if !strings.Contains(detail.Preview.RunnerConfigYAML, `localTable: "orders_local"`) {
		t.Fatalf("detail.Preview.RunnerConfigYAML missing ClickHouse local table:\n%s", detail.Preview.RunnerConfigYAML)
	}
	if !strings.Contains(detail.Preview.RunnerConfigYAML, `cluster: "{cluster}"`) {
		t.Fatalf("detail.Preview.RunnerConfigYAML missing ClickHouse cluster macro:\n%s", detail.Preview.RunnerConfigYAML)
	}
	if strings.Contains(detail.Preview.RunnerConfigYAML, `sql: |`) {
		t.Fatalf("detail.Preview.RunnerConfigYAML should not embed SQL:\n%s", detail.Preview.RunnerConfigYAML)
	}
	if !strings.Contains(detail.Preview.RunnerConfigYAML, `id: "analytics.orders"`) {
		t.Fatalf("detail.Preview.RunnerConfigYAML missing stable sync id:\n%s", detail.Preview.RunnerConfigYAML)
	}
	if len(detail.Preview.Artifacts) != 4 {
		t.Fatalf("len(detail.Preview.Artifacts) = %d, want 4", len(detail.Preview.Artifacts))
	}
	artifactsByKey := make(map[string]JobAccelerationArtifact, len(detail.Preview.Artifacts))
	for _, artifact := range detail.Preview.Artifacts {
		artifactsByKey[artifact.Key] = artifact
	}
	runnerConfigArtifact, ok := artifactsByKey["runner-config"]
	if !ok {
		t.Fatalf("detail.Preview.Artifacts missing runner-config: %+v", detail.Preview.Artifacts)
	}
	if runnerConfigArtifact.Language != "yaml" || strings.TrimSpace(runnerConfigArtifact.Content) == "" {
		t.Fatalf("runner-config artifact = %+v, want non-empty YAML content", runnerConfigArtifact)
	}
	if strings.Contains(detail.Preview.Resources.FlinkDeploymentName, "scheduler") {
		t.Fatalf("detail.Preview.Resources.FlinkDeploymentName = %q, want runtime deployment name", detail.Preview.Resources.FlinkDeploymentName)
	}
	if detail.Status.Mode != LakehouseAssetAccelerationModeLatest {
		t.Fatalf("detail.Status.Mode = %q, want %q", detail.Status.Mode, LakehouseAssetAccelerationModeLatest)
	}
	if detail.Status.EngineStrategy != LakehouseAssetAccelerationEngineStrategyLatest {
		t.Fatalf("detail.Status.EngineStrategy = %q, want %q", detail.Status.EngineStrategy, LakehouseAssetAccelerationEngineStrategyLatest)
	}
	if detail.Status.TargetCluster != "{cluster}" {
		t.Fatalf("detail.Status.TargetCluster = %q, want ClickHouse cluster macro", detail.Status.TargetCluster)
	}
	if detail.Status.TargetDatabase != "analytics" || detail.Status.TargetTable != "orders" {
		t.Fatalf("detail.Status target = %s.%s, want analytics.orders", detail.Status.TargetDatabase, detail.Status.TargetTable)
	}
	if detail.Status.BusinessTimeField != "biz_time" {
		t.Fatalf("detail.Status.BusinessTimeField = %q, want biz_time", detail.Status.BusinessTimeField)
	}
	if detail.Status.LastSnapshotID != "snap-20260630-1005" {
		t.Fatalf("detail.Status.LastSnapshotID = %q, want persisted snapshot id", detail.Status.LastSnapshotID)
	}
	if detail.Status.LagDisplay != "2 分钟" {
		t.Fatalf("detail.Status.LagDisplay = %q, want 2 分钟", detail.Status.LagDisplay)
	}
	if detail.Status.LastRunID != "accel-run-001" {
		t.Fatalf("detail.Status.LastRunID = %q, want accel-run-001", detail.Status.LastRunID)
	}
	if detail.Status.LastRowsSynced != 12345 {
		t.Fatalf("detail.Status.LastRowsSynced = %d, want 12345", detail.Status.LastRowsSynced)
	}
	if len(detail.Status.RecentRuns) != 1 {
		t.Fatalf("len(detail.Status.RecentRuns) = %d, want 1", len(detail.Status.RecentRuns))
	}
	if detail.Status.RecentRuns[0].SnapshotID != "snap-20260630-1005" {
		t.Fatalf("detail.Status.RecentRuns[0].SnapshotID = %q, want persisted snapshot id", detail.Status.RecentRuns[0].SnapshotID)
	}
	if detail.Status.RecentRuns[0].RowsDisplay == "" || detail.Status.RecentRuns[0].RowsDisplay == "未知" {
		t.Fatalf("detail.Status.RecentRuns[0].RowsDisplay = %q, want formatted row count", detail.Status.RecentRuns[0].RowsDisplay)
	}
	if detail.Runtime.State != domain.JobAccelerationStateHealthy {
		t.Fatalf("detail.Runtime.State = %q, want %q", detail.Runtime.State, domain.JobAccelerationStateHealthy)
	}
	if detail.Runtime.LastSnapshotID != "snap-20260630-1005" {
		t.Fatalf("detail.Runtime.LastSnapshotID = %q, want persisted snapshot id", detail.Runtime.LastSnapshotID)
	}
	if detail.UpdatedAt == nil || !detail.UpdatedAt.Equal(updatedAt) {
		t.Fatalf("detail.UpdatedAt = %v, want %v", detail.UpdatedAt, updatedAt)
	}
	if len(detail.Warnings) != 0 {
		t.Fatalf("detail.Warnings = %+v, want empty warnings", detail.Warnings)
	}
}

func TestJobAccelerationRuntimePreviewDisablesCronJobAndPatchesRestartNonce(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)

	sourceTable := seedJobAccelerationSourceTable(t, fixture.repo, fixture.auth, "src-job-accel-runtime", "tbl-job-accel-runtime")
	job := seedJobAccelerationLakehouseJob(t, fixture.repo, fixture.auth, sourceTable.SourceID, sourceTable.ID)
	target := seedJobAccelerationClickHouseSource(t, fixture.repo, fixture.auth, "src-clickhouse-accel-runtime", "lakehouse-ck-ha")

	resolved, err := fixture.service.resolveDetailContext(fixture.auth, job.ID)
	if err != nil {
		t.Fatalf("resolveDetailContext() error = %v", err)
	}
	resolved.config = JobAccelerationConfig{
		Enabled:             true,
		TargetSourceID:      target.ID,
		TargetCluster:       "lakehouse-ck-ha",
		EngineMode:          JobAccelerationEngineReplacingMergeTree,
		VersionField:        "biz_time",
		PartitionEnabled:    true,
		PartitionExpression: "toYYYYMMDD(biz_time)",
		TTLDays:             0,
	}
	resolved.target = &target

	preview, runtimeJob, _, err := fixture.service.buildAccelerationRuntime(fixture.auth, resolved)
	if err != nil {
		t.Fatalf("buildAccelerationRuntime() error = %v", err)
	}
	if runtimeJob.Schedule.Enabled {
		t.Fatal("runtimeJob.Schedule.Enabled = true, want long-running FlinkDeployment without scheduler")
	}
	if runtimeJob.JobType != domain.JobTypeAcceleration {
		t.Fatalf("runtimeJob.JobType = %q, want acceleration", runtimeJob.JobType)
	}
	if strings.HasPrefix(runtimeJob.ID, "accel-") && len(runtimeJob.ID) <= len("accel-")+8 {
		t.Fatalf("runtimeJob.ID = %q, want stable task-specific id longer than short suffix", runtimeJob.ID)
	}
	if preview.Resources.FlinkDeploymentName != fixture.service.templates.ResourceRefs(runtimeJob).FlinkDeploymentName {
		t.Fatalf("preview runtime resources = %q, want actual runtime resource %q", preview.Resources.FlinkDeploymentName, fixture.service.templates.ResourceRefs(runtimeJob).FlinkDeploymentName)
	}

	runtimePreview, err := fixture.service.buildAccelerationRuntimePreview(preview, runtimeJob)
	if err != nil {
		t.Fatalf("buildAccelerationRuntimePreview() error = %v", err)
	}
	if strings.TrimSpace(runtimePreview.CronJobYAML) == "" || !strings.HasPrefix(strings.TrimSpace(runtimePreview.CronJobYAML), "#") {
		t.Fatalf("runtimePreview.CronJobYAML = %q, want disabled comment", runtimePreview.CronJobYAML)
	}
	if strings.Contains(runtimePreview.CronJobYAML, "kind: CronJob") {
		t.Fatalf("runtimePreview.CronJobYAML should not contain CronJob manifest:\n%s", runtimePreview.CronJobYAML)
	}
	if !strings.Contains(runtimePreview.FlinkDeploymentYAML, "kind: FlinkDeployment") {
		t.Fatalf("runtimePreview.FlinkDeploymentYAML missing FlinkDeployment:\n%s", runtimePreview.FlinkDeploymentYAML)
	}
	if !strings.Contains(runtimePreview.FlinkDeploymentYAML, "restartNonce") {
		t.Fatalf("runtimePreview.FlinkDeploymentYAML missing patched restartNonce:\n%s", runtimePreview.FlinkDeploymentYAML)
	}
	if !strings.Contains(runtimePreview.FlinkDeploymentYAML, "/sql-template/config.yaml") ||
		!strings.Contains(runtimePreview.FlinkDeploymentYAML, "/rendered-sql/config.yaml") {
		t.Fatalf("runtimePreview.FlinkDeploymentYAML missing config.yaml paths:\n%s", runtimePreview.FlinkDeploymentYAML)
	}
	if !strings.Contains(runtimePreview.FlinkDeploymentYAML, "/sql-template/statements.sql") ||
		!strings.Contains(runtimePreview.FlinkDeploymentYAML, "/rendered-sql/statements.sql") {
		t.Fatalf("runtimePreview.FlinkDeploymentYAML missing statements.sql paths:\n%s", runtimePreview.FlinkDeploymentYAML)
	}
	configMapYAML := fixture.service.templates.BuildConfigMapYAML(runtimeJob, runtimePreview)
	if !strings.Contains(configMapYAML, "config.yaml: |") {
		t.Fatalf("ConfigMap missing config.yaml artifact:\n%s", configMapYAML)
	}
	if !strings.Contains(configMapYAML, "statements.sql: |") {
		t.Fatalf("ConfigMap missing statements.sql artifact:\n%s", configMapYAML)
	}
	if !strings.Contains(configMapYAML, "INSERT INTO") {
		t.Fatalf("ConfigMap statements.sql missing SQL content:\n%s", configMapYAML)
	}
	if err := fixture.service.templates.ValidateRuntimeArtifactNames(runtimeJob, runtimePreview.FlinkDeploymentYAML, runtimePreview.CronJobYAML); err != nil {
		t.Fatalf("ValidateRuntimeArtifactNames() error = %v", err)
	}
}

func TestJobAccelerationArtifactsRespectJobOverrides(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)

	sourceTable := seedJobAccelerationSourceTable(t, fixture.repo, fixture.auth, "src-job-accel-override", "tbl-job-accel-override")
	job := seedJobAccelerationLakehouseJob(t, fixture.repo, fixture.auth, sourceTable.SourceID, sourceTable.ID)
	target := seedJobAccelerationClickHouseSource(t, fixture.repo, fixture.auth, "src-clickhouse-accel-override", "lakehouse-ck-ha")

	if _, err := fixture.repo.UpsertJobAccelerationConfig(domain.JobAccelerationConfig{
		JobID:          job.ID,
		TenantID:       fixture.auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		CreatedBy:      fixture.auth.User.ID,
		Catalog:        "lakehouse",
		DatabaseName:   "analytics",
		Table:          "orders",
		Enabled:        true,
		TargetSourceID: target.ID,
		TargetCluster:  "lakehouse-ck-ha",
		EngineMode:     domain.JobAccelerationEngineModeReplacingMergeTree,
		VersionField:   "biz_time",
	}); err != nil {
		t.Fatalf("UpsertJobAccelerationConfig() error = %v", err)
	}

	detail, err := fixture.service.Get(fixture.auth, job.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	overrideConfig := strings.Join([]string{
		`version: 1`,
		`mode: "upsert_latest"`,
		`sqlFile: "/rendered-sql/statements.sql"`,
		`note: "custom override"`,
	}, "\n")
	overrideDeployment := strings.Replace(
		detail.Preview.FlinkDeploymentYAML,
		`execution.runtime-mode: "streaming"`,
		`execution.runtime-mode: "batch"`,
		1,
	)

	job.SQLMode = domain.SQLModeCustom
	job.SQLOverride = overrideConfig
	job.FlinkDeploymentOverride = overrideDeployment
	job.UpdatedAt = time.Now().UTC()
	if err := fixture.repo.UpdateJob(job); err != nil {
		t.Fatalf("UpdateJob() error = %v", err)
	}

	detail, err = fixture.service.Get(fixture.auth, job.ID)
	if err != nil {
		t.Fatalf("Get() with overrides error = %v", err)
	}
	if strings.TrimSpace(detail.Preview.RunnerConfigYAML) != overrideConfig {
		t.Fatalf("detail.Preview.RunnerConfigYAML = %q, want override", detail.Preview.RunnerConfigYAML)
	}
	if !strings.Contains(detail.Preview.FlinkDeploymentYAML, `execution.runtime-mode: "batch"`) {
		t.Fatalf("detail.Preview.FlinkDeploymentYAML missing override content:\n%s", detail.Preview.FlinkDeploymentYAML)
	}

	resolved, err := fixture.service.resolveDetailContext(fixture.auth, job.ID)
	if err != nil {
		t.Fatalf("resolveDetailContext() error = %v", err)
	}
	preview, runtimeJob, _, err := fixture.service.buildAccelerationRuntime(fixture.auth, resolved)
	if err != nil {
		t.Fatalf("buildAccelerationRuntime() error = %v", err)
	}
	runtimePreview, err := fixture.service.buildAccelerationRuntimePreview(preview, runtimeJob)
	if err != nil {
		t.Fatalf("buildAccelerationRuntimePreview() error = %v", err)
	}
	if strings.TrimSpace(runtimePreview.AdditionalFiles["config.yaml"]) != overrideConfig {
		t.Fatalf("runtimePreview config.yaml = %q, want override", runtimePreview.AdditionalFiles["config.yaml"])
	}
	if !strings.Contains(runtimePreview.FlinkDeploymentYAML, `execution.runtime-mode: "batch"`) {
		t.Fatalf("runtimePreview.FlinkDeploymentYAML missing override content:\n%s", runtimePreview.FlinkDeploymentYAML)
	}
}

func TestJobAccelerationUpdateArtifactsAcceptsRuntimeAccelerationNames(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)

	sourceTable := seedJobAccelerationSourceTable(t, fixture.repo, fixture.auth, "src-job-accel-artifact-save", "tbl-job-accel-artifact-save")
	job := seedJobAccelerationLakehouseJob(t, fixture.repo, fixture.auth, sourceTable.SourceID, sourceTable.ID)
	target := seedJobAccelerationClickHouseSource(t, fixture.repo, fixture.auth, "src-clickhouse-accel-artifact-save", "lakehouse-ck-ha")

	if _, err := fixture.repo.UpsertJobAccelerationConfig(domain.JobAccelerationConfig{
		JobID:          job.ID,
		TenantID:       fixture.auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		CreatedBy:      fixture.auth.User.ID,
		Catalog:        "lakehouse",
		DatabaseName:   "analytics",
		Table:          "orders",
		Enabled:        true,
		TargetSourceID: target.ID,
		TargetCluster:  "lakehouse-ck-ha",
		EngineMode:     domain.JobAccelerationEngineModeReplacingMergeTree,
		VersionField:   "biz_time",
	}); err != nil {
		t.Fatalf("UpsertJobAccelerationConfig() error = %v", err)
	}

	detail, err := fixture.service.Get(fixture.auth, job.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	preview, err := fixture.service.UpdateArtifacts(fixture.auth, job.ID, UpdateJobArtifactsInput{
		SQL: strings.Join([]string{
			"version: 1",
			`mode: "upsert_latest"`,
			`sqlFile: "/rendered-sql/statements.sql"`,
		}, "\n"),
		FlinkDeploymentYAML: detail.Preview.FlinkDeploymentYAML,
		CronJobYAML:         jobAccelerationCronJobDisabledYAML,
	})
	if err != nil {
		t.Fatalf("UpdateArtifacts() error = %v", err)
	}
	if strings.TrimSpace(preview.SQL) == "" {
		t.Fatal("UpdateArtifacts() returned empty config.yaml preview")
	}
	if !strings.Contains(preview.FlinkDeploymentYAML, "kind: FlinkDeployment") {
		t.Fatalf("UpdateArtifacts() returned invalid FlinkDeployment preview:\n%s", preview.FlinkDeploymentYAML)
	}

	saved, err := fixture.repo.GetJob(fixture.auth.CurrentTenantID, job.ID)
	if err != nil {
		t.Fatalf("GetJob() error = %v", err)
	}
	if strings.TrimSpace(saved.SQLOverride) != strings.TrimSpace(preview.SQL) {
		t.Fatalf("saved.SQLOverride = %q, want %q", saved.SQLOverride, preview.SQL)
	}
	if strings.TrimSpace(saved.FlinkDeploymentOverride) != strings.TrimSpace(preview.FlinkDeploymentYAML) {
		t.Fatal("saved.FlinkDeploymentOverride did not persist acceleration runtime manifest")
	}
}

func TestJobAccelerationUpdateArtifactsRejectsOrdinarySyncDeployment(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)

	sourceTable := seedJobAccelerationSourceTable(t, fixture.repo, fixture.auth, "src-job-accel-artifact-reject", "tbl-job-accel-artifact-reject")
	job := seedJobAccelerationLakehouseJob(t, fixture.repo, fixture.auth, sourceTable.SourceID, sourceTable.ID)
	target := seedJobAccelerationClickHouseSource(t, fixture.repo, fixture.auth, "src-clickhouse-accel-artifact-reject", "lakehouse-ck-ha")

	if _, err := fixture.repo.UpsertJobAccelerationConfig(domain.JobAccelerationConfig{
		JobID:          job.ID,
		TenantID:       fixture.auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		CreatedBy:      fixture.auth.User.ID,
		Catalog:        "lakehouse",
		DatabaseName:   "analytics",
		Table:          "orders",
		Enabled:        true,
		TargetSourceID: target.ID,
		TargetCluster:  "lakehouse-ck-ha",
		EngineMode:     domain.JobAccelerationEngineModeReplacingMergeTree,
		VersionField:   "biz_time",
	}); err != nil {
		t.Fatalf("UpsertJobAccelerationConfig() error = %v", err)
	}

	detail, err := fixture.service.Get(fixture.auth, job.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	ordinaryDeployment := strings.ReplaceAll(detail.Preview.FlinkDeploymentYAML, "lakehouse-acceleration-runner-ci.jar", "flink-sql-runner-example-1.2.0.jar")
	ordinaryDeployment = strings.ReplaceAll(ordinaryDeployment, "lakehouse-acceleration-runner", "flink-sql-runner-example")
	ordinaryDeployment = strings.ReplaceAll(ordinaryDeployment, "com.lakehouse.flink.acceleration.AccelerationSqlRunner", "org.apache.flink.examples.SqlRunner")
	ordinaryDeployment = strings.ReplaceAll(ordinaryDeployment, "acceleration-usrlib", "usrlib")

	_, err = fixture.service.UpdateArtifacts(fixture.auth, job.ID, UpdateJobArtifactsInput{
		SQL: strings.Join([]string{
			"version: 1",
			`mode: "upsert_latest"`,
			`sqlFile: "/rendered-sql/statements.sql"`,
		}, "\n"),
		FlinkDeploymentYAML: ordinaryDeployment,
		CronJobYAML:         jobAccelerationCronJobDisabledYAML,
	})
	if err == nil {
		t.Fatal("UpdateArtifacts() succeeded, want ordinary sync FlinkDeployment rejected for acceleration job")
	}
	if !strings.Contains(err.Error(), "任务加速 FlinkDeployment") {
		t.Fatalf("UpdateArtifacts() error = %v, want acceleration manifest validation error", err)
	}
}

func TestJobAccelerationGetIgnoresLegacySyncOverridesOnPrimaryJob(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)

	sourceTable := seedJobAccelerationSourceTable(t, fixture.repo, fixture.auth, "src-job-accel-legacy", "tbl-job-accel-legacy")
	job := seedJobAccelerationLakehouseJob(t, fixture.repo, fixture.auth, sourceTable.SourceID, sourceTable.ID)
	target := seedJobAccelerationClickHouseSource(t, fixture.repo, fixture.auth, "src-clickhouse-accel-legacy", "lakehouse-ck-ha")

	if _, err := fixture.repo.UpsertJobAccelerationConfig(domain.JobAccelerationConfig{
		JobID:          job.ID,
		TenantID:       fixture.auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		CreatedBy:      fixture.auth.User.ID,
		Catalog:        "lakehouse",
		DatabaseName:   "analytics",
		Table:          "orders",
		Enabled:        true,
		TargetSourceID: target.ID,
		TargetCluster:  "lakehouse-ck-ha",
		EngineMode:     domain.JobAccelerationEngineModeReplacingMergeTree,
		VersionField:   "biz_time",
	}); err != nil {
		t.Fatalf("UpsertJobAccelerationConfig() error = %v", err)
	}

	job.SQLMode = domain.SQLModeCustom
	job.SQLOverride = "INSERT INTO foo SELECT * FROM bar;"
	job.FlinkDeploymentOverride = strings.Join([]string{
		"apiVersion: flink.apache.org/v1beta1",
		"kind: FlinkDeployment",
		"metadata:",
		`  name: "sync-1782716749341506633"`,
	}, "\n")
	job.UpdatedAt = time.Now().UTC()
	if err := fixture.repo.UpdateJob(job); err != nil {
		t.Fatalf("UpdateJob() error = %v", err)
	}

	detail, err := fixture.service.Get(fixture.auth, job.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	if strings.TrimSpace(detail.Preview.RunnerConfigYAML) == "" {
		t.Fatal("detail.Preview.RunnerConfigYAML = empty, want generated acceleration config")
	}
	if !strings.Contains(detail.Preview.RunnerConfigYAML, `sqlFile: "/rendered-sql/statements.sql"`) {
		t.Fatalf("detail.Preview.RunnerConfigYAML missing generated runner config:\n%s", detail.Preview.RunnerConfigYAML)
	}
	if strings.Contains(detail.Preview.RunnerConfigYAML, "INSERT INTO foo") {
		t.Fatalf("detail.Preview.RunnerConfigYAML should ignore legacy sync SQL override:\n%s", detail.Preview.RunnerConfigYAML)
	}
	if strings.Contains(detail.Preview.FlinkDeploymentYAML, `name: "sync-1782716749341506633"`) {
		t.Fatalf("detail.Preview.FlinkDeploymentYAML should ignore legacy sync manifest override:\n%s", detail.Preview.FlinkDeploymentYAML)
	}
	if !strings.Contains(detail.Preview.FlinkDeploymentYAML, `name: "sync-`) {
		t.Fatalf("detail.Preview.FlinkDeploymentYAML missing managed sync runtime name:\n%s", detail.Preview.FlinkDeploymentYAML)
	}
}

func TestJobAccelerationArtifactsNormalizeManagedRunnerConfigID(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)

	sourceTable := seedJobAccelerationSourceTable(t, fixture.repo, fixture.auth, "src-job-accel-managed-override", "tbl-job-accel-managed-override")
	job := seedJobAccelerationLakehouseJob(t, fixture.repo, fixture.auth, sourceTable.SourceID, sourceTable.ID)
	target := seedJobAccelerationClickHouseSource(t, fixture.repo, fixture.auth, "src-clickhouse-accel-managed-override", "lakehouse-ck-ha")

	if _, err := fixture.repo.UpsertJobAccelerationConfig(domain.JobAccelerationConfig{
		JobID:          job.ID,
		TenantID:       fixture.auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		CreatedBy:      fixture.auth.User.ID,
		Catalog:        "lakehouse",
		DatabaseName:   "analytics",
		Table:          "orders",
		Enabled:        true,
		TargetSourceID: target.ID,
		TargetCluster:  "lakehouse-ck-ha",
		EngineMode:     domain.JobAccelerationEngineModeReplacingMergeTree,
		VersionField:   "biz_time",
	}); err != nil {
		t.Fatalf("UpsertJobAccelerationConfig() error = %v", err)
	}

	detail, err := fixture.service.Get(fixture.auth, job.ID)
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}

	staleSyncID := `id: "lakehouse.analytics.orders.analytics.orders"`
	overrideConfig := strings.ReplaceAll(detail.Preview.RunnerConfigYAML, "\n  ", "\n    ")
	overrideConfig = strings.Replace(overrideConfig, `id: "analytics.orders"`, staleSyncID, 1)

	preview, err := fixture.service.UpdateArtifacts(fixture.auth, job.ID, UpdateJobArtifactsInput{
		SQL:                 overrideConfig,
		FlinkDeploymentYAML: detail.Preview.FlinkDeploymentYAML,
		CronJobYAML:         jobAccelerationCronJobDisabledYAML,
	})
	if err != nil {
		t.Fatalf("UpdateArtifacts() error = %v", err)
	}

	if strings.Contains(preview.SQL, staleSyncID) {
		t.Fatalf("preview.SQL kept duplicated sync id:\n%s", preview.SQL)
	}
	if !strings.Contains(preview.SQL, `id: "analytics.orders"`) {
		t.Fatalf("preview.SQL missing managed short sync id:\n%s", preview.SQL)
	}
	if !strings.Contains(preview.SQL, "\n  database: \"analytics\"") {
		t.Fatalf("preview.SQL should keep section fields at two-space indent:\n%s", preview.SQL)
	}
	if strings.Contains(preview.SQL, "\n    database: \"analytics\"") {
		t.Fatalf("preview.SQL kept four-space section field indent:\n%s", preview.SQL)
	}
}

func TestPersistAccelerationJobStatusUpdatesAccelerationJob(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)

	now := time.Now().UTC()
	job, err := fixture.repo.CreateJob(domain.SyncJob{
		ID:             "job-accel-runtime-status",
		TenantID:       fixture.auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		CreatedBy:      fixture.auth.User.ID,
		JobType:        domain.JobTypeAcceleration,
		Name:           "Orders Acceleration",
		RuntimeName:    "accel-orders",
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "analytics",
		SourceTable:    "orders",
		TargetSourceID: "src-clickhouse-status",
		TargetDatabase: "analytics",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeCustom,
		Status:         domain.JobStatusDraft,
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if err != nil {
		t.Fatalf("CreateJob() error = %v", err)
	}

	if err := fixture.service.persistAccelerationJobStatus(job, domain.JobStatusPublished); err != nil {
		t.Fatalf("persistAccelerationJobStatus() error = %v", err)
	}

	saved, err := fixture.repo.GetJob(fixture.auth.CurrentTenantID, job.ID)
	if err != nil {
		t.Fatalf("GetJob() error = %v", err)
	}
	if saved.Status != domain.JobStatusPublished {
		t.Fatalf("saved.Status = %q, want %q", saved.Status, domain.JobStatusPublished)
	}
}

func TestLakehouseAssetServiceLoadStoredAccelerationPrefersEnabledConfigAndMatchingStatus(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)

	enabledUpdatedAt := time.Date(2026, 6, 30, 8, 0, 0, 0, time.UTC)
	disabledUpdatedAt := enabledUpdatedAt.Add(2 * time.Hour)
	lastSyncAt := time.Date(2026, 6, 30, 8, 30, 0, 0, time.UTC)

	enabledConfig := domain.JobAccelerationConfig{
		JobID:               "job-accel-enabled",
		TenantID:            fixture.auth.CurrentTenantID,
		ResourceScope:       domain.ResourceScopeTenantPrivate,
		CreatedBy:           fixture.auth.User.ID,
		Catalog:             "lakehouse",
		DatabaseName:        "analytics",
		Table:               "orders",
		Enabled:             true,
		TargetSourceID:      "src-clickhouse-accel-runtime",
		TargetCluster:       "lakehouse-ck-ha",
		EngineMode:          domain.JobAccelerationEngineModeReplacingMergeTree,
		VersionField:        "biz_time",
		PartitionEnabled:    true,
		PartitionExpression: "toYYYYMMDD(biz_time)",
		TTLDays:             30,
		CreatedAt:           enabledUpdatedAt,
		UpdatedAt:           enabledUpdatedAt,
	}
	disabledConfig := domain.JobAccelerationConfig{
		JobID:            "job-accel-disabled",
		TenantID:         fixture.auth.CurrentTenantID,
		ResourceScope:    domain.ResourceScopeTenantPrivate,
		CreatedBy:        fixture.auth.User.ID,
		Catalog:          "lakehouse",
		DatabaseName:     "analytics",
		Table:            "orders",
		Enabled:          false,
		TargetCluster:    "other-cluster",
		EngineMode:       domain.JobAccelerationEngineModeMergeTree,
		VersionField:     "biz_time",
		PartitionEnabled: false,
		TTLDays:          0,
		CreatedAt:        disabledUpdatedAt,
		UpdatedAt:        disabledUpdatedAt,
	}
	if _, err := fixture.repo.CreateJobAccelerationConfig(enabledConfig); err != nil {
		t.Fatalf("CreateJobAccelerationConfig(enabled) error = %v", err)
	}
	if _, err := fixture.repo.CreateJobAccelerationConfig(disabledConfig); err != nil {
		t.Fatalf("CreateJobAccelerationConfig(disabled) error = %v", err)
	}
	if _, err := fixture.repo.CreateJobAccelerationStatus(domain.JobAccelerationStatus{
		JobID:          enabledConfig.JobID,
		TenantID:       fixture.auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		Catalog:        "lakehouse",
		DatabaseName:   "analytics",
		Table:          "orders",
		Enabled:        true,
		State:          domain.JobAccelerationStateHealthy,
		StatusMessage:  "运行健康",
		LastSyncAt:     &lastSyncAt,
		LastSnapshotID: "snap-enabled",
		LagSeconds:     45,
		RecentRuns: []domain.JobAccelerationRun{
			{
				ID:         "enabled-run",
				State:      domain.JobAccelerationStateHealthy,
				FinishedAt: &lastSyncAt,
				SnapshotID: "snap-enabled",
				RowsSynced: 2048,
				LagSeconds: 45,
			},
		},
		CreatedAt: enabledUpdatedAt,
		UpdatedAt: enabledUpdatedAt,
	}); err != nil {
		t.Fatalf("CreateJobAccelerationStatus(enabled) error = %v", err)
	}
	if _, err := fixture.repo.CreateJobAccelerationStatus(domain.JobAccelerationStatus{
		JobID:          disabledConfig.JobID,
		TenantID:       fixture.auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		Catalog:        "lakehouse",
		DatabaseName:   "analytics",
		Table:          "orders",
		Enabled:        false,
		State:          domain.JobAccelerationStateFailed,
		StatusMessage:  "disabled failure should not win",
		LastSnapshotID: "snap-disabled",
		LagSeconds:     600,
		CreatedAt:      disabledUpdatedAt,
		UpdatedAt:      disabledUpdatedAt,
	}); err != nil {
		t.Fatalf("CreateJobAccelerationStatus(disabled) error = %v", err)
	}

	asset := LakehouseAssetDetail{
		LakehouseAssetListItem: LakehouseAssetListItem{
			ID:       EncodeLakehouseAssetID("lakehouse", "analytics", "orders"),
			Catalog:  "lakehouse",
			Database: "analytics",
			Table:    "orders",
			Path:     "analytics.orders",
			FullName: "lakehouse.analytics.orders",
		},
		Fields: []LakehouseAssetField{
			{Name: "order_id", Type: "bigint", DataType: "bigint", IsPrimaryKey: true},
			{Name: "biz_time", Type: "timestamp", DataType: "timestamp"},
			{Name: "amount", Type: "decimal(18,2)", DataType: "decimal(18,2)"},
		},
	}

	acceleration := fixture.lakehouseAssets.loadStoredLakehouseAssetAcceleration(fixture.auth.CurrentTenantID, asset)
	if acceleration == nil {
		t.Fatal("loadStoredLakehouseAssetAcceleration() = nil, want stored acceleration")
	}
	if !acceleration.Enabled {
		t.Fatal("acceleration.Enabled = false, want enabled config to win over newer disabled config")
	}
	if acceleration.TargetCluster != "{cluster}" {
		t.Fatalf("acceleration.TargetCluster = %q, want ClickHouse cluster macro", acceleration.TargetCluster)
	}
	if acceleration.Mode != LakehouseAssetAccelerationModeLatest {
		t.Fatalf("acceleration.Mode = %q, want %q", acceleration.Mode, LakehouseAssetAccelerationModeLatest)
	}
	if acceleration.EngineStrategy != LakehouseAssetAccelerationEngineStrategyLatest {
		t.Fatalf("acceleration.EngineStrategy = %q, want %q", acceleration.EngineStrategy, LakehouseAssetAccelerationEngineStrategyLatest)
	}
	if acceleration.TargetDatabase != "analytics" || acceleration.TargetTable != "orders" {
		t.Fatalf("acceleration target = %s.%s, want analytics.orders", acceleration.TargetDatabase, acceleration.TargetTable)
	}
	if acceleration.BusinessTimeField != "biz_time" {
		t.Fatalf("acceleration.BusinessTimeField = %q, want biz_time", acceleration.BusinessTimeField)
	}
	if acceleration.Status != LakehouseAssetQualityHealthy {
		t.Fatalf("acceleration.Status = %q, want %q", acceleration.Status, LakehouseAssetQualityHealthy)
	}
	if acceleration.StatusLabel != "已开启" {
		t.Fatalf("acceleration.StatusLabel = %q, want enabled status", acceleration.StatusLabel)
	}
	if acceleration.LastSnapshotID != "snap-enabled" {
		t.Fatalf("acceleration.LastSnapshotID = %q, want matching enabled status snapshot", acceleration.LastSnapshotID)
	}
	if acceleration.LagDisplay != "45 秒" {
		t.Fatalf("acceleration.LagDisplay = %q, want 45 秒", acceleration.LagDisplay)
	}
	if len(acceleration.RecentRuns) != 1 {
		t.Fatalf("len(acceleration.RecentRuns) = %d, want 1", len(acceleration.RecentRuns))
	}
	if acceleration.RecentRuns[0].ID != "enabled-run" {
		t.Fatalf("acceleration.RecentRuns[0].ID = %q, want enabled-run", acceleration.RecentRuns[0].ID)
	}
	if acceleration.RecentRuns[0].SnapshotID != "snap-enabled" {
		t.Fatalf("acceleration.RecentRuns[0].SnapshotID = %q, want snap-enabled", acceleration.RecentRuns[0].SnapshotID)
	}
}

func TestLakehouseAssetServiceLoadAccelerationUsesPreloadedTableFallbackForList(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)

	updatedAt := time.Date(2026, 7, 3, 1, 0, 0, 0, time.UTC)
	lastSyncAt := updatedAt.Add(15 * time.Minute)

	config := domain.JobAccelerationConfig{
		JobID:               "job-accel-list-fallback",
		TenantID:            fixture.auth.CurrentTenantID,
		ResourceScope:       domain.ResourceScopeTenantPrivate,
		CreatedBy:           fixture.auth.User.ID,
		Catalog:             "lakehouse",
		DatabaseName:        "analytics",
		Table:               "orders",
		Enabled:             true,
		TargetSourceID:      "src-clickhouse-accel-runtime",
		TargetCluster:       "lakehouse-ck-ha",
		EngineMode:          domain.JobAccelerationEngineModeReplacingMergeTree,
		VersionField:        "biz_time",
		PartitionEnabled:    true,
		PartitionExpression: "toYYYYMMDD(biz_time)",
		TTLDays:             30,
		CreatedAt:           updatedAt,
		UpdatedAt:           updatedAt,
	}
	status := domain.JobAccelerationStatus{
		JobID:          config.JobID,
		TenantID:       fixture.auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		Catalog:        "lakehouse",
		DatabaseName:   "analytics",
		Table:          "orders",
		Enabled:        true,
		State:          domain.JobAccelerationStateHealthy,
		StatusMessage:  "运行健康",
		LastSyncAt:     &lastSyncAt,
		LastSnapshotID: "snap-list-fallback",
		LagSeconds:     12,
		CreatedAt:      updatedAt,
		UpdatedAt:      lastSyncAt,
	}
	if _, err := fixture.repo.CreateJobAccelerationConfig(config); err != nil {
		t.Fatalf("CreateJobAccelerationConfig() error = %v", err)
	}
	if _, err := fixture.repo.CreateJobAccelerationStatus(status); err != nil {
		t.Fatalf("CreateJobAccelerationStatus() error = %v", err)
	}

	asset := LakehouseAssetDetail{
		LakehouseAssetListItem: LakehouseAssetListItem{
			ID:       EncodeLakehouseAssetID("lakehouse", "analytics", "orders"),
			Catalog:  "lakehouse",
			Database: "analytics",
			Table:    "orders",
			Path:     "analytics.orders",
			FullName: "lakehouse.analytics.orders",
		},
		Fields: []LakehouseAssetField{
			{Name: "order_id", Type: "bigint", DataType: "bigint", IsPrimaryKey: true},
			{Name: "biz_time", Type: "timestamp", DataType: "timestamp"},
		},
	}

	configsByAsset, statusesByAsset := fixture.lakehouseAssets.loadLakehouseAssetAccelerationTableRecords(
		fixture.auth.CurrentTenantID,
		[]store.LakehouseAssetKey{{
			Catalog:  "lakehouse",
			Database: "analytics",
			Table:    "orders",
		}},
	)

	acceleration := fixture.lakehouseAssets.loadLakehouseAssetAcceleration(
		fixture.auth.CurrentTenantID,
		asset,
		nil,
		map[string]domain.JobAccelerationConfig{},
		map[string]domain.JobAccelerationStatus{},
		configsByAsset,
		statusesByAsset,
		false,
	)
	if acceleration == nil {
		t.Fatal("loadLakehouseAssetAcceleration() = nil, want preloaded fallback acceleration")
	}
	if !acceleration.Enabled {
		t.Fatal("acceleration.Enabled = false, want true")
	}
	if acceleration.JobID != config.JobID {
		t.Fatalf("acceleration.JobID = %q, want %q", acceleration.JobID, config.JobID)
	}
	if acceleration.Status != LakehouseAssetQualityHealthy {
		t.Fatalf("acceleration.Status = %q, want %q", acceleration.Status, LakehouseAssetQualityHealthy)
	}
	if acceleration.LastSnapshotID != "snap-list-fallback" {
		t.Fatalf("acceleration.LastSnapshotID = %q, want snap-list-fallback", acceleration.LastSnapshotID)
	}
}

func TestJobAccelerationServiceDeleteForJobRemovesGeneratedTaskRecords(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)
	fixture.service.templates = nil

	job := seedGeneratedAccelerationJob(t, fixture.repo, fixture.auth, "job-accel-generated-delete")
	seedAccelerationConfigAndStatus(t, fixture.repo, fixture.auth, job.ID, "analytics", "orders")

	now := time.Now().UTC()
	if _, err := fixture.repo.SaveJobRun(domain.JobRun{
		ID:            store.NewID("run"),
		JobID:         job.ID,
		TenantID:      fixture.auth.CurrentTenantID,
		ResourceScope: job.ResourceScope,
		RunKey:        manualRunKey("rel-delete"),
		Status:        domain.JobRunStatusRunning,
		TriggeredAt:   now,
		StartedAt:     &now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}); err != nil {
		t.Fatalf("SaveJobRun() error = %v", err)
	}

	if err := fixture.service.DeleteForJob(context.Background(), job); err != nil {
		t.Fatalf("DeleteForJob() error = %v", err)
	}

	if _, err := fixture.repo.GetJob(fixture.auth.CurrentTenantID, job.ID); err == nil {
		t.Fatal("GetJob() succeeded, want generated acceleration job deleted")
	}
	if _, err := fixture.repo.GetJobAccelerationConfig(fixture.auth.CurrentTenantID, job.ID); err == nil {
		t.Fatal("GetJobAccelerationConfig() succeeded, want deleted config")
	}
	if _, err := fixture.repo.GetJobAccelerationStatus(fixture.auth.CurrentTenantID, job.ID); err == nil {
		t.Fatal("GetJobAccelerationStatus() succeeded, want deleted status")
	}
	run, err := fixture.repo.GetLatestJobRunForJob(job.ID)
	if err != nil {
		t.Fatalf("GetLatestJobRunForJob() error = %v", err)
	}
	if run != nil {
		t.Fatalf("GetLatestJobRunForJob() = %+v, want nil after generated task deletion", run)
	}
}

func TestJobAccelerationServiceEnsureAssetAccelerationJobCreatesMissingGeneratedTask(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)

	sourceTable := seedJobAccelerationSourceTable(t, fixture.repo, fixture.auth, "src-job-accel-enable", "tbl-job-accel-enable")
	seedJobAccelerationLakehouseJob(t, fixture.repo, fixture.auth, sourceTable.SourceID, sourceTable.ID)
	target := seedJobAccelerationClickHouseSource(t, fixture.repo, fixture.auth, "src-clickhouse-accel-enable", "lakehouse-ck-ha")

	asset, err := fixture.lakehouseAssets.GetByTable(fixture.auth, "lakehouse", "analytics", "orders")
	if err != nil {
		t.Fatalf("GetByTable() error = %v", err)
	}
	config, err := validateJobAccelerationConfigInput(asset, JobAccelerationConfig{
		Enabled:        true,
		TargetSourceID: target.ID,
	})
	if err != nil {
		t.Fatalf("validateJobAccelerationConfigInput() error = %v", err)
	}
	preview, _, err := fixture.service.buildPreview(asset, config, &target)
	if err != nil {
		t.Fatalf("buildPreview() error = %v", err)
	}

	job, created, err := fixture.service.ensureAssetAccelerationJob(fixture.auth, asset, preview, config)
	if err != nil {
		t.Fatalf("ensureAssetAccelerationJob() error = %v", err)
	}
	if !created {
		t.Fatal("ensureAssetAccelerationJob() created = false, want true when generated acceleration job is missing")
	}
	if job.JobType != domain.JobTypeAcceleration {
		t.Fatalf("job.JobType = %q, want %q", job.JobType, domain.JobTypeAcceleration)
	}
	if job.SourceID != domain.LakehouseSourceID {
		t.Fatalf("job.SourceID = %q, want lakehouse", job.SourceID)
	}
	if job.SourceCatalog != "lakehouse" || job.SourceDatabase != "analytics" || job.SourceTable != "orders" {
		t.Fatalf("job source = %s.%s.%s, want lakehouse.analytics.orders", job.SourceCatalog, job.SourceDatabase, job.SourceTable)
	}
	if job.TargetSourceID != target.ID {
		t.Fatalf("job.TargetSourceID = %q, want %q", job.TargetSourceID, target.ID)
	}
	if job.TargetDatabase != "analytics" || job.TargetTable != "orders" {
		t.Fatalf("job target = %s.%s, want analytics.orders", job.TargetDatabase, job.TargetTable)
	}
	if job.Status != domain.JobStatusDraft {
		t.Fatalf("job.Status = %q, want %q", job.Status, domain.JobStatusDraft)
	}

	saved, err := fixture.repo.GetJob(fixture.auth.CurrentTenantID, job.ID)
	if err != nil {
		t.Fatalf("GetJob() error = %v", err)
	}
	if saved.ID != job.ID {
		t.Fatalf("saved.ID = %q, want %q", saved.ID, job.ID)
	}

	found, err := fixture.repo.FindAccelerationJobBySourceTable(fixture.auth.CurrentTenantID, "lakehouse", "analytics", "orders")
	if err != nil {
		t.Fatalf("FindAccelerationJobBySourceTable() error = %v", err)
	}
	if found.ID != job.ID {
		t.Fatalf("FindAccelerationJobBySourceTable() = %q, want %q", found.ID, job.ID)
	}

	jobAgain, createdAgain, err := fixture.service.ensureAssetAccelerationJob(fixture.auth, asset, preview, config)
	if err != nil {
		t.Fatalf("ensureAssetAccelerationJob() second call error = %v", err)
	}
	if createdAgain {
		t.Fatal("ensureAssetAccelerationJob() created = true on second call, want false after generated acceleration job exists")
	}
	if jobAgain.ID != job.ID {
		t.Fatalf("jobAgain.ID = %q, want %q", jobAgain.ID, job.ID)
	}
}

func TestJobAccelerationServiceUpsertForAssetEnableDoesNotCreateGeneratedTaskWhenTargetUnavailable(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)

	sourceTable := seedJobAccelerationSourceTable(t, fixture.repo, fixture.auth, "src-job-accel-enable-missing-target", "tbl-job-accel-enable-missing-target")
	seedJobAccelerationLakehouseJob(t, fixture.repo, fixture.auth, sourceTable.SourceID, sourceTable.ID)

	_, err := fixture.service.UpsertForAsset(
		fixture.auth,
		EncodeLakehouseAssetID("lakehouse", "analytics", "orders"),
		JobAccelerationConfig{
			Enabled:        true,
			TargetSourceID: "src-clickhouse-missing",
		},
	)
	if err == nil {
		t.Fatal("UpsertForAsset() error = nil, want target source resolve failure")
	}
	if !strings.Contains(err.Error(), "不存在或不可用") {
		t.Fatalf("UpsertForAsset() error = %v, want target unavailable hint", err)
	}

	if _, findErr := fixture.repo.FindAccelerationJobBySourceTable(fixture.auth.CurrentTenantID, "lakehouse", "analytics", "orders"); findErr == nil {
		t.Fatal("FindAccelerationJobBySourceTable() succeeded, want no generated acceleration job created when enable validation fails")
	}
}

func TestJobAccelerationConfigDoesNotDefaultVersionField(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)

	sourceTable := seedJobAccelerationSourceTable(t, fixture.repo, fixture.auth, "src-job-accel-no-version", "tbl-job-accel-no-version")
	seedJobAccelerationLakehouseJob(t, fixture.repo, fixture.auth, sourceTable.SourceID, sourceTable.ID)
	target := seedJobAccelerationClickHouseSource(t, fixture.repo, fixture.auth, "src-clickhouse-accel-no-version", "lakehouse-ck-ha")

	asset, err := fixture.lakehouseAssets.GetByTable(fixture.auth, "lakehouse", "analytics", "orders")
	if err != nil {
		t.Fatalf("GetByTable() error = %v", err)
	}
	config, err := validateJobAccelerationConfigInput(asset, JobAccelerationConfig{
		Enabled:        true,
		TargetSourceID: target.ID,
		EngineMode:     JobAccelerationEngineReplacingMergeTree,
	})
	if err != nil {
		t.Fatalf("validateJobAccelerationConfigInput() error = %v", err)
	}
	if config.VersionField != "" {
		t.Fatalf("config.VersionField = %q, want empty when user did not choose version field", config.VersionField)
	}

	preview, _, err := fixture.service.buildPreview(asset, config, &target)
	if err != nil {
		t.Fatalf("buildPreview() error = %v", err)
	}
	if !strings.Contains(preview.DDL, "ReplicatedReplacingMergeTree('/clickhouse/{installation}/{cluster}/tables/{shard}/{database}/{table}', '{replica}')") {
		t.Fatalf("preview.DDL missing ReplacingMergeTree without version field:\n%s", preview.DDL)
	}
	if strings.Contains(preview.RunnerConfigYAML, `versionField: "biz_time"`) {
		t.Fatalf("RunnerConfigYAML defaulted version field:\n%s", preview.RunnerConfigYAML)
	}
}

func TestJobAccelerationAsyncFailurePersistsFailedStatusAndRun(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)

	job := seedGeneratedAccelerationJob(t, fixture.repo, fixture.auth, "job-accel-generated-async-fail")
	seedAccelerationConfigAndStatus(t, fixture.repo, fixture.auth, job.ID, "analytics", "orders")

	if err := fixture.service.markAccelerationApplyFailed(fixture.auth, job.ID, errors.New("apply runtime failed")); err != nil {
		t.Fatalf("markAccelerationApplyFailed() error = %v", err)
	}

	status, err := fixture.repo.GetJobAccelerationStatus(fixture.auth.CurrentTenantID, job.ID)
	if err != nil {
		t.Fatalf("GetJobAccelerationStatus() error = %v", err)
	}
	if status.State != domain.JobAccelerationStateFailed {
		t.Fatalf("status.State = %q, want failed", status.State)
	}
	if status.LastError != "apply runtime failed" {
		t.Fatalf("status.LastError = %q, want failure reason", status.LastError)
	}
	if status.LastRunStatus != domain.JobRunStatusFailed {
		t.Fatalf("status.LastRunStatus = %q, want failed", status.LastRunStatus)
	}

	run, err := fixture.repo.GetLatestJobRunForJob(job.ID)
	if err != nil {
		t.Fatalf("GetLatestJobRunForJob() error = %v", err)
	}
	if run == nil {
		t.Fatal("GetLatestJobRunForJob() = nil, want failed run")
	}
	if run.Status != domain.JobRunStatusFailed {
		t.Fatalf("run.Status = %q, want failed", run.Status)
	}
	if run.ErrorSummary != "apply runtime failed" {
		t.Fatalf("run.ErrorSummary = %q, want failure reason", run.ErrorSummary)
	}
}

func TestJobAccelerationServiceUpsertForAssetDisableDeletesGeneratedTask(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)
	fixture.service.templates = nil

	sourceTable := seedJobAccelerationSourceTable(t, fixture.repo, fixture.auth, "src-job-accel-disable", "tbl-job-accel-disable")
	primaryJob := seedJobAccelerationLakehouseJob(t, fixture.repo, fixture.auth, sourceTable.SourceID, sourceTable.ID)
	job := seedGeneratedAccelerationJob(t, fixture.repo, fixture.auth, "job-accel-generated-asset-disable")
	seedAccelerationConfigAndStatus(t, fixture.repo, fixture.auth, job.ID, "analytics", "orders")
	unrelatedJob := seedGeneratedAccelerationJobForTable(t, fixture.repo, fixture.auth, "job-accel-generated-asset-disable-other", "analytics", "payments")
	seedAccelerationConfigAndStatus(t, fixture.repo, fixture.auth, unrelatedJob.ID, "analytics", "payments")

	detail, err := fixture.service.UpsertForAsset(
		fixture.auth,
		EncodeLakehouseAssetID("lakehouse", "analytics", "orders"),
		JobAccelerationConfig{Enabled: false},
	)
	if err != nil {
		t.Fatalf("UpsertForAsset() error = %v", err)
	}

	if detail.Config.Enabled {
		t.Fatal("detail.Config.Enabled = true, want disabled after asset close")
	}
	if _, err := fixture.repo.GetJob(fixture.auth.CurrentTenantID, job.ID); err == nil {
		t.Fatal("GetJob() succeeded, want generated acceleration job deleted by asset disable")
	}
	if _, err := fixture.repo.GetJobAccelerationConfig(fixture.auth.CurrentTenantID, job.ID); err == nil {
		t.Fatal("GetJobAccelerationConfig() succeeded, want deleted acceleration config for disabled asset")
	}
	if _, err := fixture.repo.GetJobAccelerationStatus(fixture.auth.CurrentTenantID, job.ID); err == nil {
		t.Fatal("GetJobAccelerationStatus() succeeded, want deleted acceleration status for disabled asset")
	}
	if _, err := fixture.repo.GetJob(fixture.auth.CurrentTenantID, primaryJob.ID); err != nil {
		t.Fatalf("GetJob(primary) error = %v, want primary lakehouse sync job kept", err)
	}
	if _, err := fixture.repo.GetJob(fixture.auth.CurrentTenantID, unrelatedJob.ID); err != nil {
		t.Fatalf("GetJob(unrelated) error = %v, want unrelated acceleration job kept", err)
	}
	if _, err := fixture.repo.GetJobAccelerationConfig(fixture.auth.CurrentTenantID, unrelatedJob.ID); err != nil {
		t.Fatalf("GetJobAccelerationConfig(unrelated) error = %v, want unrelated config kept", err)
	}
	if _, err := fixture.repo.GetJobAccelerationStatus(fixture.auth.CurrentTenantID, unrelatedJob.ID); err != nil {
		t.Fatalf("GetJobAccelerationStatus(unrelated) error = %v, want unrelated status kept", err)
	}
}

func TestJobAccelerationServiceUpdateDisableDeletesGeneratedTask(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)
	fixture.service.templates = nil

	sourceTable := seedJobAccelerationSourceTable(t, fixture.repo, fixture.auth, "src-job-accel-update-disable", "tbl-job-accel-update-disable")
	seedJobAccelerationLakehouseJob(t, fixture.repo, fixture.auth, sourceTable.SourceID, sourceTable.ID)
	job := seedGeneratedAccelerationJob(t, fixture.repo, fixture.auth, "job-accel-generated-update-disable")
	seedAccelerationConfigAndStatus(t, fixture.repo, fixture.auth, job.ID, "analytics", "orders")

	detail, err := fixture.service.Update(fixture.auth, job.ID, JobAccelerationConfig{Enabled: false})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	if detail.Config.Enabled {
		t.Fatal("detail.Config.Enabled = true, want disabled after update close")
	}
	if _, err := fixture.repo.GetJob(fixture.auth.CurrentTenantID, job.ID); err == nil {
		t.Fatal("GetJob() succeeded, want generated acceleration job deleted by update disable")
	}
	if _, err := fixture.repo.GetJobAccelerationConfig(fixture.auth.CurrentTenantID, job.ID); err == nil {
		t.Fatal("GetJobAccelerationConfig() succeeded, want deleted config after update disable")
	}
	if _, err := fixture.repo.GetJobAccelerationStatus(fixture.auth.CurrentTenantID, job.ID); err == nil {
		t.Fatal("GetJobAccelerationStatus() succeeded, want deleted status after update disable")
	}
}

func TestJobAccelerationServiceUpdateDisableOnPrimaryJobDeletesGeneratedTask(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)
	fixture.service.templates = nil

	sourceTable := seedJobAccelerationSourceTable(t, fixture.repo, fixture.auth, "src-job-accel-primary-disable", "tbl-job-accel-primary-disable")
	primaryJob := seedJobAccelerationLakehouseJob(t, fixture.repo, fixture.auth, sourceTable.SourceID, sourceTable.ID)
	seedAccelerationConfigAndStatus(t, fixture.repo, fixture.auth, primaryJob.ID, "analytics", "orders")
	generatedJob := seedGeneratedAccelerationJob(t, fixture.repo, fixture.auth, "job-accel-generated-primary-disable")
	seedAccelerationConfigAndStatus(t, fixture.repo, fixture.auth, generatedJob.ID, "analytics", "orders")

	detail, err := fixture.service.Update(fixture.auth, primaryJob.ID, JobAccelerationConfig{Enabled: false})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	if detail.Config.Enabled {
		t.Fatal("detail.Config.Enabled = true, want disabled after primary job update close")
	}
	if _, err := fixture.repo.GetJob(fixture.auth.CurrentTenantID, primaryJob.ID); err != nil {
		t.Fatalf("GetJob(primary) error = %v, want primary job kept", err)
	}
	if _, err := fixture.repo.GetJob(fixture.auth.CurrentTenantID, generatedJob.ID); err == nil {
		t.Fatal("GetJob() succeeded, want generated acceleration job deleted by primary job disable")
	}
}

func TestJobAccelerationServiceUpsertForAssetDisableDeletesLegacyEmptyCatalogTask(t *testing.T) {
	fixture := newJobAccelerationTestFixture(t)
	fixture.service.templates = nil

	sourceTable := seedJobAccelerationSourceTable(t, fixture.repo, fixture.auth, "src-job-accel-legacy-disable", "tbl-job-accel-legacy-disable")
	seedJobAccelerationLakehouseJob(t, fixture.repo, fixture.auth, sourceTable.SourceID, sourceTable.ID)
	job := seedGeneratedAccelerationJob(t, fixture.repo, fixture.auth, "job-accel-generated-legacy-disable")
	job.SourceCatalog = ""
	job.UpdatedAt = time.Now().UTC()
	if err := fixture.repo.UpdateJob(job); err != nil {
		t.Fatalf("UpdateJob() error = %v", err)
	}
	seedAccelerationConfigAndStatus(t, fixture.repo, fixture.auth, job.ID, "analytics", "orders")

	if _, err := fixture.service.UpsertForAsset(
		fixture.auth,
		EncodeLakehouseAssetID("lakehouse", "analytics", "orders"),
		JobAccelerationConfig{Enabled: false},
	); err != nil {
		t.Fatalf("UpsertForAsset() error = %v", err)
	}

	if _, err := fixture.repo.GetJob(fixture.auth.CurrentTenantID, job.ID); err == nil {
		t.Fatal("GetJob() succeeded, want legacy empty-catalog acceleration job deleted by asset disable")
	}
}

func newJobAccelerationTestFixture(t *testing.T) jobAccelerationTestFixture {
	t.Helper()

	db := openBackfillSensorTestDB(t)
	truncateJobAccelerationTestTables(t, db)

	repo := store.NewRepository(db)
	auth := AuthContext{
		User: AuthUser{
			ID:          "usr-job-accel-test",
			Username:    "job-accel-test",
			DisplayName: "Job Acceleration Test",
		},
		CurrentTenantID:   "tenant-job-accel-test",
		CurrentTenantRole: domain.TenantRoleAdmin,
	}
	seedBackfillSensorTenant(t, repo, auth.CurrentTenantID)

	cfg := jobAccelerationTestConfig()
	lakehouseAssets := NewLakehouseAssetService(repo, cfg)
	service := NewJobAccelerationService(repo, lakehouseAssets, NewArtifactTemplateService(cfg))

	return jobAccelerationTestFixture{
		repo:            repo,
		service:         service,
		lakehouseAssets: lakehouseAssets,
		auth:            auth,
	}
}

func truncateJobAccelerationTestTables(t *testing.T, db *gorm.DB) {
	t.Helper()

	statement := strings.Join([]string{
		"TRUNCATE TABLE",
		"job_acceleration_statuses,",
		"job_acceleration_configs,",
		"job_run_events,",
		"job_runs,",
		"job_releases,",
		"source_tables,",
		"source_instances,",
		"sync_jobs,",
		"user_tenant_memberships,",
		"app_users,",
		"tenants",
		"RESTART IDENTITY CASCADE",
	}, " ")
	if err := db.Exec(statement).Error; err != nil {
		t.Fatalf("truncate job acceleration test tables: %v", err)
	}
}

func jobAccelerationTestConfig() config.Config {
	return config.Config{
		KubernetesNamespace:           "lakehouse",
		FlinkAccelerationRunnerJarURL: "https://example.com/lakehouse-acceleration-runner-ci.jar",
		AmoroRestURI:                  "http://amoro.example",
		AmoroWarehouse:                "catalog-amoro",
		AmoroUsername:                 "admin",
		AmoroPassword:                 "secret",
		S3Endpoint:                    "http://minio:9000",
		S3PathStyleAccess:             "true",
		S3AccessKey:                   "ak",
		S3SecretKey:                   "sk",
	}
}

func seedJobAccelerationClickHouseSource(t *testing.T, repo *store.Repository, auth AuthContext, id string, name string) domain.SourceInstance {
	t.Helper()

	tenantID, scope := auth.TenantScope()
	now := time.Now().UTC()
	source, err := repo.CreateSource(domain.SourceInstance{
		ID:            id,
		TenantID:      tenantID,
		ResourceScope: scope,
		CreatedBy:     auth.User.ID,
		Name:          name,
		Type:          domain.SourceTypeClickHouse,
		Protocol:      string(domain.ClickHouseProtocolHTTP),
		Host:          "clickhouse.example",
		Port:          8123,
		DatabaseName:  "analytics_accel",
		Username:      "writer",
		Password:      "secret",
		Status:        "ready",
		CreatedAt:     now,
		UpdatedAt:     now,
	})
	if err != nil {
		t.Fatalf("CreateSource(%q) error = %v", id, err)
	}
	return source
}

func seedJobAccelerationSourceTable(t *testing.T, repo *store.Repository, auth AuthContext, sourceID string, tableID string) domain.SourceTable {
	t.Helper()

	tenantID, scope := auth.TenantScope()
	now := time.Now().UTC()
	table := domain.SourceTable{
		ID:               tableID,
		SourceID:         sourceID,
		TenantID:         tenantID,
		ResourceScope:    scope,
		CreatedBy:        auth.User.ID,
		DatabaseName:     "sales",
		TableName:        "orders_source",
		PrimaryKey:       "order_id",
		UpdateColumn:     "biz_time",
		LastDiscoveredAt: now,
		Columns: []domain.SourceColumn{
			{Name: "order_id", DataType: "bigint", Nullable: false, IsPrimaryKey: true},
			{Name: "biz_time", DataType: "timestamp", Nullable: false},
			{Name: "amount", DataType: "decimal(18,2)", Nullable: true},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := repo.UpsertTables(sourceID, []domain.SourceTable{table}); err != nil {
		t.Fatalf("UpsertTables(%q) error = %v", sourceID, err)
	}
	return table
}

func seedJobAccelerationLakehouseJob(
	t *testing.T,
	repo *store.Repository,
	auth AuthContext,
	sourceID string,
	sourceTableID string,
) domain.SyncJob {
	t.Helper()

	tenantID, scope := auth.TenantScope()
	now := time.Now().UTC()
	job, err := repo.CreateJob(domain.SyncJob{
		ID:             "job-accel-orders",
		TenantID:       tenantID,
		ResourceScope:  scope,
		CreatedBy:      auth.User.ID,
		JobType:        domain.JobTypeSQLSync,
		Name:           "Orders Lakehouse Sync",
		RuntimeName:    "orders-lakehouse-sync",
		SourceID:       sourceID,
		SourceTableID:  sourceTableID,
		SourceCatalog:  "mysql",
		SourceDatabase: "sales",
		SourceTable:    "orders_source",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "analytics",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
		Status:         domain.JobStatusPublished,
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if err != nil {
		t.Fatalf("CreateJob() error = %v", err)
	}
	return job
}

func seedGeneratedAccelerationJob(
	t *testing.T,
	repo *store.Repository,
	auth AuthContext,
	jobID string,
) domain.SyncJob {
	return seedGeneratedAccelerationJobForTable(t, repo, auth, jobID, "analytics", "orders")
}

func seedGeneratedAccelerationJobForTable(
	t *testing.T,
	repo *store.Repository,
	auth AuthContext,
	jobID string,
	database string,
	table string,
) domain.SyncJob {
	t.Helper()

	tenantID, scope := auth.TenantScope()
	now := time.Now().UTC()
	job, err := repo.CreateJob(domain.SyncJob{
		ID:             jobID,
		TenantID:       tenantID,
		ResourceScope:  scope,
		CreatedBy:      auth.User.ID,
		JobType:        domain.JobTypeAcceleration,
		Name:           database + "." + table + " 加速",
		RuntimeName:    "accel-" + database + "-" + table,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: database,
		SourceTable:    table,
		TargetSourceID: "src-clickhouse-accel",
		TargetDatabase: database,
		TargetTable:    table,
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeCustom,
		Status:         domain.JobStatusPublished,
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if err != nil {
		t.Fatalf("CreateJob() error = %v", err)
	}
	return job
}

func seedAccelerationConfigAndStatus(
	t *testing.T,
	repo *store.Repository,
	auth AuthContext,
	jobID string,
	database string,
	table string,
) {
	t.Helper()

	tenantID, scope := auth.TenantScope()
	now := time.Now().UTC()
	if _, err := repo.CreateJobAccelerationConfig(domain.JobAccelerationConfig{
		JobID:          jobID,
		TenantID:       tenantID,
		ResourceScope:  scope,
		CreatedBy:      auth.User.ID,
		Catalog:        "lakehouse",
		DatabaseName:   database,
		Table:          table,
		Enabled:        true,
		TargetSourceID: "src-clickhouse-accel",
		TargetCluster:  "lakehouse-ck-ha",
		EngineMode:     domain.JobAccelerationEngineModeReplacingMergeTree,
		VersionField:   "biz_time",
		CreatedAt:      now,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatalf("CreateJobAccelerationConfig() error = %v", err)
	}
	if _, err := repo.CreateJobAccelerationStatus(domain.JobAccelerationStatus{
		JobID:         jobID,
		TenantID:      tenantID,
		ResourceScope: scope,
		Catalog:       "lakehouse",
		DatabaseName:  database,
		Table:         table,
		Enabled:       true,
		State:         domain.JobAccelerationStateHealthy,
		CreatedAt:     now,
		UpdatedAt:     now,
	}); err != nil {
		t.Fatalf("CreateJobAccelerationStatus() error = %v", err)
	}
}
