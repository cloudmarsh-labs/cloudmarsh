package domain

import "time"

type SourceType string

const (
	SourceTypeMySQL      SourceType = "mysql"
	SourceTypePostgreSQL SourceType = "postgresql"
	SourceTypeKafka      SourceType = "kafka"
	SourceTypeClickHouse SourceType = "clickhouse"
	SourceTypeExcel      SourceType = "excel"
	SourceTypeMongoDB    SourceType = "mongodb"
	SourceTypeDoris      SourceType = "doris"
	SourceTypePaimon     SourceType = "paimon"
)

const PlatformTenantID = "tenant-platform"

type GlobalRole string

const (
	GlobalRoleUser       GlobalRole = "user"
	GlobalRoleSuperAdmin GlobalRole = "super_admin"
)

type TenantRole string

const (
	TenantRoleAdmin  TenantRole = "admin"
	TenantRoleMember TenantRole = "member"
)

type ResourceScope string

const (
	ResourceScopePlatformInternal ResourceScope = "platform_internal"
	ResourceScopeTenantPrivate    ResourceScope = "tenant_private"
)

type ClickHouseProtocol string

const (
	ClickHouseProtocolHTTP   ClickHouseProtocol = "http"
	ClickHouseProtocolHTTPS  ClickHouseProtocol = "https"
	ClickHouseProtocolNative ClickHouseProtocol = "native"
)

type KafkaSecurityProtocol string

const (
	KafkaSecurityProtocolPlaintext     KafkaSecurityProtocol = "PLAINTEXT"
	KafkaSecurityProtocolSSL           KafkaSecurityProtocol = "SSL"
	KafkaSecurityProtocolSASLPlaintext KafkaSecurityProtocol = "SASL_PLAINTEXT"
	KafkaSecurityProtocolSASLSSL       KafkaSecurityProtocol = "SASL_SSL"
)

type SyncMode string

const (
	SyncModeOverwrite   SyncMode = "overwrite"
	SyncModeIncremental SyncMode = "incremental"
	SyncModeCDC         SyncMode = "cdc"
)

type SQLMode string

const (
	SQLModeTemplate SQLMode = "template"
	SQLModeCustom   SQLMode = "custom"
)

type JobType string

const (
	JobTypeSQLSync      JobType = "sql_sync"
	JobTypeCDCYAML      JobType = "cdc_yaml"
	JobTypeAcceleration JobType = "acceleration"
	JobTypeDorisSync    JobType = "doris_sync"
)

const LakehouseSourceID = "__lakehouse__"

type JobStatus string

const (
	JobStatusDraft     JobStatus = "draft"
	JobStatusPublished JobStatus = "published"
	JobStatusPaused    JobStatus = "paused"
)

type JobRunStatus string

const (
	JobRunStatusDeploying JobRunStatus = "deploying"
	JobRunStatusRunning   JobRunStatus = "running"
	JobRunStatusSuccess   JobRunStatus = "success"
	JobRunStatusFailed    JobRunStatus = "failed"
	JobRunStatusCanceled  JobRunStatus = "canceled"
	JobRunStatusOffline   JobRunStatus = "offline"
)

