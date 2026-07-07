package service

import (
	"fmt"
	"regexp"
	"strings"
)

func quoteColumn(name string) string {
	return fmt.Sprintf("`%s`", strings.ReplaceAll(name, "`", "``"))
}

func quoteClickHouseIdentifier(name string) string {
	return quoteColumn(strings.TrimSpace(name))
}

func escapeSQLString(value string) string {
	return strings.ReplaceAll(value, "'", "''")
}

func sqlIdentifier(value string) string {
	normalized := strings.ToLower(value)
	normalized = regexp.MustCompile(`[^a-z0-9_]+`).ReplaceAllString(normalized, "_")
	normalized = strings.Trim(normalized, "_")
	if normalized == "" {
		return "lakehouse_snapshot"
	}
	if len(normalized) > 63 {
		return normalized[:63]
	}
	return normalized
}
