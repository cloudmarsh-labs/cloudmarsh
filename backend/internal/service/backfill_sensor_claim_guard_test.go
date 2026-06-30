package service

import (
	"strings"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func TestBackfillSensorRunDoesNotAdvanceOffsetWhenFreshPendingEventExists(t *testing.T) {
	objects := backfillSensorTestManifestObjects(t, "2001", "biz_time", time.Date(2026, 6, 29, 0, 0, 0, 0, time.UTC))
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), objects)

	seedBackfillSensorJobTarget(t, fixture.repo, fixture.auth, "job-run-pending", "Runtime Job")

	created, err := fixture.service.Create(fixture.auth, BackfillSensorUpsertInput{
		Name:               "orders sensor pending",
		TableID:            encodeBackfillTableID("lakehouse", "analytics", "orders"),
		TimeField:          "biz_time",
		Granularity:        domain.BackfillSensorGranularityDay,
		RangeType:          domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues: []string{"2026-06-29"},
		TriggerType:        domain.BackfillSensorTriggerJob,
		TriggerTargetID:    "job-run-pending",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	rule := loadBackfillSensorRule(t, fixture.repo, fixture.auth, created.ID)
	now := time.Now()
	pending, err := fixture.repo.AddBackfillSensorEvent(domain.BackfillSensorEvent{
		ID:                "bsevt-fresh-pending",
		SensorID:          created.ID,
		RuleVersion:       normalizeBackfillSensorRuleVersion(rule.Version),
		TenantID:          fixture.auth.CurrentTenantID,
		ResourceScope:     domain.ResourceScopeTenantPrivate,
		Catalog:           "lakehouse",
		DatabaseName:      "analytics",
		Table:             "orders",
		TimeField:         "biz_time",
		Granularity:       domain.BackfillSensorGranularityDay,
		TimeBucketValue:   "2026-06-29",
		SnapshotID:        "2001",
		Operation:         "append",
		TriggerType:       domain.BackfillSensorTriggerJob,
		TriggerTargetID:   "job-run-pending",
		TriggerTargetName: "Runtime Job",
		Status:            domain.BackfillSensorEventStatusPending,
		Summary:           "existing pending event",
		HappenedAt:        now,
		CreatedAt:         now,
		UpdatedAt:         now,
	})
	if err != nil {
		t.Fatalf("AddBackfillSensorEvent() error = %v", err)
	}

	view, err := fixture.service.Run(fixture.auth, created.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !strings.Contains(view.LastResult, "暂不推进 snapshot offset") {
		t.Fatalf("view.LastResult = %q, want pending offset guard summary", view.LastResult)
	}

	offset, err := fixture.repo.GetBackfillSensorOffset(fixture.auth.CurrentTenantID, created.ID)
	if err != nil {
		t.Fatalf("GetBackfillSensorOffset() error = %v", err)
	}
	if offset.LastSnapshotID != "" {
		t.Fatalf("offset.LastSnapshotID = %q, want empty while fresh pending exists", offset.LastSnapshotID)
	}
	if offset.LastError != "1/1 个时间窗口仍在等待已有触发结果回写" {
		t.Fatalf("offset.LastError = %q, want fresh pending guard reason", offset.LastError)
	}

	events, total, err := fixture.repo.ListBackfillSensorEvents(fixture.auth.CurrentTenantID, created.ID, 1, 1, 10)
	if err != nil {
		t.Fatalf("ListBackfillSensorEvents() error = %v", err)
	}
	if total != 1 || len(events) != 1 {
		t.Fatalf("events total/len = %d/%d, want 1/1", total, len(events))
	}
	if events[0].ID != pending.ID {
		t.Fatalf("events[0].ID = %q, want existing pending event id %q", events[0].ID, pending.ID)
	}

	runs, err := fixture.repo.ListBackfillSensorTriggerRunsByEventID(fixture.auth.CurrentTenantID, pending.ID)
	if err != nil {
		t.Fatalf("ListBackfillSensorTriggerRunsByEventID() error = %v", err)
	}
	if len(runs) != 0 {
		t.Fatalf("len(runs) = %d, want 0 because fresh pending should not retrigger", len(runs))
	}
}
