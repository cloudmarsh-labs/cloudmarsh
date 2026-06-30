package service

import (
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func TestBackfillSensorListPreservesSpecificTimeSummaryAndInterval(t *testing.T) {
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), nil)

	seedBackfillSensorRule(t, fixture.repo, fixture.auth, domain.BackfillSensorRule{
		ID:                  "bfs-list-specific",
		Name:                "specific summary sensor",
		Catalog:             "lakehouse",
		DatabaseName:        "analytics",
		Table:               "orders",
		TimeField:           "biz_time",
		Granularity:         domain.BackfillSensorGranularityDay,
		Strategy:            domain.BackfillSensorStrategyPartition,
		IsTimePartitionKey:  true,
		PartitionTransform:  "day",
		RangeType:           domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues:  []string{"2026-06-29", "2026-06-30"},
		TriggerType:         domain.BackfillSensorTriggerJob,
		TriggerTargetID:     "job-list-specific",
		TriggerTargetName:   "List Specific Job",
		Status:              domain.BackfillSensorStatusActive,
		ScanIntervalSeconds: 7200,
		LastResult:          "ready",
	})

	page, err := fixture.service.List(fixture.auth, 1, 20, BackfillSensorFilter{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("len(page.Items) = %d, want 1", len(page.Items))
	}
	if got := page.Items[0].RangeSummary; got != "指定 2 个时间点" {
		t.Fatalf("page.Items[0].RangeSummary = %q, want %q", got, "指定 2 个时间点")
	}
	if got := page.Items[0].ScanIntervalSeconds; got != 7200 {
		t.Fatalf("page.Items[0].ScanIntervalSeconds = %d, want 7200", got)
	}
	if got := page.Items[0].ScanIntervalLabel; got != "2 小时" {
		t.Fatalf("page.Items[0].ScanIntervalLabel = %q, want %q", got, "2 小时")
	}
}

func TestBackfillSensorListPreservesTimeRangeSummary(t *testing.T) {
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2002",
		ManifestList: "s3://test-bucket/manifests/list-2002.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), nil)

	seedBackfillSensorRule(t, fixture.repo, fixture.auth, domain.BackfillSensorRule{
		ID:                  "bfs-list-range",
		Name:                "time range summary sensor",
		Catalog:             "lakehouse",
		DatabaseName:        "analytics",
		Table:               "orders",
		TimeField:           "biz_time",
		Granularity:         domain.BackfillSensorGranularityDay,
		Strategy:            domain.BackfillSensorStrategyPartition,
		IsTimePartitionKey:  true,
		PartitionTransform:  "day",
		RangeType:           domain.BackfillSensorRangeTimeRange,
		TimeRangeStart:      "2026-06-01",
		TimeRangeEnd:        "2026-06-03",
		TriggerType:         domain.BackfillSensorTriggerDAG,
		TriggerTargetID:     "dag-list-range",
		TriggerTargetName:   "List Range DAG",
		Status:              domain.BackfillSensorStatusPaused,
		ScanIntervalSeconds: 86400,
		LastResult:          "paused",
	})

	page, err := fixture.service.List(fixture.auth, 1, 20, BackfillSensorFilter{})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("len(page.Items) = %d, want 1", len(page.Items))
	}
	if got := page.Items[0].RangeSummary; got != "2026-06-01 至 2026-06-03" {
		t.Fatalf("page.Items[0].RangeSummary = %q, want %q", got, "2026-06-01 至 2026-06-03")
	}
	if got := page.Items[0].ScanIntervalLabel; got != "1 天" {
		t.Fatalf("page.Items[0].ScanIntervalLabel = %q, want %q", got, "1 天")
	}
}
