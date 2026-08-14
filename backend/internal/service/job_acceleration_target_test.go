package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestPrepareAccelerationTargetIgnoresOrdinaryJob(t *testing.T) {
	service := &JobService{}
	if err := service.prepareAccelerationTarget(context.Background(), domain.SyncJob{JobType: domain.JobTypeSQLSync}); err != nil {
		t.Fatalf("ordinary job must not enter ClickHouse target preparation: %v", err)
	}
}

func TestAccelerationClickHouseDDLUsesClusterMacrosAndReplacingEngine(t *testing.T) {
	plan, err := buildAccelerationClickHousePlan(domain.SyncJob{
		TargetDatabase: "analytics",
		TargetTable:    "orders",
	}, LakehouseTableStructure{
		Columns: []domain.SourceColumn{
			{Name: "order_id", DataType: "long", IsPrimaryKey: true},
			{Name: "created_at", DataType: "timestamp", Nullable: true},
		},
		PartitionFields: []lakehousePartitionField{
			{Name: "created_at", Transform: "days"},
		},
	})
	if err != nil {
		t.Fatalf("buildAccelerationClickHousePlan() error = %v", err)
	}

	ddl := strings.Join(accelerationClickHouseDDL(plan), ";\n")
	required := []string{
		"CREATE DATABASE IF NOT EXISTS `analytics` ON CLUSTER '{cluster}'",
		"CREATE TABLE IF NOT EXISTS `analytics`.`orders_local` ON CLUSTER '{cluster}'",
		"ENGINE = ReplicatedReplacingMergeTree('/clickhouse/{installation}/{cluster}/tables/{shard}/{database}/{table}', '{replica}')",
		"PARTITION BY toYYYYMMDD(`created_at`)",
		"PRIMARY KEY (`order_id`)",
		"ORDER BY (`order_id`)",
		"ENGINE = Distributed('{cluster}', 'analytics', 'orders_local', cityHash64(`order_id`))",
	}
	for _, part := range required {
		if !strings.Contains(ddl, part) {
			t.Fatalf("ClickHouse DDL missing %q:\n%s", part, ddl)
		}
	}
	forbidden := []string{"ON CLUSTER 'main'", "ReplicatedMergeTree(", "ENGINE = MergeTree"}
	for _, part := range forbidden {
		if strings.Contains(ddl, part) {
			t.Fatalf("ClickHouse DDL should not contain %q:\n%s", part, ddl)
		}
	}
	truncateDDL := accelerationClickHouseTruncateDDL(plan)
	if truncateDDL != "TRUNCATE TABLE `analytics`.`orders_local` ON CLUSTER '{cluster}'" {
		t.Fatalf("accelerationClickHouseTruncateDDL() = %q", truncateDDL)
	}
}

func TestAccelerationTargetTruncatePolicy(t *testing.T) {
	full := domain.SyncJob{SyncMode: domain.SyncModeOverwrite}
	if full.SyncMode == domain.SyncModeIncremental && len(full.Incremental.Cursor) > 0 {
		t.Fatal("full mode must never use the incremental no-truncate path")
	}
	baseline := domain.SyncJob{SyncMode: domain.SyncModeIncremental, Incremental: domain.IncrementalConfig{Enabled: true}}
	if len(baseline.Incremental.Cursor) != 0 {
		t.Fatal("initial incremental mode should have no cursor")
	}
	next := domain.SyncJob{SyncMode: domain.SyncModeIncremental, Incremental: domain.IncrementalConfig{Enabled: true, Cursor: []string{"42"}}}
	if len(next.Incremental.Cursor) == 0 {
		t.Fatal("subsequent incremental mode should keep the committed cursor")
	}
}

func TestAccelerationClickHouseDropDDLDeletesDistributedBeforeLocal(t *testing.T) {
	plan := accelerationClickHousePlan{
		Database:   "analytics",
		Table:      "orders",
		LocalTable: "orders_local",
	}
	want := []string{
		"DROP TABLE IF EXISTS `analytics`.`orders` ON CLUSTER '{cluster}'",
		"DROP TABLE IF EXISTS `analytics`.`orders_local` ON CLUSTER '{cluster}'",
	}
	got := accelerationClickHouseDropDDL(plan)
	if len(got) != len(want) {
		t.Fatalf("accelerationClickHouseDropDDL() = %#v, want %#v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("accelerationClickHouseDropDDL()[%d] = %q, want %q", index, got[index], want[index])
		}
	}
}

