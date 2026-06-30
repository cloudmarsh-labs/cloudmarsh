package service

import (
	"errors"
	"strings"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func TestBackfillSensorRenewClaimFailsWhenTokenMismatches(t *testing.T) {
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), nil)

	rule := seedBackfillSensorRule(t, fixture.repo, fixture.auth, domain.BackfillSensorRule{
		ID:                  "bfs-claim-renew",
		Name:                "claim renew sensor",
		Catalog:             "lakehouse",
		DatabaseName:        "analytics",
		Table:               "orders",
		TimeField:           "biz_time",
		Granularity:         domain.BackfillSensorGranularityDay,
		Strategy:            domain.BackfillSensorStrategyPartition,
		IsTimePartitionKey:  true,
		PartitionTransform:  "day",
		RangeType:           domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues:  []string{"2026-06-29"},
		TriggerType:         domain.BackfillSensorTriggerJob,
		TriggerTargetID:     "job-claim-renew",
		TriggerTargetName:   "Claim Renew Job",
		Status:              domain.BackfillSensorStatusActive,
		ScanClaimToken:      "claim-live",
		ScanClaimUntil:      timePtr(time.Now().Add(10 * time.Minute)),
		ScanIntervalSeconds: 3600,
	})

	held, err := fixture.repo.RenewBackfillSensorScan(rule.TenantID, rule.ID, "claim-stale", time.Now().Add(15*time.Minute))
	if err != nil {
		t.Fatalf("RenewBackfillSensorScan() error = %v, want nil", err)
	}
	if held {
		t.Fatalf("RenewBackfillSensorScan() held = true, want false when token mismatches")
	}
}

func TestBackfillSensorFinishScanRejectsStaleClaimToken(t *testing.T) {
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), nil)

	rule := seedBackfillSensorRule(t, fixture.repo, fixture.auth, domain.BackfillSensorRule{
		ID:                  "bfs-finish-claim",
		Name:                "finish scan claim sensor",
		Catalog:             "lakehouse",
		DatabaseName:        "analytics",
		Table:               "orders",
		TimeField:           "biz_time",
		Granularity:         domain.BackfillSensorGranularityDay,
		Strategy:            domain.BackfillSensorStrategyPartition,
		IsTimePartitionKey:  true,
		PartitionTransform:  "day",
		RangeType:           domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues:  []string{"2026-06-29"},
		TriggerType:         domain.BackfillSensorTriggerJob,
		TriggerTargetID:     "job-finish-claim",
		TriggerTargetName:   "Finish Claim Job",
		Status:              domain.BackfillSensorStatusActive,
		ScanClaimToken:      "claim-live",
		ScanClaimUntil:      timePtr(time.Now().Add(10 * time.Minute)),
		ScanIntervalSeconds: 3600,
		LastResult:          "waiting",
	})

	scannedAt := time.Now()
	offset := domain.BackfillSensorOffset{
		SensorID:       rule.ID,
		RuleVersion:    normalizeBackfillSensorRuleVersion(rule.Version),
		TenantID:       rule.TenantID,
		ResourceScope:  rule.ResourceScope,
		Catalog:        rule.Catalog,
		DatabaseName:   rule.DatabaseName,
		Table:          rule.Table,
		LastSnapshotID: "2001",
	}

	err := fixture.service.finishBackfillSensorScan(rule, "claim-stale", &offset, scannedAt, nil, "scan done", nil)
	if !errors.Is(err, store.ErrBackfillSensorClaimLost) {
		t.Fatalf("finishBackfillSensorScan() error = %v, want ErrBackfillSensorClaimLost", err)
	}

	_, offsetErr := fixture.repo.GetBackfillSensorOffset(fixture.auth.CurrentTenantID, rule.ID)
	if offsetErr == nil || !strings.Contains(strings.ToLower(offsetErr.Error()), "not found") {
		t.Fatalf("GetBackfillSensorOffset() error = %v, want not found after rejected stale claim write", offsetErr)
	}

	savedRule := loadBackfillSensorRule(t, fixture.repo, fixture.auth, rule.ID)
	if savedRule.LastScanAt != nil {
		t.Fatalf("savedRule.LastScanAt = %v, want nil after rejected stale claim write", savedRule.LastScanAt)
	}
	if savedRule.LastResult != "waiting" {
		t.Fatalf("savedRule.LastResult = %q, want original waiting", savedRule.LastResult)
	}
}

