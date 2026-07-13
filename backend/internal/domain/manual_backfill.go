package domain

import "time"

type ManualBackfillTargetType string

const (
	ManualBackfillTargetJob ManualBackfillTargetType = "job"
	ManualBackfillTargetDAG ManualBackfillTargetType = "dag"
)

type ManualBackfillGranularity string

const (
	ManualBackfillGranularityDay   ManualBackfillGranularity = "day"
	ManualBackfillGranularityHour  ManualBackfillGranularity = "hour"
	ManualBackfillGranularityMonth ManualBackfillGranularity = "month"
)

type ManualBackfillSelectionMode string

const (
	ManualBackfillSelectionSpecific ManualBackfillSelectionMode = "specific"
	ManualBackfillSelectionRange    ManualBackfillSelectionMode = "range"
)

type ManualBackfillBatchStatus string

const (
	ManualBackfillBatchQueued   ManualBackfillBatchStatus = "queued"
	ManualBackfillBatchRunning  ManualBackfillBatchStatus = "running"
	ManualBackfillBatchSuccess  ManualBackfillBatchStatus = "success"
	ManualBackfillBatchFailed   ManualBackfillBatchStatus = "failed"
	ManualBackfillBatchCanceled ManualBackfillBatchStatus = "canceled"
)

type ManualBackfillInstanceStatus string

const (
	ManualBackfillInstanceQueued      ManualBackfillInstanceStatus = "queued"
	ManualBackfillInstanceDispatching ManualBackfillInstanceStatus = "dispatching"
	ManualBackfillInstanceRunning     ManualBackfillInstanceStatus = "running"
	ManualBackfillInstanceSuccess     ManualBackfillInstanceStatus = "success"
	ManualBackfillInstanceFailed      ManualBackfillInstanceStatus = "failed"
	ManualBackfillInstanceCanceled    ManualBackfillInstanceStatus = "canceled"
)

type ManualBackfillDAGNodeSnapshot struct {
	ID    string `json:"id"`
	JobID string `json:"jobId"`
}

type ManualBackfillDAGEdgeSnapshot struct {
	ID               string `json:"id"`
	UpstreamNodeID   string `json:"upstreamNodeId"`
	DownstreamNodeID string `json:"downstreamNodeId"`
}

type ManualBackfillTargetSnapshot struct {
	Name        string                          `json:"name"`
	Description string                          `json:"description"`
	TargetLabel string                          `json:"targetLabel"`
	NodeCount   int                             `json:"nodeCount"`
	DAGNodes    []ManualBackfillDAGNodeSnapshot `json:"dagNodes,omitempty"`
	DAGEdges    []ManualBackfillDAGEdgeSnapshot `json:"dagEdges,omitempty"`
}

