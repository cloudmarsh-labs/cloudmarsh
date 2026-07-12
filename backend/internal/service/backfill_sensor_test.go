package service

import (
	"slices"
	"testing"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func TestNormalizeBackfillSensorInput(t *testing.T) {
	input := BackfillSensorUpsertInput{
		Name:                "  sensor daily  ",
		TableID:             "  table-id  ",
		TimeField:           "  biz_time  ",
		RecentWindowCount:   0,
		SpecificTimeValues:  []string{" 2026-06-01 ", "", "  ", "2026-06-02"},
		TimeRangeStart:      " 2026-06-01 00:00:00 ",
		TimeRangeEnd:        " 2026-06-02 00:00:00 ",
		TriggerTargetID:     "  job-1  ",
		ScanIntervalSeconds: 1800,
	}

	got := normalizeBackfillSensorInput(input)

	if got.Name != "sensor daily" {
		t.Fatalf("Name = %q, want sensor daily", got.Name)
	}
	if got.TableID != "table-id" {
		t.Fatalf("TableID = %q, want table-id", got.TableID)
	}
	if got.TimeField != "biz_time" {
		t.Fatalf("TimeField = %q, want biz_time", got.TimeField)
	}
	if got.RecentWindowCount != 3 {
		t.Fatalf("RecentWindowCount = %d, want 3", got.RecentWindowCount)
	}
	if !slices.Equal(got.SpecificTimeValues, []string{"2026-06-01", "2026-06-02"}) {
		t.Fatalf("SpecificTimeValues = %#v, want trimmed non-empty values", got.SpecificTimeValues)
	}
	if got.TimeRangeStart != "2026-06-01 00:00:00" {
		t.Fatalf("TimeRangeStart = %q, want trimmed value", got.TimeRangeStart)
	}
	if got.TimeRangeEnd != "2026-06-02 00:00:00" {
		t.Fatalf("TimeRangeEnd = %q, want trimmed value", got.TimeRangeEnd)
	}
	if got.TriggerTargetID != "job-1" {
		t.Fatalf("TriggerTargetID = %q, want job-1", got.TriggerTargetID)
	}
	if got.ScanIntervalSeconds != 3600 {
		t.Fatalf("ScanIntervalSeconds = %d, want floor 3600", got.ScanIntervalSeconds)
	}
}

func TestNormalizeBackfillSensorInputKeepsExplicitPositiveValues(t *testing.T) {
	input := BackfillSensorUpsertInput{
		RecentWindowCount:   5,
		SpecificTimeValues:  []string{"2026-06-01"},
		ScanIntervalSeconds: 7200,
	}

	got := normalizeBackfillSensorInput(input)

	if got.RecentWindowCount != 5 {
		t.Fatalf("RecentWindowCount = %d, want 5", got.RecentWindowCount)
	}
	if got.ScanIntervalSeconds != 7200 {
		t.Fatalf("ScanIntervalSeconds = %d, want 7200", got.ScanIntervalSeconds)
	}
}

func TestBackfillSensorDueUsesTimeWindowBoundaries(t *testing.T) {
	previous := currentBackfillTimeLocation()
	configureBackfillTimeLocation("Asia/Shanghai")
	t.Cleanup(func() {
		backfillTimeLocationMu.Lock()
		backfillTimeLocation = previous
		backfillTimeLocationMu.Unlock()
	})

	t.Run("hour window", func(t *testing.T) {
		last := time.Date(2026, 6, 29, 10, 35, 0, 0, currentBackfillTimeLocation())
		rule := domain.BackfillSensorRule{
			ScanIntervalValue: 1,
			ScanIntervalUnit:  domain.BackfillSensorIntervalHour,
			LastScanAt:        &last,
		}
		now := time.Date(2026, 6, 29, 11, 0, 0, 0, currentBackfillTimeLocation())
		if !backfillSensorDue(rule, now) {
			t.Fatalf("backfillSensorDue() = false, want true at next hour window")
		}
	})

	t.Run("day window", func(t *testing.T) {
		last := time.Date(2026, 6, 28, 0, 5, 0, 0, currentBackfillTimeLocation())
		rule := domain.BackfillSensorRule{
			ScanIntervalValue: 1,
			ScanIntervalUnit:  domain.BackfillSensorIntervalDay,
			LastScanAt:        &last,
		}
		now := time.Date(2026, 6, 29, 0, 0, 0, 0, currentBackfillTimeLocation())
		if !backfillSensorDue(rule, now) {
			t.Fatalf("backfillSensorDue() = false, want true at next day window")
		}
	})

	t.Run("month window", func(t *testing.T) {
		last := time.Date(2026, 2, 1, 0, 10, 0, 0, currentBackfillTimeLocation())
		rule := domain.BackfillSensorRule{
			ScanIntervalValue: 1,
			ScanIntervalUnit:  domain.BackfillSensorIntervalMonth,
			LastScanAt:        &last,
		}
		now := time.Date(2026, 3, 1, 0, 0, 0, 0, currentBackfillTimeLocation())
		if !backfillSensorDue(rule, now) {
			t.Fatalf("backfillSensorDue() = false, want true at next month window")
		}
	})
}

func TestBuildBackfillSensorRuntimeVariables(t *testing.T) {
	previous := currentBackfillTimeLocation()
	configureBackfillTimeLocation("Asia/Shanghai")
	t.Cleanup(func() {
		backfillTimeLocationMu.Lock()
		backfillTimeLocation = previous
		backfillTimeLocationMu.Unlock()
	})

	rule := domain.BackfillSensorRule{Granularity: domain.BackfillSensorGranularityHour}
	latest := time.Date(2026, 7, 7, 16, 30, 15, 0, currentBackfillTimeLocation())
	execution := time.Date(2026, 7, 7, 16, 31, 20, 0, currentBackfillTimeLocation())
	variables, err := buildBackfillSensorRuntimeVariables(rule, "2026-07-07 13:00:00", latest, execution)
	if err != nil {
		t.Fatalf("buildBackfillSensorRuntimeVariables() error = %v", err)
	}
	if variables["backfill_time"] != "2026-07-07 13:00:00" {
		t.Fatalf("backfill_time = %q", variables["backfill_time"])
	}
	if variables["latest_time"] != "2026-07-07 16:30:15" {
		t.Fatalf("latest_time = %q", variables["latest_time"])
	}
	if variables["last_fill_time"] != "2026-07-07 12:00:00" {
		t.Fatalf("last_fill_time = %q", variables["last_fill_time"])
	}
	if variables["window_start"] != "2026-07-07 13:00:00" {
		t.Fatalf("window_start = %q", variables["window_start"])
	}
	if variables["window_end"] != "2026-07-07 14:00:00" {
		t.Fatalf("window_end = %q", variables["window_end"])
	}
	if len(variables) != 5 {
		t.Fatalf("variables = %#v, want exactly five variables", variables)
	}
}

func TestBuildAllowedBackfillBucketsRecentWindowsUsePreviousWindowAsBase(t *testing.T) {
	previous := currentBackfillTimeLocation()
	configureBackfillTimeLocation("UTC")
	t.Cleanup(func() {
		backfillTimeLocationMu.Lock()
		backfillTimeLocation = previous
		backfillTimeLocationMu.Unlock()
	})

	rule := domain.BackfillSensorRule{
		RangeType:         domain.BackfillSensorRangeRecentWindows,
		Granularity:       domain.BackfillSensorGranularityDay,
		RecentWindowCount: 3,
	}
	snapshotTime := time.Date(2026, 6, 1, 4, 0, 0, 0, time.UTC)
	snapshot := LakehouseSnapshot{
		ID:        "older-snapshot",
		Timestamp: &snapshotTime,
	}
	scannedAt := time.Date(2026, 6, 29, 10, 15, 0, 0, time.UTC)

	got, notes, err := buildAllowedBackfillBuckets(rule, snapshot, scannedAt)
	if err != nil {
		t.Fatalf("buildAllowedBackfillBuckets() error = %v", err)
	}
	want := []string{"2026-06-26", "2026-06-27", "2026-06-28"}
	if !slices.Equal(got, want) {
		t.Fatalf("buildAllowedBackfillBuckets() = %#v, want %#v", got, want)
	}
	if len(notes) != 0 {
		t.Fatalf("notes = %#v, want empty", notes)
	}
}

func TestBuildAllowedBackfillBucketsRecentHourExcludesCurrentHour(t *testing.T) {
	previous := currentBackfillTimeLocation()
	configureBackfillTimeLocation("UTC")
	t.Cleanup(func() {
		backfillTimeLocationMu.Lock()
		backfillTimeLocation = previous
		backfillTimeLocationMu.Unlock()
	})

	rule := domain.BackfillSensorRule{
		RangeType:         domain.BackfillSensorRangeRecentWindows,
		Granularity:       domain.BackfillSensorGranularityHour,
		RecentWindowCount: 2,
	}
	scannedAt := time.Date(2026, 6, 29, 10, 15, 0, 0, time.UTC)

	got, notes, err := buildAllowedBackfillBuckets(rule, LakehouseSnapshot{}, scannedAt)
	if err != nil {
		t.Fatalf("buildAllowedBackfillBuckets() error = %v", err)
	}
	want := []string{"2026-06-29 08:00:00", "2026-06-29 09:00:00"}
	if !slices.Equal(got, want) {
		t.Fatalf("buildAllowedBackfillBuckets() = %#v, want %#v", got, want)
	}
	if len(notes) != 0 {
		t.Fatalf("notes = %#v, want empty", notes)
	}
}

func TestValidateBackfillRangeInput(t *testing.T) {
	testCases := []struct {
		name    string
		input   BackfillSensorUpsertInput
		wantErr string
	}{
		{
			name: "recent windows require count",
			input: BackfillSensorUpsertInput{
				RangeType:         domain.BackfillSensorRangeRecentWindows,
				RecentWindowCount: 0,
			},
			wantErr: "请填写最近时间窗口数量",
		},
		{
			name: "recent windows accept positive count",
			input: BackfillSensorUpsertInput{
				RangeType:         domain.BackfillSensorRangeRecentWindows,
				RecentWindowCount: 2,
			},
		},
		{
			name: "specific times require values",
			input: BackfillSensorUpsertInput{
				RangeType: domain.BackfillSensorRangeSpecificTimes,
			},
			wantErr: "请至少填写一个业务时间值",
		},
		{
			name: "specific times accept values",
			input: BackfillSensorUpsertInput{
				RangeType:          domain.BackfillSensorRangeSpecificTimes,
				SpecificTimeValues: []string{"2026-06-01"},
			},
		},
		{
			name: "time range requires both ends",
			input: BackfillSensorUpsertInput{
				RangeType:      domain.BackfillSensorRangeTimeRange,
				TimeRangeStart: "2026-06-01 00:00:00",
			},
			wantErr: "请完整填写业务时间范围",
		},
		{
			name: "time range accepts complete range",
			input: BackfillSensorUpsertInput{
				RangeType:      domain.BackfillSensorRangeTimeRange,
				TimeRangeStart: "2026-06-01 00:00:00",
				TimeRangeEnd:   "2026-06-02 00:00:00",
			},
		},
		{
			name: "invalid type is rejected",
			input: BackfillSensorUpsertInput{
				RangeType: "unexpected",
			},
			wantErr: "感知范围类型不合法",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateBackfillRangeInput(tc.input)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("validateBackfillRangeInput() error = %v", err)
				}
				return
			}
			if err == nil {
				t.Fatalf("validateBackfillRangeInput() error = nil, want %q", tc.wantErr)
			}
			if err.Error() != tc.wantErr {
				t.Fatalf("validateBackfillRangeInput() error = %q, want %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestValidateBackfillTimeField(t *testing.T) {
	detail := BackfillSensorTableDetail{
		DataFileStrategyReason: "当前表默认数据文件格式为 ORC，暂不支持按增量 data file 精确读取业务时间字段",
		TimeFields: []BackfillSensorTableFieldOption{
			{
				Name:                           "biz_time",
				SupportedGranularities:         []domain.BackfillSensorGranularity{domain.BackfillSensorGranularityMonth, domain.BackfillSensorGranularityDay},
				PartitionStrategyGranularities: []domain.BackfillSensorGranularity{domain.BackfillSensorGranularityMonth, domain.BackfillSensorGranularityDay},
				DataFileStrategyGranularities:  []domain.BackfillSensorGranularity{domain.BackfillSensorGranularityMonth, domain.BackfillSensorGranularityDay},
			},
			{
				Name:                           "biz_month",
				IsPartitionKey:                 true,
				PartitionTransform:             "month",
				SupportedGranularities:         []domain.BackfillSensorGranularity{domain.BackfillSensorGranularityMonth, domain.BackfillSensorGranularityDay},
				PartitionStrategyGranularities: []domain.BackfillSensorGranularity{domain.BackfillSensorGranularityMonth},
			},
		},
	}

	t.Run("empty field name", func(t *testing.T) {
		_, err := validateBackfillTimeField(detail, "", domain.BackfillSensorGranularityDay)
		if err == nil || err.Error() != "请选择业务时间字段" {
			t.Fatalf("validateBackfillTimeField() error = %v, want 请选择业务时间字段", err)
		}
	})

	t.Run("unsupported granularity", func(t *testing.T) {
		_, err := validateBackfillTimeField(detail, "biz_time", domain.BackfillSensorGranularityHour)
		want := "字段“biz_time”不支持 小时 粒度"
		if err == nil || err.Error() != want {
			t.Fatalf("validateBackfillTimeField() error = %v, want %q", err, want)
		}
	})

	t.Run("missing field", func(t *testing.T) {
		_, err := validateBackfillTimeField(detail, "missing", domain.BackfillSensorGranularityDay)
		want := "业务时间字段不存在或不可用于回溯感知"
		if err == nil || err.Error() != want {
			t.Fatalf("validateBackfillTimeField() error = %v, want %q", err, want)
		}
	})

	t.Run("unsupported by reliable strategy", func(t *testing.T) {
		_, err := validateBackfillTimeField(detail, "biz_month", domain.BackfillSensorGranularityDay)
		want := "字段“biz_month”当前不支持按 天 粒度做回溯感知：当前分区仅支持 月 粒度；当前表默认数据文件格式为 ORC，暂不支持按增量 data file 精确读取业务时间字段"
		if err == nil || err.Error() != want {
			t.Fatalf("validateBackfillTimeField() error = %v, want %q", err, want)
		}
	})

	t.Run("returns matching field", func(t *testing.T) {
		field, err := validateBackfillTimeField(detail, "biz_time", domain.BackfillSensorGranularityDay)
		if err != nil {
			t.Fatalf("validateBackfillTimeField() error = %v", err)
		}
		if field.Name != "biz_time" {
			t.Fatalf("field.Name = %q, want biz_time", field.Name)
		}
	})
}

func TestNormalizeBackfillSensorPage(t *testing.T) {
	page, pageSize := normalizeBackfillSensorPage(0, 1000)
	if page != 1 {
		t.Fatalf("page = %d, want 1", page)
	}
	if pageSize != 100 {
		t.Fatalf("pageSize = %d, want 100", pageSize)
	}

	page, pageSize = normalizeBackfillSensorPage(2, 0)
	if page != 2 {
		t.Fatalf("page = %d, want 2", page)
	}
	if pageSize != 20 {
		t.Fatalf("pageSize = %d, want 20", pageSize)
	}
}

func TestMapBackfillSensorRuleCopiesSpecificValuesAndDefaults(t *testing.T) {
	originalLocation := currentBackfillTimeLocation()
	configureBackfillTimeLocation("Asia/Shanghai")
	t.Cleanup(func() { configureBackfillTimeLocation(originalLocation.String()) })

	scanAt := time.Date(2026, 6, 29, 9, 30, 0, 0, currentBackfillTimeLocation())
	rule := domain.BackfillSensorRule{
		ID:                  "bfs_1",
		Catalog:             "",
		DatabaseName:        "analytics",
		Table:               "orders",
		TimeField:           "biz_time",
		Granularity:         domain.BackfillSensorGranularityDay,
		Strategy:            domain.BackfillSensorStrategyPartition,
		IsTimePartitionKey:  true,
		PartitionTransform:  "day",
		RangeType:           domain.BackfillSensorRangeSpecificTimes,
		SpecificTimeValues:  []string{"2026-06-01"},
		TriggerType:         domain.BackfillSensorTriggerJob,
		TriggerTargetID:     "job_1",
		TriggerTargetName:   "daily job",
		Status:              domain.BackfillSensorStatusPaused,
		LastScanAt:          &scanAt,
		LastResult:          "",
		EventCount:          3,
		ScanIntervalSeconds: 3600,
		CreatedAt:           scanAt,
		UpdatedAt:           scanAt,
	}

	view := mapBackfillSensorRule(rule)
	rule.SpecificTimeValues[0] = "mutated"

	if view.Catalog != lakehouseFlinkCatalogName {
		t.Fatalf("Catalog = %q, want %q", view.Catalog, lakehouseFlinkCatalogName)
	}
	catalog, database, table, err := decodeBackfillTableID(view.TableID)
	if err != nil {
		t.Fatalf("decodeBackfillTableID() error = %v", err)
	}
	if catalog != lakehouseFlinkCatalogName || database != "analytics" || table != "orders" {
		t.Fatalf("decoded table = (%q, %q, %q), want (%q, analytics, orders)", catalog, database, table, lakehouseFlinkCatalogName)
	}
	if !slices.Equal(view.SpecificTimeValues, []string{"2026-06-01"}) {
		t.Fatalf("SpecificTimeValues = %#v, want copied original values", view.SpecificTimeValues)
	}
	if view.LastResult != "尚未扫描" {
		t.Fatalf("LastResult = %q, want 尚未扫描", view.LastResult)
	}
	if view.LastScanAt != "2026-06-29 09:30:00" {
		t.Fatalf("LastScanAt = %q, want formatted local time", view.LastScanAt)
	}
	if view.LastEventAt != "无" {
		t.Fatalf("LastEventAt = %q, want 无", view.LastEventAt)
	}
	if view.RangeSummary != "指定时间 2026-06-01" {
		t.Fatalf("RangeSummary = %q, want 指定时间 2026-06-01", view.RangeSummary)
	}
	if view.ScanIntervalLabel != "1 小时" {
		t.Fatalf("ScanIntervalLabel = %q, want 1 小时", view.ScanIntervalLabel)
	}
}

func TestMapBackfillSensorSummaryUsesCompactFields(t *testing.T) {
	scanAt := time.Date(2026, 6, 29, 9, 30, 0, 0, time.Local)
	rule := domain.BackfillSensorRule{
		ID:                "bfs_summary",
		Catalog:           "",
		DatabaseName:      "analytics",
		Table:             "orders",
		TimeField:         "biz_time",
		Granularity:       domain.BackfillSensorGranularityHour,
		TriggerType:       domain.BackfillSensorTriggerJob,
		TriggerTargetID:   "job_1",
		TriggerTargetName: "hourly job",
		Status:            domain.BackfillSensorStatusActive,
		LastScanAt:        &scanAt,
		LastResult:        "",
		EventCount:        7,
	}

	view := mapBackfillSensorSummary(rule)
	if view.TableID == "" {
		t.Fatalf("TableID should not be empty")
	}
	if view.Catalog != lakehouseFlinkCatalogName {
		t.Fatalf("Catalog = %q, want %q", view.Catalog, lakehouseFlinkCatalogName)
	}
	if view.LastResult != "尚未扫描" {
		t.Fatalf("LastResult = %q, want 尚未扫描", view.LastResult)
	}
	if view.Granularity != domain.BackfillSensorGranularityHour {
		t.Fatalf("Granularity = %q, want hour", view.Granularity)
	}
	if view.RangeSummary != "最近 3 个小时级历史窗口" {
		t.Fatalf("RangeSummary = %q, want 最近 3 个小时级历史窗口", view.RangeSummary)
	}
	if view.ScanIntervalLabel != "1 小时" {
		t.Fatalf("ScanIntervalLabel = %q, want 1 小时", view.ScanIntervalLabel)
	}
}

func TestBackfillConfiguredDataFileFormatDefaultsToParquet(t *testing.T) {
	if got := backfillConfiguredDataFileFormat(backfillSensorTableState{}); got != "PARQUET" {
		t.Fatalf("backfillConfiguredDataFileFormat() = %q, want PARQUET", got)
	}
	if !backfillDataFileStrategySupported(backfillSensorTableState{}) {
		t.Fatalf("backfillDataFileStrategySupported() = false, want true")
	}
	if backfillDataFileStrategySupported(backfillSensorTableState{DefaultDataFileFormat: "AVRO"}) {
		t.Fatalf("backfillDataFileStrategySupported(AVRO) = true, want false")
	}
}

func TestFormatBackfillSensorTimeHandlesNilAndZero(t *testing.T) {
	if got := formatBackfillSensorTime(nil); got != "无" {
		t.Fatalf("formatBackfillSensorTime(nil) = %q, want 无", got)
	}

	zero := time.Time{}
	if got := formatBackfillSensorTime(&zero); got != "无" {
		t.Fatalf("formatBackfillSensorTime(zero) = %q, want 无", got)
	}
}

func TestBackfillSensorRuleSemanticsChangedIgnoresDisplayOnlyFields(t *testing.T) {
	base := domain.BackfillSensorRule{
		Catalog:             "lakehouse",
		DatabaseName:        "analytics",
		Table:               "orders",
		TimeField:           "biz_time",
		Granularity:         domain.BackfillSensorGranularityDay,
		Strategy:            domain.BackfillSensorStrategyDataFiles,
		RangeType:           domain.BackfillSensorRangeRecentWindows,
		RecentWindowCount:   3,
		SpecificTimeValues:  []string{"2026-06-01"},
		TriggerType:         domain.BackfillSensorTriggerJob,
		TriggerTargetID:     "job_1",
		Name:                "first",
		ScanIntervalSeconds: 3600,
	}
	changed := base
	changed.Name = "second"
	changed.ScanIntervalSeconds = 7200
	changed.TriggerTargetName = "daily job"

	if backfillSensorRuleSemanticsChanged(base, changed) {
		t.Fatalf("backfillSensorRuleSemanticsChanged() = true, want false for non-semantic fields")
	}
}

func TestBackfillSensorRuleSemanticsChangedDetectsKeyFieldChanges(t *testing.T) {
	base := domain.BackfillSensorRule{
		Catalog:           "lakehouse",
		DatabaseName:      "analytics",
		Table:             "orders",
		TimeField:         "biz_time",
		Granularity:       domain.BackfillSensorGranularityDay,
		Strategy:          domain.BackfillSensorStrategyDataFiles,
		RangeType:         domain.BackfillSensorRangeRecentWindows,
		RecentWindowCount: 3,
		TriggerType:       domain.BackfillSensorTriggerJob,
		TriggerTargetID:   "job_1",
	}

	changeField := base
	changeField.TimeField = "updated_at"
	if !backfillSensorRuleSemanticsChanged(base, changeField) {
		t.Fatalf("backfillSensorRuleSemanticsChanged() = false, want true for time field change")
	}

	changeTarget := base
	changeTarget.TriggerTargetID = "job_2"
	if !backfillSensorRuleSemanticsChanged(base, changeTarget) {
		t.Fatalf("backfillSensorRuleSemanticsChanged() = false, want true for trigger target change")
	}
}

func TestNormalizeBackfillSensorRuleVersion(t *testing.T) {
	if got := normalizeBackfillSensorRuleVersion(0); got != 1 {
		t.Fatalf("normalizeBackfillSensorRuleVersion(0) = %d, want 1", got)
	}
	if got := nextBackfillSensorRuleVersion(1); got != 2 {
		t.Fatalf("nextBackfillSensorRuleVersion(1) = %d, want 2", got)
	}
}
