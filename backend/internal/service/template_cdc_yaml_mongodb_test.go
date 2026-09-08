package service

import (
	"strings"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

func TestBuildMongoDBToLakehouseCDCYAMLKeepsManagedTransforms(t *testing.T) {
	service := &ArtifactTemplateService{cfg: cdcYAMLTestConfig()}
	job := domain.SyncJob{
		ID:             "job-mongodb-lakehouse",
		Name:           "events-cdc",
		JobType:        domain.JobTypeCDCYAML,
		SourceDatabase: "events",
		TargetSourceID: domain.LakehouseSourceID,
		TargetDatabase: "mongodb_sync_events",
		TargetTable:    "user_events",
		CDC: domain.CDCConfig{
			StartupMode:            domain.CDCStartupModeTimestamp,
			StartupTimestampMillis: "1786500000000",
		},
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			CaptureScope:         domain.CDCYAMLCaptureScopeTable,
			SchemaEvolution:      domain.CDCYAMLSchemaEvolutionLenient,
			IcebergFormatVersion: "2",
		},
		Resources: domain.ResourceSpec{Parallelism: 2},
	}
	source := mongoCDCSource("mongo-source", "mongo-0:27017,mongo-1:27017", "events")
	table := mongoCDCCollection("collection-events", "events", "user_events")

	yaml, err := service.buildCDCYAMLForEndpoints(job, source, domain.SourceInstance{}, []domain.SourceTable{table})
	if err != nil {
		t.Fatalf("buildCDCYAMLForEndpoints() error = %v", err)
	}

	for _, want := range []string{
		`type: mongodb`,
		`hosts: "mongo-0:27017,mongo-1:27017"`,
		`database: "events"`,
		`collections: "events.user_events"`,
		`scheme: "mongodb+srv"`,
		`connection.options: "authSource=admin&replicaSet=rs0"`,
		`scan.startup.mode: "timestamp"`,
		`scan.startup.timestamp-millis: "1786500000000"`,
		`type: iceberg`,
		`table.properties.write.upsert.enabled: "true"`,
		`transform:`,
		`projection: "*, 'mongodb.events.user_events' AS data_source`,
		`localtimestamp AS ingest_ts`,
		`'CDC' AS cdc_op`,
		`DATE_FORMAT(localtimestamp, 'yyyyMMddHHmmss') AS batch_id`,
		`sink-table: "mongodb_sync_events.user_events"`,
		`transform.decimal.precision.mode: UP_TO_38`,
	} {
		if !strings.Contains(yaml, want) {
			t.Fatalf("generated MongoDB ingress YAML missing %q:\n%s", want, yaml)
		}
	}
	for _, forbidden := range []string{
		`server-id:`,
		`server-time-zone:`,
		`treat-tinyint1-as-boolean.enabled:`,
	} {
		if strings.Contains(yaml, forbidden) {
			t.Fatalf("generated MongoDB ingress YAML should not contain %q:\n%s", forbidden, yaml)
		}
	}
}

func TestBuildMongoDBDatabaseToLakehouseUsesWildcardAndManagedFields(t *testing.T) {
	service := &ArtifactTemplateService{cfg: cdcYAMLTestConfig()}
	job := domain.SyncJob{
		ID:             "job-mongodb-database-lakehouse",
		Name:           "events-database-cdc",
		JobType:        domain.JobTypeCDCYAML,
		SourceDatabase: "events",
		SourceTable:    "*",
		TargetSourceID: domain.LakehouseSourceID,
		TargetDatabase: "mongodb_sync_events",
		TargetTable:    "*",
		CDC:            domain.CDCConfig{StartupMode: domain.CDCStartupModeLatestOffset},
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			CaptureScope:         domain.CDCYAMLCaptureScopeDatabase,
			SchemaEvolution:      domain.CDCYAMLSchemaEvolutionEvolve,
			IcebergFormatVersion: "2",
		},
		Resources: domain.ResourceSpec{Parallelism: 3},
	}
	source := mongoCDCSource("mongo-source", "mongo-0:27017", "events")

	yaml, err := service.buildCDCYAMLForEndpoints(job, source, domain.SourceInstance{}, nil)
	if err != nil {
		t.Fatalf("buildCDCYAMLForEndpoints() error = %v", err)
	}

	for _, want := range []string{
		`collections: "events.\\.*"`,
		`source-table: "events.\\.*"`,
		`projection: "*, 'mongodb.' || __namespace_name__ || '.' || __table_name__ AS data_source`,
		`localtimestamp AS ingest_ts`,
		`sink-table: "mongodb_sync_events.<>"`,
		`replace-symbol: "<>"`,
		`schema.change.behavior: "evolve"`,
	} {
		if !strings.Contains(yaml, want) {
			t.Fatalf("generated MongoDB database ingress YAML missing %q:\n%s", want, yaml)
		}
	}
}

