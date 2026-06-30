package service

import (
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type BackfillSensorPage struct {
	Items    []BackfillSensorSummaryView `json:"items"`
	Total    int64                       `json:"total"`
	Page     int                         `json:"page"`
	PageSize int                         `json:"pageSize"`
}

type BackfillSensorSummaryView struct {
	ID                  string                            `json:"id"`
	Name                string                            `json:"name"`
	CronJobName         string                            `json:"cronJobName"`
	TableID             string                            `json:"tableId"`
	Catalog             string                            `json:"catalog"`
	Database            string                            `json:"database"`
	Table               string                            `json:"table"`
	TimeField           string                            `json:"timeField"`
	Granularity         domain.BackfillSensorGranularity  `json:"granularity"`
	RangeSummary        string                            `json:"rangeSummary"`
	TriggerType         domain.BackfillSensorTriggerType  `json:"triggerType"`
	TriggerTargetID     string                            `json:"triggerTargetId"`
	TriggerTargetName   string                            `json:"triggerTargetName"`
	Status              domain.BackfillSensorStatus       `json:"status"`
	LastScanAt          string                            `json:"lastScanAt"`
	LastEventAt         string                            `json:"lastEventAt"`
	LastResult          string                            `json:"lastResult"`
	EventCount          int64                             `json:"eventCount"`
	ScanIntervalValue   int                               `json:"scanIntervalValue"`
	ScanIntervalUnit    domain.BackfillSensorIntervalUnit `json:"scanIntervalUnit"`
	ScanIntervalSeconds int                               `json:"scanIntervalSeconds"`
	ScanIntervalLabel   string                            `json:"scanIntervalLabel"`
}

type BackfillSensorRuleView struct {
	ID                  string                            `json:"id"`
	Name                string                            `json:"name"`
	CronJobName         string                            `json:"cronJobName"`
	TableID             string                            `json:"tableId"`
	Catalog             string                            `json:"catalog"`
	Database            string                            `json:"database"`
	Table               string                            `json:"table"`
	TimeField           string                            `json:"timeField"`
	Granularity         domain.BackfillSensorGranularity  `json:"granularity"`
	Strategy            domain.BackfillSensorStrategy     `json:"strategy"`
	IsTimePartitionKey  bool                              `json:"isTimePartitionKey"`
	PartitionTransform  string                            `json:"partitionTransform,omitempty"`
	RangeType           domain.BackfillSensorRangeType    `json:"rangeType"`
	RangeSummary        string                            `json:"rangeSummary"`
	RecentWindowCount   int                               `json:"recentWindowCount"`
	SpecificTimeValues  []string                          `json:"specificTimeValues,omitempty"`
	TimeRangeStart      string                            `json:"timeRangeStart,omitempty"`
	TimeRangeEnd        string                            `json:"timeRangeEnd,omitempty"`
	TriggerType         domain.BackfillSensorTriggerType  `json:"triggerType"`
	TriggerTargetID     string                            `json:"triggerTargetId"`
	TriggerTargetName   string                            `json:"triggerTargetName"`
	Status              domain.BackfillSensorStatus       `json:"status"`
	LastScanAt          string                            `json:"lastScanAt"`
	LastEventAt         string                            `json:"lastEventAt"`
	LastResult          string                            `json:"lastResult"`
	EventCount          int64                             `json:"eventCount"`
	ScanIntervalValue   int                               `json:"scanIntervalValue"`
	ScanIntervalUnit    domain.BackfillSensorIntervalUnit `json:"scanIntervalUnit"`
	ScanIntervalSeconds int                               `json:"scanIntervalSeconds"`
	ScanIntervalLabel   string                            `json:"scanIntervalLabel"`
	CreatedAt           time.Time                         `json:"createdAt"`
	UpdatedAt           time.Time                         `json:"updatedAt"`
}

type BackfillSensorFilter struct {
	Query  string
	Status domain.BackfillSensorStatus
}

type BackfillSensorUpsertInput struct {
	Name                string                            `json:"name"`
	TableID             string                            `json:"tableId"`
	TimeField           string                            `json:"timeField"`
	Granularity         domain.BackfillSensorGranularity  `json:"granularity"`
	RangeType           domain.BackfillSensorRangeType    `json:"rangeType"`
	RecentWindowCount   int                               `json:"recentWindowCount"`
	SpecificTimeValues  []string                          `json:"specificTimeValues"`
	TimeRangeStart      string                            `json:"timeRangeStart"`
	TimeRangeEnd        string                            `json:"timeRangeEnd"`
	TriggerType         domain.BackfillSensorTriggerType  `json:"triggerType"`
	TriggerTargetID     string                            `json:"triggerTargetId"`
	ScanIntervalValue   int                               `json:"scanIntervalValue"`
	ScanIntervalUnit    domain.BackfillSensorIntervalUnit `json:"scanIntervalUnit"`
	ScanIntervalSeconds int                               `json:"scanIntervalSeconds"`
}

type BackfillSensorTriggerTarget struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func mapBackfillTargets(rows []store.BackfillTriggerTarget) []BackfillSensorTriggerTarget {
	result := make([]BackfillSensorTriggerTarget, 0, len(rows))
	for _, row := range rows {
		result = append(result, BackfillSensorTriggerTarget{ID: row.ID, Name: row.Name})
	}
	return result
}

func mapBackfillSensorRule(rule domain.BackfillSensorRule) BackfillSensorRuleView {
	catalog := valueOrDefault(rule.Catalog, lakehouseFlinkCatalogName)
	return BackfillSensorRuleView{
		ID:                  rule.ID,
		Name:                rule.Name,
		CronJobName:         backfillSensorCronJobName(rule),
		TableID:             encodeBackfillTableID(catalog, rule.DatabaseName, rule.Table),
		Catalog:             catalog,
		Database:            rule.DatabaseName,
		Table:               rule.Table,
		TimeField:           rule.TimeField,
		Granularity:         rule.Granularity,
		Strategy:            rule.Strategy,
		IsTimePartitionKey:  rule.IsTimePartitionKey,
		PartitionTransform:  rule.PartitionTransform,
		RangeType:           rule.RangeType,
		RangeSummary:        formatBackfillSensorRangeSummary(rule),
		RecentWindowCount:   rule.RecentWindowCount,
		SpecificTimeValues:  append([]string(nil), rule.SpecificTimeValues...),
		TimeRangeStart:      rule.TimeRangeStart,
		TimeRangeEnd:        rule.TimeRangeEnd,
		TriggerType:         rule.TriggerType,
		TriggerTargetID:     rule.TriggerTargetID,
		TriggerTargetName:   rule.TriggerTargetName,
		Status:              rule.Status,
		LastScanAt:          formatBackfillSensorTime(rule.LastScanAt),
		LastEventAt:         formatBackfillSensorTime(rule.LastEventAt),
		LastResult:          valueOrDefault(rule.LastResult, "尚未扫描"),
		EventCount:          rule.EventCount,
		ScanIntervalValue:   backfillSensorIntervalValue(rule),
		ScanIntervalUnit:    backfillSensorIntervalUnit(rule),
		ScanIntervalSeconds: rule.ScanIntervalSeconds,
		ScanIntervalLabel:   formatBackfillSensorScanIntervalLabel(rule),
		CreatedAt:           rule.CreatedAt,
		UpdatedAt:           rule.UpdatedAt,
	}
}

func mapBackfillSensorSummary(rule domain.BackfillSensorRule) BackfillSensorSummaryView {
	catalog := valueOrDefault(rule.Catalog, lakehouseFlinkCatalogName)
	return BackfillSensorSummaryView{
		ID:                  rule.ID,
		Name:                rule.Name,
		CronJobName:         backfillSensorCronJobName(rule),
		TableID:             encodeBackfillTableID(catalog, rule.DatabaseName, rule.Table),
		Catalog:             catalog,
		Database:            rule.DatabaseName,
		Table:               rule.Table,
		TimeField:           rule.TimeField,
		Granularity:         rule.Granularity,
		RangeSummary:        formatBackfillSensorRangeSummary(rule),
		TriggerType:         rule.TriggerType,
		TriggerTargetID:     rule.TriggerTargetID,
		TriggerTargetName:   rule.TriggerTargetName,
		Status:              rule.Status,
		LastScanAt:          formatBackfillSensorTime(rule.LastScanAt),
		LastEventAt:         formatBackfillSensorTime(rule.LastEventAt),
		LastResult:          valueOrDefault(rule.LastResult, "尚未扫描"),
		EventCount:          rule.EventCount,
		ScanIntervalValue:   backfillSensorIntervalValue(rule),
		ScanIntervalUnit:    backfillSensorIntervalUnit(rule),
		ScanIntervalSeconds: rule.ScanIntervalSeconds,
		ScanIntervalLabel:   formatBackfillSensorScanIntervalLabel(rule),
	}
}

func formatBackfillSensorTime(value *time.Time) string {
	if value == nil || value.IsZero() {
		return "无"
	}
	return value.In(currentBackfillTimeLocation()).Format("2006-01-02 15:04:05")
}

func formatBackfillSensorRangeSummary(rule domain.BackfillSensorRule) string {
	switch rule.RangeType {
	case "", domain.BackfillSensorRangeRecentWindows:
		count := rule.RecentWindowCount
		if count <= 0 {
			count = 3
		}
		return fmt.Sprintf("最近 %d 个%s历史窗口", count, backfillGranularityLevelLabel(rule.Granularity))
	case domain.BackfillSensorRangeSpecificTimes:
		values := uniqueSortedBuckets(rule.SpecificTimeValues)
		switch len(values) {
		case 0:
			return "未配置时间点"
		case 1:
			return fmt.Sprintf("指定时间 %s", values[0])
		default:
			return fmt.Sprintf("指定 %d 个时间点", len(values))
		}
	case domain.BackfillSensorRangeTimeRange:
		start := strings.TrimSpace(rule.TimeRangeStart)
		end := strings.TrimSpace(rule.TimeRangeEnd)
		switch {
		case start == "" && end == "":
			return "未配置时间范围"
		case start == "" || start == end:
			return valueOrDefault(end, start)
		case end == "":
			return start
		default:
			return start + " 至 " + end
		}
	default:
		return "未配置范围"
	}
}

func formatBackfillSensorScanIntervalLabel(rule domain.BackfillSensorRule) string {
	value := backfillSensorIntervalValue(rule)
	unit := backfillSensorIntervalUnit(rule)
	label := map[domain.BackfillSensorIntervalUnit]string{
		domain.BackfillSensorIntervalHour:  "小时",
		domain.BackfillSensorIntervalDay:   "天",
		domain.BackfillSensorIntervalMonth: "月",
	}[unit]
	if label == "" {
		label = "小时"
	}
	return fmt.Sprintf("%d %s", value, label)
}

func backfillGranularityLevelLabel(value domain.BackfillSensorGranularity) string {
	switch value {
	case domain.BackfillSensorGranularityMonth:
		return "月级"
	case domain.BackfillSensorGranularityDay:
		return "天级"
	case domain.BackfillSensorGranularityHour:
		return "小时级"
	default:
		return "时间"
	}
}
