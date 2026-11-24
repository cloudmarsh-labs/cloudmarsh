package service

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/config"
)

func TestTrinoQueryServiceQueriesPagesWithCurrentUser(t *testing.T) {
	key := newTestRSAKey(t)
	keyPath := writeTestPrivateKey(t, key)
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		if request.Header.Get("X-Trino-User") != "alice@tenant-1" {
			t.Fatalf("X-Trino-User = %q, want alice@tenant-1", request.Header.Get("X-Trino-User"))
		}
		if request.Header.Get("Authorization") == "" {
			t.Fatal("Authorization header is empty")
		}
		if request.Method == http.MethodPost {
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(`{"id":"query-1","nextUri":"` + "http://" + request.Host + `/next","columns":[{"name":"order_id","type":"varchar"}],"data":[["one"]]}`))
			return
		}
		if request.Method == http.MethodGet && request.URL.Path == "/next" {
			writer.Header().Set("Content-Type", "application/json")
			_, _ = writer.Write([]byte(`{"id":"query-1","columns":[{"name":"order_id","type":"varchar"}],"data":[["two"]],"stats":{"state":"FINISHED"}}`))
			return
		}
		http.NotFound(writer, request)
	}))
	defer server.Close()

	auth := NewAuthService(nil, config.Config{
		TrinoJWTIssuer:           "lakehouse-platform",
		TrinoJWTAudience:         "trino",
		TrinoJWTPrivateKeyFile:   keyPath,
		TrinoJWTTTLSeconds:       900,
		TrinoJWTKeyID:            "test",
		TrinoSuperAdminPrincipal: "admin",
	})
	service := NewTrinoQueryService(config.Config{
		TrinoBaseURL:             server.URL,
		TrinoQueryTimeoutSeconds: 5,
		TrinoQueryMaxRows:        10,
		TrinoQueryReadOnly:       true,
		TrinoJWTIssuer:           "lakehouse-platform",
		TrinoJWTAudience:         "trino",
		TrinoJWTPrivateKeyFile:   keyPath,
		TrinoJWTTTLSeconds:       900,
		TrinoJWTKeyID:            "test",
		TrinoSuperAdminPrincipal: "admin",
	}, auth)
	result, err := service.Query(context.Background(), AuthContext{User: AuthUser{Username: "alice"}, CurrentTenantID: "tenant-1"}, TrinoQueryInput{SQL: "SELECT 1", Catalog: "lakehouse"})
	if err != nil {
		t.Fatalf("Query() error = %v", err)
	}
	if result.QueryID != "query-1" || len(result.Rows) != 2 || result.Rows[1][0] != "two" || requests != 2 {
		t.Fatalf("Query() result = %#v, requests = %d", result, requests)
	}
}

func TestIsReadOnlyTrinoSQL(t *testing.T) {
	for _, test := range []struct {
		sql  string
		want bool
	}{
		{sql: "-- comment\n SELECT 1", want: true},
		{sql: "/* comment */ SHOW TABLES", want: true},
		{sql: "INSERT INTO x VALUES (1)", want: false},
		{sql: "WITH x AS (SELECT 1) SELECT * FROM x", want: true},
		{sql: "WITH x AS (SELECT 1) INSERT INTO target SELECT * FROM x", want: false},
		{sql: "WITH x AS (SELECT 1) DELETE FROM target", want: false},
		{sql: "WITH x AS (SELECT 1) UPDATE target SET x = 1", want: false},
		{sql: "WITH x AS (SELECT 1) CREATE TABLE target AS SELECT * FROM x", want: false},
		{sql: "EXPLAIN SELECT 1", want: true},
		{sql: "EXPLAIN ANALYZE SELECT 1", want: false},
		{sql: "USE lakehouse", want: false},
		{sql: "SELECT 1; DROP TABLE lakehouse.ods.t", want: false},
		{sql: "SELECT '; DROP TABLE t'", want: true},
		{sql: "SELECT 1; -- trailing comment", want: true},
		{sql: "/* unterminated SELECT 1", want: false},
		{sql: "SHOW CREATE TABLE lakehouse.ods.t", want: true},
		{sql: "", want: false},
	} {
		if got := isReadOnlyTrinoSQL(test.sql); got != test.want {
			t.Errorf("isReadOnlyTrinoSQL(%q) = %v, want %v", test.sql, got, test.want)
		}
	}
}

