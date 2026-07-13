package service

import (
	"time"

	"lakehouse-platform/backend/internal/domain"
)

const (
	manualBackfillMaxInstances     = 31
	manualBackfillMaxConcurrency   = 8
	manualBackfillMaxDAGExecutions = 256
)

type ManualBackfillTargetFilter struct {
	Query string
}

type ManualBackfillTargetSummary struct {
	ID          string                          `json:"id"`
	Type        domain.ManualBackfillTargetType `json:"type"`
	Name        string                          `json:"name"`
	Description string                          `json:"description"`
	TargetLabel string                          `json:"targetLabel"`
	NodeCount   int                             `json:"nodeCount"`
}

type ManualBackfillTargetView struct {
	ManualBackfillTargetSummary
	RuntimeVariables map[string]string `json:"runtimeVariables"`
}

type ManualBackfillTargetPage struct {
	Items    []ManualBackfillTargetSummary `json:"items"`
	Total    int64                         `json:"total"`
	Page     int                           `json:"page"`
	PageSize int                           `json:"pageSize"`
}

type ManualBackfillSubmitInput struct {
	TargetType     domain.ManualBackfillTargetType    `json:"targetType"`
	TargetID       string                             `json:"targetId"`
	SelectionMode  domain.ManualBackfillSelectionMode `json:"selectionMode"`
	Granularity    domain.ManualBackfillGranularity   `json:"granularity"`
	Start          string                             `json:"start"`
	End            string                             `json:"end"`
	SpecificValues []string                           `json:"specificValues"`
	Concurrency    int                                `json:"concurrency"`
	RequestKey     string                             `json:"requestKey"`
}

type ManualBackfillListFilter struct {
	Status     domain.ManualBackfillBatchStatus
	TargetType domain.ManualBackfillTargetType
	Query      string
}

type ManualBackfillBatchView struct {
	ID             string                           `json:"id"`
	TargetType     domain.ManualBackfillTargetType  `json:"targetType"`
	TargetID       string                           `json:"targetId"`
	TargetName     string                           `json:"targetName"`
	TargetLabel    string                           `json:"targetLabel"`
	RangeLabel     string                           `json:"rangeLabel"`
	Granularity    domain.ManualBackfillGranularity `json:"granularity"`
	Concurrency    int                              `json:"concurrency"`
	InstanceCount  int                              `json:"instanceCount"`
	CompletedCount int                              `json:"completedCount"`
	QueuedCount    int                              `json:"queuedCount"`
	SuccessCount   int                              `json:"successCount"`
	FailedCount    int                              `json:"failedCount"`
	CanceledCount  int                              `json:"canceledCount"`
	RunningCount   int                              `json:"runningCount"`
	Status         domain.ManualBackfillBatchStatus `json:"status"`
	SubmittedBy    string                           `json:"submittedBy"`
	SubmittedAt    string                           `json:"submittedAt"`
	StartedAt      string                           `json:"startedAt,omitempty"`
	FinishedAt     string                           `json:"finishedAt,omitempty"`
	ErrorSummary   string                           `json:"errorSummary,omitempty"`
}

type ManualBackfillRelatedTaskView struct {
	Type        domain.ManualBackfillTargetType `json:"type"`
	ID          string                          `json:"id"`
	Name        string                          `json:"name"`
	RuntimeName string                          `json:"runtimeName,omitempty"`
	RunStatus   string                          `json:"runStatus,omitempty"`
}

type ManualBackfillInstanceView struct {
	ID             string                              `json:"id"`
	Sequence       int                                 `json:"sequence"`
	PartitionValue string                              `json:"partitionValue"`
	BackfillTime   string                              `json:"backfillTime,omitempty"`
	WindowStart    string                              `json:"windowStart,omitempty"`
	WindowEnd      string                              `json:"windowEnd,omitempty"`
	Status         domain.ManualBackfillInstanceStatus `json:"status"`
	Attempt        int                                 `json:"attempt"`
	RelatedTask    *ManualBackfillRelatedTaskView      `json:"relatedTask,omitempty"`
	ErrorSummary   string                              `json:"errorSummary,omitempty"`
	StartedAt      string                              `json:"startedAt,omitempty"`
	FinishedAt     string                              `json:"finishedAt,omitempty"`
	UpdatedAt      string                              `json:"updatedAt"`
}

type ManualBackfillBatchPage struct {
	Items    []ManualBackfillBatchView `json:"items"`
	Total    int64                     `json:"total"`
	Page     int                       `json:"page"`
	PageSize int                       `json:"pageSize"`
}

type ManualBackfillBatchDetail struct {
	Batch     ManualBackfillBatchView      `json:"batch"`
	Instances []ManualBackfillInstanceView `json:"instances"`
}

func manualBackfillDisplayTime(value time.Time, location *time.Location) string {
	if value.IsZero() {
		return ""
	}
	return value.In(location).Format("2006-01-02 15:04:05")
}

func manualBackfillOptionalDisplayTime(value *time.Time, location *time.Location) string {
	if value == nil {
		return ""
	}
	return manualBackfillDisplayTime(*value, location)
}
