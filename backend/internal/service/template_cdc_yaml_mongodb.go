package service

import (
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) buildMongoDBTargetCDCYAML(
	job domain.SyncJob,
	source domain.SourceInstance,
	target domain.SourceInstance,
	tables []domain.SourceTable,
) (string, error) {
	if target.Type != domain.SourceTypeMongoDB {
		return "", fmt.Errorf("CDC YAML 外部目标当前仅支持 MongoDB")
	}
	if err := validateCDCYAMLSourceType(source); err != nil {
		return "", err
	}

	config := normalizeCDCYAMLConfig(job)
	if !isCDCYAMLDatabaseScope(config) && len(tables) == 0 {
		return "", fmt.Errorf("CDC YAML 表级同步至少需要一张源表或集合")
	}

	cdc := normalizeCDCConfig(job.CDC)
	sourceTable := cdcYAMLSourceSelectorForTables(job, source, tables, config)
	targetTable := cdcYAMLTargetSelectorForTables(job, tables, config)
	if sourceTable == "" || targetTable == "" {
		return "", fmt.Errorf("CDC YAML 缺少有效的源或目标对象")
	}

	lines, err := buildCDCYAMLSourceLines(source, job.SourceDatabase, sourceTable, config, cdc)
	if err != nil {
		return "", err
	}
	lines = append(lines,
		"",
		"sink:",
		"  type: mongodb",
		fmt.Sprintf("  name: %s", yamlString("mongodb-sink")),
		fmt.Sprintf("  hosts: %s", yamlString(target.Host)),
		fmt.Sprintf("  database: %s", yamlString(job.TargetDatabase)),
	)
	lines = appendMongoDBConnectionOptions(lines, target)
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
	)
	return strings.Join(lines, "\n") + "\n", nil
}
