package domain

import "time"

type BackfillSensorStatus string

const (
	BackfillSensorStatusActive BackfillSensorStatus = "active"
	BackfillSensorStatusPaused BackfillSensorStatus = "paused"
	BackfillSensorStatusError  BackfillSensorStatus = "error"
)

type BackfillSensorRangeType string

const (
	BackfillSensorRangeRecentWindows BackfillSensorRangeType = "recent_windows"
	BackfillSensorRangeSpecificTimes BackfillSensorRangeType = "specific_times"
	BackfillSensorRangeTimeRange     BackfillSensorRangeType = "time_range"
)

type BackfillSensorTriggerType string

const (
	BackfillSensorTriggerJob BackfillSensorTriggerType = "job"
	BackfillSensorTriggerDAG BackfillSensorTriggerType = "dag"
)

type BackfillSensorGranularity string

const (
	BackfillSensorGranularityMonth BackfillSensorGranularity = "month"
	BackfillSensorGranularityDay   BackfillSensorGranularity = "day"
	BackfillSensorGranularityHour  BackfillSensorGranularity = "hour"
)

type BackfillSensorIntervalUnit string

const (
	BackfillSensorIntervalHour  BackfillSensorIntervalUnit = "hour"
	BackfillSensorIntervalDay   BackfillSensorIntervalUnit = "day"
	BackfillSensorIntervalMonth BackfillSensorIntervalUnit = "month"
)

type BackfillSensorStrategy string

const (
	BackfillSensorStrategyPartition BackfillSensorStrategy = "partition"
	BackfillSensorStrategyDataFiles BackfillSensorStrategy = "data_files"
)

type BackfillSensorEventStatus string

const (
	BackfillSensorEventStatusPending   BackfillSensorEventStatus = "pending"
	BackfillSensorEventStatusTriggered BackfillSensorEventStatus = "triggered"
	BackfillSensorEventStatusSkipped   BackfillSensorEventStatus = "skipped"
	BackfillSensorEventStatusFailed    BackfillSensorEventStatus = "failed"
)

type BackfillSensorTriggerRunStatus string

const (
	BackfillSensorTriggerRunStatusSuccess BackfillSensorTriggerRunStatus = "success"
	BackfillSensorTriggerRunStatusFailed  BackfillSensorTriggerRunStatus = "failed"
)

type BackfillSensorRule struct {
	ID                  string                     `gorm:"primaryKey;type:varchar(64)" json:"id"`
	TenantID            string                     `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope       ResourceScope              `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	CreatedBy           string                     `gorm:"type:varchar(64);index;default:''" json:"createdBy"`
	Version             int                        `gorm:"not null;default:1" json:"-"`
	Name                string                     `gorm:"type:varchar(128);not null" json:"name"`
	Catalog             string                     `gorm:"type:varchar(128);not null;default:lakehouse" json:"catalog"`
	DatabaseName        string                     `gorm:"type:varchar(128);index;not null" json:"databaseName"`
	Table               string                     `gorm:"column:table_name;type:varchar(128);index;not null" json:"tableName"`
	TimeField           string                     `gorm:"type:varchar(128);not null" json:"timeField"`
	Granularity         BackfillSensorGranularity  `gorm:"type:varchar(16);not null" json:"granularity"`
	Strategy            BackfillSensorStrategy     `gorm:"type:varchar(32);not null" json:"strategy"`
	IsTimePartitionKey  bool                       `gorm:"not null;default:false" json:"isTimePartitionKey"`
	PartitionTransform  string                     `gorm:"type:varchar(32);not null;default:''" json:"partitionTransform"`
	RangeType           BackfillSensorRangeType    `gorm:"type:varchar(32);not null" json:"rangeType"`
	RecentWindowCount   int                        `gorm:"not null;default:3" json:"recentWindowCount"`
	SpecificTimeValues  []string                   `gorm:"type:jsonb;serializer:json" json:"specificTimeValues,omitempty"`
	TimeRangeStart      string                     `gorm:"type:varchar(64);not null;default:''" json:"timeRangeStart,omitempty"`
	TimeRangeEnd        string                     `gorm:"type:varchar(64);not null;default:''" json:"timeRangeEnd,omitempty"`
	TriggerType         BackfillSensorTriggerType  `gorm:"type:varchar(16);not null" json:"triggerType"`
	TriggerTargetID     string                     `gorm:"type:varchar(64);not null" json:"triggerTargetId"`
	TriggerTargetName   string                     `gorm:"type:varchar(128);not null" json:"triggerTargetName"`
	Status              BackfillSensorStatus       `gorm:"type:varchar(16);not null;default:paused" json:"status"`
	ScanClaimToken      string                     `gorm:"type:varchar(64);not null;default:'';index" json:"-"`
	ScanClaimUntil      *time.Time                 `json:"-"`
	LastScanAt          *time.Time                 `json:"lastScanAt,omitempty"`
	LastEventAt         *time.Time                 `json:"lastEventAt,omitempty"`
	LastResult          string                     `gorm:"type:text;not null;default:''" json:"lastResult"`
	EventCount          int64                      `gorm:"not null;default:0" json:"eventCount"`
	ScanIntervalValue   int                        `gorm:"not null;default:1" json:"scanIntervalValue"`
	ScanIntervalUnit    BackfillSensorIntervalUnit `gorm:"type:varchar(16);not null;default:hour" json:"scanIntervalUnit"`
	ScanIntervalSeconds int                        `gorm:"not null;default:3600" json:"scanIntervalSeconds"`
	CreatedAt           time.Time                  `json:"createdAt"`
	UpdatedAt           time.Time                  `json:"updatedAt"`
}

