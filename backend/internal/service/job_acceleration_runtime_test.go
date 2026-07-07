package service

import (
	"strings"
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestPlanJobAccelerationMissingDDL(t *testing.T) {
	preview := JobAccelerationPreview{
		TargetDatabase: "analytics",
		TargetTable:    "orders",
		DDL: strings.Join([]string{
			"CREATE DATABASE IF NOT EXISTS `analytics` ON CLUSTER '{cluster}'",
			"CREATE TABLE IF NOT EXISTS `analytics`.`orders_local` ON CLUSTER '{cluster}' ( `order_id` Int64 ) ENGINE = MergeTree ORDER BY (`order_id`)",
			"CREATE TABLE IF NOT EXISTS `analytics`.`orders` ON CLUSTER '{cluster}' AS `analytics`.`orders_local` ENGINE = Distributed( '{cluster}', 'analytics', 'orders_local', rand() )",
		}, ";\n\n") + ";",
	}

	statements := collectJobAccelerationDDLStatements(preview)
	missing, err := planJobAccelerationMissingDDL(preview, statements, jobAccelerationClickHouseReadyState{
		databaseExists: true,
		localTable: jobAccelerationClickHouseTableState{
			exists: false,
		},
		targetTable: jobAccelerationClickHouseTableState{
			exists: false,
		},
	})
	if err != nil {
		t.Fatalf("planJobAccelerationMissingDDL() error = %v", err)
	}
	if len(missing) != 2 {
		t.Fatalf("len(missing) = %d, want 2", len(missing))
	}
	if !strings.Contains(missing[0], "`orders_local`") {
		t.Fatalf("missing[0] = %q, want local table DDL", missing[0])
	}
	if !strings.Contains(missing[1], "ENGINE = Distributed") {
		t.Fatalf("missing[1] = %q, want distributed table DDL", missing[1])
	}
}

func TestPlanJobAccelerationMissingDDLRequiresStatements(t *testing.T) {
	preview := JobAccelerationPreview{
		TargetDatabase: "analytics",
		TargetTable:    "orders",
		DDL:            "CREATE DATABASE IF NOT EXISTS `analytics`;",
	}

	_, err := planJobAccelerationMissingDDL(preview, collectJobAccelerationDDLStatements(preview), jobAccelerationClickHouseReadyState{
		databaseExists: true,
		localTable: jobAccelerationClickHouseTableState{
			exists: false,
		},
		targetTable: jobAccelerationClickHouseTableState{
			exists: true,
			engine: "Distributed",
		},
	})
	if err == nil || !strings.Contains(err.Error(), "missing local table statement") {
		t.Fatalf("planJobAccelerationMissingDDL() error = %v, want missing local table statement", err)
	}
}

func TestIsJobAccelerationClickHouseReadyState(t *testing.T) {
	ready := jobAccelerationClickHouseReadyState{
		databaseExists: true,
		localTable: jobAccelerationClickHouseTableState{
			exists: true,
			engine: "ReplicatedReplacingMergeTree",
		},
		targetTable: jobAccelerationClickHouseTableState{
			exists: true,
			engine: "Distributed",
		},
	}
	if !isJobAccelerationClickHouseReadyState(ready) {
		t.Fatalf("isJobAccelerationClickHouseReadyState(%s) = false, want true", describeJobAccelerationClickHouseReadyState(ready))
	}

	notReady := jobAccelerationClickHouseReadyState{
		databaseExists: true,
		localTable: jobAccelerationClickHouseTableState{
			exists: true,
			engine: "Distributed",
		},
		targetTable: jobAccelerationClickHouseTableState{
			exists: true,
			engine: "MergeTree",
		},
	}
	if isJobAccelerationClickHouseReadyState(notReady) {
		t.Fatalf("isJobAccelerationClickHouseReadyState(%s) = true, want false", describeJobAccelerationClickHouseReadyState(notReady))
	}
}

func TestJobAccelerationClusterAllReplicasSystemTableUsesClickHouseMacro(t *testing.T) {
	tests := []struct {
		name  string
		table string
		want  string
	}{
		{
			name:  "databases",
			table: "databases",
			want:  "clusterAllReplicas('{cluster}', system.databases)",
		},
		{
			name:  "tables",
			table: "tables",
			want:  "clusterAllReplicas('{cluster}', system.tables)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := jobAccelerationClusterAllReplicasSystemTable("lakehouse-ck-ha", tt.table); got != tt.want {
				t.Fatalf("jobAccelerationClusterAllReplicasSystemTable() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestJobAccelerationClusterAllReplicasSystemTableRejectsUnexpectedTable(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("jobAccelerationClusterAllReplicasSystemTable() did not panic for unsupported system table")
		}
	}()

	_ = jobAccelerationClusterAllReplicasSystemTable("{cluster}", "clusters")
}

func TestJobAccelerationObservedStateKeepsReconcilingPending(t *testing.T) {
	state, message := mapObservedJobAccelerationState(&FlinkObservedJob{State: "RECONCILING"})
	if state != domain.JobAccelerationStatePending {
		t.Fatalf("mapObservedJobAccelerationState(RECONCILING) = %q, want %q", state, domain.JobAccelerationStatePending)
	}
	if !strings.Contains(message, "等待") {
		t.Fatalf("mapObservedJobAccelerationState(RECONCILING) message = %q, want waiting message", message)
	}

	if status := jobAccelerationJobRunStatus("RECONCILING"); status != domain.JobRunStatusDeploying {
		t.Fatalf("jobAccelerationJobRunStatus(RECONCILING) = %q, want %q", status, domain.JobRunStatusDeploying)
	}
}

func TestJobAccelerationObservedStateMapsOnlyRunningAsRunning(t *testing.T) {
	state, _ := mapObservedJobAccelerationState(&FlinkObservedJob{State: "RUNNING"})
	if state != domain.JobAccelerationStateRunning {
		t.Fatalf("mapObservedJobAccelerationState(RUNNING) = %q, want %q", state, domain.JobAccelerationStateRunning)
	}

	if status := jobAccelerationJobRunStatus("RUNNING"); status != domain.JobRunStatusRunning {
		t.Fatalf("jobAccelerationJobRunStatus(RUNNING) = %q, want %q", status, domain.JobRunStatusRunning)
	}
}
