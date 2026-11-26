package service

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	dynamicfake "k8s.io/client-go/dynamic/fake"
	kubernetesfake "k8s.io/client-go/kubernetes/fake"

	"gopkg.in/yaml.v3"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestDorisIncrementalSQLUsesUpdateWindowAndTwelveHourCron(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{
		KubernetesNamespace:       "lakehouse",
		FlinkStateRoot:            "s3://state",
		FlinkJarsPVC:              "flink-jars-pvc",
		FlinkRunnerJarURL:         "local:///shared/usrlib/runner.jar",
		DorisDriverJarURL:         "https://example.test/doris-driver.jar",
		DorisFlinkConnectorJarURL: "https://example.test/doris-connector.jar",
	})
	job := domain.SyncJob{
		ID:             "job-doris-orders",
		RuntimeName:    "sync-doris-orders",
		JobType:        domain.JobTypeDorisSync,
		Name:           "orders-doris",
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "orders",
		TargetSourceID: "src-doris",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
		Schedule:       domain.ScheduleSpec{Enabled: true, Cron: "0 0 0,12 * * *"},
		DorisSink: domain.DorisSinkConfig{
			FENodes:                 "doris-fe:8030",
			Username:                "lakehouse",
			SecretName:              "doris-orders-secret",
			IncrementalField:        "updated_at",
			LookbackHours:           24,
			ScheduleHours:           12,
			CompletionMarginMinutes: 30,
			ColumnsSQL:              "id BIGINT,\nupdated_at DATETIME,\nname VARCHAR(255)",
		},
		Resources: domain.ResourceSpec{TaskManagerReplicas: 1, Parallelism: 1},
	}

	preview, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	for _, want := range []string{
		"CREATE TABLE doris_stage_sink",
		"'connector' = 'doris'",
		"'fenodes' = '${DORIS_FE_NODES}'",
		"'sink.properties.partial_columns' = 'true'",
		"'sink.properties.columns' = 'id, updated_at, name'",
		"INSERT INTO doris_stage_sink",
		"SELECT `id`, `updated_at`, `name`",
		"execution.runtime-mode: BATCH",
		"`updated_at` >= TIMESTAMP '${WINDOW_START}'",
		"FROM `lakehouse`.`ods`.`orders`",
		"-- lakehouse-platform bootstrap:start",
	} {
		if !strings.Contains(preview.SQL, want) && !strings.Contains(preview.FlinkDeploymentYAML, want) {
			t.Fatalf("Doris artifacts missing %q:\nSQL:\n%s\nDeployment:\n%s\nCronJob:\n%s", want, preview.SQL, preview.FlinkDeploymentYAML, preview.CronJobYAML)
		}
	}
	for _, want := range []string{
		`schedule: "0 0 0,12 * * *"`,
		`timeZone: "Asia/Shanghai"`,
		`WINDOW_START_TS="$((WINDOW_END_TS - (24 + 1) * 3600))"`,
		`download_if_missing "${USRLIB_DIR}/flink-doris-connector.jar"`,
		`download_if_missing "${USRLIB_DIR}/doris-mysql-connector-j.jar"`,
		`"https://example.test/doris-connector.jar"`,
		`value: "doris-fe:8030"`,
		`mountPath: /opt/flink/usrlib
              subPath: usrlib`,
		`apiVersion: flink.apache.org/v1beta1`,
	} {
		if !strings.Contains(preview.CronJobYAML, want) && !strings.Contains(preview.FlinkDeploymentYAML, want) {
			t.Fatalf("Doris artifacts missing %q:\nSQL:\n%s\nDeployment:\n%s\nCronJob:\n%s", want, preview.SQL, preview.FlinkDeploymentYAML, preview.CronJobYAML)
		}
	}
	for _, unwanted := range []string{
		`mountPath: /opt/flink/lib/flink-doris-connector.jar`,
		`mountPath: /opt/flink/lib/doris-mysql-connector-j.jar`,
		`download_if_missing "${COREJARS_DIR}/flink-doris-connector.jar"`,
	} {
		if strings.Contains(preview.FlinkDeploymentYAML, unwanted) {
			t.Fatalf("Doris FlinkDeployment kept obsolete JAR path %q:\n%s", unwanted, preview.FlinkDeploymentYAML)
		}
	}
}

func TestDorisImageModeUsesJarsBakedIntoRuntimeImage(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{
		KubernetesNamespace:       "lakehouse",
		KubernetesFlinkImage:      "docker.io/cloudmarsh/lakehouse-flink-runtime:1.20.3-cdc-4.0.0",
		FlinkArtifactMode:         "image",
		FlinkStateRoot:            "s3://state",
		DorisDriverJarURL:         "local:///shared/corejars/mysql-connector-j.jar",
		DorisFlinkConnectorJarURL: "local:///shared/corejars/flink-doris-connector.jar",
	})
	job := domain.SyncJob{
		ID:             "job-doris-image",
		JobType:        domain.JobTypeDorisSync,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "orders",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeOverwrite,
		SQLMode:        domain.SQLModeTemplate,
		DorisSink:      domain.DorisSinkConfig{ColumnsSQL: "id BIGINT"},
	}
	preview, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	for _, want := range []string{
		"image: docker.io/cloudmarsh/lakehouse-flink-runtime:1.20.3-cdc-4.0.0",
		"jarURI: local:///opt/flink/usrlib/flink-sql-runner-example.jar",
	} {
		if !strings.Contains(preview.FlinkDeploymentYAML, want) {
			t.Fatalf("Doris image-mode FlinkDeployment missing %q:\n%s", want, preview.FlinkDeploymentYAML)
		}
	}
	for _, forbidden := range []string{"flink-jars-pvc", "shared-jars", "fetch-deps", "doris-mysql-connector-j.jar"} {
		if strings.Contains(preview.FlinkDeploymentYAML, forbidden) {
			t.Fatalf("Doris image-mode FlinkDeployment still mounts/downloads %q:\n%s", forbidden, preview.FlinkDeploymentYAML)
		}
	}
}

func TestDorisTemplateRejectsInvalidStreamLoadConfiguration(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{})
	job := domain.SyncJob{
		ID:             "job-doris-validation",
		JobType:        domain.JobTypeDorisSync,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "orders",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
		DorisSink: domain.DorisSinkConfig{
			IncrementalField: "updated_at",
			ColumnsSQL:       "id BIGINT,\nupdated_at DATETIME",
		},
	}
	if _, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{}); err != nil {
		t.Fatalf("Build(valid) error = %v", err)
	}

	tests := []struct {
		name     string
		edit     func(job *domain.SyncJob)
		expected string
	}{
		{name: "missing incremental field", edit: func(job *domain.SyncJob) { job.DorisSink.ColumnsSQL = "id BIGINT" }, expected: "updated_at"},
		{name: "incompatible incremental type", edit: func(job *domain.SyncJob) { job.DorisSink.ColumnsSQL = "id BIGINT,\nupdated_at VARCHAR(32)" }, expected: "不支持过滤"},
		{name: "duplicate column", edit: func(job *domain.SyncJob) { job.DorisSink.ColumnsSQL = "id BIGINT,\nupdated_at DATETIME,\nID BIGINT" }, expected: "重复"},
		{name: "missing incremental cursor", edit: func(job *domain.SyncJob) { job.DorisSink.IncrementalField = "" }, expected: "增量字段"},
		{name: "missing columns", edit: func(job *domain.SyncJob) { job.DorisSink.ColumnsSQL = "" }, expected: "字段顺序"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			invalid := job
			test.edit(&invalid)
			if _, err := service.Build(invalid, domain.SourceInstance{}, domain.SourceTable{}); err == nil || !strings.Contains(err.Error(), test.expected) {
				t.Fatalf("Build(invalid) error = %v, want %q", err, test.expected)
			}
		})
	}
}

