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

func (s *ArtifactTemplateService) buildCDCYAMLForEndpoints(
	job domain.SyncJob,
	source domain.SourceInstance,
	target domain.SourceInstance,
	tables []domain.SourceTable,
) (string, error) {
	if job.SQLMode == domain.SQLModeCustom && strings.TrimSpace(job.SQLOverride) != "" {
		return strings.TrimSpace(job.SQLOverride), nil
	}
	if isLakehouseEndpoint(job.TargetSourceID) {
		return s.buildCDCYAMLForTables(job, source, tables)
	}
	return s.buildMongoDBTargetCDCYAML(job, source, target, tables)
}

func (s *ArtifactTemplateService) buildCDCYAMLForTables(
	job domain.SyncJob,
	source domain.SourceInstance,
	tables []domain.SourceTable,
) (string, error) {
	if job.SQLMode == domain.SQLModeCustom && strings.TrimSpace(job.SQLOverride) != "" {
		return strings.TrimSpace(job.SQLOverride), nil
	}
	if err := validateCDCYAMLSourceType(source); err != nil {
		return "", err
	}

	config := normalizeCDCYAMLConfig(job)
	if !isCDCYAMLDatabaseScope(config) && len(tables) == 0 {
		return "", fmt.Errorf("CDC 任务表级入湖至少需要一张源表或集合")
	}

	table := domain.SourceTable{}
	if len(tables) > 0 {
		table = tables[0]
	}
	if !isCDCYAMLDatabaseScope(config) && len(config.TableTransforms) == 0 {
		normalizeCDCYAMLTransformConfig(&config, table)
	}
	if err := validateCDCYAMLSourceWithTransforms(source, tables, config.TableTransforms); err != nil {
		return "", err
	}
	cdc := normalizeCDCConfig(job.CDC)
	sourceTable := cdcYAMLSourceSelectorForTables(job, source, tables, config)
	targetTable := cdcYAMLTargetSelectorForTables(job, tables, config)
	if sourceTable == "" || targetTable == "" {
		return "", fmt.Errorf("CDC 任务缺少有效的源或目标对象")
	}
	lines, err := buildCDCYAMLSourceLines(source, job.SourceDatabase, sourceTable, config, cdc)
	if err != nil {
		return "", err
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

	lines = appendCDCYAMLTransforms(lines, source, tables, sourceTable, config)
	lines = append(lines,
		"",
		"route:",
		"  - source-table: "+yamlString(sourceTable),
		"    sink-table: "+yamlString(targetTable),
	)
	if cdcYAMLUsesSameNameExpansion(config) {
		lines = append(lines, "    replace-symbol: "+yamlString(cdcYAMLSameNameReplaceSymbol))
	}
	lines = append(lines,
		"",
		"pipeline:",
		fmt.Sprintf("  name: %s", yamlString(valueOrDefault(job.Name, job.ID))),
		fmt.Sprintf("  parallelism: %d", maxInt(job.Resources.Parallelism, 1)),
		fmt.Sprintf("  schema.change.behavior: %s", yamlString(string(config.SchemaEvolution))),
		"  transform.decimal.precision.mode: UP_TO_38",
	)
	return strings.Join(lines, "\n") + "\n", nil
}

func normalizeCDCYAMLConfig(job domain.SyncJob) domain.CDCYAMLJobConfig {
	config := domain.CDCYAMLJobConfig{}
	if job.CDCYAMLConfig != nil {
		config = *job.CDCYAMLConfig
	}
	config.CaptureScope = normalizeCDCYAMLCaptureScope(config.CaptureScope)
	if config.CaptureScope == domain.CDCYAMLCaptureScopeDatabase {
		config.SourceTableIDs = nil
		config.SourceTablePattern = ""
	} else {
		config.SourceTableIDs = normalizeCDCYAMLSourceTableIDs(config.SourceTableIDs, job.SourceTableID)
		if len(config.SourceTableIDs) <= 1 {
			config.SourceTablePattern = ""
		}
	}
	if config.RouteMode == "" {
		config.RouteMode = domain.CDCYAMLRouteSameName
	}
	if len(config.SourceTableIDs) > 1 || config.CaptureScope == domain.CDCYAMLCaptureScopeDatabase {
		config.RouteMode = domain.CDCYAMLRouteSameName
	}
	config.RouteMode = normalizeCDCYAMLRouteMode(config.RouteMode)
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
	case domain.CDCYAMLRouteCustomTable, domain.CDCYAMLRouteCustom:
		return valueOrDefault(job.TargetTable, table.TableName)
	default:
		// Legacy tasks persisted before route modes existed only have the
		// top-level targetTable. Keep honoring it; create/update canonicalize
		// same-name jobs to the source table name.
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
