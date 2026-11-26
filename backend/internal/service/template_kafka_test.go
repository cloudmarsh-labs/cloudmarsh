package service

import (
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestBuildKafkaSQLUsesJSONSchemaConsumerGroupAndAppendIcebergSink(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		AmoroRestURI:      "http://amoro.example/rest",
		AmoroWarehouse:    "catalog",
		AmoroUsername:     "test-user",
		AmoroPassword:     "test-password",
		S3Endpoint:        "http://minio.example:9000",
		S3PathStyleAccess: "true",
		S3AccessKey:       "test-access",
		S3SecretKey:       "test-secret",
	}}
	job := domain.SyncJob{
		ID:             "job-kafka-orders",
		SyncMode:       domain.SyncModeCDC,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		CDC: domain.CDCConfig{Kafka: &domain.KafkaJobConfig{
			ConsumerGroup: "orders-task-group",
			JSONSchema:    `{"type":"object","properties":{"id":{"type":"integer"},"amount":{"type":"number"},"created_at":{"type":"string","format":"date-time"}},"required":["id"]}`,
		}},
	}
	source := domain.SourceInstance{
		Type:             domain.SourceTypeKafka,
		Brokers:          "kafka-a:9092,kafka-b:9092",
		Topic:            "orders.events",
		ConsumerGroup:    "source-default-group",
		SecurityProtocol: "PLAINTEXT",
	}
	table := domain.SourceTable{DatabaseName: "kafka", TableName: "orders.events"}

	sql, err := service.buildKafkaSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildKafkaSQL() error = %v", err)
	}
	for _, want := range []string{
		"'connector' = 'kafka'",
		"'topic' = 'orders.events'",
		"'properties.bootstrap.servers' = 'kafka-a:9092,kafka-b:9092'",
		"'properties.group.id' = 'orders-task-group'",
		"'format' = 'json'",
		"`id` BIGINT",
		"`amount` DOUBLE",
		"`created_at` TIMESTAMP(3)",
		"CREATE TABLE IF NOT EXISTS `orders`",
		"'format-version' = '2'",
		"'write.upsert.enabled' = 'false'",
		"INSERT INTO `orders`",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("Kafka SQL missing %q:\n%s", want, sql)
		}
	}
	if strings.Contains(sql, "source-default-group") {
		t.Fatalf("Kafka SQL used source consumer group instead of task override:\n%s", sql)
	}
	if strings.Contains(sql, "PRIMARY KEY") {
		t.Fatalf("Kafka JSON Schema required fields must not imply a primary key:\n%s", sql)
	}
}

func TestBuildKafkaSQLUsesPrimaryKeyUpsertSink(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		AmoroRestURI:      "http://amoro.example/rest",
		AmoroWarehouse:    "catalog",
		AmoroUsername:     "test-user",
		AmoroPassword:     "test-password",
		S3Endpoint:        "http://minio.example:9000",
		S3PathStyleAccess: "true",
		S3AccessKey:       "test-access",
		S3SecretKey:       "test-secret",
	}}
	job := domain.SyncJob{
		ID:             "job-kafka-upsert",
		SyncMode:       domain.SyncModeCDC,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		CDC: domain.CDCConfig{Kafka: &domain.KafkaJobConfig{
			ConsumerGroup: "orders-task-group",
			Fields: []domain.KafkaField{
				{Name: "id", DataType: "BIGINT", Nullable: false, IsPrimaryKey: true},
				{Name: "amount", DataType: "DOUBLE", Nullable: true},
			},
		}},
	}
	source := domain.SourceInstance{Type: domain.SourceTypeKafka, Brokers: "kafka:9092", Topic: "orders.events", SecurityProtocol: "PLAINTEXT"}
	table := domain.SourceTable{DatabaseName: "kafka", TableName: "orders.events"}

	sql, err := service.buildKafkaSQL(job, source, table)
	if err != nil {
		t.Fatalf("buildKafkaSQL() error = %v", err)
	}
	for _, want := range []string{
		"'format-version' = '3'",
		"PRIMARY KEY (`id`, `data_source`) NOT ENFORCED",
		"'write.upsert.enabled' = 'true'",
		"'write.merge.mode' = 'merge-on-read'",
		"'UPSERT' AS cdc_op",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("Kafka SQL missing %q:\n%s", want, sql)
		}
	}
	if strings.Contains(sql, "'write.upsert.enabled' = 'false'") {
		t.Fatalf("Kafka primary-key sink unexpectedly disabled upsert:\n%s", sql)
	}
}

func TestBuildKafkaSQLRequiresExplicitSchemaWhenTopicHasNoColumns(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-kafka-missing-schema",
		SyncMode:       domain.SyncModeCDC,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		CDC:            domain.CDCConfig{Kafka: &domain.KafkaJobConfig{ConsumerGroup: "orders-group"}},
	}
	_, err := service.buildKafkaSQL(job, domain.SourceInstance{
		Type:          domain.SourceTypeKafka,
		Topic:         "orders.events",
		Brokers:       "kafka:9092",
		ConsumerGroup: "orders-group",
	}, domain.SourceTable{TableName: "orders.events"})
	if err == nil || !strings.Contains(err.Error(), "JSON Schema") {
		t.Fatalf("buildKafkaSQL() error = %v, want explicit schema error", err)
	}
}

