package service

import (
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestMapSourceTypeKeepsGenericFallbacks(t *testing.T) {
	testCases := []struct {
		name       string
		sourceType domain.SourceType
		dataType   string
		expected   string
	}{
		{name: "mysql bigint", sourceType: domain.SourceTypeMySQL, dataType: "bigint(20)", expected: "BIGINT"},
		{name: "mysql json", sourceType: domain.SourceTypeMySQL, dataType: "json", expected: "STRING"},
		{name: "mysql timestamp", sourceType: domain.SourceTypeMySQL, dataType: "timestamp", expected: "TIMESTAMP(3)"},
		{name: "clickhouse datetime64", sourceType: domain.SourceTypeClickHouse, dataType: "DateTime64(3)", expected: "TIMESTAMP(3)"},
		{name: "mysql tinyint1 uses numeric mapping", sourceType: domain.SourceTypeMySQL, dataType: "tinyint(1)", expected: "TINYINT"},
		{name: "generic bool stays boolean", sourceType: domain.SourceTypeClickHouse, dataType: "bool", expected: "BOOLEAN"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := mapSourceType(tc.sourceType, tc.dataType)
			if got != tc.expected {
				t.Fatalf("mapSourceType(%q, %q) = %q, want %q", tc.sourceType, tc.dataType, got, tc.expected)
			}
		})
	}
}

func TestMapSourceTypeOptimizesMySQLUnsignedTypes(t *testing.T) {
	testCases := []struct {
		name     string
		dataType string
		expected string
	}{
		{name: "tinyint unsigned", dataType: "tinyint(3) unsigned", expected: "SMALLINT"},
		{name: "smallint unsigned", dataType: "smallint(5) unsigned", expected: "INT"},
		{name: "mediumint unsigned", dataType: "mediumint(8) unsigned", expected: "INT"},
		{name: "int unsigned", dataType: "int(10) unsigned", expected: "BIGINT"},
		{name: "bigint unsigned", dataType: "bigint(20) unsigned", expected: "DECIMAL(20, 0)"},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got := mapSourceType(domain.SourceTypeMySQL, tc.dataType)
			if got != tc.expected {
				t.Fatalf("mapSourceType(mysql, %q) = %q, want %q", tc.dataType, got, tc.expected)
			}
			sink := mapSinkType(tc.dataType)
			if sink != tc.expected {
				t.Fatalf("mapSinkType(%q) = %q, want %q", tc.dataType, sink, tc.expected)
			}
		})
	}
}

func TestMapSinkTypeKeepsMySQLTinyint1Numeric(t *testing.T) {
	got := mapSinkType("tinyint(1)")
	if got != "TINYINT" {
		t.Fatalf("mapSinkType(%q) = %q, want %q", "tinyint(1)", got, "TINYINT")
	}
}
