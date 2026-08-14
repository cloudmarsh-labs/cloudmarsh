package store

import (
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestAccelerationCursorJobDefinitionIncludesSourceTargetAndFieldOrder(t *testing.T) {
	base := domain.SyncJob{
		SourceCatalog:  "lakehouse",
		SourceDatabase: "analytics",
		SourceTable:    "orders",
		TargetSourceID: "clickhouse-prod",
		TargetDatabase: "analytics",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeIncremental,
		Incremental: domain.IncrementalConfig{
			Enabled: true,
			Conditions: []domain.IncrementalCondition{
				{Field: "updated_at"},
				{Field: "id"},
			},
		},
	}
	same := base
	if !sameIncrementalCursorJobDefinition(base, same) {
		t.Fatal("identical acceleration definitions should match")
	}
	reordered := base
	reordered.Incremental.Conditions = []domain.IncrementalCondition{{Field: "id"}, {Field: "updated_at"}}
	if sameIncrementalCursorJobDefinition(base, reordered) {
		t.Fatal("cursor field order changes must invalidate an in-flight cursor commit")
	}
	changedTable := base
	changedTable.SourceTable = "orders_v2"
	if sameIncrementalCursorJobDefinition(base, changedTable) {
		t.Fatal("source table changes must invalidate an in-flight cursor commit")
	}
}
