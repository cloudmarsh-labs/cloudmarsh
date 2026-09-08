package service

import (
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestBuildMySQLDatabaseScopeCDCYAMLUsesEscapedWildcard(t *testing.T) {
	service := &ArtifactTemplateService{cfg: cdcYAMLTestConfig()}
	job := domain.SyncJob{
		ID:             "job-mysql-database-lakehouse",
		Name:           "sample-database-cdc",
		JobType:        domain.JobTypeCDCYAML,
		SourceDatabase: "sample",
		TargetSourceID: domain.LakehouseSourceID,
		TargetDatabase: "mysql_sync_sample",
		CDC: domain.CDCConfig{
			StartupMode:    domain.CDCStartupModeInitial,
			ServerTimeZone: "Asia/Shanghai",
		},
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			CaptureScope:         domain.CDCYAMLCaptureScopeDatabase,
			ServerID:             "9900-9999",
			SchemaEvolution:      domain.CDCYAMLSchemaEvolutionEvolve,
			IcebergFormatVersion: "2",
		},
		Resources: domain.ResourceSpec{Parallelism: 5},
	}
	source := domain.SourceInstance{
		Type:         domain.SourceTypeMySQL,
		Host:         "mysql.example",
		Port:         3306,
		DatabaseName: "sample",
		Username:     "sync",
		Password:     "secret",
	}

	yaml, err := service.buildCDCYAMLForEndpoints(job, source, domain.SourceInstance{}, nil)
	if err != nil {
		t.Fatalf("buildCDCYAMLForEndpoints() error = %v", err)
	}

	if got := strings.Count(yaml, `sample.\\.*`); got != 3 {
		t.Fatalf("escaped database wildcard appears %d times, want 3:\n%s", got, yaml)
	}
}

func TestNormalizeCDCYAMLSourceTableIDsKeepsSubmittedSelection(t *testing.T) {
	got := normalizeCDCYAMLSourceTableIDs(
		[]string{" tbl-orders ", "tbl-events", "tbl-events"},
		"",
	)

	want := []string{"tbl-orders", "tbl-events"}
	if len(got) != len(want) {
		t.Fatalf("selected table ids length = %d, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("selected table ids = %+v, want %+v", got, want)
		}
	}
}

func TestNormalizeCDCYAMLCDCConfigKeepsServerID(t *testing.T) {
	config := normalizeCDCYAMLCDCConfig(domain.CDCConfig{
		StartupMode: domain.CDCStartupModeInitial,
		ServerID:    " 6200-6299 ",
	})

	if config.ServerID != "6200-6299" {
		t.Fatalf("ServerID = %q, want %q", config.ServerID, "6200-6299")
	}
}