func TestBackfillSensorUpdateSemanticChangeClearsClaimState(t *testing.T) {
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), nil)

	seedBackfillSensorJobTarget(t, fixture.repo, fixture.auth, "job-claim-old", "Claim Old Job")
	seedBackfillSensorJobTarget(t, fixture.repo, fixture.auth, "job-claim-new", "Claim New Job")

	created, err := fixture.service.Create(fixture.auth, BackfillSensorUpsertInput{
		Name:               "orders sensor",
		TableID:            encodeBackfillTableID("lakehouse", "analytics", "orders"),
		TimeField:          "biz_time",
		Granularity:        domain.BackfillSensorGranularityDay,
		RangeType:          domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues: []string{"2026-06-29"},
		TriggerType:        domain.BackfillSensorTriggerJob,
		TriggerTargetID:    "job-claim-old",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	existing := loadBackfillSensorRule(t, fixture.repo, fixture.auth, created.ID)
	existing.Status = domain.BackfillSensorStatusActive
	existing.ScanClaimToken = "claim-live"
	existing.ScanClaimUntil = timePtr(time.Now().Add(10 * time.Minute))
	existing.LastResult = "扫描中"
	if err := fixture.repo.UpdateBackfillSensor(existing); err != nil {
		t.Fatalf("UpdateBackfillSensor(existing) error = %v", err)
	}

	updated, err := fixture.service.Update(fixture.auth, created.ID, BackfillSensorUpsertInput{
		Name:               "orders sensor v2",
		TableID:            encodeBackfillTableID("lakehouse", "analytics", "orders"),
		TimeField:          "biz_time",
		Granularity:        domain.BackfillSensorGranularityDay,
		RangeType:          domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues: []string{"2026-06-29"},
		TriggerType:        domain.BackfillSensorTriggerJob,
		TriggerTargetID:    "job-claim-new",
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	if updated.LastResult != "规则语义已更新，等待重新扫描" {
		t.Fatalf("updated.LastResult = %q, want semantic reset summary", updated.LastResult)
	}

	saved := loadBackfillSensorRule(t, fixture.repo, fixture.auth, created.ID)
	if saved.Version != 2 {
		t.Fatalf("saved.Version = %d, want 2", saved.Version)
	}
	if saved.ScanClaimToken != "" {
		t.Fatalf("saved.ScanClaimToken = %q, want cleared claim token", saved.ScanClaimToken)
	}
	if saved.ScanClaimUntil != nil {
		t.Fatalf("saved.ScanClaimUntil = %v, want nil after semantic update", saved.ScanClaimUntil)
	}
}

func TestBackfillSensorFinishScanRejectsVersionMismatchEvenWhenClaimTokenMatches(t *testing.T) {
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), nil)

	rule := seedBackfillSensorRule(t, fixture.repo, fixture.auth, domain.BackfillSensorRule{
		ID:                  "bfs-finish-version",
		Name:                "finish scan version sensor",
		Catalog:             "lakehouse",
		DatabaseName:        "analytics",
		Table:               "orders",
		TimeField:           "biz_time",
		Granularity:         domain.BackfillSensorGranularityDay,
		Strategy:            domain.BackfillSensorStrategyPartition,
		IsTimePartitionKey:  true,
		PartitionTransform:  "day",
		RangeType:           domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues:  []string{"2026-06-29"},
		TriggerType:         domain.BackfillSensorTriggerJob,
		TriggerTargetID:     "job-finish-version",
		TriggerTargetName:   "Finish Version Job",
		Status:              domain.BackfillSensorStatusActive,
		Version:             2,
		ScanClaimToken:      "claim-live",
		ScanClaimUntil:      timePtr(time.Now().Add(10 * time.Minute)),
		ScanIntervalSeconds: 3600,
		LastResult:          "waiting",
	})

	staleRule := rule
	staleRule.Version = 1
	scannedAt := time.Now()
	offset := domain.BackfillSensorOffset{
		SensorID:       rule.ID,
		RuleVersion:    1,
		TenantID:       rule.TenantID,
		ResourceScope:  rule.ResourceScope,
		Catalog:        rule.Catalog,
		DatabaseName:   rule.DatabaseName,
		Table:          rule.Table,
		LastSnapshotID: "2001",
	}

	err := fixture.service.finishBackfillSensorScan(staleRule, "claim-live", &offset, scannedAt, nil, "scan done", nil)
	if !errors.Is(err, store.ErrBackfillSensorClaimLost) {
		t.Fatalf("finishBackfillSensorScan() error = %v, want ErrBackfillSensorClaimLost", err)
	}

	_, offsetErr := fixture.repo.GetBackfillSensorOffset(fixture.auth.CurrentTenantID, rule.ID)
	if offsetErr == nil || !strings.Contains(strings.ToLower(offsetErr.Error()), "not found") {
		t.Fatalf("GetBackfillSensorOffset() error = %v, want not found after rejected stale version write", offsetErr)
	}

	savedRule := loadBackfillSensorRule(t, fixture.repo, fixture.auth, rule.ID)
	if savedRule.LastScanAt != nil {
		t.Fatalf("savedRule.LastScanAt = %v, want nil after rejected stale version write", savedRule.LastScanAt)
	}
	if savedRule.LastResult != "waiting" {
		t.Fatalf("savedRule.LastResult = %q, want original waiting", savedRule.LastResult)
	}
}

func TestBackfillSensorPendingEventWriteRejectsVersionMismatch(t *testing.T) {
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), nil)

	rule := seedBackfillSensorRule(t, fixture.repo, fixture.auth, domain.BackfillSensorRule{
		ID:                  "bfs-pending-version",
		Name:                "pending version sensor",
		Catalog:             "lakehouse",
		DatabaseName:        "analytics",
		Table:               "orders",
		TimeField:           "biz_time",
		Granularity:         domain.BackfillSensorGranularityDay,
		Strategy:            domain.BackfillSensorStrategyPartition,
		IsTimePartitionKey:  true,
		PartitionTransform:  "day",
		RangeType:           domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues:  []string{"2026-06-29"},
		TriggerType:         domain.BackfillSensorTriggerJob,
		TriggerTargetID:     "job-pending-version",
		TriggerTargetName:   "Pending Version Job",
		Status:              domain.BackfillSensorStatusActive,
		Version:             2,
		ScanClaimToken:      "claim-live",
		ScanClaimUntil:      timePtr(time.Now().Add(10 * time.Minute)),
		ScanIntervalSeconds: 3600,
		LastResult:          "waiting",
	})

	staleRule := rule
	staleRule.Version = 1
	now := time.Now()
	err := fixture.repo.RecordBackfillSensorPendingEvent(rule.TenantID, staleRule, "claim-live", domain.BackfillSensorEvent{
		ID:                "bsevt-pending-version",
		SensorID:          rule.ID,
		RuleVersion:       1,
		TenantID:          rule.TenantID,
		ResourceScope:     rule.ResourceScope,
		Catalog:           rule.Catalog,
		DatabaseName:      rule.DatabaseName,
		Table:             rule.Table,
		TimeField:         rule.TimeField,
		Granularity:       rule.Granularity,
		TimeBucketValue:   "2026-06-29",
		SnapshotID:        "2001",
		Operation:         "append",
		TriggerType:       rule.TriggerType,
		TriggerTargetID:   rule.TriggerTargetID,
		TriggerTargetName: rule.TriggerTargetName,
		Status:            domain.BackfillSensorEventStatusPending,
		Summary:           "pending",
		HappenedAt:        now,
		CreatedAt:         now,
		UpdatedAt:         now,
	})
	if !errors.Is(err, store.ErrBackfillSensorClaimLost) {
		t.Fatalf("RecordBackfillSensorPendingEvent() error = %v, want ErrBackfillSensorClaimLost", err)
	}

	events, total, listErr := fixture.repo.ListBackfillSensorEvents(fixture.auth.CurrentTenantID, rule.ID, 1, 1, 10)
	if listErr != nil {
		t.Fatalf("ListBackfillSensorEvents() error = %v", listErr)
	}
	if total != 0 || len(events) != 0 {
		t.Fatalf("pending events total/len = %d/%d, want 0/0 after rejected stale version write", total, len(events))
	}

	savedRule := loadBackfillSensorRule(t, fixture.repo, fixture.auth, rule.ID)
	if savedRule.LastEventAt != nil {
		t.Fatalf("savedRule.LastEventAt = %v, want nil after rejected stale pending write", savedRule.LastEventAt)
	}
	if savedRule.LastResult != "waiting" {
		t.Fatalf("savedRule.LastResult = %q, want original waiting", savedRule.LastResult)
	}
	if savedRule.EventCount != 0 {
		t.Fatalf("savedRule.EventCount = %d, want 0 after rejected stale pending write", savedRule.EventCount)
	}
}