func TestNormalizeTrinoSQL(t *testing.T) {
	for _, test := range []struct {
		input string
		want  string
	}{
		{input: "SELECT 1;", want: "SELECT 1"},
		{input: "SELECT 1;;\n", want: "SELECT 1"},
		{input: "  SELECT ';'  ", want: "SELECT ';'"},
		{input: " ; ", want: ""},
	} {
		if got := normalizeTrinoSQL(test.input); got != test.want {
			t.Errorf("normalizeTrinoSQL(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestStatementEndpointSupportsHTTPAndHTTPS(t *testing.T) {
	for _, test := range []struct {
		name    string
		baseURL string
		want    string
	}{
		{name: "http", baseURL: "http://trino:8080", want: "http://trino:8080/v1/statement"},
		{name: "https", baseURL: "https://trino.example:8443/", want: "https://trino.example:8443/v1/statement"},
		{name: "existing endpoint", baseURL: "HTTP://trino:8080/v1/statement", want: "http://trino:8080/v1/statement"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := statementEndpoint(test.baseURL)
			if err != nil {
				t.Fatalf("statementEndpoint(%q) error = %v", test.baseURL, err)
			}
			if got != test.want {
				t.Fatalf("statementEndpoint(%q) = %q, want %q", test.baseURL, got, test.want)
			}
		})
	}
}

func TestStatementEndpointRejectsUnsupportedProtocol(t *testing.T) {
	for _, baseURL := range []string{"ftp://trino:21", "trino:8080", "http:///missing-host"} {
		t.Run(baseURL, func(t *testing.T) {
			if _, err := statementEndpoint(baseURL); err == nil {
				t.Fatalf("statementEndpoint(%q) error = nil", baseURL)
			}
		})
	}
}

func TestTrinoQueryValidatesProtocolBeforeReadingJWTKey(t *testing.T) {
	auth := NewAuthService(nil, config.Config{TrinoJWTPrivateKeyFile: t.TempDir() + "/missing.pem"})
	service := NewTrinoQueryService(config.Config{
		TrinoBaseURL:       "ftp://trino:21",
		TrinoQueryReadOnly: true,
	}, auth)

	_, err := service.Query(context.Background(), AuthContext{User: AuthUser{Username: "alice"}, CurrentTenantID: "tenant-1"}, TrinoQueryInput{SQL: "SELECT 1"})
	if err == nil || !strings.Contains(err.Error(), "TRINO_BASE_URL 只支持 http 或 https") {
		t.Fatalf("Query() error = %v, want protocol validation error", err)
	}
}

func TestRequiredTrinoPermissions(t *testing.T) {
	tests := []struct {
		name    string
		sql     string
		input   TrinoQueryInput
		want    []string
		wantErr string
	}{
		{name: "select table", sql: "SELECT * FROM lakehouse.ods.orders", want: []string{"select:ods.orders"}},
		{name: "wildcard schema", sql: "SELECT * FROM ods.orders", input: TrinoQueryInput{Catalog: "lakehouse", Schema: "ods"}, want: []string{"select:ods.orders"}},
		{name: "insert target and source", sql: "INSERT INTO lakehouse.ods.out SELECT * FROM lakehouse.ods.in", want: []string{"insert:ods.out", "select:ods.in"}},
		{name: "update target", sql: "UPDATE lakehouse.ods.orders SET id = 1", want: []string{"update:ods.orders"}},
		{name: "delete target", sql: "DELETE FROM lakehouse.ods.orders WHERE id = 1", want: []string{"delete:ods.orders"}},
		{name: "drop target", sql: "DROP TABLE lakehouse.ods.orders", want: []string{"drop:ods.orders"}},
		{name: "with insert is mutation", sql: "WITH src AS (SELECT * FROM lakehouse.ods.in) INSERT INTO lakehouse.ods.out SELECT * FROM src", want: []string{"insert:ods.out", "select:ods.in"}},
		{name: "other catalog rejected", sql: "SELECT * FROM other.ods.orders", wantErr: "只允许访问 Trino Catalog lakehouse"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := requiredTrinoPermissions(tt.sql, tt.input, "lakehouse")
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Fatalf("error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("requiredTrinoPermissions() error = %v", err)
			}
			gotKeys := make([]string, 0, len(got))
			for _, privilege := range got {
				gotKeys = append(gotKeys, string(privilege.Action)+":"+privilege.Reference.Database+"."+privilege.Reference.Table)
			}
			if strings.Join(gotKeys, ",") != strings.Join(tt.want, ",") {
				t.Fatalf("permissions = %v, want %v", gotKeys, tt.want)
			}
		})
	}
}

func newTestRSAKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	return key
}

func writeTestPrivateKey(t *testing.T, key *rsa.PrivateKey) string {
	t.Helper()
	encoded := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	path := t.TempDir() + "/private.pem"
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if !strings.Contains(string(encoded), "BEGIN RSA PRIVATE KEY") {
		t.Fatal("test private key was not encoded")
	}
	return path
}
