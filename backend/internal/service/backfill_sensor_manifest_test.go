package service

import (
	"bytes"
	"context"
	"encoding/binary"
	"slices"
	"testing"
	"time"

	"github.com/parquet-go/parquet-go"

	"lakehouse-platform/backend/internal/domain"
)

func TestSelectBackfillSnapshotReturnsFullUnseenRange(t *testing.T) {
	snapshots := []LakehouseSnapshot{
		{ID: "1001"},
		{ID: "1002"},
		{ID: "1003"},
	}

	selection, ok := selectBackfillSnapshot(snapshots, "1001")
	if !ok {
		t.Fatalf("selectBackfillSnapshot() = not found, want selection")
	}
	if selection.Snapshot.ID != "1003" {
		t.Fatalf("selection.Snapshot.ID = %q, want 1003", selection.Snapshot.ID)
	}
	if selection.UnseenCount != 2 {
		t.Fatalf("selection.UnseenCount = %d, want 2", selection.UnseenCount)
	}
	if got := backfillSnapshotIDs(selection.Snapshots); !slices.Equal(got, []string{"1002", "1003"}) {
		t.Fatalf("selection.Snapshots = %#v, want [1002 1003]", got)
	}
}

func TestReadBackfillParquetTimeBucketsUsesProjectedTimestampColumn(t *testing.T) {
	type row struct {
		ID      int64     `parquet:"id"`
		BizTime time.Time `parquet:"biz_time,timestamp(microsecond)"`
		Payload string    `parquet:"payload"`
	}

	first := time.Date(2026, 6, 1, 9, 30, 0, 0, time.Local)
	second := time.Date(2026, 6, 2, 11, 45, 0, 0, time.Local)
	other := time.Date(2026, 6, 4, 8, 0, 0, 0, time.Local)
	data := mustWriteBackfillParquet(t, []row{
		{ID: 1, BizTime: first, Payload: "a"},
		{ID: 2, BizTime: second, Payload: "b"},
		{ID: 3, BizTime: other, Payload: "c"},
	})

	allowedBuckets := []string{
		formatBackfillBucket(domain.BackfillSensorGranularityDay, first),
		formatBackfillBucket(domain.BackfillSensorGranularityDay, second),
	}
	got, err := readBackfillParquetTimeBuckets(
		bytes.NewReader(data),
		int64(len(data)),
		"biz_time",
		"timestamp",
		domain.BackfillSensorGranularityDay,
		bucketLookup(allowedBuckets),
		map[string]struct{}{},
	)
	if err != nil {
		t.Fatalf("readBackfillParquetTimeBuckets() error = %v", err)
	}
	if !slices.Equal(got, allowedBuckets) {
		t.Fatalf("readBackfillParquetTimeBuckets() = %#v, want %#v", got, allowedBuckets)
	}
}

func TestReadBackfillParquetTimeBucketsSupportsDatetimeTypeAlias(t *testing.T) {
	type row struct {
		ID      int64     `parquet:"id"`
		BizTime time.Time `parquet:"biz_time,timestamp(microsecond)"`
	}

	first := time.Date(2026, 6, 1, 9, 30, 0, 0, time.Local)
	second := time.Date(2026, 6, 2, 11, 45, 0, 0, time.Local)
	data := mustWriteBackfillParquet(t, []row{
		{ID: 1, BizTime: first},
		{ID: 2, BizTime: second},
	})

	allowedBuckets := []string{
		formatBackfillBucket(domain.BackfillSensorGranularityDay, first),
		formatBackfillBucket(domain.BackfillSensorGranularityDay, second),
	}
	got, err := readBackfillParquetTimeBuckets(
		bytes.NewReader(data),
		int64(len(data)),
		"biz_time",
		"DATETIME",
		domain.BackfillSensorGranularityDay,
		bucketLookup(allowedBuckets),
		map[string]struct{}{},
	)
	if err != nil {
		t.Fatalf("readBackfillParquetTimeBuckets() error = %v", err)
	}
	if !slices.Equal(got, allowedBuckets) {
		t.Fatalf("readBackfillParquetTimeBuckets() = %#v, want %#v", got, allowedBuckets)
	}
}

