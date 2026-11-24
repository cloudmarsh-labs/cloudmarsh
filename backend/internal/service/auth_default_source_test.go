package service

import (
	"testing"
	"time"
)

func TestDefaultClickHouseSourceUsesBundledServiceDefaults(t *testing.T) {
	for _, key := range []string{
		"DEFAULT_CLICKHOUSE_SOURCE_HOST",
		"DEFAULT_CLICKHOUSE_SOURCE_PORT",
		"DEFAULT_CLICKHOUSE_SOURCE_PROTOCOL",
		"DEFAULT_CLICKHOUSE_SOURCE_DATABASE",
		"DEFAULT_CLICKHOUSE_SOURCE_USERNAME",
		"DEFAULT_CLICKHOUSE_SOURCE_PASSWORD",
		"DEFAULT_CLICKHOUSE_SOURCE_NAME",
	} {
		t.Setenv(key, "")
	}
	source := defaultClickHouseSource(time.Unix(123, 0))
	if source.ID != "source-default-clickhouse" || string(source.Type) != "clickhouse" {
		t.Fatalf("unexpected default source identity: %+v", source)
	}
	if source.Host != "clickhouse-lakehouse-clickhouse" || source.Port != 8123 {
		t.Fatalf("unexpected bundled ClickHouse endpoint: %s:%d", source.Host, source.Port)
	}
	if source.DatabaseName != "default" || source.Username != "default" || source.Password != "" {
		t.Fatalf("unexpected bundled ClickHouse credentials/database: %+v", source)
	}
	if source.Protocol != "http" || source.ResourceScope != "platform_internal" || source.TenantID != "tenant-platform" {
		t.Fatalf("unexpected source scope/protocol: %+v", source)
	}
	if len(source.DiscoveredDatabases) != 1 || source.DiscoveredDatabases[0] != "default" {
		t.Fatalf("unexpected default databases: %+v", source.DiscoveredDatabases)
	}
}

func TestDefaultClickHouseSourceHonorsOverrides(t *testing.T) {
	t.Setenv("DEFAULT_CLICKHOUSE_SOURCE_HOST", "clickhouse.example.internal")
	t.Setenv("DEFAULT_CLICKHOUSE_SOURCE_PORT", "9440")
	t.Setenv("DEFAULT_CLICKHOUSE_SOURCE_PROTOCOL", "native")
	t.Setenv("DEFAULT_CLICKHOUSE_SOURCE_DATABASE", "analytics")
	t.Setenv("DEFAULT_CLICKHOUSE_SOURCE_USERNAME", "lakehouse")
	t.Setenv("DEFAULT_CLICKHOUSE_SOURCE_PASSWORD", "secret")
	t.Setenv("DEFAULT_CLICKHOUSE_SOURCE_NAME", "Analytics ClickHouse")

	source := defaultClickHouseSource(time.Unix(123, 0))
	if source.Host != "clickhouse.example.internal" || source.Port != 9440 || source.Protocol != "native" {
		t.Fatalf("endpoint overrides were not applied: %+v", source)
	}
	if source.Name != "Analytics ClickHouse" || source.DatabaseName != "analytics" || source.Username != "lakehouse" || source.Password != "secret" {
		t.Fatalf("credential overrides were not applied: %+v", source)
	}
}