func TestDorisNormalizesSinkDefaultsAndPreservesOverwriteSchedule(t *testing.T) {
	defaults := normalizeDorisSinkDefaults(domain.JobTypeDorisSync, domain.DorisSinkConfig{})
	if defaults.LookbackHours != 24 || defaults.ScheduleHours != 12 || defaults.CompletionMarginMinutes != 30 {
		t.Fatalf("Doris defaults = %#v", defaults)
	}
	daily := normalizeDorisSinkDefaults(domain.JobTypeDorisSync, domain.DorisSinkConfig{LookbackHours: 48, ScheduleHours: 24, CompletionMarginMinutes: 60})
	if daily.LookbackHours != 48 || daily.ScheduleHours != 24 || daily.CompletionMarginMinutes != 60 {
		t.Fatalf("Doris explicit schedule was changed: %#v", daily)
	}
	got := normalizeDorisSinkDefaults(domain.JobTypeSQLSync, domain.DorisSinkConfig{})
	if got.LookbackHours != 0 || got.ScheduleHours != 0 || got.CompletionMarginMinutes != 0 || len(got.Endpoints) != 0 {
		t.Fatalf("non-Doris sink got defaults: %#v", got)
	}
}

func TestDorisColumnDefinitionsKeepDecimalTypesInOneField(t *testing.T) {
	columns := "id BIGINT,\ndate DATE,\namount DECIMAL(18, 2)"
	if got := dorisColumnNames(columns); len(got) != 3 || got[2] != "amount" {
		t.Fatalf("dorisColumnNames() = %#v, want id/date/amount", got)
	}
	if err := validateDorisSyncConfig(domain.SyncJob{
		JobType:  domain.JobTypeDorisSync,
		SyncMode: domain.SyncModeOverwrite,
		DorisSink: domain.DorisSinkConfig{
			ColumnsSQL: columns,
		},
	}); err != nil {
		t.Fatalf("validateDorisSyncConfig() decimal column error = %v", err)
	}
}

func TestDorisRuntimeVolumesAreUniqueAcrossTasks(t *testing.T) {
	first := dorisVolumeNamesFor("sync-first")
	second := dorisVolumeNamesFor("sync-second")
	if first.sqlTemplate == second.sqlTemplate || first.renderedSQL == second.renderedSQL {
		t.Fatalf("Doris tasks reuse podTemplate volume names: %#v, %#v", first, second)
	}
	for _, name := range []string{first.sqlTemplate, first.renderedSQL, second.sqlTemplate, second.renderedSQL} {
		if len(name) > 63 {
			t.Fatalf("Doris volume name exceeds Kubernetes limit: %q", name)
		}
	}
}

func TestDorisRuntimeSourceColumnsCompileAsOneStagingTable(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		TargetDatabase: "dwd",
		TargetTable:    "daily",
		SyncMode:       domain.SyncModeIncremental,
		DorisSink: domain.DorisSinkConfig{
			MultiEndpointEnabled: true,
			Endpoints: []domain.DorisSyncEndpoint{
				{SourceCatalog: "lakehouse", SourceDatabase: "ods", SourceTable: "orders", IncrementalField: "updated_at", ColumnsSQL: "id BIGINT,\nupdated_at DATETIME"},
				{SourceCatalog: "lakehouse", SourceDatabase: "dws", SourceTable: "growth", IncrementalField: "dt", ColumnsSQL: "order_id BIGINT,\ndt DATE"},
			},
		},
	}
	managedSQL := service.buildMultiEndpointDorisSQL(job, "")
	assertDorisSourceColumnsCompileAsOneStagingTable(t, service, managedSQL)
}

func assertDorisSourceColumnsCompileAsOneStagingTable(t *testing.T, service *ArtifactTemplateService, sql string) {
	t.Helper()
	if got := strings.Count(sql, "CREATE TABLE doris_stage_sink"); got != 1 {
		t.Fatalf("staging table declarations = %d, want one:\n%s", got, sql)
	}
	if strings.Count(sql, "INSERT INTO doris_stage_sink") != 2 || !strings.Contains(sql, "`order_id` string") {
		t.Fatalf("multi-endpoint staging SQL missing merged source fields:\n%s", sql)
	}
	if strings.Contains(sql, "INSERT INTO `dwd`") {
		t.Fatalf("multi-endpoint insert must write to the shared staging table:\n%s", sql)
	}
}

func TestDorisFullAndIncrementalSQLUseConfiguredColumnOrder(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{})
	job := domain.SyncJob{
		JobType:        domain.JobTypeDorisSync,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "orders",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		SQLMode:        domain.SQLModeTemplate,
		DorisSink: domain.DorisSinkConfig{
			IncrementalField: "updated_at",
			ColumnsSQL:       "id BIGINT,\nupdated_at DATETIME,\nname VARCHAR(255)",
		},
	}
	for _, syncMode := range []domain.SyncMode{domain.SyncModeOverwrite, domain.SyncModeIncremental} {
		job.SyncMode = syncMode
		job.SQLOverride = ""
		preview, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{})
		if err != nil {
			t.Fatalf("Build(%s) error = %v", syncMode, err)
		}
		managedSQL := preview.SQL[strings.Index(preview.SQL, "INSERT INTO doris_stage_sink"):]
		if strings.Contains(managedSQL, "SELECT *") || strings.Contains(managedSQL, "SELECT *\n") {
			t.Fatalf("Build(%s) left SELECT *; Doris stream load columns must be explicit:\n%s", syncMode, preview.SQL)
		}
		if !strings.Contains(managedSQL, "SELECT `id`, `updated_at`, `name`") {
			t.Fatalf("Build(%s) did not project columns in Doris sink order:\n%s", syncMode, preview.SQL)
		}
	}

	job.SQLMode = domain.SQLModeCustom
	job.SQLOverride = "INSERT INTO `dwd`.`orders`\nSELECT *\nFROM `lakehouse`.`ods`.`orders`;"
	job.Schedule = domain.ScheduleSpec{Enabled: false, Cron: ""}
	preview, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("Build(custom) error = %v", err)
	}
	customSQL, err := service.buildLakehouseToDorisSQL(job)
	if err != nil {
		t.Fatalf("buildLakehouseToDorisSQL(custom) error = %v", err)
	}
	if customSQL != job.SQLOverride || preview.SQL != job.SQLOverride || !strings.Contains(preview.SQL, "SELECT *") {
		t.Fatalf("Doris custom SQL should remain user-managed:\nsql=%s\npreview=%s", customSQL, preview.SQL)
	}
}

