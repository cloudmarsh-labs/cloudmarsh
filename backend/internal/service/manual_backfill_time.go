package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func expandManualBackfillValues(input ManualBackfillSubmitInput, location *time.Location, frozenLatest time.Time) ([]string, error) {
	if err := validateManualBackfillGranularity(input.Granularity); err != nil {
		return nil, err
	}
	if location == nil {
		location = currentBackfillTimeLocation()
	}
	switch input.SelectionMode {
	case domain.ManualBackfillSelectionSpecific:
		if len(input.SpecificValues) == 0 && strings.TrimSpace(input.Start) == "" && strings.TrimSpace(input.End) == "" {
			return []string{formatManualBackfillValue(truncateManualBackfillValue(frozenLatest.In(location), input.Granularity), input.Granularity)}, nil
		}
		return canonicalManualBackfillSpecificValues(input.SpecificValues, input.Granularity, location)
	case domain.ManualBackfillSelectionRange:
		if strings.TrimSpace(input.Start) == "" && strings.TrimSpace(input.End) == "" {
			return []string{formatManualBackfillValue(truncateManualBackfillValue(frozenLatest.In(location), input.Granularity), input.Granularity)}, nil
		}
		return expandManualBackfillRange(input.Start, input.End, input.Granularity, location)
	default:
		return nil, errors.New("补数范围模式不合法")
	}
}

func canonicalManualBackfillSpecificValues(
	values []string,
	granularity domain.ManualBackfillGranularity,
	location *time.Location,
) ([]string, error) {
	if len(values) == 0 {
		return nil, errors.New("请至少选择一个补数分区")
	}
	if len(values) > manualBackfillMaxInstances {
		return nil, fmt.Errorf("单次最多提交 %d 个补数实例", manualBackfillMaxInstances)
	}
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		parsed, err := parseManualBackfillValue(value, granularity, location)
		if err != nil {
			return nil, err
		}
		canonical := formatManualBackfillValue(parsed, granularity)
		if _, exists := seen[canonical]; exists {
			continue
		}
		seen[canonical] = struct{}{}
		result = append(result, canonical)
	}
	if len(result) == 0 {
		return nil, errors.New("请至少选择一个有效补数分区")
	}
	return result, nil
}

func expandManualBackfillRange(
	startValue string,
	endValue string,
	granularity domain.ManualBackfillGranularity,
	location *time.Location,
) ([]string, error) {
	start, err := parseManualBackfillValue(startValue, granularity, location)
	if err != nil {
		return nil, fmt.Errorf("补数开始时间不合法: %w", err)
	}
	end, err := parseManualBackfillValue(endValue, granularity, location)
	if err != nil {
		return nil, fmt.Errorf("补数结束时间不合法: %w", err)
	}
	if start.After(end) {
		return nil, errors.New("补数开始时间不能晚于结束时间")
	}
	result := make([]string, 0, manualBackfillMaxInstances)
	for current := start; !current.After(end); current = shiftManualBackfillValue(current, granularity, 1) {
		if len(result) >= manualBackfillMaxInstances {
			return nil, fmt.Errorf("单次最多提交 %d 个补数实例，请缩小补数范围", manualBackfillMaxInstances)
		}
		result = append(result, formatManualBackfillValue(current, granularity))
	}
	return result, nil
}

func parseManualBackfillValue(
	value string,
	granularity domain.ManualBackfillGranularity,
	location *time.Location,
) (time.Time, error) {
	trimmed := strings.TrimSpace(value)
	layout := manualBackfillLayout(granularity)
	if layout == "" {
		return time.Time{}, errors.New("补数粒度不合法")
	}
	parsed, err := time.ParseInLocation(layout, trimmed, location)
	if err != nil || parsed.Format(layout) != trimmed {
		return time.Time{}, fmt.Errorf("时间 %q 必须使用格式 %s", trimmed, manualBackfillFormatLabel(granularity))
	}
	return parsed, nil
}

func manualBackfillLayout(granularity domain.ManualBackfillGranularity) string {
	switch granularity {
	case domain.ManualBackfillGranularityMonth:
		return "2006-01"
	case domain.ManualBackfillGranularityDay:
		return "2006-01-02"
	case domain.ManualBackfillGranularityHour:
		return "2006-01-02 15:00:00"
	default:
		return ""
	}
}

func manualBackfillFormatLabel(granularity domain.ManualBackfillGranularity) string {
	switch granularity {
	case domain.ManualBackfillGranularityMonth:
		return "YYYY-MM"
	case domain.ManualBackfillGranularityDay:
		return "YYYY-MM-DD"
	case domain.ManualBackfillGranularityHour:
		return "YYYY-MM-DD HH:00:00"
	default:
		return ""
	}
}

func formatManualBackfillValue(value time.Time, granularity domain.ManualBackfillGranularity) string {
	return value.Format(manualBackfillLayout(granularity))
}

func shiftManualBackfillValue(
	value time.Time,
	granularity domain.ManualBackfillGranularity,
	step int,
) time.Time {
	switch granularity {
	case domain.ManualBackfillGranularityMonth:
		return value.AddDate(0, step, 0)
	case domain.ManualBackfillGranularityDay:
		return value.AddDate(0, 0, step)
	case domain.ManualBackfillGranularityHour:
		return value.Add(time.Duration(step) * time.Hour)
	default:
		return value
	}
}

func truncateManualBackfillValue(
	value time.Time,
	granularity domain.ManualBackfillGranularity,
) time.Time {
	switch granularity {
	case domain.ManualBackfillGranularityMonth:
		return time.Date(value.Year(), value.Month(), 1, 0, 0, 0, 0, value.Location())
	case domain.ManualBackfillGranularityDay:
		return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, value.Location())
	case domain.ManualBackfillGranularityHour:
		return time.Date(value.Year(), value.Month(), value.Day(), value.Hour(), 0, 0, 0, value.Location())
	default:
		return value
	}
}

func validateManualBackfillGranularity(value domain.ManualBackfillGranularity) error {
	switch value {
	case domain.ManualBackfillGranularityMonth,
		domain.ManualBackfillGranularityDay,
		domain.ManualBackfillGranularityHour:
		return nil
	default:
		return errors.New("补数粒度不合法")
	}
}
