package service

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func seedTestConfig() config.Config {
	return config.Config{
		KubernetesNamespace:           "lakehouse",
		KubernetesFlinkImage:          "flink:1.20",
		KubernetesFlinkSA:             "flink-sa",
		FetchDepsImage:                "busybox:latest",
		FlinkJarsPVC:                  "flink-jars",
		FlinkStateRoot:                "s3://flink-state/flink",
		S3Endpoint:                    "http://minio:9000",
		S3PathStyleAccess:             "true",
		S3AccessKey:                   "ak",
		S3SecretKey:                   "sk",
		FlinkRunnerJarURL:             "runner.jar",
		IcebergRuntimeJarURL:          "iceberg-runtime.jar",
		IcebergAWSBundleJarURL:        "iceberg-aws.jar",
		MySQLDriverJarURL:             "mysql.jar",
		ClickHouseDriverJarURL:        "clickhouse.jar",
		ClickHouseFlinkJarURL:         "clickhouse-flink.jar",
		HadoopClientAPIJarURL:         "hadoop-api.jar",
		HadoopClientRuntimeJarURL:     "hadoop-runtime.jar",
		S3PrestoPluginJarURL:          "s3-presto.jar",
		FlinkParquetJarURL:            "flink-parquet.jar",
		FlinkJDBCConnectorJarURL:      "flink-jdbc.jar",
		HTTPCore5JarURL:               "httpcore5.jar",
		HTTPClient5JarURL:             "httpclient5.jar",
		HTTPCore5H2JarURL:             "httpcore5-h2.jar",
		FlinkCDCDistJarURL:            "cdc-dist.jar",
		FlinkCDCPipelineMySQLJarURL:   "cdc-mysql.jar",
		FlinkCDCPipelineIcebergJarURL: "cdc-iceberg.jar",
	}
}

func seedTestJob() domain.SyncJob {
	return domain.SyncJob{
		ID: "job-seed-validation", RuntimeName: "seed-validation",
		JobType: domain.JobTypeSQLSync, Name: "seed-validation",
		SourceID: "source-seed", SourceTableID: "table-seed",
		SourceCatalog: "lakehouse", SourceDatabase: "ods", SourceTable: "orders",
		TargetSourceID: domain.LakehouseSourceID, TargetCatalog: "lakehouse",
		TargetDatabase: "dwd", TargetTable: "orders",
		SyncMode: domain.SyncModeOverwrite, SQLMode: domain.SQLModeTemplate,
		Resources: domain.ResourceSpec{
			JobManagerCPU: "250m", JobManagerMemory: "1536m",
			TaskManagerCPU: "350m", TaskManagerMemory: "3072m",
			TaskManagerReplicas: 2, Parallelism: 3,
		},
	}
}

func decodeSeedManifest(t *testing.T, content string) (*yaml.Node, *yaml.Node, *yaml.Node) {
	t.Helper()
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(content), &root); err != nil {
		t.Fatalf("FlinkDeployment YAML is invalid: %v\n%s", err, content)
	}
	doc := yamlDocumentMapping(&root)
	if doc == nil {
		t.Fatal("FlinkDeployment YAML root is not a mapping")
	}
	spec := mappingChild(doc, "spec")
	config := mappingChild(spec, "flinkConfiguration")
	if spec == nil || config == nil {
		t.Fatalf("FlinkDeployment lacks spec.flinkConfiguration:\n%s", content)
	}
	return doc, spec, config
}

func assertSeedConfiguration(t *testing.T, content string, expected map[string]string) {
	t.Helper()
	for key, want := range expected {
		assertYAMLScalar(t, content, want, "spec", "flinkConfiguration", key)
	}
}

func assertNoSharedRuntimeArtifacts(t *testing.T, content string) {
	t.Helper()
	for _, forbidden := range []string{"shared-jars", "persistentVolumeClaim", "fetch-deps"} {
		if strings.Contains(content, forbidden) {
			t.Fatalf("image-mode FlinkDeployment contains %q:\n%s", forbidden, content)
		}
	}
}

