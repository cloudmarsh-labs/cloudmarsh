package service

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestGrafanaEmbedServiceBuildsSignedURL(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(t.TempDir(), "grafana-private.pem")
	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privateKey),
	})
	if err := os.WriteFile(keyPath, keyPEM, 0o600); err != nil {
		t.Fatal(err)
	}

	cfg := config.Config{
		GrafanaBaseURL:           "https://svc-4279b5b7.example.invalid/",
		GrafanaDashboardUID:      "flink-cdc-lag",
		GrafanaDashboardSlug:     "flink-cdc-e695b0-e68dae-e581a5-e5bab7",
		GrafanaJWTIssuer:         "https://svc-034f3c9f.example.invalid",
		GrafanaJWTAudience:       "grafana",
		GrafanaJWTPrivateKeyFile: keyPath,
		GrafanaJWTTTLSeconds:     60,
		GrafanaJWTRole:           "Viewer",
		AppTimeZone:              "Asia/Shanghai",
	}
	service, err := NewGrafanaEmbedService(cfg)
	if err != nil {
		t.Fatal(err)
	}
	auth := AuthContext{
		User:              AuthUser{ID: "user-1", Username: "alice", DisplayName: "Alice"},
		CurrentTenantCode: "growth",
	}
	job := domain.SyncJob{ID: "job-1", Name: "growth-orders-cdc"}
	if got := normalizeGrafanaJobName("ods-mysql-sample-node_utilization_statistic-cdc"); got != "ods_mysql_sample_node_utilization_statistic_cdc" {
		t.Fatalf("normalizeGrafanaJobName() = %q", got)
	}

	embed, err := service.BuildURL(auth, job)
	if err != nil {
		t.Fatal(err)
	}
	parsedURL, err := url.Parse(embed.URL)
	if err != nil {
		t.Fatal(err)
	}
	if parsedURL.Host != "lakehouse-gf.example.invalid" {
		t.Fatalf("host = %q", parsedURL.Host)
	}
	if parsedURL.Path != "/d/flink-cdc-lag/flink-cdc-e695b0-e68dae-e581a5-e5bab7" {
		t.Fatalf("path = %q", parsedURL.Path)
	}
	if got := parsedURL.Query().Get("var-job_name"); got != "growth_orders_cdc" {
		t.Fatalf("var-job_name = %q", got)
	}
	if got := parsedURL.Query().Get("auth_token"); got == "" {
		t.Fatal("auth_token is empty")
	}
	if !strings.HasSuffix(parsedURL.RawQuery, "&kiosk") {
		t.Fatalf("raw query = %q, want trailing &kiosk", parsedURL.RawQuery)
	}
	if ttl := time.Until(embed.ExpiresAt); ttl < 50*time.Second || ttl > 70*time.Second {
		t.Fatalf("expires in %s, want about 60s", ttl)
	}

	parsedToken, err := jwt.ParseWithClaims(parsedURL.Query().Get("auth_token"), &grafanaJWTClaims{}, func(token *jwt.Token) (any, error) {
		return &privateKey.PublicKey, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	claims, ok := parsedToken.Claims.(*grafanaJWTClaims)
	if !ok {
		t.Fatal("unexpected claims type")
	}
	if claims.Subject != "user-1" {
		t.Fatalf("sub = %q", claims.Subject)
	}
	if claims.Email != "alice@lakehouse.local" {
		t.Fatalf("email = %q", claims.Email)
	}
	if claims.Name != "Alice" {
		t.Fatalf("name = %q", claims.Name)
	}
	if claims.PreferredUsername != "alice" {
		t.Fatalf("preferred_username = %q", claims.PreferredUsername)
	}
	if claims.Role != "Viewer" {
		t.Fatalf("role = %q", claims.Role)
	}
	if claims.Tenant != "growth" {
		t.Fatalf("tenant = %q", claims.Tenant)
	}
	if claims.Issuer != "https://svc-034f3c9f.example.invalid" {
		t.Fatalf("iss = %q", claims.Issuer)
	}
	if len(claims.Audience) != 1 || claims.Audience[0] != "grafana" {
		t.Fatalf("aud = %#v", claims.Audience)
	}
}

func TestGrafanaEmbedServiceDisabledWithoutKey(t *testing.T) {
	service, err := NewGrafanaEmbedService(config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if service.Enabled() {
		t.Fatal("service should be disabled without a private key")
	}
	if _, err := service.BuildURL(AuthContext{}, domain.SyncJob{}); err == nil {
		t.Fatal("BuildURL should fail when disabled")
	}
}

func TestGrafanaEmbedServiceMissingKeyFileStaysDisabled(t *testing.T) {
	service, err := NewGrafanaEmbedService(config.Config{
		GrafanaBaseURL:           "https://svc-4279b5b7.example.invalid",
		GrafanaJWTPrivateKeyFile: filepath.Join(t.TempDir(), "missing.pem"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if service.Enabled() {
		t.Fatal("service should stay disabled when the secret is not mounted yet")
	}
}
