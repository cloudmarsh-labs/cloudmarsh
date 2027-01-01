package service

import (
	"errors"
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func isCDCJob(job domain.SyncJob) bool {
	return job.SyncMode == domain.SyncModeCDC
}

func (s *ArtifactTemplateService) buildCDCSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	switch source.Type {
	case domain.SourceTypeMySQL:
		return s.buildMySQLCDCSQL(job, source, table)
	case domain.SourceTypePostgreSQL:
		return s.buildPostgreSQLCDCSQL(job, source, table)
	case domain.SourceTypeMongoDB:
		return s.buildMongoDBCDCSQL(job, source, table)
	case domain.SourceTypeKafka:
		return s.buildKafkaSQL(job, source, table)
	default:
		return "", errors.New("CDC SQL 仅支持 PostgreSQL、MySQL、MongoDB 或 Kafka 数据源")
	}
}

func (s *ArtifactTemplateService) buildCustomCDCSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, userSQL string) (string, error) {
	userSQL = strings.TrimSpace(stripManagedMetadataSQL(userSQL))
	if userSQL == "" {
		return s.buildCDCSQL(job, source, table)
	}
	userSQL = s.injectManagedMetadataSQL(job, table, userSQL)

	bootstrapSQL, err := s.buildCDCManagedBootstrapSQL(job, source, table)
	if err != nil {
		return "", err
	}
	return bootstrapSQL + "\n\n" + userSQL, nil
}

func (s *ArtifactTemplateService) buildCDCManagedBootstrapSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	if source.Type == domain.SourceTypeKafka {
		config := kafkaConfigFromJob(job)
		config, table, err := normalizeKafkaJobConfig(config, source, table)
		if err != nil {
			return "", err
		}
		kafkaSourceSQL, err := buildManagedKafkaSourceBootstrapSQL(job, source, table, kafkaSourceTableName(job, table), config)
		if err != nil {
			return "", err
		}
		return wrapManagedBootstrapSQL([]string{
			s.buildManagedCatalogBootstrapSQL(job),
			kafkaSourceSQL,
			s.buildManagedContextBootstrapSQL(job),
		}), nil
	}
	primaryKeys := primaryKeyColumns(table)
	if len(primaryKeys) == 0 {
		return "", fmt.Errorf("CDC 任务需要源表 %s 存在主键", table.TableName)
	}

	sourceTableName := cdcSourceTableName(job, table)
	sections := []string{
		s.buildManagedCatalogBootstrapSQL(job),
		s.buildManagedContextBootstrapSQL(job),
	}
	switch source.Type {
	case domain.SourceTypeMySQL:
		mysqlSourceSQL, err := s.buildManagedCDCSourceBootstrapSQL(job, source, table, sourceTableName)
		if err != nil {
			return "", err
		}
		sections = []string{
			s.buildManagedCatalogBootstrapSQL(job),
			mysqlSourceSQL,
			s.buildManagedContextBootstrapSQL(job),
		}
	case domain.SourceTypeMongoDB:
		sections = []string{
			s.buildManagedCatalogBootstrapSQL(job),
			s.buildManagedMongoDBCDCSourceBootstrapSQL(job, source, table, sourceTableName),
			s.buildManagedContextBootstrapSQL(job),
		}
	case domain.SourceTypePostgreSQL:
		sections = []string{
			s.buildManagedCatalogBootstrapSQL(job),
			s.buildManagedPostgreSQLCDCSourceBootstrapSQL(job, source, table, sourceTableName),
			s.buildManagedContextBootstrapSQL(job),
		}
	default:
		return "", errors.New("CDC SQL 仅支持 PostgreSQL、MySQL、MongoDB 或 Kafka 数据源")
	}
	return wrapManagedBootstrapSQL(sections), nil
}

func (s *ArtifactTemplateService) buildMySQLCDCSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	if source.Type != domain.SourceTypeMySQL {
		return "", errors.New("CDC SQL 仅支持 MySQL 数据源")
	}
	primaryKeys := primaryKeyColumns(table)
	if len(primaryKeys) == 0 {
		return "", fmt.Errorf("CDC 任务需要源表 %s 存在主键", table.TableName)
	}

	sourceTableName := cdcSourceTableName(job, table)
	mysqlSourceSQL, err := s.buildManagedCDCSourceBootstrapSQL(job, source, table, sourceTableName)
	if err != nil {
		return "", err
	}
	sections := []string{
		s.buildManagedCatalogBootstrapSQL(job),
		mysqlSourceSQL,
		s.buildManagedContextBootstrapSQL(job),
	}

	userSQL := s.buildGeneratedMySQLCDCUserSQL(job, source, table, sourceTableName, primaryKeys)
	userSQL = s.injectManagedMetadataSQL(job, table, userSQL)
	return wrapManagedBootstrapSQL(sections) + "\n\n" + userSQL, nil
}

func (s *ArtifactTemplateService) buildManagedCDCSourceBootstrapSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, cdcTableName string) (string, error) {
	connectorOptions, err := mysqlCDCConnectorOptions(job, source, table)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`DROP TABLE IF EXISTS default_catalog.default_database.%s;
CREATE TABLE default_catalog.default_database.%s (
%s
) WITH (
%s
);`,
		cdcTableName,
		cdcTableName,
		strings.Join(cdcSourceColumnDefs(table, source), ",\n"),
		strings.Join(connectorOptions, ",\n"),
	), nil
}

