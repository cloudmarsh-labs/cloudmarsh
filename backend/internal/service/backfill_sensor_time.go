package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func backfillGranularityLabel(value domain.BackfillSensorGranularity) string {
	switch value {
	case domain.BackfillSensorGranularityMonth:
		return "月"
	case domain.BackfillSensorGranularityDay:
		return "天"
	case domain.BackfillSensorGranularityHour:
		return "小时"
	default:
		return string(value)
	}
}

func parseBackfillBucket(value string, granularity domain.BackfillSensorGranularity) (time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return time.Time{}, errors.New("业务时间值不能为空")
	}
	location := currentBackfillTimeLocation()
	layouts := backfillBucketLayouts(granularity)
	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, value, location); err == nil {
			return truncateBackfillTime(granularity, parsed), nil
		}
	}
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return truncateBackfillTime(granularity, parsed.In(location)), nil
	}
	return time.Time{}, fmt.Errorf("业务时间值 %q 与 %s 粒度不匹配", value, backfillGranularityLabel(granularity))
}

func backfillBucketLayouts(granularity domain.BackfillSensorGranularity) []string {
	switch granularity {
	case domain.BackfillSensorGranularityMonth:
		return []string{"2006-01"}
	case domain.BackfillSensorGranularityDay:
		return []string{"2006-01-02"}
	case domain.BackfillSensorGranularityHour:
		return []string{"2006-01-02 15", "2006-01-02 15:04", "2006-01-02 15:04:05", "2006-01-02T15", "2006-01-02T15:04", "2006-01-02T15:04:05"}
	default:
		return nil
	}
}

func formatBackfillBucket(granularity domain.BackfillSensorGranularity, value time.Time) string {
	value = truncateBackfillTime(granularity, value.In(currentBackfillTimeLocation()))
	switch granularity {
	case domain.BackfillSensorGranularityMonth:
		return value.Format("2006-01")
	case domain.BackfillSensorGranularityDay:
		return value.Format("2006-01-02")
	case domain.BackfillSensorGranularityHour:
		return value.Format("2006-01-02 15:00:00")
	default:
		return value.Format(time.RFC3339)
	}
}

func truncateBackfillTime(granularity domain.BackfillSensorGranularity, value time.Time) time.Time {
	value = value.In(currentBackfillTimeLocation())
	switch granularity {
	case domain.BackfillSensorGranularityMonth:
		return time.Date(value.Year(), value.Month(), 1, 0, 0, 0, 0, value.Location())
	case domain.BackfillSensorGranularityDay:
		return time.Date(value.Year(), value.Month(), value.Day(), 0, 0, 0, 0, value.Location())
	case domain.BackfillSensorGranularityHour:
		return time.Date(value.Year(), value.Month(), value.Day(), value.Hour(), 0, 0, 0, value.Location())
	default:
		return value
	}
}

func shiftBackfillTime(value time.Time, granularity domain.BackfillSensorGranularity, step int) time.Time {
	switch granularity {
	case domain.BackfillSensorGranularityMonth:
		return value.AddDate(0, step, 0)
	case domain.BackfillSensorGranularityDay:
		return value.AddDate(0, 0, step)
	case domain.BackfillSensorGranularityHour:
		return value.Add(time.Duration(step) * time.Hour)
	default:
		return value
	}
}

func uniqueSortedBuckets(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func appendBackfillBucketMatches(
	base []backfillBucketMatch,
	indexByBucket map[string]int,
	snapshot LakehouseSnapshot,
	snapshotOrder int,
	buckets []string,
	notes []string,
) []backfillBucketMatch {
	for _, bucket := range buckets {
		if index, exists := indexByBucket[bucket]; exists {
			if snapshotOrder >= base[index].SnapshotOrder {
				continue
			}
			base[index] = backfillBucketMatch{
				Bucket:        bucket,
				Snapshot:      snapshot,
				SnapshotOrder: snapshotOrder,
				Notes:         append([]string(nil), notes...),
			}
			continue
		}
		indexByBucket[bucket] = len(base)
		base = append(base, backfillBucketMatch{
			Bucket:        bucket,
			Snapshot:      snapshot,
			SnapshotOrder: snapshotOrder,
			Notes:         append([]string(nil), notes...),
		})
	}
	return base
}

func sortBackfillBucketMatches(matches []backfillBucketMatch) []backfillBucketMatch {
	result := append([]backfillBucketMatch(nil), matches...)
	sort.SliceStable(result, func(i int, j int) bool {
		if result[i].SnapshotOrder != result[j].SnapshotOrder {
			return result[i].SnapshotOrder < result[j].SnapshotOrder
		}
		if result[i].Bucket != result[j].Bucket {
			return result[i].Bucket < result[j].Bucket
		}
		return selectionSnapshotID(result[i].Snapshot) < selectionSnapshotID(result[j].Snapshot)
	})
	return result
}

func appendUniqueStrings(base []string, extras ...string) []string {
	seen := make(map[string]struct{}, len(base))
	for _, value := range base {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		seen[trimmed] = struct{}{}
	}
	for _, value := range extras {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}
		seen[trimmed] = struct{}{}
		base = append(base, trimmed)
	}
	return base
}

func backfillBucketInterval(granularity domain.BackfillSensorGranularity, bucket string) (time.Time, time.Time, error) {
	start, err := parseBackfillBucket(bucket, granularity)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	end := shiftBackfillTime(start, granularity, 1)
	return start, end, nil
}
