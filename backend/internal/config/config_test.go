package config

import (
	"strings"
	"testing"
)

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

func TestLoadFlinkArtifactModesAndDorisDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example.invalid/lakehouse")
	t.Setenv("FLINK_ARTIFACT_MODE", "image")
	t.Setenv("FLINK_JARS_PVC", "stale-user-setting")
	t.Setenv("DORIS_DRIVER_JAR_URL", "")
	t.Setenv("DORIS_FLINK_CONNECTOR_JAR_URL", "")
	image := Load()
	if image.FlinkArtifactMode != "image" || image.FlinkJarsPVC != "" {
		t.Fatalf("image-mode config = mode %q, PVC %q; want image with no PVC", image.FlinkArtifactMode, image.FlinkJarsPVC)
	}
	if image.DorisDriverJarURL != "local:///opt/flink/lib/mysql-connector-j.jar" || image.DorisFlinkConnectorJarURL != "local:///opt/flink/lib/flink-doris-connector.jar" {
		t.Fatalf("Doris image-mode URLs = driver %q connector %q", image.DorisDriverJarURL, image.DorisFlinkConnectorJarURL)
	}
	for name, value := range map[string]string{
		"runner": image.FlinkRunnerJarURL, "iceberg": image.IcebergRuntimeJarURL,
		"mysql": image.MySQLDriverJarURL, "postgresql": image.PostgreSQLDriverJarURL,
		"clickhouse-driver": image.ClickHouseDriverJarURL, "clickhouse-connector": image.ClickHouseFlinkJarURL,
		"jdbc": image.FlinkJDBCConnectorJarURL, "kafka": image.FlinkKafkaConnectorJarURL,
		"mysql-cdc": image.FlinkMySQLCDCJarURL, "cdc-dist": image.FlinkCDCDistJarURL,
		"cdc-mysql": image.FlinkCDCPipelineMySQLJarURL, "cdc-iceberg": image.FlinkCDCPipelineIcebergJarURL,
		"s3-plugin": image.S3PrestoPluginJarURL,
	} {
		if !strings.HasPrefix(value, "local:///opt/flink/") {
			t.Fatalf("image-mode %s artifact URL = %q, want runtime image path", name, value)
		}
	}

	t.Setenv("FLINK_ARTIFACT_MODE", "pvc")
	t.Setenv("FLINK_JARS_PVC", "flink-jars-pvc")
	pvc := Load()
	if pvc.FlinkArtifactMode != "pvc" || pvc.FlinkJarsPVC != "flink-jars-pvc" {
		t.Fatalf("pvc-mode config = mode %q, PVC %q", pvc.FlinkArtifactMode, pvc.FlinkJarsPVC)
	}
}

func TestPaimonConfigRequiresExplicitRuntimeArtifacts(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("DB_DSN", "")
	t.Setenv("DB_HOST", "127.0.0.1")
	t.Setenv("PAIMON_SOURCE_JAR_PATH", "")
	t.Setenv("PAIMON_ADAPTER_RUNNER_JAR_URL", "")
	t.Setenv("PAIMON_ADAPTER_ENTRY_CLASS", "")

	cfg := Load()
	if cfg.PaimonToIceberg.SourceJarPath != "" {
		t.Fatalf("default Paimon source jar = %q, want empty because the stock runtime does not include it", cfg.PaimonToIceberg.SourceJarPath)
	}
	if cfg.PaimonToIceberg.AdapterRunnerJarURL != "" || cfg.PaimonToIceberg.AdapterEntryClass != "" {
		t.Fatalf("default Paimon adapter = %#v, want no fabricated runner", cfg.PaimonToIceberg)
	}
	if cfg.PaimonToIceberg.IcebergJarPath != "/opt/flink/lib/iceberg-flink-runtime.jar" {
		t.Fatalf("default Paimon Iceberg jar = %q, want runtime image path", cfg.PaimonToIceberg.IcebergJarPath)
	}

	t.Setenv("PAIMON_SOURCE_JAR_PATH", "/mounted/paimon/paimon-connector.jar")
	t.Setenv("PAIMON_ADAPTER_RUNNER_JAR_URL", "local:///opt/flink/lib/paimon-adapter.jar")
	t.Setenv("PAIMON_ADAPTER_ENTRY_CLASS", "com.example.PaimonRunner")
	configured := Load()
	if configured.PaimonToIceberg.SourceJarPath != "/mounted/paimon/paimon-connector.jar" ||
		configured.PaimonToIceberg.AdapterRunnerJarURL != "local:///opt/flink/lib/paimon-adapter.jar" ||
		configured.PaimonToIceberg.AdapterEntryClass != "com.example.PaimonRunner" {
		t.Fatalf("configured Paimon settings = %#v", configured.PaimonToIceberg)
	}
}

func TestLoadKubernetesNodePortEndpointForVisibleBlobServerAddresses(t *testing.T) {
	t.Setenv("K8S_NODE_PORT_ENDPOINT", "http://192.0.2.10/")
	t.Setenv("K8S_UPLOAD_BASE_URL", "http://192.0.2.10:32363/")
	cfg := Load()
	if cfg.KubernetesNodePortEndpoint != "http://192.0.2.10" || cfg.KubernetesUploadBaseURL != "http://192.0.2.10:32363" {
		t.Fatalf("node-port config = endpoint %q upload base %q", cfg.KubernetesNodePortEndpoint, cfg.KubernetesUploadBaseURL)
	}
}
