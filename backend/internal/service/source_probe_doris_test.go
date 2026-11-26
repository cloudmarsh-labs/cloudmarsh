package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestDorisStreamLoadBootstrapProbeUsesFEHTTPPort(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/bootstrap" {
			t.Errorf("Doris FE bootstrap request = %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"msg":"success"}`))
	}))
	defer server.Close()
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	source := domain.SourceInstance{
		Type:               domain.SourceTypeDoris,
		Host:               parsed.Hostname(),
		StreamLoadHTTPPort: mustPort(t, parsed.Port()),
	}
	if err := probeDorisStreamLoad(context.Background(), source); err != nil {
		t.Fatalf("probeDorisStreamLoad() error = %v", err)
	}
}

func TestDorisStreamLoadBootstrapProbeReportsHTTPFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	parsed, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	source := domain.SourceInstance{
		Type:               domain.SourceTypeDoris,
		Host:               parsed.Hostname(),
		StreamLoadHTTPPort: mustPort(t, parsed.Port()),
	}
	err = probeDorisStreamLoad(context.Background(), source)
	if err == nil || !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "Stream Load HTTP") {
		t.Fatalf("probeDorisStreamLoad() error = %v, want actionable 401 error", err)
	}
}

func TestDorisStreamLoadBootstrapURLCarriesIPv6AndConfiguredPort(t *testing.T) {
	endpoint, err := dorisStreamLoadBootstrapURL(domain.SourceInstance{
		Type:               domain.SourceTypeDoris,
		Host:               "[fd00::10]",
		StreamLoadHTTPPort: 18030,
	})
	if err != nil {
		t.Fatalf("dorisStreamLoadBootstrapURL() error = %v", err)
	}
	if endpoint != "http://[fd00::10]:18030/api/bootstrap" {
		t.Fatalf("Doris FE bootstrap endpoint = %q", endpoint)
	}
}

func mustPort(t *testing.T, value string) int {
	t.Helper()
	port := 0
	if _, err := fmt.Sscan(value, &port); err != nil || port < 1 || port > 65535 {
		t.Fatalf("invalid test HTTP port %q", value)
	}
	return port
}
