package service

import (
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func appendCDCYAMLTransform(lines []string, source domain.SourceInstance, table domain.SourceTable, config domain.CDCYAMLJobConfig) []string {
	sourceTable := cdcYAMLSourceSelector(source, table, config)
	lines = append(lines,
		"",
		"transform:",
		"  - source-table: "+yamlString(sourceTable),
		"    projection: "+yamlString(cdcYAMLTransformProjection(source, table, config)),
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

func cdcYAMLTransformProjection(source domain.SourceInstance, table domain.SourceTable, config domain.CDCYAMLJobConfig) string {
	dataSourceExpr := fmt.Sprintf("'%s' AS data_source", escapeSQLString(sourceDataSourceLabel(source, table)))
	if isCDCYAMLPatternMode(config) {
		dataSourceExpr = "'mysql.' || __namespace_name__ || '.' || __table_name__ AS data_source"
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
	for _, expression := range config.TransformPartitionExpressions {
		parts = append(parts, fmt.Sprintf("%s AS %s", expression.Expression, expression.Field))
	}
	return strings.Join(parts, ", ")
}
