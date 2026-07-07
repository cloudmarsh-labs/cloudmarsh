package service

import (
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestClickHouseSourceProbeSystemTableUsesClusterMacroForPlatformInternalSource(t *testing.T) {
	source := domain.SourceInstance{
		Type:          domain.SourceTypeClickHouse,
		ResourceScope: domain.ResourceScopePlatformInternal,
	}

	got := clickHouseSourceProbeSystemTable(source, "tables")

	if got != "clusterAllReplicas('{cluster}', system.tables)" {
		t.Fatalf("clickHouseSourceProbeSystemTable() = %q, want cluster macro", got)
	}
}

func TestClickHouseSourceProbeSystemTableKeepsLocalSystemTableForTenantPrivateSource(t *testing.T) {
	source := domain.SourceInstance{
		Type:          domain.SourceTypeClickHouse,
		ResourceScope: domain.ResourceScopeTenantPrivate,
	}

	got := clickHouseSourceProbeSystemTable(source, "columns")

	if got != "system.columns" {
		t.Fatalf("clickHouseSourceProbeSystemTable() = %q, want local system table for tenant private ClickHouse", got)
	}
}
