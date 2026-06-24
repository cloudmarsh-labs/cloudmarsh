package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func TestStableTableIDKeepsShortIDsReadable(t *testing.T) {
	id := stableTableID("src-123", "orders")
	if id != "src-123-orders" {
		t.Fatalf("stableTableID() = %q, want %q", id, "src-123-orders")
	}
}

func TestStableTableIDHashesLongTableNames(t *testing.T) {
	tableName := strings.Repeat("very_long_clickhouse_table_name_", 5)
	id := stableTableID("src-1777276247218823541", tableName)
	if len(id) > 64 {
		t.Fatalf("stableTableID() length = %d, want <= 64: %q", len(id), id)
	}
	if id != stableTableID("src-1777276247218823541", tableName) {
		t.Fatalf("stableTableID() is not stable for long table names")
	}
}

func TestStableTableIDForDatabaseKeepsDefaultDatabaseCompatible(t *testing.T) {
	got := stableTableIDForDatabase("src-123", "sample", "sample", "orders")
	if got != "src-123-orders" {
		t.Fatalf("stableTableIDForDatabase() = %q, want legacy id", got)
	}
}

func TestStableTableIDForDatabaseIncludesNonDefaultDatabase(t *testing.T) {
	got := stableTableIDForDatabase("src-123", "sample", "ops_report", "orders")
	if got == "src-123-orders" {
		t.Fatalf("stableTableIDForDatabase() should not reuse legacy id for non-default database")
	}
	if !strings.HasPrefix(got, "src-123-ops_report-orders-") {
		t.Fatalf("stableTableIDForDatabase() = %q, want readable database-qualified id with hash", got)
	}
}

func TestClickHouseProbeContextHidesDeadlineAndKeepsCancellation(t *testing.T) {
	parent, cancel := context.WithTimeout(context.Background(), time.Minute)
	wrapped := clickHouseProbeContext(parent)
	if _, ok := wrapped.Deadline(); ok {
		t.Fatal("clickHouseProbeContext() should hide deadlines from clickhouse-go")
	}

	cancel()
	select {
	case <-wrapped.Done():
	default:
		t.Fatal("clickHouseProbeContext() should preserve parent cancellation")
	}
}

func TestMergeDiscoveredTableSamplesKeepsTablesSeenOnOnlyOneClickHouseNode(t *testing.T) {
	samples := [][]domain.SourceTable{
		{
			{
				ID:           "src-local",
				DatabaseName: "default",
				TableName:    "ads_traffic_data_ninght_high_mf_local",
				Columns: []domain.SourceColumn{
					{Name: "ts", DataType: "DateTime"},
				},
			},
		},
		{
			{
				ID:           "src-local",
				DatabaseName: "default",
				TableName:    "ads_traffic_data_ninght_high_mf_local",
				Columns: []domain.SourceColumn{
					{Name: "ts", DataType: "DateTime"},
				},
			},
			{
				ID:           "src-distributed",
				DatabaseName: "default",
				TableName:    "ads_traffic_data_ninght_high_mf",
				Columns: []domain.SourceColumn{
					{Name: "ts", DataType: "DateTime"},
				},
			},
		},
	}

	tables := mergeDiscoveredTableSamples(samples)
	if len(tables) != 2 {
		t.Fatalf("mergeDiscoveredTableSamples() returned %d tables, want 2: %#v", len(tables), tables)
	}
	names := []string{tables[0].TableName, tables[1].TableName}
	if !sameStringSlice(names, []string{"ads_traffic_data_ninght_high_mf", "ads_traffic_data_ninght_high_mf_local"}) {
		t.Fatalf("mergeDiscoveredTableSamples() names = %#v", names)
	}
}