func TestKafkaFlinkDeploymentIncludesConnectorAndStreamingRuntime(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		KubernetesNamespace:       "lakehouse",
		KubernetesFlinkImage:      "apache/flink:1.20.3-java17",
		KubernetesFlinkSA:         "lakehouse-runtime",
		KubernetesCronJobSA:       "lakehouse-runtime",
		KubernetesKubectlImage:    "bitnami/kubectl:latest",
		FetchDepsImage:            "busybox:latest",
		FlinkRunnerJarURL:         "https://example.test/flink-runner.jar",
		FlinkKafkaConnectorJarURL: "https://example.test/flink-sql-connector-kafka.jar",
		FlinkJarsPVC:              "flink-jars-pvc",
		FlinkStateRoot:            "s3://flink-state/flink",
		S3Endpoint:                "http://minio:9000",
		S3PathStyleAccess:         "true",
	}}
	job := domain.SyncJob{ID: "job-kafka-runtime", SyncMode: domain.SyncModeCDC, Kafka: &domain.KafkaJobConfig{ConsumerGroup: "group-a"}}
	yaml := service.buildGeneratedFlinkDeployment(job)
	for _, want := range []string{
		"execution.runtime-mode: STREAMING",
		"download_if_missing \"${COREJARS_DIR}/flink-sql-connector-kafka.jar\" \"https://example.test/flink-sql-connector-kafka.jar\"",
		"mountPath: /opt/flink/lib/flink-sql-connector-kafka.jar",
		"subPath: corejars/flink-sql-connector-kafka.jar",
	} {
		if !strings.Contains(yaml, want) {
			t.Fatalf("Kafka FlinkDeployment missing %q:\n%s", want, yaml)
		}
	}
}

func TestNormalizeKafkaJSONSchemaTakesPrecedenceOverFields(t *testing.T) {
	config, table, err := normalizeKafkaJobConfig(domain.KafkaJobConfig{
		ConsumerGroup: "orders-group",
		JSONSchema:    `{"type":"object","properties":{"id":{"type":"integer"}}}`,
		Fields: []domain.KafkaField{
			{Name: "wrong", DataType: "STRING", Nullable: true},
		},
	}, domain.SourceInstance{Type: domain.SourceTypeKafka, ConsumerGroup: "source-group", Topic: "orders"}, domain.SourceTable{TableName: "orders"})
	if err != nil {
		t.Fatal(err)
	}
	if len(config.Fields) != 1 || config.Fields[0].Name != "id" || len(table.Columns) != 1 || table.Columns[0].Name != "id" {
		t.Fatalf("JSON Schema did not take precedence: config=%+v table=%+v", config, table)
	}
}

func TestNormalizeKafkaRejectsUnsafeFieldType(t *testing.T) {
	_, _, err := normalizeKafkaJobConfig(domain.KafkaJobConfig{
		ConsumerGroup: "orders-group",
		Fields:        []domain.KafkaField{{Name: "id", DataType: "STRING); DROP TABLE users; --"}},
	}, domain.SourceInstance{Type: domain.SourceTypeKafka, Topic: "orders"}, domain.SourceTable{TableName: "orders"})
	if err == nil || !strings.Contains(err.Error(), "类型") {
		t.Fatalf("normalizeKafkaJobConfig() error = %v, want unsupported type error", err)
	}
}

func TestBuildKafkaSQLHonorsCustomSQLAndStillInjectsKafkaBootstrap(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		AmoroRestURI:      "http://amoro.example/rest",
		AmoroWarehouse:    "catalog",
		AmoroUsername:     "test-user",
		AmoroPassword:     "test-password",
		S3Endpoint:        "http://minio.example:9000",
		S3PathStyleAccess: "true",
		S3AccessKey:       "test-access",
		S3SecretKey:       "test-secret",
	}}
	job := domain.SyncJob{
		ID:             "job-kafka-custom",
		SQLMode:        domain.SQLModeCustom,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		SQLOverride:    "INSERT INTO `orders` SELECT `id`, CURRENT_TIMESTAMP AS ingest_ts FROM default_catalog.default_database.job_kafka_custom_orders_events_kafka;",
		CDC: domain.CDCConfig{Kafka: &domain.KafkaJobConfig{
			ConsumerGroup: "orders-group",
			Fields:        []domain.KafkaField{{Name: "id", DataType: "BIGINT", Nullable: false}},
		}},
	}
	source := domain.SourceInstance{Type: domain.SourceTypeKafka, Brokers: "kafka:9092", Topic: "orders.events", ConsumerGroup: "source-group"}
	table := domain.SourceTable{DatabaseName: "kafka", TableName: "orders.events"}

	sql, err := service.buildKafkaSQL(job, source, table)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"'connector' = 'kafka'",
		"'properties.group.id' = 'orders-group'",
		"INSERT INTO `orders` SELECT `id`, CURRENT_TIMESTAMP AS ingest_ts",
	} {
		if !strings.Contains(sql, want) {
			t.Fatalf("custom Kafka SQL missing %q:\n%s", want, sql)
		}
	}
	if strings.Contains(sql, "CREATE TABLE IF NOT EXISTS `orders`") {
		t.Fatalf("custom Kafka SQL unexpectedly replaced the user statement:\n%s", sql)
	}
}