func TestDorisRuntimeSecretIsAppliedBeforeFlinkDeployment(t *testing.T) {
	const namespace = "lakehouse"
	dynamicClient := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	releaser := &KubernetesReleaseService{
		client:    dynamicClient,
		core:      kubernetesfake.NewSimpleClientset(),
		namespace: namespace,
	}
	preview := domain.ArtifactPreview{
		FlinkDeploymentYAML: `apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
metadata:
  name: doris-release
  namespace: lakehouse
`,
		SecretYAML: buildDorisSecretYAML(domain.SyncJob{
			ID: "job-doris-release",
			DorisSink: domain.DorisSinkConfig{
				SecretName: "doris-release-secret",
				Password:   "rotated-password",
			},
		}, namespace),
		Resources: domain.ArtifactResources{Namespace: namespace, CronJobName: "doris-release-cron"},
	}
	err := releaser.Apply(context.Background(), `apiVersion: v1
kind: ConfigMap
metadata:
  name: doris-release-artifacts
  namespace: lakehouse
data:
  statements.sql: SELECT 1;
`, preview)
	if err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	var deploymentExists bool
	for _, action := range dynamicClient.Actions() {
		if action.GetResource().Resource == "flinkdeployments" && action.GetVerb() == "create" {
			deploymentExists = true
		}
	}
	if !deploymentExists {
		t.Fatalf("Apply() actions = %v, want FlinkDeployment", dynamicClient.Actions())
	}
	secret, err := releaser.core.CoreV1().Secrets(namespace).Get(context.Background(), "doris-release-secret", metav1.GetOptions{})
	if err != nil || string(secret.Data["password"]) != "rotated-password" {
		t.Fatalf("runtime Secret = %+v, error = %v", secret, err)
	}
	if err := releaser.deleteIfExists(context.Background(), schema.GroupVersionResource{Group: "", Version: "v1", Resource: "secrets"}, namespace, "doris-release-secret"); err != nil {
		t.Fatalf("deleteIfExists(secret) error = %v", err)
	}
}

func TestDorisIncrementalSQLUsesFrozenWindow(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{})
	job := domain.SyncJob{
		JobType:        domain.JobTypeDorisSync,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "orders",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
		DorisSink: domain.DorisSinkConfig{
			IncrementalField: "updated_at",
			LookbackHours:    24,
			ColumnsSQL:       "id BIGINT,\nupdated_at DATETIME",
		},
	}
	preview, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	for _, want := range []string{"TIMESTAMP '${WINDOW_START}'", "TIMESTAMP '${WINDOW_END}'"} {
		if !strings.Contains(preview.SQL, want) {
			t.Fatalf("Doris incremental SQL needs frozen window %q:\n%s", want, preview.SQL)
		}
	}
	if strings.Contains(preview.SQL, "CURRENT_TIMESTAMP") {
		t.Fatalf("Doris Cron window must be fixed at execution time:\n%s", preview.SQL)
	}
}

func TestDorisRuntimeKeepsConfiguredResources(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{FlinkRunnerJarURL: "local:///shared/usrlib/runner.jar"})
	job := domain.SyncJob{
		JobType:  domain.JobTypeDorisSync,
		SyncMode: domain.SyncModeOverwrite,
		SQLMode:  domain.SQLModeTemplate,
		Resources: domain.ResourceSpec{
			TaskManagerReplicas: 3,
			Parallelism:         4,
		},
		DorisSink: domain.DorisSinkConfig{ColumnsSQL: "id BIGINT"},
	}
	preview, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	deployment := preview.FlinkDeploymentYAML
	for _, want := range []string{
		"    replicas: 3",
		`parallelism.default: "4"`,
		`table.exec.resource.default-parallelism: "4"`,
		`parallelism: 4`,
		"- /",
	} {
		if !strings.Contains(deployment, want) {
			t.Fatalf("Doris runtime missing configured value %q:\n%s", want, deployment)
		}
	}
	if strings.Contains(deployment, "fake-iceberg-sink") {
		t.Fatalf("Doris runtime accidentally used the lakehouse self-sync template:\n%s", deployment)
	}
}

