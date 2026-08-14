package service

import (
	"errors"
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

const managedAccelerationIncrementalMarker = "-- managed acceleration mode: incremental"

func (s *ArtifactTemplateService) buildAccelerationSQL(job domain.SyncJob, target domain.SourceInstance, sourceTable domain.SourceTable) (string, error) {
	if err := validateJobSourceCompatibility(target); err != nil {
		return "", err
	}
	if len(sourceTable.Columns) == 0 {
		return "", errors.New("湖仓源表没有可同步的字段")
	}
	if _, err := accelerationCursorColumns(job, sourceTable.Columns); err != nil {
		return "", err
	}

	userSQL := strings.TrimSpace(job.SQLOverride)
	if job.SyncMode == domain.SyncModeIncremental {
		userSQL = ""
	}
	if shouldApplyJobAccelerationRunnerOverride(userSQL) {
		userSQL = ""
	}
	if userSQL == "" {
		var err error
		userSQL, err = buildGeneratedAccelerationInsertSQL(job, sourceTable.Columns)
		if err != nil {
			return "", err
		}
	}
	if !shouldInjectManagedBootstrap(userSQL) || isSelfManagedCustomSQL(userSQL, job.SourceCatalog) {
		return userSQL, nil
	}

	sinkTableName := clickHouseSinkTableName(job)
	if sinkDef, ok := extractClickHouseSinkDefinition(userSQL); ok {
		sinkTableName = sinkDef.TableName
		userSQL = strings.TrimSpace(sinkDef.UserSQL)
	} else if insertSinkName := extractClickHouseInsertTarget(userSQL); insertSinkName != "" {
		sinkTableName = insertSinkName
	}

	sinkBootstrap, err := buildAccelerationSinkBootstrapSQL(job, target, sourceTable.Columns, sinkTableName)
	if err != nil {
		return "", err
	}
	sections := []string{
		s.buildManagedCatalogBootstrapSQLForCatalog(job.SourceCatalog),
		sinkBootstrap,
	}
	if contextSection := buildManagedLakehouseSourceContextSectionIfMissing(userSQL, job.SourceCatalog, job.SourceDatabase); contextSection != "" {
		sections = append(sections, contextSection)
	}
	bootstrapSQL := wrapManagedBootstrapSQL(sections)
	if bootstrapSQL == "" {
		return userSQL, nil
	}
	return bootstrapSQL + "\n\n" + userSQL, nil
}

func buildGeneratedAccelerationInsertSQL(job domain.SyncJob, columns []domain.SourceColumn) (string, error) {
	projections := make([]string, 0, len(columns))
	for _, column := range columns {
		flinkType, _, err := accelerationColumnTypes(column.DataType)
		if err != nil {
			return "", fmt.Errorf("字段 %q: %w", column.Name, err)
		}
		projections = append(projections, fmt.Sprintf("  CAST(%s AS %s) AS %s", quoteColumn(column.Name), flinkType, quoteColumn(column.Name)))
	}
	where, err := buildAccelerationIncrementalWhere(job, columns)
	if err != nil {
		return "", err
	}
	if where != "" {
		where = "\n" + where
	}
	sql := fmt.Sprintf(`INSERT INTO default_catalog.default_database.%s
SELECT
%s
FROM %s%s;`,
		clickHouseSinkTableName(job),
		strings.Join(projections, ",\n"),
		quoteLakehousePath(job.SourceCatalog, job.SourceDatabase, job.SourceTable),
		where,
	)
	if job.SyncMode == domain.SyncModeIncremental {
		sql = managedAccelerationIncrementalMarker + "\n" + sql
	}
	return sql, nil
}

func buildAccelerationSinkBootstrapSQL(job domain.SyncJob, target domain.SourceInstance, columns []domain.SourceColumn, sinkTableName string) (string, error) {
	columnDefs := make([]string, 0, len(columns))
	for _, column := range columns {
		flinkType, _, err := accelerationColumnTypes(column.DataType)
		if err != nil {
			return "", fmt.Errorf("字段 %q: %w", column.Name, err)
		}
		columnDefs = append(columnDefs, fmt.Sprintf("  %s %s", quoteColumn(column.Name), flinkType))
	}
	return fmt.Sprintf(`DROP TABLE IF EXISTS default_catalog.default_database.%s;
CREATE TABLE default_catalog.default_database.%s (
%s
) WITH (
%s
);`,
		sinkTableName,
		sinkTableName,
		strings.Join(columnDefs, ",\n"),
		strings.Join(clickHouseSinkConnectorOptions(target, job), ",\n"),
	), nil
}