func TestFlinkDeploymentBatchTuningDoesNotLeakToStreamingBaseline(t *testing.T) {
	baseline := defaultFlinkDeploymentTemplate()
	for _, forbidden := range []string{"jobmanager.scheduler: AdaptiveBatch", "execution.batch.job-recovery.enabled"} {
		if strings.Contains(baseline, forbidden) {
			t.Fatalf("shared default template must not force streaming jobs to batch tuning %q", forbidden)
		}
	}
	for _, required := range []string{"classloader.resolve-order: parent-first", "classloader.parent-first-patterns.additional: org.apache.pekko.;scala."} {
		if !strings.Contains(baseline, required) {
			t.Fatalf("shared default template lost classloader setting %q", required)
		}
	}
	streaming := baseline
	streaming = upsertFlinkConfigurationEntry(streaming, "execution.runtime-mode", "STREAMING")
	service := NewArtifactTemplateService(seedTestConfig())
	service.flinkDeploymentTemplate = upsertFlinkConfigurationEntry(streaming, "jobmanager.scheduler", "AdaptiveBatch")
	job := seedTestJob()
	customCDC := service.patchCDCDeploymentRuntime(service.buildGeneratedFlinkDeploymentWithTemplate(job, streaming))
	if !strings.Contains(customCDC, `jobmanager.scheduler: Default`) || !strings.Contains(customCDC, `execution.runtime-mode: STREAMING`) {
		t.Fatalf("custom streaming template was not preserved:\n%s", customCDC)
	}
	service.flinkDeploymentTemplate = streaming
	job.SyncMode = domain.SyncModeCDC
	rendered := service.patchCDCDeploymentRuntime(service.buildGeneratedDefaultFlinkDeployment(job))
	_, _, config := decodeSeedManifest(t, rendered)
	if got := getScalarValue(config, "jobmanager.scheduler"); got == "AdaptiveBatch" {
		t.Fatalf("CDC form was forced to AdaptiveBatch:\n%s", rendered)
	}
}

func TestFlinkDefaultEntryRendersBatchTuningAndImageJars(t *testing.T) {
	cfg := seedTestConfig()
	cfg.KubernetesFlinkImage = "example/flink-runtime:1.20"
	cfg.FlinkArtifactMode = "image"
	cfg.FlinkJarsPVC = ""
	cfg.FetchDepsImage = ""
	cfg.FlinkRunnerJarURL = "local:///opt/flink/usrlib/flink-sql-runner-example.jar"
	cfg.IcebergRuntimeJarURL = "local:///opt/flink/lib/iceberg-flink-runtime.jar"
	cfg.IcebergAWSBundleJarURL = "local:///opt/flink/lib/iceberg-aws-bundle.jar"
	cfg.MySQLDriverJarURL = "local:///opt/flink/lib/mysql-connector-j.jar"
	cfg.ClickHouseDriverJarURL = "local:///opt/flink/lib/clickhouse-jdbc.jar"
	cfg.ClickHouseFlinkJarURL = "local:///opt/flink/lib/flink-connector-jdbc-clickhouse.jar"
	cfg.HadoopClientAPIJarURL = "local:///opt/flink/lib/hadoop-client-api.jar"
	cfg.HadoopClientRuntimeJarURL = "local:///opt/flink/lib/hadoop-client-runtime.jar"
	cfg.S3PrestoPluginJarURL = "local:///opt/flink/plugins/s3-fs-presto/flink-s3-fs-presto.jar"
	cfg.FlinkParquetJarURL = "local:///opt/flink/lib/flink-parquet.jar"
	cfg.FlinkJDBCConnectorJarURL = "local:///opt/flink/lib/flink-connector-jdbc.jar"
	cfg.HTTPCore5JarURL = "local:///opt/flink/lib/httpcore5.jar"
	cfg.HTTPClient5JarURL = "local:///opt/flink/lib/httpclient5.jar"
	cfg.HTTPCore5H2JarURL = "local:///opt/flink/lib/httpcore5-h2.jar"
	service := NewArtifactTemplateService(cfg)
	job := seedTestJob()
	manifest := service.buildGeneratedDefaultFlinkDeployment(job)
	expected := map[string]string{
		"jobmanager.scheduler":                              "AdaptiveBatch",
		"execution.runtime-mode":                            "BATCH",
		"execution.batch.adaptive.auto-parallelism.enabled": "true",
		"table.exec.iceberg.infer-source-parallelism.max":   "12",
		"kubernetes.taskmanager.cpu.limit-factor":           "20",
		"restart-strategy.fixed-delay.attempts":             "3",
		"classloader.resolve-order":                         "parent-first",
	}
	assertSeedConfiguration(t, manifest, expected)
	assertNoSharedRuntimeArtifacts(t, manifest)
	_, spec, _ := decodeSeedManifest(t, manifest)
	if got := getScalarValue(mappingChild(spec, "job"), "upgradeMode"); got != "stateless" {
		t.Fatalf("batch upgradeMode = %q, want stateless", got)
	}
	jobNode := mappingChild(spec, "jobManager")
	taskNode := mappingChild(spec, "taskManager")
	if got := getScalarValue(mappingChild(jobNode, "resource"), "cpu"); got != "0.25" {
		t.Fatalf("job memory form CPU = %q, want .25", got)
	}
	if got := getScalarValue(mappingChild(taskNode, "resource"), "memory"); got != "3072m" {
		t.Fatalf("task memory form = %q, want 3072m", got)
	}
	if got := getScalarValue(taskNode, "replicas"); got != "2" {
		t.Fatalf("task replicas form = %q, want 2", got)
	}
	for _, required := range []string{
		"local:///opt/flink/usrlib/flink-sql-runner-example.jar",
	} {
		if !strings.Contains(manifest, required) {
			t.Fatalf("image mode lost JAR path %q:\n%s", required, manifest)
		}
	}
	for _, bundled := range []string{"iceberg-flink-runtime.jar", "iceberg-aws-bundle.jar", "iceberg-aws-bundle.jar"} {
		if strings.Contains(manifest, "jarURI: local:///opt/flink/usrlib/"+bundled) {
			t.Fatalf("non-runner JAR was used as job jarURI: %s", bundled)
		}
	}
}