func TestPrepareDorisJobPersistsTwelveHourScheduleAndSecretCredentials(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateJobAccelerationTestTables(t, db)
	repo := store.NewRepository(db)
	auth := AuthContext{
		User:              AuthUser{ID: "usr-doris", Username: "doris-test", DisplayName: "Doris Test"},
		CurrentTenantID:   "tenant-doris-test",
		CurrentTenantRole: domain.TenantRoleAdmin,
	}
	seedBackfillSensorTenant(t, repo, auth.CurrentTenantID)
	now := time.Now()
	target, err := repo.CreateSource(domain.SourceInstance{
		ID:            "src-doris-test",
		TenantID:      auth.CurrentTenantID,
		ResourceScope: domain.ResourceScopePlatformInternal,
		Name:          "doris-orders",
		Type:          domain.SourceTypeDoris,
		Host:          "doris-fe.example",
		Port:          9030,
		DatabaseName:  "dwd",
		Username:      "doris-writer",
		Password:      "doris-secret",
		Status:        "ready",
		CreatedAt:     now,
		UpdatedAt:     now,
	})
	if err != nil {
		t.Fatal(err)
	}
	job, err := repo.CreateJob(domain.SyncJob{
		ID:             "job-doris-prepare",
		TenantID:       auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopePlatformInternal,
		CreatedBy:      auth.User.ID,
		JobType:        domain.JobTypeDorisSync,
		Name:           "orders-doris",
		RuntimeName:    "orders-doris",
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "orders",
		TargetSourceID: target.ID,
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
		Status:         domain.JobStatusDraft,
		Schedule:       domain.ScheduleSpec{Enabled: true, Cron: "0 0 * * *"},
		DorisSink: domain.DorisSinkConfig{
			IncrementalField: "updated_at",
			LookbackHours:    24,
			ColumnsSQL:       "id BIGINT,\nupdated_at DATETIME",
		},
		Resources: domain.ResourceSpec{TaskManagerReplicas: 1, Parallelism: 1},
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	service := &JobService{store: repo}
	prepared, err := service.prepareDorisJobForRelease(auth, job)
	if err != nil {
		t.Fatalf("prepareDorisJobForRelease() error = %v", err)
	}
	if prepared.Schedule.Cron != "0 0 0,12 * * *" || !prepared.Schedule.Enabled {
		t.Fatalf("prepared.Schedule = %#v, want every 12 hours", prepared.Schedule)
	}
	if prepared.DorisSink.FENodes != "doris-fe.example:8030" || prepared.DorisSink.SecretName == "" {
		t.Fatalf("prepared Doris sink = %#v, want FE and secret", prepared.DorisSink)
	}
	if prepared.DorisSink.Password != "doris-secret" {
		t.Fatal("prepared Doris sink did not load source credentials")
	}
	stored, err := repo.GetJob(auth.CurrentTenantID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.DorisSink.Password != "doris-secret" || stored.Schedule.Cron != "0 0 0,12 * * *" {
		t.Fatalf("stored Doris config = %#v", stored.DorisSink)
	}
	patch := db.Model(&domain.SyncJob{}).Where("id = ?", job.ID).Select("doris_sink").Updates(domain.SyncJob{DorisSink: domain.DorisSinkConfig{
		IncrementalField: "updated_at",
		LookbackHours:    24,
		ColumnsSQL:       "id BIGINT,\nupdated_at DATETIME",
	}})
	if patch.Error != nil {
		t.Fatal(patch.Error)
	}
	prepared, err = service.prepareDorisJobForRelease(auth, job)
	if err != nil {
		t.Fatal(err)
	}
	if prepared.DorisSink.Password != "doris-secret" {
		t.Fatal("prepareDorisJobForRelease() should reload the source password when it rotates")
	}
	secretYAML := buildDorisSecretYAML(prepared, "lakehouse")
	if strings.Contains(secretYAML, "namespace: default") {
		t.Fatal("Doris connection Secret should be placed in the runtime namespace")
	}
}

func TestDorisColumnDefinitionsRejectMissingIncrementalField(t *testing.T) {
	err := validateDorisIncrementalColumnsSQL("updated_at", "id BIGINT,\nname VARCHAR(255)")
	if err == nil || !strings.Contains(err.Error(), "updated_at") {
		t.Fatalf("validateDorisIncrementalColumnsSQL() error = %v, want missing incremental field", err)
	}
	if err := validateDorisIncrementalColumnsSQL("updated_at", "id BIGINT,\nupdated_at DATETIME"); err != nil {
		t.Fatalf("validateDorisIncrementalColumnsSQL() valid columns error = %v", err)
	}
}

func TestDorisSourceHTTPPortDefaultsAndCanBeCleared(t *testing.T) {
	created, err := normalizeCreateSourceInput(CreateSourceInput{Type: domain.SourceTypeDoris, Host: "http://doris-fe:9030/", Port: 9030, DatabaseName: "dwd"})
	if err != nil || created.StreamLoadHTTPPort != 8030 || created.Host != "doris-fe:9030" {
		t.Fatalf("normalizeCreateSourceInput() = %#v, %v", created, err)
	}
	existing := domain.SourceInstance{Type: domain.SourceTypeDoris, StreamLoadHTTPPort: 18030}
	updated, err := normalizeUpdateSourceInput(existing, UpdateSourceInput{Type: domain.SourceTypeDoris, Port: 9030})
	if err != nil || updated.StreamLoadHTTPPort != 18030 {
		t.Fatalf("normalizeUpdateSourceInput() = %#v, %v", updated, err)
	}
	updated, err = normalizeUpdateSourceInput(existing, UpdateSourceInput{Type: domain.SourceTypeDoris, StreamLoadHTTPPort: 8040, Port: 9030})
	if err != nil || updated.StreamLoadHTTPPort != 8040 {
		t.Fatalf("normalizeUpdateSourceInput(explicit HTTP port) = %#v, %v", updated, err)
	}
	updated, err = normalizeUpdateSourceInput(existing, UpdateSourceInput{Type: domain.SourceTypeMySQL, Port: 3306})
	if err != nil || updated.StreamLoadHTTPPort != 0 {
		t.Fatalf("normalizeUpdateSourceInput(MySQL) = %#v, %v", updated, err)
	}
}

func TestDorisRuntimeManifestKeepsCredentialsOutOfSQLAndCronRestartYAML(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{
		KubernetesNamespace:       "lakehouse",
		FlinkStateRoot:            "s3://state",
		FlinkRunnerJarURL:         "local:///shared/usrlib/runner.jar",
		DorisDriverJarURL:         "local:///shared/corejars/mysql-connector-j.jar",
		DorisFlinkConnectorJarURL: "local:///shared/corejars/flink-doris-connector.jar",
	})
	job := domain.SyncJob{
		ID:             "job-doris-manifest",
		JobType:        domain.JobTypeDorisSync,
		Name:           "orders-doris",
		RuntimeName:    "orders-doris",
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "orders",
		TargetSourceID: "src-doris",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
		Schedule:       domain.ScheduleSpec{Enabled: true, Cron: "0 0 0,12 * * *"},
		DorisSink: domain.DorisSinkConfig{
			FENodes:          "doris-fe:8030",
			Username:         "lakehouse",
			Password:         "must-stay-in-secret",
			SecretName:       "doris-orders-credentials",
			IncrementalField: "updated_at",
			LookbackHours:    24,
			ColumnsSQL:       "id BIGINT,\nupdated_at DATETIME",
		},
		Resources: domain.ResourceSpec{TaskManagerReplicas: 1, Parallelism: 1},
	}
	preview, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(preview.FlinkDeploymentYAML), &root); err != nil {
		t.Fatalf("generated FlinkDeployment is not valid YAML: %v\n%s", err, preview.FlinkDeploymentYAML)
	}
	configuration := childByKey(childByKey(yamlDocumentMapping(&root), "spec"), "flinkConfiguration")
	if childByKey(configuration, "restart-strategy.type").Value != "none" {
		t.Fatalf("Doris incremental deployment must not restart a partial load:\n%s", preview.FlinkDeploymentYAML)
	}
	if strings.Contains(preview.SQL, job.DorisSink.Password) || strings.Contains(preview.CronJobYAML, job.DorisSink.Password) || strings.Contains(preview.FlinkDeploymentYAML, job.DorisSink.Password) {
		t.Fatal("Doris connection password must be stored only in its Secret")
	}
	for _, want := range []string{
		"value: \"doris-fe:8030\"",
		"- name: DORIS_PASSWORD",
		"secretKeyRef:",
		"name: \"" + job.DorisSink.SecretName + "\"",
	} {
		if !strings.Contains(preview.FlinkDeploymentYAML, want) {
			t.Fatalf("Doris FlinkDeployment missing credential reference %q:\n%s", want, preview.FlinkDeploymentYAML)
		}
	}
	secretYAML := buildDorisSecretYAML(job, "lakehouse")
	var secret yaml.Node
	if err := yaml.Unmarshal([]byte(secretYAML), &secret); err != nil {
		t.Fatalf("generated Doris Secret is not valid YAML: %v\n%s", err, secretYAML)
	}
	secretObject := yamlDocumentMapping(&secret)
	if childByKey(secretObject, "kind").Value != "Secret" || childByKey(secretObject, "apiVersion").Value != "v1" {
		t.Fatalf("generated Doris Secret has unexpected kind: %s", secretYAML)
	}
	metadata := childByKey(secretObject, "metadata")
	if childByKey(metadata, "name").Value != job.DorisSink.SecretName || childByKey(metadata, "namespace").Value != "lakehouse" {
		t.Fatalf("generated Doris Secret has unexpected metadata: %s", secretYAML)
	}
	encoded := childByKey(childByKey(secretObject, "data"), "password").Value
	password, decodeErr := base64.StdEncoding.DecodeString(encoded)
	if decodeErr != nil || string(password) != job.DorisSink.Password {
		t.Fatal("generated Doris Secret does not contain the connection password")
	}
}

func TestDorisCustomArtifactPreviewAndSourceScopedSecret(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{
		KubernetesNamespace:       "lakehouse",
		FlinkStateRoot:            "s3://state",
		FlinkRunnerJarURL:         "local:///shared/usrlib/runner.jar",
		DorisDriverJarURL:         "local:///shared/corejars/mysql-connector-j.jar",
		DorisFlinkConnectorJarURL: "local:///shared/corejars/doris-connector.jar",
	})
	job := domain.SyncJob{
		ID:             "job-doris-custom",
		JobType:        domain.JobTypeDorisSync,
		Name:           "orders-doris-custom",
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "orders",
		TargetSourceID: "src-doris",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeCustom,
		Schedule:       domain.ScheduleSpec{Enabled: true, Cron: "0 0 0,12 * * *"},
		SQLOverride:    "INSERT INTO `dwd`.`orders` SELECT * FROM `lakehouse`.`ods`.`orders`;",
		DorisSink: domain.DorisSinkConfig{
			IncrementalField: "updated_at",
			LookbackHours:    24,
			ColumnsSQL:       "id BIGINT,\nupdated_at DATETIME",
		},
		Resources: domain.ResourceSpec{TaskManagerReplicas: 1, Parallelism: 1},
	}
	preview, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if strings.Contains(preview.SQL, "CREATE TABLE doris_stage_sink") {
		t.Fatal("custom SQL should not be rewritten to the managed Doris sink")
	}
	if !strings.Contains(preview.CronJobYAML, "CronJob disabled") {
		t.Fatalf("custom SQL must not use the managed restart schedule: %s", preview.CronJobYAML)
	}
	if strings.Contains(preview.FlinkDeploymentYAML, "flink-doris-connector.jar") {
		t.Fatal("custom SQL should not receive the managed Doris connector")
	}
	if got := buildDorisSecretName(job.ID); got != buildDorisSecretName(job.ID) || !strings.HasPrefix(got, "doris-") || len(got) > 63 {
		t.Fatalf("buildDorisSecretName() = %q, want a stable valid name", got)
	}
}

