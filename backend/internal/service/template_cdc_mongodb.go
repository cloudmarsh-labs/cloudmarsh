package service

import (
	"errors"
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) buildMongoDBCDCSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	if source.Type != domain.SourceTypeMongoDB {
		return "", errors.New("MongoDB CDC SQL 仅支持 MongoDB 数据源")
	}
	primaryKeys := primaryKeyColumns(table)
	if len(primaryKeys) == 0 {
		return "", fmt.Errorf("CDC 任务需要源表 %s 存在主键", table.TableName)
	}

	sourceTableName := cdcSourceTableName(job, table)
	sections := []string{
		s.buildManagedCatalogBootstrapSQL(job),
		s.buildManagedMongoDBCDCSourceBootstrapSQL(job, source, table, sourceTableName),
		s.buildManagedContextBootstrapSQL(job),
	}

	userSQL := s.buildGeneratedMongoDBCDCUserSQL(job, source, table, sourceTableName, primaryKeys)
	userSQL = s.injectManagedMetadataSQL(job, table, userSQL)
	return wrapManagedBootstrapSQL(sections) + "\n\n" + userSQL, nil
}

func (s *ArtifactTemplateService) buildManagedMongoDBCDCSourceBootstrapSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, cdcTableName string) string {
	return fmt.Sprintf(`DROP TABLE IF EXISTS default_catalog.default_database.%s;
CREATE TABLE default_catalog.default_database.%s (
%s
) WITH (
%s
);`,
		cdcTableName,
		cdcTableName,
		strings.Join(cdcSourceColumnDefs(table, source), ",\n"),
		strings.Join(mongoDBCDCConnectorOptions(job, source, table), ",\n"),
	)
}

func (s *ArtifactTemplateService) buildGeneratedMongoDBCDCUserSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, cdcTableName string, primaryKeys []string) string {
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
%s
) PARTITIONED BY (`+"`dt`"+`) WITH (
  'format-version' = '2',
  'write.target-file-size-bytes' = '268435456',
  'write.distribution-mode' = 'hash',
  'write.upsert.enabled' = 'true'
);

INSERT INTO %s
WITH cdc_rows AS (
  SELECT
%s,
    CURRENT_TIMESTAMP AS processed_at
  FROM default_catalog.default_database.%s
)
SELECT
%s,
  CAST('%s.%s.%s' AS STRING) AS data_source,
  processed_at AS ingest_ts,
  'CDC' AS cdc_op,
  CAST(processed_at AS TIMESTAMP(3)) AS cdc_op_ts,
  CAST(NULL AS TIMESTAMP(3)) AS window_start,
  CAST(NULL AS TIMESTAMP(3)) AS window_end,
  DATE_FORMAT(processed_at, 'yyyyMMddHHmmss') AS batch_id,
  DATE_FORMAT(processed_at, 'yyyy-MM-dd') AS dt
FROM cdc_rows;`,
		quoteColumn(job.TargetTable),
		strings.Join(cdcSinkColumnDefs(table, primaryKeys), ",\n"),
		quoteColumn(job.TargetTable),
		strings.Join(sourceSelects(table, source), ",\n"),
		cdcTableName,
		strings.Join(sinkSelects(table, source), ",\n"),
		source.Type,
		source.DatabaseName,
		table.TableName,
	)
}

func mongoDBCDCConnectorOptions(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) []string {
	config := normalizeCDCConfig(job.CDC)
	options := []string{
		"  'connector' = 'mongodb-cdc'",
		fmt.Sprintf("  'hosts' = '%s'", escapeSQLString(source.Host)),
		fmt.Sprintf("  'database' = '%s'", escapeSQLString(source.DatabaseName)),
		fmt.Sprintf("  'collection' = '%s'", escapeSQLString(table.TableName)),
		fmt.Sprintf("  'scan.startup.mode' = '%s'", escapeSQLString(string(config.StartupMode))),
	}
	if strings.EqualFold(strings.TrimSpace(source.Protocol), "mongodb+srv") {
		options = append(options, "  'scheme' = 'mongodb+srv'")
	}
	if strings.TrimSpace(source.Username) != "" {
		options = append(options, fmt.Sprintf("  'username' = '%s'", escapeSQLString(source.Username)))
	}
	if source.Password != "" {
		options = append(options, fmt.Sprintf("  'password' = '%s'", escapeSQLString(source.Password)))
	}
	if strings.TrimSpace(source.ConnectionOptions) != "" {
		options = append(options, fmt.Sprintf("  'connection.options' = '%s'", escapeSQLString(source.ConnectionOptions)))
	}
	if config.StartupMode == domain.CDCStartupModeTimestamp {
		options = append(options, fmt.Sprintf("  'scan.startup.timestamp-millis' = '%s'", escapeSQLString(config.StartupTimestampMillis)))
	}
	return options
}
