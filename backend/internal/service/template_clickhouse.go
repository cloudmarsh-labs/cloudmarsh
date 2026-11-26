package service

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) buildLakehouseToClickHouseSQL(job domain.SyncJob, target domain.SourceInstance, targetTable domain.SourceTable) (string, error) {
	if err := validateJobSourceCompatibility(target); err != nil {
		return "", err
	}
	if len(targetTable.Columns) == 0 {
		return "", errors.New("ClickHouse 目标表没有字段信息，请先在数据源页面探测目标表")
	}

	userSQL := strings.TrimSpace(job.SQLOverride)
	if userSQL == "" {
		userSQL = s.buildGeneratedLakehouseToClickHouseUserSQL(job)
	}
	if !shouldInjectManagedBootstrap(userSQL) || isSelfManagedCustomSQL(userSQL, job.SourceCatalog) {
		return userSQL, nil
	}
	sinkTableName := clickHouseSinkTableName(job)
	if sinkDef, ok := extractClickHouseSinkDefinition(userSQL); ok {
		sinkTableName = sinkDef.TableName
		userSQL = strings.TrimSpace(sinkDef.UserSQL)
	} else if insertSinkName := extractClickHouseInsertTarget(userSQL); insertSinkName != "" {
		sinkTableName = insertSinkName
	}

	sections := []string{
		s.buildManagedCatalogBootstrapSQLForCatalog(job.SourceCatalog),
		s.buildManagedClickHouseSinkBootstrapSQL(job, target, targetTable, sinkTableName),
	}
	if contextSection := buildManagedLakehouseSourceContextSectionIfMissing(userSQL, job.SourceCatalog, job.SourceDatabase); contextSection != "" {
		sections = append(sections, contextSection)
	}
	bootstrapSQL := wrapManagedBootstrapSQL(sections)
	if bootstrapSQL == "" {
		return userSQL, nil
	}
	return bootstrapSQL + "\n\n" + userSQL, nil
}

func (s *ArtifactTemplateService) buildManagedClickHouseSinkBootstrapSQL(job domain.SyncJob, source domain.SourceInstance, targetTable domain.SourceTable, sinkTableName string) string {
	return fmt.Sprintf(`DROP TABLE IF EXISTS default_catalog.default_database.%s;
CREATE TABLE default_catalog.default_database.%s (
%s
) WITH (
%s
);`,
		sinkTableName,
		sinkTableName,
		strings.Join(clickHouseSinkColumnDefs(targetTable), ",\n"),
		strings.Join(clickHouseSinkConnectorOptions(source, job), ",\n"),
	)
}

func clickHouseSinkTableName(job domain.SyncJob) string {
	return sqlIdentifier(fmt.Sprintf("ck_%s_sink", job.TargetTable))
}

type clickHouseSinkDefinition struct {
	TableName  string
	ColumnsSQL string
	UserSQL    string
}

func extractClickHouseSinkDefinition(sql string) (clickHouseSinkDefinition, bool) {
	re := regexp.MustCompile(`(?is)\bcreate\s+table\s+(?:if\s+not\s+exists\s+)?((?:` + "`" + `[^` + "`" + `]+` + "`" + `|[a-zA-Z_][\w-]*)(?:\s*\.\s*(?:` + "`" + `[^` + "`" + `]+` + "`" + `|[a-zA-Z_][\w-]*)){0,2})\s*\(`)
	matches := re.FindAllStringSubmatchIndex(sql, -1)
	for _, match := range matches {
		nameStart, nameEnd := match[2], match[3]
		tableName := normalizeLocalSinkTableName(sql[nameStart:nameEnd])
		if tableName == "" {
			continue
		}
		openParen := match[1] - 1
		closeParen := findMatchingParen(sql, openParen)
		if closeParen < 0 {
			continue
		}
		statementEnd := findSQLStatementEnd(sql, closeParen+1)
		columnsSQL := strings.TrimSpace(sql[openParen+1 : closeParen])
		if columnsSQL == "" {
			continue
		}
		userSQL := strings.TrimSpace(sql[:match[0]] + "\n" + sql[statementEnd:])
		return clickHouseSinkDefinition{
			TableName:  tableName,
			ColumnsSQL: strings.TrimSuffix(columnsSQL, ","),
			UserSQL:    userSQL,
		}, true
	}
	return clickHouseSinkDefinition{}, false
}

func extractClickHouseInsertTarget(sql string) string {
	re := regexp.MustCompile(`(?is)\binsert\s+into\s+((?:` + "`" + `[^` + "`" + `]+` + "`" + `|[a-zA-Z_][\w-]*)(?:\s*\.\s*(?:` + "`" + `[^` + "`" + `]+` + "`" + `|[a-zA-Z_][\w-]*)){0,2})\b`)
	match := re.FindStringSubmatch(sql)
	if len(match) < 2 {
		return ""
	}
	return normalizeLocalSinkTableName(match[1])
}

func normalizeLocalSinkTableName(ref string) string {
	parts := splitSQLIdentifierPath(ref)
	if len(parts) == 0 {
		return ""
	}
	if len(parts) == 3 && (!strings.EqualFold(parts[0], "default_catalog") || !strings.EqualFold(parts[1], "default_database")) {
		return ""
	}
	if len(parts) == 2 {
		return ""
	}
	return sqlIdentifier(parts[len(parts)-1])
}

func clickHouseSinkColumnDefs(table domain.SourceTable) []string {
	defs := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		defs = append(defs, fmt.Sprintf("  %s %s", quoteColumn(column.Name), mapClickHouseSinkType(column.DataType)))
	}
	return defs
}

