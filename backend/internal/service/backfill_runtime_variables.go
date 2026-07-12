package service

import (
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

const (
	backfillTimeVariable = "backfill_time"
	latestTimeVariable   = "latest_time"
	lastFillTimeVariable = "last_fill_time"
	windowStartVariable  = "window_start"
	windowEndVariable    = "window_end"
)

func buildCanonicalBackfillRuntimeVariables(
	granularity domain.BackfillSensorGranularity,
	bucket string,
	latestTime time.Time,
	_ time.Time,
) (map[string]string, error) {
	backfillTime := truncateBackfillTime(granularity, latestTime)
	if strings.TrimSpace(bucket) != "" {
		parsed, err := parseBackfillBucket(bucket, granularity)
		if err != nil {
			return nil, err
		}
		backfillTime = parsed
	}
	return buildBackfillRuntimeVariableSet(granularity, backfillTime, latestTime, currentBackfillTimeLocation()), nil
}

func buildManualBackfillRuntimeVariables(
	granularity domain.ManualBackfillGranularity,
	bucket string,
	latestTime time.Time,
	location *time.Location,
) (map[string]string, error) {
	if location == nil {
		location = currentBackfillTimeLocation()
	}
	backfillTime := truncateManualBackfillValue(latestTime.In(location), granularity)
	if strings.TrimSpace(bucket) != "" {
		parsed, err := parseManualBackfillValue(bucket, granularity, location)
		if err != nil {
			return nil, err
		}
		backfillTime = parsed
	}
	return buildBackfillRuntimeVariableSet(
		manualBackfillSensorGranularity(granularity),
		backfillTime,
		latestTime,
		location,
	), nil
}

func buildBackfillRuntimeVariableSet(
	granularity domain.BackfillSensorGranularity,
	backfillTime time.Time,
	latestTime time.Time,
	location *time.Location,
) map[string]string {
	if location == nil {
		location = currentBackfillTimeLocation()
	}
	backfillTime = truncateRuntimeVariableTime(granularity, backfillTime.In(location), location)
	lastFillTime := shiftBackfillTime(backfillTime, granularity, -1)
	windowEnd := shiftBackfillTime(backfillTime, granularity, 1)
	return map[string]string{
		backfillTimeVariable: formatRuntimeVariableTime(backfillTime, location),
		latestTimeVariable:   formatRuntimeVariableTime(latestTime, location),
		lastFillTimeVariable: formatRuntimeVariableTime(lastFillTime, location),
		windowStartVariable:  formatRuntimeVariableTime(backfillTime, location),
		windowEndVariable:    formatRuntimeVariableTime(windowEnd, location),
	}
}

func truncateRuntimeVariableTime(
	granularity domain.BackfillSensorGranularity,
	value time.Time,
	location *time.Location,
) time.Time {
	value = value.In(location)
	switch granularity {
	case domain.BackfillSensorGranularityMonth:
		return time.Date(value.Year(), value.Month(), 1, 0, 0, 0, 0, location)
	case domain.BackfillSensorGranularityDay:
		return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, location)
	case domain.BackfillSensorGranularityHour:
		return time.Date(value.Year(), value.Month(), value.Day(), value.Hour(), 0, 0, 0, location)
	default:
		return value
	}
}

func formatRuntimeVariableTime(value time.Time, location *time.Location) string {
	if location == nil {
		location = currentBackfillTimeLocation()
	}
	return value.In(location).Format("2006-01-02 15:04:05")
}

func manualBackfillSensorGranularity(value domain.ManualBackfillGranularity) domain.BackfillSensorGranularity {
	switch value {
	case domain.ManualBackfillGranularityMonth:
		return domain.BackfillSensorGranularityMonth
	case domain.ManualBackfillGranularityHour:
		return domain.BackfillSensorGranularityHour
	default:
		return domain.BackfillSensorGranularityDay
	}
}
