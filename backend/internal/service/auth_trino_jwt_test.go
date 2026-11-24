package service

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"os"
	"strings"
	"testing"

	"github.com/golang-jwt/jwt/v5"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestTrinoTokenAndJWKSUseTheSameKey(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	keyFile := t.TempDir() + "/private.pem"
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if err := os.WriteFile(keyFile, keyPEM, 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}

	auth := NewAuthService(nil, config.Config{
		TrinoJWTIssuer:           "lakehouse-platform",
		TrinoJWTAudience:         "trino",
		TrinoJWTPrivateKeyFile:   keyFile,
		TrinoJWTTTLSeconds:       900,
		TrinoJWTKeyID:            "trino-test",
		TrinoSuperAdminPrincipal: "admin",
	})
	ctx := AuthContext{
		User:              AuthUser{ID: "usr-1", Username: "user-251ceadf@example.invalid"},
		GlobalRole:        domain.GlobalRoleSuperAdmin,
		CurrentTenantID:   "tenant-1",
		CurrentTenantCode: "growth",
	}

	tokenResult, err := auth.IssueTrinoToken(ctx)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	parsed, err := jwt.ParseWithClaims(tokenResult.AccessToken, &TrinoJWTClaims{}, func(token *jwt.Token) (any, error) {
		if token.Header["kid"] != "trino-test" {
			t.Fatalf("unexpected kid: %v", token.Header["kid"])
		}
		return &key.PublicKey, nil
	})
	if err != nil {
		t.Fatalf("parse token: %v", err)
	}
	claims, ok := parsed.Claims.(*TrinoJWTClaims)
	if !ok || claims.Subject != "admin" || claims.Issuer != "lakehouse-platform" || len(claims.Audience) != 1 || claims.Audience[0] != "trino" {
		t.Fatalf("unexpected claims: %#v", parsed.Claims)
	}

	encoded, err := auth.TrinoJWKS()
	if err != nil {
		t.Fatalf("build jwks: %v", err)
	}
	var jwks trinoJWKSet
	if err := json.Unmarshal(encoded, &jwks); err != nil {
		t.Fatalf("decode jwks: %v", err)
	}
	if len(jwks.Keys) != 1 || jwks.Keys[0].Kid != "trino-test" || jwks.Keys[0].Alg != "RS256" {
		t.Fatalf("unexpected jwks: %#v", jwks)
	}
	if got := base64.RawURLEncoding.EncodeToString(key.N.Bytes()); got != jwks.Keys[0].N {
		t.Fatalf("jwks modulus mismatch")
	}
	if got := base64.RawURLEncoding.EncodeToString(uintBytes(key.E)); got != jwks.Keys[0].E {
		t.Fatalf("jwks exponent mismatch")
	}
}

func TestTrinoTokenScopesOrdinaryUserToTenant(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	keyFile := t.TempDir() + "/private.pem"
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	if err := os.WriteFile(keyFile, keyPEM, 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	auth := NewAuthService(nil, config.Config{
		TrinoJWTIssuer:           "lakehouse-platform",
		TrinoJWTAudience:         "trino",
		TrinoJWTPrivateKeyFile:   keyFile,
		TrinoJWTTTLSeconds:       900,
		TrinoJWTKeyID:            "trino-test",
		TrinoSuperAdminPrincipal: "admin",
	})
	result, err := auth.IssueTrinoToken(AuthContext{
		User:            AuthUser{Username: "alice"},
		CurrentTenantID: "tenant-growth",
	})
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	claims := &TrinoJWTClaims{}
	if _, err := jwt.ParseWithClaims(result.AccessToken, claims, func(token *jwt.Token) (any, error) {
		return &key.PublicKey, nil
	}); err != nil {
		t.Fatalf("parse token: %v", err)
	}
	if claims.Subject != "alice@tenant-growth" {
		t.Fatalf("subject = %q, want tenant-scoped principal", claims.Subject)
	}
}

func TestIssueTrinoTokenReportsMissingPrivateKeyPath(t *testing.T) {
	auth := NewAuthService(nil, config.Config{
		TrinoJWTPrivateKeyFile:   t.TempDir() + "/missing/private.pem",
		TrinoJWTTTLSeconds:       900,
		TrinoJWTIssuer:           "lakehouse-platform",
		TrinoJWTAudience:         "trino",
		TrinoJWTKeyID:            "trino-test",
		TrinoSuperAdminPrincipal: "admin",
	})

	_, err := auth.IssueTrinoToken(AuthContext{
		User:            AuthUser{Username: "alice"},
		CurrentTenantID: "tenant-growth",
	})
	if err == nil {
		t.Fatal("IssueTrinoToken() error = nil, want missing private key error")
	}
	message := err.Error()
	for _, want := range []string{"read trino jwt private key: open", "no such file or directory", "lakehouse-trino-jwt"} {
		if !strings.Contains(message, want) {
			t.Fatalf("IssueTrinoToken() error = %q, want substring %q", message, want)
		}
	}
}