func TestBackfillSensorPendingEventWriteRejectsStaleClaimToken(t *testing.T) {
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), nil)

	rule := seedBackfillSensorRule(t, fixture.repo, fixture.auth, domain.BackfillSensorRule{
		ID:                  "bfs-pending-claim",
		Name:                "pending claim sensor",
		Catalog:             "lakehouse",
		DatabaseName:        "analytics",
		Table:               "orders",
		TimeField:           "biz_time",
		Granularity:         domain.BackfillSensorGranularityDay,
		Strategy:            domain.BackfillSensorStrategyPartition,
		IsTimePartitionKey:  true,
		PartitionTransform:  "day",
		RangeType:           domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues:  []string{"2026-06-29"},
		TriggerType:         domain.BackfillSensorTriggerJob,
		TriggerTargetID:     "job-pending-claim",
		TriggerTargetName:   "Pending Claim Job",
		Status:              domain.BackfillSensorStatusActive,
		ScanClaimToken:      "claim-live",
		ScanClaimUntil:      timePtr(time.Now().Add(10 * time.Minute)),
		ScanIntervalSeconds: 3600,
		LastResult:          "waiting",
	})

	now := time.Now()
	err := fixture.repo.RecordBackfillSensorPendingEvent(rule.TenantID, rule, "claim-stale", domain.BackfillSensorEvent{
		ID:                "bsevt-pending-claim",
		SensorID:          rule.ID,
		RuleVersion:       normalizeBackfillSensorRuleVersion(rule.Version),
		TenantID:          rule.TenantID,
		ResourceScope:     rule.ResourceScope,
		Catalog:           rule.Catalog,
		DatabaseName:      rule.DatabaseName,
		Table:             rule.Table,
		TimeField:         rule.TimeField,
		Granularity:       rule.Granularity,
		TimeBucketValue:   "2026-06-29",
		SnapshotID:        "2001",
		Operation:         "append",
		TriggerType:       rule.TriggerType,
		TriggerTargetID:   rule.TriggerTargetID,
		TriggerTargetName: rule.TriggerTargetName,
		Status:            domain.BackfillSensorEventStatusPending,
		Summary:           "pending",
		HappenedAt:        now,
		CreatedAt:         now,
		UpdatedAt:         now,
	})
	if !errors.Is(err, store.ErrBackfillSensorClaimLost) {
		t.Fatalf("RecordBackfillSensorPendingEvent() error = %v, want ErrBackfillSensorClaimLost", err)
	}

	events, total, listErr := fixture.repo.ListBackfillSensorEvents(fixture.auth.CurrentTenantID, rule.ID, 1, 1, 10)
	if listErr != nil {
		t.Fatalf("ListBackfillSensorEvents() error = %v", listErr)
	}
	if total != 0 || len(events) != 0 {
		t.Fatalf("pending events total/len = %d/%d, want 0/0 after rejected stale claim write", total, len(events))
	}

	savedRule := loadBackfillSensorRule(t, fixture.repo, fixture.auth, rule.ID)
	if savedRule.LastEventAt != nil {
		t.Fatalf("savedRule.LastEventAt = %v, want nil after rejected stale pending write", savedRule.LastEventAt)
	}
	if savedRule.LastResult != "waiting" {
		t.Fatalf("savedRule.LastResult = %q, want original waiting", savedRule.LastResult)
	}
	if savedRule.EventCount != 0 {
		t.Fatalf("savedRule.EventCount = %d, want 0 after rejected stale pending write", savedRule.EventCount)
	}
}