func TestFlinkLakehouseEntryRendersIndependentBatchTuning(t *testing.T) {
	service := NewArtifactTemplateService(seedTestConfig())
	manifest := service.buildGeneratedLakehouseFlinkDeployment(seedTestJob())
	assertSeedConfiguration(t, manifest, map[string]string{
		"jobmanager.scheduler":                            "AdaptiveBatch",
		"execution.runtime-mode":                          "BATCH",
		"execution.batch.job-recovery.enabled":            "true",
		"table.exec.iceberg.infer-source-parallelism.max": "24",
		"kubernetes.taskmanager.cpu.limit-factor":         "80",
		"taskmanager.numberOfTaskSlots":                   "6",
		"restart-strategy.fixed-delay.delay":              "120s",
		"classloader.resolve-order":                       "parent-first",
		"classloader.parent-first-patterns.additional":    "org.apache.pekko.;scala.",
	})
	if strings.Contains(manifest, "%!") {
		t.Fatalf("lakehouse form render contains a format error:\n%s", manifest)
	}
}

func TestFlinkCDCEntryKeepsOriginalTemplate(t *testing.T) {
	service := NewArtifactTemplateService(seedTestConfig())
	job := seedTestJob()
	job.JobType = domain.JobTypeCDCYAML
	job.CDCYAMLConfig = &domain.CDCYAMLJobConfig{CheckpointInterval: "60s"}
	manifest := service.buildGeneratedCDCYAMLFlinkDeployment(job)
	assertSeedConfiguration(t, manifest, map[string]string{
		"execution.runtime-mode":                       "STREAMING",
		"state.checkpoints.dir":                        "s3://flink-state/flink/checkpoints/seed-validation",
		"classloader.resolve-order":                    "parent-first",
		"classloader.parent-first-patterns.additional": "org.apache.pekko.;scala.",
	})
	_, spec, _ := decodeSeedManifest(t, manifest)
	if got := getScalarValue(mappingChild(spec, "job"), "jarURI"); got != "file:///opt/flink/lib/flink-cdc-dist.jar" {
		t.Fatalf("CDC bundled jar URI = %q", got)
	}
}

