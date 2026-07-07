package domain

import "time"

type JobAccelerationEngineMode string

const (
	JobAccelerationEngineModeMergeTree          JobAccelerationEngineMode = "merge_tree"
	JobAccelerationEngineModeReplacingMergeTree JobAccelerationEngineMode = "replacing_merge_tree"
)

type JobAccelerationState string

const (
	JobAccelerationStateUnknown  JobAccelerationState = "unknown"
	JobAccelerationStatePending  JobAccelerationState = "pending"
	JobAccelerationStateRunning  JobAccelerationState = "running"
	JobAccelerationStateHealthy  JobAccelerationState = "healthy"
	JobAccelerationStateFailed   JobAccelerationState = "failed"
	JobAccelerationStateDisabled JobAccelerationState = "disabled"
)

type JobAccelerationConfig struct {
	JobID               string                    `gorm:"primaryKey;type:varchar(64)" json:"jobId"`
	TenantID            string                    `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope       ResourceScope             `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	CreatedBy           string                    `gorm:"type:varchar(64);index;not null;default:''" json:"createdBy"`
	Catalog             string                    `gorm:"type:varchar(64);not null;default:lakehouse" json:"catalog"`
	DatabaseName        string                    `gorm:"type:varchar(128);not null;default:''" json:"databaseName"`
	Table               string                    `gorm:"column:table_name;type:varchar(128);not null;default:''" json:"tableName"`
	Enabled             bool                      `gorm:"not null;default:false" json:"enabled"`
	TargetSourceID      string                    `gorm:"type:varchar(64);index;not null;default:''" json:"targetSourceId"`
	TargetCluster       string                    `gorm:"type:varchar(128);not null;default:''" json:"targetCluster"`
	EngineMode          JobAccelerationEngineMode `gorm:"type:varchar(32);not null;default:merge_tree" json:"engineMode"`
	VersionField        string                    `gorm:"type:varchar(128);not null;default:''" json:"versionField,omitempty"`
	PartitionEnabled    bool                      `gorm:"not null;default:false" json:"partitionEnabled"`
	PartitionExpression string                    `gorm:"type:text;not null;default:''" json:"partitionExpression,omitempty"`
	TTLDays             int                       `gorm:"not null;default:0" json:"ttlDays"`
	CreatedAt           time.Time                 `json:"createdAt"`
	UpdatedAt           time.Time                 `json:"updatedAt"`
}

func (JobAccelerationConfig) TableName() string {
	return "job_acceleration_configs"
}

type JobAccelerationRun struct {
	ID           string               `json:"id"`
	Label        string               `json:"label,omitempty"`
	State        JobAccelerationState `json:"state"`
	FinishedAt   *time.Time           `json:"finishedAt,omitempty"`
	SnapshotID   string               `json:"snapshotId,omitempty"`
	RowsSynced   int64                `json:"rowsSynced,omitempty"`
	LagSeconds   int64                `json:"lagSeconds,omitempty"`
	ErrorSummary string               `json:"errorSummary,omitempty"`
}

type JobAccelerationStatus struct {
	JobID             string               `gorm:"primaryKey;type:varchar(64)" json:"jobId"`
	TenantID          string               `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope     ResourceScope        `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	Catalog           string               `gorm:"type:varchar(64);not null;default:lakehouse" json:"catalog"`
	DatabaseName      string               `gorm:"type:varchar(128);not null;default:''" json:"databaseName"`
	Table             string               `gorm:"column:table_name;type:varchar(128);not null;default:''" json:"tableName"`
	Enabled           bool                 `gorm:"not null;default:false" json:"enabled"`
	State             JobAccelerationState `gorm:"type:varchar(32);index;not null;default:unknown" json:"state"`
	StatusMessage     string               `gorm:"type:text;not null;default:''" json:"statusMessage,omitempty"`
	LastSyncAt        *time.Time           `json:"lastSyncAt,omitempty"`
	LastSnapshotID    string               `gorm:"type:varchar(128);not null;default:''" json:"lastSnapshotId,omitempty"`
	PendingSnapshotID string               `gorm:"type:varchar(128);not null;default:''" json:"pendingSnapshotId,omitempty"`
	LagSeconds        int64                `gorm:"not null;default:0" json:"lagSeconds"`
	LastRunID         string               `gorm:"type:varchar(64);not null;default:''" json:"lastRunId,omitempty"`
	LastRunStatus     JobRunStatus         `gorm:"type:varchar(32);not null;default:''" json:"lastRunStatus,omitempty"`
	LastRowsSynced    int64                `gorm:"not null;default:0" json:"lastRowsSynced"`
	LastError         string               `gorm:"type:text;not null;default:''" json:"lastError,omitempty"`
	RecentRuns        []JobAccelerationRun `gorm:"type:jsonb;serializer:json" json:"recentRuns,omitempty"`
	CreatedAt         time.Time            `json:"createdAt"`
	UpdatedAt         time.Time            `json:"updatedAt"`
}

func (JobAccelerationStatus) TableName() string {
	return "job_acceleration_statuses"
}