func TestDorisUpdateClearsCustomArtifactsWhenSwitchingSyncMode(t *testing.T) {
	job := domain.SyncJob{
		JobType:                 domain.JobTypeDorisSync,
		SyncMode:                domain.SyncModeIncremental,
		SQLMode:                 domain.SQLModeCustom,
		SQLOverride:             "SELECT 1;",
		FlinkDeploymentOverride: "apiVersion: flink.apache.org/v1beta1",
		CronJobOverride:         "apiVersion: batch/v1",
	}
	if job.SyncMode != domain.SyncModeOverwrite {
		job.SQLMode = domain.SQLModeTemplate
		job.SQLOverride = ""
		job.FlinkDeploymentOverride = ""
		job.CronJobOverride = ""
	}
	if job.SQLMode != domain.SQLModeTemplate || job.SQLOverride != "" || job.FlinkDeploymentOverride != "" || job.CronJobOverride != "" {
		t.Fatalf("switching to a full Doris load retained custom artifacts: %+v", job)
	}
}

func TestDorisUpdateRefreshesCredentialsAndCustomPreviewButKeepsItsSecret(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateJobAccelerationTestTables(t, db)
	repo := store.NewRepository(db)
	auth := AuthContext{
		User:              AuthUser{ID: "usr-doris-update", Username: "doris-update", DisplayName: "Doris Update"},
		CurrentTenantID:   "tenant-doris-update",
		CurrentTenantRole: domain.TenantRoleAdmin,
	}
	seedBackfillSensorTenant(t, repo, auth.CurrentTenantID)
	now := time.Now()
	target, err := repo.CreateSource(domain.SourceInstance{
		ID:            "src-doris-update-target",
		TenantID:      auth.CurrentTenantID,
		ResourceScope: domain.ResourceScopePlatformInternal,
		Name:          "doris-update-target",
		Type:          domain.SourceTypeDoris,
		Host:          "doris-update.example",
		Port:          9030,
		DatabaseName:  "dwd",
		Username:      "doris-update-writer",
		Password:      "first-password",
		Status:        "ready",
		CreatedAt:     now,
		UpdatedAt:     now,
	})
	if err != nil {
		t.Fatal(err)
	}

	job, err := repo.CreateJob(domain.SyncJob{
		ID:             "job-doris-update",
		TenantID:       auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopePlatformInternal,
		CreatedBy:      auth.User.ID,
		JobType:        domain.JobTypeDorisSync,
		Name:           "orders-doris-update",
		RuntimeName:    "orders-doris-update",
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "orders",
		TargetSourceID: target.ID,
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
		Status:         domain.JobStatusDraft,
		Schedule:       domain.ScheduleSpec{Enabled: true, Cron: "0 0 0,12 * * *"},
		DorisSink: domain.DorisSinkConfig{
			FENodes:              "doris-update.example:8030",
			Username:             target.Username,
			SecretName:           "existing-doris-secret",
			IncrementalField:     "updated_at",
			LookbackHours:        24,
			ColumnsSQL:           "id BIGINT,\nupdated_at DATETIME",
			Password:             "first-password",
			SourcePasswordDigest: secretDigest("first-password"),
		},
		Resources: domain.ResourceSpec{TaskManagerReplicas: 1, Parallelism: 1},
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}

	if err := repo.UpdateSource(domain.SourceInstance{
		ID:            target.ID,
		TenantID:      target.TenantID,
		ResourceScope: target.ResourceScope,
		Name:          target.Name,
		Type:          target.Type,
		Host:          target.Host,
		Port:          target.Port,
		DatabaseName:  target.DatabaseName,
		Username:      target.Username,
		Password:      "rotated-password",
		Status:        target.Status,
		CreatedAt:     target.CreatedAt,
		UpdatedAt:     now,
	}); err != nil {
		t.Fatal(err)
	}

	preview, err := (&JobService{store: repo, templates: NewArtifactTemplateService(config.Config{
		KubernetesNamespace:       "lakehouse",
		FlinkStateRoot:            "s3://state",
		FlinkRunnerJarURL:         "local:///shared/usrlib/runner.jar",
		DorisDriverJarURL:         "local:///shared/corejars/mysql-connector-j.jar",
		DorisFlinkConnectorJarURL: "local:///shared/corejars/doris-connector.jar",
	})}).buildPreview(auth, job)
	if err != nil {
		t.Fatalf("buildPreview() error = %v", err)
	}
	if !strings.Contains(preview.SQL, "CREATE TABLE doris_stage_sink") {
		t.Fatalf("Doris template SQL should be generated instead of the ClickHouse target table preview:\n%s", preview.SQL)
	}
	stored, err := repo.GetJob(auth.CurrentTenantID, job.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.DorisSink.SecretName != "existing-doris-secret" || stored.DorisSink.Password != "rotated-password" || stored.DorisSink.FENodes != "doris-update.example:8030" {
		t.Fatalf("Doris source update changed user configuration or missed credentials: %#v", stored.DorisSink)
	}

	updated, err := (&JobService{store: repo, templates: NewArtifactTemplateService(config.Config{})}).Update(auth, job.ID, UpdateJobInput{
		JobType:        domain.JobTypeDorisSync,
		Name:           "orders-doris-update-renamed",
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "orders",
		TargetSourceID: target.ID,
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		Schedule:       domain.ScheduleSpec{Enabled: false, Cron: ""},
		Incremental:    domain.IncrementalConfig{Enabled: true, Conditions: []domain.IncrementalCondition{{Field: "updated_at"}}},
		DorisSink: domain.DorisSinkConfig{
			IncrementalField: "updated_at",
			LookbackHours:    12,
			ColumnsSQL:       "id BIGINT,\nupdated_at DATETIME",
		},
		Resources: domain.ResourceSpec{TaskManagerReplicas: 2, Parallelism: 2},
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if !updated.Schedule.Enabled || updated.Schedule.Cron != "0 0 0,12 * * *" || updated.DorisSink.LookbackHours != 12 {
		t.Fatalf("Doris Update() did not preserve its managed schedule/config: %+v", updated)
	}
}

func TestDorisDeleteRemovesOwnedConnectionSecret(t *testing.T) {
	db := openBackfillSensorTestDB(t)
	truncateJobAccelerationTestTables(t, db)
	repo := store.NewRepository(db)
	auth := AuthContext{
		User:              AuthUser{ID: "usr-doris-delete", Username: "doris-delete", DisplayName: "Doris Delete"},
		CurrentTenantID:   "tenant-doris-delete",
		CurrentTenantRole: domain.TenantRoleAdmin,
	}
	seedBackfillSensorTenant(t, repo, auth.CurrentTenantID)
	now := time.Now()
	job, err := repo.CreateJob(domain.SyncJob{
		ID:             "job-doris-delete",
		TenantID:       auth.CurrentTenantID,
		ResourceScope:  domain.ResourceScopeTenantPrivate,
		CreatedBy:      auth.User.ID,
		JobType:        domain.JobTypeDorisSync,
		Name:           "orders-doris-delete",
		RuntimeName:    "orders-doris-delete",
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "orders",
		TargetSourceID: "src-doris-delete",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeOverwrite,
		SQLMode:        domain.SQLModeTemplate,
		Status:         domain.JobStatusDraft,
		DorisSink: domain.DorisSinkConfig{
			ColumnsSQL: "id BIGINT,\nupdated_at DATETIME",
		},
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	secretName := buildDorisSecretName(job.ID)
	dynamicClient := dynamicfake.NewSimpleDynamicClient(runtime.NewScheme())
	coreClient := kubernetesfake.NewSimpleClientset(&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: secretName, Namespace: "lakehouse"}})
	releaser := &KubernetesReleaseService{client: dynamicClient, core: coreClient, namespace: "lakehouse"}
	service := &JobService{store: repo, releaser: releaser, templates: NewArtifactTemplateService(config.Config{KubernetesNamespace: "lakehouse"})}
	if err := service.Delete(auth, job.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, err := coreClient.CoreV1().Secrets("lakehouse").Get(context.Background(), secretName, metav1.GetOptions{}); err == nil {
		t.Fatal("Delete() left the Doris connection Secret in Kubernetes")
	}
	if _, err := repo.GetJob(auth.CurrentTenantID, job.ID); err == nil {
		t.Fatal("Delete() left the Doris task in the database")
	}
}

func TestDorisCloneKeepsManagedSinkWithoutCopyingCredentials(t *testing.T) {
	source := domain.SyncJob{
		ID:             "job-doris-clone-source",
		JobType:        domain.JobTypeDorisSync,
		Name:           "orders-doris",
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "orders",
		TargetSourceID: "src-doris",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
		Schedule:       domain.ScheduleSpec{Enabled: true, Cron: "0 0 0,12 * * *"},
		DorisSink: domain.DorisSinkConfig{
			FENodes:              "doris-fe:8030",
			Username:             "lakehouse",
			Password:             "do-not-copy",
			SourcePasswordDigest: secretDigest("do-not-copy"),
			SecretName:           "doris-source-secret",
			IncrementalField:     "updated_at",
			LookbackHours:        24,
			ColumnsSQL:           "id BIGINT,\nupdated_at DATETIME",
		},
	}
	input := cloneJobCreateInput(source, "orders-doris-copy", CloneJobInput{})
	if input.DorisSink.Password != "" || input.DorisSink.SourcePasswordDigest != "" || input.DorisSink.SecretName != "" {
		t.Fatalf("Doris clone copied runtime credentials: %#v", input.DorisSink)
	}
	if input.DorisSink.ColumnsSQL != source.DorisSink.ColumnsSQL || input.DorisSink.IncrementalField != "updated_at" || input.DorisSink.LookbackHours != 24 {
		t.Fatalf("Doris clone lost sink configuration: %#v", input.DorisSink)
	}
}

func TestDorisMultiEndpointBuildsIndependentFilteredInserts(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{})
	job := domain.SyncJob{
		ID:             "job-doris-multi",
		RuntimeName:    "sync-doris-multi",
		JobType:        domain.JobTypeDorisSync,
		Name:           "orders-and-growth",
		SourceID:       domain.LakehouseSourceID,
		TargetSourceID: "src-doris",
		TargetDatabase: "dwd",
		TargetTable:    "daily",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
		DorisSink: domain.DorisSinkConfig{
			ColumnsSQL:           "id BIGINT,\nupdated_at DATETIME",
			MultiEndpointEnabled: true,
			Endpoints: []domain.DorisSyncEndpoint{
				{SourceCatalog: "lakehouse", SourceDatabase: "ods", SourceTable: "orders", IncrementalField: "updated_at", ColumnsSQL: "id BIGINT,\nupdated_at DATETIME"},
				{SourceCatalog: "lakehouse", SourceDatabase: "dws", SourceTable: "growth", IncrementalField: "dt", ColumnsSQL: "order_id BIGINT,\ndt DATE"},
			},
		},
	}
	preview, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	for _, want := range []string{
		"FROM `lakehouse`.`ods`.`orders`",
		"FROM `lakehouse`.`dws`.`growth`",
		"INSERT INTO doris_stage_sink",
		"`order_id` string",
		"`updated_at` >= TIMESTAMP '${WINDOW_START}'",
		"`dt` >= TIMESTAMP '${WINDOW_START}'",
		"SELECT `id`, `updated_at`",
		"SELECT `order_id`, `dt`",
		"'sink.properties.columns' = 'id, updated_at, order_id, dt'",
	} {
		if !strings.Contains(preview.SQL, want) {
			t.Fatalf("multi-endpoint SQL missing %q:\n%s", want, preview.SQL)
		}
	}
	if got := strings.Count(preview.SQL, "INSERT INTO "); got != 2 {
		t.Fatalf("multi-endpoint INSERT count = %d, want 2:\n%s", got, preview.SQL)
	}
}

func TestDorisMultiEndpointRejectsDuplicateProjection(t *testing.T) {
	job := domain.SyncJob{
		SyncMode: domain.SyncModeIncremental,
		DorisSink: domain.DorisSinkConfig{
			ColumnsSQL: "id BIGINT,\nupdated_at DATETIME",
			Endpoints: []domain.DorisSyncEndpoint{
				{SourceCatalog: "lakehouse", SourceDatabase: "ods", SourceTable: "orders", IncrementalField: "updated_at", ColumnsSQL: "id BIGINT,\nupdated_at DATETIME"},
				{SourceCatalog: "lakehouse", SourceDatabase: "ods", SourceTable: "orders", IncrementalField: "updated_at", ColumnsSQL: "id BIGINT,\nupdated_at DATETIME"},
			},
		},
	}
	if _, err := normalizeDorisSyncEndpoints(true, job.DorisSink.Endpoints); err == nil || !strings.Contains(err.Error(), "重复") {
		t.Fatalf("normalizeDorisSyncEndpoints() error = %v, want duplicate source error", err)
	}
}

func TestDorisMultiEndpointNormalizationRejectsNullOrNumericCursorAndUnknownColumns(t *testing.T) {
	columns := []domain.SourceColumn{
		{Name: "id", DataType: "BIGINT", Nullable: false},
		{Name: "updated_at", DataType: "TIMESTAMP", Nullable: true},
		{Name: "version", DataType: "BIGINT", Nullable: false},
	}
	tests := []struct {
		name     string
		endpoint domain.DorisSyncEndpoint
		expected string
	}{
		{name: "missing source column", endpoint: domain.DorisSyncEndpoint{SourceTable: "orders", IncrementalField: "updated_at", ColumnsSQL: "id BIGINT,\nupdated_at DATETIME,\nmissing_col BIGINT"}, expected: "missing_col"},
		{name: "nullable cursor", endpoint: domain.DorisSyncEndpoint{SourceTable: "orders", IncrementalField: "updated_at", ColumnsSQL: "id BIGINT,\nupdated_at DATETIME"}, expected: "nullable"},
		{name: "numeric cursor", endpoint: domain.DorisSyncEndpoint{SourceTable: "orders", IncrementalField: "version", ColumnsSQL: "id BIGINT,\nversion BIGINT"}, expected: "不得使用数值或字符串"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			test.endpoint.SourceCatalog = "lakehouse"
			test.endpoint.SourceDatabase = "ods"
			err := validateDorisEndpointStructure(domain.SyncModeIncremental, test.endpoint, columns)
			if err == nil || !strings.Contains(err.Error(), test.expected) {
				t.Fatalf("validateDorisEndpointStructure() error = %v, want %q", err, test.expected)
			}
		})
	}
}

func TestDorisMultiEndpointNormalizesIndependentFields(t *testing.T) {
	endpoints, err := normalizeDorisSyncEndpoints(true, []domain.DorisSyncEndpoint{
		{SourceCatalog: " lakehouse ", SourceDatabase: " ods ", SourceTable: " orders ", IncrementalField: " updated_at ", ColumnsSQL: " id BIGINT,\nupdated_at DATETIME "},
		{SourceCatalog: "lakehouse", SourceDatabase: "dws", SourceTable: "growth", IncrementalField: "dt", ColumnsSQL: "order_id BIGINT,\ndt DATE"},
	})
	if err != nil {
		t.Fatalf("normalizeDorisSyncEndpoints() error = %v", err)
	}
	if endpoints[0].Name != "" || endpoints[0].SourceCatalog != "lakehouse" || endpoints[0].SourceTable != "orders" || endpoints[1].IncrementalField != "dt" {
		t.Fatalf("normalized endpoints = %#v", endpoints)
	}
	job := domain.SyncJob{SyncMode: domain.SyncModeIncremental, DorisSink: domain.DorisSinkConfig{Endpoints: endpoints}}
	applyFirstDorisEndpoint(&job)
	if job.SourceDatabase != "ods" || job.SourceTable != "orders" || job.DorisSink.IncrementalField != "updated_at" {
		t.Fatalf("compatibility source fields = %#v / %#v", job, job.DorisSink)
	}
}

func TestDorisMultiEndpointOverwriteAllowsCoexistingName(t *testing.T) {
	job := domain.SyncJob{
		SyncMode: domain.SyncModeOverwrite,
		DorisSink: domain.DorisSinkConfig{Endpoints: []domain.DorisSyncEndpoint{
			{SourceCatalog: "lakehouse", SourceDatabase: "ods", SourceTable: "orders", ColumnsSQL: "id BIGINT"},
			{SourceCatalog: "lakehouse", SourceDatabase: "dws", SourceTable: "orders_archive", ColumnsSQL: "id BIGINT,\nprocessed_at DATETIME"},
		}},
	}
	job.DorisSink.MultiEndpointEnabled = true
	if err := validateDorisSyncConfig(job); err != nil {
		t.Fatalf("overwrite multi-endpoint config error = %v", err)
	}
}

func TestDorisMultiEndpointRejectsSameSourceTwice(t *testing.T) {
	_, err := normalizeDorisSyncEndpoints(true, []domain.DorisSyncEndpoint{
		{SourceCatalog: "lakehouse", SourceDatabase: "ods", SourceTable: "orders", IncrementalField: "updated_at", ColumnsSQL: "id BIGINT,\nupdated_at DATETIME"},
		{SourceCatalog: "LAKEHOUSE", SourceDatabase: "ODS", SourceTable: "ORDERS", IncrementalField: "updated_at", ColumnsSQL: "id BIGINT,\nupdated_at DATETIME"},
	})
	if err == nil || !strings.Contains(err.Error(), "重复") {
		t.Fatalf("normalizeDorisSyncEndpoints() error = %v, want duplicate source error", err)
	}
}

func TestDorisIncrementalRequiresBusinessTimeField(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{})
	job := domain.SyncJob{
		JobType:        domain.JobTypeDorisSync,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "orders",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
		DorisSink: domain.DorisSinkConfig{
			IncrementalField: "id",
			LookbackHours:    24,
			ColumnsSQL:       "id BIGINT,\nupdated_at TIMESTAMP(6)",
		},
	}
	if _, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{}); err == nil || !strings.Contains(err.Error(), "时间字段") {
		t.Fatalf("Build(cursor=id) error = %v, want a time-field validation error", err)
	}
	job.DorisSink.IncrementalField = "updated_at"
	preview, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("Build(cursor=updated_at) error = %v", err)
	}
	if !strings.Contains(preview.SQL, "`updated_at` >= TIMESTAMP '${WINDOW_START}'") {
		t.Fatalf("Build(cursor=updated_at) missing window predicate:\n%s", preview.SQL)
	}
}

