package service

import (
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func appendCDCYAMLTransforms(
	lines []string,
	source domain.SourceInstance,
	tables []domain.SourceTable,
	sourceTable string,
	config domain.CDCYAMLJobConfig,
) []string {
	if isCDCYAMLDatabaseScope(config) {
		return append(lines,
			"",
			"transform:",
			"  - source-table: "+yamlString(sourceTable),
			"    projection: "+yamlString(cdcYAMLTransformProjection(source, domain.SourceTable{}, nil, true)),
		)
	}
	if len(config.TableTransforms) == 0 {
		return appendLegacyCDCYAMLTransform(lines, source, tables[0], config)
	}

	rulesByTableID := make(map[string]domain.CDCYAMLTableTransform, len(config.TableTransforms))
	for _, rule := range config.TableTransforms {
		rulesByTableID[rule.SourceTableID] = rule
	}

	lines = append(lines, "", "transform:")
	for _, table := range tables {
		rule := rulesByTableID[table.ID]
		sourceTable := fmt.Sprintf("%s.%s", effectiveSourceDatabase(source, table), table.TableName)
		lines = append(lines,
			"  - source-table: "+yamlString(sourceTable),
			"    projection: "+yamlString(cdcYAMLTransformProjection(source, table, rule.PartitionExpressions, false)),
		)
		if strings.TrimSpace(rule.Filter) != "" {
			lines = append(lines, "    filter: "+yamlString(strings.TrimSpace(rule.Filter)))
		}
		if len(rule.PrimaryKeys) > 0 {
			lines = append(lines, "    primary-keys: "+yamlString(strings.Join(rule.PrimaryKeys, ", ")))
		}
		if len(rule.PartitionKeys) > 0 {
			lines = append(lines, "    partition-keys: "+yamlString(strings.Join(rule.PartitionKeys, ", ")))
		}
	}
	return lines
}

func appendLegacyCDCYAMLTransform(lines []string, source domain.SourceInstance, table domain.SourceTable, config domain.CDCYAMLJobConfig) []string {
	sourceTable := cdcYAMLSourceSelector(source, table, config)
	lines = append(lines,
		"",
		"transform:",
		"  - source-table: "+yamlString(sourceTable),
		"    projection: "+yamlString(cdcYAMLTransformProjection(source, table, config.TransformPartitionExpressions, isCDCYAMLPatternMode(config))),
	)
	if config.TransformFilterEnabled && strings.TrimSpace(config.TransformFilter) != "" {
		lines = append(lines, "    filter: "+yamlString(strings.TrimSpace(config.TransformFilter)))
	}
	if config.TransformPrimaryKeysEnabled && len(config.TransformPrimaryKeys) > 0 {
		lines = append(lines, "    primary-keys: "+yamlString(strings.Join(config.TransformPrimaryKeys, ", ")))
	}
	if config.TransformPartitionKeysEnabled && len(config.TransformPartitionKeys) > 0 {
		lines = append(lines, "    partition-keys: "+yamlString(strings.Join(config.TransformPartitionKeys, ", ")))
	}
	return lines
}

func cdcYAMLTransformProjection(
	source domain.SourceInstance,
	table domain.SourceTable,
	expressions []domain.CDCYAMLPartitionExpr,
	dynamicTable bool,
) string {
	dataSourceExpr := fmt.Sprintf("'%s' AS data_source", escapeSQLString(sourceDataSourceLabel(source, table)))
	if dynamicTable {
		dataSourceExpr = fmt.Sprintf("'%s.' || __namespace_name__ || '.' || __table_name__ AS data_source", escapeSQLString(string(source.Type)))
	}
	parts := []string{
		"*",
		dataSourceExpr,
		"localtimestamp AS ingest_ts",
		"'CDC' AS cdc_op",
		"CAST(localtimestamp AS TIMESTAMP) AS cdc_op_ts",
		"CAST(NULL AS TIMESTAMP) AS window_start",
		"CAST(NULL AS TIMESTAMP) AS window_end",
		"DATE_FORMAT(localtimestamp, 'yyyyMMddHHmmss') AS batch_id",
	}
	for _, expression := range expressions {
		parts = append(parts, fmt.Sprintf("%s AS %s", expression.Expression, expression.Field))
	}
	return strings.Join(parts, ", ")
}