func (s *ArtifactTemplateService) buildGeneratedMySQLCDCUserSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, cdcTableName string, primaryKeys []string) string {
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
  CAST('%s' AS STRING) AS data_source,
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
		sourceDataSourceLabel(source, table),
	)
}

func cdcSourceColumnDefs(table domain.SourceTable, source domain.SourceInstance) []string {
	primaryKeys := primaryKeySet(primaryKeyColumns(table))
	defs := make([]string, 0, len(table.Columns)+1)
	for _, column := range table.Columns {
		def := fmt.Sprintf("  %s %s", quoteColumn(column.Name), mapSourceType(source.Type, column.DataType))
		if primaryKeys[normalizedColumnKey(column.Name)] {
			def += " NOT NULL"
		}
		defs = append(defs, def)
	}
	if len(primaryKeys) > 0 {
		defs = append(defs, fmt.Sprintf("  PRIMARY KEY (%s) NOT ENFORCED", quoteColumnList(primaryKeyColumns(table))))
	}
	return defs
}

func cdcSinkColumnDefs(table domain.SourceTable, primaryKeys []string) []string {
	defs := append([]string{}, sinkColumnDefs(table)...)
	defs = append(defs,
		"  data_source STRING",
		"  ingest_ts TIMESTAMP(3)",
		"  cdc_op STRING",
		"  cdc_op_ts TIMESTAMP(3)",
		"  window_start TIMESTAMP(3)",
		"  window_end TIMESTAMP(3)",
		"  batch_id STRING",
		"  dt STRING",
		fmt.Sprintf("  PRIMARY KEY (%s) NOT ENFORCED", quoteColumnList(cdcSinkPrimaryKeyColumns(primaryKeys))),
	)
	return defs
}

func cdcSinkPrimaryKeyColumns(primaryKeys []string) []string {
	keys := append([]string{}, primaryKeys...)
	for _, key := range keys {
		if strings.EqualFold(strings.TrimSpace(key), "dt") {
			return keys
		}
	}
	return append(keys, "dt")
}

func mysqlCDCConnectorOptions(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) ([]string, error) {
	config := normalizeCDCConfig(job.CDC)
	mysqlOptions, err := effectiveMySQLConnectionOptions(source.ConnectionOptions, config.MySQLConnectionOptions)
	if err != nil {
		return nil, err
	}
	_, _, debeziumSSLMode := mysqlOptions.cdcSSLProperties()
	options := []string{
		"  'connector' = 'mysql-cdc'",
		fmt.Sprintf("  'hostname' = '%s'", escapeSQLString(source.Host)),
		fmt.Sprintf("  'port' = '%d'", source.Port),
		fmt.Sprintf("  'username' = '%s'", escapeSQLString(source.Username)),
		fmt.Sprintf("  'password' = '%s'", escapeSQLString(source.Password)),
		fmt.Sprintf("  'database-name' = '%s'", escapeSQLString(effectiveSourceDatabase(source, table))),
		fmt.Sprintf("  'table-name' = '%s'", escapeSQLString(table.TableName)),
		fmt.Sprintf("  'server-time-zone' = '%s'", escapeSQLString(config.ServerTimeZone)),
	}
	for _, property := range mysqlOptions.cdcJDBCProperties() {
		options = append(options, fmt.Sprintf("  'jdbc.properties.%s' = '%s'", property[0], escapeSQLString(property[1])))
	}
	options = append(options,
		fmt.Sprintf("  'debezium.database.ssl.mode' = '%s'", escapeSQLString(debeziumSSLMode)),
		fmt.Sprintf("  'scan.startup.mode' = '%s'", escapeSQLString(string(config.StartupMode))),
	)
	if config.ServerID != "" {
		options = append(options, fmt.Sprintf("  'server-id' = '%s'", escapeSQLString(config.ServerID)))
	}
	switch config.StartupMode {
	case domain.CDCStartupModeTimestamp:
		options = append(options, fmt.Sprintf("  'scan.startup.timestamp-millis' = '%s'", escapeSQLString(config.StartupTimestampMillis)))
	case domain.CDCStartupModeSpecificOffset:
		options = append(options,
			fmt.Sprintf("  'scan.startup.specific-offset.file' = '%s'", escapeSQLString(config.StartupOffsetFile)),
			fmt.Sprintf("  'scan.startup.specific-offset.pos' = '%s'", escapeSQLString(config.StartupOffsetPos)),
		)
	}
	return options, nil
}

func primaryKeyColumns(table domain.SourceTable) []string {
	keys := make([]string, 0)
	if strings.TrimSpace(table.PrimaryKey) != "" {
		for _, part := range strings.Split(table.PrimaryKey, ",") {
			key := strings.TrimSpace(part)
			if key != "" {
				keys = append(keys, key)
			}
		}
	}
	if len(keys) > 0 {
		return keys
	}
	for _, column := range table.Columns {
		if column.IsPrimaryKey {
			keys = append(keys, column.Name)
		}
	}
	return keys
}

func primaryKeySet(columns []string) map[string]bool {
	set := make(map[string]bool, len(columns))
	for _, column := range columns {
		set[normalizedColumnKey(column)] = true
	}
	return set
}

func quoteColumnList(columns []string) string {
	quoted := make([]string, 0, len(columns))
	for _, column := range columns {
		quoted = append(quoted, quoteColumn(column))
	}
	return strings.Join(quoted, ", ")
}

func cdcSourceTableName(job domain.SyncJob, table domain.SourceTable) string {
	return sqlIdentifier(fmt.Sprintf("%s_%s_cdc", job.ID, table.TableName))
}
