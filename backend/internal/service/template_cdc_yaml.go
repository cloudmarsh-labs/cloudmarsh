package service

import (
	"fmt"
	"strconv"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) buildCDCYAML(job domain.SyncJob, source domain.SourceInstance, table domain.SourceTable) (string, error) {
	return s.buildCDCYAMLForTables(job, source, []domain.SourceTable{table})
}

func (s *ArtifactTemplateService) buildCDCYAMLForTables(
	job domain.SyncJob,
	source domain.SourceInstance,
	tables []domain.SourceTable,
) (string, error) {
	if job.SQLMode == domain.SQLModeCustom && strings.TrimSpace(job.SQLOverride) != "" {
		return strings.TrimSpace(job.SQLOverride), nil
	}
	if source.Type != domain.SourceTypeMySQL {
		return "", fmt.Errorf("CDC YAML 入湖当前仅支持 MySQL 数据源")
	}
	if len(tables) == 0 {
		return "", fmt.Errorf("CDC YAML 入湖至少需要一张源表")
	}

	table := tables[0]
	config := normalizeCDCYAMLConfig(job)
	if len(config.TableTransforms) == 0 {
		normalizeCDCYAMLTransformConfig(&config, table)
	}
	if err := validateCDCYAMLSourceWithTransforms(source, tables, config.TableTransforms); err != nil {
		return "", err
	}
	cdc := normalizeCDCConfig(job.CDC)
	sourceTable := cdcYAMLSourceSelector(source, table, config)
	targetTable := cdcYAMLTargetSelector(job, table, config)
	lines := []string{
		"source:",
		"  type: mysql",
		fmt.Sprintf("  name: %s", yamlString("mysql-source")),
		fmt.Sprintf("  hostname: %s", yamlString(source.Host)),
		fmt.Sprintf("  port: %d", source.Port),
		fmt.Sprintf("  username: %s", yamlString(source.Username)),
		fmt.Sprintf("  password: %s", yamlString(source.Password)),
		fmt.Sprintf("  tables: %s", yamlString(sourceTable)),
		fmt.Sprintf("  server-id: %s", yamlString(config.ServerID)),
		fmt.Sprintf("  server-time-zone: %s", yamlString(cdc.ServerTimeZone)),
		fmt.Sprintf("  treat-tinyint1-as-boolean.enabled: %s", yamlString("false")),
		fmt.Sprintf("  scan.startup.mode: %s", yamlString(string(cdc.StartupMode))),
	}
	if cdc.StartupMode == domain.CDCStartupModeTimestamp && cdc.StartupTimestampMillis != "" {
		lines = append(lines, fmt.Sprintf("  scan.startup.timestamp-millis: %s", yamlString(cdc.StartupTimestampMillis)))
	}
	if cdc.StartupMode == domain.CDCStartupModeSpecificOffset {
		lines = append(lines,
			fmt.Sprintf("  scan.startup.specific-offset.file: %s", yamlString(cdc.StartupOffsetFile)),
			fmt.Sprintf("  scan.startup.specific-offset.pos: %s", yamlString(cdc.StartupOffsetPos)),
		)
	}

	lines = append(lines,
		"",
		"sink:",
		"  type: iceberg",
		fmt.Sprintf("  name: %s", yamlString("iceberg-sink")),
		"  catalog.properties.catalog-impl: org.apache.iceberg.rest.RESTCatalog",
		fmt.Sprintf("  catalog.properties.uri: %s", yamlString(s.cfg.AmoroRestURI)),
		fmt.Sprintf("  catalog.properties.warehouse: %s", yamlString(s.cfg.AmoroWarehouse)),
		"  catalog.properties.io-impl: org.apache.iceberg.aws.s3.S3FileIO",
		"  catalog.properties.rest.auth.type: basic",
		fmt.Sprintf("  catalog.properties.rest.auth.basic.username: %s", yamlString(s.cfg.AmoroUsername)),
		fmt.Sprintf("  catalog.properties.rest.auth.basic.password: %s", yamlString(s.cfg.AmoroPassword)),
		fmt.Sprintf("  catalog.properties.s3.endpoint: %s", yamlString(s.cfg.S3Endpoint)),
		fmt.Sprintf("  catalog.properties.s3.path-style-access: %s", yamlString(s.cfg.S3PathStyleAccess)),
		fmt.Sprintf("  catalog.properties.s3.access-key-id: %s", yamlString(s.cfg.S3AccessKey)),
		fmt.Sprintf("  catalog.properties.s3.secret-access-key: %s", yamlString(s.cfg.S3SecretKey)),
		fmt.Sprintf("  table.properties.format-version: %s", yamlString(config.IcebergFormatVersion)),
		fmt.Sprintf("  table.properties.write.upsert.enabled: %s", yamlString("true")),
	)

	lines = appendCDCYAMLTransforms(lines, source, tables, config)
	lines = append(lines,
		"",
		"route:",
		"  - source-table: "+yamlString(sourceTable),
		"    sink-table: "+yamlString(targetTable),
	)
	if isCDCYAMLPatternMode(config) {
		lines = append(lines, "    replace-symbol: "+yamlString(cdcYAMLSameNameReplaceSymbol))
	}
	lines = append(lines,
		"",
		"pipeline:",
		fmt.Sprintf("  name: %s", yamlString(valueOrDefault(job.Name, job.ID))),
		fmt.Sprintf("  parallelism: %d", maxInt(job.Resources.Parallelism, 1)),
		fmt.Sprintf("  schema.change.behavior: %s", yamlString(string(config.SchemaEvolution))),
	)
	return strings.Join(lines, "\n") + "\n", nil
}