type ManualBackfillBatch struct {
	ID                 string                       `gorm:"primaryKey;type:varchar(64)" json:"id"`
	TenantID           string                       `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope      ResourceScope                `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	CreatedBy          string                       `gorm:"type:varchar(64);index;not null" json:"createdBy"`
	SubmittedBy        string                       `gorm:"type:varchar(128);not null" json:"submittedBy"`
	IdempotencyKey     string                       `gorm:"type:varchar(128);index;not null;default:''" json:"idempotencyKey,omitempty"`
	RequestFingerprint string                       `gorm:"type:varchar(64);not null;default:''" json:"-"`
	TargetType         ManualBackfillTargetType     `gorm:"type:varchar(16);index;not null" json:"targetType"`
	TargetID           string                       `gorm:"type:varchar(64);index;not null" json:"targetId"`
	TargetName         string                       `gorm:"type:varchar(128);not null" json:"targetName"`
	TargetLabel        string                       `gorm:"type:text;not null;default:''" json:"targetLabel"`
	TargetSnapshot     ManualBackfillTargetSnapshot `gorm:"type:jsonb;serializer:json" json:"targetSnapshot"`
	PartitionVariable  string                       `gorm:"type:varchar(128);not null" json:"-"`
	SelectionMode      ManualBackfillSelectionMode  `gorm:"type:varchar(16);not null" json:"selectionMode"`
	Granularity        ManualBackfillGranularity    `gorm:"type:varchar(16);not null" json:"granularity"`
	RangeLabel         string                       `gorm:"type:text;not null" json:"rangeLabel"`
	ExecutionTime      time.Time                    `gorm:"not null" json:"executionTime"`
	Concurrency        int                          `gorm:"not null;default:1" json:"concurrency"`
	SharedVariables    map[string]string            `gorm:"type:jsonb;serializer:json" json:"-"`
	InstanceCount      int                          `gorm:"not null" json:"instanceCount"`
	QueuedCount        int                          `gorm:"not null" json:"queuedCount"`
	RunningCount       int                          `gorm:"not null" json:"runningCount"`
	SuccessCount       int                          `gorm:"not null" json:"successCount"`
	FailedCount        int                          `gorm:"not null" json:"failedCount"`
	CanceledCount      int                          `gorm:"not null;default:0" json:"canceledCount"`
	CompletedCount     int                          `gorm:"not null" json:"completedCount"`
	Status             ManualBackfillBatchStatus    `gorm:"type:varchar(16);index;not null" json:"status"`
	ErrorSummary       string                       `gorm:"type:text;not null;default:''" json:"errorSummary,omitempty"`
	StartedAt          *time.Time                   `json:"startedAt,omitempty"`
	FinishedAt         *time.Time                   `json:"finishedAt,omitempty"`
	CreatedAt          time.Time                    `gorm:"index;not null" json:"createdAt"`
	UpdatedAt          time.Time                    `gorm:"index;not null" json:"updatedAt"`
}

func (ManualBackfillBatch) TableName() string {
	return "manual_backfill_batches"
}

type ManualBackfillInstance struct {
	ID               string                       `gorm:"primaryKey;type:varchar(64)" json:"id"`
	BatchID          string                       `gorm:"type:varchar(64);index;not null;uniqueIndex:idx_manual_backfill_instance_sequence" json:"batchId"`
	TenantID         string                       `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope    ResourceScope                `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	Sequence         int                          `gorm:"not null;uniqueIndex:idx_manual_backfill_instance_sequence" json:"sequence"`
	ExecutionKey     string                       `gorm:"type:varchar(128);uniqueIndex;not null" json:"executionKey"`
	PartitionValue   string                       `gorm:"type:varchar(64);not null" json:"partitionValue"`
	RuntimeVariables map[string]string            `gorm:"type:jsonb;serializer:json" json:"runtimeVariables"`
	Status           ManualBackfillInstanceStatus `gorm:"type:varchar(16);index;not null" json:"status"`
	CloneJobID       string                       `gorm:"type:varchar(64);index;not null;default:''" json:"cloneJobId,omitempty"`
	CloneDAGID       string                       `gorm:"type:varchar(64);index;not null;default:''" json:"cloneDagId,omitempty"`
	JobRunID         string                       `gorm:"type:varchar(64);index;not null;default:''" json:"jobRunId,omitempty"`
	DAGRunID         string                       `gorm:"type:varchar(64);index;not null;default:''" json:"dagRunId,omitempty"`
	Attempt          int                          `gorm:"not null;default:0" json:"attempt"`
	ClaimToken       string                       `gorm:"type:varchar(64);index;not null;default:''" json:"-"`
	ClaimUntil       *time.Time                   `gorm:"index" json:"-"`
	NextPollAt       *time.Time                   `gorm:"index" json:"-"`
	ErrorSummary     string                       `gorm:"type:text;not null;default:''" json:"errorSummary,omitempty"`
	StartedAt        *time.Time                   `json:"startedAt,omitempty"`
	FinishedAt       *time.Time                   `json:"finishedAt,omitempty"`
	CreatedAt        time.Time                    `gorm:"not null" json:"createdAt"`
	UpdatedAt        time.Time                    `gorm:"index;not null" json:"updatedAt"`
}

func (ManualBackfillInstance) TableName() string {
	return "manual_backfill_instances"
}