func TestKafkaConnectorOptionsAvoidDuplicateReservedSecurityOptions(t *testing.T) {
	options := kafkaConnectorOptions(domain.SourceInstance{
		Type:             domain.SourceTypeKafka,
		Brokers:          "kafka:9092",
		Topic:            "orders",
		ConsumerGroup:    "source-group",
		SecurityProtocol: "SASL_PLAINTEXT",
		Username:         `reader"one`,
		Password:         `pa\\ss"word`,
		ConnectionOptions: "sasl.mechanism=SCRAM-SHA-512\n" +
			"security.protocol=PLAINTEXT\n" +
			"sasl.jaas.config=bad\n" +
			"auto.offset.reset=latest",
	}, domain.SourceTable{TableName: "orders"}, domain.KafkaJobConfig{
		ConsumerGroup: "task-group",
		StartupMode:   "latest-offset",
	})
	joined := strings.Join(options, "\n")
	if strings.Count(joined, "'properties.sasl.mechanism'") != 1 || strings.Count(joined, "'properties.sasl.jaas.config'") != 1 || strings.Contains(joined, "'properties.security.protocol' = 'PLAINTEXT'") {
		t.Fatalf("reserved Kafka options were duplicated or overridden:\n%s", joined)
	}
	if !strings.Contains(joined, `username="`+escapeKafkaJaasValue(`reader"one`)+`"`) ||
		!strings.Contains(joined, `password="`+escapeKafkaJaasValue(`pa\\ss"word`)+`"`) {
		t.Fatalf("Kafka JAAS credentials were not escaped safely:\n%s", joined)
	}
}

func TestBuildKafkaSQLAcceptsTopLevelKafkaJobConfig(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{
		AmoroRestURI:      "http://amoro.example/rest",
		AmoroWarehouse:    "catalog",
		AmoroUsername:     "test-user",
		AmoroPassword:     "test-password",
		S3Endpoint:        "http://minio.example:9000",
		S3PathStyleAccess: "true",
		S3AccessKey:       "test-access",
		S3SecretKey:       "test-secret",
	}}
	job := domain.SyncJob{
		ID:             "job-kafka-top-level",
		TargetCatalog:  "lakehouse",
		TargetDatabase: "dwd",
		TargetTable:    "orders",
		Kafka: &domain.KafkaJobConfig{
			ConsumerGroup: "task-group",
			Fields:        []domain.KafkaField{{Name: "id", DataType: "BIGINT"}},
		},
	}
	sql, err := service.buildKafkaSQL(job, domain.SourceInstance{Type: domain.SourceTypeKafka, Brokers: "kafka:9092", Topic: "orders"}, domain.SourceTable{TableName: "orders"})
	if err != nil || !strings.Contains(sql, "'properties.group.id' = 'task-group'") {
		t.Fatalf("top-level Kafka config was not honored: err=%v sql=%s", err, sql)
	}
}

func TestNormalizeKafkaJSONSchemaRejectsUnsupportedNestedType(t *testing.T) {
	_, _, err := normalizeKafkaJobConfig(domain.KafkaJobConfig{
		ConsumerGroup: "orders-group",
		JSONSchema:    `{"type":"object","properties":{"payload":{"type":"object"}}}`,
	}, domain.SourceInstance{Type: domain.SourceTypeKafka, Topic: "orders"}, domain.SourceTable{TableName: "orders"})
	if err == nil || !strings.Contains(err.Error(), "JSON Schema") {
		t.Fatalf("normalizeKafkaJobConfig() error = %v, want unsupported JSON Schema type error", err)
	}
}

func TestPatchKafkaDeploymentRuntimeUpsertsStreamingMode(t *testing.T) {
	service := &ArtifactTemplateService{cfg: config.Config{FlinkKafkaConnectorJarURL: ""}}
	for _, input := range []string{
		"spec:\n  flinkConfiguration:\n    execution.runtime-mode: BATCH\n  podTemplate:\n",
		"spec:\n  flinkConfiguration:\n    execution.runtime-mode: \"BATCH\"\n  podTemplate:\n",
		"spec:\n  flinkConfiguration:\n  podTemplate:\n",
	} {
		got := service.patchKafkaDeploymentRuntime(input)
		if !strings.Contains(got, "execution.runtime-mode: STREAMING") || strings.Contains(got, "BATCH") {
			t.Fatalf("Kafka runtime mode was not normalized:\n%s", got)
		}
	}
}
