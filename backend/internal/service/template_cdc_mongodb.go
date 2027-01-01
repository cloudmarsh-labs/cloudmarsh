package service

import (
	"errors"
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) buildMongoDBCDCSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	return s.buildMongoDBCDCSQLForTables(job, source, []domain.SourceTable{table})
}

// buildMongoDBCDCSQLForTables generates one SQL job for one or more MongoDB
// collections in the same source database. Every collection gets its own
// source table, sink table and column-comment metadata; all INSERTs are
// combined into a single EXECUTE STATEMENT SET when there is more than one
// collection. Single-collection output keeps the historical plain INSERT.
func (s *ArtifactTemplateService) buildMongoDBCDCSQLForTables(job domain.SyncJob, source domain.SourceInstance, tables []domain.SourceTable) (string, error) {
	if source.Type != domain.SourceTypeMongoDB {
		return "", errors.New("MongoDB CDC SQL 仅支持 MongoDB 数据源")
	}
	if len(tables) == 0 {
		return "", errors.New("MongoDB CDC SQL 需要至少选择一个源集合")
	}
	if len(tables) > 1 {
		if job.TargetTable != "" && job.TargetTable != "*" {
			return "", errors.New("MongoDB 多集合 SQL 任务仅支持同名路由，targetTable 必须为 *")
		}
		if err := validateCDCYAMLSourceTableNameConflicts(tables, job.TargetDatabase); err != nil {
			return "", err
		}
	}
	sourceSQLs := make([]string, 0, len(tables))
	targetSQLs := make([]string, 0, len(tables))
	inserts := make([]string, 0, len(tables))
	usedSourceNames := make(map[string]bool, len(tables))
	for _, table := range tables {
		primaryKeys := primaryKeyColumns(table)
		if !mongoDBCDCCollectionHasIDPrimaryKey(primaryKeys) {
			return "", fmt.Errorf("MongoDB CDC 任务需要源集合 %s 存在主键（_id）", table.TableName)
		}
		targetTable := strings.TrimSpace(job.TargetTable)
		if len(tables) > 1 {
			targetTable = strings.TrimSpace(table.TableName)
		}
		if targetTable == "" {
			targetTable = strings.TrimSpace(table.TableName)
		}
		if len(tables) > 1 {
			if err := validateCDCYAMLCustomTableName(targetTable); err != nil {
				return "", fmt.Errorf("集合 %s 不能作为合法的同名目标表：%w", table.TableName, err)
			}
		}
		sourceTableName := uniqueMongoDBCDCSourceTableName(job, table, usedSourceNames)
		sourceSQLs = append(sourceSQLs, s.buildManagedMongoDBCDCSourceBootstrapSQL(job, source, table, sourceTableName))
		tableJob := job
		tableJob.TargetTable = targetTable
		userSQL := s.buildGeneratedMongoDBCDCUserSQL(tableJob, source, table, sourceTableName, primaryKeys)
		userSQL = s.injectManagedMetadataSQL(tableJob, table, userSQL)

		targetSQL, insertSQL, ok := splitMongoDBCDCGeneratedUserSQL(userSQL)
		if !ok {
			return "", fmt.Errorf("MongoDB CDC 任务生成 %s 的 INSERT 语句失败", table.TableName)
		}
		targetSQLs = append(targetSQLs, targetSQL)
		inserts = append(inserts, insertSQL)
	}
	sections := []string{
		s.buildManagedCatalogBootstrapSQL(job),
	}
	sections = append(sections, sourceSQLs...)
	sections = append(sections, s.buildManagedContextBootstrapSQL(job))
	bootstrapSQL := wrapManagedBootstrapSQL(sections)

	if len(tables) == 1 {
		return bootstrapSQL + "\n\n" + targetSQLs[0] + "\n\n" + inserts[0], nil
	}
	userSQL := strings.Join(targetSQLs, "\n\n") + "\n\n" +
		"EXECUTE STATEMENT SET BEGIN\n" +
		strings.Join(inserts, "\n") + "\n" +
		"END;"
	return bootstrapSQL + "\n\n" + userSQL, nil
}

func mongoDBCDCCollectionHasIDPrimaryKey(primaryKeys []string) bool {
	for _, key := range primaryKeys {
		if strings.EqualFold(strings.TrimSpace(key), "_id") {
			return true
		}
	}
	return false
}

func uniqueMongoDBCDCSourceTableName(job domain.SyncJob, table domain.SourceTable, used map[string]bool) string {
	base := cdcSourceTableName(job, table)
	name := base
	for index := 2; used[name]; index++ {
		suffix := fmt.Sprintf("_%d", index)
		trimmed := base
		if len(trimmed)+len(suffix) > 63 {
			trimmed = trimmed[:63-len(suffix)]
		}
		name = trimmed + suffix
	}
	used[name] = true
	return name
}

func splitMongoDBCDCGeneratedUserSQL(userSQL string) (string, string, bool) {
	index := strings.LastIndex(userSQL, "\nINSERT INTO ")
	if index < 0 {
		return "", "", false
	}
	targetSQL := strings.TrimSpace(userSQL[:index])
	insertSQL := strings.TrimSpace(userSQL[index+1:])
	if targetSQL == "" || insertSQL == "" {
		return "", "", false
	}
	return targetSQL, insertSQL, true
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

func mongoDBCDCConnectorOptions(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) []string {
	config := normalizeCDCConfig(job.CDC)
	options := []string{
		"  'connector' = 'mongodb-cdc'",
		fmt.Sprintf("  'hosts' = '%s'", escapeSQLString(source.Host)),
		fmt.Sprintf("  'database' = '%s'", escapeSQLString(effectiveSourceDatabase(source, table))),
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
