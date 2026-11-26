package service

import (
	"fmt"
	"net/url"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func sourceColumnDefs(table domain.SourceTable, source domain.SourceInstance) []string {
	defs := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		name := column.Name
		if source.Type == domain.SourceTypeClickHouse && isClickHouseDateTimeType(column.DataType) {
			name = clickHouseProjectedDateTimeColumnName(column.Name)
		}
		defs = append(defs, fmt.Sprintf("  %s %s", quoteColumn(name), mapSourceType(source.Type, column.DataType)))
	}
	return defs
}

func sinkColumnDefs(table domain.SourceTable) []string {
	defs := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		defs = append(defs, fmt.Sprintf("  %s %s", quoteColumn(column.Name), mapSinkType(column.DataType)))
	}
	return defs
}

func sourceSelects(table domain.SourceTable, source domain.SourceInstance) []string {
	selects := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		selects = append(selects, fmt.Sprintf("  %s AS %s", normalizeSelectExpr(column, source), quoteColumn(column.Name)))
	}
	return selects
}

func sinkSelects(table domain.SourceTable, source domain.SourceInstance) []string {
	selects := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		selects = append(selects, sinkSelect(column, source))
	}
	return selects
}

func sinkSelect(column domain.SourceColumn, source domain.SourceInstance) string {
	ref := quoteColumn(column.Name)
	targetType := mapSinkType(column.DataType)
	if shouldCastGeneratedSinkSelect(column, source, targetType) {
		return fmt.Sprintf("  CAST(%s AS %s) AS %s", ref, targetType, ref)
	}
	return fmt.Sprintf("  %s", ref)
}

func sourceConnectorOptions(source domain.SourceInstance, table domain.SourceTable) []string {
	if source.Type == domain.SourceTypeExcel {
		return nil
	}
	if source.Type == domain.SourceTypeKafka {
		return kafkaSourceConnectorOptions(source, table)
	}

	tableName := table.TableName
	if source.Type == domain.SourceTypeClickHouse {
		tableName = buildClickHouseSourceTableName(table)
	}
	databaseName := effectiveSourceDatabase(source, table)

	options := []string{
		"  'connector' = 'jdbc'",
		fmt.Sprintf("  'url' = '%s'", buildSourceJDBCURL(source, databaseName)),
		fmt.Sprintf("  'table-name' = '%s'", escapeSQLString(tableName)),
		fmt.Sprintf("  'username' = '%s'", escapeSQLString(source.Username)),
		fmt.Sprintf("  'password' = '%s'", escapeSQLString(source.Password)),
	}

	switch source.Type {
	case domain.SourceTypeClickHouse:
		options = append(options,
			"  'driver' = 'com.clickhouse.jdbc.ClickHouseDriver'",
			"  'scan.fetch-size' = '10000'",
		)
	case domain.SourceTypePostgreSQL:
		options = append(options,
			"  'driver' = 'org.postgresql.Driver'",
			"  'scan.fetch-size' = '2000'",
		)
	case domain.SourceTypeDoris:
		options = append(options,
			"  'driver' = 'com.mysql.cj.jdbc.Driver'",
			"  'scan.fetch-size' = '2000'",
		)
	default:
		options = append(options,
			"  'driver' = 'com.mysql.cj.jdbc.Driver'",
			"  'scan.fetch-size' = '2000'",
		)
	}

	return options
}

func kafkaSourceConnectorOptions(source domain.SourceInstance, table domain.SourceTable) []string {
	return kafkaConnectorOptions(source, table, domain.KafkaJobConfig{
		ConsumerGroup: strings.TrimSpace(source.ConsumerGroup),
		StartupMode:   kafkaStartupModeFromSource(source),
	})
}

func buildSourceJDBCURL(source domain.SourceInstance, databaseName string) string {
	switch source.Type {
	case domain.SourceTypeClickHouse:
		return buildClickHouseJDBCURL(source, databaseName)
	case domain.SourceTypePostgreSQL:
		jdbcURL := fmt.Sprintf("jdbc:postgresql://%s:%d/%s", source.Host, source.Port, databaseName)
		options, err := parsePostgreSQLConnectionOptions(source.ConnectionOptions)
		if err != nil {
			return jdbcURL
		}
		return appendJDBCParams(jdbcURL, options.values)
	default:
		jdbcURL := fmt.Sprintf("jdbc:mysql://%s:%d/%s?useSSL=false&allowPublicKeyRetrieval=true&serverTimezone=Asia/Shanghai&zeroDateTimeBehavior=convertToNull&tinyInt1isBit=false", source.Host, source.Port, databaseName)
		options, err := parseMySQLConnectionOptions(source.ConnectionOptions)
		if err != nil {
			return jdbcURL
		}
		return appendJDBCParams(jdbcURL, options.values)
	}
}

func appendJDBCParams(jdbcURL string, params map[string]string) string {
	if len(params) == 0 {
		return jdbcURL
	}
	base, rawQuery, _ := strings.Cut(jdbcURL, "?")
	query, err := url.ParseQuery(rawQuery)
	if err != nil {
		query = url.Values{}
	}
	for key, value := range params {
		if strings.TrimSpace(value) != "" {
			query.Set(key, value)
		}
	}
	encoded := query.Encode()
	if encoded == "" {
		return base
	}
	return base + "?" + encoded
}

func effectiveSourceDatabase(source domain.SourceInstance, table domain.SourceTable) string {
	return valueOrDefault(table.DatabaseName, source.DatabaseName)
}

func sourceDataSourceLabel(source domain.SourceInstance, table domain.SourceTable) string {
	return fmt.Sprintf("%s.%s.%s", source.Type, effectiveSourceDatabase(source, table), table.TableName)
}

func normalizeSelectExpr(column domain.SourceColumn, source domain.SourceInstance) string {
	if source.Type == domain.SourceTypeExcel {
		return excelSourceSelect(column)
	}
	if source.Type == domain.SourceTypeClickHouse && isClickHouseDateTimeType(column.DataType) {
		return fmt.Sprintf("TO_TIMESTAMP(FROM_UNIXTIME(CAST(%s / 1000 AS BIGINT)))", quoteColumn(clickHouseProjectedDateTimeColumnName(column.Name)))
	}
	ref := quoteColumn(column.Name)
	if isStringType(column.DataType) {
		return fmt.Sprintf("TRIM(CAST(%s AS STRING))", ref)
	}
	return ref
}

func excelSourceSelect(column domain.SourceColumn) string {
	ref := fmt.Sprintf("NULLIF(TRIM(CAST(%s AS STRING)), '')", quoteColumn(column.Name))
	targetType := mapSinkType(column.DataType)
	if targetType == "STRING" {
		return ref
	}
	return fmt.Sprintf("CAST(%s AS %s)", ref, targetType)
}