func TestBackfillSensorTriggerOutcomeRetryRejectsVersionMismatch(t *testing.T) {
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), nil)

	rule := seedBackfillSensorRule(t, fixture.repo, fixture.auth, domain.BackfillSensorRule{
		ID:                  "bfs-trigger-version",
		Name:                "trigger version sensor",
		Catalog:             "lakehouse",
		DatabaseName:        "analytics",
		Table:               "orders",
		TimeField:           "biz_time",
		Granularity:         domain.BackfillSensorGranularityDay,
		Strategy:            domain.BackfillSensorStrategyPartition,
		IsTimePartitionKey:  true,
		PartitionTransform:  "day",
		RangeType:           domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues:  []string{"2026-06-29"},
		TriggerType:         domain.BackfillSensorTriggerJob,
		TriggerTargetID:     "job-trigger-version",
		TriggerTargetName:   "Trigger Version Job",
		Status:              domain.BackfillSensorStatusActive,
		Version:             2,
		ScanClaimToken:      "claim-live",
		ScanClaimUntil:      timePtr(time.Now().Add(10 * time.Minute)),
		ScanIntervalSeconds: 3600,
		LastResult:          "waiting",
	})

	now := time.Now()
	existingEvent, err := fixture.repo.AddBackfillSensorEvent(domain.BackfillSensorEvent{
		ID:                "bsevt-trigger-version",
		SensorID:          rule.ID,
		RuleVersion:       1,
		TenantID:          rule.TenantID,
		ResourceScope:     rule.ResourceScope,
		Catalog:           rule.Catalog,
		DatabaseName:      rule.DatabaseName,
		Table:             rule.Table,
		TimeField:         rule.TimeField,
		Granularity:       rule.Granularity,
		TimeBucketValue:   "2026-06-29",
		SnapshotID:        "2001",
		Operation:         "append",
		TriggerType:       rule.TriggerType,
		TriggerTargetID:   rule.TriggerTargetID,
		TriggerTargetName: rule.TriggerTargetName,
		Status:            domain.BackfillSensorEventStatusPending,
		Summary:           "pending",
		HappenedAt:        now,
		CreatedAt:         now,
		UpdatedAt:         now,
	})
	if err != nil {
		t.Fatalf("AddBackfillSensorEvent() error = %v", err)
	}

	staleRule := rule
	staleRule.Version = 1
	err = fixture.repo.RetryBackfillSensorTriggerOutcome(
		rule.TenantID,
		staleRule,
		"claim-live",
		existingEvent,
		domain.BackfillSensorEvent{
			ID:                "bsevt-trigger-version-new",
			SensorID:          rule.ID,
			RuleVersion:       1,
			TenantID:          rule.TenantID,
			ResourceScope:     rule.ResourceScope,
			Catalog:           rule.Catalog,
			DatabaseName:      rule.DatabaseName,
			Table:             rule.Table,
			TimeField:         rule.TimeField,
			Granularity:       rule.Granularity,
			TimeBucketValue:   "2026-06-29",
			SnapshotID:        "2001",
			Operation:         "append",
			TriggerType:       rule.TriggerType,
			TriggerTargetID:   rule.TriggerTargetID,
			TriggerTargetName: rule.TriggerTargetName,
			Status:            domain.BackfillSensorEventStatusTriggered,
			RunID:             "bstrun-trigger-version",
			Summary:           "triggered",
			HappenedAt:        now.Add(time.Minute),
			CreatedAt:         now.Add(time.Minute),
			UpdatedAt:         now.Add(time.Minute),
		},
		domain.BackfillSensorTriggerRun{
			ID:                "bstrun-trigger-version",
			SensorID:          rule.ID,
			EventID:           existingEvent.ID,
			RuleVersion:       1,
			TenantID:          rule.TenantID,
			ResourceScope:     rule.ResourceScope,
			TriggerType:       rule.TriggerType,
			TriggerTargetID:   rule.TriggerTargetID,
			TriggerTargetName: rule.TriggerTargetName,
			Status:            domain.BackfillSensorTriggerRunStatusSuccess,
			Summary:           "triggered",
			TriggeredAt:       now.Add(time.Minute),
			FinishedAt:        timePtr(now.Add(2 * time.Minute)),
			CreatedAt:         now.Add(time.Minute),
			UpdatedAt:         now.Add(2 * time.Minute),
		},
		nil,
	)
	if !errors.Is(err, store.ErrBackfillSensorClaimLost) {
		t.Fatalf("RetryBackfillSensorTriggerOutcome() error = %v, want ErrBackfillSensorClaimLost", err)
	}

	events, total, listErr := fixture.repo.ListBackfillSensorEvents(fixture.auth.CurrentTenantID, rule.ID, 1, 1, 10)
	if listErr != nil {
		t.Fatalf("ListBackfillSensorEvents() error = %v", listErr)
	}
	if total != 1 || len(events) != 1 {
		t.Fatalf("events total/len = %d/%d, want 1/1 for original pending event", total, len(events))
	}
	if events[0].Status != domain.BackfillSensorEventStatusPending {
		t.Fatalf("events[0].Status = %q, want pending after rejected stale trigger outcome", events[0].Status)
	}
	if events[0].RunID != "" {
		t.Fatalf("events[0].RunID = %q, want empty after rejected stale trigger outcome", events[0].RunID)
	}

	runs, runErr := fixture.repo.ListBackfillSensorTriggerRunsByEventID(fixture.auth.CurrentTenantID, existingEvent.ID)
	if runErr != nil {
		t.Fatalf("ListBackfillSensorTriggerRunsByEventID() error = %v", runErr)
	}
	if len(runs) != 0 {
		t.Fatalf("len(runs) = %d, want 0 after rejected stale trigger outcome", len(runs))
	}

	savedRule := loadBackfillSensorRule(t, fixture.repo, fixture.auth, rule.ID)
	if savedRule.LastScanAt != nil {
		t.Fatalf("savedRule.LastScanAt = %v, want nil after rejected stale trigger outcome", savedRule.LastScanAt)
	}
	if savedRule.LastResult != "waiting" {
		t.Fatalf("savedRule.LastResult = %q, want original waiting", savedRule.LastResult)
	}
}