func TestDorisFENodesNormalizesSourceHost(t *testing.T) {
	for _, sourceHost := range []string{"doris-fe:9030", "http://doris-fe:9030/", "doris-fe"} {
		got := defaultDorisFENodes(domain.SourceInstance{Host: sourceHost, Port: 9030, StreamLoadHTTPPort: 8030})
		if got != "doris-fe:8030" {
			t.Errorf("defaultDorisFENodes(%q) = %q, want doris-fe:8030", sourceHost, got)
		}
	}
	if got := normalizeDorisSinkInput(domain.DorisSinkConfig{FENodes: "doris-fe:9030"}, 8040).FENodes; got != "doris-fe:8040" {
		t.Fatalf("normalizeDorisSinkInput() = %q, want one FE HTTP endpoint", got)
	}
}

func TestDorisCronUsesCompletedHourWindow(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{})
	job := domain.SyncJob{
		JobType: domain.JobTypeDorisSync, SyncMode: domain.SyncModeIncremental, SQLMode: domain.SQLModeTemplate,
		Schedule:  domain.ScheduleSpec{Enabled: true, Cron: "0 0 0,12 * * *"},
		DorisSink: domain.DorisSinkConfig{IncrementalField: "updated_at", ScheduleHours: 12, LookbackHours: 24, ColumnsSQL: "id BIGINT,\nupdated_at TIMESTAMP(6)"},
	}
	preview, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	for _, want := range []string{
		`WINDOW_RUN_TS="$(date +%s)"`,
		`WINDOW_END_TS="$((WINDOW_RUN_TS - WINDOW_RUN_TS % 3600 - 3600))"`,
		`WINDOW_START_TS="$((WINDOW_END_TS - (24 + 1) * 3600))"`,
	} {
		if !strings.Contains(preview.FlinkDeploymentYAML, want) {
			t.Fatalf("Doris FlinkDeployment missing %q:\n%s", want, preview.FlinkDeploymentYAML)
		}
	}
}