func TestFlinkNormalEntriesKeepStreamingRuntimeForSharedDefault(t *testing.T) {
	service := NewArtifactTemplateService(seedTestConfig())
	job := seedTestJob()
	job.SyncMode = domain.SyncModeCDC
	job.CDC = domain.CDCConfig{Kafka: &domain.KafkaJobConfig{ConsumerGroup: "seed-kafka"}}
	rendered := service.buildGeneratedFlinkDeployment(job)
	_, _, config := decodeSeedManifest(t, rendered)
	if got := getScalarValue(config, "execution.runtime-mode"); got != "STREAMING" {
		t.Fatalf("Kafka runtime-mode = %q, want STREAMING", got)
	}
	if got := getScalarValue(config, "jobmanager.scheduler"); got != "Default" {
		t.Fatalf("Kafka scheduler = %q, want Default", got)
	}
	if got := getScalarValue(config, "execution.batch.job-recovery.enabled"); got != "" {
		t.Fatalf("Kafka runtime received batch job recovery: %q", got)
	}
}

func TestFlinkDefaultPersistedCustomizationIsNotOverwritten(t *testing.T) {
	service := NewArtifactTemplateService(seedTestConfig())
	template := strings.Replace(defaultFlinkDeploymentTemplate(), `taskmanager.slot.timeout: "5 min"`, `taskmanager.slot.timeout: "9 min"`, 1)
	template = strings.Replace(template, `table.exec.resource.default-parallelism: "1"`, `table.exec.resource.default-parallelism: "7"`, 1)
	service.flinkDeploymentTemplate = template
	rendered := service.buildGeneratedDefaultFlinkDeployment(seedTestJob())
	_, _, config := decodeSeedManifest(t, rendered)
	if got := getScalarValue(config, "taskmanager.slot.timeout"); got != "9 min" {
		t.Fatalf("custom timeout = %q, want 9 min", got)
	}
	if got := getScalarValue(config, "table.exec.resource.default-parallelism"); got != "7" {
		t.Fatalf("custom parallelism = %q, want 7", got)
	}
}

func TestFlinkLakehousePersistedCustomizationIsNotOverwritten(t *testing.T) {
	service := NewArtifactTemplateService(seedTestConfig())
	template := defaultLakehouseFlinkDeploymentTemplate()
	template = strings.Replace(template, `table.exec.iceberg.infer-source-parallelism.max: "24"`, `table.exec.iceberg.infer-source-parallelism.max: "24"`, 1)
	template = strings.Replace(template, `kubernetes.taskmanager.cpu.limit-factor: "80"`, `kubernetes.taskmanager.cpu.limit-factor: "99"`, 1)
	template = strings.Replace(template, `taskmanager.numberOfTaskSlots: "6"`, `taskmanager.numberOfTaskSlots: "4"`, 1)
	template = strings.Replace(template, `table.exec.iceberg.infer-source-parallelism.max: "24"`, `table.exec.iceberg.infer-source-parallelism.max: "18"`, 1)
	service.lakehouseFlinkDeploymentTemplate = template
	rendered := service.buildGeneratedLakehouseFlinkDeployment(seedTestJob())
	_, _, config := decodeSeedManifest(t, rendered)
	for key, want := range map[string]string{
		"table.exec.iceberg.infer-source-parallelism.max": "18",
		"kubernetes.taskmanager.cpu.limit-factor":         "99",
		"taskmanager.numberOfTaskSlots":                   "4",
	} {
		if got := getScalarValue(config, key); got != want {
			t.Fatalf("persisted custom %s = %q, want %q", key, got, want)
		}
	}
}

func TestFlinkBatchCheckpointPathsUseRealNonEmptyStateRoot(t *testing.T) {
	cfg := seedTestConfig()
	cfg.FlinkStateRoot = "s3://production-flink-state/tenant-a"
	service := NewArtifactTemplateService(cfg)
	rendered := service.buildGeneratedDefaultFlinkDeployment(seedTestJob())
	decodeSeedManifest(t, rendered)
	if !strings.Contains(rendered, `execution.checkpointing.dir: s3://production-flink-state/tenant-a/checkpoints/seed-validation`) {
		t.Fatalf("batch checkpoint path was not rendered from the original argument:\n%s", rendered)
	}
	if !strings.Contains(rendered, `execution.checkpointing.savepoint-dir: s3://production-flink-state/tenant-a/savepoints/seed-validation`) {
		t.Fatalf("batch savepoint path was not rendered from the original argument:\n%s", rendered)
	}
	if !strings.Contains(rendered, `storageDir: s3://production-flink-state/tenant-a/ha/seed-validation`) {
		t.Fatalf("HA path was not rendered with the original state root:\n%s", rendered)
	}
	if strings.Contains(rendered, "%!") {
		t.Fatalf("checkpoint paths shifted format arguments:\n%s", rendered)
	}
}