func TestBackfillSensorTriggerOutcomeRetryRejectsStaleClaimToken(t *testing.T) {
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), nil)

	rule := seedBackfillSensorRule(t, fixture.repo, fixture.auth, domain.BackfillSensorRule{
		ID:                  "bfs-trigger-claim",
		Name:                "trigger claim sensor",
		Catalog:             "lakehouse",
		DatabaseName:        "analytics",
		Table:               "orders",
		TimeField:           "biz_time",
		Granularity:         domain.BackfillSensorGranularityDay,
		Strategy:            domain.BackfillSensorStrategyPartition,
		IsTimePartitionKey:  true,
		PartitionTransform:  "day",
		RangeType:           domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues:  []string{"2026-06-29"},
		TriggerType:         domain.BackfillSensorTriggerJob,
		TriggerTargetID:     "job-trigger-claim",
		TriggerTargetName:   "Trigger Claim Job",
		Status:              domain.BackfillSensorStatusActive,
		ScanClaimToken:      "claim-live",
		ScanClaimUntil:      timePtr(time.Now().Add(10 * time.Minute)),
		ScanIntervalSeconds: 3600,
		LastResult:          "waiting",
	})

	now := time.Now()
	existingEvent, err := fixture.repo.AddBackfillSensorEvent(domain.BackfillSensorEvent{
		ID:                "bsevt-trigger-claim",
		SensorID:          rule.ID,
		RuleVersion:       normalizeBackfillSensorRuleVersion(rule.Version),
		TenantID:          rule.TenantID,
		ResourceScope:     rule.ResourceScope,
		Catalog:           rule.Catalog,
		DatabaseName:      rule.DatabaseName,
		Table:             rule.Table,
		TimeField:         rule.TimeField,
		Granularity:       rule.Granularity,
		TimeBucketValue:   "2026-06-29",
		SnapshotID:        "2001",
		Operation:         "append",
		TriggerType:       rule.TriggerType,
		TriggerTargetID:   rule.TriggerTargetID,
		TriggerTargetName: rule.TriggerTargetName,
		Status:            domain.BackfillSensorEventStatusPending,
		Summary:           "pending",
		HappenedAt:        now,
		CreatedAt:         now,
		UpdatedAt:         now,
	})
	if err != nil {
		t.Fatalf("AddBackfillSensorEvent() error = %v", err)
	}

	err = fixture.repo.RetryBackfillSensorTriggerOutcome(
		rule.TenantID,
		rule,
		"claim-stale",
		existingEvent,
		domain.BackfillSensorEvent{
			ID:                "bsevt-trigger-claim-new",
			SensorID:          rule.ID,
			RuleVersion:       normalizeBackfillSensorRuleVersion(rule.Version),
			TenantID:          rule.TenantID,
			ResourceScope:     rule.ResourceScope,
			Catalog:           rule.Catalog,
			DatabaseName:      rule.DatabaseName,
			Table:             rule.Table,
			TimeField:         rule.TimeField,
			Granularity:       rule.Granularity,
			TimeBucketValue:   "2026-06-29",
			SnapshotID:        "2001",
			Operation:         "append",
			TriggerType:       rule.TriggerType,
			TriggerTargetID:   rule.TriggerTargetID,
			TriggerTargetName: rule.TriggerTargetName,
			Status:            domain.BackfillSensorEventStatusTriggered,
			RunID:             "bstrun-trigger-claim",
			Summary:           "triggered",
			HappenedAt:        now.Add(time.Minute),
			CreatedAt:         now.Add(time.Minute),
			UpdatedAt:         now.Add(time.Minute),
		},
		domain.BackfillSensorTriggerRun{
			ID:                "bstrun-trigger-claim",
			SensorID:          rule.ID,
			EventID:           existingEvent.ID,
			RuleVersion:       normalizeBackfillSensorRuleVersion(rule.Version),
			TenantID:          rule.TenantID,
			ResourceScope:     rule.ResourceScope,
			TriggerType:       rule.TriggerType,
			TriggerTargetID:   rule.TriggerTargetID,
			TriggerTargetName: rule.TriggerTargetName,
			Status:            domain.BackfillSensorTriggerRunStatusSuccess,
			Summary:           "triggered",
			TriggeredAt:       now.Add(time.Minute),
			FinishedAt:        timePtr(now.Add(2 * time.Minute)),
			CreatedAt:         now.Add(time.Minute),
			UpdatedAt:         now.Add(2 * time.Minute),
		},
		nil,
	)
	if !errors.Is(err, store.ErrBackfillSensorClaimLost) {
		t.Fatalf("RetryBackfillSensorTriggerOutcome() error = %v, want ErrBackfillSensorClaimLost", err)
	}

	events, total, listErr := fixture.repo.ListBackfillSensorEvents(fixture.auth.CurrentTenantID, rule.ID, 1, 1, 10)
	if listErr != nil {
		t.Fatalf("ListBackfillSensorEvents() error = %v", listErr)
	}
	if total != 1 || len(events) != 1 {
		t.Fatalf("events total/len = %d/%d, want 1/1 for original pending event", total, len(events))
	}
	if events[0].Status != domain.BackfillSensorEventStatusPending {
		t.Fatalf("events[0].Status = %q, want pending after rejected stale trigger outcome", events[0].Status)
	}
	if events[0].RunID != "" {
		t.Fatalf("events[0].RunID = %q, want empty after rejected stale trigger outcome", events[0].RunID)
	}

	runs, runErr := fixture.repo.ListBackfillSensorTriggerRunsByEventID(fixture.auth.CurrentTenantID, existingEvent.ID)
	if runErr != nil {
		t.Fatalf("ListBackfillSensorTriggerRunsByEventID() error = %v", runErr)
	}
	if len(runs) != 0 {
		t.Fatalf("len(runs) = %d, want 0 after rejected stale trigger outcome", len(runs))
	}

	savedRule := loadBackfillSensorRule(t, fixture.repo, fixture.auth, rule.ID)
	if savedRule.LastScanAt != nil {
		t.Fatalf("savedRule.LastScanAt = %v, want nil after rejected stale trigger outcome", savedRule.LastScanAt)
	}
	if savedRule.LastResult != "waiting" {
		t.Fatalf("savedRule.LastResult = %q, want original waiting", savedRule.LastResult)
	}
}
