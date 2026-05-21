package service

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func buildManagedExcelSourceBootstrapSQL(table domain.SourceTable, snapshotTableName string) string {
	if len(table.Columns) == 0 {
		return fmt.Sprintf(`DROP TEMPORARY VIEW IF EXISTS default_catalog.default_database.%s;
CREATE TEMPORARY VIEW default_catalog.default_database.%s AS
SELECT 1 AS `+"`_empty`"+` WHERE FALSE;`, snapshotTableName, snapshotTableName)
	}

	if len(table.ExcelRows) == 0 {
		return fmt.Sprintf(`DROP TEMPORARY VIEW IF EXISTS default_catalog.default_database.%s;
CREATE TEMPORARY VIEW default_catalog.default_database.%s AS
SELECT
%s
WHERE FALSE;`,
			snapshotTableName,
			snapshotTableName,
			strings.Join(emptyExcelSelectColumns(table.Columns), ",\n"),
		)
	}

	rows := make([]string, 0, len(table.ExcelRows))
	for _, row := range table.ExcelRows {
		rows = append(rows, "  ("+strings.Join(excelRowSQLValues(row, table.Columns), ", ")+")")
	}

	return fmt.Sprintf(`DROP TEMPORARY VIEW IF EXISTS default_catalog.default_database.%s;
CREATE TEMPORARY VIEW default_catalog.default_database.%s AS
SELECT *
FROM (VALUES
%s
) AS T(%s);`,
		snapshotTableName,
		snapshotTableName,
		strings.Join(rows, ",\n"),
		strings.Join(excelViewColumnNames(table.Columns), ", "),
	)
}

func emptyExcelSelectColumns(columns []domain.SourceColumn) []string {
	defs := make([]string, 0, len(columns))
	for _, column := range columns {
		defs = append(defs, fmt.Sprintf("  CAST(NULL AS %s) AS %s", mapSinkType(column.DataType), quoteColumn(column.Name)))
	}
	return defs
}

func excelViewColumnNames(columns []domain.SourceColumn) []string {
	names := make([]string, 0, len(columns))
	for _, column := range columns {
		names = append(names, quoteColumn(column.Name))
	}
	return names
}

func excelRowSQLValues(row []string, columns []domain.SourceColumn) []string {
	values := make([]string, 0, len(columns))
	for index, column := range columns {
		value := ""
		if index < len(row) {
			value = strings.TrimSpace(row[index])
		}
		values = append(values, excelLiteral(value, mapSinkType(column.DataType)))
	}
	return values
}

func excelLiteral(value string, dataType string) string {
	if value == "" {
		return fmt.Sprintf("CAST(NULL AS %s)", dataType)
	}
	switch strings.ToUpper(dataType) {
	case "BIGINT", "INT", "SMALLINT", "TINYINT":
		if _, err := strconv.ParseInt(value, 10, 64); err == nil {
			return fmt.Sprintf("CAST(%s AS %s)", value, dataType)
		}
		return fmt.Sprintf("CAST(NULL AS %s)", dataType)
	case "DOUBLE", "FLOAT":
		if _, err := strconv.ParseFloat(value, 64); err == nil {
			return fmt.Sprintf("CAST(%s AS %s)", value, dataType)
		}
		return fmt.Sprintf("CAST(NULL AS %s)", dataType)
	case "BOOLEAN":
		if normalized, ok := normalizeExcelBoolLiteral(value); ok {
			return fmt.Sprintf("CAST(%s AS BOOLEAN)", normalized)
		}
		return "CAST(NULL AS BOOLEAN)"
	default:
		if strings.HasPrefix(strings.ToUpper(dataType), "TIMESTAMP") {
			if normalized, ok := normalizeExcelTimestampLiteral(value); ok {
				return fmt.Sprintf("CAST('%s' AS %s)", escapeSQLString(normalized), dataType)
			}
			return fmt.Sprintf("CAST(NULL AS %s)", dataType)
		}
		if strings.HasPrefix(strings.ToUpper(dataType), "DECIMAL") {
			if _, err := strconv.ParseFloat(value, 64); err == nil {
				return fmt.Sprintf("CAST(%s AS %s)", value, dataType)
			}
			return fmt.Sprintf("CAST(NULL AS %s)", dataType)
		}
	}
	return fmt.Sprintf("CAST('%s' AS STRING)", escapeSQLString(value))
}

func normalizeExcelTimestampLiteral(value string) (string, bool) {
	value = strings.TrimSpace(value)
	layouts := []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
		"2006/01/02 15:04:05",
		"2006/01/02 15:04",
		"2006/01/02",
	}
	for _, layout := range layouts {
		parsed, err := time.ParseInLocation(layout, value, time.Local)
		if err == nil {
			return parsed.Format("2006-01-02 15:04:05"), true
		}
	}
	return "", false
}

func normalizeExcelBoolLiteral(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "true", "是", "1":
		return "TRUE", true
	case "false", "否", "0":
		return "FALSE", true
	default:
		return "", false
	}
}
