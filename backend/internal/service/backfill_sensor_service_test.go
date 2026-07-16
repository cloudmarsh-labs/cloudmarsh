package service

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/linkedin/goavro/v2"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"k8s.io/apimachinery/pkg/runtime"
	dynamicfake "k8s.io/client-go/dynamic/fake"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/database"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

const backfillSensorTestPostgresDSNEnv = "BACKFILL_SENSOR_TEST_POSTGRES_DSN"

func TestBackfillSensorCreatePrefersExactDataFileStrategy(t *testing.T) {
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), nil)

	seedBackfillSensorJobTarget(t, fixture.repo, fixture.auth, "job-create", "Daily Orders Job")

	view, err := fixture.service.Create(fixture.auth, BackfillSensorUpsertInput{
		Name:               "  orders sensor  ",
		TableID:            encodeBackfillTableID("lakehouse", "analytics", "orders"),
		TimeField:          "biz_time",
		Granularity:        domain.BackfillSensorGranularityDay,
		RangeType:          domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues: []string{"2026-06-30", " 2026-06-29 ", "2026-06-29"},
		TriggerType:        domain.BackfillSensorTriggerJob,
		TriggerTargetID:    "job-create",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if view.Name != "orders sensor" {
		t.Fatalf("view.Name = %q, want orders sensor", view.Name)
	}
	if view.Strategy != domain.BackfillSensorStrategyDataFiles {
		t.Fatalf("view.Strategy = %q, want %q", view.Strategy, domain.BackfillSensorStrategyDataFiles)
	}
	if !view.IsTimePartitionKey {
		t.Fatalf("view.IsTimePartitionKey = false, want true")
	}
	if view.PartitionTransform != "day" {
		t.Fatalf("view.PartitionTransform = %q, want day", view.PartitionTransform)
	}
	if got := strings.Join(view.SpecificTimeValues, ","); got != "2026-06-29,2026-06-30" {
		t.Fatalf("view.SpecificTimeValues = %q, want sorted unique values", got)
	}
	if view.TriggerTargetName != "Daily Orders Job" {
		t.Fatalf("view.TriggerTargetName = %q, want Daily Orders Job", view.TriggerTargetName)
	}
	if view.Status != domain.BackfillSensorStatusPaused {
		t.Fatalf("view.Status = %q, want paused", view.Status)
	}
	if view.LastResult != "草稿已保存" {
		t.Fatalf("view.LastResult = %q, want 草稿已保存", view.LastResult)
	}
	if view.ScanIntervalSeconds != 3600 {
		t.Fatalf("view.ScanIntervalSeconds = %d, want 3600", view.ScanIntervalSeconds)
	}

	rule := loadBackfillSensorRule(t, fixture.repo, fixture.auth, view.ID)
	if rule.CreatedBy != fixture.auth.User.ID {
		t.Fatalf("rule.CreatedBy = %q, want %q", rule.CreatedBy, fixture.auth.User.ID)
	}
	if rule.TenantID != fixture.auth.CurrentTenantID {
		t.Fatalf("rule.TenantID = %q, want %q", rule.TenantID, fixture.auth.CurrentTenantID)
	}
	if rule.ResourceScope != domain.ResourceScopeTenantPrivate {
		t.Fatalf("rule.ResourceScope = %q, want %q", rule.ResourceScope, domain.ResourceScopeTenantPrivate)
	}
	if rule.Version != 1 {
		t.Fatalf("rule.Version = %d, want 1", rule.Version)
	}
	if rule.TriggerTargetName != "Daily Orders Job" {
		t.Fatalf("rule.TriggerTargetName = %q, want Daily Orders Job", rule.TriggerTargetName)
	}
}

func TestBackfillSensorCreateRejectsNonPartitionFieldWhenDataFileExactReadUnsupported(t *testing.T) {
	fixture := newBackfillSensorServiceFixture(t, map[string]any{
		"current-schema-id":   1,
		"default-spec-id":     10,
		"current-snapshot-id": 2001,
		"properties": map[string]any{
			"write.format.default": "orc",
		},
		"schemas": []any{
			map[string]any{
				"schema-id": 1,
				"fields": []any{
					map[string]any{"id": 7, "name": "updated_at", "type": "timestamp", "required": true},
					map[string]any{"id": 8, "name": "order_id", "type": "string", "required": false},
				},
			},
		},
		"partition-specs": []any{
			map[string]any{
				"spec-id": 10,
				"fields":  []any{},
			},
		},
		"snapshots": []any{
			map[string]any{
				"snapshot-id":   2001,
				"manifest-list": "s3://test-bucket/manifests/list-2001.avro",
				"timestamp-ms":  time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC).UnixMilli(),
				"summary": map[string]any{
					"operation": "append",
				},
			},
		},
	}, nil)

	seedBackfillSensorJobTarget(t, fixture.repo, fixture.auth, "job-orc", "ORC Job")

	_, err := fixture.service.Create(fixture.auth, BackfillSensorUpsertInput{
		Name:               "orc sensor",
		TableID:            encodeBackfillTableID("lakehouse", "analytics", "orders"),
		TimeField:          "updated_at",
		Granularity:        domain.BackfillSensorGranularityDay,
		RangeType:          domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues: []string{"2026-06-29"},
		TriggerType:        domain.BackfillSensorTriggerJob,
		TriggerTargetID:    "job-orc",
	})
	if err == nil {
		t.Fatalf("Create() error = nil, want unsupported data file format error")
	}
	want := "字段“updated_at”当前不支持按 天 粒度做回溯感知：该字段不是可用的时间分区键；当前表默认数据文件格式为 ORC，暂不支持按增量 data file 精确读取业务时间字段"
	if err.Error() != want {
		t.Fatalf("Create() error = %q, want %q", err.Error(), want)
	}
}

