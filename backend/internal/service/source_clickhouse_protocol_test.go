package service

import (
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestNormalizeSourceProtocolDefaultsClickHouseToHTTP(t *testing.T) {
	if got := normalizeSourceProtocol(domain.SourceTypeClickHouse, ""); got != string(domain.ClickHouseProtocolHTTP) {
		t.Fatalf("normalizeSourceProtocol(empty) = %q, want http", got)
	}
	if got := normalizeSourceProtocol(domain.SourceTypeClickHouse, "  HTTP "); got != string(domain.ClickHouseProtocolHTTP) {
		t.Fatalf("normalizeSourceProtocol(HTTP) = %q, want http", got)
	}
}

func TestNormalizeSourceProtocolAcceptsHTTPS(t *testing.T) {
	if got := normalizeSourceProtocol(domain.SourceTypeClickHouse, " HTTPS "); got != string(domain.ClickHouseProtocolHTTPS) {
		t.Fatalf("normalizeSourceProtocol(HTTPS) = %q, want https", got)
	}
}
