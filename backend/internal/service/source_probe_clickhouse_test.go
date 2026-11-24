package service

import (
	"testing"

	clickhouse "github.com/ClickHouse/clickhouse-go/v2"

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

func TestClickHouseProtocolCandidatesDefaultToHTTP(t *testing.T) {
	probe := clickHouseSourceProbe{source: domain.SourceInstance{
		Type: domain.SourceTypeClickHouse,
		Host: "clickhouse",
		Port: 8123,
	}}

	got := probe.protocolCandidates()
	if len(got) != 1 || got[0] != clickhouse.HTTP {
		t.Fatalf("protocolCandidates() = %#v, want [HTTP]", got)
	}
}

func TestClickHouseProtocolCandidatesKeepNativeExplicit(t *testing.T) {
	probe := clickHouseSourceProbe{source: domain.SourceInstance{
		Type:     domain.SourceTypeClickHouse,
		Protocol: string(domain.ClickHouseProtocolNative),
		Host:     "clickhouse",
		Port:     9000,
	}}

	got := probe.protocolCandidates()
	if len(got) != 1 || got[0] != clickhouse.Native {
		t.Fatalf("protocolCandidates() = %#v, want [Native]", got)
	}
}

func TestClickHouseHTTPSUsesTLSWithoutInferringNative(t *testing.T) {
	probe := clickHouseSourceProbe{source: domain.SourceInstance{
		Type:     domain.SourceTypeClickHouse,
		Protocol: string(domain.ClickHouseProtocolHTTPS),
		Host:     "clickhouse",
		Port:     8443,
	}}

	if got := probe.protocolCandidates(); len(got) != 1 || got[0] != clickhouse.HTTP {
		t.Fatalf("protocolCandidates() = %#v, want [HTTP] for HTTPS", got)
	}
	if got := probe.tlsConfig(clickhouse.HTTP); got == nil {
		t.Fatal("tlsConfig(HTTP) = nil for HTTPS source")
	}
}
