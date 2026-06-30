package service

import (
	"context"
	"encoding/binary"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

const backfillSensorManifestIOTimeout = 45 * time.Second

const (
	backfillManifestContentData    = 0
	backfillManifestContentDeletes = 1

	backfillManifestDataFileContentUnknown         = -1
	backfillManifestDataFileContentData            = 0
	backfillManifestDataFileContentPositionDeletes = 1
	backfillManifestDataFileContentEqualityDeletes = 2
)

type backfillSensorTableState struct {
	Snapshots               []LakehouseSnapshot
	TimeFieldID             int
	TimeFieldType           string
	DefaultDataFileFormat   string
	PartitionFieldsBySpecID map[int]backfillPartitionField
}

type backfillPartitionField struct {
	SpecID    int
	Name      string
	Transform string
	Ordinal   int
}

type backfillManifestDescriptor struct {
	Path            string
	PartitionSpecID int
	AddedSnapshotID string
	Content         int
	Partitions      []backfillManifestFieldSummary
}

type backfillManifestFieldSummary struct {
	ContainsNull bool
	ContainsNaN  *bool
	LowerBound   []byte
	UpperBound   []byte
}

type backfillManifestDataFile struct {
	Path        string
	Format      string
	FileSize    int64
	Content     int
	EntryStatus int
	LowerBound  []byte
	UpperBound  []byte
}

func (s *BackfillSensorService) loadBackfillSensorTableState(rule domain.BackfillSensorRule) (backfillSensorTableState, error) {
	client, err := newIcebergRESTCatalogClient(s.cfg)
	if err != nil {
		return backfillSensorTableState{}, err
	}
	defer client.ctxCancel()
	if configuredPrefix, err := client.loadConfiguredPrefix(); err == nil && configuredPrefix != "" {
		client.prefix = configuredPrefix
	}

	namespace := splitNamespaceString(rule.DatabaseName)
	var firstErr error
	for _, prefix := range catalogPrefixCandidates(client.prefix) {
		client.prefix = prefix
		_, metadata, err := client.loadTableBodyWithCurrentPrefix(namespace, rule.Table)
		if err == nil {
			return buildBackfillSensorTableState(metadata, rule)
		}
		if isIcebergNotFound(err) {
			continue
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	if firstErr != nil {
		return backfillSensorTableState{}, firstErr
	}
	return backfillSensorTableState{}, icebergRESTError{statusCode: http.StatusNotFound}
}

func buildBackfillSensorTableState(metadata map[string]any, rule domain.BackfillSensorRule) (backfillSensorTableState, error) {
	state := backfillSensorTableState{
		Snapshots:               sortBackfillSnapshots(backfillLineageSnapshots(metadata)),
		TimeFieldType:           "",
		DefaultDataFileFormat:   "",
		PartitionFieldsBySpecID: map[int]backfillPartitionField{},
	}
	if properties, ok := metadata["properties"].(map[string]any); ok {
		state.DefaultDataFileFormat = normalizeBackfillDataFileFormat(stringMapValue(properties, "write.format.default"))
	}

	schema := currentIcebergSchema(metadata)
	if schema == nil {
		return backfillSensorTableState{}, fmt.Errorf("湖仓表 %s.%s 缺少可用 schema", rule.DatabaseName, rule.Table)
	}
	for _, field := range mapSlice(schema["fields"]) {
		if stringMapValue(field, "name") != rule.TimeField {
			continue
		}
		state.TimeFieldID = intValue(field["id"])
		state.TimeFieldType = icebergTypeString(field["type"])
		break
	}
	if state.TimeFieldID == 0 {
		return backfillSensorTableState{}, fmt.Errorf("湖仓表 %s.%s 中不存在时间字段 %s", rule.DatabaseName, rule.Table, rule.TimeField)
	}

	fieldNameByID := icebergFieldNamesByID(metadata)
	for _, spec := range allIcebergPartitionSpecs(metadata) {
		specID := intValue(spec["spec-id"])
		for ordinal, field := range mapSlice(spec["fields"]) {
			if intValue(field["source-id"]) != state.TimeFieldID {
				continue
			}
			transform := normalizeBackfillPartitionTransform(stringMapValue(field, "transform"))
			if !partitionTransformMatchesRule(rule.PartitionTransform, transform) {
				continue
			}
			name := stringMapValue(field, "name")
			if name == "" {
				name = fieldNameByID[state.TimeFieldID]
			}
			if name == "" {
				continue
			}
			state.PartitionFieldsBySpecID[specID] = backfillPartitionField{
				SpecID:    specID,
				Name:      name,
				Transform: transform,
				Ordinal:   ordinal,
			}
			break
		}
	}
	if rule.Strategy == domain.BackfillSensorStrategyPartition && len(state.PartitionFieldsBySpecID) == 0 {
		return backfillSensorTableState{}, fmt.Errorf("partition 策略需要时间字段 %s 在当前 Iceberg spec 中存在对应分区字段", rule.TimeField)
	}
	return state, nil
}

func allIcebergPartitionSpecs(metadata map[string]any) []map[string]any {
	specs := mapSlice(metadata["partition-specs"])
	if len(specs) > 0 {
		return specs
	}
	if legacy := mapSlice(metadata["partition-spec"]); len(legacy) > 0 {
		return []map[string]any{{
			"spec-id": metadata["default-spec-id"],
			"fields":  legacy,
		}}
	}
	return nil
}

func sortBackfillSnapshots(snapshots []LakehouseSnapshot) []LakehouseSnapshot {
	ordered := append([]LakehouseSnapshot(nil), snapshots...)
	sort.SliceStable(ordered, func(i, j int) bool {
		left := ordered[i].Timestamp
		right := ordered[j].Timestamp
		if left == nil || right == nil || left.Equal(*right) {
			return false
		}
		return left.Before(*right)
	})
	return ordered
}

func backfillLineageSnapshots(metadata map[string]any) []LakehouseSnapshot {
	snapshots := icebergSnapshots(metadata)
	if len(snapshots) <= 1 {
		return snapshots
	}
	current := currentIcebergSnapshot(metadata)
	if current == nil {
		return snapshots
	}
	currentID := numberString(current["snapshot-id"])
	if currentID == "" {
		return snapshots
	}
	byID := make(map[string]LakehouseSnapshot, len(snapshots))
	for _, snapshot := range snapshots {
		if snapshot.ID == "" {
			continue
		}
		byID[snapshot.ID] = snapshot
	}
	lineage := make([]LakehouseSnapshot, 0, len(snapshots))
	seen := make(map[string]struct{}, len(snapshots))
	for nextID := currentID; nextID != ""; {
		snapshot, ok := byID[nextID]
		if !ok {
			return snapshots
		}
		if _, duplicated := seen[nextID]; duplicated {
			return snapshots
		}
		seen[nextID] = struct{}{}
		lineage = append(lineage, snapshot)
		nextID = snapshot.ParentID
	}
	if len(lineage) == 0 {
		return snapshots
	}
	for left, right := 0, len(lineage)-1; left < right; left, right = left+1, right-1 {
		lineage[left], lineage[right] = lineage[right], lineage[left]
	}
	return lineage
}

func (s *BackfillSensorService) matchManifestBuckets(rule domain.BackfillSensorRule, state backfillSensorTableState, snapshot LakehouseSnapshot, allowedBuckets []string) ([]string, []string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), backfillSensorManifestIOTimeout)
	defer cancel()

	client, err := newBackfillSensorS3Client(ctx, s.cfg)
	if err != nil {
		return nil, nil, err
	}
	descriptors, err := loadBackfillManifestDescriptors(ctx, client, snapshot.ManifestList)
	if err != nil {
		return nil, nil, err
	}
	descriptors = selectRelevantManifestDescriptors(descriptors, snapshot.ID, rule.Strategy)
	if len(descriptors) == 0 {
		return nil, nil, fmt.Errorf(
			"snapshot %s 未包含可读取的 %s，无法可靠判断受影响时间窗口",
			valueOrDefault(snapshot.ID, "latest"),
			backfillManifestDescriptorLabel(rule.Strategy),
		)
	}

	switch rule.Strategy {
	case domain.BackfillSensorStrategyPartition:
		return s.matchPartitionStrategyBuckets(ctx, client, rule, state, snapshot, descriptors, allowedBuckets)
	case domain.BackfillSensorStrategyDataFiles:
		return s.matchDataFileStrategyBuckets(ctx, client, rule, state, snapshot, descriptors, allowedBuckets)
	default:
		return nil, nil, fmt.Errorf("不支持的感知策略 %s", rule.Strategy)
	}
}

func (s *BackfillSensorService) matchPartitionStrategyBuckets(
	ctx context.Context,
	client *s3.Client,
	rule domain.BackfillSensorRule,
	state backfillSensorTableState,
	snapshot LakehouseSnapshot,
	descriptors []backfillManifestDescriptor,
	allowedBuckets []string,
) ([]string, []string, error) {
	allowed := bucketLookup(allowedBuckets)
	matched := make(map[string]struct{}, len(allowedBuckets))
	notes := []string{"partition 策略基于 manifest 分区值命中时间窗口"}

	for _, descriptor := range descriptors {
		partitionField, ok := state.PartitionFieldsBySpecID[descriptor.PartitionSpecID]
		if !ok {
			return nil, nil, fmt.Errorf(
				"snapshot %s 的 partition spec %d 无法映射时间字段 %s，无法可靠判断受影响时间窗口",
				valueOrDefault(snapshot.ID, "latest"),
				descriptor.PartitionSpecID,
				rule.TimeField,
			)
		}
		if !manifestSummaryMayMatch(rule, state.TimeFieldType, partitionField, descriptor, allowedBuckets) {
			continue
		}
		err := visitBackfillAvroOCFRecords(ctx, client, descriptor.Path, func(entry map[string]any) error {
			bucket, ok, err := manifestEntryPartitionBucket(entry, descriptor, partitionField, state.TimeFieldType, rule.Granularity, snapshot.ID)
			if err != nil {
				return err
			}
			if !ok {
				return nil
			}
			if _, exists := allowed[bucket]; exists {
				matched[bucket] = struct{}{}
			}
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}

	return sortedBucketKeys(matched), notes, nil
}

func (s *BackfillSensorService) matchDataFileStrategyBuckets(
	ctx context.Context,
	client *s3.Client,
	rule domain.BackfillSensorRule,
	state backfillSensorTableState,
	snapshot LakehouseSnapshot,
	descriptors []backfillManifestDescriptor,
	allowedBuckets []string,
) ([]string, []string, error) {
	allowed := bucketLookup(allowedBuckets)
	matched := make(map[string]struct{}, len(allowedBuckets))
	notes := []string{"data_files 策略按 snapshot 新增 data/delete file 精确读取业务时间列"}
	exactScanned := 0
	metricExcluded := 0
	unsupportedFormats := make(map[string]struct{})
	deleteBlockers := make(map[string]struct{})

	for _, descriptor := range descriptors {
		err := visitBackfillAvroOCFRecords(ctx, client, descriptor.Path, func(entry map[string]any) error {
			if len(matched) == len(allowed) {
				return nil
			}

			dataFile, ok, err := manifestEntryDataFile(entry, descriptor, state.TimeFieldID, snapshot.ID)
			if err != nil {
				return err
			}
			if !ok {
				return nil
			}

			if reason, blocked := backfillDeleteFileBlocker(dataFile); blocked {
				deleteBlockers[reason] = struct{}{}
				return nil
			}

			mayMatch, metricChecked, err := manifestDataFileMayMatchAllowedBuckets(dataFile, state.TimeFieldType, rule.Granularity, allowedBuckets)
			if err != nil {
				return err
			}
			if metricChecked && !mayMatch {
				metricExcluded++
				return nil
			}

			switch effectiveBackfillManifestDataFileFormat(dataFile) {
			case "PARQUET":
				bucketValues, err := readBackfillParquetDataFileBuckets(ctx, client, dataFile, rule.TimeField, state.TimeFieldType, rule.Granularity, allowed, matched)
				if err != nil {
					if dataFile.Content == backfillManifestDataFileContentEqualityDeletes && isBackfillParquetMissingFieldError(err) {
						deleteBlockers["EQUALITY_DELETES_MISSING_TIME_FIELD"] = struct{}{}
						return nil
					}
					return err
				}
				exactScanned++
				for _, bucket := range bucketValues {
					matched[bucket] = struct{}{}
				}
			default:
				format := effectiveBackfillManifestDataFileFormat(dataFile)
				if format == "" {
					format = "UNKNOWN"
				}
				if dataFile.Content == backfillManifestDataFileContentEqualityDeletes {
					deleteBlockers["EQUALITY_DELETES_"+format] = struct{}{}
					return nil
				}
				unsupportedFormats[format] = struct{}{}
			}
			return nil
		})
		if err != nil {
			return nil, nil, err
		}
	}
	return finalizeBackfillDataFileStrategy(snapshot.ID, matched, notes, exactScanned, metricExcluded, unsupportedFormats, deleteBlockers)
}

func finalizeBackfillDataFileStrategy(
	snapshotID string,
	matched map[string]struct{},
	notes []string,
	exactScanned int,
	metricExcluded int,
	unsupportedFormats map[string]struct{},
	deleteBlockers map[string]struct{},
) ([]string, []string, error) {
	softRemovedDataFile := false
	hardDeleteBlockers := make(map[string]struct{}, len(deleteBlockers))
	for reason := range deleteBlockers {
		if reason == "REMOVED_DATA_FILE" {
			softRemovedDataFile = true
			continue
		}
		hardDeleteBlockers[reason] = struct{}{}
	}
	if len(hardDeleteBlockers) > 0 {
		reasons := sortedBucketKeys(hardDeleteBlockers)
		return nil, nil, fmt.Errorf(
			"snapshot %s 包含当前无法精确提取业务时间的 delete file（%s），无法可靠判断受影响时间窗口",
			valueOrDefault(snapshotID, "latest"),
			strings.Join(reasons, ", "),
		)
	}
	if len(unsupportedFormats) > 0 {
		formats := sortedBucketKeys(unsupportedFormats)
		return nil, nil, fmt.Errorf(
			"snapshot %s 包含当前不支持精确读取的文件格式 %s，无法可靠判断受影响时间窗口",
			valueOrDefault(snapshotID, "latest"),
			strings.Join(formats, "/"),
		)
	}
	if exactScanned > 0 {
		if softRemovedDataFile {
			notes = appendUniqueStrings(notes, "snapshot 含 removed data file，已按新增 data file 继续判断业务时间窗口")
		}
		return sortedBucketKeys(matched), notes, nil
	}
	if exactScanned == 0 {
		if metricExcluded > 0 {
			return sortedBucketKeys(matched), appendUniqueStrings(notes, "新增 data/delete file metrics 预判均未命中配置时间窗口"), nil
		}
		if softRemovedDataFile {
			return nil, nil, newBackfillSkippedSnapshotError(
				snapshotID,
				"仅检测到 removed data file，疑似 Amoro optimize/compaction 文件重写，已跳过本次时间窗口判断",
			)
		}
		return nil, nil, fmt.Errorf("snapshot %s 未发现可精确读取的新增 data/delete file，无法可靠判断受影响时间窗口", valueOrDefault(snapshotID, "latest"))
	}
	return sortedBucketKeys(matched), notes, nil
}

func manifestSummaryMayMatch(
	rule domain.BackfillSensorRule,
	timeFieldType string,
	partitionField backfillPartitionField,
	descriptor backfillManifestDescriptor,
	allowedBuckets []string,
) bool {
	if partitionField.Ordinal < 0 || partitionField.Ordinal >= len(descriptor.Partitions) {
		return true
	}
	summary := descriptor.Partitions[partitionField.Ordinal]
	if len(summary.LowerBound) == 0 || len(summary.UpperBound) == 0 {
		return true
	}
	lower, err := decodePartitionBound(summary.LowerBound, partitionField.Transform, timeFieldType)
	if err != nil {
		return true
	}
	upper, err := decodePartitionBound(summary.UpperBound, partitionField.Transform, timeFieldType)
	if err != nil {
		return true
	}
	for _, bucket := range allowedBuckets {
		start, end, err := backfillBucketInterval(rule.Granularity, bucket)
		if err != nil {
			continue
		}
		if !end.Before(lower) && start.Before(end) && !start.After(upper) {
			return true
		}
	}
	return false
}

func manifestEntryPartitionBucket(
	entry map[string]any,
	descriptor backfillManifestDescriptor,
	partitionField backfillPartitionField,
	timeFieldType string,
	granularity domain.BackfillSensorGranularity,
	snapshotID string,
) (string, bool, error) {
	if !manifestEntryBelongsToSnapshot(entry, descriptor, snapshotID) {
		return "", false, nil
	}
	dataFile := avroRecord(entry["data_file"])
	if len(dataFile) == 0 {
		return "", false, fmt.Errorf("manifest entry 缺少 data_file")
	}
	partition := avroRecord(dataFile["partition"])
	if len(partition) == 0 {
		return "", false, nil
	}
	rawValue, ok := partition[partitionField.Name]
	if !ok {
		return "", false, nil
	}
	bucket, err := partitionValueToBucket(avroUnwrap(rawValue), partitionField.Transform, timeFieldType, granularity)
	if err != nil {
		return "", false, err
	}
	return bucket, true, nil
}

func manifestEntryDataFileBuckets(
	dataFile backfillManifestDataFile,
	timeFieldType string,
	granularity domain.BackfillSensorGranularity,
	allowedBuckets []string,
) (bool, []string, error) {
	if len(dataFile.LowerBound) == 0 || len(dataFile.UpperBound) == 0 {
		return false, nil, nil
	}
	lower, err := decodeDataFileBound(dataFile.LowerBound, timeFieldType)
	if err != nil {
		return false, nil, err
	}
	upper, err := decodeDataFileBound(dataFile.UpperBound, timeFieldType)
	if err != nil {
		return false, nil, err
	}
	matched := make([]string, 0, len(allowedBuckets))
	for _, bucket := range allowedBuckets {
		start, end, err := backfillBucketInterval(granularity, bucket)
		if err != nil {
			return false, nil, err
		}
		if timeRangeOverlaps(start, end, lower, upper) {
			matched = append(matched, bucket)
		}
	}
	return true, matched, nil
}

func manifestEntryDataFile(
	entry map[string]any,
	descriptor backfillManifestDescriptor,
	timeFieldID int,
	snapshotID string,
) (backfillManifestDataFile, bool, error) {
	if !manifestEntryBelongsToSnapshot(entry, descriptor, snapshotID) {
		return backfillManifestDataFile{}, false, nil
	}
	dataFile := avroRecord(entry["data_file"])
	if len(dataFile) == 0 {
		return backfillManifestDataFile{}, false, fmt.Errorf("manifest entry 缺少 data_file")
	}
	result := backfillManifestDataFile{
		Path:        stringMapValue(dataFile, "file_path"),
		Format:      stringMapValue(dataFile, "file_format"),
		FileSize:    int64Value(dataFile["file_size_in_bytes"]),
		Content:     backfillManifestDataFileContentData,
		EntryStatus: manifestEntryStatus(entry),
	}
	if content, ok := optionalIntValue(dataFile["content"]); ok {
		result.Content = content
	} else if descriptor.Content == backfillManifestContentDeletes {
		result.Content = backfillManifestDataFileContentUnknown
	}
	var ok bool
	var err error
	result.LowerBound, ok, err = avroMetricBytes(dataFile["lower_bounds"], timeFieldID)
	if err != nil {
		return backfillManifestDataFile{}, false, err
	}
	if !ok {
		result.LowerBound = nil
	}
	result.UpperBound, ok, err = avroMetricBytes(dataFile["upper_bounds"], timeFieldID)
	if err != nil {
		return backfillManifestDataFile{}, false, err
	}
	if !ok {
		result.UpperBound = nil
	}
	return result, true, nil
}

func manifestDataFileMayMatchAllowedBuckets(
	dataFile backfillManifestDataFile,
	timeFieldType string,
	granularity domain.BackfillSensorGranularity,
	allowedBuckets []string,
) (bool, bool, error) {
	matchable, buckets, err := manifestEntryDataFileBuckets(dataFile, timeFieldType, granularity, allowedBuckets)
	if err != nil {
		return false, false, err
	}
	if !matchable {
		return true, false, nil
	}
	return len(buckets) > 0, true, nil
}

func manifestDataFileMetricBuckets(
	dataFile backfillManifestDataFile,
	timeFieldType string,
	granularity domain.BackfillSensorGranularity,
	allowedBuckets []string,
) ([]string, bool, error) {
	matchable, buckets, err := manifestEntryDataFileBuckets(dataFile, timeFieldType, granularity, allowedBuckets)
	if err != nil {
		return nil, false, err
	}
	if !matchable {
		return nil, false, nil
	}
	return buckets, true, nil
}

func manifestEntryBelongsToSnapshot(entry map[string]any, descriptor backfillManifestDescriptor, snapshotID string) bool {
	entrySnapshotID := numberString(avroUnwrap(entry["snapshot_id"]))
	switch {
	case entrySnapshotID == snapshotID:
		return true
	case entrySnapshotID == "" && descriptor.AddedSnapshotID == snapshotID && manifestEntryStatus(entry) == 1:
		return true
	default:
		return false
	}
}

func manifestEntryStatus(entry map[string]any) int {
	return intValue(avroUnwrap(entry["status"]))
}

func timeRangeOverlaps(start, end, lower, upper time.Time) bool {
	if end.Before(start) || upper.Before(lower) {
		return false
	}
	return !start.After(upper) && end.After(lower)
}

func normalizeBackfillDataFileFormat(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func effectiveBackfillManifestDataFileFormat(dataFile backfillManifestDataFile) string {
	format := normalizeBackfillDataFileFormat(dataFile.Format)
	if format != "" {
		return format
	}
	path := strings.ToLower(strings.TrimSpace(dataFile.Path))
	switch {
	case strings.HasSuffix(path, ".parquet"):
		return "PARQUET"
	case strings.HasSuffix(path, ".orc"):
		return "ORC"
	case strings.HasSuffix(path, ".avro"):
		return "AVRO"
	default:
		return ""
	}
}

func bucketLookup(values []string) map[string]struct{} {
	result := make(map[string]struct{}, len(values))
	for _, value := range values {
		result[value] = struct{}{}
	}
	return result
}

func sortedBucketKeys(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func loadBackfillManifestDescriptors(ctx context.Context, client *s3.Client, manifestListURI string) ([]backfillManifestDescriptor, error) {
	result := make([]backfillManifestDescriptor, 0, 8)
	err := visitBackfillAvroOCFRecords(ctx, client, manifestListURI, func(record map[string]any) error {
		partitions := make([]backfillManifestFieldSummary, 0)
		for _, rawSummary := range avroSlice(record["partitions"]) {
			summaryRecord := avroRecord(rawSummary)
			if len(summaryRecord) == 0 {
				continue
			}
			partitions = append(partitions, backfillManifestFieldSummary{
				ContainsNull: boolValue(avroUnwrap(summaryRecord["contains_null"])),
				ContainsNaN:  optionalBool(avroUnwrap(summaryRecord["contains_nan"])),
				LowerBound:   copyBytes(avroUnwrap(summaryRecord["lower_bound"])),
				UpperBound:   copyBytes(avroUnwrap(summaryRecord["upper_bound"])),
			})
		}
		result = append(result, backfillManifestDescriptor{
			Path:            stringMapValue(record, "manifest_path"),
			PartitionSpecID: intValue(avroUnwrap(record["partition_spec_id"])),
			AddedSnapshotID: numberString(avroUnwrap(record["added_snapshot_id"])),
			Content:         intValue(avroUnwrap(record["content"])),
			Partitions:      partitions,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func selectRelevantManifestDescriptors(
	descriptors []backfillManifestDescriptor,
	snapshotID string,
	strategy domain.BackfillSensorStrategy,
) []backfillManifestDescriptor {
	eligible := make([]backfillManifestDescriptor, 0, len(descriptors))
	currentSnapshot := make([]backfillManifestDescriptor, 0, len(descriptors))
	unknownSnapshot := make([]backfillManifestDescriptor, 0, len(descriptors))
	for _, descriptor := range descriptors {
		if !backfillManifestDescriptorAllowed(strategy, descriptor.Content) || strings.TrimSpace(descriptor.Path) == "" {
			continue
		}
		eligible = append(eligible, descriptor)
		if descriptor.AddedSnapshotID == snapshotID {
			currentSnapshot = append(currentSnapshot, descriptor)
			continue
		}
		if strings.TrimSpace(descriptor.AddedSnapshotID) == "" {
			unknownSnapshot = append(unknownSnapshot, descriptor)
		}
	}
	if len(currentSnapshot) > 0 {
		return currentSnapshot
	}
	if len(unknownSnapshot) == len(eligible) {
		return eligible
	}
	return unknownSnapshot
}

func backfillManifestDescriptorAllowed(strategy domain.BackfillSensorStrategy, content int) bool {
	switch strategy {
	case domain.BackfillSensorStrategyDataFiles:
		return content == backfillManifestContentData || content == backfillManifestContentDeletes
	default:
		return content == backfillManifestContentData
	}
}

func backfillManifestDescriptorLabel(strategy domain.BackfillSensorStrategy) string {
	if strategy == domain.BackfillSensorStrategyDataFiles {
		return "data/delete manifest"
	}
	return "data manifest"
}

func backfillDeleteFileBlocker(dataFile backfillManifestDataFile) (string, bool) {
	if dataFile.EntryStatus == 2 && dataFile.Content == backfillManifestDataFileContentData {
		return "REMOVED_DATA_FILE", true
	}
	switch dataFile.Content {
	case backfillManifestDataFileContentData:
		return "", false
	case backfillManifestDataFileContentEqualityDeletes:
		return "", false
	case backfillManifestDataFileContentPositionDeletes:
		return "POSITION_DELETES", true
	case backfillManifestDataFileContentUnknown:
		return "UNKNOWN_DELETE_CONTENT", true
	default:
		return fmt.Sprintf("DELETE_CONTENT_%d", dataFile.Content), true
	}
}

func newBackfillSensorS3Client(ctx context.Context, cfg config.Config) (*s3.Client, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(
		ctx,
		awsconfig.WithRegion("us-east-1"),
		awsconfig.WithCredentialsProvider(credentials.NewStaticCredentialsProvider(cfg.S3AccessKey, cfg.S3SecretKey, "")),
	)
	if err != nil {
		return nil, fmt.Errorf("初始化 S3 客户端失败: %w", err)
	}
	return s3.NewFromConfig(awsCfg, func(options *s3.Options) {
		if strings.TrimSpace(cfg.S3Endpoint) != "" {
			options.BaseEndpoint = aws.String(cfg.S3Endpoint)
		}
		options.UsePathStyle = strings.EqualFold(strings.TrimSpace(cfg.S3PathStyleAccess), "true")
	}), nil
}

func parseBackfillManifestURI(uri string) (s3ObjectLocation, error) {
	normalized := strings.TrimSpace(uri)
	switch {
	case strings.HasPrefix(normalized, "s3a://"):
		normalized = "s3://" + strings.TrimPrefix(normalized, "s3a://")
	case strings.HasPrefix(normalized, "s3n://"):
		normalized = "s3://" + strings.TrimPrefix(normalized, "s3n://")
	}
	return parseS3URI(normalized)
}

func partitionTransformMatchesRule(ruleTransform string, transform string) bool {
	ruleTransform = normalizeBackfillPartitionTransform(ruleTransform)
	transform = normalizeBackfillPartitionTransform(transform)
	if ruleTransform == "" {
		return transform == "" || transform == "identity"
	}
	return ruleTransform == transform
}

func normalizeBackfillPartitionTransform(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "identity":
		return ""
	case "date":
		return "day"
	default:
		return strings.ToLower(strings.TrimSpace(value))
	}
}

func partitionValueToBucket(value any, transform string, timeFieldType string, granularity domain.BackfillSensorGranularity) (string, error) {
	transform = normalizeBackfillPartitionTransform(transform)
	var bucketTime time.Time
	switch transform {
	case "month":
		months := intValue(value)
		bucketTime = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, months, 0)
	case "day":
		days := intValue(value)
		bucketTime = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, days)
	case "hour":
		hours := intValue(value)
		bucketTime = time.Unix(0, 0).UTC().Add(time.Duration(hours) * time.Hour)
	case "":
		decoded, err := decodeIdentityTimeValue(value, timeFieldType)
		if err != nil {
			return "", err
		}
		bucketTime = decoded
	default:
		return "", fmt.Errorf("暂不支持分区 transform %s", transform)
	}
	return formatBackfillBucket(granularity, truncateBackfillTime(granularity, bucketTime)), nil
}

func decodeIdentityTimeValue(value any, timeFieldType string) (time.Time, error) {
	switch {
	case icebergTypeIsDate(timeFieldType):
		return time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, intValue(value)), nil
	case icebergTypeIsTimestampNS(timeFieldType):
		return time.Unix(0, int64Value(value)).UTC(), nil
	case icebergTypeIsTimestamp(timeFieldType):
		return time.UnixMicro(int64Value(value)).UTC(), nil
	default:
		return time.Time{}, fmt.Errorf("字段类型 %s 不支持 identity 时间分区", timeFieldType)
	}
}

func decodePartitionBound(raw []byte, transform string, timeFieldType string) (time.Time, error) {
	transform = normalizeBackfillPartitionTransform(transform)
	switch transform {
	case "month":
		value, err := decodeLittleEndianInt(raw)
		if err != nil {
			return time.Time{}, err
		}
		return time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, value, 0), nil
	case "day":
		value, err := decodeLittleEndianInt(raw)
		if err != nil {
			return time.Time{}, err
		}
		return time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, value), nil
	case "hour":
		value, err := decodeLittleEndianInt(raw)
		if err != nil {
			return time.Time{}, err
		}
		return time.Unix(0, 0).UTC().Add(time.Duration(value) * time.Hour), nil
	case "":
		return decodeDataFileBound(raw, timeFieldType)
	default:
		return time.Time{}, fmt.Errorf("暂不支持分区 bound transform %s", transform)
	}
}

func decodeDataFileBound(raw []byte, timeFieldType string) (time.Time, error) {
	switch {
	case icebergTypeIsDate(timeFieldType):
		value, err := decodeLittleEndianInt(raw)
		if err != nil {
			return time.Time{}, err
		}
		return time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, value), nil
	case icebergTypeIsTimestampNS(timeFieldType):
		value, err := decodeLittleEndianLong(raw)
		if err != nil {
			return time.Time{}, err
		}
		return time.Unix(0, value).UTC(), nil
	case icebergTypeIsTimestamp(timeFieldType):
		value, err := decodeLittleEndianLong(raw)
		if err != nil {
			return time.Time{}, err
		}
		return time.UnixMicro(value).UTC(), nil
	default:
		return time.Time{}, fmt.Errorf("字段类型 %s 暂不支持读取 data_file bounds", timeFieldType)
	}
}

func decodeLittleEndianInt(raw []byte) (int, error) {
	if len(raw) != 4 {
		return 0, fmt.Errorf("期望 4 字节 int，实际 %d", len(raw))
	}
	return int(int32(binary.LittleEndian.Uint32(raw))), nil
}

func decodeLittleEndianLong(raw []byte) (int64, error) {
	if len(raw) != 8 {
		return 0, fmt.Errorf("期望 8 字节 long，实际 %d", len(raw))
	}
	return int64(binary.LittleEndian.Uint64(raw)), nil
}

func avroMetricBytes(raw any, fieldID int) ([]byte, bool, error) {
	mapping := avroRecord(raw)
	if len(mapping) == 0 {
		return nil, false, nil
	}
	value, ok := mapping[strconv.Itoa(fieldID)]
	if !ok {
		return nil, false, nil
	}
	bytesValue := copyBytes(avroUnwrap(value))
	if len(bytesValue) == 0 {
		return nil, false, nil
	}
	return bytesValue, true, nil
}

func avroRecord(value any) map[string]any {
	value = avroUnwrap(value)
	record, _ := value.(map[string]any)
	return record
}

func avroSlice(value any) []any {
	value = avroUnwrap(value)
	switch typed := value.(type) {
	case []any:
		return typed
	default:
		return nil
	}
}

func avroUnwrap(value any) any {
	record, ok := value.(map[string]any)
	if !ok || len(record) != 1 {
		return value
	}
	for key, nested := range record {
		switch key {
		case "null", "boolean", "int", "long", "float", "double", "bytes", "string", "array", "map":
			return avroUnwrap(nested)
		default:
			return value
		}
	}
	return value
}

func copyBytes(value any) []byte {
	switch typed := value.(type) {
	case []byte:
		return append([]byte(nil), typed...)
	case string:
		return []byte(typed)
	default:
		return nil
	}
}

func optionalBool(value any) *bool {
	switch typed := value.(type) {
	case bool:
		return &typed
	default:
		return nil
	}
}

func optionalIntValue(value any) (int, bool) {
	value = avroUnwrap(value)
	switch typed := value.(type) {
	case int:
		return typed, true
	case int32:
		return int(typed), true
	case int64:
		return int(typed), true
	case float64:
		return int(typed), true
	default:
		return 0, false
	}
}

func int64Value(value any) int64 {
	value = avroUnwrap(value)
	switch typed := value.(type) {
	case int:
		return int64(typed)
	case int32:
		return int64(typed)
	case int64:
		return typed
	case float64:
		return int64(typed)
	default:
		return 0
	}
}

func icebergTypeIsDate(value string) bool {
	normalized := strings.ToUpper(strings.TrimSpace(value))
	return normalized == "DATE" || strings.Contains(normalized, " DATE")
}

func icebergTypeIsTimestamp(value string) bool {
	normalized := strings.ToUpper(strings.TrimSpace(value))
	return (strings.Contains(normalized, "TIMESTAMP") || strings.Contains(normalized, "DATETIME")) &&
		!strings.Contains(normalized, "TIMESTAMP_NS")
}

func icebergTypeIsTimestampNS(value string) bool {
	normalized := strings.ToUpper(strings.TrimSpace(value))
	return strings.Contains(normalized, "TIMESTAMP_NS")
}
