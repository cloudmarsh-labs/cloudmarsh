package service

import "testing"

func TestCurrentIcebergSnapshotSelection(t *testing.T) {
	t.Run("prefers current snapshot id", func(t *testing.T) {
		metadata := map[string]any{
			"current-snapshot-id": 1001,
			"snapshots": []any{
				map[string]any{"snapshot-id": 1000, "summary": map[string]any{"total-records": "9"}},
				map[string]any{"snapshot-id": 1001, "summary": map[string]any{"total-records": "10"}},
			},
		}

		snapshot := currentIcebergSnapshot(metadata)
		if snapshot == nil || numberString(snapshot["snapshot-id"]) != "1001" {
			t.Fatalf("currentIcebergSnapshot() = %#v, want snapshot-id 1001", snapshot)
		}
	})

	t.Run("falls back to refs main snapshot", func(t *testing.T) {
		metadata := map[string]any{
			"refs": map[string]any{
				"main": map[string]any{"snapshot-id": 2002},
			},
			"snapshots": []any{
				map[string]any{"snapshot-id": 2001},
				map[string]any{"snapshot-id": 2002},
			},
		}

		snapshot := currentIcebergSnapshot(metadata)
		if snapshot == nil || numberString(snapshot["snapshot-id"]) != "2002" {
			t.Fatalf("currentIcebergSnapshot() = %#v, want snapshot-id 2002", snapshot)
		}
	})

	t.Run("falls back to last snapshot when current id is missing", func(t *testing.T) {
		metadata := map[string]any{
			"current-snapshot-id": 3000,
			"snapshots": []any{
				map[string]any{"snapshot-id": 3001},
				map[string]any{"snapshot-id": 3002},
			},
		}

		snapshot := currentIcebergSnapshot(metadata)
		if snapshot == nil || numberString(snapshot["snapshot-id"]) != "3002" {
			t.Fatalf("currentIcebergSnapshot() = %#v, want snapshot-id 3002", snapshot)
		}
	})

	t.Run("returns nil without snapshots", func(t *testing.T) {
		if snapshot := currentIcebergSnapshot(map[string]any{}); snapshot != nil {
			t.Fatalf("currentIcebergSnapshot() = %#v, want nil", snapshot)
		}
	})
}

func TestSnapshotSummaryValueUsesSelectedSnapshot(t *testing.T) {
	metadata := map[string]any{
		"refs": map[string]any{
			"main": map[string]any{"snapshot-id": 4002},
		},
		"snapshots": []any{
			map[string]any{
				"snapshot-id": 4001,
				"summary":     map[string]any{"total-records": "11"},
			},
			map[string]any{
				"snapshot-id": 4002,
				"summary":     map[string]any{"total-records": "22"},
			},
		},
	}

	if got := snapshotSummaryValue(metadata, "total-records"); got != "22" {
		t.Fatalf("snapshotSummaryValue() = %q, want 22", got)
	}
}

func TestIcebergSnapshotsSkipsRowsWithoutSnapshotID(t *testing.T) {
	metadata := map[string]any{
		"snapshots": []any{
			map[string]any{
				"snapshot-id":   5001,
				"operation":     "replace",
				"manifest-list": "s3://warehouse/metadata/snap-5001.avro",
			},
			map[string]any{
				"snapshot-id": "",
				"summary":     map[string]any{"operation": "append"},
			},
			"not-a-map",
		},
	}

	snapshots := icebergSnapshots(metadata)
	if len(snapshots) != 1 {
		t.Fatalf("len(icebergSnapshots()) = %d, want 1", len(snapshots))
	}
	if snapshots[0].ID != "5001" {
		t.Fatalf("snapshot ID = %q, want 5001", snapshots[0].ID)
	}
	if snapshots[0].Operation != "replace" {
		t.Fatalf("snapshot Operation = %q, want replace", snapshots[0].Operation)
	}
}

