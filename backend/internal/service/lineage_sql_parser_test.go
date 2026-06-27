package service

import (
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestParseLineageSQLJoinSources(t *testing.T) {
	relations := parseLineageSQL(`
INSERT INTO lakehouse.ads.ads_user_order_summary
SELECT u.user_id, count(o.order_id)
FROM lakehouse.dwd.dwd_users u
JOIN lakehouse.dwd.dwd_orders o ON u.user_id = o.user_id
JOIN lakehouse.dim.dim_region r ON u.region_id = r.region_id;
`)
	if len(relations) != 1 {
		t.Fatalf("expected 1 relation, got %d", len(relations))
	}
	if got := relations[0].Target.Raw; got != "lakehouse.ads.ads_user_order_summary" {
		t.Fatalf("unexpected target: %s", got)
	}
	assertLineageSQLTables(t, relations[0].Sources, []string{
		"lakehouse.dwd.dwd_users",
		"lakehouse.dwd.dwd_orders",
		"lakehouse.dim.dim_region",
	})
}

func TestParseLineageSQLExpandsCTE(t *testing.T) {
	relations := parseLineageSQL(`
INSERT INTO lakehouse.ads.ads_order_metric
WITH snap AS (
  SELECT *
  FROM lakehouse.dwd.dwd_orders o
  JOIN lakehouse.dim.dim_region r ON o.region_id = r.region_id
)
SELECT * FROM snap;
`)
	if len(relations) != 1 {
		t.Fatalf("expected 1 relation, got %d", len(relations))
	}
	assertLineageSQLTables(t, relations[0].Sources, []string{
		"lakehouse.dwd.dwd_orders",
		"lakehouse.dim.dim_region",
	})
}

func TestParseLineageSQLExpandsCTEBeforeInsert(t *testing.T) {
	relations := parseLineageSQL(`
WITH snap AS (
  SELECT * FROM lakehouse.dwd.dwd_orders
)
INSERT INTO lakehouse.ads.ads_order_metric
SELECT * FROM snap;
`)
	if len(relations) != 1 {
		t.Fatalf("expected 1 relation, got %d", len(relations))
	}
	assertLineageSQLTables(t, relations[0].Sources, []string{
		"lakehouse.dwd.dwd_orders",
	})
}

func TestParseLineageSQLExpandsTemporaryView(t *testing.T) {
	relations := parseLineageSQL(`
CREATE TEMPORARY VIEW recent_orders AS
SELECT * FROM lakehouse.dwd.dwd_orders;

INSERT INTO lakehouse.ads.ads_recent_order_metric
SELECT *
FROM recent_orders ro
JOIN lakehouse.dim.dim_region r ON ro.region_id = r.region_id;
`)
	if len(relations) != 1 {
		t.Fatalf("expected 1 relation, got %d", len(relations))
	}
	assertLineageSQLTables(t, relations[0].Sources, []string{
		"lakehouse.dwd.dwd_orders",
		"lakehouse.dim.dim_region",
	})
}

func TestLineageRelationsFromSQLMapsSnapshotToExternalSource(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-users",
		TenantID:       domain.PlatformTenantID,
		SourceID:       "src-mysql",
		SourceTableID:  "tbl-users",
		SourceDatabase: "app",
		SourceTable:    "users",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "ods",
		TargetTable:    "ods_users_mf",
	}
	table := domain.SourceTable{
		ID:           "tbl-users",
		SourceID:     "src-mysql",
		DatabaseName: "app",
		TableName:    "users",
	}
	tableIndex := lineageTableIndex{
		byID: map[string]domain.SourceTable{
			lineageTableIDKey(table.SourceID, table.ID): table,
		},
		byName: map[string]domain.SourceTable{},
	}
	sql := `INSERT INTO lakehouse.ods.ods_users_mf
SELECT *
FROM default_catalog.default_database.` + sourceSnapshotTableName(job, table) + `;`

	relations := lineageRelationsFromSQL(job, sql, tableIndex)
	if len(relations) != 1 {
		t.Fatalf("expected 1 resolved relation, got %d", len(relations))
	}
	if relations[0].Source.Table != "users" {
		t.Fatalf("expected external source table users, got %s", relations[0].Source.Table)
	}
	if relations[0].Target.Table != "ods_users_mf" {
		t.Fatalf("expected target ods_users_mf, got %s", relations[0].Target.Table)
	}
}