func TestReadBackfillParquetTimeBucketsSupportsDateColumn(t *testing.T) {
	type row struct {
		ID      int64 `parquet:"id"`
		BizDate int32 `parquet:"biz_date,date"`
	}

	first := time.Date(2026, 7, 1, 12, 0, 0, 0, time.Local)
	second := time.Date(2026, 7, 3, 12, 0, 0, 0, time.Local)
	data := mustWriteBackfillParquet(t, []row{
		{ID: 1, BizDate: int32(first.UTC().Sub(time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)).Hours() / 24)},
		{ID: 2, BizDate: int32(second.UTC().Sub(time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)).Hours() / 24)},
	})

	allowedBuckets := []string{
		formatBackfillBucket(domain.BackfillSensorGranularityDay, first),
		formatBackfillBucket(domain.BackfillSensorGranularityDay, second),
	}
	got, err := readBackfillParquetTimeBuckets(
		bytes.NewReader(data),
		int64(len(data)),
		"biz_date",
		"date",
		domain.BackfillSensorGranularityDay,
		bucketLookup(allowedBuckets),
		map[string]struct{}{},
	)
	if err != nil {
		t.Fatalf("readBackfillParquetTimeBuckets() error = %v", err)
	}
	if !slices.Equal(got, allowedBuckets) {
		t.Fatalf("readBackfillParquetTimeBuckets() = %#v, want %#v", got, allowedBuckets)
	}
}

func TestReadBackfillParquetTimeBucketsReturnsMissingFieldError(t *testing.T) {
	type row struct {
		ID int64 `parquet:"id"`
	}

	data := mustWriteBackfillParquet(t, []row{{ID: 1}})

	_, err := readBackfillParquetTimeBuckets(
		bytes.NewReader(data),
		int64(len(data)),
		"biz_time",
		"timestamp",
		domain.BackfillSensorGranularityDay,
		map[string]struct{}{},
		map[string]struct{}{},
	)
	if err == nil {
		t.Fatalf("readBackfillParquetTimeBuckets() error = nil, want missing-field error")
	}
	if !isBackfillParquetMissingFieldError(err) {
		t.Fatalf("readBackfillParquetTimeBuckets() error = %v, want missing-field error", err)
	}
}

func TestManifestEntryDataFileBucketsUsesMetricOverlap(t *testing.T) {
	start := time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)
	end := time.Date(2026, 8, 2, 1, 0, 0, 0, time.UTC)
	allowedBuckets := []string{
		formatBackfillBucket(domain.BackfillSensorGranularityDay, start),
		formatBackfillBucket(domain.BackfillSensorGranularityDay, end),
		formatBackfillBucket(domain.BackfillSensorGranularityDay, end.AddDate(0, 0, 2)),
	}

	matchable, got, err := manifestEntryDataFileBuckets(backfillManifestDataFile{
		LowerBound: encodeBackfillMicros(start),
		UpperBound: encodeBackfillMicros(end),
	}, "timestamp", domain.BackfillSensorGranularityDay, allowedBuckets)
	if err != nil {
		t.Fatalf("manifestEntryDataFileBuckets() error = %v", err)
	}
	if !matchable {
		t.Fatalf("manifestEntryDataFileBuckets() = not matchable, want matchable")
	}
	want := allowedBuckets[:2]
	if !slices.Equal(got, want) {
		t.Fatalf("manifestEntryDataFileBuckets() = %#v, want %#v", got, want)
	}
}

