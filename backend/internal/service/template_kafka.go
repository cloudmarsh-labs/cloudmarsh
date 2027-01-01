package service

import (
	"fmt"
	"sort"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func isKafkaSource(source domain.SourceInstance) bool {
	return source.Type == domain.SourceTypeKafka
}

func (s *ArtifactTemplateService) buildKafkaSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	config, normalizedTable, err := normalizeKafkaJobConfig(kafkaConfigFromJob(job), source, table)
	if err != nil {
		return "", err
	}
	table = normalizedTable
	if job.SQLMode == domain.SQLModeCustom && strings.TrimSpace(job.SQLOverride) != "" {
		return s.buildCustomCDCSQL(job, source, table, job.SQLOverride)
	}
	sourceTableName := kafkaSourceTableName(job, table)
	sourceBootstrapSQL, err := buildManagedKafkaSourceBootstrapSQL(job, source, table, sourceTableName, config)
	if err != nil {
		return "", err
	}
	sections := []string{
		s.buildManagedCatalogBootstrapSQL(job),
		sourceBootstrapSQL,
		s.buildManagedContextBootstrapSQL(job),
	}
	// Kafka is an unbounded stream. Reuse the existing Iceberg sink generator
	// with incremental semantics so the statement is INSERT INTO even when an
	// old client submitted syncMode=overwrite.
	sinkJob := job
	sinkJob.SyncMode = domain.SyncModeIncremental
	sinkJob.Incremental = domain.IncrementalConfig{Enabled: false}
	userSQL := s.buildGeneratedUserSQLForSourceTable(sinkJob, source, table, sourceTableName)
	userSQL = s.injectManagedMetadataSQL(job, table, userSQL)
	return wrapManagedBootstrapSQL(sections) + "\n\n" + userSQL, nil
}

func buildManagedKafkaSourceBootstrapSQL(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, sourceTableName string, config domain.KafkaJobConfig) (string, error) {
	options, err := kafkaConnectorOptionsWithJobID(source, table, config, job.ID)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`DROP TABLE IF EXISTS default_catalog.default_database.%s;
CREATE TABLE default_catalog.default_database.%s (
%s
) WITH (
%s
);`,
		sourceTableName,
		sourceTableName,
		strings.Join(sourceColumnDefs(table, source), ",\n"),
		strings.Join(options, ",\n"),
	), nil
}

func kafkaConnectorOptions(source domain.SourceInstance, table domain.SourceTable, config domain.KafkaJobConfig) []string {
	options, _ := kafkaConnectorOptionsWithJobID(source, table, config, "")
	return options
}

func kafkaConnectorOptionsWithJobID(source domain.SourceInstance, table domain.SourceTable, config domain.KafkaJobConfig, jobID string) ([]string, error) {
	topic := strings.TrimSpace(source.Topic)
	if topic == "" {
		topic = strings.TrimSpace(table.TableName)
	}
	brokers := strings.TrimSpace(source.Brokers)
	if brokers == "" {
		brokers = kafkaBrokerAddress(source.Host, source.Port)
	}
	options := []string{
		"  'connector' = 'kafka'",
		fmt.Sprintf("  'topic' = '%s'", escapeSQLString(topic)),
		fmt.Sprintf("  'properties.bootstrap.servers' = '%s'", escapeSQLString(brokers)),
		fmt.Sprintf("  'properties.group.id' = '%s'", escapeSQLString(config.ConsumerGroup)),
		fmt.Sprintf("  'scan.startup.mode' = '%s'", escapeSQLString(config.StartupMode)),
	}
	connectionOptions, connectionErr := parseKafkaConnectionOptions(source.ConnectionOptions)
	autoOffsetReset := ""
	if strings.EqualFold(strings.TrimSpace(config.StartupMode), "group-offsets") {
		if connectionErr != nil {
			return options, fmt.Errorf("Kafka 连接参数解析失败: %w", connectionErr)
		}
		explicitReset := strings.TrimSpace(connectionOptions.values["auto.offset.reset"])
		if explicitReset != "" {
			switch strings.ToLower(explicitReset) {
			case "earliest", "latest", "none":
				autoOffsetReset = strings.ToLower(explicitReset)
			default:
				return options, fmt.Errorf("Kafka 连接参数 auto.offset.reset=%q 不支持，请使用 earliest、latest 或 none", explicitReset)
			}
		} else if generatedGroup := kafkaGeneratedConsumerGroup(jobID); generatedGroup != "" && strings.TrimSpace(config.ConsumerGroup) == generatedGroup {
			autoOffsetReset = "earliest"
		}
	}
	if autoOffsetReset != "" {
		options = append(options, fmt.Sprintf("  'properties.auto.offset.reset' = '%s'", autoOffsetReset))
	}
	options = append(options,
		"  'format' = 'json'",
		"  'json.ignore-parse-errors' = 'false'",
		"  'json.fail-on-missing-field' = 'false'",
	)
	protocol := strings.ToUpper(strings.TrimSpace(source.SecurityProtocol))
	if protocol == "" {
		protocol = string(domain.KafkaSecurityProtocolPlaintext)
	}
	options = append(options, fmt.Sprintf("  'properties.security.protocol' = '%s'", escapeSQLString(protocol)))
	if connectionErr == nil {
		keys := make([]string, 0, len(connectionOptions.values))
		for key := range connectionOptions.values {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			value := strings.TrimSpace(connectionOptions.values[key])
			// These options are emitted from the normalized source fields below.
			// Emitting them twice makes the Flink table option map ambiguous and
			// can overwrite the task-level startup/group settings.
			if key == "auto.offset.reset" || key == "scan.startup.mode" ||
				key == "security.protocol" || key == "sasl.mechanism" || key == "sasl.jaas.config" || value == "" {
				continue
			}
			options = append(options, fmt.Sprintf("  'properties.%s' = '%s'", key, escapeSQLString(value)))
		}
	}
	if strings.HasPrefix(protocol, "SASL_") && (source.Username != "" || source.Password != "") {
		mechanism := "PLAIN"
		if connectionErr == nil && strings.TrimSpace(connectionOptions.values["sasl.mechanism"]) != "" {
			mechanism = strings.TrimSpace(connectionOptions.values["sasl.mechanism"])
		}
		loginModule := "org.apache.kafka.common.security.plain.PlainLoginModule"
		if strings.HasPrefix(strings.ToUpper(mechanism), "SCRAM") {
			loginModule = "org.apache.kafka.common.security.scram.ScramLoginModule"
		}
		jaas := fmt.Sprintf(`%s required username="%s" password="%s";`, loginModule, escapeKafkaJaasValue(source.Username), escapeKafkaJaasValue(source.Password))
		options = append(options,
			fmt.Sprintf("  'properties.sasl.mechanism' = '%s'", escapeSQLString(mechanism)),
			fmt.Sprintf("  'properties.sasl.jaas.config' = '%s'", escapeSQLString(jaas)),
		)
	}
	return options, nil
}