func TestLineageRelationsFromSQLIgnoresAliasFieldPaths(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-ads",
		TenantID:       domain.PlatformTenantID,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "dwd",
		SourceTable:    "dwd_users",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "ads",
		TargetTable:    "ads_users",
	}
	sql := `
INSERT INTO lakehouse.ads.ads_users
SELECT u.user_id, f.value
FROM lakehouse.dwd.dwd_users u
JOIN u.user_id f ON u.user_id = f.value;
`

	relations := lineageRelationsFromSQL(job, sql, lineageTableIndex{})
	if len(relations) != 1 {
		t.Fatalf("expected 1 resolved relation, got %d: %#v", len(relations), relations)
	}
	if relations[0].Source.FullName != "lakehouse.dwd.dwd_users" {
		t.Fatalf("expected only dwd_users source, got %s", relations[0].Source.FullName)
	}
	if relations[0].Target.FullName != "lakehouse.ads.ads_users" {
		t.Fatalf("unexpected target: %s", relations[0].Target.FullName)
	}
}

func TestLineageRelationsFromSQLKeepsQualifiedPhysicalTableOverTempView(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-agg-wide",
		TenantID:       domain.PlatformTenantID,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "agg",
		SourceTable:    "aggcollector",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "ads",
		TargetTable:    "ads_traffic_data_95_mf",
	}
	sql := `
CREATE TEMPORARY VIEW aggcollector AS
SELECT * FROM default_catalog.default_database.runtime_input;

INSERT INTO lakehouse.ads.ads_traffic_data_95_mf
SELECT *
FROM lakehouse.agg.aggcollector;
`

	relations := lineageRelationsFromSQL(job, sql, lineageTableIndex{})
	if len(relations) != 1 {
		t.Fatalf("expected 1 resolved relation, got %d: %#v", len(relations), relations)
	}
	if relations[0].Source.FullName != "lakehouse.agg.aggcollector" {
		t.Fatalf("expected physical agg table source, got %s", relations[0].Source.FullName)
	}
	if relations[0].Target.FullName != "lakehouse.ads.ads_traffic_data_95_mf" {
		t.Fatalf("unexpected target: %s", relations[0].Target.FullName)
	}
}

func TestLineageRelationsFromSQLExpandsSingleTemporaryObjectBeforeKnownTable(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-agg-wide",
		TenantID:       domain.PlatformTenantID,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "agg",
		SourceTable:    "aggcollector",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "ads",
		TargetTable:    "ads_traffic_data_95_mf",
	}
	sql := `
CREATE TEMPORARY VIEW aggcollector AS
SELECT * FROM lakehouse.ods.ods_aggcollector_raw;

INSERT INTO lakehouse.ads.ads_traffic_data_95_mf
SELECT *
FROM aggcollector;
`

	relations := lineageRelationsFromSQL(job, sql, lineageTableIndex{})
	if len(relations) != 1 {
		t.Fatalf("expected 1 resolved relation, got %d: %#v", len(relations), relations)
	}
	if relations[0].Source.FullName != "lakehouse.ods.ods_aggcollector_raw" {
		t.Fatalf("expected temp view source expansion, got %s", relations[0].Source.FullName)
	}
}

