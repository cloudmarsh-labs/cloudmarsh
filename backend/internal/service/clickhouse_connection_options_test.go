package service

import (
	"strings"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func TestParseClickHouseConnectionOptionsMapsJDBCAndGoTimeouts(t *testing.T) {
	options, err := parseClickHouseConnectionOptions("connection_timeout=60000\nsocket_timeout=30m\nsocket_keepalive=true")
	if err != nil {
		t.Fatalf("parseClickHouseConnectionOptions() error = %v", err)
	}

	if !options.hasDialTimeout || options.dialTimeout != time.Minute {
		t.Fatalf("dialTimeout = %v, has = %v; want 1m", options.dialTimeout, options.hasDialTimeout)
	}
	if !options.hasReadTimeout || options.readTimeout != 30*time.Minute {
		t.Fatalf("readTimeout = %v, has = %v; want 30m", options.readTimeout, options.hasReadTimeout)
	}
	if got := options.jdbcParams["connection_timeout"]; got != "60000" {
		t.Fatalf("jdbc connection_timeout = %q, want 60000", got)
	}
	if got := options.jdbcParams["socket_timeout"]; got != "1800000" {
		t.Fatalf("jdbc socket_timeout = %q, want 1800000", got)
	}
	if got := options.jdbcParams["socket_keepalive"]; got != "true" {
		t.Fatalf("jdbc socket_keepalive = %q, want true", got)
	}
}

func TestParseClickHouseConnectionOptionsSupportsAmpersandSyntax(t *testing.T) {
	options, err := parseClickHouseConnectionOptions("?dial_timeout=10s&read_timeout=20s")
	if err != nil {
		t.Fatalf("parseClickHouseConnectionOptions() error = %v", err)
	}

	if options.dialTimeout != 10*time.Second {
		t.Fatalf("dialTimeout = %v, want 10s", options.dialTimeout)
	}
	if options.readTimeout != 20*time.Second {
		t.Fatalf("readTimeout = %v, want 20s", options.readTimeout)
	}
	if got := options.jdbcParams["connection_timeout"]; got != "10000" {
		t.Fatalf("jdbc connection_timeout = %q, want 10000", got)
	}
	if got := options.jdbcParams["socket_timeout"]; got != "20000" {
		t.Fatalf("jdbc socket_timeout = %q, want 20000", got)
	}
}

func TestParseClickHouseConnectionOptionsRejectsUnsupportedOptions(t *testing.T) {
	_, err := parseClickHouseConnectionOptions("foo=bar")
	if err == nil {
		t.Fatal("parseClickHouseConnectionOptions() expected error")
	}
	if !strings.Contains(err.Error(), "暂不支持") {
		t.Fatalf("error = %q, want unsupported option message", err.Error())
	}
}

func TestBuildClickHouseSinkJDBCURLAppendsTimeoutParams(t *testing.T) {
	source := domain.SourceInstance{
		Type:              domain.SourceTypeClickHouse,
		Host:              "clickhouse.example",
		Port:              8123,
		ConnectionOptions: "connection_timeout=60000\nsocket_timeout=1800000\nsocket_keepalive=true",
	}

	got := buildClickHouseSinkJDBCURL(source, "analytics")

	for _, part := range []string{
		"jdbc:clickhouse://clickhouse.example:8123/analytics?",
		"compress=0",
		"decompress=0",
		"connection_timeout=60000",
		"socket_timeout=1800000",
		"socket_keepalive=true",
	} {
		if !strings.Contains(got, part) {
			t.Fatalf("buildClickHouseSinkJDBCURL() = %q, missing %q", got, part)
		}
	}
}

func TestBuildClickHouseJDBCURLAppendsTimeoutParams(t *testing.T) {
	source := domain.SourceInstance{
		Type:              domain.SourceTypeClickHouse,
		Host:              "clickhouse.example",
		Port:              8123,
		ConnectionOptions: "dial_timeout=10s\nread_timeout=20s",
	}

	got := buildClickHouseJDBCURL(source, "analytics")

	for _, part := range []string{
		"jdbc:clickhouse://clickhouse.example:8123/analytics?",
		"connection_timeout=10000",
		"socket_timeout=20000",
	} {
		if !strings.Contains(got, part) {
			t.Fatalf("buildClickHouseJDBCURL() = %q, missing %q", got, part)
		}
	}
}

func TestNewClickHouseSQLClientUsesSourceTimeoutOptions(t *testing.T) {
	source := domain.SourceInstance{
		Type:              domain.SourceTypeClickHouse,
		ConnectionOptions: "connection_timeout=60s\nsocket_timeout=30m",
	}

	client := newClickHouseSQLClient(source, "")

	if client.optionsErr != nil {
		t.Fatalf("newClickHouseSQLClient() optionsErr = %v", client.optionsErr)
	}
	if client.dialTimeout != time.Minute {
		t.Fatalf("dialTimeout = %v, want 1m", client.dialTimeout)
	}
	if client.readTimeout != 30*time.Minute {
		t.Fatalf("readTimeout = %v, want 30m", client.readTimeout)
	}
}

func TestClickHouseHTTPSJDBCURLEnablesTLS(t *testing.T) {
	source := domain.SourceInstance{
		Type:     domain.SourceTypeClickHouse,
		Protocol: string(domain.ClickHouseProtocolHTTPS),
		Host:     "clickhouse.example",
		Port:     8443,
	}

	for _, got := range []string{
		buildClickHouseJDBCURL(source, "analytics"),
		buildClickHouseSinkJDBCURL(source, "analytics"),
	} {
		if !strings.Contains(got, "ssl=true") {
			t.Fatalf("ClickHouse HTTPS JDBC URL = %q, want ssl=true", got)
		}
	}
}

func TestClickHouseTimeoutsForSourceUsesSourceConnectionOptions(t *testing.T) {
	source := domain.SourceInstance{
		Type:              domain.SourceTypeClickHouse,
		ConnectionOptions: "dial_timeout=15s\nread_timeout=45s",
	}

	dialTimeout, readTimeout, err := clickHouseTimeoutsForSource(source, 5*time.Second, 20*time.Second)
	if err != nil {
		t.Fatalf("clickHouseTimeoutsForSource() error = %v", err)
	}

	if dialTimeout != 15*time.Second {
		t.Fatalf("dialTimeout = %v, want 15s", dialTimeout)
	}
	if readTimeout != 45*time.Second {
		t.Fatalf("readTimeout = %v, want 45s", readTimeout)
	}
}

func TestNormalizeUpdateSourceInputKeepsClickHouseConnectionOptions(t *testing.T) {
	input, err := normalizeUpdateSourceInput(domain.SourceInstance{}, UpdateSourceInput{
		Name:              "ck",
		Type:              domain.SourceTypeClickHouse,
		Protocol:          string(domain.ClickHouseProtocolHTTP),
		Host:              "clickhouse.example",
		Port:              8123,
		DatabaseName:      "analytics",
		Username:          "default",
		ConnectionOptions: "socket_timeout=1800000&connection_timeout=60000",
	})
	if err != nil {
		t.Fatalf("normalizeUpdateSourceInput() error = %v", err)
	}

	if !strings.Contains(input.ConnectionOptions, "socket_timeout=1800000") ||
		!strings.Contains(input.ConnectionOptions, "connection_timeout=60000") {
		t.Fatalf("ConnectionOptions = %q, want normalized ClickHouse timeouts", input.ConnectionOptions)
	}
}
