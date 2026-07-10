package service

import (
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

const jobAccelerationRunnerModeAppendSQL = "append_sql"
const jobAccelerationRunnerModeUpsertLatest = "upsert_latest"

func (s *ArtifactTemplateService) buildJobAccelerationRunnerConfigYAML(
	asset LakehouseAssetDetail,
	config JobAccelerationConfig,
	target domain.SourceInstance,
	_ string,
) string {
	plan := s.buildJobAccelerationPlan(asset, config)
	mode := jobAccelerationRunnerModeUpsertLatest

	lines := []string{
		"version: 1",
		fmt.Sprintf("mode: %s", yamlQuote(mode)),
		fmt.Sprintf("sqlFile: %s", yamlQuote("/rendered-sql/statements.sql")),
		"iceberg:",
		fmt.Sprintf("  catalogName: %s", yamlQuote(plan.sourceCatalog)),
		fmt.Sprintf("  catalogImpl: %s", yamlQuote("org.apache.iceberg.rest.RESTCatalog")),
		fmt.Sprintf("  database: %s", yamlQuote(plan.sourceDatabase)),
		fmt.Sprintf("  table: %s", yamlQuote(plan.sourceTable)),
		"  properties:",
		fmt.Sprintf("    uri: %s", yamlQuote(s.cfg.AmoroRestURI)),
		fmt.Sprintf("    warehouse: %s", yamlQuote(s.cfg.AmoroWarehouse)),
		fmt.Sprintf("    io-impl: %s", yamlQuote("org.apache.iceberg.aws.s3.S3FileIO")),
		fmt.Sprintf("    rest.auth.type: %s", yamlQuote("basic")),
		fmt.Sprintf("    rest.auth.basic.username: %s", yamlQuote(s.cfg.AmoroUsername)),
		fmt.Sprintf("    rest.auth.basic.password: %s", yamlQuote(s.cfg.AmoroPassword)),
		fmt.Sprintf("    s3.endpoint: %s", yamlQuote(s.cfg.S3Endpoint)),
		fmt.Sprintf("    s3.path-style-access: %s", yamlQuote(s.cfg.S3PathStyleAccess)),
		fmt.Sprintf("    s3.access-key-id: %s", yamlQuote(s.cfg.S3AccessKey)),
		fmt.Sprintf("    s3.secret-access-key: %s", yamlQuote(s.cfg.S3SecretKey)),
		"clickhouse:",
		fmt.Sprintf("  jdbcUrl: %s", yamlQuote(buildClickHouseSinkJDBCURL(target, plan.targetDatabase))),
		fmt.Sprintf("  database: %s", yamlQuote(plan.targetDatabase)),
		fmt.Sprintf("  table: %s", yamlQuote(plan.targetTable)),
		fmt.Sprintf("  localTable: %s", yamlQuote(plan.targetLocalTable)),
		fmt.Sprintf("  cluster: %s", yamlQuote(plan.targetCluster)),
		fmt.Sprintf("  username: %s", yamlQuote(target.Username)),
		fmt.Sprintf("  password: %s", yamlQuote(target.Password)),
		"sync:",
		fmt.Sprintf("  id: %s", yamlQuote(jobAccelerationRunnerSyncID(plan))),
		fmt.Sprintf("  pollInterval: %s", yamlQuote(jobAccelerationMonitorInterval)),
		fmt.Sprintf("  startMode: %s", yamlQuote("table_scan_then_incremental")),
		fmt.Sprintf("  versionField: %s", yamlQuote(plan.versionField)),
		"  writeBatchSize: 10000",
		"  primaryKeys:",
	}
	if len(plan.orderKeys) == 0 {
		lines = append(lines, "    []")
	} else {
		for _, key := range plan.orderKeys {
			lines = append(lines, fmt.Sprintf("    - %s", yamlQuote(key)))
		}
	}
	lines = append(lines,
		"  columns:",
	)
	for _, field := range plan.fields {
		lines = append(lines, fmt.Sprintf("    - %s", yamlQuote(field.Name)))
	}
	return strings.Join(lines, "\n") + "\n"
}

func jobAccelerationRunnerSyncID(plan jobAccelerationPlan) string {
	parts := []string{
		strings.TrimSpace(plan.sourceDatabase),
		strings.TrimSpace(plan.sourceTable),
	}
	if parts[0] == "" || parts[1] == "" {
		parts = []string{
			strings.TrimSpace(plan.targetDatabase),
			strings.TrimSpace(plan.targetTable),
		}
	}
	return strings.Trim(strings.Join(parts, "."), ".")
}

func yamlQuote(value string) string {
	value = strings.ReplaceAll(value, `\`, `\\`)
	value = strings.ReplaceAll(value, `"`, `\"`)
	return `"` + value + `"`
}