func TestRuntimeTemplateSeedInitializesLakehouseIndependently(t *testing.T) {
	data := &managedPreviewTestMemoryStore{jobs: map[string]domain.SyncJob{}, sources: map[string]domain.SourceInstance{}}
	repo, _ := artifactPreviewTestRepository(t, data)
	service := NewArtifactTemplateService(seedTestConfig())
	if err := service.LoadRuntimeTemplates(repo); err != nil {
		t.Fatalf("LoadRuntimeTemplates() error = %v", err)
	}
	lakehouse, err := repo.GetDefaultRuntimeTemplate(domain.RuntimeTemplateTypeLakehouseFlinkDeployment)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{
		`jobmanager.scheduler: AdaptiveBatch`,
		`table.exec.iceberg.infer-source-parallelism.max: "24"`,
		`kubernetes.taskmanager.cpu.limit-factor: "80"`,
		`taskmanager.numberOfTaskSlots: "6"`,
	} {
		if !strings.Contains(lakehouse.Content, expected) {
			t.Fatalf("new-install lakehouse seed missing %q", expected)
		}
	}
	regular, err := repo.GetDefaultRuntimeTemplate(domain.RuntimeTemplateTypeFlinkDeployment)
	if err != nil || !strings.Contains(regular.Content, `jobmanager.scheduler: AdaptiveBatch`) {
		t.Fatalf("regular seed does not store visible batch tuning: %v", err)
	}
	if strings.Contains(regular.Content, `infer-source-parallelism.max: "24"`) {
		t.Fatalf("regular seed was initialized with lakehouse tuning")
	}
	if len(data.runtimeTemplates) != 3 {
		t.Fatalf("new installation seeded %d templates, want exactly three", len(data.runtimeTemplates))
	}
	for _, templateType := range []domain.RuntimeTemplateType{
		domain.RuntimeTemplateTypeAccelerationFlinkDeployment,
	} {
		if _, err := repo.GetDefaultRuntimeTemplate(templateType); err == nil {
			t.Fatalf("new installation unexpectedly seeded %s", templateType)
		}
	}
}

func artifactPreviewTestRepository(t *testing.T, data *managedPreviewTestMemoryStore) (*store.Repository, *managedPreviewTestMemoryGormStore) {
	t.Helper()
	db, executor := newArtifactPreviewMemoryRepository(t, data)
	return store.NewRepository(db), executor
}

func TestRuntimeTemplateSeedPreservesExistingCustomizations(t *testing.T) {
	data := &managedPreviewTestMemoryStore{
		jobs: map[string]domain.SyncJob{}, sources: map[string]domain.SourceInstance{},
		runtimeTemplates: []domain.RuntimeTemplate{
			{ID: "regular-custom", Type: domain.RuntimeTemplateTypeFlinkDeployment, Content: "# regular custom\n" + defaultFlinkDeploymentTemplate(), Enabled: true, IsDefault: true},
			{ID: "lakehouse-custom", Type: domain.RuntimeTemplateTypeLakehouseFlinkDeployment, Content: "# lakehouse custom\n" + defaultLakehouseFlinkDeploymentTemplate(), Enabled: true, IsDefault: true},
			{ID: "cdc-custom", Type: domain.RuntimeTemplateTypeCDCYAMLFlinkDeployment, Content: "# cdc custom\n" + defaultCDCYAMLFlinkDeploymentYAMLTemplate(), Enabled: true, IsDefault: true},
		},
	}
	repo, _ := artifactPreviewTestRepository(t, data)
	if err := NewArtifactTemplateService(seedTestConfig()).LoadRuntimeTemplates(repo); err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		kind   domain.RuntimeTemplateType
		marker string
	}{
		{domain.RuntimeTemplateTypeFlinkDeployment, "# regular custom"},
		{domain.RuntimeTemplateTypeLakehouseFlinkDeployment, "# lakehouse custom"},
		{domain.RuntimeTemplateTypeCDCYAMLFlinkDeployment, "# cdc custom"},
	} {
		stored, err := repo.GetDefaultRuntimeTemplate(check.kind)
		if err != nil || !strings.Contains(stored.Content, check.marker) {
			t.Fatalf("existing %s customization was overwritten: %v", check.kind, err)
		}
	}
}