func TestSnapshotTimestampRejectsInvalidMillis(t *testing.T) {
	if got := snapshotTimestamp(map[string]any{"timestamp-ms": "not-a-number"}); got != nil {
		t.Fatalf("snapshotTimestamp() = %#v, want nil", got)
	}
}

func TestSelectBackfillSnapshotReturnsAllUnseenSnapshots(t *testing.T) {
	snapshots := []LakehouseSnapshot{
		{ID: "s1"},
		{ID: "s2"},
		{ID: "s3"},
	}

	selection, ok := selectBackfillSnapshot(snapshots, "s1")
	if !ok {
		t.Fatalf("selectBackfillSnapshot() ok = false, want true")
	}
	if selection.Snapshot.ID != "s3" {
		t.Fatalf("selection.Snapshot.ID = %q, want s3", selection.Snapshot.ID)
	}
	if selection.UnseenCount != 2 {
		t.Fatalf("selection.UnseenCount = %d, want 2", selection.UnseenCount)
	}
	if len(selection.Snapshots) != 2 || selection.Snapshots[0].ID != "s2" || selection.Snapshots[1].ID != "s3" {
		t.Fatalf("selection.Snapshots = %#v, want [s2 s3]", selection.Snapshots)
	}
}

func TestSelectBackfillSnapshotWithoutOffsetScansRetainedSnapshots(t *testing.T) {
	snapshots := []LakehouseSnapshot{
		{ID: "s1"},
		{ID: "s2"},
		{ID: "s3"},
	}

	selection, ok := selectBackfillSnapshot(snapshots, "")
	if !ok {
		t.Fatalf("selectBackfillSnapshot() ok = false, want true")
	}
	if !selection.Initial {
		t.Fatalf("selection.Initial = false, want true")
	}
	if selection.Snapshot.ID != "s3" {
		t.Fatalf("selection.Snapshot.ID = %q, want s3", selection.Snapshot.ID)
	}
	if selection.UnseenCount != 3 {
		t.Fatalf("selection.UnseenCount = %d, want 3", selection.UnseenCount)
	}
	if len(selection.Snapshots) != 3 || selection.Snapshots[0].ID != "s1" || selection.Snapshots[1].ID != "s2" || selection.Snapshots[2].ID != "s3" {
		t.Fatalf("selection.Snapshots = %#v, want [s1 s2 s3]", selection.Snapshots)
	}
}

func TestSelectBackfillSnapshotWhenOffsetMissingScansRetainedSnapshots(t *testing.T) {
	snapshots := []LakehouseSnapshot{
		{ID: "s1"},
		{ID: "s2"},
		{ID: "s3"},
	}

	selection, ok := selectBackfillSnapshot(snapshots, "missing")
	if !ok {
		t.Fatalf("selectBackfillSnapshot() ok = false, want true")
	}
	if !selection.OffsetMissing {
		t.Fatalf("selection.OffsetMissing = false, want true")
	}
	if selection.Snapshot.ID != "s3" {
		t.Fatalf("selection.Snapshot.ID = %q, want s3", selection.Snapshot.ID)
	}
	if selection.UnseenCount != 3 {
		t.Fatalf("selection.UnseenCount = %d, want 3", selection.UnseenCount)
	}
	if len(selection.Snapshots) != 3 || selection.Snapshots[0].ID != "s1" || selection.Snapshots[1].ID != "s2" || selection.Snapshots[2].ID != "s3" {
		t.Fatalf("selection.Snapshots = %#v, want [s1 s2 s3]", selection.Snapshots)
	}
}