func TestLineageRelationsFromSQLExpandsAggNamedCTE(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-night-high",
		TenantID:       domain.PlatformTenantID,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "business_data_agg",
		SourceTable:    "dwd_traffic_data_business_kw1_mf",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "business_data_ads",
		TargetTable:    "ads_traffic_data_ninght_high_mf",
	}
	sql := `
CREATE TABLE IF NOT EXISTS ads_traffic_data_ninght_high_mf (
  ftimestmp_month STRING,
  dt TIMESTAMP(3)
);

INSERT OVERWRITE ads_traffic_data_ninght_high_mf
WITH agg_5min AS (
    SELECT ftimestmp_month, timestmp, SUM(COALESCE(netsentspeed, 0.0)) AS netsentspeed
    FROM lakehouse.business_data_agg.dwd_traffic_data_business_kw1_mf
    GROUP BY ftimestmp_month, timestmp
)
SELECT ftimestmp_month, CAST(DATE_FORMAT(CURRENT_TIMESTAMP, 'yyyy-MM-01') AS TIMESTAMP(6)) AS dt
FROM (
    SELECT *, row_number() over (partition by ftimestmp_month order by netsentspeed desc) as rn
    FROM agg_5min
) t1
WHERE rn = 15;
`

	relations := lineageRelationsFromSQL(job, sql, lineageTableIndex{})
	if len(relations) != 1 {
		t.Fatalf("expected 1 resolved relation, got %d: %#v", len(relations), relations)
	}
	if relations[0].Source.FullName != "lakehouse.business_data_agg.dwd_traffic_data_business_kw1_mf" {
		t.Fatalf("expected physical source table, got %s", relations[0].Source.FullName)
	}
	if relations[0].Target.FullName != "lakehouse.business_data_ads.ads_traffic_data_ninght_high_mf" {
		t.Fatalf("unexpected target: %s", relations[0].Target.FullName)
	}
}

func TestLineageRelationsFromSQLDoesNotResolvePrefixLikeUnknownSingleName(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-prefix",
		TenantID:       domain.PlatformTenantID,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "dwd",
		SourceTable:    "dwd_users",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "ads",
		TargetTable:    "ads_users",
	}
	sql := `
INSERT INTO lakehouse.ads.ads_users
SELECT *
FROM agg_5min;
`

	relations := lineageRelationsFromSQL(job, sql, lineageTableIndex{})
	if len(relations) != 0 {
		t.Fatalf("expected prefix-like unknown name to be ignored, got %#v", relations)
	}
}

func TestLineageRelationsFromSQLFallsBackExternalTargetFromLocalSink(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-export",
		TenantID:       domain.PlatformTenantID,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "business_data_ads",
		SourceTable:    "ads_user_wide",
		TargetSourceID: "src-clickhouse",
		TargetDatabase: "lakehouse_sync",
		TargetTable:    "ads_user_wide",
	}
	sql := `
INSERT INTO default_catalog.default_database.ck_job_1780000000000000000_ads_user_wide_sink
SELECT *
FROM lakehouse.business_data_ads.ads_user_wide;
`

	relations := lineageRelationsFromSQL(job, sql, lineageTableIndex{})
	if len(relations) != 1 {
		t.Fatalf("expected 1 resolved relation, got %d: %#v", len(relations), relations)
	}
	if relations[0].Source.FullName != "lakehouse.business_data_ads.ads_user_wide" {
		t.Fatalf("expected SQL lakehouse source, got %s", relations[0].Source.FullName)
	}
	if relations[0].Target.Kind != "external" {
		t.Fatalf("expected external target fallback, got %s", relations[0].Target.Kind)
	}
	if relations[0].Target.FullName != "src-clickhouse.lakehouse_sync.ads_user_wide" {
		t.Fatalf("unexpected target fallback: %s", relations[0].Target.FullName)
	}
	if got := lineageEdgeType(relations[0].Source, relations[0].Target); got != "export" {
		t.Fatalf("expected export edge, got %s", got)
	}
}

func TestLineageRelationsFromSQLTreatsExternalJobTargetAsExternal(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-export-qualified",
		TenantID:       domain.PlatformTenantID,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "business_data_ads",
		SourceTable:    "ads_user_wide",
		TargetSourceID: "src-clickhouse",
		TargetDatabase: "lakehouse_sync",
		TargetTable:    "ads_user_wide",
	}
	tableIndex := lineageTableIndex{
		lakehouseByPath: map[string]struct{}{
			lineageKnownLakehouseTableKey("lakehouse", "business_data_ads", "ads_user_wide"): {},
			lineageKnownLakehouseTableKey("", "business_data_ads", "ads_user_wide"):          {},
		},
		lakehouseByTable: map[string]lineageKnownLakehouseTable{
			"ads_user_wide": {
				Catalog:  "lakehouse",
				Database: "business_data_ads",
				Table:    "ads_user_wide",
				Count:    1,
			},
		},
	}
	sql := `
INSERT INTO clickhouse_catalog.lakehouse_sync.ads_user_wide
SELECT *
FROM lakehouse.business_data_ads.ads_user_wide;
`

	relations := lineageRelationsFromSQL(job, sql, tableIndex)
	if len(relations) != 1 {
		t.Fatalf("expected 1 resolved relation, got %d: %#v", len(relations), relations)
	}
	if relations[0].Target.Kind != "external" {
		t.Fatalf("expected external target, got %s", relations[0].Target.Kind)
	}
	if relations[0].Target.FullName != "src-clickhouse.lakehouse_sync.ads_user_wide" {
		t.Fatalf("unexpected target: %s", relations[0].Target.FullName)
	}
	if got := lineageEdgeType(relations[0].Source, relations[0].Target); got != "export" {
		t.Fatalf("expected export edge, got %s", got)
	}
}