func clickHouseSinkConnectorOptions(source domain.SourceInstance, job domain.SyncJob) []string {
	return []string{
		"  'connector' = 'jdbc'",
		fmt.Sprintf("  'url' = '%s'", buildClickHouseSinkJDBCURL(source, job.TargetDatabase)),
		fmt.Sprintf("  'table-name' = '%s'", escapeSQLString(job.TargetTable)),
		"  'driver' = 'com.clickhouse.jdbc.ClickHouseDriver'",
		"  'sink.buffer-flush.max-rows' = '10000'",
		"  'sink.buffer-flush.interval' = '5s'",
		"  'sink.max-retries' = '10'",
		fmt.Sprintf("  'username' = '%s'", escapeSQLString(source.Username)),
		fmt.Sprintf("  'password' = '%s'", escapeSQLString(source.Password)),
	}
}

func buildClickHouseSourceTableName(table domain.SourceTable) string {
	projections := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		projections = append(projections, fmt.Sprintf("      %s AS %s", clickHouseProjectionExpr(column), quoteColumn(clickHouseProjectedColumnName(column))))
	}
	return fmt.Sprintf("(\n    SELECT\n%s\n    FROM %s\n  ) AS t", strings.Join(projections, ",\n"), quoteColumn(table.TableName))
}

func clickHouseProjectionExpr(column domain.SourceColumn) string {
	ref := quoteColumn(column.Name)
	normalized := normalizeClickHouseType(column.DataType)
	switch {
	case isClickHouseDateTimeType(column.DataType):
		return fmt.Sprintf("toInt64(toUnixTimestamp(%s)) * 1000", ref)
	case strings.Contains(normalized, "nullable("):
		inner := unwrapClickHouseType(normalized, "nullable")
		return clickHouseProjectionExpr(domain.SourceColumn{Name: column.Name, DataType: inner})
	case strings.Contains(normalized, "lowcardinality("):
		inner := unwrapClickHouseType(normalized, "lowcardinality")
		return clickHouseProjectionExpr(domain.SourceColumn{Name: column.Name, DataType: inner})
	case strings.HasPrefix(normalized, "string"), strings.HasPrefix(normalized, "fixedstring"), strings.HasPrefix(normalized, "enum"), strings.HasPrefix(normalized, "uuid"), strings.HasPrefix(normalized, "ipv4"), strings.HasPrefix(normalized, "ipv6"):
		return fmt.Sprintf("toString(%s)", ref)
	case strings.HasPrefix(normalized, "uint64"):
		return fmt.Sprintf("toDecimal128(%s, 0)", ref)
	case strings.HasPrefix(normalized, "uint32"), strings.HasPrefix(normalized, "int64"):
		return fmt.Sprintf("toInt64(%s)", ref)
	case strings.HasPrefix(normalized, "uint16"), strings.HasPrefix(normalized, "int32"):
		return fmt.Sprintf("toInt32(%s)", ref)
	case strings.HasPrefix(normalized, "uint8"), strings.HasPrefix(normalized, "int16"), strings.HasPrefix(normalized, "int8"):
		return fmt.Sprintf("toInt16(%s)", ref)
	case strings.HasPrefix(normalized, "bool"):
		return fmt.Sprintf("toInt16(%s)", ref)
	case strings.HasPrefix(normalized, "float32"), strings.HasPrefix(normalized, "float64"):
		return fmt.Sprintf("toFloat64(%s)", ref)
	case strings.HasPrefix(normalized, "decimal"), strings.HasPrefix(normalized, "date"):
		return ref
	default:
		return fmt.Sprintf("toString(%s)", ref)
	}
}

func clickHouseProjectedColumnName(column domain.SourceColumn) string {
	if isClickHouseDateTimeType(column.DataType) {
		return clickHouseProjectedDateTimeColumnName(column.Name)
	}
	return column.Name
}

func clickHouseProjectedDateTimeColumnName(name string) string {
	return name + "_ms"
}

func buildClickHouseJDBCURL(source domain.SourceInstance, database string) string {
	jdbcURL := fmt.Sprintf("jdbc:clickhouse://%s:%d/%s", source.Host, source.Port, database)
	if clickHouseSourceUsesTLS(source) {
		jdbcURL += "?ssl=true"
	}
	options, err := parseClickHouseConnectionOptions(source.ConnectionOptions)
	if err != nil {
		return jdbcURL
	}
	return appendClickHouseJDBCParams(jdbcURL, options.jdbcParams)
}

func buildClickHouseSinkJDBCURL(source domain.SourceInstance, database string) string {
	query := "compress=0&decompress=0"
	if clickHouseSourceUsesTLS(source) {
		query += "&ssl=true"
	}
	jdbcURL := fmt.Sprintf("jdbc:clickhouse://%s:%d/%s?%s", source.Host, source.Port, database, query)
	options, err := parseClickHouseConnectionOptions(source.ConnectionOptions)
	if err != nil {
		return jdbcURL
	}
	return appendClickHouseJDBCParams(jdbcURL, options.jdbcParams)
}

func clickHouseSourceUsesTLS(source domain.SourceInstance) bool {
	protocol := strings.ToLower(strings.TrimSpace(source.Protocol))
	if protocol == string(domain.ClickHouseProtocolHTTPS) {
		return true
	}
	if protocol == string(domain.ClickHouseProtocolNative) {
		return source.Port == 9440
	}
	return source.Port == 8443
}