func TestSortBackfillBucketMatchesKeepsSnapshotOrder(t *testing.T) {
	matches := []backfillBucketMatch{
		{Bucket: "2026-06-02", Snapshot: LakehouseSnapshot{ID: "s2"}, SnapshotOrder: 1},
		{Bucket: "2026-06-01", Snapshot: LakehouseSnapshot{ID: "s1"}, SnapshotOrder: 0},
		{Bucket: "2026-06-03", Snapshot: LakehouseSnapshot{ID: "s1"}, SnapshotOrder: 0},
	}

	sorted := sortBackfillBucketMatches(matches)
	if len(sorted) != 3 {
		t.Fatalf("len(sortBackfillBucketMatches()) = %d, want 3", len(sorted))
	}
	if sorted[0].Snapshot.ID != "s1" || sorted[0].Bucket != "2026-06-01" {
		t.Fatalf("sorted[0] = %#v, want snapshot s1 bucket 2026-06-01", sorted[0])
	}
	if sorted[1].Snapshot.ID != "s1" || sorted[1].Bucket != "2026-06-03" {
		t.Fatalf("sorted[1] = %#v, want snapshot s1 bucket 2026-06-03", sorted[1])
	}
	if sorted[2].Snapshot.ID != "s2" || sorted[2].Bucket != "2026-06-02" {
		t.Fatalf("sorted[2] = %#v, want snapshot s2 bucket 2026-06-02", sorted[2])
	}
}

func TestAppendBackfillBucketMatchesDedupesByBucketAndKeepsEarliestSnapshot(t *testing.T) {
	var matches []backfillBucketMatch
	indexByBucket := make(map[string]int)

	matches = appendBackfillBucketMatches(
		matches,
		indexByBucket,
		LakehouseSnapshot{ID: "s2"},
		1,
		[]string{"2026-06-02", "2026-06-03"},
		[]string{"later"},
	)
	matches = appendBackfillBucketMatches(
		matches,
		indexByBucket,
		LakehouseSnapshot{ID: "s1"},
		0,
		[]string{"2026-06-01", "2026-06-02"},
		[]string{"earlier"},
	)

	sorted := sortBackfillBucketMatches(matches)
	if len(sorted) != 3 {
		t.Fatalf("len(sortBackfillBucketMatches()) = %d, want 3", len(sorted))
	}
	if sorted[0].Snapshot.ID != "s1" || sorted[0].Bucket != "2026-06-01" {
		t.Fatalf("sorted[0] = %#v, want snapshot s1 bucket 2026-06-01", sorted[0])
	}
	if sorted[1].Snapshot.ID != "s1" || sorted[1].Bucket != "2026-06-02" {
		t.Fatalf("sorted[1] = %#v, want snapshot s1 bucket 2026-06-02", sorted[1])
	}
	if sorted[2].Snapshot.ID != "s2" || sorted[2].Bucket != "2026-06-03" {
		t.Fatalf("sorted[2] = %#v, want snapshot s2 bucket 2026-06-03", sorted[2])
	}
	if len(sorted[1].Notes) != 1 || sorted[1].Notes[0] != "earlier" {
		t.Fatalf("sorted[1].Notes = %#v, want notes from earliest snapshot", sorted[1].Notes)
	}
}

func TestBackfillLineageSnapshotsUsesCurrentSnapshotChain(t *testing.T) {
	metadata := map[string]any{
		"current-snapshot-id": 3003,
		"snapshots": []any{
			map[string]any{"snapshot-id": 3001, "timestamp-ms": "1000"},
			map[string]any{"snapshot-id": 3999, "parent-snapshot-id": 3001, "timestamp-ms": "2000"},
			map[string]any{"snapshot-id": 3002, "parent-snapshot-id": 3001, "timestamp-ms": "3000"},
			map[string]any{"snapshot-id": 3003, "parent-snapshot-id": 3002, "timestamp-ms": "4000"},
		},
	}

	lineage := backfillLineageSnapshots(metadata)
	if len(lineage) != 3 {
		t.Fatalf("len(backfillLineageSnapshots()) = %d, want 3", len(lineage))
	}
	if lineage[0].ID != "3001" || lineage[1].ID != "3002" || lineage[2].ID != "3003" {
		t.Fatalf("backfillLineageSnapshots() = %#v, want [3001 3002 3003]", lineage)
	}
}