func TestLineageRelationsFromSQLDoesNotTreatMismatchedExternalTargetAsLakehouse(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-export-mismatch",
		TenantID:       domain.PlatformTenantID,
		SourceID:       domain.LakehouseSourceID,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "business_data_ads",
		SourceTable:    "ads_user_wide",
		TargetSourceID: "src-clickhouse",
		TargetDatabase: "lakehouse_sync",
		TargetTable:    "ads_user_wide",
	}
	sql := `
INSERT INTO clickhouse_catalog.other_db.ads_user_wide
SELECT *
FROM lakehouse.business_data_ads.ads_user_wide;
`

	if relations := lineageRelationsFromSQL(job, sql, lineageTableIndex{}); len(relations) != 0 {
		t.Fatalf("expected mismatched external target to stay unresolved, got %#v", relations)
	}

	relations := lineageRelationsForJob(job, sql, lineageTableIndex{})
	if len(relations) != 1 {
		t.Fatalf("expected configured fallback relation, got %d: %#v", len(relations), relations)
	}
	if relations[0].Target.Kind != "external" {
		t.Fatalf("expected configured external fallback target, got %s", relations[0].Target.Kind)
	}
}

func TestLineageRelationsForJobFallsBackToConfiguredTables(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-config-fallback",
		TenantID:       domain.PlatformTenantID,
		SourceID:       "src-mysql",
		SourceDatabase: "app",
		SourceTable:    "users",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "ods",
		TargetTable:    "ods_users",
	}

	relations := lineageRelationsForJob(job, "SELECT 1", lineageTableIndex{})
	if len(relations) != 1 {
		t.Fatalf("expected 1 fallback relation, got %d: %#v", len(relations), relations)
	}
	if relations[0].Source.FullName != "src-mysql.app.users" {
		t.Fatalf("unexpected fallback source: %s", relations[0].Source.FullName)
	}
	if relations[0].Target.FullName != "lakehouse.ods.ods_users" {
		t.Fatalf("unexpected fallback target: %s", relations[0].Target.FullName)
	}
	if got := lineageEdgeType(relations[0].Source, relations[0].Target); got != "ingest" {
		t.Fatalf("expected ingest edge, got %s", got)
	}
}

func TestLineageRelationsForCDCYAMLUsesConfiguredTables(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-cdc-yaml",
		TenantID:       domain.PlatformTenantID,
		JobType:        domain.JobTypeCDCYAML,
		SourceID:       "src-mysql",
		SourceDatabase: "sample",
		SourceTable:    "collector",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "mysql_sync_sample",
		TargetTable:    "collector",
	}
	pipelineYAML := `
route:
  - source-table: "sample.other"
    sink-table: "mysql_sync_sample.other"
`

	relations := lineageRelationsForJob(job, pipelineYAML, lineageTableIndex{})
	if len(relations) != 1 {
		t.Fatalf("expected 1 CDC YAML relation, got %d: %#v", len(relations), relations)
	}
	if relations[0].Source.FullName != "src-mysql.sample.collector" {
		t.Fatalf("expected configured CDC YAML source, got %s", relations[0].Source.FullName)
	}
	if relations[0].Target.FullName != "lakehouse.mysql_sync_sample.collector" {
		t.Fatalf("expected configured CDC YAML target, got %s", relations[0].Target.FullName)
	}
	if got := lineageEdgeType(relations[0].Source, relations[0].Target); got != "ingest" {
		t.Fatalf("expected ingest edge, got %s", got)
	}
}