func TestFinalizeBackfillDataFileStrategyTreatsMetricExclusionsAsReliableMiss(t *testing.T) {
	matched, notes, err := finalizeBackfillDataFileStrategy(
		"1001",
		map[string]struct{}{},
		[]string{"data_files 策略按 snapshot 新增 data/delete file 精确读取业务时间列"},
		0,
		3,
		map[string]struct{}{},
		map[string]struct{}{},
	)
	if err != nil {
		t.Fatalf("finalizeBackfillDataFileStrategy() error = %v", err)
	}
	if len(matched) != 0 {
		t.Fatalf("matched = %#v, want empty", matched)
	}
	if !slices.Contains(notes, "新增 data/delete file metrics 预判均未命中配置时间窗口") {
		t.Fatalf("notes = %#v, want reliable-miss note", notes)
	}
}

func TestFinalizeBackfillDataFileStrategyIgnoresRemovedDataFileWhenExactScanSucceeded(t *testing.T) {
	matched, notes, err := finalizeBackfillDataFileStrategy(
		"1002",
		map[string]struct{}{"2026-06-29": {}},
		[]string{"data_files 策略按 snapshot 新增 data/delete file 精确读取业务时间列"},
		1,
		0,
		map[string]struct{}{},
		map[string]struct{}{"REMOVED_DATA_FILE": {}},
	)
	if err != nil {
		t.Fatalf("finalizeBackfillDataFileStrategy() error = %v", err)
	}
	if !slices.Equal(matched, []string{"2026-06-29"}) {
		t.Fatalf("matched = %#v, want single matched bucket", matched)
	}
	if !slices.Contains(notes, "snapshot 含 removed data file，已按新增 data file 继续判断业务时间窗口") {
		t.Fatalf("notes = %#v, want removed-data-file continue note", notes)
	}
}

func TestFinalizeBackfillDataFileStrategySkipsRemovedDataFileOnlySnapshot(t *testing.T) {
	_, _, err := finalizeBackfillDataFileStrategy(
		"1002",
		map[string]struct{}{},
		nil,
		0,
		0,
		map[string]struct{}{},
		map[string]struct{}{"REMOVED_DATA_FILE": {}},
	)
	if err == nil {
		t.Fatalf("finalizeBackfillDataFileStrategy() error = nil, want skipped snapshot signal")
	}
	skipped, ok := err.(*backfillSkippedSnapshotError)
	if !ok {
		t.Fatalf("error = %T, want *backfillSkippedSnapshotError", err)
	}
	if skipped.SnapshotID != "1002" {
		t.Fatalf("skipped.SnapshotID = %q, want 1002", skipped.SnapshotID)
	}
	if skipped.Reason != "仅检测到 removed data file，疑似 Amoro optimize/compaction 文件重写，已跳过本次时间窗口判断" {
		t.Fatalf("skipped.Reason = %q", skipped.Reason)
	}
}

func TestFinalizeBackfillDataFileStrategyRejectsUnsupportedFormats(t *testing.T) {
	_, _, err := finalizeBackfillDataFileStrategy(
		"1002",
		map[string]struct{}{},
		nil,
		1,
		0,
		map[string]struct{}{"AVRO": {}},
		map[string]struct{}{},
	)
	if err == nil {
		t.Fatalf("finalizeBackfillDataFileStrategy() error = nil, want unsupported format")
	}
	if got := err.Error(); got != "snapshot 1002 包含当前不支持精确读取的文件格式 AVRO，无法可靠判断受影响时间窗口" {
		t.Fatalf("error = %q", got)
	}
}

