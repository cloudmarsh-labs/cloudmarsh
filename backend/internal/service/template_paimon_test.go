package service

import (
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestPaimonAdapterUsesResolvedSourceAndConfiguredRunner(t *testing.T) {
	service := paimonTestTemplateService(config.PaimonToIcebergConfig{
		Warehouse:           "s3://warehouse/paimon",
		TempDatabase:        "lakehouse_sync_temp",
		AdapterRunnerJarURL: "https://example.test/build/lakehouse-paimon-runner.jar",
		AdapterEntryClass:   "com.example.paimon.PaimonRunner",
		SourceJarPath:       "/opt/flink/lib/external/paimon-connector.jar",
		IcebergJarPath:      "/opt/flink/lib/iceberg-runtime.jar",
	})
	job := paimonTestJob()
	source := paimonTestSource()
	table := paimonTestSourceTable()

	preview, err := service.Build(job, source, table)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	for _, expected := range []string{
		"INSERT OVERWRITE `orders_paimon_snapshot`",
		"FROM `paimon`.`sales_actual`.`orders_actual`",
	} {
		if !strings.Contains(preview.SQL, expected) {
			t.Fatalf("Paimon SQL missing %q:\n%s", expected, preview.SQL)
		}
	}
	if strings.Contains(preview.SQL, "FROM `lakehouse`.`sales_actual`.`orders_actual`") {
		t.Fatalf("Paimon SQL must not use the target catalog as the source path:\n%s", preview.SQL)
	}
	if strings.Contains(preview.SQL, "warehouse:") || strings.Contains(preview.SQL, "paimon-to-iceberg:") {
		t.Fatalf("Paimon SQL must not embed adapter configuration:\n%s", preview.SQL)
	}
	adapterConfig := preview.AdditionalFiles["paimon-to-iceberg.yaml"]
	for _, expected := range []string{
		"warehouse: \"s3://warehouse/paimon\"",
		"source-database: \"sales_actual\"",
		"source-table: \"orders_actual\"",
		"target-iceberg-catalog: \"lakehouse\"",
		"target-iceberg-database: \"lakehouse_sync_temp\"",
		"target-iceberg-table: \"orders_paimon_snapshot\"",
		"final-database: \"analytics\"",
		"final-table: \"orders\"",
		"source-jar-path: \"/opt/flink/lib/external/paimon-connector.jar\"",
		"iceberg-jar-path: \"/opt/flink/lib/iceberg-runtime.jar\"",
	} {
		if !strings.Contains(adapterConfig, expected) {
			t.Fatalf("Paimon adapter config missing %q:\n%s", expected, adapterConfig)
		}
	}
	for _, expected := range []string{
		"entryClass: \"com.example.paimon.PaimonRunner\"",
		"jarURI: \"local:///opt/flink/usrlib/lakehouse-paimon-runner.jar\"",
		"https://example.test/build/lakehouse-paimon-runner.jar",
		"mountPath: /etc/lakehouse",
	} {
		if !strings.Contains(preview.FlinkDeploymentYAML, expected) {
			t.Fatalf("Paimon deployment missing %q:\n%s", expected, preview.FlinkDeploymentYAML)
		}
	}
	if strings.Contains(preview.FlinkDeploymentYAML, "org.apache.flink.examples.SqlRunner") {
		t.Fatalf("Paimon deployment must not keep the ordinary SQL Runner class:\n%s", preview.FlinkDeploymentYAML)
	}
	configMap := service.BuildConfigMapYAML(job, preview)
	for _, expected := range []string{
		"  paimon-to-iceberg.yaml: |",
		"  statements.sql: |",
		"    warehouse: \"s3://warehouse/paimon\"",
	} {
		if !strings.Contains(configMap, expected) {
			t.Fatalf("Paimon ConfigMap missing %q:\n%s", expected, configMap)
		}
	}
}

func TestPaimonBuildRejectsMissingAdapterRunner(t *testing.T) {
	service := paimonTestTemplateService(config.PaimonToIcebergConfig{
		Warehouse:      "s3://warehouse/paimon",
		SourceJarPath:  "/opt/flink/lib/external/paimon-connector.jar",
		IcebergJarPath: "/opt/flink/lib/iceberg-runtime.jar",
	})

	preview, err := service.Build(paimonTestJob(), paimonTestSource(), paimonTestSourceTable())
	if err == nil || !strings.Contains(err.Error(), "Paimon 适配器运行器未配置") {
		t.Fatalf("Build() error = %v, want explicit missing adapter runner error", err)
	}
	if preview.SQL != "" || preview.FlinkDeploymentYAML != "" {
		t.Fatalf("Build() returned deployable artifacts for missing adapter runner: %+v", preview)
	}
}

func TestPaimonPlanStillUsesResolvedSourceWithoutAdapterRunner(t *testing.T) {
	service := paimonTestTemplateService(config.PaimonToIcebergConfig{
		Warehouse:      "s3://warehouse/paimon",
		SourceJarPath:  "/opt/flink/lib/external/paimon-connector.jar",
		IcebergJarPath: "/opt/flink/lib/iceberg-runtime.jar",
	})

	plan, err := service.buildPaimonToIcebergPlan(paimonTestJob(), paimonTestSource(), paimonTestSourceTable())
	if err != nil {
		t.Fatalf("buildPaimonToIcebergPlan() error = %v", err)
	}
	if plan.SourceCatalog != "paimon" || plan.SourceDatabase != "sales_actual" || plan.SourceTable != "orders_actual" {
		t.Fatalf("Paimon plan source = %s.%s.%s, want paimon.sales_actual.orders_actual", plan.SourceCatalog, plan.SourceDatabase, plan.SourceTable)
	}
}

func TestPaimonBuildRequiresExplicitSourceJar(t *testing.T) {
	service := paimonTestTemplateService(config.PaimonToIcebergConfig{
		Warehouse:           "s3://warehouse/paimon",
		AdapterRunnerJarURL: "https://example.test/build/lakehouse-paimon-runner.jar",
		AdapterEntryClass:   "com.example.paimon.PaimonRunner",
		IcebergJarPath:      "/opt/flink/lib/iceberg-runtime.jar",
	})

	_, err := service.Build(paimonTestJob(), paimonTestSource(), paimonTestSourceTable())
	if err == nil || !strings.Contains(err.Error(), "Paimon 源连接器 Jar 未配置") {
		t.Fatalf("Build() error = %v, want explicit missing Paimon source jar error", err)
	}
}

func TestPaimonImageModeUsesConfiguredLocalRunner(t *testing.T) {
	service := paimonTestTemplateService(config.PaimonToIcebergConfig{
		Warehouse:           "s3://warehouse/paimon",
		AdapterRunnerJarURL: "local:///opt/flink/lib/paimon-adapter-built.jar",
		AdapterEntryClass:   "com.example.paimon.ImageRunner",
		SourceJarPath:       "/opt/flink/lib/paimon-connector.jar",
		IcebergJarPath:      "/opt/flink/lib/iceberg-runtime.jar",
	})
	service.cfg.FlinkArtifactMode = "image"

	preview, err := service.Build(paimonTestJob(), paimonTestSource(), paimonTestSourceTable())
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	for _, expected := range []string{
		"entryClass: \"com.example.paimon.ImageRunner\"",
		"jarURI: \"local:///opt/flink/lib/paimon-adapter-built.jar\"",
	} {
		if !strings.Contains(preview.FlinkDeploymentYAML, expected) {
			t.Fatalf("Paimon image-mode deployment missing %q:\n%s", expected, preview.FlinkDeploymentYAML)
		}
	}
	if strings.Contains(preview.FlinkDeploymentYAML, "fetch-deps") || strings.Contains(preview.FlinkDeploymentYAML, "shared-jars") {
		t.Fatalf("Paimon image-mode deployment must not contain legacy dependency PVC blocks:\n%s", preview.FlinkDeploymentYAML)
	}
}

func TestPaimonBuildPreviewPassesResolvedSourceTable(t *testing.T) {
	service := &JobService{templates: paimonTestTemplateService(config.PaimonToIcebergConfig{
		Warehouse:           "s3://warehouse/paimon",
		AdapterRunnerJarURL: "https://example.test/build/lakehouse-paimon-runner.jar",
		AdapterEntryClass:   "com.example.paimon.PaimonRunner",
		SourceJarPath:       "/opt/flink/lib/external/paimon-connector.jar",
		IcebergJarPath:      "/opt/flink/lib/iceberg-runtime.jar",
	})}
	job := paimonTestJob()
	source := paimonTestSource()
	table := paimonTestSourceTable()
	auth := AuthContext{CurrentTenantID: "tenant-paimon-preview"}
	called := false
	loader := func(gotAuth AuthContext, sourceID string, tableID string) (domain.SourceInstance, domain.SourceTable, error) {
		called = true
		if gotAuth.CurrentTenantID != auth.CurrentTenantID || sourceID != job.SourceID || tableID != job.SourceTableID {
			t.Fatalf("loader args = tenant %q source %q table %q", gotAuth.CurrentTenantID, sourceID, tableID)
		}
		return source, table, nil
	}

	preview, err := service.buildPreviewWithSourceTableLoader(auth, job, loader)
	if err != nil {
		t.Fatalf("buildPreviewWithSourceTableLoader() error = %v", err)
	}
	if !called {
		t.Fatal("Paimon preview did not resolve the source instance/table through the template loader")
	}
	if !strings.Contains(preview.SQL, "FROM `paimon`.`sales_actual`.`orders_actual`") {
		t.Fatalf("Paimon preview did not use the resolved source table:\n%s", preview.SQL)
	}
}

func paimonTestTemplateService(adapter config.PaimonToIcebergConfig) *ArtifactTemplateService {
	return &ArtifactTemplateService{cfg: config.Config{
		KubernetesNamespace:  "lakehouse",
		KubernetesFlinkImage: "flink:1.20.3-test",
		FlinkRunnerJarURL:    "https://example.test/flink-sql-runner.jar",
		FlinkArtifactMode:    "pvc",
		AmoroRestURI:         "http://amoro.example.test",
		AmoroWarehouse:       "catalog",
		AmoroUsername:        "admin",
		AmoroPassword:        "secret",
		S3Endpoint:           "http://minio.example.test",
		S3PathStyleAccess:    "true",
		S3AccessKey:          "access",
		S3SecretKey:          "secret",
		PaimonToIceberg:      adapter,
	}}
}

func paimonTestJob() domain.SyncJob {
	return domain.SyncJob{
		ID:             "job-paimon",
		RuntimeName:    "sync-paimon",
		JobType:        domain.JobTypeSQLSync,
		SyncMode:       domain.SyncModeOverwrite,
		SourceID:       "src-paimon",
		SourceTableID:  "tbl-paimon-orders",
		SourceCatalog:  "lakehouse",
		SourceDatabase: "persisted_source_database",
		SourceTable:    "persisted_source_table",
		TargetCatalog:  "lakehouse",
		TargetDatabase: "analytics",
		TargetTable:    "orders",
	}
}

func paimonTestSource() domain.SourceInstance {
	return domain.SourceInstance{
		ID:           "src-paimon",
		Name:         "paimon-production",
		Type:         domain.SourceTypePaimon,
		DatabaseName: "configured_default_database",
	}
}

func paimonTestSourceTable() domain.SourceTable {
	return domain.SourceTable{
		ID:           "tbl-paimon-orders",
		SourceID:     "src-paimon",
		DatabaseName: "sales_actual",
		TableName:    "orders_actual",
		Columns: []domain.SourceColumn{
			{Name: "id", DataType: "BIGINT"},
			{Name: "amount", DataType: "DECIMAL(18,2)"},
		},
	}
}