type AppUser struct {
	ID                  string     `gorm:"primaryKey;type:varchar(64)" json:"id"`
	Username            string     `gorm:"type:varchar(64);uniqueIndex;not null" json:"username"`
	DisplayName         string     `gorm:"type:varchar(128);not null" json:"displayName"`
	GlobalRole          GlobalRole `gorm:"type:varchar(32);not null;default:user" json:"globalRole"`
	PasswordHash        string     `gorm:"type:text;not null" json:"-"`
	LastLoginAt         *time.Time `gorm:"index" json:"lastLoginAt,omitempty"`
	SessionNeverExpires bool       `gorm:"not null;default:false" json:"sessionNeverExpires"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
}

type Tenant struct {
	ID          string    `gorm:"primaryKey;type:varchar(64)" json:"id"`
	Code        string    `gorm:"type:varchar(64);uniqueIndex;not null" json:"code"`
	Name        string    `gorm:"type:varchar(128);not null" json:"name"`
	Description string    `gorm:"type:text" json:"description"`
	BuiltIn     bool      `gorm:"not null;default:false" json:"builtIn"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type UserTenantMembership struct {
	ID        string     `gorm:"primaryKey;type:varchar(64)" json:"id"`
	UserID    string     `gorm:"type:varchar(64);index;not null" json:"userId"`
	TenantID  string     `gorm:"type:varchar(64);index;not null" json:"tenantId"`
	Role      TenantRole `gorm:"type:varchar(32);not null;default:member" json:"role"`
	CreatedAt time.Time  `json:"createdAt"`
	UpdatedAt time.Time  `json:"updatedAt"`
}

type DataPermissionAction string

const (
	DataPermissionActionSelect DataPermissionAction = "select"
	DataPermissionActionInsert DataPermissionAction = "insert"
	DataPermissionActionUpdate DataPermissionAction = "update"
	DataPermissionActionDelete DataPermissionAction = "delete"
	DataPermissionActionDrop   DataPermissionAction = "drop"
)

type DataPermissionRule struct {
	ID                string                     `json:"id"`
	Database          string                     `json:"database"`
	Table             string                     `json:"table"`
	Actions           []DataPermissionAction     `json:"actions"`
	Columns           []DataPermissionColumn     `json:"columns,omitempty"`
	Filter            string                     `json:"filter,omitempty"`
	FilterEnvironment *DataPermissionEnvironment `json:"filterEnvironment,omitempty"`
}

// DataPermissionColumn maps to Trino's native table-rule column constraint.
// Allow is a pointer so an explicit false (hidden column) survives JSON
// serialization while an omitted value keeps Trino's default behavior.
type DataPermissionColumn struct {
	Name            string                     `json:"name"`
	Allow           *bool                      `json:"allow,omitempty"`
	Mask            string                     `json:"mask,omitempty"`
	MaskEnvironment *DataPermissionEnvironment `json:"maskEnvironment,omitempty"`
}

type DataPermissionEnvironment struct {
	User string `json:"user,omitempty"`
}

type PermissionGroup struct {
	ID          string               `gorm:"primaryKey;type:varchar(64)" json:"id"`
	TenantID    string               `gorm:"type:varchar(64);index;not null;uniqueIndex:idx_permission_group_tenant_name" json:"tenantId"`
	CreatedBy   string               `gorm:"type:varchar(64);index;default:''" json:"createdBy"`
	Name        string               `gorm:"type:varchar(128);not null;uniqueIndex:idx_permission_group_tenant_name" json:"name"`
	Description string               `gorm:"type:text" json:"description"`
	Rules       []DataPermissionRule `gorm:"type:jsonb;serializer:json" json:"rules"`
	MemberCount int                  `gorm:"-" json:"memberCount"`
	CreatedAt   time.Time            `json:"createdAt"`
	UpdatedAt   time.Time            `json:"updatedAt"`
}

type UserPermissionGroup struct {
	ID                string    `gorm:"primaryKey;type:varchar(64)" json:"id"`
	UserID            string    `gorm:"type:varchar(64);index;not null;uniqueIndex:idx_user_permission_group" json:"userId"`
	PermissionGroupID string    `gorm:"type:varchar(64);index;not null;uniqueIndex:idx_user_permission_group" json:"permissionGroupId"`
	TenantID          string    `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type SourceInstance struct {
	ID            string        `gorm:"primaryKey;type:varchar(64)" json:"id"`
	TenantID      string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	CreatedBy     string        `gorm:"type:varchar(64);index;default:''" json:"createdBy"`
	Name          string        `gorm:"type:varchar(128);not null" json:"name"`
	Type          SourceType    `gorm:"type:varchar(32);index;not null" json:"type"`
	Protocol      string        `gorm:"type:varchar(32)" json:"protocol,omitempty"`
	Host          string        `gorm:"type:text;not null" json:"host"`
	Port          int           `gorm:"not null" json:"port"`
	// Doris exposes MySQL SQL and HTTP Stream Load through different ports.
	// Keep them separate so saving the SQL connection port cannot break loads.
	StreamLoadHTTPPort  int        `gorm:"not null;default:0" json:"streamLoadHttpPort"`
	DatabaseName        string     `gorm:"type:varchar(128);not null" json:"databaseName"`
	DiscoveredDatabases []string   `gorm:"type:jsonb;serializer:json" json:"-"`
	Databases           []string   `gorm:"-" json:"databases,omitempty"`
	Username            string     `gorm:"type:varchar(128);not null" json:"username,omitempty"`
	Password            string     `gorm:"type:text;not null" json:"-"`
	Brokers             string     `gorm:"type:text" json:"brokers,omitempty"`
	Topic               string     `gorm:"type:varchar(255)" json:"topic,omitempty"`
	ConsumerGroup       string     `gorm:"type:varchar(255)" json:"consumerGroup,omitempty"`
	SecurityProtocol    string     `gorm:"type:varchar(32)" json:"securityProtocol,omitempty"`
	ConnectionOptions   string     `gorm:"type:text" json:"connectionOptions,omitempty"`
	Status              string     `gorm:"type:varchar(32);not null" json:"status"`
	LastTestedAt        *time.Time `json:"lastTestedAt,omitempty"`
	CreatedAt           time.Time  `json:"createdAt"`
	UpdatedAt           time.Time  `json:"updatedAt"`
}

type SourceColumn struct {
	Name         string `json:"name"`
	DataType     string `json:"dataType"`
	Nullable     bool   `json:"nullable"`
	IsPrimaryKey bool   `json:"isPrimaryKey"`
	Comment      string `json:"comment,omitempty"`
}

type SourceIndex struct {
	Name    string   `json:"name"`
	Type    string   `json:"type"`
	Columns []string `json:"columns"`
	Unique  bool     `json:"unique"`
}

type SourceTable struct {
	ID                 string         `gorm:"primaryKey;type:varchar(64)" json:"id"`
	SourceID           string         `gorm:"type:varchar(64);index;not null" json:"sourceId"`
	TenantID           string         `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope      ResourceScope  `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	CreatedBy          string         `gorm:"type:varchar(64);index;default:''" json:"createdBy"`
	DatabaseName       string         `gorm:"type:varchar(128);not null" json:"databaseName"`
	TableName          string         `gorm:"type:varchar(128);index;not null" json:"tableName"`
	PrimaryKey         string         `gorm:"type:text" json:"primaryKey"`
	UpdateColumn       string         `gorm:"type:varchar(128)" json:"updateColumn"`
	Columns            []SourceColumn `gorm:"type:jsonb;serializer:json" json:"columns"`
	Indexes            []SourceIndex  `gorm:"type:jsonb;serializer:json" json:"indexes"`
	LastDiscoveredAt   time.Time      `json:"lastDiscoveredAt"`
	ExcelRows          [][]string     `gorm:"-" json:"-"`
	ExcelStagingURI    string         `gorm:"-" json:"-"`
	ExcelStagingFormat string         `gorm:"-" json:"-"`
	CreatedAt          time.Time      `json:"createdAt"`
	UpdatedAt          time.Time      `json:"updatedAt"`
}

type ExcelSheetData struct {
	ID            string        `gorm:"primaryKey;type:varchar(64)" json:"id"`
	SourceID      string        `gorm:"type:varchar(64);index;not null" json:"sourceId"`
	TableID       string        `gorm:"type:varchar(64);index;not null" json:"tableId"`
	TenantID      string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	CreatedBy     string        `gorm:"type:varchar(64);index;default:''" json:"createdBy"`
	FileName      string        `gorm:"type:varchar(255);not null" json:"fileName"`
	SheetName     string        `gorm:"type:varchar(128);not null" json:"sheetName"`
	Rows          [][]string    `gorm:"type:jsonb;serializer:json" json:"rows"`
	StagingURI    string        `gorm:"type:text" json:"stagingUri"`
	StagingFormat string        `gorm:"type:varchar(32)" json:"stagingFormat"`
	CreatedAt     time.Time     `json:"createdAt"`
	UpdatedAt     time.Time     `json:"updatedAt"`
}

type ScheduleSpec struct {
	Enabled bool   `json:"enabled"`
	Cron    string `json:"cron"`
}

type IncrementalLogic string

const (
	IncrementalLogicAnd IncrementalLogic = "AND"
	IncrementalLogicOr  IncrementalLogic = "OR"
)

type IncrementalCondition struct {
	Field string           `json:"field"`
	Logic IncrementalLogic `json:"logic,omitempty"`
}

type IncrementalConfig struct {
	Enabled     bool                   `json:"enabled"`
	Conditions  []IncrementalCondition `json:"conditions"`
	Cursor      []string               `json:"cursor,omitempty"`
	CursorRunID string                 `json:"cursorRunId,omitempty"`
}

type DAGStatus string

const (
	DAGStatusDraft  DAGStatus = "draft"
	DAGStatusActive DAGStatus = "active"
	DAGStatusPaused DAGStatus = "paused"
)

type DAGRunStatus string

const (
	DAGRunStatusPending  DAGRunStatus = "pending"
	DAGRunStatusRunning  DAGRunStatus = "running"
	DAGRunStatusSuccess  DAGRunStatus = "success"
	DAGRunStatusFailed   DAGRunStatus = "failed"
	DAGRunStatusCanceled DAGRunStatus = "canceled"
)

type DAGNodeRunStatus string

const (
	DAGNodeRunStatusPending  DAGNodeRunStatus = "pending"
	DAGNodeRunStatusRunning  DAGNodeRunStatus = "running"
	DAGNodeRunStatusSuccess  DAGNodeRunStatus = "success"
	DAGNodeRunStatusBypassed DAGNodeRunStatus = "bypassed"
	DAGNodeRunStatusFailed   DAGNodeRunStatus = "failed"
	DAGNodeRunStatusSkipped  DAGNodeRunStatus = "skipped"
)

type ResourceSpec struct {
	JobManagerCPU       string `json:"jobManagerCpu"`
	JobManagerMemory    string `json:"jobManagerMemory"`
	TaskManagerCPU      string `json:"taskManagerCpu"`
	TaskManagerMemory   string `json:"taskManagerMemory"`
	TaskManagerReplicas int    `json:"taskManagerReplicas"`
	Parallelism         int    `json:"parallelism"`
}

type ClickHouseSinkConfig struct {
	ColumnsSQL string `json:"columnsSql"`
}

// DorisSyncEndpoint is one independently refreshed source-to-target mapping in
// a Doris task. A nil endpoint list keeps the original single-table behavior.
type DorisSyncEndpoint struct {
	Name             string `json:"name,omitempty"`
	SourceCatalog    string `json:"sourceCatalog"`
	SourceDatabase   string `json:"sourceDatabase"`
	SourceTable      string `json:"sourceTable"`
	IncrementalField string `json:"incrementalField,omitempty"`
	ColumnsSQL       string `json:"columnsSql"`
}

type DorisSinkConfig struct {
	FENodes                 string              `json:"feNodes,omitempty"`
	Username                string              `json:"username,omitempty"`
	Password                string              `json:"-"`
	SourcePasswordDigest    string              `json:"-"`
	SecretName              string              `json:"secretName,omitempty"`
	ColumnsSQL              string              `json:"columnsSql,omitempty"`
	IncrementalField        string              `json:"incrementalField,omitempty"`
	LookbackHours           int                 `json:"lookbackHours,omitempty"`
	ScheduleHours           int                 `json:"scheduleHours,omitempty"`
	CompletionMarginMinutes int                 `json:"completionMarginMinutes,omitempty"`
	Endpoints               []DorisSyncEndpoint `gorm:"type:jsonb;serializer:json" json:"endpoints,omitempty"`
	MultiEndpointEnabled    bool                `gorm:"not null;default:false" json:"multiEndpointEnabled,omitempty"`
}

type CDCStartupMode string

const (
	CDCStartupModeInitial        CDCStartupMode = "initial"
	CDCStartupModeEarliestOffset CDCStartupMode = "earliest-offset"
	CDCStartupModeLatestOffset   CDCStartupMode = "latest-offset"
	CDCStartupModeSpecificOffset CDCStartupMode = "specific-offset"
	CDCStartupModeTimestamp      CDCStartupMode = "timestamp"
)

type CDCUpgradeMode string

const (
	CDCUpgradeModeSavepoint CDCUpgradeMode = "savepoint"
	CDCUpgradeModeLastState CDCUpgradeMode = "last-state"
	CDCUpgradeModeStateless CDCUpgradeMode = "stateless"
)

// KafkaField describes one field in a Kafka JSON message. Kafka tasks require
// an explicit schema because a topic does not expose relational column metadata.
type KafkaField struct {
	Name         string `json:"name"`
	DataType     string `json:"dataType"`
	Nullable     bool   `json:"nullable"`
	IsPrimaryKey bool   `json:"isPrimaryKey,omitempty"`
	Comment      string `json:"comment,omitempty"`
}

// KafkaJobConfig is persisted inside the existing CDC JSONB payload so Kafka
// tasks do not require a new table or database migration.
type KafkaJobConfig struct {
	ConsumerGroup string       `json:"consumerGroup,omitempty"`
	StartupMode   string       `json:"startupMode,omitempty"`
	JSONSchema    string       `json:"jsonSchema,omitempty"`
	Fields        []KafkaField `json:"fields,omitempty"`
}

type CDCConfig struct {
	Enabled                bool                    `json:"enabled"`
	StartupMode            CDCStartupMode          `json:"startupMode"`
	StartupTimestampMillis string                  `json:"startupTimestampMillis,omitempty"`
	StartupOffsetFile      string                  `json:"startupOffsetFile,omitempty"`
	StartupOffsetPos       string                  `json:"startupOffsetPos,omitempty"`
	ServerID               string                  `json:"serverId,omitempty"`
	ServerTimeZone         string                  `json:"serverTimeZone,omitempty"`
	UpgradeMode            CDCUpgradeMode          `json:"upgradeMode,omitempty"`
	Kafka                  *KafkaJobConfig         `json:"kafka,omitempty"`
	TableTransforms        []CDCYAMLTableTransform `json:"tableTransforms,omitempty"`
}

type CDCYAMLRouteMode string

const (
	CDCYAMLRouteSameName       CDCYAMLRouteMode = "same-name"
	CDCYAMLRouteDatabasePrefix CDCYAMLRouteMode = "database-prefix"
	CDCYAMLRouteCustom         CDCYAMLRouteMode = "custom"
)

type CDCYAMLSchemaEvolution string

const (
	CDCYAMLSchemaEvolutionLenient   CDCYAMLSchemaEvolution = "lenient"
	CDCYAMLSchemaEvolutionEvolve    CDCYAMLSchemaEvolution = "evolve"
	CDCYAMLSchemaEvolutionTryEvolve CDCYAMLSchemaEvolution = "try_evolve"
	CDCYAMLSchemaEvolutionException CDCYAMLSchemaEvolution = "exception"
	CDCYAMLSchemaEvolutionIgnore    CDCYAMLSchemaEvolution = "ignore"
)

type CDCYAMLCaptureScope string

const (
	CDCYAMLCaptureScopeTable    CDCYAMLCaptureScope = "table"
	CDCYAMLCaptureScopeDatabase CDCYAMLCaptureScope = "database"
)

type CDCYAMLJobConfig struct {
	ID                            string                  `gorm:"primaryKey;type:varchar(64)" json:"id"`
	JobID                         string                  `gorm:"type:varchar(64);uniqueIndex;not null" json:"jobId"`
	TenantID                      string                  `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope                 ResourceScope           `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	SourceTableIDs                []string                `gorm:"type:jsonb;serializer:json" json:"sourceTableIds"`
	CaptureScope                  CDCYAMLCaptureScope     `gorm:"type:varchar(16);not null;default:table" json:"captureScope"`
	SourceTablePattern            string                  `gorm:"type:text" json:"sourceTablePattern,omitempty"`
	RouteMode                     CDCYAMLRouteMode        `gorm:"type:varchar(32);not null;default:same-name" json:"routeMode"`
	SchemaEvolution               CDCYAMLSchemaEvolution  `gorm:"type:varchar(32);not null;default:lenient" json:"schemaEvolution"`
	IcebergFormatVersion          string                  `gorm:"type:varchar(16);not null;default:2" json:"icebergFormatVersion"`
	CheckpointInterval            string                  `gorm:"type:varchar(32);not null;default:60s" json:"checkpointInterval"`
	ServerID                      string                  `gorm:"type:varchar(32);not null;default:''" json:"serverId"`
	StartupTimestampMillis        string                  `gorm:"type:varchar(32);not null;default:''" json:"startupTimestampMillis,omitempty"`
	TransformFilterEnabled        bool                    `gorm:"not null;default:false" json:"transformFilterEnabled"`
	TransformFilter               string                  `gorm:"type:text" json:"transformFilter,omitempty"`
	TransformPrimaryKeysEnabled   bool                    `gorm:"not null;default:false" json:"transformPrimaryKeysEnabled"`
	TransformPrimaryKeys          []string                `gorm:"type:jsonb;serializer:json" json:"transformPrimaryKeys,omitempty"`
	TransformPartitionKeysEnabled bool                    `gorm:"not null;default:false" json:"transformPartitionKeysEnabled"`
	TransformPartitionKeys        []string                `gorm:"type:jsonb;serializer:json" json:"transformPartitionKeys,omitempty"`
	TransformPartitionExpressions []CDCYAMLPartitionExpr  `gorm:"type:jsonb;serializer:json" json:"transformPartitionExpressions,omitempty"`
	TransformPartitionField       string                  `gorm:"type:varchar(128);not null;default:''" json:"transformPartitionField,omitempty"`
	TransformPartitionSourceField string                  `gorm:"type:varchar(128);not null;default:''" json:"transformPartitionSourceField,omitempty"`
	TableTransforms               []CDCYAMLTableTransform `gorm:"-" json:"tableTransforms,omitempty"`
	CreatedAt                     time.Time               `json:"createdAt"`
	UpdatedAt                     time.Time               `json:"updatedAt"`
}

type CDCYAMLPartitionExpr struct {
	Field      string `json:"field"`
	Expression string `json:"expression"`
}

type CDCYAMLTableTransform struct {
	SourceTableID        string                 `json:"sourceTableId"`
	PrimaryKeys          []string               `json:"primaryKeys,omitempty"`
	PartitionKeys        []string               `json:"partitionKeys,omitempty"`
	PartitionExpressions []CDCYAMLPartitionExpr `json:"partitionExpressions,omitempty"`
	Filter               string                 `json:"filter,omitempty"`
}

type CDCServerIDAllocation struct {
	ID            string        `gorm:"primaryKey;type:varchar(64)" json:"id"`
	JobID         string        `gorm:"type:varchar(64);uniqueIndex;not null" json:"jobId"`
	TenantID      string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	SourceID      string        `gorm:"type:varchar(64);index;not null" json:"sourceId"`
	StartID       int           `gorm:"not null;uniqueIndex" json:"startId"`
	EndID         int           `gorm:"not null;uniqueIndex" json:"endId"`
	CreatedAt     time.Time     `json:"createdAt"`
}

type SyncJob struct {
	ID                      string               `gorm:"primaryKey;type:varchar(64)" json:"id"`
	TenantID                string               `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope           ResourceScope        `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	CreatedBy               string               `gorm:"type:varchar(64);index;default:''" json:"createdBy"`
	JobType                 JobType              `gorm:"type:varchar(32);index;not null;default:sql_sync" json:"jobType"`
	Name                    string               `gorm:"type:varchar(128);index;not null" json:"name"`
	RuntimeName             string               `gorm:"type:varchar(40);index;not null;default:''" json:"runtimeName,omitempty"`
	CloneSourceJobID        string               `gorm:"type:varchar(64);index;not null;default:''" json:"cloneSourceJobId,omitempty"`
	CloneKind               string               `gorm:"type:varchar(32);index;not null;default:''" json:"cloneKind,omitempty"`
	SourceID                string               `gorm:"type:varchar(64);index;not null" json:"sourceId"`
	SourceTableID           string               `gorm:"type:varchar(64);index;not null" json:"sourceTableId"`
	SourceCatalog           string               `gorm:"type:varchar(64);not null;default:''" json:"sourceCatalog"`
	SourceDatabase          string               `gorm:"type:varchar(128);not null;default:''" json:"sourceDatabase"`
	SourceTable             string               `gorm:"type:varchar(128);not null;default:''" json:"sourceTable"`
	TargetSourceID          string               `gorm:"type:varchar(64);index;not null;default:__lakehouse__" json:"targetSourceId"`
	TargetCatalog           string               `gorm:"type:varchar(64);not null" json:"targetCatalog"`
	TargetDatabase          string               `gorm:"type:varchar(128);not null" json:"targetDatabase"`
	TargetTable             string               `gorm:"type:varchar(128);not null" json:"targetTable"`
	TargetHTTPPort          int                  `gorm:"-" json:"targetHttpPort,omitempty"`
	SyncMode                SyncMode             `gorm:"type:varchar(32);not null" json:"syncMode"`
	SQLMode                 SQLMode              `gorm:"type:varchar(32);not null" json:"sqlMode"`
	Status                  JobStatus            `gorm:"type:varchar(32);not null" json:"status"`
	Schedule                ScheduleSpec         `gorm:"type:jsonb;serializer:json" json:"schedule"`
	Resources               ResourceSpec         `gorm:"type:jsonb;serializer:json" json:"resources"`
	ClickHouseSink          ClickHouseSinkConfig `gorm:"type:jsonb;serializer:json" json:"clickHouseSink,omitempty"`
	DorisSink               DorisSinkConfig      `gorm:"type:jsonb;serializer:json" json:"dorisSink,omitempty"`
	Incremental             IncrementalConfig    `gorm:"type:jsonb;serializer:json" json:"incremental"`
	CDC                     CDCConfig            `gorm:"type:jsonb;serializer:json" json:"cdc"`
	Kafka                   *KafkaJobConfig      `gorm:"-" json:"kafka,omitempty"`
	SQLOverride             string               `gorm:"type:text" json:"sqlOverride,omitempty"`
	FlinkDeploymentOverride string               `gorm:"type:text" json:"flinkDeploymentOverride,omitempty"`
	CronJobOverride         string               `gorm:"type:text" json:"cronJobOverride,omitempty"`
	ComponentMetricsEnabled bool                 `gorm:"not null;default:false" json:"componentMetricsEnabled"`
	CDCYAMLConfig           *CDCYAMLJobConfig    `gorm:"foreignKey:JobID;references:ID" json:"cdcYaml,omitempty"`
	LastRun                 *JobRun              `gorm:"-" json:"lastRun,omitempty"`
	CreatedAt               time.Time            `json:"createdAt"`
	UpdatedAt               time.Time            `json:"updatedAt"`
}

type JobRun struct {
	ID                string        `gorm:"primaryKey;type:varchar(64)" json:"id"`
	JobID             string        `gorm:"type:varchar(64);index;not null" json:"jobId"`
	TenantID          string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope     ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	RunKey            string        `gorm:"type:varchar(255);not null;uniqueIndex:idx_job_run_key" json:"runKey"`
	Status            JobRunStatus  `gorm:"type:varchar(32);not null" json:"status"`
	TriggeredAt       time.Time     `json:"triggeredAt"`
	StartedAt         *time.Time    `json:"startedAt,omitempty"`
	FinishedAt        *time.Time    `json:"finishedAt,omitempty"`
	FlinkJobID        string        `gorm:"type:varchar(128)" json:"flinkJobId,omitempty"`
	FlinkJobName      string        `gorm:"type:varchar(255)" json:"flinkJobName,omitempty"`
	KubernetesJobName string        `gorm:"type:varchar(255)" json:"kubernetesJobName,omitempty"`
	ErrorSummary      string        `gorm:"type:text" json:"errorSummary,omitempty"`
	Events            []JobRunEvent `gorm:"-" json:"events,omitempty"`
	CreatedAt         time.Time     `json:"createdAt"`
	UpdatedAt         time.Time     `json:"updatedAt"`
}

type JobRunEvent struct {
	ID                string        `gorm:"primaryKey;type:varchar(64)" json:"id"`
	JobRunID          string        `gorm:"type:varchar(64);index;not null" json:"jobRunId"`
	JobID             string        `gorm:"type:varchar(64);index;not null" json:"jobId"`
	TenantID          string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope     ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	RunKey            string        `gorm:"type:varchar(255);index;not null" json:"runKey"`
	FromStatus        JobRunStatus  `gorm:"type:varchar(32)" json:"fromStatus,omitempty"`
	ToStatus          JobRunStatus  `gorm:"type:varchar(32);not null" json:"toStatus"`
	Source            string        `gorm:"type:varchar(32);index;not null" json:"source"`
	Message           string        `gorm:"type:text" json:"message,omitempty"`
	FlinkJobID        string        `gorm:"type:varchar(128)" json:"flinkJobId,omitempty"`
	FlinkJobName      string        `gorm:"type:varchar(255)" json:"flinkJobName,omitempty"`
	KubernetesJobName string        `gorm:"type:varchar(255)" json:"kubernetesJobName,omitempty"`
	ObservedAt        time.Time     `gorm:"index;not null" json:"observedAt"`
	CreatedAt         time.Time     `json:"createdAt"`
}

type JobRuntimeLog struct {
	JobID           string        `gorm:"primaryKey;type:varchar(64)" json:"jobId"`
	JobRunID        string        `gorm:"type:varchar(64);index;not null" json:"jobRunId"`
	TenantID        string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope   ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	RunStatus       JobRunStatus  `gorm:"type:varchar(32);not null" json:"runStatus"`
	RunTriggeredAt  time.Time     `gorm:"index;not null" json:"runTriggeredAt"`
	FlinkJobID      string        `gorm:"type:varchar(128)" json:"flinkJobId,omitempty"`
	PodName         string        `gorm:"type:varchar(255);not null" json:"podName"`
	Container       string        `gorm:"type:varchar(255);not null" json:"container"`
	Content         []byte        `gorm:"type:bytea;not null" json:"-"`
	ContentEncoding string        `gorm:"type:varchar(32);not null;default:gzip" json:"contentEncoding"`
	SourceBytes     int64         `gorm:"not null;default:0" json:"sourceBytes"`
	StoredBytes     int64         `gorm:"not null;default:0" json:"storedBytes"`
	Truncated       bool          `gorm:"not null;default:false" json:"truncated"`
	CollectedAt     time.Time     `gorm:"index;not null" json:"collectedAt"`
	CreatedAt       time.Time     `json:"createdAt"`
	UpdatedAt       time.Time     `json:"updatedAt"`
}

type JobRunOverview struct {
	RecentRuns  []JobRun  `json:"recentRuns"`
	RefreshedAt time.Time `json:"refreshedAt"`
}

type DAGWorkflow struct {
	ID               string        `gorm:"primaryKey;type:varchar(64)" json:"id"`
	TenantID         string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope    ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	CreatedBy        string        `gorm:"type:varchar(64);index;default:''" json:"createdBy"`
	Name             string        `gorm:"type:varchar(128);index;not null" json:"name"`
	CloneSourceDAGID string        `gorm:"type:varchar(64);index;not null;default:''" json:"cloneSourceDagId,omitempty"`
	CloneKind        string        `gorm:"type:varchar(32);index;not null;default:''" json:"cloneKind,omitempty"`
	Description      string        `gorm:"type:text" json:"description"`
	Status           DAGStatus     `gorm:"type:varchar(32);not null;default:draft" json:"status"`
	Schedule         ScheduleSpec  `gorm:"type:jsonb;serializer:json" json:"schedule"`
	Nodes            []DAGNode     `gorm:"-" json:"nodes,omitempty"`
	Edges            []DAGEdge     `gorm:"-" json:"edges,omitempty"`
	LastRun          *DAGRun       `gorm:"-" json:"lastRun,omitempty"`
	LastNodeRuns     []DAGNodeRun  `gorm:"-" json:"lastNodeRuns,omitempty"`
	CreatedAt        time.Time     `json:"createdAt"`
	UpdatedAt        time.Time     `json:"updatedAt"`
}

type DAGNode struct {
	ID            string        `gorm:"primaryKey;type:varchar(64)" json:"id"`
	DAGID         string        `gorm:"type:varchar(64);index;not null" json:"dagId"`
	TenantID      string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	JobID         string        `gorm:"type:varchar(64);index;not null" json:"jobId"`
	X             int           `gorm:"not null;default:80" json:"x"`
	Y             int           `gorm:"not null;default:80" json:"y"`
	Job           *SyncJob      `gorm:"-" json:"job,omitempty"`
	CreatedAt     time.Time     `json:"createdAt"`
	UpdatedAt     time.Time     `json:"updatedAt"`
}

type DAGEdge struct {
	ID               string        `gorm:"primaryKey;type:varchar(64)" json:"id"`
	DAGID            string        `gorm:"type:varchar(64);index;not null" json:"dagId"`
	TenantID         string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope    ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	UpstreamNodeID   string        `gorm:"type:varchar(64);index;not null" json:"upstreamNodeId"`
	DownstreamNodeID string        `gorm:"type:varchar(64);index;not null" json:"downstreamNodeId"`
	CreatedAt        time.Time     `json:"createdAt"`
	UpdatedAt        time.Time     `json:"updatedAt"`
}

type DAGRun struct {
	ID            string            `gorm:"primaryKey;type:varchar(64)" json:"id"`
	DAGID         string            `gorm:"type:varchar(64);index;not null" json:"dagId"`
	TenantID      string            `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope ResourceScope     `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	RunKey        string            `gorm:"type:varchar(255);not null;uniqueIndex:idx_dag_run_key" json:"runKey"`
	Status        DAGRunStatus      `gorm:"type:varchar(32);not null" json:"status"`
	RunVariables  map[string]string `gorm:"type:jsonb;serializer:json" json:"runVariables,omitempty"`
	TriggeredAt   time.Time         `json:"triggeredAt"`
	StartedAt     *time.Time        `json:"startedAt,omitempty"`
	FinishedAt    *time.Time        `json:"finishedAt,omitempty"`
	ErrorSummary  string            `gorm:"type:text" json:"errorSummary,omitempty"`
	CreatedAt     time.Time         `json:"createdAt"`
	UpdatedAt     time.Time         `json:"updatedAt"`
}

type DAGNodeRun struct {
	ID            string           `gorm:"primaryKey;type:varchar(64)" json:"id"`
	DAGRunID      string           `gorm:"type:varchar(64);index;not null" json:"dagRunId"`
	TenantID      string           `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope ResourceScope    `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	DAGNodeID     string           `gorm:"type:varchar(64);index;not null" json:"dagNodeId"`
	JobID         string           `gorm:"type:varchar(64);index;not null" json:"jobId"`
	JobRunID      string           `gorm:"type:varchar(64);index" json:"jobRunId,omitempty"`
	Status        DAGNodeRunStatus `gorm:"type:varchar(32);not null" json:"status"`
	StartedAt     *time.Time       `json:"startedAt,omitempty"`
	FinishedAt    *time.Time       `json:"finishedAt,omitempty"`
	ErrorSummary  string           `gorm:"type:text" json:"errorSummary,omitempty"`
	CreatedAt     time.Time        `json:"createdAt"`
	UpdatedAt     time.Time        `json:"updatedAt"`
}

type ArtifactResources struct {
	Namespace            string `json:"namespace"`
	BaseName             string `json:"baseName"`
	ConfigMapName        string `json:"configMapName"`
	FlinkDeploymentName  string `json:"flinkDeploymentName"`
	CronJobName          string `json:"cronJobName"`
	JobManagerPodPrefix  string `json:"jobManagerPodPrefix"`
	TaskManagerPodPrefix string `json:"taskManagerPodPrefix"`
	LabelSelector        string `json:"labelSelector"`
}

type ArtifactPreview struct {
	SQL                 string            `json:"sql"`
	FlinkDeploymentYAML string            `json:"flinkDeploymentYaml"`
	CronJobYAML         string            `json:"cronJobYaml"`
	Resources           ArtifactResources `json:"resources"`
	AdditionalFiles     map[string]string `json:"-"`
	SecretYAML          string            `json:"-"`
}

type AISQLSuggestion struct {
	CurrentSQL   string `json:"currentSql"`
	GeneratedSQL string `json:"generatedSql"`
}

type RuntimeLogSnapshot struct {
	PodName     string    `json:"podName"`
	Container   string    `json:"container"`
	Content     string    `json:"content"`
	CollectedAt time.Time `json:"collectedAt"`
}

type RuntimeLogAnalysis struct {
	Summary    string    `json:"summary"`
	AnalyzedAt time.Time `json:"analyzedAt"`
	Model      string    `json:"model"`
	UserPrompt string    `json:"userPrompt,omitempty"`
}

type JobMonitor struct {
	JobID       string       `json:"jobId"`
	JobName     string       `json:"jobName"`
	Status      JobStatus    `json:"status"`
	Namespace   string       `json:"namespace"`
	ServiceName string       `json:"serviceName"`
	ServiceURL  string       `json:"serviceUrl"`
	Available   bool         `json:"available"`
	Schedule    ScheduleSpec `json:"schedule"`
	UpdatedAt   time.Time    `json:"updatedAt"`
}

type JobRelease struct {
	ID                  string        `gorm:"primaryKey;type:varchar(64)" json:"id"`
	JobID               string        `gorm:"type:varchar(64);index;not null" json:"jobId"`
	TenantID            string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope       ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	CreatedBy           string        `gorm:"type:varchar(64);index;default:''" json:"createdBy"`
	Version             int           `gorm:"not null" json:"version"`
	SQL                 string        `gorm:"type:text;not null" json:"sql"`
	FlinkDeploymentYAML string        `gorm:"type:text;not null" json:"flinkDeploymentYaml"`
	CronJobYAML         string        `gorm:"type:text;not null" json:"cronJobYaml"`
	SecretYAML          string        `gorm:"type:text;not null;default:''" json:"-"`
	CreatedAt           time.Time     `json:"createdAt"`
}

type LineageNodeRecord struct {
	ID            string        `gorm:"primaryKey;type:varchar(512)" json:"id"`
	TenantID      string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	Label         string        `gorm:"type:varchar(255);not null" json:"label"`
	FullName      string        `gorm:"type:varchar(512);index;not null" json:"fullName"`
	Catalog       string        `gorm:"type:varchar(128)" json:"catalog,omitempty"`
	Database      string        `gorm:"type:varchar(128);index" json:"database"`
	Table         string        `gorm:"type:varchar(255);index" json:"table"`
	SourceID      string        `gorm:"type:varchar(128);index" json:"sourceId,omitempty"`
	Kind          string        `gorm:"type:varchar(32);index;not null" json:"kind"`
	SearchText    string        `gorm:"type:text" json:"searchText"`
	CreatedAt     time.Time     `json:"createdAt"`
	UpdatedAt     time.Time     `json:"updatedAt"`
}

type LineageEdgeRecord struct {
	ID            string        `gorm:"primaryKey;type:varchar(128)" json:"id"`
	JobID         string        `gorm:"type:varchar(64);index;not null" json:"jobId"`
	JobName       string        `gorm:"type:varchar(128);index;not null" json:"jobName"`
	TenantID      string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	SourceNodeID  string        `gorm:"type:varchar(512);index;not null" json:"sourceNodeId"`
	TargetNodeID  string        `gorm:"type:varchar(512);index;not null" json:"targetNodeId"`
	LineageType   string        `gorm:"type:varchar(32);index;not null" json:"lineageType"`
	Status        string        `gorm:"type:varchar(32);index;not null;default:normal" json:"status"`
	LastRunStatus JobRunStatus  `gorm:"type:varchar(32);index" json:"lastRunStatus,omitempty"`
	ErrorSummary  string        `gorm:"type:text" json:"errorSummary,omitempty"`
	CreatedAt     time.Time     `json:"createdAt"`
	UpdatedAt     time.Time     `json:"updatedAt"`
}

type LineageJobBuildRecord struct {
	JobID         string        `gorm:"primaryKey;type:varchar(64)" json:"jobId"`
	TenantID      string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	SQLHash       string        `gorm:"type:varchar(64);index;not null" json:"sqlHash"`
	ParserVersion int           `gorm:"not null;default:0;index" json:"parserVersion"`
	EdgeCount     int           `gorm:"not null;default:0" json:"edgeCount"`
	BuiltAt       time.Time     `json:"builtAt"`
	CreatedAt     time.Time     `json:"createdAt"`
	UpdatedAt     time.Time     `json:"updatedAt"`
}

type RuntimeTemplateType string

const (
	RuntimeTemplateTypeFlinkDeployment             RuntimeTemplateType = "flink_deployment"
	RuntimeTemplateTypeAccelerationFlinkDeployment RuntimeTemplateType = "acceleration_flink_deployment"
	RuntimeTemplateTypeLakehouseFlinkDeployment    RuntimeTemplateType = "lakehouse_flink_deployment"
	RuntimeTemplateTypeCDCYAMLFlinkDeployment      RuntimeTemplateType = "cdc_yaml_flink_deployment"
	RuntimeTemplateTypeDorisFlinkDeployment        RuntimeTemplateType = "doris_flink_deployment"
)

type RuntimeTemplate struct {
	ID        string              `gorm:"primaryKey;type:varchar(64)" json:"id"`
	Type      RuntimeTemplateType `gorm:"type:varchar(64);index;not null" json:"type"`
	Name      string              `gorm:"type:varchar(128);not null" json:"name"`
	Content   string              `gorm:"type:text;not null" json:"content"`
	Enabled   bool                `gorm:"not null;default:true" json:"enabled"`
	IsDefault bool                `gorm:"not null;default:false;index" json:"isDefault"`
	CreatedAt time.Time           `json:"createdAt"`
	UpdatedAt time.Time           `json:"updatedAt"`
}

type DashboardSummary struct {
	SourceCount   int `json:"sourceCount"`
	TableCount    int `json:"tableCount"`
	JobCount      int `json:"jobCount"`
	PublishedJobs int `json:"publishedJobs"`
	ScheduledJobs int `json:"scheduledJobs"`
	ReleaseCount  int `json:"releaseCount"`
	AIUsageCount  int `json:"aiUsageCount"`
}

// DashboardRunTrendPoint is an on-demand aggregation of recent job runs.
// It is derived from job_runs and is not persisted as a separate history table.
type DashboardRunTrendPoint struct {
	Date    string `json:"date"`
	Success int    `json:"success"`
	Running int    `json:"running"`
	Failed  int    `json:"failed"`
}

type DashboardRunTrend struct {
	Points      []DashboardRunTrendPoint `json:"points"`
	RefreshedAt time.Time                `json:"refreshedAt"`
}