func (BackfillSensorRule) TableName() string {
	return "sensor_rules"
}

type BackfillSensorEvent struct {
	ID                string                    `gorm:"primaryKey;type:varchar(64)" json:"id"`
	SensorID          string                    `gorm:"type:varchar(64);index;not null;uniqueIndex:idx_sensor_event_dedupe" json:"sensorId"`
	RuleVersion       int                       `gorm:"not null;default:1;uniqueIndex:idx_sensor_event_dedupe" json:"-"`
	TenantID          string                    `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope     ResourceScope             `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	Catalog           string                    `gorm:"type:varchar(128);not null;default:lakehouse" json:"catalog"`
	DatabaseName      string                    `gorm:"type:varchar(128);not null" json:"databaseName"`
	Table             string                    `gorm:"column:table_name;type:varchar(128);not null" json:"tableName"`
	TimeField         string                    `gorm:"type:varchar(128);not null" json:"timeField"`
	Granularity       BackfillSensorGranularity `gorm:"type:varchar(16);not null" json:"granularity"`
	TimeBucketValue   string                    `gorm:"type:varchar(64);not null;uniqueIndex:idx_sensor_event_dedupe" json:"timeBucketValue"`
	SnapshotID        string                    `gorm:"type:varchar(64);not null;default:'';uniqueIndex:idx_sensor_event_dedupe" json:"snapshotId"`
	Operation         string                    `gorm:"type:varchar(32);not null;default:''" json:"operation"`
	TriggerType       BackfillSensorTriggerType `gorm:"type:varchar(16);not null" json:"triggerType"`
	TriggerTargetID   string                    `gorm:"type:varchar(64);not null" json:"triggerTargetId"`
	TriggerTargetName string                    `gorm:"type:varchar(128);not null" json:"triggerTargetName"`
	Status            BackfillSensorEventStatus `gorm:"type:varchar(16);not null" json:"status"`
	RunID             string                    `gorm:"type:varchar(64);not null;default:''" json:"runId"`
	Summary           string                    `gorm:"type:text;not null;default:''" json:"summary"`
	RuntimeVariables  map[string]string         `gorm:"type:jsonb;serializer:json" json:"runtimeVariables,omitempty"`
	HappenedAt        time.Time                 `gorm:"index;not null" json:"happenedAt"`
	CreatedAt         time.Time                 `json:"createdAt"`
	UpdatedAt         time.Time                 `json:"updatedAt"`
}

func (BackfillSensorEvent) TableName() string {
	return "sensor_events"
}

type BackfillSensorOffset struct {
	SensorID         string        `gorm:"primaryKey;type:varchar(64)" json:"sensorId"`
	RuleVersion      int           `gorm:"not null;default:1" json:"-"`
	TenantID         string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope    ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	Catalog          string        `gorm:"type:varchar(128);not null;default:lakehouse" json:"catalog"`
	DatabaseName     string        `gorm:"type:varchar(128);not null" json:"databaseName"`
	Table            string        `gorm:"column:table_name;type:varchar(128);not null" json:"tableName"`
	LastSnapshotID   string        `gorm:"type:varchar(64);not null;default:''" json:"lastSnapshotId"`
	LastSnapshotAt   *time.Time    `json:"lastSnapshotAt,omitempty"`
	LastScannedAt    *time.Time    `json:"lastScannedAt,omitempty"`
	LastSuccessfulAt *time.Time    `json:"lastSuccessfulAt,omitempty"`
	LastError        string        `gorm:"type:text;not null;default:''" json:"lastError"`
	CreatedAt        time.Time     `json:"createdAt"`
	UpdatedAt        time.Time     `json:"updatedAt"`
}

func (BackfillSensorOffset) TableName() string {
	return "sensor_offsets"
}

type BackfillSensorTriggerRun struct {
	ID                string                         `gorm:"primaryKey;type:varchar(64)" json:"id"`
	SensorID          string                         `gorm:"type:varchar(64);index;not null" json:"sensorId"`
	EventID           string                         `gorm:"type:varchar(64);index;not null" json:"eventId"`
	RuleVersion       int                            `gorm:"not null;default:1" json:"-"`
	TenantID          string                         `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope     ResourceScope                  `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	TriggerType       BackfillSensorTriggerType      `gorm:"type:varchar(16);not null" json:"triggerType"`
	TriggerTargetID   string                         `gorm:"type:varchar(64);not null" json:"triggerTargetId"`
	TriggerTargetName string                         `gorm:"type:varchar(128);not null" json:"triggerTargetName"`
	ExternalRunID     string                         `gorm:"type:varchar(64);not null;default:''" json:"externalRunId"`
	Status            BackfillSensorTriggerRunStatus `gorm:"type:varchar(16);not null" json:"status"`
	Summary           string                         `gorm:"type:text;not null;default:''" json:"summary"`
	TriggeredAt       time.Time                      `gorm:"not null" json:"triggeredAt"`
	FinishedAt        *time.Time                     `json:"finishedAt,omitempty"`
	CreatedAt         time.Time                      `json:"createdAt"`
	UpdatedAt         time.Time                      `json:"updatedAt"`
}

func (BackfillSensorTriggerRun) TableName() string {
	return "sensor_trigger_runs"
}
