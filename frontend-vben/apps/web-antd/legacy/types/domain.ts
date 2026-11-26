export type SourceType = 'mysql' | 'postgresql' | 'clickhouse' | 'kafka' | 'excel' | 'mongodb' | 'doris'
export type ClickHouseProtocol = 'http' | 'https' | 'native'
export type KafkaSecurityProtocol = 'PLAINTEXT' | 'SSL' | 'SASL_PLAINTEXT' | 'SASL_SSL'
export type MongoDBProtocol = 'mongodb' | 'mongodb+srv'
export type SyncMode = 'overwrite' | 'incremental' | 'cdc'
export type SQLMode = 'template' | 'custom'
export type JobType = 'sql_sync' | 'cdc_yaml' | 'acceleration' | 'doris_sync'
export type JobStatus = 'draft' | 'published' | 'paused'
export type JobRunStatus = 'deploying' | 'running' | 'success' | 'failed' | 'canceled' | 'offline'
export type DAGStatus = 'draft' | 'active' | 'paused'
export type DAGRunStatus = 'pending' | 'running' | 'success' | 'failed' | 'canceled'
export type DAGNodeRunStatus = 'pending' | 'running' | 'success' | 'bypassed' | 'failed' | 'skipped'

export interface SourceInstance {
  id: string
  name: string
  type: SourceType
  protocol?: ClickHouseProtocol | MongoDBProtocol
  host: string
  port: number
  databaseName: string
  streamLoadHttpPort?: number
  databases?: string[]
  username?: string
  connectionOptions?: string
  brokers?: string
  topic?: string
  consumerGroup?: string
  securityProtocol?: KafkaSecurityProtocol | string
  status: string
  lastTestedAt?: string
  createdAt: string
}

export interface SourceColumn {
  name: string
  dataType: string
  nullable: boolean
  isPrimaryKey: boolean
  comment?: string
}

export interface SourceIndex {
  name: string
  type: string
  columns: string[]
  unique: boolean
}

export interface SourceTable {
  id: string
  sourceId: string
  databaseName: string
  tableName: string
  primaryKey: string
  updateColumn: string
  columns: SourceColumn[]
  indexes: SourceIndex[]
  lastDiscoveredAt: string
}

export interface ScheduleSpec {
  enabled: boolean
  cron: string
}

export type IncrementalLogic = 'AND' | 'OR'

export interface IncrementalCondition {
  field: string
  logic?: IncrementalLogic
}

export interface IncrementalConfig {
  enabled: boolean
  conditions: IncrementalCondition[]
  cursor?: string[]
  cursorRunId?: string
}

export interface ResourceSpec {
  jobManagerCpu: string
  jobManagerMemory: string
  taskManagerCpu: string
  taskManagerMemory: string
  taskManagerReplicas: number
  parallelism: number
}

export interface ClickHouseSinkConfig {
  columnsSql: string
}

export type CDCStartupMode = 'initial' | 'earliest-offset' | 'latest-offset' | 'specific-offset' | 'timestamp'

export interface KafkaField {
  name: string
  dataType: string
  nullable: boolean
  isPrimaryKey?: boolean
  comment?: string
}

export interface KafkaJobConfig {
  consumerGroup?: string
  startupMode?: 'earliest-offset' | 'latest-offset' | 'group-offsets' | string
  jsonSchema?: string
  fields?: KafkaField[]
}

export interface CDCConfig {
  enabled: boolean
  startupMode: CDCStartupMode
  startupTimestampMillis?: string
  startupOffsetFile?: string
  startupOffsetPos?: string
  serverId?: string
  serverTimeZone?: string
  upgradeMode?: 'savepoint' | 'last-state' | 'stateless'
  kafka?: KafkaJobConfig
}

export type CdcYamlRouteMode = 'same-name' | 'database-prefix' | 'custom'
export type CdcYamlSchemaEvolution = 'lenient' | 'evolve' | 'try_evolve' | 'exception' | 'ignore'
export type CdcYamlCaptureScope = 'table' | 'database'

export interface CdcYamlTableTransform {
  sourceTableId: string
  primaryKeys?: string[]
  partitionKeys?: string[]
  partitionExpressions?: Array<{ field: string; expression: string }>
  filter?: string
}

export interface CdcYamlJobConfig {
  id?: string
  jobId?: string
  sourceTableIds: string[]
  captureScope?: CdcYamlCaptureScope
  routeMode: CdcYamlRouteMode
  schemaEvolution: CdcYamlSchemaEvolution
  icebergFormatVersion: '2'
  checkpointInterval: '30s' | '60s' | '5min'
  serverId?: string
  startupTimestampMillis?: string
  transformFilterEnabled?: boolean
  transformFilter?: string
  transformPrimaryKeysEnabled?: boolean
  transformPrimaryKeys?: string[]
  transformPartitionKeysEnabled?: boolean
  transformPartitionKeys?: string[]
  transformPartitionExpressions?: Array<{ field: string; expression: string }>
  transformPartitionField?: string
  transformPartitionSourceField?: string
  tableTransforms?: CdcYamlTableTransform[]
}

