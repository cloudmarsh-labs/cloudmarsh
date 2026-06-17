package mongodb

import (
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestParseConnectionURIKeepsReplicaSetOptions(t *testing.T) {
	parsed, err := ParseConnectionURI("mongodb://readonly:XD0wnc%40bATha8nS9@dds-a.example.com:3717,dds-b.example.com:3717/admin?replicaSet=mgset-87256647&authMechanism=SCRAM-SHA-1")
	if err != nil {
		t.Fatalf("ParseConnectionURI() error = %v", err)
	}

	if parsed.Scheme != "mongodb" {
		t.Fatalf("scheme = %q, want mongodb", parsed.Scheme)
	}
	if parsed.Hosts != "dds-a.example.com:3717,dds-b.example.com:3717" {
		t.Fatalf("hosts = %q", parsed.Hosts)
	}
	if parsed.Username != "readonly" {
		t.Fatalf("username = %q", parsed.Username)
	}
	if parsed.Password != "XD0wnc@bATha8nS9" {
		t.Fatalf("password = %q", parsed.Password)
	}
	if parsed.DatabaseNameHint != "admin" {
		t.Fatalf("database hint = %q", parsed.DatabaseNameHint)
	}
	for _, want := range []string{
		"authMechanism=SCRAM-SHA-1",
		"authSource=admin",
		"replicaSet=mgset-87256647",
	} {
		if !containsOption(parsed.ConnectionOptions, want) {
			t.Fatalf("connection options = %q, missing %q", parsed.ConnectionOptions, want)
		}
	}
}

func TestBuildConnectionURIAddsSlashBeforeQueryOptions(t *testing.T) {
	uri := BuildConnectionURI(domain.SourceInstance{
		Type:              domain.SourceTypeMongoDB,
		Protocol:          "mongodb",
		Host:              "dds-a.example.com:3717,dds-b.example.com:3717",
		Username:          "readonly",
		Password:          "secret",
		DatabaseName:      "sample",
		ConnectionOptions: "authSource=admin&replicaSet=mgset-87256647&authMechanism=SCRAM-SHA-1",
	})

	if !strings.Contains(uri, "/?") {
		t.Fatalf("BuildConnectionURI() = %q, want slash before query options", uri)
	}
	if strings.Contains(uri, ".com:3717?") {
		t.Fatalf("BuildConnectionURI() = %q, query options must not follow hosts directly", uri)
	}
}

func containsOption(options string, want string) bool {
	return strings.Contains(options, want)
}
