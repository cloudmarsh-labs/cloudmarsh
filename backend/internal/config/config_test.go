package config

import "testing"

func TestLoadUsesHTTPTrinoDefaults(t *testing.T) {
	t.Setenv("TRINO_BASE_URL", "")
	t.Setenv("TRINO_JWT_PRIVATE_KEY_FILE", "")

	cfg := Load()
	if cfg.TrinoBaseURL != DefaultTrinoBaseURL {
		t.Fatalf("TrinoBaseURL = %q, want %q", cfg.TrinoBaseURL, DefaultTrinoBaseURL)
	}
	if cfg.TrinoJWTPrivateKeyFile != DefaultTrinoJWTPrivateKeyFile {
		t.Fatalf("TrinoJWTPrivateKeyFile = %q, want %q", cfg.TrinoJWTPrivateKeyFile, DefaultTrinoJWTPrivateKeyFile)
	}
}

func TestNormalizeTrinoBaseURLPreservesHTTPAndHTTPS(t *testing.T) {
	for _, test := range []struct {
		name string
		raw  string
		want string
	}{
		{name: "http", raw: "http://trino:8080/", want: "http://trino:8080"},
		{name: "https", raw: "HTTPS://trino.example:8443///", want: "https://trino.example:8443"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := normalizeTrinoBaseURL(test.raw); got != test.want {
				t.Fatalf("normalizeTrinoBaseURL(%q) = %q, want %q", test.raw, got, test.want)
			}
		})
	}
}
