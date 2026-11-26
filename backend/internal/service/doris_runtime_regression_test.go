package service

import (
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestDefaultDorisFENodesKeepsExplicitStreamLoadPort(t *testing.T) {
	tests := []struct {
		source domain.SourceInstance
		want   string
	}{
		{source: domain.SourceInstance{Host: "doris-fe", Port: 9030, StreamLoadHTTPPort: 8040}, want: "doris-fe:8040"},
		{source: domain.SourceInstance{Host: "doris-fe", Port: 9030}, want: "doris-fe:8030"},
		{source: domain.SourceInstance{Host: "doris-fe", Port: 8040}, want: "doris-fe:8040"},
	}
	for _, test := range tests {
		if got := defaultDorisFENodes(test.source); got != test.want {
			t.Errorf("defaultDorisFENodes(%+v) = %q, want %q", test.source, got, test.want)
		}
	}
}

func TestDorisBuildUsesManagedRuntimeForAllJobEntryPoints(t *testing.T) {
	service := NewArtifactTemplateService(config.Config{KubernetesNamespace: "lakehouse"})
	job := domain.SyncJob{
		ID:             "job-doris-credential-runtime",
		RuntimeName:    "orders-doris-credential-runtime",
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
		DorisSink: domain.DorisSinkConfig{
			FENodes:          "doris-fe:8030",
			Username:         "lakehouse",
			Password:         "must-stay-in-secret",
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
	for _, expected := range []string{
		"execution.runtime-mode: BATCH",
		"WINDOW_RUN_TS=\"$(date +%s)\"",
		"WINDOW_START_TS=\"$((WINDOW_END_TS - (24 + 1) * 3600))\"",
		"- name: DORIS_PASSWORD",
		"DORIS_LABEL_PREFIX",
	} {
		if !strings.Contains(preview.FlinkDeploymentYAML, expected) {
			t.Fatalf("Doris FlinkDeployment missing %q:\n%s", expected, preview.FlinkDeploymentYAML)
		}
	}
	if strings.Contains(preview.FlinkDeploymentYAML, job.DorisSink.Password) {
		t.Fatalf("Doris password leaked into FlinkDeployment:\n%s", preview.FlinkDeploymentYAML)
	}
}

func TestPaimonBuildRequiresConfiguredAdapterRunner(t *testing.T) {
	service := paimonTestTemplateService(config.PaimonToIcebergConfig{
		Warehouse:      "s3://warehouse/paimon",
		SourceJarPath:  "/opt/flink/lib/external/paimon-connector.jar",
		IcebergJarPath: "/opt/flink/lib/iceberg-runtime.jar",
	})
	if _, err := service.Build(paimonTestJob(), paimonTestSource(), paimonTestSourceTable()); err == nil || !strings.Contains(err.Error(), "Paimon 适配器运行器未配置") {
		t.Fatalf("Build() error = %v, want missing runner error", err)
	}
}