func TestDorisCronRequiresCompletedWindowBeforeRestart(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{})
	job := domain.SyncJob{
		JobType: domain.JobTypeDorisSync, SyncMode: domain.SyncModeIncremental, SQLMode: domain.SQLModeTemplate,
		Schedule:  domain.ScheduleSpec{Enabled: true, Cron: "0 0 0,12 * * *"},
		DorisSink: domain.DorisSinkConfig{IncrementalField: "updated_at", ColumnsSQL: "id BIGINT,\nupdated_at TIMESTAMP(6)"},
	}
	preview, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	for _, want := range []string{
		`creationTimestamp`,
		`window_complete=0`,
		`max_restart_ts=0`,
		`"finishedAt":"[^"]*"`,
		`ready=0`,
		`has not completed its configured window`,
	} {
		if !strings.Contains(preview.CronJobYAML, want) {
			t.Fatalf("Doris CronJob missing prerequisite %q:\n%s", want, preview.CronJobYAML)
		}
	}
}

func TestDorisCronWaitsForPreviousWindowAndCompletesPatch(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{KubernetesNamespace: "lakehouse", KubernetesKubectlImage: "kubectl:test"})
	job := domain.SyncJob{
		ID:        "job-doris-cron",
		JobType:   domain.JobTypeDorisSync,
		SyncMode:  domain.SyncModeIncremental,
		SQLMode:   domain.SQLModeTemplate,
		Schedule:  domain.ScheduleSpec{Enabled: true, Cron: "0 0 0,12 * * *"},
		DorisSink: domain.DorisSinkConfig{IncrementalField: "updated_at", ScheduleHours: 12, CompletionMarginMinutes: 30, LookbackHours: 24, ColumnsSQL: "id BIGINT,\nupdated_at TIMESTAMP(6)"},
	}
	preview, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	for _, want := range []string{
		`status=$(printf '%s' "$deployment" | grep -o '"state":"[^"]*"'`,
		`FINISHED) window_complete=1`,
		`FAILED|CANCELED|FAILING) window_failed=1`,
		`-ge 39600`,
		`sleep 1800`,
		`RESTART_NONCE="$(date +%s)"`,
		`echo "[$(date)] Done."`,
		`activeDeadlineSeconds: 41700`,
	} {
		if !strings.Contains(preview.CronJobYAML, want) {
			t.Fatalf("Doris CronJob missing %q:\n%s", want, preview.CronJobYAML)
		}
	}
	if strings.Contains(preview.CronJobYAML, "date +%%s") {
		t.Fatalf("Doris CronJob contains an unexpanded shell format:\n%s", preview.CronJobYAML)
	}
}