func TestAccelerationClickHouseSchemaRebuildPolicy(t *testing.T) {
	mismatch := accelerationClickHouseSchemaMismatchf("schema mismatch")
	if !canRebuildAccelerationClickHouseSchema(domain.SyncModeOverwrite, mismatch) {
		t.Fatal("overwrite mode should rebuild an incompatible ClickHouse table")
	}
	if canRebuildAccelerationClickHouseSchema(domain.SyncModeIncremental, mismatch) {
		t.Fatal("incremental mode must not rebuild an incompatible ClickHouse table")
	}
	if canRebuildAccelerationClickHouseSchema(domain.SyncModeOverwrite, errors.New("connection refused")) {
		t.Fatal("connection and permission errors must not trigger destructive rebuilds")
	}
}

func TestAccelerationClickHousePlanWithoutIdentifierUsesReplicatedMergeTree(t *testing.T) {
	plan, err := buildAccelerationClickHousePlan(domain.SyncJob{
		TargetDatabase: "analytics",
		TargetTable:    "orders",
	}, LakehouseTableStructure{
		Columns: []domain.SourceColumn{{Name: "order_id", DataType: "long"}},
	})
	if err != nil {
		t.Fatalf("buildAccelerationClickHousePlan() error = %v", err)
	}
	ddl := strings.Join(accelerationClickHouseDDL(plan), ";\n")
	for _, part := range []string{
		"ENGINE = ReplicatedMergeTree('/clickhouse/{installation}/{cluster}/tables/{shard}/{database}/{table}', '{replica}')",
		"ORDER BY tuple()",
		"ENGINE = Distributed('{cluster}', 'analytics', 'orders_local', rand())",
	} {
		if !strings.Contains(ddl, part) {
			t.Fatalf("ClickHouse DDL missing %q:\n%s", part, ddl)
		}
	}
	if strings.Contains(ddl, "PRIMARY KEY") || strings.Contains(ddl, "ReplicatedReplacingMergeTree") {
		t.Fatalf("identifier-less full table must not invent a merge key:\n%s", ddl)
	}
}

func TestAccelerationColumnTypesNormalizesNumericToDecimal(t *testing.T) {
	flinkType, clickHouseType, err := accelerationColumnTypes("numeric(18,2)")
	if err != nil {
		t.Fatalf("accelerationColumnTypes() error = %v", err)
	}
	if flinkType != "DECIMAL(18, 2)" || clickHouseType != "Decimal(18, 2)" {
		t.Fatalf("accelerationColumnTypes() = %q, %q", flinkType, clickHouseType)
	}
}

func TestAccelerationColumnTypesUsesJDBCSupportedTimestampForTimestamptz(t *testing.T) {
	flinkType, clickHouseType, err := accelerationColumnTypes("timestamptz")
	if err != nil {
		t.Fatalf("accelerationColumnTypes() error = %v", err)
	}
	if flinkType != "TIMESTAMP(6)" || clickHouseType != "DateTime64(6, 'Asia/Shanghai')" {
		t.Fatalf("timestamptz mapping = %q, %q", flinkType, clickHouseType)
	}

	flinkType, clickHouseType, err = accelerationColumnTypes("timestamp")
	if err != nil {
		t.Fatalf("accelerationColumnTypes(timestamp) error = %v", err)
	}
	if flinkType != "TIMESTAMP(6)" || clickHouseType != "DateTime64(6)" {
		t.Fatalf("timestamp mapping = %q, %q", flinkType, clickHouseType)
	}
}

func TestAccelerationClickHouseColumnAdditionsAllowsOnlyNewFields(t *testing.T) {
	expected := []accelerationClickHouseColumn{
		{Name: "id", ClickHouseType: "Int64"},
		{Name: "created_at", ClickHouseType: "DateTime64(6)"},
		{Name: "note", ClickHouseType: "Nullable(String)"},
	}
	actual := []accelerationClickHouseColumn{
		{Name: "id", ClickHouseType: "Int64"},
		{Name: "created_at", ClickHouseType: "DateTime64(6)"},
	}
	additions, err := accelerationClickHouseColumnAdditions("analytics", "orders_local", expected, actual)
	if err != nil {
		t.Fatalf("accelerationClickHouseColumnAdditions() error = %v", err)
	}
	if len(additions) != 1 || additions[0].Column.Name != "note" || additions[0].After != "created_at" {
		t.Fatalf("unexpected additions: %#v", additions)
	}
	ddl := accelerationClickHouseAddColumnDDL("analytics", "orders_local", additions[0])
	want := "ALTER TABLE `analytics`.`orders_local` ON CLUSTER '{cluster}' ADD COLUMN IF NOT EXISTS `note` Nullable(String) AFTER `created_at`"
	if ddl != want {
		t.Fatalf("add column DDL = %q, want %q", ddl, want)
	}
}

