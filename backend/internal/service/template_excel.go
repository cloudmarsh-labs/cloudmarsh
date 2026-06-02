package service

import (
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func buildManagedExcelSourceBootstrapSQL(table domain.SourceTable, snapshotTableName string) (string, error) {
	if len(table.Columns) == 0 {
		return "", fmt.Errorf("Excel 源表 %s 缺少字段，无法生成 Parquet 文件表", table.TableName)
	}
	if strings.TrimSpace(table.ExcelStagingURI) == "" {
		return "", fmt.Errorf("Excel 源表 %s 缺少 Parquet staging 路径，请重新上传或刷新 Excel 数据源", table.TableName)
	}

	return fmt.Sprintf(`DROP TABLE IF EXISTS default_catalog.default_database.%s;
CREATE TABLE default_catalog.default_database.%s (
%s
) WITH (
  'connector' = 'filesystem',
  'path' = '%s',
  'format' = 'parquet'
);`,
		snapshotTableName,
		snapshotTableName,
		strings.Join(excelFilesystemColumnDefs(table.Columns), ",\n"),
		escapeSQLString(table.ExcelStagingURI),
	), nil
}

func excelFilesystemColumnDefs(columns []domain.SourceColumn) []string {
	defs := make([]string, 0, len(columns))
	for _, column := range columns {
		defs = append(defs, fmt.Sprintf("  %s STRING", quoteColumn(column.Name)))
	}
	return defs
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
