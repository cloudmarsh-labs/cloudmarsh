package service

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func normalizeBackfillSensorInput(input BackfillSensorUpsertInput) BackfillSensorUpsertInput {
	input.Name = strings.TrimSpace(input.Name)
	input.TableID = strings.TrimSpace(input.TableID)
	input.TimeField = strings.TrimSpace(input.TimeField)
	input.TimeRangeStart = strings.TrimSpace(input.TimeRangeStart)
	input.TimeRangeEnd = strings.TrimSpace(input.TimeRangeEnd)
	input.TriggerTargetID = strings.TrimSpace(input.TriggerTargetID)
	switch input.RangeType {
	case "recent_partitions":
		input.RangeType = domain.BackfillSensorRangeRecentWindows
	case "partition_values":
		input.RangeType = domain.BackfillSensorRangeSpecificTimes
	case "partition_range":
		input.RangeType = domain.BackfillSensorRangeTimeRange
	}
	if input.RecentWindowCount <= 0 {
		input.RecentWindowCount = 3
	}
	input.ScanIntervalValue, input.ScanIntervalUnit, input.ScanIntervalSeconds = normalizeBackfillSensorIntervalInput(
		input.ScanIntervalValue,
		input.ScanIntervalUnit,
		input.ScanIntervalSeconds,
	)
	values := make([]string, 0, len(input.SpecificTimeValues))
	for _, value := range input.SpecificTimeValues {
		value = strings.TrimSpace(value)
		if value != "" {
			values = append(values, value)
		}
	}
	input.SpecificTimeValues = values
	return input
}

func normalizeBackfillSensorIntervalInput(
	value int,
	unit domain.BackfillSensorIntervalUnit,
	seconds int,
) (int, domain.BackfillSensorIntervalUnit, int) {
	normalizedUnit := strings.TrimSpace(string(unit))
	switch domain.BackfillSensorIntervalUnit(normalizedUnit) {
	case domain.BackfillSensorIntervalHour, domain.BackfillSensorIntervalDay, domain.BackfillSensorIntervalMonth:
		unit = domain.BackfillSensorIntervalUnit(normalizedUnit)
	default:
		value, unit = deriveBackfillSensorIntervalFromSeconds(seconds)
	}
	if value <= 0 {
		value = 1
	}
	return value, unit, backfillSensorIntervalSeconds(value, unit)
}

func deriveBackfillSensorIntervalFromSeconds(seconds int) (int, domain.BackfillSensorIntervalUnit) {
	if seconds <= 0 {
		return 1, domain.BackfillSensorIntervalHour
	}
	monthSeconds := 30 * 24 * 3600
	if seconds%monthSeconds == 0 {
		value := seconds / monthSeconds
		if value > 0 {
			return value, domain.BackfillSensorIntervalMonth
		}
	}
	if seconds%86400 == 0 {
		value := seconds / 86400
		if value > 0 {
			return value, domain.BackfillSensorIntervalDay
		}
	}
	value := seconds / 3600
	if seconds%3600 != 0 {
		value++
	}
	if value <= 0 {
		value = 1
	}
	return value, domain.BackfillSensorIntervalHour
}

func backfillSensorIntervalSeconds(value int, unit domain.BackfillSensorIntervalUnit) int {
	if value <= 0 {
		value = 1
	}
	switch unit {
	case domain.BackfillSensorIntervalMonth:
		return value * 30 * 24 * 3600
	case domain.BackfillSensorIntervalDay:
		return value * 24 * 3600
	default:
		return value * 3600
	}
}

func backfillSensorIntervalUnit(rule domain.BackfillSensorRule) domain.BackfillSensorIntervalUnit {
	if rule.ScanIntervalUnit == domain.BackfillSensorIntervalHour ||
		rule.ScanIntervalUnit == domain.BackfillSensorIntervalDay ||
		rule.ScanIntervalUnit == domain.BackfillSensorIntervalMonth {
		if rule.ScanIntervalSeconds <= 0 ||
			backfillSensorIntervalSeconds(rule.ScanIntervalValue, rule.ScanIntervalUnit) == rule.ScanIntervalSeconds {
			return rule.ScanIntervalUnit
		}
	}
	_, unit := deriveBackfillSensorIntervalFromSeconds(rule.ScanIntervalSeconds)
	return unit
}

