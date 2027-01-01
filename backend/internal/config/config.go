package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
)

const (
	DefaultTrinoJWTPrivateKeyFile = "/etc/lakehouse/trino-jwt/private.pem"
	DefaultTrinoBaseURL           = "http://trino:8080"
)

type Config struct {
	Port                                 int
	DatabaseDSN                          string
	JWTSecret                            string
	JWTIssuer                            string
	JWTExpireHours                       int
	AgentAuthClientID                    string
	AgentAuthClientSecret                string
	AgentAuthUsername                    string
	AgentAuthTokenTTLSeconds             int
	DSHAgentURL                          string
	DSHAgentServiceToken                 string
	DSHAgentTimeoutSeconds               int
	BootstrapUsername                    string
	BootstrapPassword                    string
	BootstrapDisplayName                 string
	KubernetesNamespace                  string
	KubernetesNodePortEndpoint           string
	KubernetesUploadBaseURL              string
	KubernetesFlinkImage                 string
	KubernetesKubectlImage               string
	KubernetesDAGRunnerImage             string
	KubernetesServiceAccount             string
	KubernetesFlinkSA                    string
	KubernetesCronJobSA                  string
	KubeConfigPath                       string
	AmoroRestURI                         string
	AmoroWarehouse                       string
	AmoroUsername                        string
	AmoroPassword                        string
	S3Endpoint                           string
	S3PathStyleAccess                    string
	S3AccessKey                          string
	S3SecretKey                          string
	ExcelStagingRoot                     string
	FlinkStateRoot                       string
	FlinkJarsPVC                         string
	FlinkArtifactMode                    string
	FetchDepsImage                       string
	FlinkRunnerJarURL                    string
	FlinkAccelerationRunnerJarURL        string
	IcebergRuntimeJarURL                 string
	IcebergAWSBundleJarURL               string
	MySQLDriverJarURL                    string
	PostgreSQLDriverJarURL               string
	ClickHouseDriverJarURL               string
	ClickHouseFlinkJarURL                string
	HadoopClientAPIJarURL                string
	HadoopClientRuntimeJarURL            string
	S3PrestoPluginJarURL                 string
	FlinkParquetJarURL                   string
	FlinkJDBCConnectorJarURL             string
	FlinkKafkaConnectorJarURL            string
	FlinkMySQLCDCJarURL                  string
	FlinkMongoDBCDCJarURL                string
	PostgreSQLCDCEnabled                 bool
	PostgreSQLCDCApprovedImages          []string
	FlinkCDCDistJarURL                   string
	FlinkCDCPipelineMySQLJarURL          string
	FlinkCDCPipelineIcebergJarURL        string
	HTTPCore5JarURL                      string
	HTTPClient5JarURL                    string
	HTTPCore5H2JarURL                    string
	PaimonToIceberg                      PaimonToIcebergConfig
	AIAPIBaseURL                         string
	AIAPIKey                             string
	AIModel                              string
	AIEnableSearch                       bool
	WeComAlertWebhookURL                 string
	LakehousePublicURL                   string
	AppTimeZone                          string
	GrafanaBaseURL                       string
	GrafanaDashboardUID                  string
	GrafanaDashboardSlug                 string
	GrafanaJWTIssuer                     string
	GrafanaJWTAudience                   string
	GrafanaJWTPrivateKeyFile             string
	GrafanaJWTTTLSeconds                 int
	GrafanaJWTRole                       string
	TrinoJWTIssuer                       string
	TrinoJWTAudience                     string
	TrinoJWTPrivateKeyFile               string
	TrinoJWTTTLSeconds                   int
	TrinoJWTKeyID                        string
	TrinoSuperAdminPrincipal             string
	TrinoBaseURL                         string
	TrinoCatalog                         string
	TrinoSchema                          string
	TrinoQueryTimeoutSeconds             int
	TrinoQueryMaxRows                    int
	TrinoQueryReadOnly                   bool
	TrinoQueryResourceGroupsJSON         string
	TrinoQueryQueueDefaultGroup          string
	TrinoQueryQueueHistoryLimit          int
	TrinoQueryResourceGroups             []TrinoQueryResourceGroupConfig
	TrinoAuthorizationMode               string
	TrinoAccessControlBaseRulesFile      string
	TrinoAccessControlConfigMapName      string
	TrinoAccessControlConfigMapNamespace string
	TrinoAccessControlConfigMapKey       string
}