func TestBuildMongoDBToMongoDBCDCYAMLOmitsLakehouseTransforms(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-mongodb-mongodb",
		Name:           "events-replica-cdc",
		JobType:        domain.JobTypeCDCYAML,
		SourceDatabase: "events",
		TargetSourceID: "mongo-target",
		TargetDatabase: "events_replica",
		TargetTable:    "user_events",
		CDC:            domain.CDCConfig{StartupMode: domain.CDCStartupModeLatestOffset},
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			CaptureScope: domain.CDCYAMLCaptureScopeTable,
		},
		Resources: domain.ResourceSpec{Parallelism: 1},
	}
	source := mongoCDCSource("mongo-source", "mongo-source:27017", "events")
	target := mongoCDCSource("mongo-target", "mongo-target:27017", "events_replica")
	table := mongoCDCCollection("collection-events", "events", "user_events")

	yaml, err := service.buildCDCYAMLForEndpoints(job, source, target, []domain.SourceTable{table})
	if err != nil {
		t.Fatalf("buildCDCYAMLForEndpoints() error = %v", err)
	}

	for _, want := range []string{
		`name: "mongodb-source"`,
		`collections: "events.user_events"`,
		`name: "mongodb-sink"`,
		`hosts: "mongo-target:27017"`,
		`database: "events_replica"`,
		`source-table: "events.user_events"`,
		`sink-table: "events_replica.user_events"`,
	} {
		if !strings.Contains(yaml, want) {
			t.Fatalf("generated MongoDB direct YAML missing %q:\n%s", want, yaml)
		}
	}
	for _, forbidden := range []string{
		`transform:`,
		`data_source`,
		`ingest_ts`,
		`cdc_op`,
		`type: iceberg`,
		`write.upsert.enabled`,
		`schema.change.behavior`,
	} {
		if strings.Contains(yaml, forbidden) {
			t.Fatalf("generated MongoDB direct YAML should not contain %q:\n%s", forbidden, yaml)
		}
	}
}

func TestBuildMongoDBDatabaseToMongoDBUsesSameNameRoute(t *testing.T) {
	service := &ArtifactTemplateService{}
	job := domain.SyncJob{
		ID:             "job-mongodb-database-mongodb",
		Name:           "events-database-replica",
		JobType:        domain.JobTypeCDCYAML,
		SourceDatabase: "events",
		SourceTable:    "*",
		TargetSourceID: "mongo-target",
		TargetDatabase: "events_replica",
		TargetTable:    "*",
		CDC:            domain.CDCConfig{StartupMode: domain.CDCStartupModeInitial},
		CDCYAMLConfig: &domain.CDCYAMLJobConfig{
			CaptureScope: domain.CDCYAMLCaptureScopeDatabase,
		},
		Resources: domain.ResourceSpec{Parallelism: 2},
	}
	source := mongoCDCSource("mongo-source", "mongo-source:27017", "events")
	target := mongoCDCSource("mongo-target", "mongo-target:27017", "events_replica")

	yaml, err := service.buildCDCYAMLForEndpoints(job, source, target, nil)
	if err != nil {
		t.Fatalf("buildCDCYAMLForEndpoints() error = %v", err)
	}

	for _, want := range []string{
		`collections: "events.\\.*"`,
		`source-table: "events.\\.*"`,
		`sink-table: "events_replica.<>"`,
		`replace-symbol: "<>"`,
	} {
		if !strings.Contains(yaml, want) {
			t.Fatalf("generated MongoDB database direct YAML missing %q:\n%s", want, yaml)
		}
	}
	if strings.Contains(yaml, "transform:") {
		t.Fatalf("MongoDB database direct YAML must not contain transform:\n%s", yaml)
	}
}

func TestNormalizeCDCYAMLConfigClearsTransformsForExternalTarget(t *testing.T) {
	job := domain.SyncJob{
		ID:             "job-external-target-config",
		TargetSourceID: "mongo-target",
		CDC: domain.CDCConfig{TableTransforms: []domain.CDCYAMLTableTransform{
			{SourceTableID: "collection-events", PrimaryKeys: []string{"_id"}},
		}},
	}
	config := normalizeCDCYAMLConfigInput(domain.CDCYAMLJobConfig{
		CaptureScope:                domain.CDCYAMLCaptureScopeTable,
		SourceTableIDs:              []string{"collection-events"},
		TransformFilterEnabled:      true,
		TransformFilter:             "status = 'ACTIVE'",
		TransformPrimaryKeysEnabled: true,
		TransformPrimaryKeys:        []string{"_id"},
	}, job, mongoCDCCollection("collection-events", "events", "user_events"), nil, time.Now())

	if config.TransformFilterEnabled || config.TransformPrimaryKeysEnabled || len(config.TableTransforms) > 0 {
		t.Fatalf("external target retained lakehouse transforms: %+v", config)
	}
}

func cdcYAMLTestConfig() config.Config {
	return config.Config{
		AmoroRestURI:      "http://amoro-rest",
		AmoroWarehouse:    "catalog-amoro",
		AmoroUsername:     "admin",
		AmoroPassword:     "amoro-secret",
		S3Endpoint:        "http://minio:9000",
		S3PathStyleAccess: "true",
		S3AccessKey:       "ak",
		S3SecretKey:       "sk",
	}
}

func mongoCDCSource(id string, hosts string, database string) domain.SourceInstance {
	return domain.SourceInstance{
		ID:                id,
		Type:              domain.SourceTypeMongoDB,
		Protocol:          "mongodb+srv",
		Host:              hosts,
		DatabaseName:      database,
		Username:          "cdc-user",
		Password:          "cdc-secret",
		ConnectionOptions: "authSource=admin&replicaSet=rs0",
	}
}

func mongoCDCCollection(id string, database string, collection string) domain.SourceTable {
	return domain.SourceTable{
		ID:           id,
		DatabaseName: database,
		TableName:    collection,
		PrimaryKey:   "_id",
		Columns: []domain.SourceColumn{
			{Name: "_id", DataType: "string", IsPrimaryKey: true},
			{Name: "event_time", DataType: "timestamp"},
			{Name: "payload", DataType: "string"},
		},
	}
}