func escapeKafkaJaasValue(value string) string {
	// Kafka's JAAS parser consumes Java-style backslash and quote escapes.
	return strings.ReplaceAll(strings.ReplaceAll(value, `\`, `\\`), `"`, `\"`)
}

func (s *ArtifactTemplateService) buildGeneratedUserSQLForSourceTable(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable, sourceTableName string) string {
	modeVerb := "INSERT INTO"
	cdcOp := "APPEND"
	primaryKeys := primaryKeyColumns(table)
	tableProperties := []string{
		"  'format-version' = '2'",
		"  'write.target-file-size-bytes' = '268435456'",
		"  'write.distribution-mode' = 'hash'",
		"  'write.upsert.enabled' = 'false'",
	}
	sinkDefs := append([]string{}, sinkColumnDefs(table)...)
	sinkDefs = append(sinkDefs,
		"  data_source STRING",
		"  ingest_ts TIMESTAMP(3)",
		"  cdc_op STRING",
		"  cdc_op_ts TIMESTAMP(3)",
		"  window_start TIMESTAMP(3)",
		"  window_end TIMESTAMP(3)",
		"  batch_id STRING",
		"  dt STRING",
	)
	if len(primaryKeys) > 0 {
		cdcOp = "UPSERT"
		tableProperties = icebergKeyedWriteMode()
		sinkDefs = append(sinkDefs, fmt.Sprintf("  PRIMARY KEY (%s) NOT ENFORCED", quoteColumnList(icebergKeyedWritePrimaryKeys(primaryKeys))))
	}
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
%s
) WITH (
%s
);

%s %s
SELECT
%s,
  CAST('%s' AS STRING) AS data_source,
  CURRENT_TIMESTAMP AS ingest_ts,
  '%s' AS cdc_op,
  CAST(CURRENT_TIMESTAMP AS TIMESTAMP(3)) AS cdc_op_ts,
  CAST(NULL AS TIMESTAMP(3)) AS window_start,
  CAST(NULL AS TIMESTAMP(3)) AS window_end,
  DATE_FORMAT(CURRENT_TIMESTAMP, 'yyyyMMddHHmmss') AS batch_id,
  DATE_FORMAT(CURRENT_TIMESTAMP, 'yyyy-MM-dd') AS dt
FROM default_catalog.default_database.%s;`,
		quoteColumn(job.TargetTable),
		strings.Join(sinkDefs, ",\n"),
		strings.Join(tableProperties, ",\n"),
		modeVerb,
		quoteColumn(job.TargetTable),
		strings.Join(sinkSelects(table, source), ",\n"),
		escapeSQLString(sourceDataSourceLabel(source, table)),
		cdcOp,
		sourceTableName,
	)
}
