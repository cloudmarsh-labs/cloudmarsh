package service

import (
	"strings"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func TestCloneJobCreateInputResetsRuntimeStateAndCDCServerID(t *testing.T) {
	source := domain.SyncJob{
		ID:             "job-source",
		JobType:        domain.JobTypeSQLSync,
		Name:           "ods_orders_cdc",
		SourceID:       "src-mysql",
		SourceTableID:  "tbl-orders",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "ods",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeCDC,
		SQLMode:        domain.SQLModeCustom,
		Schedule:       domain.ScheduleSpec{Enabled: true, Cron: "*/30 * * * *"},
		Resources:      domain.ResourceSpec{TaskManagerReplicas: 2, Parallelism: 4},
		Incremental:    domain.IncrementalConfig{Enabled: true, Conditions: []domain.IncrementalCondition{{Field: "updated_at"}}},
		CDC: domain.CDCConfig{
			Enabled:        true,
			StartupMode:    domain.CDCStartupModeLatestOffset,
			ServerID:       "15400-15499",
			ServerTimeZone: "Asia/Shanghai",
		},
		SQLOverride: "SELECT * FROM source_table",
		Status:      domain.JobStatusPublished,
	}

	input := cloneJobCreateInput(source, "ods_orders_cdc_copy", CloneJobInput{CopySQLOverride: true})

	if input.Name != "ods_orders_cdc_copy" {
		t.Fatalf("clone name = %q, want copy name", input.Name)
	}
	if input.Schedule.Enabled || input.Schedule.Cron != "" {
		t.Fatalf("clone schedule = %+v, want disabled", input.Schedule)
	}
	if input.CDC.ServerID != "" {
		t.Fatalf("clone CDC server-id = %q, want empty for reallocation", input.CDC.ServerID)
	}
	if !input.allocateCDCServerID {
		t.Fatal("ordinary CDC clone should request allocated server-id")
	}
	if input.SQLMode != domain.SQLModeCustom || input.SQLOverride == "" {
		t.Fatalf("clone SQL override was not copied: mode=%q sql=%q", input.SQLMode, input.SQLOverride)
	}
	if input.Resources.Parallelism != 4 || input.Resources.TaskManagerReplicas != 2 {
		t.Fatalf("resources = %+v, want copied resource config", input.Resources)
	}
}

func TestCloneJobCreateInputDeepCopiesCDCYAMLConfig(t *testing.T) {
	createdAt := time.Now().Add(-time.Hour)
	source := domain.SyncJob{
		ID:             "job-cdc-yaml",
		JobType:        domain.JobTypeCDCYAML,
		SourceID:       "src-mysql",
		SourceTableID:  "tbl-collector",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "mysql_sync",
		TargetTable:    "collector",
		SyncMode:       domain.SyncModeCDC,
		CDC: domain.CDCConfig{
			Enabled:        true,
			StartupMode:    domain.CDCStartupModeInitial,
			ServerID:       "5400-5499",
			ServerTimeZone: "Asia/Shanghai",
		},
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			ID:                          "cdcyaml-old",
			JobID:                       "job-cdc-yaml",
			TenantID:                    domain.PlatformTenantID,
			ResourceScope:               domain.ResourceScopePlatformInternal,
			SourceTableIDs:              []string{"tbl-collector"},
			RouteMode:                   domain.CDCYAMLRouteSameName,
			SchemaEvolution:             domain.CDCYAMLSchemaEvolutionEvolve,
			ServerID:                    "5400-5499",
			TransformPrimaryKeysEnabled: true,
			TransformPrimaryKeys:        []string{"server", "timestmp", "dt"},
			CreatedAt:                   createdAt,
			UpdatedAt:                   createdAt,
		},
		SQLOverride: "source:\n  type: mysql",
	}
	source.CDC.TableTransforms = []domain.CDCYAMLTableTransform{{
		SourceTableID: "tbl-collector",
		PrimaryKeys:   []string{"server", "timestmp"},
		PartitionKeys: []string{"dt"},
		Filter:        "server IS NOT NULL",
	}}

	input := cloneJobCreateInput(source, "collector_copy", CloneJobInput{CopySQLOverride: true})

	if input.allocateCDCServerID {
		t.Fatal("CDC YAML clone should use CreateCDCYAMLJob allocation, not ordinary CDC allocation")
	}
	if input.CDC.ServerID != "" {
		t.Fatalf("clone CDC server-id = %q, want empty", input.CDC.ServerID)
	}
	if input.CDCYAML.ID != "" || input.CDCYAML.JobID != "" || input.CDCYAML.ServerID != "" {
		t.Fatalf("clone CDC YAML identity fields were not reset: %+v", input.CDCYAML)
	}
	if input.CDCYAML.CreatedAt.IsZero() == false || input.CDCYAML.UpdatedAt.IsZero() == false {
		t.Fatalf("clone CDC YAML timestamps should be zero before create: created=%v updated=%v", input.CDCYAML.CreatedAt, input.CDCYAML.UpdatedAt)
	}
	if len(input.CDCYAML.SourceTableIDs) != 1 || input.CDCYAML.SourceTableIDs[0] != "tbl-collector" {
		t.Fatalf("source table ids = %+v, want copied", input.CDCYAML.SourceTableIDs)
	}
	if len(input.CDCYAML.TableTransforms) != 1 || len(input.CDC.TableTransforms) != 1 {
		t.Fatalf("table transforms were not copied: cdcYaml=%+v cdc=%+v", input.CDCYAML.TableTransforms, input.CDC.TableTransforms)
	}
	input.CDCYAML.TableTransforms[0].PrimaryKeys[0] = "changed"
	if source.CDC.TableTransforms[0].PrimaryKeys[0] != "server" {
		t.Fatalf("clone mutated source table transforms: %+v", source.CDC.TableTransforms)
	}
	if input.SQLMode != domain.SQLModeCustom || input.SQLOverride != source.SQLOverride {
		t.Fatalf("pipeline override not preserved: mode=%q sql=%q", input.SQLMode, input.SQLOverride)
	}
}

func TestTruncateRunesKeepsMultibyteNamesValid(t *testing.T) {
	got := truncateRunes("任务任务_copy", 4)
	if got != "任务任务" {
		t.Fatalf("truncateRunes() = %q, want four runes", got)
	}
}

func TestRewriteClonedSnapshotTableReferenceUsesCloneJobID(t *testing.T) {
	source := domain.SyncJob{
		ID:          "job-1787913597416124383",
		SourceTable: "alembic_version",
	}
	clone := domain.SyncJob{
		ID:          "job-1787920000000000000",
		SourceTable: "alembic_version",
	}
	sql := `INSERT INTO target_table
SELECT *
FROM default_catalog.default_database.job_1787913597416124383_alembic_version_snapshot
WHERE note = 'job-1787913597416124383';`

	got := rewriteClonedSnapshotTableReference(source, clone, sql)
	if !strings.Contains(got, "FROM default_catalog.default_database.job_1787920000000000000_alembic_version_snapshot") {
		t.Fatalf("clone SQL did not use cloned snapshot table:\n%s", got)
	}
	if strings.Contains(got, "default_catalog.default_database.job_1787913597416124383_alembic_version_snapshot") {
		t.Fatalf("clone SQL still references source snapshot table:\n%s", got)
	}
	if !strings.Contains(got, "WHERE note = 'job-1787913597416124383'") {
		t.Fatalf("clone SQL changed unrelated source job id text:\n%s", got)
	}
}