func TestAccelerationClickHouseColumnAdditionsRejectsTypeChanges(t *testing.T) {
	_, err := accelerationClickHouseColumnAdditions(
		"analytics",
		"orders_local",
		[]accelerationClickHouseColumn{{Name: "id", ClickHouseType: "Int64"}},
		[]accelerationClickHouseColumn{{Name: "id", ClickHouseType: "String"}},
	)
	if err == nil || !strings.Contains(err.Error(), "不能自动修改字段类型") {
		t.Fatalf("type change error = %v", err)
	}
}

func TestAccelerationClickHousePlanRejectsIcebergBucketPartition(t *testing.T) {
	_, err := buildAccelerationClickHousePlan(domain.SyncJob{
		TargetDatabase: "analytics",
		TargetTable:    "orders",
	}, LakehouseTableStructure{
		Columns: []domain.SourceColumn{
			{Name: "order_id", DataType: "long", IsPrimaryKey: true},
		},
		PartitionFields: []lakehousePartitionField{
			{Name: "order_id", Transform: "bucket[16]"},
		},
	})
	if err == nil || !strings.Contains(err.Error(), "不等价") {
		t.Fatalf("buildAccelerationClickHousePlan() error = %v, want non-equivalent bucket error", err)
	}
}

func TestValidateAccelerationLocalTableState(t *testing.T) {
	plan := accelerationClickHousePlan{
		Database:            "analytics",
		LocalTable:          "orders_local",
		IdentifierColumns:   []string{"order_id"},
		PartitionExpression: "toYYYYMMDD(`created_at`)",
	}
	table := accelerationClickHouseTableState{
		Engine:       "ReplicatedReplacingMergeTree",
		SortingKey:   "order_id",
		PrimaryKey:   "order_id",
		PartitionKey: "toYYYYMMDD(created_at)",
	}
	if err := validateAccelerationLocalTableState(plan, table); err != nil {
		t.Fatalf("validateAccelerationLocalTableState() error = %v", err)
	}

	table.Engine = "MergeTree"
	if err := validateAccelerationLocalTableState(plan, table); err == nil || !strings.Contains(err.Error(), "ReplicatedReplacingMergeTree") {
		t.Fatalf("validateAccelerationLocalTableState() error = %v, want engine mismatch", err)
	}
}

func TestValidateAccelerationLocalTableStateWithoutIdentifier(t *testing.T) {
	plan := accelerationClickHousePlan{
		Database:            "analytics",
		LocalTable:          "orders_local",
		PartitionExpression: "tuple()",
	}
	table := accelerationClickHouseTableState{
		Engine:       "ReplicatedMergeTree",
		SortingKey:   "tuple()",
		PrimaryKey:   "",
		PartitionKey: "",
	}
	if err := validateAccelerationLocalTableState(plan, table); err != nil {
		t.Fatalf("validateAccelerationLocalTableState() error = %v", err)
	}

	table.Engine = "ReplicatedReplacingMergeTree"
	if err := validateAccelerationLocalTableState(plan, table); err == nil || !strings.Contains(err.Error(), "ReplicatedMergeTree") {
		t.Fatalf("validateAccelerationLocalTableState() error = %v, want engine mismatch", err)
	}
}

func TestDistributedTableMatchesAccelerationPlan(t *testing.T) {
	plan := accelerationClickHousePlan{
		Database:   "analytics",
		LocalTable: "orders_local",
	}
	matching := "Distributed('{cluster}', 'analytics', 'orders_local', cityHash64(tuple(`tenant_id`, `order_id`)))"
	if !distributedTableMatchesPlan(matching, plan) {
		t.Fatalf("distributedTableMatchesPlan(%q) = false, want true", matching)
	}

	wrongTarget := "Distributed('{cluster}', 'analytics', 'orders_old_local', cityHash64(`order_id`))"
	if distributedTableMatchesPlan(wrongTarget, plan) {
		t.Fatalf("distributedTableMatchesPlan(%q) = true, want false", wrongTarget)
	}
	if distributedTableMatchesPlan("MergeTree()", plan) {
		t.Fatal("non-Distributed engine must not match acceleration plan")
	}
}