func normalizeCDCYAMLConfig(job domain.SyncJob) domain.CDCYAMLJobConfig {
	config := domain.CDCYAMLJobConfig{}
	if job.CDCYAMLConfig != nil {
		config = *job.CDCYAMLConfig
	}
	config.SourceTableIDs = normalizeCDCYAMLSourceTableIDs(config.SourceTableIDs, job.SourceTableID)
	if len(config.SourceTableIDs) <= 1 {
		config.SourceTablePattern = ""
	}
	if config.RouteMode == "" {
		config.RouteMode = domain.CDCYAMLRouteSameName
	}
	if len(config.SourceTableIDs) > 1 {
		config.RouteMode = domain.CDCYAMLRouteSameName
	}
	if config.SchemaEvolution == "" {
		config.SchemaEvolution = domain.CDCYAMLSchemaEvolutionLenient
	}
	if strings.TrimSpace(config.IcebergFormatVersion) == "" {
		config.IcebergFormatVersion = "2"
	}
	if strings.TrimSpace(config.CheckpointInterval) == "" {
		config.CheckpointInterval = "60s"
	}
	if strings.TrimSpace(config.ServerID) == "" {
		config.ServerID = job.CDC.ServerID
	}
	if len(job.CDC.TableTransforms) > 0 {
		config.TableTransforms = cloneCDCYAMLTableTransforms(job.CDC.TableTransforms)
	} else {
		config.TableTransforms = cloneCDCYAMLTableTransforms(config.TableTransforms)
	}
	return config
}

func targetTableNameForCDCYAML(job domain.SyncJob, table domain.SourceTable, config domain.CDCYAMLJobConfig) string {
	switch config.RouteMode {
	case domain.CDCYAMLRouteDatabasePrefix:
		database := valueOrDefault(table.DatabaseName, job.SourceDatabase)
		return sqlIdentifier(strings.Join(nonEmptyStrings(database, table.TableName), "_"))
	default:
		return valueOrDefault(job.TargetTable, table.TableName)
	}
}

func yamlString(value string) string {
	return strconv.Quote(value)
}

func maxInt(value int, fallback int) int {
	if value < fallback {
		return fallback
	}
	return value
}