func TestSelectRelevantManifestDescriptorsIncludesDeleteManifestsForDataFileStrategy(t *testing.T) {
	descriptors := []backfillManifestDescriptor{
		{Path: "s3://bucket/old-data.avro", Content: backfillManifestContentData, AddedSnapshotID: "0999"},
		{Path: "s3://bucket/current-data.avro", Content: backfillManifestContentData, AddedSnapshotID: "1001"},
		{Path: "s3://bucket/current-delete.avro", Content: backfillManifestContentDeletes, AddedSnapshotID: "1001"},
		{Path: "s3://bucket/blank.avro", Content: 7, AddedSnapshotID: "1001"},
	}

	got := selectRelevantManifestDescriptors(descriptors, "1001", domain.BackfillSensorStrategyDataFiles)
	if len(got) != 2 {
		t.Fatalf("len(selectRelevantManifestDescriptors()) = %d, want 2", len(got))
	}
	if got[0].Path != "s3://bucket/current-data.avro" || got[1].Path != "s3://bucket/current-delete.avro" {
		t.Fatalf("selectRelevantManifestDescriptors() = %#v", got)
	}

	partitionOnly := selectRelevantManifestDescriptors(descriptors, "1001", domain.BackfillSensorStrategyPartition)
	if len(partitionOnly) != 1 || partitionOnly[0].Path != "s3://bucket/current-data.avro" {
		t.Fatalf("partition selectRelevantManifestDescriptors() = %#v", partitionOnly)
	}
}

func TestSelectRelevantManifestDescriptorsOnlyFallsBackForUnknownSnapshotIDs(t *testing.T) {
	descriptors := []backfillManifestDescriptor{
		{Path: "s3://bucket/unknown-data.avro", Content: backfillManifestContentData, AddedSnapshotID: ""},
		{Path: "s3://bucket/older-data.avro", Content: backfillManifestContentData, AddedSnapshotID: "0999"},
	}

	got := selectRelevantManifestDescriptors(descriptors, "1001", domain.BackfillSensorStrategyPartition)
	if len(got) != 1 || got[0].Path != "s3://bucket/unknown-data.avro" {
		t.Fatalf("selectRelevantManifestDescriptors() = %#v, want only unknown snapshot descriptors", got)
	}
}

func TestMatchPartitionStrategyBucketsRejectsUnknownPartitionSpec(t *testing.T) {
	service := &BackfillSensorService{}
	_, _, err := service.matchPartitionStrategyBuckets(
		context.Background(),
		nil,
		domain.BackfillSensorRule{
			TimeField:   "biz_time",
			Granularity: domain.BackfillSensorGranularityDay,
		},
		backfillSensorTableState{
			TimeFieldType:           "timestamp",
			PartitionFieldsBySpecID: map[int]backfillPartitionField{},
		},
		LakehouseSnapshot{ID: "1001"},
		[]backfillManifestDescriptor{{
			Path:            "s3://bucket/current-data.avro",
			PartitionSpecID: 99,
			AddedSnapshotID: "1001",
			Content:         backfillManifestContentData,
		}},
		[]string{"2026-06-29"},
	)
	if err == nil {
		t.Fatalf("matchPartitionStrategyBuckets() error = nil, want fail-closed spec mapping error")
	}
	if got := err.Error(); got != "snapshot 1001 的 partition spec 99 无法映射时间字段 biz_time，无法可靠判断受影响时间窗口" {
		t.Fatalf("error = %q", got)
	}
}

func TestManifestEntryDataFileMarksDeleteManifestContentUnknownWhenMissing(t *testing.T) {
	dataFile, ok, err := manifestEntryDataFile(
		map[string]any{
			"status":      1,
			"snapshot_id": "1001",
			"data_file": map[string]any{
				"file_path":          "s3://bucket/delete.parquet",
				"file_format":        "PARQUET",
				"file_size_in_bytes": int64(128),
			},
		},
		backfillManifestDescriptor{
			Content:         backfillManifestContentDeletes,
			AddedSnapshotID: "1001",
		},
		23,
		"1001",
	)
	if err != nil {
		t.Fatalf("manifestEntryDataFile() error = %v", err)
	}
	if !ok {
		t.Fatalf("manifestEntryDataFile() = not ok, want ok")
	}
	if dataFile.Content != backfillManifestDataFileContentUnknown {
		t.Fatalf("dataFile.Content = %d, want %d", dataFile.Content, backfillManifestDataFileContentUnknown)
	}
}