func TestBackfillSensorCreateAllowsReliableGranularityViaExactDataFiles(t *testing.T) {
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadataWithOptions(
		backfillSensorTestSnapshot{
			ID:           "2001",
			ManifestList: "s3://test-bucket/manifests/list-2001.avro",
			Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
		},
		backfillSensorTestMetadataOptions{
			PartitionTransform: "month",
			DefaultDataFormat:  "parquet",
		},
	), nil)

	seedBackfillSensorJobTarget(t, fixture.repo, fixture.auth, "job-parquet-day", "Parquet Day Job")

	view, err := fixture.service.Create(fixture.auth, BackfillSensorUpsertInput{
		Name:               "orders parquet day sensor",
		TableID:            encodeBackfillTableID("lakehouse", "analytics", "orders"),
		TimeField:          "biz_time",
		Granularity:        domain.BackfillSensorGranularityDay,
		RangeType:          domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues: []string{"2026-06-29"},
		TriggerType:        domain.BackfillSensorTriggerJob,
		TriggerTargetID:    "job-parquet-day",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if view.Strategy != domain.BackfillSensorStrategyDataFiles {
		t.Fatalf("view.Strategy = %q, want %q", view.Strategy, domain.BackfillSensorStrategyDataFiles)
	}
	if !view.IsTimePartitionKey {
		t.Fatalf("view.IsTimePartitionKey = false, want true")
	}
	if view.PartitionTransform != "month" {
		t.Fatalf("view.PartitionTransform = %q, want month", view.PartitionTransform)
	}

	saved := loadBackfillSensorRule(t, fixture.repo, fixture.auth, view.ID)
	if saved.Strategy != domain.BackfillSensorStrategyDataFiles {
		t.Fatalf("saved.Strategy = %q, want %q", saved.Strategy, domain.BackfillSensorStrategyDataFiles)
	}
	if saved.PartitionTransform != "month" {
		t.Fatalf("saved.PartitionTransform = %q, want month", saved.PartitionTransform)
	}
}

func TestBackfillSensorRunSkipsRemovedDataFileOnlySnapshot(t *testing.T) {
	snapshot := backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(snapshot), backfillSensorRemovedOnlyManifestObjects(t, snapshot.ID))

	seedBackfillSensorJobTarget(t, fixture.repo, fixture.auth, "job-removed-only", "Removed Only Job")

	created, err := fixture.service.Create(fixture.auth, BackfillSensorUpsertInput{
		Name:               "removed-only sensor",
		TableID:            encodeBackfillTableID("lakehouse", "analytics", "orders"),
		TimeField:          "biz_time",
		Granularity:        domain.BackfillSensorGranularityDay,
		RangeType:          domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues: []string{"2026-06-29"},
		TriggerType:        domain.BackfillSensorTriggerJob,
		TriggerTargetID:    "job-removed-only",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	view, err := fixture.service.RunWithContext(context.Background(), fixture.auth, created.ID)
	if err != nil {
		t.Fatalf("RunWithContext() error = %v", err)
	}
	if strings.Contains(view.LastResult, "扫描失败") {
		t.Fatalf("LastResult = %q, want non-failed skip summary", view.LastResult)
	}
	if !strings.Contains(view.LastResult, "Amoro optimize/compaction") {
		t.Fatalf("LastResult = %q, want optimize skip summary", view.LastResult)
	}

	offset, err := fixture.repo.GetBackfillSensorOffset(fixture.auth.CurrentTenantID, created.ID)
	if err != nil {
		t.Fatalf("GetBackfillSensorOffset() error = %v", err)
	}
	if offset.LastSnapshotID != snapshot.ID {
		t.Fatalf("offset.LastSnapshotID = %q, want %q", offset.LastSnapshotID, snapshot.ID)
	}
	if offset.LastError != "" {
		t.Fatalf("offset.LastError = %q, want empty", offset.LastError)
	}
}

func TestBackfillSensorCreateRejectsUnreliableGranularityWithoutExactDataFiles(t *testing.T) {
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadataWithOptions(
		backfillSensorTestSnapshot{
			ID:           "2001",
			ManifestList: "s3://test-bucket/manifests/list-2001.avro",
			Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
		},
		backfillSensorTestMetadataOptions{
			PartitionTransform: "month",
			DefaultDataFormat:  "orc",
		},
	), nil)

	seedBackfillSensorJobTarget(t, fixture.repo, fixture.auth, "job-orc-day", "ORC Day Job")

	_, err := fixture.service.Create(fixture.auth, BackfillSensorUpsertInput{
		Name:               "orders orc day sensor",
		TableID:            encodeBackfillTableID("lakehouse", "analytics", "orders"),
		TimeField:          "biz_time",
		Granularity:        domain.BackfillSensorGranularityDay,
		RangeType:          domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues: []string{"2026-06-29"},
		TriggerType:        domain.BackfillSensorTriggerJob,
		TriggerTargetID:    "job-orc-day",
	})
	if err == nil {
		t.Fatalf("Create() error = nil, want unsupported data file format error")
	}

	want := "字段“biz_time”当前不支持按 天 粒度做回溯感知：当前分区仅支持 月 粒度；当前表默认数据文件格式为 ORC，暂不支持按增量 data file 精确读取业务时间字段"
	if err.Error() != want {
		t.Fatalf("Create() error = %q, want %q", err.Error(), want)
	}
}

func TestBackfillSensorUpdateSemanticChangeResetsRuntimeState(t *testing.T) {
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), nil)

	seedBackfillSensorJobTarget(t, fixture.repo, fixture.auth, "job-old", "Original Job")
	seedBackfillSensorJobTarget(t, fixture.repo, fixture.auth, "job-new", "Replacement Job")

	created, err := fixture.service.Create(fixture.auth, BackfillSensorUpsertInput{
		Name:               "orders sensor",
		TableID:            encodeBackfillTableID("lakehouse", "analytics", "orders"),
		TimeField:          "biz_time",
		Granularity:        domain.BackfillSensorGranularityDay,
		RangeType:          domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues: []string{"2026-06-29"},
		TriggerType:        domain.BackfillSensorTriggerJob,
		TriggerTargetID:    "job-old",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	existing := loadBackfillSensorRule(t, fixture.repo, fixture.auth, created.ID)
	scanAt := time.Date(2026, 6, 28, 8, 0, 0, 0, time.Local)
	eventAt := scanAt.Add(30 * time.Minute)
	existing.Status = domain.BackfillSensorStatusActive
	existing.Version = 1
	existing.LastScanAt = &scanAt
	existing.LastEventAt = &eventAt
	existing.LastResult = "上次扫描完成"
	existing.EventCount = 7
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
		TriggerTargetID:    "job-new",
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	if updated.TriggerTargetName != "Replacement Job" {
		t.Fatalf("updated.TriggerTargetName = %q, want Replacement Job", updated.TriggerTargetName)
	}
	if updated.LastScanAt != "无" {
		t.Fatalf("updated.LastScanAt = %q, want 无 after semantic reset", updated.LastScanAt)
	}
	if updated.LastEventAt != "无" {
		t.Fatalf("updated.LastEventAt = %q, want 无 after semantic reset", updated.LastEventAt)
	}
	if updated.LastResult != "规则语义已更新，等待重新扫描" {
		t.Fatalf("updated.LastResult = %q, want reset summary", updated.LastResult)
	}
	if updated.EventCount != 0 {
		t.Fatalf("updated.EventCount = %d, want 0", updated.EventCount)
	}

	saved := loadBackfillSensorRule(t, fixture.repo, fixture.auth, created.ID)
	if saved.Version != 2 {
		t.Fatalf("saved.Version = %d, want 2", saved.Version)
	}
	if saved.Status != domain.BackfillSensorStatusActive {
		t.Fatalf("saved.Status = %q, want active", saved.Status)
	}
	if saved.LastScanAt != nil {
		t.Fatalf("saved.LastScanAt = %v, want nil", saved.LastScanAt)
	}
	if saved.LastEventAt != nil {
		t.Fatalf("saved.LastEventAt = %v, want nil", saved.LastEventAt)
	}
	if saved.EventCount != 0 {
		t.Fatalf("saved.EventCount = %d, want 0", saved.EventCount)
	}
}

func TestBackfillSensorRunRecordsFailedEventWhenJobServiceMissing(t *testing.T) {
	objects := backfillSensorTestManifestObjects(t, "2001", "biz_time", time.Date(2026, 6, 29, 0, 0, 0, 0, time.UTC))
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), objects)

	seedBackfillSensorJobTarget(t, fixture.repo, fixture.auth, "job-run", "Runtime Job")

	created, err := fixture.service.Create(fixture.auth, BackfillSensorUpsertInput{
		Name:               "orders sensor",
		TableID:            encodeBackfillTableID("lakehouse", "analytics", "orders"),
		TimeField:          "biz_time",
		Granularity:        domain.BackfillSensorGranularityDay,
		RangeType:          domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues: []string{"2026-06-29"},
		TriggerType:        domain.BackfillSensorTriggerJob,
		TriggerTargetID:    "job-run",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	view, err := fixture.service.Run(fixture.auth, created.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if !strings.Contains(view.LastResult, "手动扫描完成") {
		t.Fatalf("view.LastResult = %q, want manual scan summary", view.LastResult)
	}
	if !strings.Contains(view.LastResult, "命中窗口=1") {
		t.Fatalf("view.LastResult = %q, want matched bucket count", view.LastResult)
	}
	if !strings.Contains(view.LastResult, "触发失败=1") {
		t.Fatalf("view.LastResult = %q, want failed trigger count", view.LastResult)
	}

	events, total, err := fixture.repo.ListBackfillSensorEvents(fixture.auth.CurrentTenantID, created.ID, 1, 1, 10)
	if err != nil {
		t.Fatalf("ListBackfillSensorEvents() error = %v", err)
	}
	if total != 1 || len(events) != 1 {
		t.Fatalf("ListBackfillSensorEvents() = total %d len %d, want 1/1", total, len(events))
	}
	if events[0].Status != domain.BackfillSensorEventStatusFailed {
		t.Fatalf("events[0].Status = %q, want failed", events[0].Status)
	}
	if !strings.Contains(events[0].Summary, "触发任务“Runtime Job”失败") {
		t.Fatalf("events[0].Summary = %q, want trigger failure summary", events[0].Summary)
	}
	if !strings.Contains(events[0].Summary, "JobService 未初始化") {
		t.Fatalf("events[0].Summary = %q, want missing JobService reason", events[0].Summary)
	}
	if events[0].RunID == "" {
		t.Fatalf("events[0].RunID should not be empty")
	}

	runs, err := fixture.repo.ListBackfillSensorTriggerRunsByEventID(fixture.auth.CurrentTenantID, events[0].ID)
	if err != nil {
		t.Fatalf("ListBackfillSensorTriggerRunsByEventID() error = %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("len(runs) = %d, want 1", len(runs))
	}
	if runs[0].Status != domain.BackfillSensorTriggerRunStatusFailed {
		t.Fatalf("runs[0].Status = %q, want failed", runs[0].Status)
	}
	if runs[0].Summary != "JobService 未初始化" {
		t.Fatalf("runs[0].Summary = %q, want JobService 未初始化", runs[0].Summary)
	}

	offset, err := fixture.repo.GetBackfillSensorOffset(fixture.auth.CurrentTenantID, created.ID)
	if err != nil {
		t.Fatalf("GetBackfillSensorOffset() error = %v", err)
	}
	if offset.LastSnapshotID != "" {
		t.Fatalf("offset.LastSnapshotID = %q, want empty on failed trigger batch", offset.LastSnapshotID)
	}
	if offset.LastError != "1/1 个时间窗口触发失败" {
		t.Fatalf("offset.LastError = %q, want 1/1 个时间窗口触发失败", offset.LastError)
	}
	if offset.LastScannedAt == nil || offset.LastSuccessfulAt == nil {
		t.Fatalf("offset scan timestamps should be recorded: %#v", offset)
	}
}

func TestBackfillSensorRunMarksActiveRuleAsErrorOnTriggerFailure(t *testing.T) {
	objects := backfillSensorTestManifestObjects(t, "2001", "biz_time", time.Date(2026, 6, 29, 0, 0, 0, 0, time.UTC))
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), objects)

	seedBackfillSensorJobTarget(t, fixture.repo, fixture.auth, "job-run-error", "Runtime Error Job")

	created, err := fixture.service.Create(fixture.auth, BackfillSensorUpsertInput{
		Name:               "orders sensor active failure",
		TableID:            encodeBackfillTableID("lakehouse", "analytics", "orders"),
		TimeField:          "biz_time",
		Granularity:        domain.BackfillSensorGranularityDay,
		RangeType:          domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues: []string{"2026-06-29"},
		TriggerType:        domain.BackfillSensorTriggerJob,
		TriggerTargetID:    "job-run-error",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if _, err := fixture.service.SetStatus(fixture.auth, created.ID, domain.BackfillSensorStatusActive); err != nil {
		t.Fatalf("SetStatus(active) error = %v", err)
	}

	view, err := fixture.service.Run(fixture.auth, created.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if view.Status != domain.BackfillSensorStatusError {
		t.Fatalf("view.Status = %q, want error", view.Status)
	}
	if !strings.Contains(view.LastResult, "触发失败=1") {
		t.Fatalf("view.LastResult = %q, want failed trigger count", view.LastResult)
	}
}

func TestBackfillSensorRunAdvancesOffsetAndDoesNotRetriggerAfterSuccessfulRun(t *testing.T) {
	objects := backfillSensorTestManifestObjects(t, "2001", "biz_time", time.Date(2026, 6, 29, 0, 0, 0, 0, time.UTC))
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), objects)

	seedBackfillSensorLakehouseJobTarget(t, fixture.repo, fixture.auth, "job-run-success", "Runtime Success Job")
	attachBackfillSensorJobRuntime(fixture)

	created, err := fixture.service.Create(fixture.auth, BackfillSensorUpsertInput{
		Name:               "orders sensor success",
		TableID:            encodeBackfillTableID("lakehouse", "analytics", "orders"),
		TimeField:          "biz_time",
		Granularity:        domain.BackfillSensorGranularityDay,
		RangeType:          domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues: []string{"2026-06-29"},
		TriggerType:        domain.BackfillSensorTriggerJob,
		TriggerTargetID:    "job-run-success",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if _, err := fixture.service.SetStatus(fixture.auth, created.ID, domain.BackfillSensorStatusActive); err != nil {
		t.Fatalf("SetStatus(active) error = %v", err)
	}

	view, err := fixture.service.Run(fixture.auth, created.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if view.Status != domain.BackfillSensorStatusActive {
		t.Fatalf("view.Status = %q, want active", view.Status)
	}
	if !strings.Contains(view.LastResult, "命中窗口=1") {
		t.Fatalf("view.LastResult = %q, want matched bucket count", view.LastResult)
	}
	if strings.Contains(view.LastResult, "触发失败=") {
		t.Fatalf("view.LastResult = %q, want successful summary without failures", view.LastResult)
	}

	events, total, err := fixture.repo.ListBackfillSensorEvents(fixture.auth.CurrentTenantID, created.ID, 1, 1, 20)
	if err != nil {
		t.Fatalf("ListBackfillSensorEvents() error = %v", err)
	}
	if total != 1 || len(events) != 1 {
		t.Fatalf("ListBackfillSensorEvents() = total %d len %d, want 1/1", total, len(events))
	}
	if events[0].Status != domain.BackfillSensorEventStatusTriggered {
		t.Fatalf("events[0].Status = %q, want triggered", events[0].Status)
	}
	if events[0].RuntimeVariables["backfill_time"] != "2026-06-29 00:00:00" {
		t.Fatalf("event backfill_time = %q, want 2026-06-29 00:00:00", events[0].RuntimeVariables["backfill_time"])
	}
	if events[0].RuntimeVariables["latest_time"] != "2026-06-29 10:00:00" {
		t.Fatalf("event latest_time = %q, want 2026-06-29 10:00:00", events[0].RuntimeVariables["latest_time"])
	}
	if events[0].RuntimeVariables["last_fill_time"] != "2026-06-28 00:00:00" {
		t.Fatalf("event last_fill_time = %q, want 2026-06-28 00:00:00", events[0].RuntimeVariables["last_fill_time"])
	}
	if events[0].RuntimeVariables["window_start"] != "2026-06-29 00:00:00" {
		t.Fatalf("event window_start = %q, want 2026-06-29 00:00:00", events[0].RuntimeVariables["window_start"])
	}
	if events[0].RuntimeVariables["window_end"] != "2026-06-30 00:00:00" {
		t.Fatalf("event window_end = %q, want 2026-06-30 00:00:00", events[0].RuntimeVariables["window_end"])
	}

	runs, err := fixture.repo.ListBackfillSensorTriggerRunsByEventID(fixture.auth.CurrentTenantID, events[0].ID)
	if err != nil {
		t.Fatalf("ListBackfillSensorTriggerRunsByEventID() error = %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("len(runs) = %d, want 1", len(runs))
	}
	if runs[0].Status != domain.BackfillSensorTriggerRunStatusSuccess {
		t.Fatalf("runs[0].Status = %q, want success", runs[0].Status)
	}
	if strings.TrimSpace(runs[0].ExternalRunID) == "" {
		t.Fatalf("runs[0].ExternalRunID should not be empty")
	}

	offset, err := fixture.repo.GetBackfillSensorOffset(fixture.auth.CurrentTenantID, created.ID)
	if err != nil {
		t.Fatalf("GetBackfillSensorOffset() error = %v", err)
	}
	if offset.LastSnapshotID != "2001" {
		t.Fatalf("offset.LastSnapshotID = %q, want 2001", offset.LastSnapshotID)
	}
	if offset.LastSuccessfulAt == nil {
		t.Fatalf("offset.LastSuccessfulAt = nil, want recorded success time")
	}
	if offset.LastError != "" {
		t.Fatalf("offset.LastError = %q, want empty", offset.LastError)
	}

	releases, err := fixture.repo.ListReleases(fixture.auth.CurrentTenantID, "job-run-success")
	if err != nil {
		t.Fatalf("ListReleases() error = %v", err)
	}
	if len(releases) != 0 {
		t.Fatalf("len(releases) = %d, want 0 because backfill variables use runtime-only trigger", len(releases))
	}

	secondView, err := fixture.service.Run(fixture.auth, created.ID)
	if err != nil {
		t.Fatalf("second Run() error = %v", err)
	}
	if !strings.Contains(secondView.LastResult, "未发现新 snapshot") {
		t.Fatalf("secondView.LastResult = %q, want no-new-snapshot summary", secondView.LastResult)
	}

	eventsAfter, totalAfter, err := fixture.repo.ListBackfillSensorEvents(fixture.auth.CurrentTenantID, created.ID, 1, 1, 20)
	if err != nil {
		t.Fatalf("ListBackfillSensorEvents() after second run error = %v", err)
	}
	if totalAfter != 1 || len(eventsAfter) != 1 {
		t.Fatalf("after second run total=%d len=%d, want 1/1", totalAfter, len(eventsAfter))
	}

	runsAfter, err := fixture.repo.ListBackfillSensorTriggerRunsByEventID(fixture.auth.CurrentTenantID, events[0].ID)
	if err != nil {
		t.Fatalf("ListBackfillSensorTriggerRunsByEventID() after second run error = %v", err)
	}
	if len(runsAfter) != 1 {
		t.Fatalf("len(runsAfter) = %d, want 1", len(runsAfter))
	}
}

func TestBackfillSensorScanDueSensorsOnlyScansDueRules(t *testing.T) {
	objects := backfillSensorTestManifestObjects(t, "2001", "biz_time", time.Date(2026, 6, 29, 0, 0, 0, 0, time.UTC))
	fixture := newBackfillSensorServiceFixture(t, backfillSensorTestMetadata(backfillSensorTestSnapshot{
		ID:           "2001",
		ManifestList: "s3://test-bucket/manifests/list-2001.avro",
		Timestamp:    time.Date(2026, 6, 29, 10, 0, 0, 0, time.UTC),
	}), objects)

	now := time.Now()
	dueRule := seedBackfillSensorRule(t, fixture.repo, fixture.auth, domain.BackfillSensorRule{
		ID:                  "bfs-due",
		Name:                "due sensor",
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
		TriggerTargetID:     "job-scan",
		TriggerTargetName:   "Scan Job",
		Status:              domain.BackfillSensorStatusActive,
		LastScanAt:          timePtr(now.Add(-2 * time.Hour)),
		ScanIntervalSeconds: 3600,
		LastResult:          "等待扫描",
	})
	notDueRule := seedBackfillSensorRule(t, fixture.repo, fixture.auth, domain.BackfillSensorRule{
		ID:                  "bfs-not-due",
		Name:                "not due sensor",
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
		TriggerTargetID:     "job-scan",
		TriggerTargetName:   "Scan Job",
		Status:              domain.BackfillSensorStatusActive,
		LastScanAt:          timePtr(now.Add(-5 * time.Minute)),
		ScanIntervalSeconds: 3600,
		LastResult:          "最近刚扫描",
	})
	errorRule := seedBackfillSensorRule(t, fixture.repo, fixture.auth, domain.BackfillSensorRule{
		ID:                  "bfs-error-due",
		Name:                "error due sensor",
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
		TriggerTargetID:     "job-scan",
		TriggerTargetName:   "Scan Job",
		Status:              domain.BackfillSensorStatusError,
		LastScanAt:          timePtr(now.Add(-2 * time.Hour)),
		ScanIntervalSeconds: 3600,
		LastResult:          "上次扫描失败",
	})
	seedBackfillSensorJobTarget(t, fixture.repo, fixture.auth, "job-scan", "Scan Job")
	for _, rule := range []domain.BackfillSensorRule{dueRule, errorRule} {
		if err := fixture.repo.SaveBackfillSensorOffset(domain.BackfillSensorOffset{
			SensorID:       rule.ID,
			RuleVersion:    normalizeBackfillSensorRuleVersion(rule.Version),
			TenantID:       rule.TenantID,
			ResourceScope:  rule.ResourceScope,
			Catalog:        rule.Catalog,
			DatabaseName:   rule.DatabaseName,
			Table:          rule.Table,
			LastSnapshotID: "stale-snapshot",
		}); err != nil {
			t.Fatalf("SaveBackfillSensorOffset(%s) error = %v", rule.ID, err)
		}
	}

	if err := fixture.service.ScanDueSensors(context.Background()); err != nil {
		t.Fatalf("ScanDueSensors() error = %v", err)
	}

	dueAfter := loadBackfillSensorRule(t, fixture.repo, fixture.auth, dueRule.ID)
	if dueAfter.LastScanAt == nil {
		t.Fatalf("dueAfter.LastScanAt = nil, want updated scan timestamp")
	}
	if !strings.Contains(dueAfter.LastResult, "扫描完成") {
		t.Fatalf("dueAfter.LastResult = %q, want scan summary", dueAfter.LastResult)
	}
	if !strings.Contains(dueAfter.LastResult, "触发失败=1") {
		t.Fatalf("dueAfter.LastResult = %q, want failed trigger count", dueAfter.LastResult)
	}
	errorAfter := loadBackfillSensorRule(t, fixture.repo, fixture.auth, errorRule.ID)
	if errorAfter.LastScanAt == nil {
		t.Fatalf("errorAfter.LastScanAt = nil, want updated scan timestamp for error rule")
	}
	if !strings.Contains(errorAfter.LastResult, "扫描完成") {
		t.Fatalf("errorAfter.LastResult = %q, want scan summary for error rule", errorAfter.LastResult)
	}

	notDueAfter := loadBackfillSensorRule(t, fixture.repo, fixture.auth, notDueRule.ID)
	if notDueAfter.LastScanAt == nil || !notDueAfter.LastScanAt.UTC().Truncate(time.Microsecond).Equal(notDueRule.LastScanAt.UTC().Truncate(time.Microsecond)) {
		t.Fatalf("notDueAfter.LastScanAt = %v, want unchanged %v", notDueAfter.LastScanAt, notDueRule.LastScanAt)
	}
	if notDueAfter.LastResult != "最近刚扫描" {
		t.Fatalf("notDueAfter.LastResult = %q, want 最近刚扫描", notDueAfter.LastResult)
	}

	events, total, err := fixture.repo.ListBackfillSensorEvents(fixture.auth.CurrentTenantID, dueRule.ID, 1, 1, 10)
	if err != nil {
		t.Fatalf("ListBackfillSensorEvents(due) error = %v", err)
	}
	if total != 1 || len(events) != 1 {
		t.Fatalf("due events = total %d len %d, want 1/1", total, len(events))
	}
	notDueEvents, notDueTotal, err := fixture.repo.ListBackfillSensorEvents(fixture.auth.CurrentTenantID, notDueRule.ID, 1, 1, 10)
	if err != nil {
		t.Fatalf("ListBackfillSensorEvents(not due) error = %v", err)
	}
	if notDueTotal != 0 || len(notDueEvents) != 0 {
		t.Fatalf("not due events = total %d len %d, want 0/0", notDueTotal, len(notDueEvents))
	}
}

type backfillSensorServiceFixture struct {
	repo    *store.Repository
	service *BackfillSensorService
	auth    AuthContext
}

type backfillSensorTestSnapshot struct {
	ID           string
	ManifestList string
	Timestamp    time.Time
}

type backfillSensorTestMetadataOptions struct {
	TimeFieldName      string
	TimeFieldDataType  string
	PartitionTransform string
	DefaultDataFormat  string
}

func newBackfillSensorServiceFixture(t *testing.T, metadata map[string]any, s3Objects map[string][]byte) backfillSensorServiceFixture {
	t.Helper()

	db := openBackfillSensorTestDB(t)
	truncateBackfillSensorTestTables(t, db)

	auth := AuthContext{
		User: AuthUser{
			ID:          "usr-backfill-test",
			Username:    "backfill-test",
			DisplayName: "Backfill Test",
		},
		CurrentTenantID:   "tenant-backfill-test",
		CurrentTenantRole: domain.TenantRoleAdmin,
	}
	seedBackfillSensorTenant(t, store.NewRepository(db), auth.CurrentTenantID)

	catalogServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/config":
			writeJSON(t, w, map[string]any{
				"overrides": map[string]any{"prefix": "catalog-amoro"},
			})
		case "/v1/catalog-amoro/namespaces/analytics/tables/orders":
			writeJSON(t, w, map[string]any{
				"metadata": metadata,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(catalogServer.Close)

	s3Server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/")
		payload, ok := s3Objects[key]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Accept-Ranges", "bytes")
		switch r.Method {
		case http.MethodHead:
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			return
		case http.MethodGet:
			if rangeHeader := strings.TrimSpace(r.Header.Get("Range")); rangeHeader != "" {
				start, end, ok := parseBackfillSensorByteRange(t, rangeHeader, len(payload))
				if !ok {
					w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", len(payload)))
					http.Error(w, "invalid range", http.StatusRequestedRangeNotSatisfiable)
					return
				}
				chunk := payload[start : end+1]
				w.Header().Set("Content-Length", strconv.Itoa(len(chunk)))
				w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, len(payload)))
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write(chunk)
				return
			}
			w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
			_, _ = w.Write(payload)
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(s3Server.Close)

	repo := store.NewRepository(db)
	service := NewBackfillSensorService(repo, config.Config{
		AmoroRestURI:      catalogServer.URL,
		AmoroWarehouse:    "catalog-amoro",
		AmoroUsername:     "admin",
		AmoroPassword:     "secret",
		S3Endpoint:        s3Server.URL,
		S3PathStyleAccess: "true",
		S3AccessKey:       "test",
		S3SecretKey:       "test",
		AppTimeZone:       "UTC",
	})

	return backfillSensorServiceFixture{
		repo:    repo,
		service: service,
		auth:    auth,
	}
}

func openBackfillSensorTestDB(t *testing.T) *gorm.DB {
	t.Helper()

	dsn := strings.TrimSpace(os.Getenv(backfillSensorTestPostgresDSNEnv))
	if dsn == "" {
		t.Skipf("set %s to run backfill sensor service tests", backfillSensorTestPostgresDSNEnv)
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open postgres test db: %v", err)
	}
	if err := database.Migrate(db); err != nil {
		t.Fatalf("migrate postgres test db: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db.DB() error = %v", err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
	})
	return db
}

func truncateBackfillSensorTestTables(t *testing.T, db *gorm.DB) {
	t.Helper()

	statement := strings.Join([]string{
		"TRUNCATE TABLE",
		"manual_backfill_instances,",
		"manual_backfill_batches,",
		"sensor_trigger_runs,",
		"sensor_events,",
		"sensor_offsets,",
		"sensor_rules,",
		"job_runtime_logs,",
		"job_run_events,",
		"job_runs,",
		"job_releases,",
		"dag_node_runs,",
		"dag_runs,",
		"dag_edges,",
		"dag_nodes,",
		"dag_workflows,",
		"sync_jobs,",
		"user_tenant_memberships,",
		"app_users,",
		"tenants",
		"RESTART IDENTITY CASCADE",
	}, " ")
	if err := db.Exec(statement).Error; err != nil {
		t.Fatalf("truncate test tables: %v", err)
	}
}

func seedBackfillSensorTenant(t *testing.T, repo *store.Repository, tenantID string) {
	t.Helper()

	now := time.Now()
	if _, err := repo.EnsureTenant(domain.Tenant{
		ID:          tenantID,
		Code:        "backfill-test",
		Name:        "Backfill Test",
		Description: "service test tenant",
		CreatedAt:   now,
		UpdatedAt:   now,
	}); err != nil {
		t.Fatalf("EnsureTenant(%q) error = %v", tenantID, err)
	}
}

func seedBackfillSensorJobTarget(t *testing.T, repo *store.Repository, auth AuthContext, id string, name string) domain.SyncJob {
	t.Helper()

	tenantID, scope := auth.TenantScope()
	now := time.Now()
	job, err := repo.CreateJob(domain.SyncJob{
		ID:             id,
		TenantID:       tenantID,
		ResourceScope:  scope,
		CreatedBy:      auth.User.ID,
		JobType:        domain.JobTypeSQLSync,
		Name:           name,
		RuntimeName:    "runtime-" + id,
		SourceID:       "src-" + id,
		SourceTableID:  "src-table-" + id,
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "analytics",
		TargetTable:    "orders",
		SyncMode:       domain.SyncModeOverwrite,
		SQLMode:        domain.SQLModeTemplate,
		Status:         domain.JobStatusPublished,
		CreatedAt:      now,
		UpdatedAt:      now,
	})
	if err != nil {
		t.Fatalf("CreateJob(%q) error = %v", id, err)
	}
	return job
}

func seedBackfillSensorLakehouseJobTarget(t *testing.T, repo *store.Repository, auth AuthContext, id string, name string) domain.SyncJob {
	t.Helper()

	tenantID, scope := auth.TenantScope()
	now := time.Now()
	job, err := repo.CreateJob(domain.SyncJob{
		ID:             id,
		TenantID:       tenantID,
		ResourceScope:  scope,
		CreatedBy:      auth.User.ID,
		JobType:        domain.JobTypeSQLSync,
		Name:           name,
		RuntimeName:    "runtime-" + id,
		SourceID:       domain.LakehouseSourceID,
		SourceTableID:  "lakehouse-table-" + id,
		SourceCatalog:  "lakehouse",
		SourceDatabase: "analytics",
		SourceTable:    "orders_source",
		TargetSourceID: domain.LakehouseSourceID,
		TargetCatalog:  "lakehouse",
		TargetDatabase: "analytics",
		TargetTable:    "orders_target",
		SyncMode:       domain.SyncModeOverwrite,
		SQLMode:        domain.SQLModeTemplate,
		Status:         domain.JobStatusPublished,
		Resources: domain.ResourceSpec{
			Parallelism:         1,
			TaskManagerReplicas: 1,
		},
		CreatedAt: now,
		UpdatedAt: now,
	})
	if err != nil {
		t.Fatalf("CreateJob(%q) error = %v", id, err)
	}
	return job
}

func attachBackfillSensorJobRuntime(fixture backfillSensorServiceFixture) {
	cfg := fixture.service.cfg
	if strings.TrimSpace(cfg.KubernetesNamespace) == "" {
		cfg.KubernetesNamespace = "lakehouse"
	}
	if strings.TrimSpace(cfg.KubernetesFlinkImage) == "" {
		cfg.KubernetesFlinkImage = "flink:test"
	}
	if strings.TrimSpace(cfg.KubernetesFlinkSA) == "" {
		cfg.KubernetesFlinkSA = "lakehouse-platform-runtime"
	}
	if strings.TrimSpace(cfg.FetchDepsImage) == "" {
		cfg.FetchDepsImage = "busybox:latest"
	}
	if strings.TrimSpace(cfg.FlinkJarsPVC) == "" {
		cfg.FlinkJarsPVC = "flink-jars"
	}
	if strings.TrimSpace(cfg.FlinkRunnerJarURL) == "" {
		cfg.FlinkRunnerJarURL = "https://example.com/flink-sql-runner.jar"
	}
	if strings.TrimSpace(cfg.IcebergRuntimeJarURL) == "" {
		cfg.IcebergRuntimeJarURL = "https://example.com/iceberg-runtime.jar"
	}
	if strings.TrimSpace(cfg.IcebergAWSBundleJarURL) == "" {
		cfg.IcebergAWSBundleJarURL = "https://example.com/iceberg-aws-bundle.jar"
	}
	if strings.TrimSpace(cfg.MySQLDriverJarURL) == "" {
		cfg.MySQLDriverJarURL = "https://example.com/mysql-connector.jar"
	}
	if strings.TrimSpace(cfg.ClickHouseDriverJarURL) == "" {
		cfg.ClickHouseDriverJarURL = "https://example.com/clickhouse-jdbc.jar"
	}
	if strings.TrimSpace(cfg.ClickHouseFlinkJarURL) == "" {
		cfg.ClickHouseFlinkJarURL = "https://example.com/flink-clickhouse.jar"
	}
	if strings.TrimSpace(cfg.HadoopClientAPIJarURL) == "" {
		cfg.HadoopClientAPIJarURL = "https://example.com/hadoop-client-api.jar"
	}
	if strings.TrimSpace(cfg.HadoopClientRuntimeJarURL) == "" {
		cfg.HadoopClientRuntimeJarURL = "https://example.com/hadoop-client-runtime.jar"
	}
	if strings.TrimSpace(cfg.S3PrestoPluginJarURL) == "" {
		cfg.S3PrestoPluginJarURL = "https://example.com/flink-s3-fs-presto.jar"
	}
	if strings.TrimSpace(cfg.FlinkParquetJarURL) == "" {
		cfg.FlinkParquetJarURL = "https://example.com/flink-parquet.jar"
	}
	if strings.TrimSpace(cfg.FlinkJDBCConnectorJarURL) == "" {
		cfg.FlinkJDBCConnectorJarURL = "https://example.com/flink-connector-jdbc.jar"
	}
	if strings.TrimSpace(cfg.HTTPCore5JarURL) == "" {
		cfg.HTTPCore5JarURL = "https://example.com/httpcore5.jar"
	}
	if strings.TrimSpace(cfg.HTTPClient5JarURL) == "" {
		cfg.HTTPClient5JarURL = "https://example.com/httpclient5.jar"
	}
	if strings.TrimSpace(cfg.HTTPCore5H2JarURL) == "" {
		cfg.HTTPCore5H2JarURL = "https://example.com/httpcore5-h2.jar"
	}
	if strings.TrimSpace(cfg.S3Endpoint) == "" {
		cfg.S3Endpoint = "http://example.com"
	}
	if strings.TrimSpace(cfg.S3PathStyleAccess) == "" {
		cfg.S3PathStyleAccess = "true"
	}
	if strings.TrimSpace(cfg.S3AccessKey) == "" {
		cfg.S3AccessKey = "test"
	}
	if strings.TrimSpace(cfg.S3SecretKey) == "" {
		cfg.S3SecretKey = "test"
	}
	if strings.TrimSpace(cfg.FlinkStateRoot) == "" {
		cfg.FlinkStateRoot = "s3://test-bucket/flink"
	}

	releaser := &KubernetesReleaseService{
		client:    dynamicfake.NewSimpleDynamicClient(runtime.NewScheme()),
		namespace: cfg.KubernetesNamespace,
	}
	jobService := &JobService{
		store:     fixture.repo,
		templates: NewArtifactTemplateService(cfg),
		releaser:  releaser,
	}
	fixture.service.SetRuntimeServices(jobService, nil)
}

func seedBackfillSensorRule(t *testing.T, repo *store.Repository, auth AuthContext, rule domain.BackfillSensorRule) domain.BackfillSensorRule {
	t.Helper()

	tenantID, scope := auth.TenantScope()
	now := time.Now()
	if strings.TrimSpace(rule.ID) == "" {
		rule.ID = store.NewID("bfs")
	}
	if strings.TrimSpace(rule.TenantID) == "" {
		rule.TenantID = tenantID
	}
	if strings.TrimSpace(string(rule.ResourceScope)) == "" {
		rule.ResourceScope = scope
	}
	if strings.TrimSpace(rule.CreatedBy) == "" {
		rule.CreatedBy = auth.User.ID
	}
	if rule.Version < 1 {
		rule.Version = 1
	}
	if rule.CreatedAt.IsZero() {
		rule.CreatedAt = now
	}
	if rule.UpdatedAt.IsZero() {
		rule.UpdatedAt = now
	}
	created, err := repo.CreateBackfillSensor(rule)
	if err != nil {
		t.Fatalf("CreateBackfillSensor(%q) error = %v", rule.ID, err)
	}
	return created
}

func loadBackfillSensorRule(t *testing.T, repo *store.Repository, auth AuthContext, id string) domain.BackfillSensorRule {
	t.Helper()

	rule, err := repo.GetBackfillSensor(auth.CurrentTenantID, id)
	if err != nil {
		t.Fatalf("GetBackfillSensor(%q) error = %v", id, err)
	}
	return rule
}

func backfillSensorTestMetadata(snapshot backfillSensorTestSnapshot) map[string]any {
	return backfillSensorTestMetadataWithOptions(snapshot, backfillSensorTestMetadataOptions{})
}

func backfillSensorTestMetadataWithOptions(snapshot backfillSensorTestSnapshot, opts backfillSensorTestMetadataOptions) map[string]any {
	snapshotNumericID, err := strconv.ParseInt(strings.TrimSpace(snapshot.ID), 10, 64)
	if err != nil || snapshotNumericID == 0 {
		snapshotNumericID = 2001
	}
	timeFieldName := strings.TrimSpace(opts.TimeFieldName)
	if timeFieldName == "" {
		timeFieldName = "biz_time"
	}
	timeFieldDataType := strings.TrimSpace(opts.TimeFieldDataType)
	if timeFieldDataType == "" {
		timeFieldDataType = "timestamp"
	}
	partitionTransform := strings.TrimSpace(opts.PartitionTransform)
	if partitionTransform == "" {
		partitionTransform = "day"
	}
	return map[string]any{
		"current-schema-id":   1,
		"default-spec-id":     10,
		"current-snapshot-id": snapshotNumericID,
		"properties": map[string]any{
			"write.format.default": strings.TrimSpace(opts.DefaultDataFormat),
		},
		"schemas": []any{
			map[string]any{
				"schema-id": 1,
				"fields": []any{
					map[string]any{"id": 7, "name": timeFieldName, "type": timeFieldDataType, "required": true},
					map[string]any{"id": 8, "name": "order_id", "type": "string", "required": false},
				},
			},
		},
		"partition-specs": []any{
			map[string]any{
				"spec-id": 10,
				"fields": []any{
					map[string]any{"source-id": 7, "name": timeFieldName, "transform": partitionTransform},
				},
			},
		},
		"snapshots": []any{
			map[string]any{
				"snapshot-id":   snapshotNumericID,
				"manifest-list": snapshot.ManifestList,
				"timestamp-ms":  snapshot.Timestamp.UnixMilli(),
				"summary": map[string]any{
					"operation": "append",
				},
			},
		},
	}
}

func backfillSensorTestManifestObjects(t *testing.T, snapshotID string, partitionField string, bucketTime time.Time) map[string][]byte {
	t.Helper()

	manifestPath := "test-bucket/manifests/manifest-" + snapshotID + ".avro"
	manifestListPath := "test-bucket/manifests/list-" + snapshotID + ".avro"
	dataFilePath := "test-bucket/data/data-" + snapshotID + ".parquet"
	partitionValue := int(bucketTime.UTC().Sub(time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)).Hours() / 24)
	type row struct {
		ID      int64     `parquet:"id"`
		BizTime time.Time `parquet:"biz_time,timestamp(microsecond)"`
		Payload string    `parquet:"payload"`
	}
	dataFile := mustWriteBackfillParquet(t, []row{
		{ID: 1, BizTime: bucketTime.In(time.Local).Add(9 * time.Hour), Payload: "matched"},
	})

	manifestList := mustBackfillSensorOCF(t, `{
		"type":"record",
		"name":"manifest_file",
		"fields":[
			{"name":"manifest_path","type":"string"},
			{"name":"partition_spec_id","type":"int"},
			{"name":"added_snapshot_id","type":"long"},
			{"name":"content","type":"int"},
			{"name":"partitions","type":{"type":"array","items":{
				"type":"record",
				"name":"field_summary",
				"fields":[
					{"name":"contains_null","type":"boolean"},
					{"name":"contains_nan","type":["null","boolean"],"default":null},
					{"name":"lower_bound","type":["null","bytes"],"default":null},
					{"name":"upper_bound","type":["null","bytes"],"default":null}
				]
			}}}
		]
	}`, []map[string]any{
		{
			"manifest_path":     "s3://test-bucket/manifests/manifest-" + snapshotID + ".avro",
			"partition_spec_id": 10,
			"added_snapshot_id": mustAtoi64(t, snapshotID),
			"content":           0,
			"partitions":        []any{},
		},
	})
	manifest := mustBackfillSensorOCF(t, fmt.Sprintf(`{
		"type":"record",
		"name":"manifest_entry",
		"fields":[
			{"name":"status","type":"int"},
			{"name":"snapshot_id","type":"long"},
			{"name":"data_file","type":{
				"type":"record",
				"name":"data_file_record",
				"fields":[
					{"name":"content","type":"int"},
					{"name":"file_path","type":"string"},
					{"name":"file_format","type":"string"},
					{"name":"file_size_in_bytes","type":"long"},
					{"name":"partition","type":{
						"type":"record",
						"name":"partition_data",
						"fields":[
							{"name":"%s","type":"int"}
						]
					}}
				]
			}}
		]
	}`, partitionField), []map[string]any{
		{
			"status":      1,
			"snapshot_id": mustAtoi64(t, snapshotID),
			"data_file": map[string]any{
				"content":            0,
				"file_path":          "s3://" + dataFilePath,
				"file_format":        "PARQUET",
				"file_size_in_bytes": int64(len(dataFile)),
				"partition": map[string]any{
					partitionField: partitionValue,
				},
			},
		},
	})

	return map[string][]byte{
		manifestListPath: manifestList,
		manifestPath:     manifest,
		dataFilePath:     dataFile,
	}
}

func backfillSensorRemovedOnlyManifestObjects(t *testing.T, snapshotID string) map[string][]byte {
	t.Helper()

	manifestPath := "test-bucket/manifests/manifest-" + snapshotID + ".avro"
	manifestListPath := "test-bucket/manifests/list-" + snapshotID + ".avro"
	manifestList := mustBackfillSensorOCF(t, `{
		"type":"record",
		"name":"manifest_file",
		"fields":[
			{"name":"manifest_path","type":"string"},
			{"name":"partition_spec_id","type":"int"},
			{"name":"added_snapshot_id","type":"long"},
			{"name":"content","type":"int"},
			{"name":"partitions","type":{"type":"array","items":{
				"type":"record",
				"name":"field_summary",
				"fields":[
					{"name":"contains_null","type":"boolean"},
					{"name":"contains_nan","type":["null","boolean"],"default":null},
					{"name":"lower_bound","type":["null","bytes"],"default":null},
					{"name":"upper_bound","type":["null","bytes"],"default":null}
				]
			}}}
		]
	}`, []map[string]any{
		{
			"manifest_path":     "s3://test-bucket/manifests/manifest-" + snapshotID + ".avro",
			"partition_spec_id": 10,
			"added_snapshot_id": mustAtoi64(t, snapshotID),
			"content":           0,
			"partitions":        []any{},
		},
	})
	manifest := mustBackfillSensorOCF(t, `{
		"type":"record",
		"name":"manifest_entry",
		"fields":[
			{"name":"status","type":"int"},
			{"name":"snapshot_id","type":"long"},
			{"name":"data_file","type":{
				"type":"record",
				"name":"data_file_record_removed_only",
				"fields":[
					{"name":"content","type":"int"},
					{"name":"file_path","type":"string"},
					{"name":"file_format","type":"string"},
					{"name":"file_size_in_bytes","type":"long"},
					{"name":"partition","type":{
						"type":"record",
						"name":"partition_data_removed_only",
						"fields":[
							{"name":"biz_time","type":"int"}
						]
					}}
				]
			}}
		]
	}`, []map[string]any{
		{
			"status":      2,
			"snapshot_id": mustAtoi64(t, snapshotID),
			"data_file": map[string]any{
				"content":            0,
				"file_path":          "s3://test-bucket/data/removed-" + snapshotID + ".parquet",
				"file_format":        "PARQUET",
				"file_size_in_bytes": int64(128),
				"partition": map[string]any{
					"biz_time": 20634,
				},
			},
		},
	})
	return map[string][]byte{
		manifestListPath: manifestList,
		manifestPath:     manifest,
	}
}

func mustBackfillSensorOCF(t *testing.T, schema string, rows []map[string]any) []byte {
	t.Helper()

	var buf bytes.Buffer
	writer, err := goavro.NewOCFWriter(goavro.OCFConfig{
		W:      &buf,
		Schema: schema,
	})
	if err != nil {
		t.Fatalf("NewOCFWriter() error = %v", err)
	}
	if err := writer.Append(rows); err != nil {
		t.Fatalf("OCFWriter.Append() error = %v", err)
	}
	return buf.Bytes()
}

func mustAtoi64(t *testing.T, value string) int64 {
	t.Helper()

	parsed, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		t.Fatalf("ParseInt(%q) error = %v", value, err)
	}
	return parsed
}

func parseBackfillSensorByteRange(t *testing.T, header string, size int) (int, int, bool) {
	t.Helper()

	if size <= 0 {
		return 0, 0, false
	}
	if !strings.HasPrefix(header, "bytes=") {
		return 0, 0, false
	}
	parts := strings.SplitN(strings.TrimPrefix(header, "bytes="), "-", 2)
	if len(parts) != 2 {
		return 0, 0, false
	}
	start, err := strconv.Atoi(strings.TrimSpace(parts[0]))
	if err != nil || start < 0 || start >= size {
		return 0, 0, false
	}
	if strings.TrimSpace(parts[1]) == "" {
		return start, size - 1, true
	}
	end, err := strconv.Atoi(strings.TrimSpace(parts[1]))
	if err != nil || end < start {
		return 0, 0, false
	}
	if end >= size {
		end = size - 1
	}
	return start, end, true
}

func timePtr(value time.Time) *time.Time {
	return &value
}