export interface SyncJob {
  id: string
  jobType?: JobType
  name: string
  runtimeName?: string
  cloneSourceJobId?: string
  cloneKind?: string
  sourceId: string
  sourceTableId: string
  sourceCatalog: string
  sourceDatabase: string
  sourceTable: string
  targetSourceId: string
  targetCatalog: string
  targetDatabase: string
  targetTable: string
  syncMode: SyncMode
  sqlMode: SQLMode
  status: JobStatus
  schedule: ScheduleSpec
  resources: ResourceSpec
  clickHouseSink?: ClickHouseSinkConfig
  incremental?: IncrementalConfig
  cdc?: CDCConfig
  kafka?: KafkaJobConfig
  cdcYaml?: CdcYamlJobConfig
  sqlOverride?: string
  flinkDeploymentOverride?: string
  cronJobOverride?: string
  componentMetricsEnabled?: boolean
  lastRun?: JobRun
  createdAt: string
  updatedAt: string
}

export interface JobRun {
  id: string
  jobId: string
  runKey: string
  status: JobRunStatus
  triggeredAt: string
  startedAt?: string
  finishedAt?: string
  flinkJobId?: string
  flinkJobName?: string
  kubernetesJobName?: string
  errorSummary?: string
  events?: JobRunEvent[]
  createdAt: string
  updatedAt: string
}

export interface JobRunEvent {
  id: string
  jobRunId: string
  jobId: string
  runKey: string
  fromStatus?: JobRunStatus
  toStatus: JobRunStatus
  source: string
  message?: string
  flinkJobId?: string
  flinkJobName?: string
  kubernetesJobName?: string
  observedAt: string
  createdAt: string
}

export interface JobRunOverview {
  recentRuns: JobRun[]
  refreshedAt: string
}

export interface DAGWorkflow {
  id: string
  name: string
  description: string
  status: DAGStatus
  schedule: ScheduleSpec
  nodes?: DAGNode[]
  edges?: DAGEdge[]
  lastRun?: DAGRun
  lastNodeRuns?: DAGNodeRun[]
  createdAt: string
  updatedAt: string
}

export interface DAGNode {
  id: string
  dagId: string
  jobId: string
  x: number
  y: number
  job?: SyncJob
  createdAt: string
  updatedAt: string
}

export interface DAGEdge {
  id: string
  dagId: string
  upstreamNodeId: string
  downstreamNodeId: string
  createdAt: string
  updatedAt: string
}

export interface DAGRun {
  id: string
  dagId: string
  resourceScope: string
  runKey: string
  status: DAGRunStatus
  triggeredAt: string
  startedAt?: string
  finishedAt?: string
  errorSummary?: string
  createdAt: string
  updatedAt: string
}

export interface DAGNodeRun {
  id: string
  dagRunId: string
  resourceScope: string
  dagNodeId: string
  jobId: string
  jobRunId?: string
  status: DAGNodeRunStatus
  startedAt?: string
  finishedAt?: string
  errorSummary?: string
  createdAt: string
  updatedAt: string
}

export type DAGCardRunStatus = JobRunStatus | JobStatus | DAGNodeRunStatus | 'idle'

export interface DAGNodeRuntimeSnapshot {
  dagNodeId: string
  jobId: string
  jobStatus?: JobStatus
  runStatus: DAGCardRunStatus
}

export interface DAGRuntimeSnapshot {
  dagId: string
  dagStatus: DAGStatus
  runStatus?: DAGRunStatus
  nodes: DAGNodeRuntimeSnapshot[]
}

export interface ArtifactPreview {
  sql: string
  flinkDeploymentYaml: string
  cronJobYaml: string
  resources: ArtifactResources
}

export interface ArtifactResources {
  namespace: string
  baseName: string
  configMapName: string
  flinkDeploymentName: string
  cronJobName: string
  jobManagerPodPrefix: string
  taskManagerPodPrefix: string
  labelSelector: string
}

export interface AISQLSuggestion {
  currentSql: string
  generatedSql: string
}

export interface FlinkSQLAgentChatPayload {
  message: string
  currentSql: string
  conversationId?: string
  schema?: string
  logs?: string
}

export interface FlinkSQLAgentChatResult {
  conversationId: string
  message: string
  sql: string
  warnings: string[]
}

export interface RuntimeLogSnapshot {
  podName: string
  container: string
  content: string
  collectedAt: string
}

export interface RuntimeLogAnalysis {
  summary: string
  analyzedAt: string
  model: string
  userPrompt?: string
}

export interface JobRelease {
  id: string
  jobId: string
  version: number
  sql?: string
  flinkDeploymentYaml?: string
  cronJobYaml?: string
  createdAt: string
}

export interface DashboardSummary {
  sourceCount: number
  tableCount: number
  jobCount: number
  publishedJobs: number
  scheduledJobs: number
  releaseCount: number
  aiUsageCount: number
}