func Load() Config {
	port := envInt("APP_PORT", 8080)
	jwtSecret := firstNonEmpty(os.Getenv("JWT_SECRET"), "change-me-in-development")
	jwtIssuer := firstNonEmpty(os.Getenv("JWT_ISSUER"), "lakehouse-platform")
	jwtExpireHours := envInt("JWT_EXPIRE_HOURS", 8)
	agentAuthClientID := strings.TrimSpace(os.Getenv("AGENT_AUTH_CLIENT_ID"))
	agentAuthClientSecret := strings.TrimSpace(os.Getenv("AGENT_AUTH_CLIENT_SECRET"))
	agentAuthUsername := strings.TrimSpace(os.Getenv("AGENT_AUTH_USERNAME"))
	agentAuthTokenTTLSeconds := envInt("AGENT_AUTH_TOKEN_TTL_SECONDS", 900)
	dshAgentURL := strings.TrimRight(strings.TrimSpace(os.Getenv("DSH_AGENT_URL")), "/")
	dshAgentServiceToken := strings.TrimSpace(os.Getenv("DSH_AGENT_SERVICE_TOKEN"))
	dshAgentTimeoutSeconds := envInt("DSH_AGENT_TIMEOUT_SECONDS", 180)
	bootstrapUsername := firstNonEmpty(os.Getenv("ADMIN_USERNAME"), "admin")
	bootstrapPassword := firstNonEmpty(os.Getenv("ADMIN_PASSWORD"), "ChangeMe@123456!")
	bootstrapDisplayName := firstNonEmpty(os.Getenv("ADMIN_DISPLAY_NAME"), "管理员")
	kubernetesNamespace := firstNonEmpty(os.Getenv("K8S_RELEASE_NAMESPACE"), "lakehouse-platform")
	kubernetesNodePortEndpoint := strings.TrimRight(strings.TrimSpace(os.Getenv("K8S_NODE_PORT_ENDPOINT")), "/")
	kubernetesUploadBaseURL := strings.TrimRight(strings.TrimSpace(os.Getenv("K8S_UPLOAD_BASE_URL")), "/")
	kubernetesFlinkImage := firstNonEmpty(os.Getenv("K8S_FLINK_IMAGE"), "apache/flink:1.20.3-java17")
	kubernetesKubectlImage := firstNonEmpty(os.Getenv("K8S_KUBECTL_IMAGE"), "bitnami/kubectl:latest")
	kubernetesDAGRunnerImage := firstNonEmpty(os.Getenv("K8S_DAG_RUNNER_IMAGE"), "lakehouse-platform/backend:latest")
	kubernetesServiceAccount := firstNonEmpty(os.Getenv("K8S_RELEASE_SERVICE_ACCOUNT"), "lakehouse-platform-runtime")
	kubernetesFlinkSA := firstNonEmpty(os.Getenv("K8S_FLINK_SERVICE_ACCOUNT"), kubernetesServiceAccount)
	kubernetesCronJobSA := firstNonEmpty(os.Getenv("K8S_CRONJOB_SERVICE_ACCOUNT"), kubernetesServiceAccount)
	kubeConfigPath := firstNonEmpty(os.Getenv("KUBECONFIG"))
	amoroRestURI := firstNonEmpty(os.Getenv("AMORO_REST_URI"), "http://localhost:1630/api/iceberg/rest")
	amoroWarehouse := firstNonEmpty(os.Getenv("AMORO_WAREHOUSE"), "catalog")
	amoroUsername := firstNonEmpty(os.Getenv("AMORO_USERNAME"), "admin")
	amoroPassword := firstNonEmpty(os.Getenv("AMORO_PASSWORD"), "change-me")
	s3Endpoint := firstNonEmpty(os.Getenv("S3_ENDPOINT"), "http://localhost:9000")
	s3PathStyleAccess := firstNonEmpty(os.Getenv("S3_PATH_STYLE_ACCESS"), "true")
	s3AccessKey := firstNonEmpty(os.Getenv("S3_ACCESS_KEY"), "minioadmin")
	s3SecretKey := firstNonEmpty(os.Getenv("S3_SECRET_KEY"), "minioadmin")
	flinkStateRoot := firstNonEmpty(os.Getenv("FLINK_STATE_ROOT"), "s3://flink-state/flink")
	excelStagingRoot := firstNonEmpty(os.Getenv("EXCEL_STAGING_ROOT"), defaultExcelStagingRoot(flinkStateRoot))
	flinkJarsPVC := strings.TrimSpace(os.Getenv("FLINK_JARS_PVC"))
	flinkArtifactMode := firstNonEmpty(os.Getenv("FLINK_ARTIFACT_MODE"), "pvc")
	if !strings.EqualFold(flinkArtifactMode, "pvc") {
		flinkJarsPVC = ""
	}
	fetchDepsImage := firstNonEmpty(os.Getenv("FETCH_DEPS_IMAGE"), "busybox:latest")
	flinkArtifactDefault := func(imageURL, legacyURL string) string {
		if strings.EqualFold(flinkArtifactMode, "image") {
			return imageURL
		}
		return legacyURL
	}
	flinkRunnerJarURL := flinkArtifactDefault("local:///opt/flink/usrlib/flink-sql-runner-example.jar", "https://repo.maven.apache.org/maven2/org/apache/flink/flink-sql-runner-example/1.2.0/flink-sql-runner-example-1.2.0.jar")
	// The acceleration runner is source-owned and intentionally has no public
	// default artifact URL. Enable that profile only after building the runner
	// from lakehouse-platform/flink-acceleration-runner and supplying its URL.
	flinkAccelerationRunnerJarURL := strings.TrimSpace(os.Getenv("FLINK_ACCELERATION_RUNNER_JAR_URL"))
	icebergRuntimeJarURL := firstNonEmpty(os.Getenv("ICEBERG_RUNTIME_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/iceberg-flink-runtime.jar", "https://repo.maven.apache.org/maven2/org/apache/iceberg/iceberg-flink-runtime/1.10.1/iceberg-flink-runtime-1.10.1.jar"))
	icebergAWSBundleJarURL := firstNonEmpty(os.Getenv("ICEBERG_AWS_BUNDLE_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/iceberg-aws-bundle.jar", "https://repo.maven.apache.org/maven2/org/apache/iceberg/iceberg-aws-bundle/1.10.1/iceberg-aws-bundle-1.10.1.jar"))
	mySQLDriverJarURL := firstNonEmpty(os.Getenv("MYSQL_DRIVER_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/mysql-connector-j.jar", "https://repo.maven.apache.org/maven2/com/mysql/mysql-connector-j/8.4.0/mysql-connector-j-8.4.0.jar"))
	postgreSQLDriverJarURL := firstNonEmpty(os.Getenv("POSTGRESQL_DRIVER_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/postgresql.jar", "https://repo.maven.apache.org/maven2/org/postgresql/postgresql/42.7.4/postgresql-42.7.4.jar"))
	clickHouseDriverJarURL := firstNonEmpty(os.Getenv("CLICKHOUSE_DRIVER_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/clickhouse-jdbc.jar", "https://repo1.maven.org/maven2/com/clickhouse/clickhouse-jdbc/0.6.0/clickhouse-jdbc-0.6.0.jar"))
	// The JDBC ClickHouse dialect used by the current SQL templates is kept in
	// the installer artifact bundle and mounted on the shared PVC. Deployments
	// that intentionally fetch it elsewhere can override this environment value.
	// Image mode uses the same locked source-owned compatibility JAR baked by
	// the runtime Dockerfile; the PVC remains an explicit migration path.
	clickHouseFlinkJarURL := firstNonEmpty(os.Getenv("CLICKHOUSE_FLINK_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/flink-connector-jdbc-clickhouse.jar", "local:///shared/corejars/flink-connector-jdbc-clickhouse.jar"))
	hadoopClientAPIJarURL := firstNonEmpty(os.Getenv("HADOOP_CLIENT_API_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/hadoop-client-api.jar", "https://repo.maven.apache.org/maven2/org/apache/hadoop/hadoop-client-api/3.3.6/hadoop-client-api-3.3.6.jar"))
	hadoopClientRuntimeJarURL := firstNonEmpty(os.Getenv("HADOOP_CLIENT_RUNTIME_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/hadoop-client-runtime.jar", "https://repo.maven.apache.org/maven2/org/apache/hadoop/hadoop-client-runtime/3.3.6/hadoop-client-runtime-3.3.6.jar"))
	s3PrestoPluginJarURL := firstNonEmpty(os.Getenv("S3_PRESTO_PLUGIN_JAR_URL"), flinkArtifactDefault("local:///opt/flink/plugins/s3-fs-presto/flink-s3-fs-presto.jar", "https://repo.maven.apache.org/maven2/org/apache/flink/flink-s3-fs-presto/1.20.3/flink-s3-fs-presto-1.20.3.jar"))
	flinkParquetJarURL := firstNonEmpty(os.Getenv("FLINK_PARQUET_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/flink-parquet.jar", "https://repo.maven.apache.org/maven2/org/apache/flink/flink-parquet/1.20.3/flink-parquet-1.20.3.jar"))
	flinkJDBCConnectorJarURL := firstNonEmpty(os.Getenv("FLINK_JDBC_CONNECTOR_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/flink-connector-jdbc.jar", "https://repo.maven.apache.org/maven2/org/apache/flink/flink-connector-jdbc/3.4.0-1.20/flink-connector-jdbc-3.4.0-1.20.jar"))
	flinkKafkaConnectorJarURL := firstNonEmpty(os.Getenv("FLINK_KAFKA_CONNECTOR_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/flink-sql-connector-kafka.jar", "https://repo.maven.apache.org/maven2/org/apache/flink/flink-sql-connector-kafka/3.4.0-1.20/flink-sql-connector-kafka-3.4.0-1.20.jar"))
	flinkMySQLCDCJarURL := firstNonEmpty(os.Getenv("FLINK_MYSQL_CDC_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/flink-sql-connector-mysql-cdc.jar", "https://repo.maven.apache.org/maven2/org/apache/flink/flink-sql-connector-mysql-cdc/3.7.0-1.20/flink-sql-connector-mysql-cdc-3.7.0-1.20.jar"))
	flinkMongoDBCDCJarURL := firstNonEmpty(os.Getenv("FLINK_MONGODB_CDC_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/flink-sql-connector-mongodb-cdc.jar", "https://repo.maven.apache.org/maven2/org/apache/flink/flink-sql-connector-mongodb-cdc/3.7.0-1.20/flink-sql-connector-mongodb-cdc-3.7.0-1.20.jar"))
	postgreSQLCDCEnabled := strings.EqualFold(strings.TrimSpace(os.Getenv("POSTGRES_CDC_ENABLED")), "true")
	postgreSQLCDCApprovedImages := splitCommaSeparated(os.Getenv("POSTGRES_CDC_APPROVED_IMAGES"))
	flinkCDCDistJarURL := firstNonEmpty(os.Getenv("FLINK_CDC_DIST_JAR_URL"), flinkArtifactDefault("file:///opt/flink/lib/flink-cdc-dist.jar", "https://repo.maven.apache.org/maven2/org/apache/flink/flink-cdc-dist/3.7.0-1.20/flink-cdc-dist-3.7.0-1.20.jar"))
	flinkCDCPipelineMySQLJarURL := firstNonEmpty(os.Getenv("FLINK_CDC_PIPELINE_MYSQL_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/flink-cdc-pipeline-connector-mysql.jar", "https://repo.maven.apache.org/maven2/org/apache/flink/flink-cdc-pipeline-connector-mysql/3.7.0-1.20/flink-cdc-pipeline-connector-mysql-3.7.0-1.20.jar"))
	flinkCDCPipelineIcebergJarURL := firstNonEmpty(os.Getenv("FLINK_CDC_PIPELINE_ICEBERG_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/flink-cdc-pipeline-connector-iceberg.jar", "https://repo.maven.apache.org/maven2/org/apache/flink/flink-cdc-pipeline-connector-iceberg/3.7.0-1.20/flink-cdc-pipeline-connector-iceberg-3.7.0-1.20.jar"))
	httpCore5JarURL := firstNonEmpty(os.Getenv("HTTPCORE5_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/httpcore5.jar", "https://repo.maven.apache.org/maven2/org/apache/httpcomponents/core5/httpcore5/5.4.2/httpcore5-5.4.2.jar"))
	httpClient5JarURL := firstNonEmpty(os.Getenv("HTTPCLIENT5_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/httpclient5.jar", "https://repo.maven.apache.org/maven2/org/apache/httpcomponents/client5/httpclient5/5.4.2/httpclient5-5.4.2.jar"))
	httpCore5H2JarURL := firstNonEmpty(os.Getenv("HTTPCORE5_H2_JAR_URL"), flinkArtifactDefault("local:///opt/flink/lib/httpcore5-h2.jar", "https://repo.maven.apache.org/maven2/org/apache/httpcomponents/core5/httpcore5-h2/5.4.2/httpcore5-h2-5.4.2.jar"))
	aiAPIBaseURL := firstNonEmpty(os.Getenv("AI_API_BASE_URL"), "https://example.com/v1/chat/completions")
	aiAPIKey := strings.TrimSpace(os.Getenv("AI_API_KEY"))
	aiModel := firstNonEmpty(os.Getenv("AI_MODEL"), "default")
	aiEnableSearch := strings.EqualFold(firstNonEmpty(os.Getenv("AI_ENABLE_SEARCH"), "false"), "true")
	weComAlertWebhookURL := firstNonEmpty(os.Getenv("WECOM_ALERT_WEBHOOK_URL"), os.Getenv("WECHAT_WORK_WEBHOOK_URL"))
	lakehousePublicURL := firstNonEmpty(os.Getenv("LAKEHOUSE_PUBLIC_URL"), os.Getenv("APP_PUBLIC_URL"))
	appTimeZone := firstNonEmpty(os.Getenv("APP_TIMEZONE"), os.Getenv("DB_TIMEZONE"), "Asia/Shanghai")
	grafanaBaseURL := firstNonEmpty(os.Getenv("GRAFANA_BASE_URL"), "http://localhost:3000")
	grafanaDashboardUID := firstNonEmpty(os.Getenv("GRAFANA_DASHBOARD_UID"), "flink-cdc-lag")
	grafanaDashboardSlug := firstNonEmpty(os.Getenv("GRAFANA_DASHBOARD_SLUG"), "flink-cdc-lag")
	grafanaJWTIssuer := firstNonEmpty(os.Getenv("GRAFANA_JWT_ISSUER"), lakehousePublicURL, "http://localhost:5173")
	grafanaJWTAudience := firstNonEmpty(os.Getenv("GRAFANA_JWT_AUDIENCE"), "grafana")
	grafanaJWTPrivateKeyFile := strings.TrimSpace(os.Getenv("GRAFANA_JWT_PRIVATE_KEY_FILE"))
	grafanaJWTTTLSeconds := envInt("GRAFANA_JWT_TTL_SECONDS", 60)
	grafanaJWTRole := firstNonEmpty(os.Getenv("GRAFANA_JWT_ROLE"), "Viewer")
	trinoJWTIssuer := firstNonEmpty(os.Getenv("TRINO_JWT_ISSUER"), "lakehouse-platform")
	trinoJWTAudience := firstNonEmpty(os.Getenv("TRINO_JWT_AUDIENCE"), "trino")
	trinoJWTPrivateKeyFile := firstNonEmpty(strings.TrimSpace(os.Getenv("TRINO_JWT_PRIVATE_KEY_FILE")), DefaultTrinoJWTPrivateKeyFile)
	trinoJWTTTLSeconds := envInt("TRINO_JWT_TTL_SECONDS", 900)
	trinoJWTKeyID := firstNonEmpty(os.Getenv("TRINO_JWT_KEY_ID"), "trino-2026")
	trinoSuperAdminPrincipal := firstNonEmpty(os.Getenv("TRINO_SUPER_ADMIN_PRINCIPAL"), "admin")
	trinoBaseURL := normalizeTrinoBaseURL(os.Getenv("TRINO_BASE_URL"))
	trinoCatalog := firstNonEmpty(os.Getenv("TRINO_CATALOG"), "lakehouse")
	trinoSchema := strings.TrimSpace(os.Getenv("TRINO_SCHEMA"))
	trinoQueryTimeoutSeconds := envInt("TRINO_QUERY_TIMEOUT_SECONDS", 60)
	trinoQueryMaxRows := envInt("TRINO_QUERY_MAX_ROWS", 5000)
	trinoQueryReadOnly := !strings.EqualFold(strings.TrimSpace(os.Getenv("TRINO_QUERY_READ_ONLY")), "false")
	trinoQueryResourceGroupsJSON := firstNonEmpty(os.Getenv("TRINO_QUERY_RESOURCE_GROUPS_JSON"), DefaultTrinoQueryResourceGroups)
	trinoQueryQueueDefaultGroup := strings.TrimSpace(os.Getenv("TRINO_QUERY_QUEUE_DEFAULT_GROUP"))
	trinoQueryQueueHistoryLimit := envInt("TRINO_QUERY_QUEUE_HISTORY_LIMIT", 200)
	trinoAuthorizationMode := firstNonEmpty(os.Getenv("TRINO_AUTHORIZATION_MODE"), "both")
	trinoAccessControlBaseRulesFile := strings.TrimSpace(firstNonEmpty(
		os.Getenv("TRINO_ACCESS_CONTROL_BASE_RULES_FILE"),
		os.Getenv("TRINO_ACCESS_CONTROL_BASE_FILE"),
	))
	trinoAccessControlConfigMapName := strings.TrimSpace(os.Getenv("TRINO_ACCESS_CONTROL_CONFIGMAP_NAME"))
	trinoAccessControlConfigMapNamespace := strings.TrimSpace(os.Getenv("TRINO_ACCESS_CONTROL_CONFIGMAP_NAMESPACE"))
	trinoAccessControlConfigMapKey := firstNonEmpty(os.Getenv("TRINO_ACCESS_CONTROL_CONFIGMAP_KEY"), "access-control.json")

	cfg := Config{
		TrinoQueryResourceGroupsJSON: trinoQueryResourceGroupsJSON,
		TrinoQueryQueueDefaultGroup:  trinoQueryQueueDefaultGroup,
		TrinoQueryQueueHistoryLimit:  trinoQueryQueueHistoryLimit,
	}
	cfg.NormalizeTrinoQueryQueue()

	paimonToIceberg := PaimonToIcebergConfig{
		Warehouse:           firstNonEmpty(os.Getenv("PAIMON_WAREHOUSE"), "s3://lakehouse/paimon"),
		FileIO:              strings.TrimSpace(os.Getenv("PAIMON_FILE_IO")),
		S3Endpoint:          s3Endpoint,
		S3PathStyleAccess:   s3PathStyleAccess,
		S3AccessKey:         s3AccessKey,
		S3SecretKey:         s3SecretKey,
		PaimonOptions:       strings.TrimSpace(os.Getenv("PAIMON_OPTIONS")),
		TempDatabase:        firstNonEmpty(os.Getenv("PAIMON_ADAPTER_TEMP_DATABASE"), "lakehouse_sync_temp"),
		AdapterRunnerJarURL: strings.TrimSpace(os.Getenv("PAIMON_ADAPTER_RUNNER_JAR_URL")),
		AdapterEntryClass:   strings.TrimSpace(os.Getenv("PAIMON_ADAPTER_ENTRY_CLASS")),
		// The stock runtime image does not contain a Paimon connector. Require an
		// explicit mounted/baked path instead of advertising a nonexistent JAR.
		SourceJarPath:  strings.TrimSpace(os.Getenv("PAIMON_SOURCE_JAR_PATH")),
		IcebergJarPath: firstNonEmpty(os.Getenv("PAIMON_ICEBERG_JAR_PATH"), "/opt/flink/lib/iceberg-flink-runtime.jar"),
	}.Normalized()
	if dsn := firstNonEmpty(
		os.Getenv("DATABASE_URL"),
		os.Getenv("DB_DSN"),
	); dsn != "" {
		return Config{
			Port:                                 port,
			DatabaseDSN:                          dsn,
			JWTSecret:                            jwtSecret,
			JWTIssuer:                            jwtIssuer,
			JWTExpireHours:                       jwtExpireHours,
			AgentAuthClientID:                    agentAuthClientID,
			AgentAuthClientSecret:                agentAuthClientSecret,
			AgentAuthUsername:                    agentAuthUsername,
			AgentAuthTokenTTLSeconds:             agentAuthTokenTTLSeconds,
			DSHAgentURL:                          dshAgentURL,
			DSHAgentServiceToken:                 dshAgentServiceToken,
			DSHAgentTimeoutSeconds:               dshAgentTimeoutSeconds,
			BootstrapUsername:                    bootstrapUsername,
			BootstrapPassword:                    bootstrapPassword,
			BootstrapDisplayName:                 bootstrapDisplayName,
			KubernetesNamespace:                  kubernetesNamespace,
			KubernetesNodePortEndpoint:           kubernetesNodePortEndpoint,
			KubernetesUploadBaseURL:              kubernetesUploadBaseURL,
			KubernetesFlinkImage:                 kubernetesFlinkImage,
			KubernetesKubectlImage:               kubernetesKubectlImage,
			KubernetesDAGRunnerImage:             kubernetesDAGRunnerImage,
			KubernetesServiceAccount:             kubernetesServiceAccount,
			KubernetesFlinkSA:                    kubernetesFlinkSA,
			KubernetesCronJobSA:                  kubernetesCronJobSA,
			KubeConfigPath:                       kubeConfigPath,
			AmoroRestURI:                         amoroRestURI,
			AmoroWarehouse:                       amoroWarehouse,
			AmoroUsername:                        amoroUsername,
			AmoroPassword:                        amoroPassword,
			S3Endpoint:                           s3Endpoint,
			S3PathStyleAccess:                    s3PathStyleAccess,
			S3AccessKey:                          s3AccessKey,
			S3SecretKey:                          s3SecretKey,
			ExcelStagingRoot:                     excelStagingRoot,
			FlinkStateRoot:                       flinkStateRoot,
			FlinkJarsPVC:                         flinkJarsPVC,
			FlinkArtifactMode:                    flinkArtifactMode,
			FetchDepsImage:                       fetchDepsImage,
			FlinkRunnerJarURL:                    flinkRunnerJarURL,
			FlinkAccelerationRunnerJarURL:        flinkAccelerationRunnerJarURL,
			IcebergRuntimeJarURL:                 icebergRuntimeJarURL,
			IcebergAWSBundleJarURL:               icebergAWSBundleJarURL,
			MySQLDriverJarURL:                    mySQLDriverJarURL,
			PostgreSQLDriverJarURL:               postgreSQLDriverJarURL,
			ClickHouseDriverJarURL:               clickHouseDriverJarURL,
			ClickHouseFlinkJarURL:                clickHouseFlinkJarURL,
			HadoopClientAPIJarURL:                hadoopClientAPIJarURL,
			HadoopClientRuntimeJarURL:            hadoopClientRuntimeJarURL,
			S3PrestoPluginJarURL:                 s3PrestoPluginJarURL,
			FlinkParquetJarURL:                   flinkParquetJarURL,
			FlinkJDBCConnectorJarURL:             flinkJDBCConnectorJarURL,
			FlinkKafkaConnectorJarURL:            flinkKafkaConnectorJarURL,
			FlinkMySQLCDCJarURL:                  flinkMySQLCDCJarURL,
			FlinkMongoDBCDCJarURL:                flinkMongoDBCDCJarURL,
			PostgreSQLCDCEnabled:                 postgreSQLCDCEnabled,
			PostgreSQLCDCApprovedImages:          postgreSQLCDCApprovedImages,
			FlinkCDCDistJarURL:                   flinkCDCDistJarURL,
			FlinkCDCPipelineMySQLJarURL:          flinkCDCPipelineMySQLJarURL,
			FlinkCDCPipelineIcebergJarURL:        flinkCDCPipelineIcebergJarURL,
			HTTPCore5JarURL:                      httpCore5JarURL,
			HTTPClient5JarURL:                    httpClient5JarURL,
			HTTPCore5H2JarURL:                    httpCore5H2JarURL,
			PaimonToIceberg:                      paimonToIceberg,
			AIAPIBaseURL:                         aiAPIBaseURL,
			AIAPIKey:                             aiAPIKey,
			AIModel:                              aiModel,
			AIEnableSearch:                       aiEnableSearch,
			WeComAlertWebhookURL:                 weComAlertWebhookURL,
			LakehousePublicURL:                   lakehousePublicURL,
			AppTimeZone:                          appTimeZone,
			GrafanaBaseURL:                       grafanaBaseURL,
			GrafanaDashboardUID:                  grafanaDashboardUID,
			GrafanaDashboardSlug:                 grafanaDashboardSlug,
			GrafanaJWTIssuer:                     grafanaJWTIssuer,
			GrafanaJWTAudience:                   grafanaJWTAudience,
			GrafanaJWTPrivateKeyFile:             grafanaJWTPrivateKeyFile,
			GrafanaJWTTTLSeconds:                 grafanaJWTTTLSeconds,
			GrafanaJWTRole:                       grafanaJWTRole,
			TrinoJWTIssuer:                       trinoJWTIssuer,
			TrinoJWTAudience:                     trinoJWTAudience,
			TrinoJWTPrivateKeyFile:               trinoJWTPrivateKeyFile,
			TrinoJWTTTLSeconds:                   trinoJWTTTLSeconds,
			TrinoJWTKeyID:                        trinoJWTKeyID,
			TrinoSuperAdminPrincipal:             trinoSuperAdminPrincipal,
			TrinoBaseURL:                         trinoBaseURL,
			TrinoCatalog:                         trinoCatalog,
			TrinoSchema:                          trinoSchema,
			TrinoQueryTimeoutSeconds:             trinoQueryTimeoutSeconds,
			TrinoQueryMaxRows:                    trinoQueryMaxRows,
			TrinoQueryReadOnly:                   trinoQueryReadOnly,
			TrinoQueryResourceGroupsJSON:         trinoQueryResourceGroupsJSON,
			TrinoQueryQueueDefaultGroup:          cfg.TrinoQueryQueueDefaultGroup,
			TrinoQueryQueueHistoryLimit:          trinoQueryQueueHistoryLimit,
			TrinoQueryResourceGroups:             cfg.TrinoQueryResourceGroups,
			TrinoAuthorizationMode:               trinoAuthorizationMode,
			TrinoAccessControlBaseRulesFile:      trinoAccessControlBaseRulesFile,
			TrinoAccessControlConfigMapName:      trinoAccessControlConfigMapName,
			TrinoAccessControlConfigMapNamespace: trinoAccessControlConfigMapNamespace,
			TrinoAccessControlConfigMapKey:       trinoAccessControlConfigMapKey,
		}
	}

	host := firstNonEmpty(os.Getenv("DB_HOST"), os.Getenv("POSTGRES_HOST"), os.Getenv("PGHOST"), "127.0.0.1")
	dbPort := envIntAny([]string{"DB_PORT", "POSTGRES_PORT", "PGPORT"}, 5432)
	user := firstNonEmpty(os.Getenv("DB_USER"), os.Getenv("POSTGRES_USER"), os.Getenv("PGUSER"), "postgres")
	password := firstNonEmpty(os.Getenv("DB_PASSWORD"), os.Getenv("POSTGRES_PASSWORD"), os.Getenv("PGPASSWORD"), "postgres")
	name := firstNonEmpty(os.Getenv("DB_NAME"), os.Getenv("POSTGRES_DB"), os.Getenv("PGDATABASE"), "lakehouse_platform")
	sslMode := firstNonEmpty(os.Getenv("DB_SSLMODE"), os.Getenv("POSTGRES_SSLMODE"), "disable")
	timeZone := firstNonEmpty(os.Getenv("DB_TIMEZONE"), "Asia/Shanghai")

	return Config{
		Port:                                 port,
		JWTSecret:                            jwtSecret,
		JWTIssuer:                            jwtIssuer,
		JWTExpireHours:                       jwtExpireHours,
		AgentAuthClientID:                    agentAuthClientID,
		AgentAuthClientSecret:                agentAuthClientSecret,
		AgentAuthUsername:                    agentAuthUsername,
		AgentAuthTokenTTLSeconds:             agentAuthTokenTTLSeconds,
		DSHAgentURL:                          dshAgentURL,
		DSHAgentServiceToken:                 dshAgentServiceToken,
		DSHAgentTimeoutSeconds:               dshAgentTimeoutSeconds,
		BootstrapUsername:                    bootstrapUsername,
		BootstrapPassword:                    bootstrapPassword,
		BootstrapDisplayName:                 bootstrapDisplayName,
		KubernetesNamespace:                  kubernetesNamespace,
		KubernetesNodePortEndpoint:           kubernetesNodePortEndpoint,
		KubernetesUploadBaseURL:              kubernetesUploadBaseURL,
		KubernetesFlinkImage:                 kubernetesFlinkImage,
		KubernetesKubectlImage:               kubernetesKubectlImage,
		KubernetesDAGRunnerImage:             kubernetesDAGRunnerImage,
		KubernetesServiceAccount:             kubernetesServiceAccount,
		KubernetesFlinkSA:                    kubernetesFlinkSA,
		KubernetesCronJobSA:                  kubernetesCronJobSA,
		KubeConfigPath:                       kubeConfigPath,
		AmoroRestURI:                         amoroRestURI,
		AmoroWarehouse:                       amoroWarehouse,
		AmoroUsername:                        amoroUsername,
		AmoroPassword:                        amoroPassword,
		S3Endpoint:                           s3Endpoint,
		S3PathStyleAccess:                    s3PathStyleAccess,
		S3AccessKey:                          s3AccessKey,
		S3SecretKey:                          s3SecretKey,
		ExcelStagingRoot:                     excelStagingRoot,
		FlinkStateRoot:                       flinkStateRoot,
		FlinkJarsPVC:                         flinkJarsPVC,
		FlinkArtifactMode:                    flinkArtifactMode,
		FetchDepsImage:                       fetchDepsImage,
		FlinkRunnerJarURL:                    flinkRunnerJarURL,
		FlinkAccelerationRunnerJarURL:        flinkAccelerationRunnerJarURL,
		IcebergRuntimeJarURL:                 icebergRuntimeJarURL,
		IcebergAWSBundleJarURL:               icebergAWSBundleJarURL,
		MySQLDriverJarURL:                    mySQLDriverJarURL,
		PostgreSQLDriverJarURL:               postgreSQLDriverJarURL,
		ClickHouseDriverJarURL:               clickHouseDriverJarURL,
		ClickHouseFlinkJarURL:                clickHouseFlinkJarURL,
		HadoopClientAPIJarURL:                hadoopClientAPIJarURL,
		HadoopClientRuntimeJarURL:            hadoopClientRuntimeJarURL,
		S3PrestoPluginJarURL:                 s3PrestoPluginJarURL,
		FlinkParquetJarURL:                   flinkParquetJarURL,
		FlinkJDBCConnectorJarURL:             flinkJDBCConnectorJarURL,
		FlinkKafkaConnectorJarURL:            flinkKafkaConnectorJarURL,
		FlinkMySQLCDCJarURL:                  flinkMySQLCDCJarURL,
		FlinkMongoDBCDCJarURL:                flinkMongoDBCDCJarURL,
		PostgreSQLCDCEnabled:                 postgreSQLCDCEnabled,
		PostgreSQLCDCApprovedImages:          postgreSQLCDCApprovedImages,
		FlinkCDCDistJarURL:                   flinkCDCDistJarURL,
		FlinkCDCPipelineMySQLJarURL:          flinkCDCPipelineMySQLJarURL,
		FlinkCDCPipelineIcebergJarURL:        flinkCDCPipelineIcebergJarURL,
		HTTPCore5JarURL:                      httpCore5JarURL,
		HTTPClient5JarURL:                    httpClient5JarURL,
		HTTPCore5H2JarURL:                    httpCore5H2JarURL,
		PaimonToIceberg:                      paimonToIceberg,
		AIAPIBaseURL:                         aiAPIBaseURL,
		AIAPIKey:                             aiAPIKey,
		AIModel:                              aiModel,
		AIEnableSearch:                       aiEnableSearch,
		WeComAlertWebhookURL:                 weComAlertWebhookURL,
		LakehousePublicURL:                   lakehousePublicURL,
		AppTimeZone:                          appTimeZone,
		GrafanaBaseURL:                       grafanaBaseURL,
		GrafanaDashboardUID:                  grafanaDashboardUID,
		GrafanaDashboardSlug:                 grafanaDashboardSlug,
		GrafanaJWTIssuer:                     grafanaJWTIssuer,
		GrafanaJWTAudience:                   grafanaJWTAudience,
		GrafanaJWTPrivateKeyFile:             grafanaJWTPrivateKeyFile,
		GrafanaJWTTTLSeconds:                 grafanaJWTTTLSeconds,
		GrafanaJWTRole:                       grafanaJWTRole,
		TrinoJWTIssuer:                       trinoJWTIssuer,
		TrinoJWTAudience:                     trinoJWTAudience,
		TrinoJWTPrivateKeyFile:               trinoJWTPrivateKeyFile,
		TrinoJWTTTLSeconds:                   trinoJWTTTLSeconds,
		TrinoJWTKeyID:                        trinoJWTKeyID,
		TrinoSuperAdminPrincipal:             trinoSuperAdminPrincipal,
		TrinoBaseURL:                         trinoBaseURL,
		TrinoCatalog:                         trinoCatalog,
		TrinoSchema:                          trinoSchema,
		TrinoQueryTimeoutSeconds:             trinoQueryTimeoutSeconds,
		TrinoQueryMaxRows:                    trinoQueryMaxRows,
		TrinoQueryReadOnly:                   trinoQueryReadOnly,
		TrinoQueryResourceGroupsJSON:         trinoQueryResourceGroupsJSON,
		TrinoQueryQueueDefaultGroup:          cfg.TrinoQueryQueueDefaultGroup,
		TrinoQueryQueueHistoryLimit:          trinoQueryQueueHistoryLimit,
		TrinoQueryResourceGroups:             cfg.TrinoQueryResourceGroups,
		TrinoAuthorizationMode:               trinoAuthorizationMode,
		TrinoAccessControlBaseRulesFile:      trinoAccessControlBaseRulesFile,
		TrinoAccessControlConfigMapName:      trinoAccessControlConfigMapName,
		TrinoAccessControlConfigMapNamespace: trinoAccessControlConfigMapNamespace,
		TrinoAccessControlConfigMapKey:       trinoAccessControlConfigMapKey,
		DatabaseDSN: fmt.Sprintf(
			"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s TimeZone=%s",
			host,
			dbPort,
			user,
			password,
			name,
			sslMode,
			timeZone,
		),
	}
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}