func TestManifestEntryPartitionBucketIncludesDeletedEntries(t *testing.T) {
	bucket, ok, err := manifestEntryPartitionBucket(
		map[string]any{
			"status":      2,
			"snapshot_id": "1001",
			"data_file": map[string]any{
				"partition": map[string]any{
					"dt": int32(20634),
				},
			},
		},
		backfillManifestDescriptor{
			AddedSnapshotID: "1001",
		},
		backfillPartitionField{
			Name:      "dt",
			Transform: "day",
			Ordinal:   0,
		},
		"timestamp",
		domain.BackfillSensorGranularityDay,
		"1001",
	)
	if err != nil {
		t.Fatalf("manifestEntryPartitionBucket() error = %v", err)
	}
	if !ok {
		t.Fatalf("manifestEntryPartitionBucket() ok = false, want true")
	}
	if bucket != "2026-06-30" {
		t.Fatalf("manifestEntryPartitionBucket() bucket = %q, want 2026-06-30", bucket)
	}
}

func TestManifestEntryDataFileKeepsRemovedDataFilesForFailClosedCheck(t *testing.T) {
	dataFile, ok, err := manifestEntryDataFile(
		map[string]any{
			"status":      2,
			"snapshot_id": "1001",
			"data_file": map[string]any{
				"file_path":          "s3://bucket/data.parquet",
				"file_format":        "PARQUET",
				"file_size_in_bytes": int64(128),
			},
		},
		backfillManifestDescriptor{
			Content:         backfillManifestContentData,
			AddedSnapshotID: "1001",
		},
		23,
		"1001",
	)
	if err != nil {
		t.Fatalf("manifestEntryDataFile() error = %v", err)
	}
	if !ok {
		t.Fatalf("manifestEntryDataFile() = not ok, want ok")
	}
	if dataFile.EntryStatus != 2 {
		t.Fatalf("dataFile.EntryStatus = %d, want 2", dataFile.EntryStatus)
	}
	if reason, blocked := backfillDeleteFileBlocker(dataFile); !blocked || reason != "REMOVED_DATA_FILE" {
		t.Fatalf("backfillDeleteFileBlocker() = (%q, %v), want (REMOVED_DATA_FILE, true)", reason, blocked)
	}
}

func TestFinalizeBackfillDataFileStrategyRejectsInexactDeleteFiles(t *testing.T) {
	_, _, err := finalizeBackfillDataFileStrategy(
		"1003",
		map[string]struct{}{},
		nil,
		0,
		0,
		map[string]struct{}{},
		map[string]struct{}{"POSITION_DELETES": {}},
	)
	if err == nil {
		t.Fatalf("finalizeBackfillDataFileStrategy() error = nil, want fail-closed delete-file error")
	}
	if got := err.Error(); got != "snapshot 1003 包含当前无法精确提取业务时间的 delete file（POSITION_DELETES），无法可靠判断受影响时间窗口" {
		t.Fatalf("error = %q", got)
	}
}

func mustWriteBackfillParquet[T any](t *testing.T, rows []T) []byte {
	t.Helper()

	var buffer bytes.Buffer
	if err := parquet.Write(&buffer, rows); err != nil {
		t.Fatalf("parquet.Write() error = %v", err)
	}
	return buffer.Bytes()
}

func backfillSnapshotIDs(snapshots []LakehouseSnapshot) []string {
	result := make([]string, 0, len(snapshots))
	for _, snapshot := range snapshots {
		result = append(result, snapshot.ID)
	}
	return result
}

func encodeBackfillMicros(value time.Time) []byte {
	buffer := make([]byte, 8)
	binary.LittleEndian.PutUint64(buffer, uint64(value.UTC().UnixMicro()))
	return buffer
}