func backfillSensorIntervalValue(rule domain.BackfillSensorRule) int {
	if rule.ScanIntervalValue > 0 &&
		(rule.ScanIntervalUnit == domain.BackfillSensorIntervalHour ||
			rule.ScanIntervalUnit == domain.BackfillSensorIntervalDay ||
			rule.ScanIntervalUnit == domain.BackfillSensorIntervalMonth) {
		if rule.ScanIntervalSeconds <= 0 ||
			backfillSensorIntervalSeconds(rule.ScanIntervalValue, rule.ScanIntervalUnit) == rule.ScanIntervalSeconds {
			return rule.ScanIntervalValue
		}
	}
	value, _ := deriveBackfillSensorIntervalFromSeconds(rule.ScanIntervalSeconds)
	return value
}

func validateBackfillTimeField(detail BackfillSensorTableDetail, fieldName string, granularity domain.BackfillSensorGranularity) (BackfillSensorTableFieldOption, error) {
	fieldName = strings.TrimSpace(fieldName)
	if fieldName == "" {
		return BackfillSensorTableFieldOption{}, errors.New("请选择业务时间字段")
	}
	for _, field := range detail.TimeFields {
		if field.Name != fieldName {
			continue
		}
		if !containsGranularity(field.SupportedGranularities, granularity) {
			return BackfillSensorTableFieldOption{}, fmt.Errorf("字段“%s”不支持 %s 粒度", field.Name, backfillGranularityLabel(granularity))
		}
		if !containsGranularity(field.PartitionStrategyGranularities, granularity) &&
			!containsGranularity(field.DataFileStrategyGranularities, granularity) {
			return BackfillSensorTableFieldOption{}, backfillTimeFieldStrategyUnsupportedError(detail, field, granularity)
		}
		return field, nil
	}
	return BackfillSensorTableFieldOption{}, errors.New("业务时间字段不存在或不可用于回溯感知")
}

func backfillTimeFieldStrategyUnsupportedError(
	detail BackfillSensorTableDetail,
	field BackfillSensorTableFieldOption,
	granularity domain.BackfillSensorGranularity,
) error {
	reasons := make([]string, 0, 2)
	if field.IsPartitionKey {
		if supported := backfillGranularityLabels(field.PartitionStrategyGranularities); len(supported) > 0 {
			reasons = append(reasons, fmt.Sprintf("当前分区仅支持 %s 粒度", strings.Join(supported, "、")))
		} else {
			reasons = append(reasons, "当前分区方式不能稳定映射到该粒度")
		}
	} else {
		reasons = append(reasons, "该字段不是可用的时间分区键")
	}
	if reason := strings.TrimSpace(detail.DataFileStrategyReason); reason != "" {
		reasons = append(reasons, reason)
	} else {
		reasons = append(reasons, "当前表暂不支持按增量 data file 精确读取业务时间字段")
	}
	return fmt.Errorf(
		"字段“%s”当前不支持按 %s 粒度做回溯感知：%s",
		field.Name,
		backfillGranularityLabel(granularity),
		strings.Join(reasons, "；"),
	)
}

func backfillGranularityLabels(values []domain.BackfillSensorGranularity) []string {
	labels := make([]string, 0, len(values))
	for _, value := range values {
		labels = append(labels, backfillGranularityLabel(value))
	}
	return labels
}

func containsGranularity(values []domain.BackfillSensorGranularity, target domain.BackfillSensorGranularity) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func resolveBackfillSensorStrategy(
	field BackfillSensorTableFieldOption,
	granularity domain.BackfillSensorGranularity,
) domain.BackfillSensorStrategy {
	if containsGranularity(field.DataFileStrategyGranularities, granularity) {
		return domain.BackfillSensorStrategyDataFiles
	}
	if containsGranularity(field.PartitionStrategyGranularities, granularity) {
		return domain.BackfillSensorStrategyPartition
	}
	return domain.BackfillSensorStrategyDataFiles
}

func normalizeBackfillSensorRuleVersion(version int) int {
	if version < 1 {
		return 1
	}
	return version
}

func nextBackfillSensorRuleVersion(version int) int {
	return normalizeBackfillSensorRuleVersion(version) + 1
}

func resetBackfillSensorRuntimeState(rule *domain.BackfillSensorRule, summary string) {
	if rule == nil {
		return
	}
	rule.LastScanAt = nil
	rule.LastEventAt = nil
	rule.EventCount = 0
	rule.LastResult = strings.TrimSpace(summary)
	if rule.LastResult == "" {
		rule.LastResult = "等待下次扫描"
	}
}