func TestDorisScheduleAndCompletionMarginConfigured(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{KubernetesNamespace: "lakehouse"})
	job := domain.SyncJob{
		ID:             "job-doris-daily",
		JobType:        domain.JobTypeDorisSync,
		Name:           "orders-doris-daily",
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "ods",
		SourceTable:    "orders",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		SQLMode:        domain.SQLModeTemplate,
		Schedule:       domain.ScheduleSpec{Enabled: true, Cron: dorisScheduleCron(24)},
		DorisSink: domain.DorisSinkConfig{
			IncrementalField:        "updated_at",
			LookbackHours:           48,
			ScheduleHours:           24,
			CompletionMarginMinutes: 60,
			ColumnsSQL:              "id BIGINT,\nupdated_at DATETIME",
		},
	}
	preview, err := service.Build(job, domain.SourceInstance{}, domain.SourceTable{})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	for _, want := range []string{
		`schedule: "0 0 0 * * *"`,
		`creationTimestamp`,
		`-ge 82800`,
		`waiting 60 minutes`,
	} {
		if !strings.Contains(preview.CronJobYAML, want) {
			t.Fatalf("Doris CronJob missing %q:\n%s", want, preview.CronJobYAML)
		}
	}
	for _, want := range []string{
		"WINDOW_END_TS=\"$((WINDOW_RUN_TS - WINDOW_RUN_TS % 3600 - 3600))\"\n              WINDOW_START_TS=\"$((WINDOW_END_TS - (48 + 1) * 3600))\"",
	} {
		if !strings.Contains(preview.FlinkDeploymentYAML, want) {
			t.Fatalf("Doris FlinkDeployment missing %q:\n%s", want, preview.FlinkDeploymentYAML)
		}
	}

	if err := (&JobService{}).validateDorisSyncJob(domain.SyncJob{JobType: domain.JobTypeDorisSync, SyncMode: domain.SyncModeIncremental}); err == nil {
	}
	invalid := job
	invalid.DorisSink.ScheduleHours = 6
	if err := (&JobService{}).validateDorisSyncJob(invalid); err == nil || !strings.Contains(err.Error(), "12 或 24") {
		t.Fatalf("validateDorisSyncJob(schedule=6) error = %v", err)
	}
	invalid.DorisSink.ScheduleHours = 12
	invalid.DorisSink.CompletionMarginMinutes = 720
	if err := (&JobService{}).validateDorisSyncJob(invalid); err == nil || !strings.Contains(err.Error(), "小于同步间隔") {
		t.Fatalf("validateDorisSyncJob(completion margin) error = %v", err)
	}
}