func TestLineageRelationsForCDCYAMLSingleTableDoesNotRegressWithSourceTableIDs(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-cdc-yaml-single",
		TenantID:       domain.PlatformTenantID,
		JobType:        domain.JobTypeCDCYAML,
		SourceID:       "src-mysql",
		SourceDatabase: "sample",
		SourceTable:    "collector",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "mysql_sync_sample",
		TargetTable:    "collector",
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			RouteMode:      domain.CDCYAMLRouteSameName,
			SourceTableIDs: []string{"tbl-collector"},
		},
	}
	pipelineYAML := `
route:
  - source-table: "sample.other"
    sink-table: "mysql_sync_sample.other"
`

	relations := lineageRelationsForJob(job, pipelineYAML, lineageTableIndex{})
	if len(relations) != 1 {
		t.Fatalf("expected 1 CDC YAML relation, got %d: %#v", len(relations), relations)
	}
	if relations[0].Source.FullName != "src-mysql.sample.collector" {
		t.Fatalf("expected configured CDC YAML source, got %s", relations[0].Source.FullName)
	}
	if relations[0].Target.FullName != "lakehouse.mysql_sync_sample.collector" {
		t.Fatalf("expected configured CDC YAML target, got %s", relations[0].Target.FullName)
	}
}

func TestLineageRelationsForCDCYAMLUsesDatabasePrefixRouteMode(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-cdc-yaml-prefix",
		TenantID:       domain.PlatformTenantID,
		JobType:        domain.JobTypeCDCYAML,
		SourceID:       "src-mysql",
		SourceDatabase: "sample",
		SourceTable:    "collector",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "mysql_sync_sample",
		TargetTable:    "collector",
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			RouteMode: domain.CDCYAMLRouteDatabasePrefix,
		},
	}

	relations := lineageRelationsForJob(job, "", lineageTableIndex{})
	if len(relations) != 1 {
		t.Fatalf("expected 1 CDC YAML relation, got %d: %#v", len(relations), relations)
	}
	if relations[0].Target.FullName != "lakehouse.mysql_sync_sample.sample_collector" {
		t.Fatalf("expected database-prefixed target, got %s", relations[0].Target.FullName)
	}
}

func TestLineageRelationsForCDCYAMLParsesRouteWhenConfiguredTablesAreMissing(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-cdc-yaml-route",
		TenantID:       domain.PlatformTenantID,
		JobType:        domain.JobTypeCDCYAML,
		SourceID:       "src-mysql",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
	}
	pipelineYAML := `
source:
  type: mysql
route:
  - source-table: "sample.collector"
    sink-table: "mysql_sync_sample.collector"
  - source-table: "sample.servers"
    sink-table: "mysql_sync_sample.servers"
pipeline:
  name: "ods-cdc"
`

	relations := lineageRelationsForJob(job, pipelineYAML, lineageTableIndex{})
	if len(relations) != 2 {
		t.Fatalf("expected 2 CDC YAML route relations, got %d: %#v", len(relations), relations)
	}
	if relations[0].Source.FullName != "src-mysql.sample.collector" ||
		relations[0].Target.FullName != "lakehouse.mysql_sync_sample.collector" {
		t.Fatalf("unexpected first route relation: %#v", relations[0])
	}
	if relations[1].Source.FullName != "src-mysql.sample.servers" ||
		relations[1].Target.FullName != "lakehouse.mysql_sync_sample.servers" {
		t.Fatalf("unexpected second route relation: %#v", relations[1])
	}
}

func TestLineageRelationsForCDCYAMLExpandsSameNamePatternRoute(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-cdc-yaml-multi",
		TenantID:       domain.PlatformTenantID,
		JobType:        domain.JobTypeCDCYAML,
		SourceID:       "src-mysql",
		SourceDatabase: "sample",
		SourceTable:    "collector",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "mysql_sync_sample",
		TargetTable:    "collector",
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			RouteMode:      domain.CDCYAMLRouteSameName,
			SourceTableIDs: []string{"tbl-collector", "tbl-servers"},
		},
	}
	pipelineYAML := `
route:
  - source-table: "sample.(collector|servers)"
    sink-table: "mysql_sync_sample.<>"
    replace-symbol: "<>"
`

	relations := lineageRelationsForJob(job, pipelineYAML, lineageTableIndex{})
	if len(relations) != 2 {
		t.Fatalf("expected 2 CDC YAML relations, got %d: %#v", len(relations), relations)
	}
	if relations[0].Source.FullName != "src-mysql.sample.collector" ||
		relations[0].Target.FullName != "lakehouse.mysql_sync_sample.collector" {
		t.Fatalf("unexpected first expanded relation: %#v", relations[0])
	}
	if relations[1].Source.FullName != "src-mysql.sample.servers" ||
		relations[1].Target.FullName != "lakehouse.mysql_sync_sample.servers" {
		t.Fatalf("unexpected second expanded relation: %#v", relations[1])
	}
}