func backfillSensorRuleSemanticsChanged(existing domain.BackfillSensorRule, next domain.BackfillSensorRule) bool {
	return strings.TrimSpace(existing.Catalog) != strings.TrimSpace(next.Catalog) ||
		strings.TrimSpace(existing.DatabaseName) != strings.TrimSpace(next.DatabaseName) ||
		strings.TrimSpace(existing.Table) != strings.TrimSpace(next.Table) ||
		strings.TrimSpace(existing.TimeField) != strings.TrimSpace(next.TimeField) ||
		existing.Granularity != next.Granularity ||
		existing.Strategy != next.Strategy ||
		existing.IsTimePartitionKey != next.IsTimePartitionKey ||
		strings.TrimSpace(existing.PartitionTransform) != strings.TrimSpace(next.PartitionTransform) ||
		existing.RangeType != next.RangeType ||
		existing.RecentWindowCount != next.RecentWindowCount ||
		!slices.Equal(existing.SpecificTimeValues, next.SpecificTimeValues) ||
		strings.TrimSpace(existing.TimeRangeStart) != strings.TrimSpace(next.TimeRangeStart) ||
		strings.TrimSpace(existing.TimeRangeEnd) != strings.TrimSpace(next.TimeRangeEnd) ||
		existing.TriggerType != next.TriggerType ||
		strings.TrimSpace(existing.TriggerTargetID) != strings.TrimSpace(next.TriggerTargetID)
}

func validateBackfillRangeInput(input BackfillSensorUpsertInput) error {
	switch input.RangeType {
	case domain.BackfillSensorRangeRecentWindows:
		if input.RecentWindowCount <= 0 {
			return errors.New("请填写最近时间窗口数量")
		}
		if input.RecentWindowCount > backfillSensorMaxBuckets {
			return fmt.Errorf("最近时间窗口数量不能超过 %d", backfillSensorMaxBuckets)
		}
	case domain.BackfillSensorRangeSpecificTimes:
		if len(input.SpecificTimeValues) == 0 {
			return errors.New("请至少填写一个业务时间值")
		}
		if len(input.SpecificTimeValues) > backfillSensorMaxBuckets {
			return fmt.Errorf("业务时间值数量不能超过 %d", backfillSensorMaxBuckets)
		}
	case domain.BackfillSensorRangeTimeRange:
		if input.TimeRangeStart == "" || input.TimeRangeEnd == "" {
			return errors.New("请完整填写业务时间范围")
		}
	default:
		return errors.New("感知范围类型不合法")
	}
	return nil
}

func canonicalizeBackfillRangeInput(input BackfillSensorUpsertInput) (BackfillSensorUpsertInput, error) {
	if err := validateBackfillRangeInput(input); err != nil {
		return BackfillSensorUpsertInput{}, err
	}
	switch input.RangeType {
	case domain.BackfillSensorRangeSpecificTimes:
		values := make([]string, 0, len(input.SpecificTimeValues))
		for _, value := range input.SpecificTimeValues {
			parsed, err := parseBackfillBucket(value, input.Granularity)
			if err != nil {
				return BackfillSensorUpsertInput{}, err
			}
			values = append(values, formatBackfillBucket(input.Granularity, parsed))
		}
		input.SpecificTimeValues = uniqueSortedBuckets(values)
	case domain.BackfillSensorRangeTimeRange:
		start, err := parseBackfillBucket(input.TimeRangeStart, input.Granularity)
		if err != nil {
			return BackfillSensorUpsertInput{}, err
		}
		end, err := parseBackfillBucket(input.TimeRangeEnd, input.Granularity)
		if err != nil {
			return BackfillSensorUpsertInput{}, err
		}
		if end.Before(start) {
			return BackfillSensorUpsertInput{}, errors.New("业务时间范围结束值不能早于开始值")
		}
		count := 0
		for cursor := start; !cursor.After(end); cursor = shiftBackfillTime(cursor, input.Granularity, 1) {
			count++
			if count > backfillSensorMaxBuckets {
				return BackfillSensorUpsertInput{}, fmt.Errorf("时间窗口数量不能超过 %d", backfillSensorMaxBuckets)
			}
		}
		input.TimeRangeStart = formatBackfillBucket(input.Granularity, start)
		input.TimeRangeEnd = formatBackfillBucket(input.Granularity, end)
	}
	return input, nil
}

func normalizeBackfillSensorPage(page int, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}
