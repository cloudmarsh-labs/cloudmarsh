package service

import (
	"context"
	"strings"
	"testing"
	"time"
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
