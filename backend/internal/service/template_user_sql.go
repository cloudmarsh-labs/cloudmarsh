package service

import (
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) buildLakehouseToLakehouseSQL(job domain.SyncJob) string {
	userSQL := strings.TrimSpace(job.SQLOverride)
	if userSQL == "" {
		userSQL = s.buildGeneratedLakehouseToLakehouseUserSQL(job)
	}
	if !shouldInjectManagedBootstrap(userSQL) || isSelfManagedCustomSQL(userSQL, job.SourceCatalog) {
		return userSQL
	}

	sections := []string{
		s.buildManagedCatalogBootstrapSQLForCatalog(job.SourceCatalog),
	}
	if contextSection := buildManagedLakehouseSourceContextSectionIfMissing(userSQL, job.SourceCatalog, job.SourceDatabase); contextSection != "" {
		sections = append(sections, contextSection)
	}
	bootstrapSQL := wrapManagedBootstrapSQL(sections)
	if bootstrapSQL == "" {
		return userSQL
	}
	return bootstrapSQL + "\n\n" + userSQL
}

func (s *ArtifactTemplateService) buildGeneratedLakehouseToLakehouseUserSQL(job domain.SyncJob) string {
	return fmt.Sprintf(`INSERT INTO %s
SELECT *
FROM %s;`,
		quoteLakehousePath(job.TargetCatalog, job.TargetDatabase, job.TargetTable),
		quoteLakehousePath(job.SourceCatalog, job.SourceDatabase, job.SourceTable),
	)
}

func (s *ArtifactTemplateService) buildGeneratedLakehouseToClickHouseUserSQL(job domain.SyncJob) string {
	return fmt.Sprintf(`INSERT INTO default_catalog.default_database.%s
SELECT *
FROM %s;`,
		clickHouseSinkTableName(job),
		quoteLakehousePath(job.SourceCatalog, job.SourceDatabase, job.SourceTable),
	)
}

func (s *ArtifactTemplateService) buildGeneratedUserSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) string {
	modeVerb := "INSERT OVERWRITE"
	cdcOp := "OVERWRITE"
	if job.SyncMode == domain.SyncModeIncremental {
		modeVerb = "INSERT INTO"
		cdcOp = "UPSERT"
	}

	snapshotTableName := sourceSnapshotTableName(job, table)
	incrementalWhere := buildIncrementalWhereClause(job, source, table)
	excelOverwrite := source.Type == domain.SourceTypeExcel && job.SyncMode == domain.SyncModeOverwrite
	tableProperties := []string{
		"  'format-version' = '2'",
		"  'write.target-file-size-bytes' = '268435456'",
		"  'write.distribution-mode' = 'hash'",
	}
	overwritePreparation := ""
	sinkDefs := sinkColumnDefs(table)
	if job.SyncMode == domain.SyncModeIncremental {
		tableProperties = icebergKeyedWriteMode()
		keys := icebergKeyedWritePrimaryKeys(primaryKeyColumns(table))
		sinkDefs = append(sinkDefs, "  PRIMARY KEY ("+quoteColumnList(keys)+") NOT ENFORCED")
	} else if excelOverwrite || job.SyncMode == domain.SyncModeOverwrite {
		// INSERT OVERWRITE cannot target an Iceberg table with upsert enabled.
		// Reset the property as well so a table previously used by an incremental
		// job can be reused for a full overwrite.
		overwritePreparation = "ALTER TABLE " + quoteColumn(job.TargetTable) + " SET ('write.upsert.enabled' = 'false');"
	}

	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
%s,
  data_source STRING,
  ingest_ts TIMESTAMP(3),
  cdc_op STRING,
  cdc_op_ts TIMESTAMP(3),
  window_start TIMESTAMP(3),
  window_end TIMESTAMP(3),
  batch_id STRING,
  dt STRING
) WITH (
%s
);

%s

	%s %s
	WITH snap AS (
	SELECT
	%s,
  CURRENT_TIMESTAMP AS processed_at
FROM default_catalog.default_database.%s
%s
)
SELECT
%s,
  CAST('%s' AS STRING) AS data_source,
  processed_at AS ingest_ts,
  '%s' AS cdc_op,
  CAST(processed_at AS TIMESTAMP(3)) AS cdc_op_ts,
  processed_at - INTERVAL '30' MINUTE AS window_start,
  processed_at AS window_end,
  DATE_FORMAT(processed_at, 'yyyyMMddHHmmss') AS batch_id,
  DATE_FORMAT(processed_at, 'yyyy-MM-dd') AS dt
FROM snap;
`,
		job.TargetTable,
		strings.Join(sinkDefs, ",\n"),
		strings.Join(tableProperties, ",\n"),
		overwritePreparation,
		modeVerb,
		job.TargetTable,
		strings.Join(sourceSelects(table, source), ",\n"),
		snapshotTableName,
		incrementalWhere,
		strings.Join(sinkSelects(table, source), ",\n"),
		sourceDataSourceLabel(source, table),
		cdcOp,
	)
}

func buildIncrementalWhereClause(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) string {
	if job.SyncMode != domain.SyncModeIncremental || !job.Incremental.Enabled || len(job.Incremental.Conditions) == 0 {
		return ""
	}

	columns := make(map[string]domain.SourceColumn, len(table.Columns))
	for _, column := range table.Columns {
		columns[normalizedColumnKey(column.Name)] = column
	}

	lines := make([]string, 0, len(job.Incremental.Conditions))
	for index, condition := range job.Incremental.Conditions {
		column, ok := columns[normalizedColumnKey(condition.Field)]
		if !ok {
			continue
		}
		predicate := buildIncrementalPredicate(column, source)
		if len(lines) == 0 || index == 0 || condition.Logic == "" {
			lines = append(lines, fmt.Sprintf("  %s", predicate))
			continue
		}
		logic := "AND"
		if condition.Logic == domain.IncrementalLogicOr {
			logic = "OR"
		}
		lines = append(lines, fmt.Sprintf("  %s %s", logic, predicate))
	}
	if len(lines) == 0 {
		return ""
	}

	return "WHERE (\n" + strings.Join(lines, "\n") + "\n)"
}

func buildIncrementalPredicate(column domain.SourceColumn, source domain.SourceInstance) string {
	expr := incrementalColumnRef(column, source)
	return fmt.Sprintf("(%s >= TIMESTAMP '${WINDOW_START}' AND %s < TIMESTAMP '${WINDOW_END}')", expr, expr)
}

func incrementalColumnRef(column domain.SourceColumn, source domain.SourceInstance) string {
	if source.Type == domain.SourceTypeClickHouse && isClickHouseDateTimeType(column.DataType) {
		return fmt.Sprintf("TO_TIMESTAMP(FROM_UNIXTIME(CAST(%s / 1000 AS BIGINT)))", quoteColumn(clickHouseProjectedDateTimeColumnName(column.Name)))
	}
	return quoteColumn(column.Name)
}

func quoteLakehousePath(catalog string, database string, table string) string {
	parts := []string{catalog, database, table}
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		quoted = append(quoted, quoteColumn(part))
	}
	return strings.Join(quoted, ".")
}