func TestFlinkDeploymentReferenceSnapshotDifferences(t *testing.T) {
	path := strings.TrimSpace(os.Getenv("LAKEHOUSE_TEMPLATE_SNAPSHOT"))
	if path == "" {
		t.Skip("LAKEHOUSE_TEMPLATE_SNAPSHOT not set")
	}
	raw, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	var snapshot []struct {
		Type    string `json:"type"`
		Name    string `json:"name"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(raw, &snapshot); err != nil {
		t.Fatal(err)
	}
	byType := make(map[string]string)
	for _, template := range snapshot {
		byType[template.Type] = template.Content
	}
	for _, check := range []struct {
		typeName string
		getter   func() string
	}{
		{"flink_deployment", func() string { return withFlinkBatchTuning(defaultFlinkDeploymentTemplate()) }},
		{"lakehouse_flink_deployment", defaultLakehouseFlinkDeploymentTemplate},
		{"cdc_yaml_flink_deployment", defaultCDCYAMLFlinkDeploymentYAMLTemplate},
	} {
		if _, ok := byType[check.typeName]; !ok {
			t.Fatalf("snapshot missing %s", check.typeName)
		}
		actual := check.getter()
		expected := byType[check.typeName]
		for _, key := range []string{
			"jobmanager.scheduler", "execution.runtime-mode", "taskmanager.numberOfTaskSlots",
			"kubernetes.taskmanager.cpu.limit-factor", "table.exec.iceberg.infer-source-parallelism.max",
			"execution.batch.job-recovery.enabled", "execution.batch.adaptive.auto-parallelism.enabled",
			"restart-strategy.fixed-delay.attempts", "restart-strategy.fixed-delay.delay",
		} {
			want := referenceYAMLConfiguration(t, expected, key)
			got := referenceYAMLConfiguration(t, actual, key)
			if got != want {
				t.Fatalf("%s %s = %q, want %q", check.typeName, key, got, want)
			}
		}
	}
}

func referenceYAMLConfiguration(t *testing.T, content, key string) string {
	t.Helper()
	lines := strings.Split(content, "\n")
	inConfig := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "flinkConfiguration:" {
			inConfig = true
			continue
		}
		if inConfig && len(line)-len(strings.TrimLeft(line, " ")) <= 2 && trimmed != "" {
			break
		}
		if inConfig && strings.HasPrefix(trimmed, key+":") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, key+":"))
		}
	}
	return ""
}

func TestFlinkOverwriteFormChangesKeepSavedBatchTuning(t *testing.T) {
	service := NewArtifactTemplateService(seedTestConfig())
	job := seedTestJob()
	manifest := service.buildGeneratedFlinkDeployment(job)
	manifest = strings.Replace(manifest, `execution.batch.adaptive.auto-parallelism.max-parallelism: "12"`, `execution.batch.adaptive.auto-parallelism.max-parallelism: "18"`, 1)
	updated := job.Resources
	updated.TaskManagerCPU = "750m"
	updated.TaskManagerMemory = "4096m"
	updated.TaskManagerReplicas = 4
	updated.Parallelism = 7
	content := updateFlinkOverrideResources(manifest, job.Resources, updated)
	for _, field := range []struct {
		path []string
		want string
	}{
		{[]string{"spec", "job", "parallelism"}, "7"},
		{[]string{"spec", "taskManager", "replicas"}, "4"},
		{[]string{"spec", "taskManager", "resource", "cpu"}, "0.75"},
		{[]string{"spec", "taskManager", "resource", "memory"}, "4096m"},
		{[]string{"spec", "flinkConfiguration", "taskmanager.memory.process.size"}, "4096m"},
		{[]string{"spec", "flinkConfiguration", "execution.batch.adaptive.auto-parallelism.max-parallelism"}, "18"},
		{[]string{"spec", "flinkConfiguration", "parallelism.default"}, "-1"},
	} {
		assertYAMLScalar(t, content, field.want, field.path...)
	}
}
