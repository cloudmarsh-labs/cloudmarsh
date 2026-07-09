package service

import (
	"slices"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

const (
	backfillSensorOptionPageSizeDefault = 20
	backfillSensorOptionPageSizeMax     = 50
	backfillSensorEventPageSizeDefault  = 20
	backfillSensorEventPageSizeMax      = 100
	backfillSensorTableCacheTTL         = 2 * time.Minute
)

type BackfillSensorTablePage struct {
	Items    []BackfillSensorTableSummary `json:"items"`
	Total    int64                        `json:"total"`
	Page     int                          `json:"page"`
	PageSize int                          `json:"pageSize"`
}

type BackfillSensorTableFilter struct {
	Query string
}

type BackfillSensorTriggerTargetPage struct {
	Items    []BackfillSensorTriggerTarget `json:"items"`
	Total    int64                         `json:"total"`
	Page     int                           `json:"page"`
	PageSize int                           `json:"pageSize"`
}

type BackfillSensorTriggerTargetFilter struct {
	Query string
}

type BackfillSensorEventPage struct {
	Items    []BackfillSensorEventView `json:"items"`
	Total    int64                     `json:"total"`
	Page     int                       `json:"page"`
	PageSize int                       `json:"pageSize"`
}

type BackfillSensorEventTriggerTargetView struct {
	Type domain.BackfillSensorTriggerType `json:"type"`
	ID   string                           `json:"id"`
	Name string                           `json:"name"`
}

type BackfillSensorEventTimeWindowView struct {
	Field       string                           `json:"field"`
	Granularity domain.BackfillSensorGranularity `json:"granularity"`
	Value       string                           `json:"value"`
	Start       string                           `json:"start"`
	End         string                           `json:"end"`
}

type BackfillSensorEventView struct {
	ID               string                               `json:"id"`
	SnapshotID       string                               `json:"snapshotId"`
	Operation        string                               `json:"operation"`
	Status           domain.BackfillSensorEventStatus     `json:"status"`
	Summary          string                               `json:"summary"`
	HappenedAt       string                               `json:"happenedAt"`
	TimeWindow       BackfillSensorEventTimeWindowView    `json:"timeWindow"`
	TriggerTarget    BackfillSensorEventTriggerTargetView `json:"triggerTarget"`
	RuntimeVariables map[string]string                    `json:"runtimeVariables,omitempty"`
}

type backfillSensorTableCatalogCache struct {
	LoadedAt time.Time
	Items    []BackfillSensorTableSummary
}

type backfillSensorTableDetailCache struct {
	LoadedAt time.Time
	Detail   BackfillSensorTableDetail
}

func cloneBackfillSensorTableDetail(detail BackfillSensorTableDetail) BackfillSensorTableDetail {
	cloned := detail
	cloned.PartitionFields = slices.Clone(detail.PartitionFields)
	cloned.TimeFields = make([]BackfillSensorTableFieldOption, 0, len(detail.TimeFields))
	for _, field := range detail.TimeFields {
		fieldClone := field
		fieldClone.SupportedGranularities = slices.Clone(field.SupportedGranularities)
		fieldClone.PartitionStrategyGranularities = slices.Clone(field.PartitionStrategyGranularities)
		fieldClone.DataFileStrategyGranularities = slices.Clone(field.DataFileStrategyGranularities)
		cloned.TimeFields = append(cloned.TimeFields, fieldClone)
	}
	return cloned
}

func normalizeBackfillSensorOptionPage(page int, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = backfillSensorOptionPageSizeDefault
	}
	if pageSize > backfillSensorOptionPageSizeMax {
		pageSize = backfillSensorOptionPageSizeMax
	}
	return page, pageSize
}

func normalizeBackfillSensorEventPage(page int, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = backfillSensorEventPageSizeDefault
	}
	if pageSize > backfillSensorEventPageSizeMax {
		pageSize = backfillSensorEventPageSizeMax
	}
	return page, pageSize
}

func backfillSensorPageSlice[T any](items []T, page int, pageSize int) ([]T, int64) {
	total := int64(len(items))
	if total == 0 {
		return []T{}, 0
	}
	start := (page - 1) * pageSize
	if start >= len(items) {
		return []T{}, total
	}
	end := min(start+pageSize, len(items))
	return slices.Clone(items[start:end]), total
}

func filterBackfillSensorTables(items []BackfillSensorTableSummary, filter BackfillSensorTableFilter) []BackfillSensorTableSummary {
	keyword := strings.ToLower(strings.TrimSpace(filter.Query))
	if keyword == "" {
		return slices.Clone(items)
	}
	result := make([]BackfillSensorTableSummary, 0, len(items))
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.Catalog), keyword) ||
			strings.Contains(strings.ToLower(item.Database), keyword) ||
			strings.Contains(strings.ToLower(item.Table), keyword) {
			result = append(result, item)
		}
	}
	return result
}

func mapBackfillSensorEvents(items []domain.BackfillSensorEvent) []BackfillSensorEventView {
	result := make([]BackfillSensorEventView, 0, len(items))
	for _, item := range items {
		result = append(result, mapBackfillSensorEvent(item))
	}
	return result
}

func mapBackfillSensorEvent(item domain.BackfillSensorEvent) BackfillSensorEventView {
	location := currentBackfillTimeLocation()
	start, end, err := backfillBucketInterval(item.Granularity, item.TimeBucketValue)
	window := BackfillSensorEventTimeWindowView{
		Field:       item.TimeField,
		Granularity: item.Granularity,
		Value:       item.TimeBucketValue,
	}
	if err == nil {
		window.Start = start.In(location).Format("2006-01-02 15:04:05")
		window.End = end.In(location).Format("2006-01-02 15:04:05")
	}
	return BackfillSensorEventView{
		ID:         item.ID,
		SnapshotID: item.SnapshotID,
		Operation:  item.Operation,
		Status:     item.Status,
		Summary:    item.Summary,
		HappenedAt: item.HappenedAt.In(location).Format("2006-01-02 15:04:05"),
		TimeWindow: window,
		TriggerTarget: BackfillSensorEventTriggerTargetView{
			Type: item.TriggerType,
			ID:   item.TriggerTargetID,
			Name: item.TriggerTargetName,
		},
		RuntimeVariables: normalizeRuntimeVariables(item.RuntimeVariables),
	}
}