func TestLineageBuildNeedsRefreshWhenParserVersionChanges(t *testing.T) {
	job := domain.SyncJob{ID: "job-lineage-version"}
	build := domain.LineageJobBuildRecord{
		JobID:         job.ID,
		ParserVersion: lineageParserVersion - 1,
	}

	if !lineageBuildNeedsRefresh(job, build, true) {
		t.Fatal("expected old parser version build to refresh")
	}
	build.ParserVersion = lineageParserVersion
	if lineageBuildNeedsRefresh(job, build, true) {
		t.Fatal("expected current parser version build to stay valid")
	}
}

func TestLineageBuildNeedsRefreshOnlyBumpsCDCYAMLParserVersion(t *testing.T) {
	sqlJob := domain.SyncJob{ID: "job-sql", JobType: domain.JobTypeSQLSync}
	cdcYAMLJob := domain.SyncJob{ID: "job-cdc-yaml", JobType: domain.JobTypeCDCYAML}
	build := domain.LineageJobBuildRecord{ParserVersion: lineageParserVersion}

	if lineageBuildNeedsRefresh(sqlJob, build, true) {
		t.Fatal("expected SQL build with default parser version to stay valid")
	}
	if !lineageBuildNeedsRefresh(cdcYAMLJob, build, true) {
		t.Fatal("expected CDC YAML build with old parser version to refresh")
	}

	build.ParserVersion = lineageCDCYAMLParserVersion
	if lineageBuildNeedsRefresh(cdcYAMLJob, build, true) {
		t.Fatal("expected CDC YAML build with CDC parser version to stay valid")
	}
}

func TestLineageEdgeTypeClassifiesStages(t *testing.T) {
	external := tableRef("source", "src-clickhouse", "app", "users", "src-clickhouse", domain.PlatformTenantID, "external")
	lakehouse := tableRef("lakehouse", "lakehouse", "ods", "ods_users", domain.LakehouseSourceID, domain.PlatformTenantID, "lakehouse")
	wide := tableRef("lakehouse", "lakehouse", "ads", "ads_users", domain.LakehouseSourceID, domain.PlatformTenantID, "lakehouse")

	if got := lineageEdgeType(external, lakehouse); got != "ingest" {
		t.Fatalf("expected ingest, got %s", got)
	}
	if got := lineageEdgeType(lakehouse, wide); got != "model" {
		t.Fatalf("expected model, got %s", got)
	}
	if got := lineageEdgeType(wide, external); got != "export" {
		t.Fatalf("expected export, got %s", got)
	}
}

func TestParseLineageSQLQuotedKeywordColumnsAreNotSources(t *testing.T) {
	relations := parseLineageSQL(`
INSERT INTO lakehouse.ads.ads_keyword_fields
SELECT u.` + "`from`" + `, u.` + "`join`" + `
FROM lakehouse.dwd.dwd_users u
WHERE u.` + "`from`" + ` IS NOT NULL;
`)
	if len(relations) != 1 {
		t.Fatalf("expected 1 relation, got %d", len(relations))
	}
	assertLineageSQLTables(t, relations[0].Sources, []string{
		"lakehouse.dwd.dwd_users",
	})
}

func assertLineageSQLTables(t *testing.T, tables []lineageSQLTableName, expected []string) {
	t.Helper()
	if len(tables) != len(expected) {
		t.Fatalf("expected %d tables, got %d: %#v", len(expected), len(tables), tables)
	}
	for index, table := range tables {
		if table.Raw != expected[index] {
			t.Fatalf("table %d: expected %s, got %s", index, expected[index], table.Raw)
		}
	}
}
