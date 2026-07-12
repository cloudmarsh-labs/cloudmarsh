package service

import (
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

const backfillSensorPendingRetryAfter = 5 * time.Minute

func shouldRetryBackfillSensorEvent(event domain.BackfillSensorEvent, now time.Time) bool {
	switch event.Status {
	case domain.BackfillSensorEventStatusFailed:
		return true
	case domain.BackfillSensorEventStatusPending:
		if strings.TrimSpace(event.RunID) != "" {
			return false
		}
		return isBackfillSensorPendingEventStale(event, now)
	default:
		return false
	}
}

func isBackfillSensorPendingEventStale(event domain.BackfillSensorEvent, now time.Time) bool {
	if event.Status != domain.BackfillSensorEventStatusPending {
		return false
	}
	base := event.UpdatedAt
	if base.IsZero() {
		base = event.CreatedAt
	}
	if base.IsZero() {
		base = event.HappenedAt
	}
	if base.IsZero() {
		return true
	}
	return !base.Add(backfillSensorPendingRetryAfter).After(now)
}

func (s *BackfillSensorService) buildPendingBackfillBucketEvent(
	rule domain.BackfillSensorRule,
	snapshot LakehouseSnapshot,
	bucket string,
	notes []string,
) domain.BackfillSensorEvent {
	now := time.Now()
	return domain.BackfillSensorEvent{
		ID:                store.NewID("bsevt"),
		SensorID:          rule.ID,
		RuleVersion:       normalizeBackfillSensorRuleVersion(rule.Version),
		TenantID:          rule.TenantID,
		ResourceScope:     rule.ResourceScope,
		Catalog:           rule.Catalog,
		DatabaseName:      rule.DatabaseName,
		Table:             rule.Table,
		TimeField:         rule.TimeField,
		Granularity:       rule.Granularity,
		TimeBucketValue:   bucket,
		SnapshotID:        selectionSnapshotID(snapshot),
		Operation:         strings.TrimSpace(snapshot.Operation),
		TriggerType:       rule.TriggerType,
		TriggerTargetID:   rule.TriggerTargetID,
		TriggerTargetName: rule.TriggerTargetName,
		Status:            domain.BackfillSensorEventStatusPending,
		RunID:             "",
		Summary:           composeBackfillSensorPendingSummary(rule, snapshot, bucket, notes),
		HappenedAt:        now,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
}

func composeBackfillSensorPendingSummary(
	rule domain.BackfillSensorRule,
	snapshot LakehouseSnapshot,
	bucket string,
	notes []string,
) string {
	parts := []string{
		fmt.Sprintf("snapshot=%s", selectionSnapshotID(snapshot)),
		fmt.Sprintf("bucket=%s", bucket),
		fmt.Sprintf("准备触发%s“%s”", backfillTriggerTargetLabel(rule.TriggerType), rule.TriggerTargetName),
		"等待触发结果回写",
	}
	if len(notes) > 0 {
		parts = append(parts, strings.Join(notes, "；"))
	}
	return strings.Join(parts, "，")
}