func envIntAny(keys []string, fallback int) int {
	for _, key := range keys {
		if value := os.Getenv(key); value != "" {
			parsed, err := strconv.Atoi(value)
			if err == nil {
				return parsed
			}
		}
	}
	return fallback
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func splitCommaSeparated(raw string) []string {
	values := make([]string, 0)
	seen := map[string]bool{}
	for _, value := range strings.Split(raw, ",") {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		values = append(values, value)
	}
	return values
}

// normalizeTrinoBaseURL keeps the local default usable when no environment
// file is loaded while preserving validation for the query service. The
// backend talks to Trino over plain HTTP by default; HTTPS remains available
// for deployments that terminate TLS at the Trino coordinator.
func normalizeTrinoBaseURL(raw string) string {
	value := strings.TrimRight(strings.TrimSpace(raw), "/")
	if value == "" {
		return DefaultTrinoBaseURL
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return value
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	return strings.TrimRight(parsed.String(), "/")
}

func defaultExcelStagingRoot(flinkStateRoot string) string {
	const fallback = "s3://flink-state/excel-staging"
	trimmed := strings.TrimSpace(flinkStateRoot)
	if !strings.HasPrefix(trimmed, "s3://") {
		return fallback
	}
	withoutScheme := strings.TrimPrefix(trimmed, "s3://")
	bucket, _, found := strings.Cut(withoutScheme, "/")
	if !found {
		bucket = withoutScheme
	}
	bucket = strings.Trim(bucket, "/")
	if bucket == "" {
		return fallback
	}
	return "s3://" + bucket + "/excel-staging"
}
