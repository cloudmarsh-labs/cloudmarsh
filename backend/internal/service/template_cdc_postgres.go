package service

import (
	"errors"
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) buildPostgreSQLCDCSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	if source.Type != domain.SourceTypePostgreSQL {
		return "", errors.New("PostgreSQL CDC SQL 仅支持 PostgreSQL 数据源")
	}
	primaryKeys := primaryKeyColumns(table)
	if len(primaryKeys) == 0 {
		return "", fmt.Errorf("PostgreSQL CDC 需要源表 %s 存在主键，用于 Iceberg v2 upsert", table.TableName)
	}
	if strings.TrimSpace(job.TargetTable) == "" {
		return "", errors.New("PostgreSQL CDC 必须填写目标表")
	}
	if strings.Contains(job.TargetTable, ".") {
		return "", errors.New("PostgreSQL CDC 目标表只能填写单表名，不能包含库名或完整路径")
	}
	if strings.TrimSpace(job.CDC.SlotName) == "" {
		return "", errors.New("PostgreSQL CDC 缺少稳定的 slotName，请保存任务后重试")
	}
	parallelism := job.Resources.Parallelism
	if parallelism < 1 {
		parallelism = 1
	}
	if tooLongName, ok := postgreSQLCDCSlotNameTooLong(job.CDC.SlotName, parallelism); ok {
		return "", fmt.Errorf("PostgreSQL CDC 的 slotName %q 加上增量快照后缀后超过 63 字符上限（%q），请缩短 slotName 或降低并行度", job.CDC.SlotName, tooLongName)
	}
	if strings.TrimSpace(job.CDC.PublicationName) == "" {
		return "", errors.New("PostgreSQL CDC 缺少 publicationName；平台不会自动创建或修改 publication")
	}

	schemaName, tableName := splitPostgreSQLTableName(table.TableName)
	sourceTableName := cdcSourceTableName(job, table)
	sourceSQL := fmt.Sprintf(`DROP TABLE IF EXISTS default_catalog.default_database.%s;
CREATE TABLE default_catalog.default_database.%s (
%s,
  PRIMARY KEY (%s) NOT ENFORCED
) WITH (
%s
);`,
		sourceTableName,
		sourceTableName,
		strings.Join(postgreSQLCDCSourceColumnDefs(table, source), ",\n"),
		quoteColumnList(primaryKeys),
		strings.Join(postgreSQLCDCConnectorOptions(job, source, schemaName, tableName), ",\n"),
	)

	sinkSQL := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
%s,
  PRIMARY KEY (%s) NOT ENFORCED
) WITH (
  'format-version' = '2',
  'write.upsert.enabled' = 'true',
  'write.distribution-mode' = 'hash',
  'write.target-file-size-bytes' = '268435456'
);

INSERT INTO %s
SELECT
%s
FROM default_catalog.default_database.%s;`,
		quoteColumn(job.TargetTable),
		strings.Join(postgreSQLCDCSinkColumnDefs(table), ",\n"),
		quoteColumnList(primaryKeys),
		quoteColumn(job.TargetTable),
		strings.Join(postgreSQLCDCSinkSelects(table), ",\n"),
		sourceTableName,
	)

	sections := []string{
		s.buildManagedCatalogBootstrapSQL(job),
		sourceSQL,
		s.buildManagedContextBootstrapSQL(job),
	}
	return wrapManagedBootstrapSQL(sections) + "\n\n" + sinkSQL, nil
}

func postgreSQLCDCSourceColumnDefs(table domain.SourceTable, source domain.SourceInstance) []string {
	primaryKeys := primaryKeySet(primaryKeyColumns(table))
	defs := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		def := fmt.Sprintf("  %s %s", quoteColumn(column.Name), mapPostgreSQLSourceType(column.DataType))
		if primaryKeys[normalizedColumnKey(column.Name)] {
			def += " NOT NULL"
		}
		defs = append(defs, def)
	}
	return defs
}

func postgreSQLCDCSinkColumnDefs(table domain.SourceTable) []string {
	primaryKeys := primaryKeySet(primaryKeyColumns(table))
	defs := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		def := fmt.Sprintf("  %s %s", quoteColumn(column.Name), mapPostgreSQLSinkType(column.DataType))
		if primaryKeys[normalizedColumnKey(column.Name)] {
			def += " NOT NULL"
		}
		defs = append(defs, def)
	}
	return defs
}

func postgreSQLCDCSinkSelects(table domain.SourceTable) []string {
	defs := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		defs = append(defs, fmt.Sprintf("  %s", quoteColumn(column.Name)))
	}
	return defs
}

func postgreSQLCDCConnectorOptions(job domain.SyncJob, source domain.SourceInstance, schemaName, tableName string) []string {
	port := source.Port
	if port <= 0 {
		port = 5432
	}
	databaseName := valueOrDefault(strings.TrimSpace(job.SourceDatabase), source.DatabaseName)
	return []string{
		"  'connector' = 'postgres-cdc'",
		fmt.Sprintf("  'hostname' = '%s'", escapeSQLString(source.Host)),
		fmt.Sprintf("  'port' = '%d'", port),
		fmt.Sprintf("  'username' = '%s'", escapeSQLString(source.Username)),
		fmt.Sprintf("  'password' = '%s'", escapeSQLString(source.Password)),
		fmt.Sprintf("  'database-name' = '%s'", escapeSQLString(databaseName)),
		fmt.Sprintf("  'schema-name' = '%s'", escapeSQLString(schemaName)),
		fmt.Sprintf("  'table-name' = '%s'", escapeSQLString(tableName)),
		fmt.Sprintf("  'slot.name' = '%s'", escapeSQLString(job.CDC.SlotName)),
		"  'decoding.plugin.name' = 'pgoutput'",
		"  'scan.startup.mode' = 'initial'",
		"  'scan.incremental.snapshot.enabled' = 'true'",
		"  'debezium.heartbeat.interval.ms' = '30000'",
		"  'changelog-mode' = 'upsert'",
		fmt.Sprintf("  'debezium.publication.name' = '%s'", escapeSQLString(job.CDC.PublicationName)),
		"  'debezium.publication.autocreate.mode' = 'disabled'",
		"  'debezium.slot.drop.on.stop' = 'false'",
	}
}

func (s *ArtifactTemplateService) buildManagedPostgreSQLCDCSourceBootstrapSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, cdcTableName string) string {
	primaryKeys := primaryKeyColumns(table)
	schemaName, tableName := splitPostgreSQLTableName(table.TableName)
	return fmt.Sprintf(`DROP TABLE IF EXISTS default_catalog.default_database.%s;
CREATE TABLE default_catalog.default_database.%s (
%s,
  PRIMARY KEY (%s) NOT ENFORCED
) WITH (
%s
);`,
		cdcTableName,
		cdcTableName,
		strings.Join(postgreSQLCDCSourceColumnDefs(table, source), ",\n"),
		quoteColumnList(primaryKeys),
		strings.Join(postgreSQLCDCConnectorOptions(job, source, schemaName, tableName), ",\n"),
	)
}
