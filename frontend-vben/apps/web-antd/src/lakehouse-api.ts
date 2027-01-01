import type { AxiosResponse } from 'axios';

import { requestClient } from '#/api/request';

export interface DashboardSummary {
  sourceCount: number;
  tableCount: number;
  jobCount: number;
  releaseCount: number;
  publishedJobs: number;
  scheduledJobs: number;
  aiUsageCount: number;
}

export interface DashboardRunTrendPoint {
  date: string;
  success: number;
  running: number;
  failed: number;
}

export interface DashboardRunTrend {
  points: DashboardRunTrendPoint[];
  refreshedAt?: string;
}

export interface TrinoQueryInput {
  sql: string;
  catalog?: string;
  schema?: string;
}

export interface TrinoQueryResult {
  queryId: string;
  columns: Array<{ name: string; type?: string }>;
  rows: unknown[][];
  stats?: Record<string, unknown>;
  warnings?: string[];
  truncated: boolean;
  elapsedMs: number;
}

export type QueryQueueStatus =
  | 'cancelled'
  | 'failed'
  | 'queued'
  | 'running'
  | 'success';

export interface QueryResourceGroup {
  available: boolean;
  concurrency: number;
  cpuCores: number;
  description: string;
  estimatedWaitSeconds: number;
  id: string;
  maxRuntimeSeconds: number;
  memoryGb: number;
  name: string;
  running: number;
  tags: string[];
  waiting: number;
}

export interface QueryQueueEntry {
  catalog?: string;
  durationMs?: number;
  errorSummary?: string;
  finishedAt?: string;
  queuedMs?: number;
  groupId: string;
  groupName: string;
  id: string;
  owner: string;
  position?: number;
  priority: 'interactive' | 'normal';
  queryId?: string;
  rowCount?: number;
  sqlPreview: string;
  startedAt?: string;
  status: QueryQueueStatus;
  submittedAt: string;
  submitter: string;
}

export interface QueryQueueOverview {
  active: QueryQueueEntry[];
  recent: QueryQueueEntry[];
  refreshedAt: string;
  resources: {
    groups: QueryResourceGroup[];
    refreshedAt: string;
    stats: {
      p95WaitSeconds: number;
      running: number;
      successToday: number;
      waiting: number;
    };
  };
}

export interface SubmitQueryQueuePayload {
  catalog?: string;
  groupId: string;
  priority: 'interactive' | 'normal';
  schema?: string;
  sql: string;
}


export type KafkaSecurityProtocol = 'PLAINTEXT' | 'SSL' | 'SASL_PLAINTEXT' | 'SASL_SSL';

export interface LakehouseSource {
  id: string;
  name: string;
  type: string;
  host?: string;
  port?: number;
  databaseName?: string;
  databases?: string[];
  protocol?: string;
  username?: string;
  connectionOptions?: string;
  brokers?: string;
  topic?: string;
  consumerGroup?: string;
  securityProtocol?: KafkaSecurityProtocol | string;
  status?: string;
  lastTestedAt?: string;
  createdAt?: string;
}

export type LakehouseSourceType =
  | 'mysql'
  | 'clickhouse'
  | 'excel'
  | 'mongodb'
  | 'postgres'
  | 'postgresql'
  | 'kafka';

export interface CreateSourcePayload {
  name: string;
  type: LakehouseSourceType;
  protocol?: string;
  host: string;
  port: number;
  databaseName: string;
  username: string;
  password: string;
  connectionUri?: string;
  connectionOptions?: string;
  brokers?: string;
  topic?: string;
  consumerGroup?: string;
  securityProtocol?: KafkaSecurityProtocol | string;
}

export interface UpdateSourcePayload extends Omit<CreateSourcePayload, 'password'> {
  password?: string;
}

export interface SourceTable {
  id: string;
  sourceId: string;
  databaseName: string;
  tableName: string;
  primaryKey?: string;
  updateColumn?: string;
  columns?: Array<{ name: string; dataType: string; nullable?: boolean; isPrimaryKey?: boolean }>;
  lastDiscoveredAt?: string;
}

export interface SourceTablePageResponse {
  items: SourceTable[];
  total: number;
  page: number;
  pageSize: number;
  databaseNames: string[];
}

export interface UsableSource {
  id: string;
  name: string;
  type: string;
  databaseName: string;
  databases?: string[];
  scope?: string;
  connectionOptions?: string;
}

export interface UsableSourceTable {
  id: string;
  databaseName: string;
  tableName: string;
  primaryKey?: string;
  updateColumn?: string;
}

export interface UsableSourceTableDetail extends UsableSourceTable {
  sourceId: string;
  columns: Array<{ name: string; dataType: string; nullable?: boolean; isPrimaryKey?: boolean }>;
}

export interface LakehouseCatalogTable {
  catalog: string;
  database: string;
  table: string;
}

export interface AmoroCatalogDatabase {
  name: string;
  tables: string[];
}

export interface AmoroCatalog {
  catalog: string;
  databases: AmoroCatalogDatabase[];
}

/** Read-only objects returned by the native Amoro proxy endpoints. */
export interface AmoroNativeCatalog {
  name: string;
  optimizerGroup?: string;
  format?: string;
  properties?: Record<string, unknown>;
}

export interface AmoroNativeTable {
  catalog: string;
  database: string;
  table: string;
  optimizerGroup?: string;
  status?: string;
  pendingFileCount?: number;
  pendingFileSize?: number;
  updatedAt?: string;
}

export interface AmoroNativeOptimizerGroup {
  id?: string;
  name: string;
  status?: string;
  container?: string;
  properties?: Record<string, string>;
  optimizerCount?: number;
  tableCount?: number;
}

export interface AmoroNativeOverview {
  catalog: AmoroNativeCatalog;
  groups: AmoroNativeOptimizerGroup[];
  tables: AmoroNativeTable[];
  warnings?: string[];
}

export interface AmoroOptimizer {
  group: string;
  container?: string;
  parallelism?: number;
  memoryMb?: number;
  startTime?: string;
  touchTime?: string;
  resourceId?: string;
}

export interface AmoroOptimizerPage {
  items: AmoroOptimizer[];
  total: number;
}

export interface AmoroOptimizerCreatePayload {
  optimizerGroup: string;
  parallelism: number;
}

export interface AmoroOptimizingProcess {
  processId: string;
  optimizingType?: string;
  status?: string;
  startTime?: string;
  endTime?: string;
  durationMs?: number;
  inputFileCount?: number;
  outputFileCount?: number;
  inputSize?: number;
  outputSize?: number;
  failReason?: string;
}

export interface AmoroOptimizingProcessPage {
  items: AmoroOptimizingProcess[];
  total: number;
}

export interface AmoroOptimizingTask {
  taskId: string;
  optimizingType?: string;
  status?: string;
  startTime?: string;
  endTime?: string;
  durationMs?: number;
  inputFileCount?: number;
  outputFileCount?: number;
  inputSize?: number;
  outputSize?: number;
  failReason?: string;
}

export interface AmoroOptimizingTaskPage {
  items: AmoroOptimizingTask[];
  total: number;
}

export interface AmoroGroupMutationPayload {
  name: string;
  container: string;
  properties?: Record<string, string>;
}

export interface LakehouseTableStructure {
  catalog: string;
  database: string;
  table: string;
  fields: Array<{
    name: string;
    dataType: string;
    nullable: boolean;
    isPrimaryKey: boolean;
    isPartitionKey: boolean;
  }>;
  identifierKeys: string[];
  partitionFields: string[];
}

export interface ExcelUploadResult {
  source: LakehouseSource;
  tables: SourceTable[];
}

export type SyncMode = 'overwrite' | 'incremental' | 'cdc';
export type JobStatus = 'draft' | 'published' | 'paused';
export type JobRunStatus =
  | 'deploying'
  | 'running'
  | 'success'
  | 'failed'
  | 'canceled'
  | 'offline';

export interface JobRun {
  id: string;
  jobId?: string;
  runKey?: string;
  status: JobRunStatus;
  triggeredAt?: string;
  startedAt?: string;
  finishedAt?: string;
  updatedAt?: string;
  flinkJobId?: string;
  flinkJobName?: string;
  kubernetesJobName?: string;
  errorSummary?: string;
  events?: Array<{
    id: string;
    jobRunId?: string;
    jobId?: string;
    runKey?: string;
    fromStatus?: JobRunStatus;
    toStatus: JobRunStatus;
    source?: string;
    message?: string;
    flinkJobId?: string;
    flinkJobName?: string;
    kubernetesJobName?: string;
    observedAt?: string;
  }>;
}

export interface JobRunOverview {
  recentRuns: JobRun[];
  refreshedAt?: string;
}

export interface RuntimeLogAnalysis {
  summary: string;
  analyzedAt: string;
  model?: string;
}

export interface AnalyzeRuntimeLogsPayload {
  userPrompt?: string;
  [key: string]: unknown;
}

export interface GenerateAISQLPayload {
  userPrompt: string;
  currentSql: string;
}

export interface ApplyAISQLPayload {
  sql: string;
}

export interface AISQLSuggestion {
  currentSql: string;
  generatedSql: string;
}

export interface JobMonitor {
  jobId: string;
  jobName: string;
  status: string;
  namespace: string;
  serviceName: string;
  serviceUrl: string;
  available: boolean;
  schedule?: { enabled: boolean; cron: string };
  updatedAt?: string;
}

export interface FlinkSQLAgentChatPayload {
  message: string;
  currentSql: string;
  conversationId?: string;
  schema?: string;
  logs?: string;
}

export interface FlinkSQLAgentChatResult {
  conversationId: string;
  message: string;
  sql: string;
  warnings: string[];
}

export interface ResourceScaleResult {
  message: string;
  released: boolean;
  requiresConfirmation: boolean;
  before?: string;
  after?: string;
  error?: string;
}

export interface RuntimeLogSnapshot {
  podName: string;
  container: string;
  content: string;
  collectedAt: string;
}

export interface ArtifactPreview {
  sql: string;
  flinkDeploymentYaml: string;
  cronJobYaml: string;
  resources: ArtifactResources;
}

export interface ArtifactResources {
  namespace: string;
  baseName: string;
  configMapName: string;
  flinkDeploymentName: string;
  cronJobName: string;
  jobManagerPodPrefix: string;
  taskManagerPodPrefix: string;
  labelSelector: string;
}

export interface JobRelease {
  id: string;
  jobId: string;
  version: number;
  createdBy?: string;
  sql?: string;
  flinkDeploymentYaml?: string;
  cronJobYaml?: string;
  createdAt: string;
}

export interface CloneJobPayload {
  name?: string;
  copySqlOverride: boolean;
  copyFlinkDeploymentOverride: boolean;
  copyCronJobOverride: boolean;
}

export interface FlinkRuntimeSummary {
  flinkJobId: string;
  jobName?: string;
  state?: string;
  startedAt?: string;
  uptimeSeconds: number;
  checkpoint: {
    completed: number;
    failed: number;
    inProgress: number;
    lastDurationMs?: number;
    lastCompletedAt?: string;
  };
}

export interface GrafanaEmbedURL {
  url: string;
  expiresAt?: string;
}

/**
 * Why a task was created. New tasks persist this explicitly so the console
 * never has to reverse-engineer the page type from the execution engine.
 * Older tasks may not have it; the UI must not guess in that case.
 */
export type JobCreationPurpose = 'batch' | 'cdc' | 'kafka' | 'sql';

export interface KafkaField {
  name: string;
  dataType: string;
  nullable?: boolean;
  isPrimaryKey?: boolean;
  comment?: string;
}

export interface KafkaJobConfig {
  consumerGroup: string;
  startupMode: 'earliest-offset' | 'group-offsets' | 'latest-offset';
  jsonSchema?: string;
  fields: KafkaField[];
}

export interface KafkaSchemaResult {
  fields: KafkaField[];
  sampleCount: number;
}

export interface CdcJobConfig extends Record<string, unknown> {
  enabled?: boolean;
  serverId?: string;
  serverTimeZone?: string;
  /** MySQL-only CDC connection option overrides; empty inherits the source. */
  mysqlConnectionOptions?: string;
  startupMode?: string;
  startupOffsetFile?: string;
  startupOffsetPos?: string;
  startupTimestampMillis?: string | number;
  upgradeMode?: string;
  /** PostgreSQL logical replication slot. Empty means the platform allocates one. */
  slotName?: string;
  /** PostgreSQL publication required by the PostgreSQL CDC connector. */
  publicationName?: string;
  /** Kafka configuration is also accepted under `cdc` for compatibility. */
  kafka?: KafkaJobConfig;
}

/**
 * PostgreSQL CDC is gated by the backend because the connector and database
 * prerequisites (wal_level=logical, replication privileges, ...) cannot be
 * inferred from a successful connection test.
 */
export interface PostgresCdcCapability {
  enabled: boolean;
  reason: string;
}

export interface SyncJob {
  id: string;
  name: string;
  tenantId?: string;
  runtimeName?: string;
  cloneSourceJobId?: string;
  jobType?: 'sql_sync' | 'cdc_yaml' | 'acceleration';
  creationPurpose?: JobCreationPurpose;
  cloneKind?: string;
  targetSourceId: string;
  sourceId?: string;
  sourceTableId?: string;
  sourceCatalog?: string;
  sourceDatabase?: string;
  sourceTable?: string;
  targetCatalog?: string;
  targetDatabase: string;
  targetTable: string;
  targetHttpPort?: number;
  syncMode: SyncMode;
  status: JobStatus;
  schedule?: { enabled: boolean; cron: string };
  resources?: {
    jobManagerCpu?: string;
    jobManagerMemory?: string;
    taskManagerCpu?: string;
    taskManagerMemory?: string;
    taskManagerReplicas: number;
    parallelism: number;
  };
  clickHouseSink?: {
    columnsSql: string;
  };
  incremental?: { enabled: boolean; conditions: Array<{ field: string; logic?: 'AND' | 'OR' }> };
  cdc?: CdcJobConfig;
  kafka?: KafkaJobConfig;
  cdcYaml?: Record<string, unknown>;
  sqlMode?: 'template' | 'custom';
  sqlOverride?: string;
  flinkDeploymentOverride?: string;
  cronJobOverride?: string;
  componentMetricsEnabled?: boolean;
  lastRun?: JobRun;
  createdAt?: string;
  updatedAt?: string;
}

export interface JobPageResponse {
  items: SyncJob[];
  total: number;
  page: number;
  pageSize: number;
}

export interface UpdateJobPayload {
  name: string;
  sourceId?: string;
  sourceTableId?: string;
  sourceCatalog: string;
  sourceDatabase: string;
  sourceTable: string;
  targetSourceId: string;
  targetCatalog: string;
  targetDatabase: string;
  targetTable: string;
  targetHttpPort?: number;
  syncMode: SyncMode;
  schedule: { enabled: boolean; cron: string };
  resources: NonNullable<SyncJob['resources']>;
  clickHouseSink?: NonNullable<SyncJob['clickHouseSink']>;
  incremental: NonNullable<SyncJob['incremental']>;
  cdc?: CdcJobConfig;
  kafka?: KafkaJobConfig;
  cdcYaml?: Record<string, unknown>;
  sqlMode?: 'template' | 'custom';
  sqlOverride?: string;
  componentMetricsEnabled?: boolean;
  /** Manual artifact overrides persisted atomically with the task update. */
  artifactOverrides?: Partial<Pick<ArtifactPreview, 'sql' | 'flinkDeploymentYaml' | 'cronJobYaml'>>;
  /**
   * Optimistic concurrency token. Send the `job.updatedAt` string the editor
   * loaded; the backend rejects the write when the task changed in between.
   */
  expectedUpdatedAt?: string;
}

export interface CreateJobPayload {
  jobType?: SyncJob['jobType'];
  creationPurpose?: JobCreationPurpose;
  name: string;
  sourceId: string;
  sourceTableId?: string;
  sourceCatalog: string;
  sourceDatabase: string;
  sourceTable: string;
  targetSourceId: string;
  targetCatalog: string;
  targetDatabase: string;
  targetTable: string;
  targetHttpPort?: number;
  syncMode: SyncMode;
  sqlMode?: SyncJob['sqlMode'];
  sqlOverride?: string;
  schedule: { enabled: boolean; cron: string };
  resources: NonNullable<SyncJob['resources']>;
  clickHouseSink?: NonNullable<SyncJob['clickHouseSink']>;
  incremental: NonNullable<SyncJob['incremental']>;
  cdc?: CdcJobConfig;
  kafka?: KafkaJobConfig;
  cdcYaml?: Record<string, unknown>;
  componentMetricsEnabled?: boolean;
}

/**
 * Source/target contract for generating a SQL processing draft. It is a
 * subset of a normal create payload: no credentials or connection options are
 * ever sent, and source/target/fields are optional so SQL processing can start
 * from a blank editor.
 */
export interface GenerateJobSqlDraftPayload {
  sourceId?: string;
  sourceTableId?: string;
  sourceCatalog?: string;
  sourceDatabase?: string;
  sourceTable?: string;
  targetSourceId?: string;
  targetCatalog?: string;
  targetDatabase?: string;
  targetTable?: string;
  syncMode: 'incremental' | 'overwrite';
  incremental?: NonNullable<CreateJobPayload['incremental']>;
  fields?: string[];
}

export interface GenerateJobSqlDraftResponse {
  sql: string;
}

export type LakehouseAssetQuality = 'healthy' | 'observing' | 'error' | 'unknown';

export interface LakehouseAssetTask {
  id: string;
  name: string;
  modeLabel: string;
  statusLabel: string;
  statusTone: LakehouseAssetQuality;
  updatedAt?: string;
}

export interface LakehouseAssetSummary {
  id: string;
  catalog: string;
  database: string;
  table: string;
  path: string;
  sourceName: string;
  sourceModeLabel: string;
  latestWriteAt?: string;
  latestWriteDisplay: string;
  rowCountDisplay: string;
  sizeDisplay: string;
  partitionKeys?: string[];
  partitionDisplay: string;
  quality: LakehouseAssetQuality;
  qualityLabel: string;
  relatedTasks: LakehouseAssetTask[];
}

export interface LakehouseAssetDetail extends LakehouseAssetSummary {
  owner: string;
  domain: string;
  description: string;
  checks: Array<{
    key: string;
    label: string;
    value: string;
    level: LakehouseAssetQuality;
    updatedAt?: string;
  }>;
  fields: Array<{
    name: string;
    type: string;
    isPrimaryKey?: boolean;
    isPartitionKey?: boolean;
  }>;
}

export interface LakehouseAssetOverview {
  totalRows: number;
  tableCount: number;
  todayIncrement: number;
  errorTableCount: number;
}

export interface LakehouseAssetPageResponse {
  items: LakehouseAssetSummary[];
  total: number;
  page: number;
  pageSize: number;
}

/**
 * Build the opaque asset ID used by the lakehouse asset API.
 * The backend encodes catalog, database and table with the same raw-url-safe
 * base64 format, so a list item can still be opened when an older response
 * contains a legacy/plain ID.
 */
export function encodeLakehouseAssetId(catalog: string, database: string, table: string) {
  const raw = [catalog, database, table].map((value) => value.trim()).join('\x1f');
  const bytes = new TextEncoder().encode(raw);
  let binary = '';
  for (const byte of bytes) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

export type DAGStatus = 'draft' | 'active' | 'paused';
export type DAGRunStatus = 'pending' | 'running' | 'success' | 'failed' | 'canceled';

export interface DAGWorkflow {
  id: string;
  name: string;
  description: string;
  status: DAGStatus;
  schedule: { enabled: boolean; cron: string };
  nodes?: DAGNode[];
  edges?: DAGEdge[];
  lastRun?: { status: DAGRunStatus; triggeredAt?: string; finishedAt?: string };
  lastNodeRuns?: DAGNodeRun[];
  createdAt?: string;
  updatedAt?: string;
}

export interface DAGNodeRun {
  id?: string;
  dagRunId?: string;
  dagNodeId: string;
  jobId: string;
  status: string;
  jobRunId?: string;
  startedAt?: string;
  finishedAt?: string;
  errorSummary?: string;
}

export interface DAGNode {
  id: string;
  dagId: string;
  jobId: string;
  x: number;
  y: number;
  job?: SyncJob;
}

export interface DAGEdge {
  id: string;
  dagId: string;
  upstreamNodeId: string;
  downstreamNodeId: string;
}

export interface DAGRuntimeSnapshot {
  dagId: string;
  dagStatus: DAGStatus;
  runStatus?: DAGRunStatus;
  nodes: Array<{ dagNodeId: string; jobId: string; jobStatus?: JobStatus; runStatus: string }>;
}

export interface SaveDAGGraphPayload {
  nodes: Array<Pick<DAGNode, 'id' | 'jobId' | 'x' | 'y'>>;
  edges: Array<Pick<DAGEdge, 'id' | 'upstreamNodeId' | 'downstreamNodeId'>>;
}

export interface DAGPageResponse {
  items: DAGWorkflow[];
  total: number;
  page: number;
  pageSize: number;
}

export interface CreateDAGPayload {
  name: string;
  description: string;
  schedule: DAGWorkflow['schedule'];
}

export interface UpdateDAGPayload extends CreateDAGPayload {
  status: DAGStatus;
}

export type BackfillSensorStatus = 'active' | 'paused' | 'error';
export type BackfillSensorRangeType = 'recent_windows' | 'specific_times' | 'time_range';
export type BackfillSensorTriggerType = 'job' | 'dag';
export type BackfillSensorGranularity = 'month' | 'day' | 'hour';
export type BackfillSensorIntervalUnit = 'hour' | 'day' | 'month';
export type BackfillSensorEventStatus = 'triggered' | 'skipped' | 'failed' | 'pending';

export interface BackfillSensorSummary {
  id: string;
  name: string;
  cronJobName: string;
  tableId: string;
  catalog: string;
  database: string;
  table: string;
  timeField: string;
  granularity: BackfillSensorGranularity;
  rangeSummary: string;
  triggerType: BackfillSensorTriggerType;
  triggerTargetId: string;
  triggerTargetName: string;
  status: BackfillSensorStatus;
  lastScanAt: string;
  lastEventAt: string;
  lastResult: string;
  eventCount: number;
  scanIntervalValue: number;
  scanIntervalUnit: BackfillSensorIntervalUnit;
  scanIntervalSeconds: number;
  scanIntervalLabel: string;
}

export interface BackfillSensor extends BackfillSensorSummary {
  strategy?: 'partition' | 'data_files';
  isTimePartitionKey?: boolean;
  partitionTransform?: string;
  rangeType: BackfillSensorRangeType;
  recentWindowCount: number;
  specificTimeValues: string[];
  timeRangeStart?: string;
  timeRangeEnd?: string;
  createdAt: string;
  updatedAt: string;
}

export interface BackfillSensorEvent {
  id: string;
  snapshotId: string;
  operation: string;
  status: BackfillSensorEventStatus;
  summary: string;
  happenedAt: string;
  timeWindow: {
    field: string;
    granularity: BackfillSensorGranularity;
    value: string;
    start: string;
    end: string;
  };
  triggerTarget: { type: BackfillSensorTriggerType; id: string; name: string };
  runtimeVariables?: Record<string, string>;
}

export interface BackfillSensorTableSummary {
  id: string;
  catalog: string;
  database: string;
  table: string;
  latestWrite?: string;
}

export interface BackfillSensorTimeField {
  name: string;
  dataType: string;
  isPartitionKey: boolean;
  partitionTransform?: string;
  supportedGranularities: BackfillSensorGranularity[];
  partitionStrategyGranularities: BackfillSensorGranularity[];
  dataFileStrategyGranularities?: BackfillSensorGranularity[];
}

export interface BackfillSensorTableDetail {
  id: string;
  catalog: string;
  database: string;
  table: string;
  partitionFields: string[];
  timeFields: BackfillSensorTimeField[];
  defaultDataFileFormat?: string;
  dataFileStrategySupported?: boolean;
  dataFileStrategyReason?: string;
}

export interface BackfillSensorTriggerTarget {
  id: string;
  name: string;
}

export interface BackfillSensorUpsertPayload {
  name: string;
  tableId: string;
  timeField: string;
  granularity: BackfillSensorGranularity;
  rangeType: BackfillSensorRangeType;
  recentWindowCount: number;
  specificTimeValues: string[];
  timeRangeStart: string;
  timeRangeEnd: string;
  triggerType: BackfillSensorTriggerType;
  triggerTargetId: string;
  scanIntervalValue: number;
  scanIntervalUnit: BackfillSensorIntervalUnit;
  scanIntervalSeconds: number;
}

export interface BackfillSensorTablePageResponse {
  items: BackfillSensorTableSummary[];
  total: number;
  page: number;
  pageSize: number;
}

export interface BackfillSensorTriggerTargetPageResponse {
  items: BackfillSensorTriggerTarget[];
  total: number;
  page: number;
  pageSize: number;
}

export interface BackfillSensorPageResponse {
  items: BackfillSensorSummary[];
  total: number;
  page: number;
  pageSize: number;
}

export interface BackfillSensorEventPageResponse {
  items: BackfillSensorEvent[];
  total: number;
  page: number;
  pageSize: number;
}

export type ManualBackfillTargetType = 'job' | 'dag';
export type ManualBackfillBatchStatus = 'queued' | 'running' | 'success' | 'failed' | 'canceled';
export type ManualBackfillGranularity = 'day' | 'hour' | 'month';
export type ManualBackfillSelectionMode = 'specific' | 'range';

export interface ManualBackfillTarget {
  id: string;
  type: ManualBackfillTargetType;
  name: string;
  description: string;
  targetLabel: string;
  nodeCount: number;
  runtimeVariables?: Record<string, string>;
}

export interface ManualBackfillTargetPageResponse {
  items: ManualBackfillTarget[];
  total: number;
  page: number;
  pageSize: number;
}

export interface ManualBackfillBatch {
  id: string;
  targetType: ManualBackfillTargetType;
  targetId: string;
  targetName: string;
  targetLabel: string;
  rangeLabel: string;
  granularity: ManualBackfillGranularity;
  concurrency?: number;
  instanceCount: number;
  completedCount: number;
  queuedCount?: number;
  successCount?: number;
  failedCount?: number;
  canceledCount?: number;
  runningCount?: number;
  status: ManualBackfillBatchStatus;
  submittedBy: string;
  submittedAt: string;
  startedAt?: string;
  finishedAt?: string;
  errorSummary?: string;
}

export type ManualBackfillInstanceStatus =
  | 'queued'
  | 'dispatching'
  | 'running'
  | 'success'
  | 'failed'
  | 'canceled';

export interface ManualBackfillRelatedTask {
  type: ManualBackfillTargetType;
  id: string;
  name: string;
  runtimeName?: string;
  runStatus?: string;
}

export interface ManualBackfillInstance {
  id: string;
  sequence: number;
  partitionValue: string;
  backfillTime?: string;
  windowStart?: string;
  windowEnd?: string;
  status: ManualBackfillInstanceStatus;
  attempt: number;
  relatedTask?: ManualBackfillRelatedTask;
  errorSummary?: string;
  startedAt?: string;
  finishedAt?: string;
  updatedAt: string;
}

export interface ManualBackfillBatchDetail {
  batch: ManualBackfillBatch;
  instances: ManualBackfillInstance[];
}

export interface ManualBackfillBatchPageResponse {
  items: ManualBackfillBatch[];
  total: number;
  page: number;
  pageSize: number;
}

export interface CreateManualBackfillBatchPayload {
  targetType: ManualBackfillTargetType;
  targetId: string;
  selectionMode: ManualBackfillSelectionMode;
  granularity: ManualBackfillGranularity;
  start: string;
  end: string;
  specificValues: string[];
  concurrency: number;
  requestKey?: string;
}

export interface TenantSummary {
  id: string;
  code: string;
  name: string;
  description: string;
  builtIn: boolean;
  memberCount: number;
  sourceCount: number;
  jobCount: number;
}

export interface UserMembershipSummary {
  tenantId: string;
  tenantCode: string;
  tenantName: string;
  role: 'admin' | 'member';
}

export type DataPermissionAction = 'select' | 'insert' | 'update' | 'delete' | 'drop';

export interface DataPermissionRule {
  id: string;
  database: string;
  table: string;
  actions: DataPermissionAction[];
  columns?: DataPermissionColumn[];
  filter?: string;
  filterEnvironment?: DataPermissionEnvironment;
}

export interface DataPermissionColumn {
  name: string;
  allow?: boolean;
  mask?: string;
  maskEnvironment?: DataPermissionEnvironment;
}

export interface DataPermissionEnvironment {
  user?: string;
}

export interface PermissionGroup {
  id: string;
  tenantId: string;
  name: string;
  description: string;
  rules: DataPermissionRule[];
  memberCount?: number;
  createdAt: string;
  updatedAt?: string;
}

export interface CreatePermissionGroupPayload {
  tenantId: string;
  name: string;
  description: string;
  rules: DataPermissionRule[];
}

export interface UpdatePermissionGroupPayload extends CreatePermissionGroupPayload {}

export interface ManagedUser {
  id: string;
  username: string;
  displayName: string;
  globalRole: 'user' | 'super_admin';
  lastLoginAt?: string;
  sessionNeverExpires: boolean;
  createdAt: string;
  memberships: UserMembershipSummary[];
  permissionGroupIds?: string[];
}

export interface CreateTenantPayload {
  code: string;
  name: string;
  description: string;
}

export interface UpdateTenantPayload {
  name: string;
  description: string;
}

export interface MembershipPayload {
  tenantId: string;
  role: 'admin' | 'member';
}

export interface CreateUserPayload {
  username: string;
  displayName: string;
  password: string;
  globalRole: 'user' | 'super_admin';
  sessionNeverExpires?: boolean;
  memberships: MembershipPayload[];
  permissionGroupIds?: string[];
}

export interface UpdateUserPayload {
  displayName: string;
  password?: string;
  globalRole: 'user' | 'super_admin';
  sessionNeverExpires?: boolean;
  memberships: MembershipPayload[];
  permissionGroupIds?: string[];
}

export interface OperationAudit {
  id: string;
  tenantId: string;
  tenantCode: string;
  tenantName: string;
  resourceScope: 'platform_internal' | 'tenant_private';
  userId: string;
  username: string;
  displayName: string;
  globalRole: 'user' | 'super_admin';
  method: string;
  path: string;
  route: string;
  action: string;
  resourceType: string;
  resourceId: string;
  queryJson: string;
  requestJson: string;
  statusCode: number;
  success: boolean;
  error?: string;
  clientIp: string;
  userAgent: string;
  latencyMs: number;
  createdAt: string;
}

export interface OperationAuditPageResponse {
  items: OperationAudit[];
  total: number;
  page: number;
  pageSize: number;
}

export interface OperationAuditQuery {
  q?: string;
  method?: string;
  success?: boolean;
  resourceType?: string;
  tenantId?: string;
  userId?: string;
  startAt?: string;
  endAt?: string;
}

export type LineageNodeStatus = 'normal' | 'failed' | 'impacted';
export type LineageEdgeStatus = 'normal' | 'failed' | 'impacted';
export type LineageNodeKind = 'lakehouse' | 'external';
export type LineageEdgeType = 'ingest' | 'model' | 'export' | 'external' | 'unknown';

export interface LineageNode {
  id: string;
  label: string;
  fullName: string;
  catalog?: string;
  database: string;
  table: string;
  sourceId?: string;
  tenantId?: string;
  kind: LineageNodeKind;
  status: LineageNodeStatus;
  upstream: number;
  downstream: number;
  searchText: string;
  x?: number;
  y?: number;
}

export interface LineageEdge {
  id: string;
  source: string;
  target: string;
  label: string;
  jobId: string;
  jobName: string;
  tenantId?: string;
  tenantCode?: string;
  tenantName?: string;
  lineageType?: LineageEdgeType;
  status: LineageEdgeStatus;
  lastRunStatus?: JobRunStatus;
  errorSummary?: string;
  updatedAt: string;
}

export interface LineageMap {
  nodes: LineageNode[];
  edges: LineageEdge[];
  stats: {
    nodeCount: number;
    edgeCount: number;
    failedEdgeCount: number;
    impactedEdgeCount: number;
    tenantCount: number;
  };
}

export const api = {
  getDashboard() {
    return requestClient.get<DashboardSummary>('/dashboard');
  },
  getDashboardRunTrend(days = 7) {
    return requestClient.get<DashboardRunTrend>(`/dashboard/run-trend?days=${days}`);
  },
  queryTrino(payload: TrinoQueryInput) {
    return requestClient.post<TrinoQueryResult>('/trino/query', payload);
  },
  getTrinoCatalogs() {
    return requestClient.get<string[]>('/trino/catalogs');
  },
  getQueryQueue(resourceGroup: string, limit = 20) {
    const params = new URLSearchParams({
      group: resourceGroup,
      limit: String(limit),
    });
    return requestClient.get<QueryQueueOverview>(
      `/trino/query-queue?${params.toString()}`,
    );
  },
  submitQueryQueue(payload: SubmitQueryQueuePayload) {
    return requestClient.post<QueryQueueEntry>(
      '/trino/query-queue',
      payload,
    );
  },
  getQueryQueueEntry(id: string) {
    return requestClient.get<QueryQueueEntry>(
      `/trino/query-queue/${encodeURIComponent(id)}`,
    );
  },
  getQueryQueueResult(id: string) {
    return requestClient.get<TrinoQueryResult>(
      `/trino/query-queue/${encodeURIComponent(id)}/result`,
    );
  },
  cancelQueryQueueEntry(id: string) {
    return requestClient.post<QueryQueueEntry>(
      `/trino/query-queue/${encodeURIComponent(id)}/cancel`,
    );
  },
  getSources() {
    return requestClient.get<LakehouseSource[]>('/sources');
  },
  getSource(id: string) {
    return requestClient.get<LakehouseSource>(`/sources/${encodeURIComponent(id)}`);
  },
  createSource(payload: CreateSourcePayload) {
    return requestClient.post<LakehouseSource>('/sources', payload);
  },
  updateSource(id: string, payload: UpdateSourcePayload) {
    return requestClient.put<LakehouseSource>(`/sources/${encodeURIComponent(id)}`, payload);
  },
  deleteSource(id: string) {
    return requestClient.delete<void>(`/sources/${encodeURIComponent(id)}`);
  },
  testSource(id: string) {
    return requestClient.post<LakehouseSource>(`/sources/${encodeURIComponent(id)}/test`);
  },
  discoverSource(id: string, databaseNames?: string[]) {
    return requestClient.post<{ discoveredCount: number }>(
      `/sources/${encodeURIComponent(id)}/discover`,
      { databaseNames },
    );
  },
  getSourceTables(
    id: string,
    page = 1,
    pageSize = 20,
    query: { query?: string; database?: string } = {},
  ) {
    const params = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
    if (query.query?.trim()) params.set('query', query.query.trim());
    if (query.database?.trim()) params.set('database', query.database.trim());
    return requestClient.get<SourceTablePageResponse>(
      `/sources/${encodeURIComponent(id)}/tables?${params.toString()}`,
    );
  },
  getUsableSources() {
    return requestClient.get<UsableSource[]>('/jobs/catalog/sources');
  },
  /**
   * Generate an editable SQL processing draft from the current optional
   * source/target/field selection. The server owns the SQL dialect, so the
   * batch preview and “生成初稿” share this single endpoint.
   */
  generateJobSqlDraft(payload: GenerateJobSqlDraftPayload) {
    return requestClient.post<GenerateJobSqlDraftResponse>(
      '/jobs/sql-draft',
      payload,
    );
  },
  /** Capability gate for the PostgreSQL streaming (logical replication) entry. */
  getPostgresCdcCapability() {
    return requestClient.get<PostgresCdcCapability>('/jobs/postgres-cdc-capability');
  },
  getUsableSourceTables(sourceId: string) {
    return requestClient.get<UsableSourceTable[]>(
      `/jobs/catalog/sources/${encodeURIComponent(sourceId)}/tables`,
    );
  },
  getUsableSourceTable(sourceId: string, tableId: string) {
    return requestClient.get<UsableSourceTableDetail>(
      `/jobs/catalog/sources/${encodeURIComponent(sourceId)}/tables/${encodeURIComponent(tableId)}`,
    );
  },
  getKafkaSchema(sourceId: string, tableId: string) {
    return requestClient.get<KafkaSchemaResult>(
      `/jobs/catalog/sources/${encodeURIComponent(sourceId)}/tables/${encodeURIComponent(tableId)}/kafka-schema`,
    );
  },
  getLakehouseCatalogTables() {
    return requestClient.get<LakehouseCatalogTable[]>('/jobs/catalog/lakehouse/tables');
  },
  getLakehouseTableStructure(catalog: string, database: string, table: string) {
    const params = new URLSearchParams({ catalog, database, table });
    return requestClient.get<LakehouseTableStructure>(
      `/jobs/catalog/lakehouse/table-structure?${params.toString()}`,
    );
  },
  uploadExcelSource(file: File) {
    return requestClient.upload<ExcelUploadResult>('/sources/excel', { file });
  },
  releaseJob(id: string, expectedUpdatedAt?: string) {
    return requestClient.post<JobRelease>(
      `/jobs/${encodeURIComponent(id)}/release`,
      expectedUpdatedAt ? { expectedUpdatedAt } : {},
    );
  },
  cloneJob(id: string, payload: CloneJobPayload) {
    return requestClient.post<SyncJob>(`/jobs/${encodeURIComponent(id)}/clone`, payload);
  },
  deleteJob(id: string) {
    return requestClient.delete<void>(`/jobs/${encodeURIComponent(id)}`);
  },
  deleteJobRuntime(id: string) {
    return requestClient.delete<void>(`/jobs/${encodeURIComponent(id)}/runtime`);
  },
  diagnoseJob(id: string, payload: AnalyzeRuntimeLogsPayload = {}) {
    return requestClient.post<RuntimeLogAnalysis>(
      `/jobs/${encodeURIComponent(id)}/ai-diagnosis`,
      payload,
    );
  },
  analyzeJobRuntimeLogs(id: string, payload: AnalyzeRuntimeLogsPayload = {}) {
    return requestClient.post<RuntimeLogAnalysis>(
      `/jobs/${encodeURIComponent(id)}/runtime-logs/ai-analysis`,
      payload,
    );
  },
  generateJobAISQL(id: string, payload: GenerateAISQLPayload) {
    return requestClient.post<AISQLSuggestion>(
      `/jobs/${encodeURIComponent(id)}/ai-sql`,
      payload,
    );
  },
  applyJobAISQL(
    id: string,
    payload: ApplyAISQLPayload,
    expectedUpdatedAt?: string,
  ) {
    return requestClient.put<ArtifactPreview>(
      `/jobs/${encodeURIComponent(id)}/ai-sql`,
      expectedUpdatedAt ? { ...payload, expectedUpdatedAt } : payload,
    );
  },
  planJobResourceScale(id: string) {
    return requestClient.post<ResourceScaleResult>(
      `/jobs/${encodeURIComponent(id)}/resource-scale/plan`,
    );
  },
  applyJobResourceScale(id: string) {
    return requestClient.post<ResourceScaleResult>(
      `/jobs/${encodeURIComponent(id)}/resource-scale/apply`,
    );
  },
  syncJobSchedule(id: string) {
    return requestClient.post<ArtifactPreview>(
      `/jobs/${encodeURIComponent(id)}/schedule/sync`,
    );
  },
  async getJobRuntimeLogs(id: string, signal?: AbortSignal): Promise<RuntimeLogSnapshot | null> {
    const response = await requestClient.get<AxiosResponse<RuntimeLogSnapshot | { error?: string }>>(
      `/jobs/${encodeURIComponent(id)}/runtime-logs`,
      {
        responseReturn: 'raw',
        signal,
        timeout: 20_000,
        validateStatus: (status) => status === 404 || (status >= 200 && status < 300),
      },
    );
    if (response.status === 404) {
      const error = (response.data as { error?: string } | null)?.error;
      if (error === 'job not found') return null;
      throw new Error(error || '运行日志加载失败');
    }
    return response.data as RuntimeLogSnapshot;
  },
  previewJob(id: string) {
    return requestClient.post<ArtifactPreview>(`/jobs/${encodeURIComponent(id)}/preview`);
  },
  updateJobArtifacts(
    id: string,
    payload: ArtifactPreview,
    expectedUpdatedAt?: string,
  ) {
    return requestClient.put<ArtifactPreview>(
      `/jobs/${encodeURIComponent(id)}/artifacts`,
      expectedUpdatedAt ? { ...payload, expectedUpdatedAt } : payload,
    );
  },
  resetJobArtifacts(id: string, expectedUpdatedAt?: string) {
    return requestClient.delete<ArtifactPreview>(
      `/jobs/${encodeURIComponent(id)}/artifacts`,
      expectedUpdatedAt ? { data: { expectedUpdatedAt } } : undefined,
    );
  },
  listJobReleases(id: string) {
    return requestClient.get<JobRelease[]>(`/jobs/${encodeURIComponent(id)}/releases`);
  },
  rollbackJobRelease(id: string, releaseId: string) {
    return requestClient.post<JobRelease>(`/jobs/${encodeURIComponent(id)}/releases/${encodeURIComponent(releaseId)}/rollback`);
  },
  deleteJobRelease(id: string, releaseId: string) {
    return requestClient.delete<void>(`/jobs/${encodeURIComponent(id)}/releases/${encodeURIComponent(releaseId)}`);
  },
  getJobsPage(
    page = 1,
    pageSize = 20,
    query: {
      query?: string;
      syncMode?: SyncMode;
      lastRunStatus?: JobRunStatus;
      includeBackfillClones?: boolean;
    } = {},
  ) {
    const params = new URLSearchParams({
      page: String(page),
      pageSize: String(pageSize),
    });
    if (query.query?.trim()) params.set('query', query.query.trim());
    if (query.syncMode) params.set('syncMode', query.syncMode);
    if (query.lastRunStatus) params.set('lastRunStatus', query.lastRunStatus);
    if (query.includeBackfillClones) {
      params.set('includeBackfillClones', 'true');
    }
    return requestClient.get<JobPageResponse>(`/jobs/page?${params.toString()}`);
  },
  getJobs() {
    return requestClient.get<SyncJob[]>('/jobs');
  },
  getJob(id: string) {
    return requestClient.get<SyncJob>(`/jobs/${encodeURIComponent(id)}`);
  },
  createJob(payload: CreateJobPayload) {
    return requestClient.post<SyncJob>('/jobs', payload);
  },
  getJobRuns(id: string) {
    return requestClient.get<JobRunOverview>(`/jobs/${encodeURIComponent(id)}/runs`);
  },
  getJobFlinkSummary(id: string) {
    return requestClient.get<FlinkRuntimeSummary | null>(
      `/jobs/${encodeURIComponent(id)}/flink-summary`,
    );
  },
  getJobMonitors() {
    return requestClient.get<JobMonitor[]>('/jobs/monitors');
  },
  getJobMonitor(id: string) {
    return requestClient.get<JobMonitor>(`/jobs/${encodeURIComponent(id)}/monitor`);
  },
  flinkSQLAgentChat(id: string, payload: FlinkSQLAgentChatPayload) {
    return requestClient.post<FlinkSQLAgentChatResult>(
      `/jobs/${encodeURIComponent(id)}/flink-sql/ai/chat`,
      payload,
      { timeout: 620_000 },
    );
  },
  planFlinkSQL(id: string, sql: string) {
    return requestClient.post<unknown>(
      `/jobs/${encodeURIComponent(id)}/flink-sql/plan`,
      { sql },
    );
  },
  publishFlinkSQL(id: string, sql: string, expectedUpdatedAt?: string) {
    return requestClient.post<JobRelease>(
      `/jobs/${encodeURIComponent(id)}/flink-sql/publish`,
      expectedUpdatedAt ? { sql, expectedUpdatedAt } : { sql },
    );
  },
  getJobGrafanaEmbedURL(id: string) {
    return requestClient.get<GrafanaEmbedURL>(
      `/jobs/${encodeURIComponent(id)}/grafana-embed-url`,
    );
  },
  updateJob(
    id: string,
    payload: UpdateJobPayload,
    expectedUpdatedAt?: string,
  ) {
    return requestClient.put<SyncJob>(
      `/jobs/${encodeURIComponent(id)}`,
      expectedUpdatedAt ? { ...payload, expectedUpdatedAt } : payload,
    );
  },
  getLakehouseAssetOverview(refresh = false) {
    return requestClient.get<LakehouseAssetOverview>(
      `/lakehouse/assets/overview${refresh ? '?refresh=1' : ''}`,
    );
  },
  getLakehouseAssets(
    query: {
      keyword?: string;
      quality?: LakehouseAssetQuality;
      sourceMode?: string;
      partition?: string;
      page?: number;
      pageSize?: number;
      refresh?: boolean;
    } = {},
  ) {
    const params = new URLSearchParams({
      page: String(query.page ?? 1),
      pageSize: String(query.pageSize ?? 20),
    });
    if (query.keyword?.trim()) params.set('keyword', query.keyword.trim());
    if (query.quality) params.set('quality', query.quality);
    if (query.sourceMode?.trim()) params.set('sourceMode', query.sourceMode.trim());
    if (query.partition?.trim()) params.set('partition', query.partition.trim());
    if (query.refresh) params.set('refresh', '1');
    return requestClient.get<LakehouseAssetPageResponse>(
      `/lakehouse/assets?${params.toString()}`,
    );
  },
  getLakehouseAsset(id: string) {
    return requestClient.get<LakehouseAssetDetail>(
      `/lakehouse/assets/${encodeURIComponent(id)}`,
    );
  },
  getDAGsPage(page = 1, pageSize = 20, query = '') {
    const params = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
    if (query.trim()) params.set('query', query.trim());
    return requestClient.get<DAGPageResponse>(`/dags/page?${params.toString()}`);
  },
  getDAGs() {
    return requestClient.get<DAGWorkflow[]>('/dags');
  },
  getDAG(id: string) {
    return requestClient.get<DAGWorkflow>(`/dags/${encodeURIComponent(id)}`);
  },
  createDAG(payload: CreateDAGPayload) {
    return requestClient.post<DAGWorkflow>('/dags', payload);
  },
  updateDAG(id: string, payload: UpdateDAGPayload) {
    return requestClient.put<DAGWorkflow>(`/dags/${encodeURIComponent(id)}`, payload);
  },
  deleteDAG(id: string) {
    return requestClient.delete<void>(`/dags/${encodeURIComponent(id)}`);
  },
  getDAGRuntime(id: string) {
    return requestClient.get<DAGRuntimeSnapshot>(`/dags/${encodeURIComponent(id)}/runtime`);
  },
  saveDAGGraph(id: string, payload: SaveDAGGraphPayload) {
    return requestClient.put<DAGWorkflow>(`/dags/${encodeURIComponent(id)}/graph`, payload);
  },
  runDAGOnce(id: string, payload?: { startNodeId?: string }) {
    return requestClient.post<{ runKey: string; status: DAGRunStatus }>(`/dags/${encodeURIComponent(id)}/run`, payload);
  },
  getBackfillSensor(id: string) {
    return requestClient.get<BackfillSensor>(
      `/backfill-sensors/${encodeURIComponent(id)}`,
    );
  },
  createBackfillSensor(payload: BackfillSensorUpsertPayload) {
    return requestClient.post<BackfillSensor>('/backfill-sensors', payload);
  },
  updateBackfillSensor(id: string, payload: BackfillSensorUpsertPayload) {
    return requestClient.put<BackfillSensor>(
      `/backfill-sensors/${encodeURIComponent(id)}`,
      payload,
    );
  },
  getBackfillSensorTables(
    page = 1,
    pageSize = 50,
    query: { query?: string } = {},
  ) {
    const params = new URLSearchParams({
      page: String(page),
      pageSize: String(pageSize),
    });
    if (query.query?.trim()) params.set('query', query.query.trim());
    return requestClient.get<BackfillSensorTablePageResponse>(
      `/backfill-sensors/tables?${params.toString()}`,
    );
  },
  getBackfillSensorTable(id: string) {
    return requestClient.get<BackfillSensorTableDetail>(
      `/backfill-sensors/tables/${encodeURIComponent(id)}`,
    );
  },
  getBackfillSensorTriggerTargets(
    type: BackfillSensorTriggerType,
    page = 1,
    pageSize = 50,
    query: { query?: string } = {},
  ) {
    const params = new URLSearchParams({
      page: String(page),
      pageSize: String(pageSize),
      type,
    });
    if (query.query?.trim()) params.set('query', query.query.trim());
    return requestClient.get<BackfillSensorTriggerTargetPageResponse>(
      `/backfill-sensors/trigger-targets?${params.toString()}`,
    );
  },
  getBackfillSensors(
    page = 1,
    pageSize = 20,
    query: { query?: string; status?: BackfillSensorStatus } = {},
  ) {
    const params = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
    if (query.query?.trim()) params.set('query', query.query.trim());
    if (query.status) params.set('status', query.status);
    return requestClient.get<BackfillSensorPageResponse>(`/backfill-sensors?${params.toString()}`);
  },
  setBackfillSensorStatus(id: string, status: BackfillSensorStatus) {
    return requestClient.put<BackfillSensor>(`/backfill-sensors/${encodeURIComponent(id)}/status`, { status });
  },
  runBackfillSensor(id: string) {
    return requestClient.post<BackfillSensor>(`/backfill-sensors/${encodeURIComponent(id)}/run`);
  },
  getBackfillSensorEvents(id: string, page = 1, pageSize = 20) {
    const params = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
    return requestClient.get<BackfillSensorEventPageResponse>(
      `/backfill-sensors/${encodeURIComponent(id)}/events?${params.toString()}`,
    );
  },
  getManualBackfillTargets(
    type: ManualBackfillTargetType,
    page = 1,
    pageSize = 20,
    query = '',
  ) {
    const params = new URLSearchParams({ type, page: String(page), pageSize: String(pageSize) });
    if (query.trim()) params.set('query', query.trim());
    return requestClient.get<ManualBackfillTargetPageResponse>(`/manual-backfills/targets?${params.toString()}`);
  },
  getManualBackfillTarget(type: ManualBackfillTargetType, id: string) {
    return requestClient.get<ManualBackfillTarget>(
      `/manual-backfills/targets/${encodeURIComponent(type)}/${encodeURIComponent(id)}`,
    );
  },
  createManualBackfillBatch(payload: CreateManualBackfillBatchPayload) {
    return requestClient.post<ManualBackfillBatch>('/manual-backfills', payload);
  },
  getManualBackfillBatches(
    page = 1,
    pageSize = 20,
    query: { status?: ManualBackfillBatchStatus } = {},
  ) {
    const params = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
    if (query.status) params.set('status', query.status);
    return requestClient.get<ManualBackfillBatchPageResponse>(`/manual-backfills?${params.toString()}`);
  },
  getManualBackfillBatch(id: string) {
    return requestClient.get<ManualBackfillBatchDetail>(
      `/manual-backfills/${encodeURIComponent(id)}`,
    );
  },
  cancelManualBackfillBatch(id: string) {
    return requestClient.post<ManualBackfillBatch>(`/manual-backfills/${encodeURIComponent(id)}/cancel`);
  },
  deleteManualBackfillBatch(id: string) {
    return requestClient.delete<void>(`/manual-backfills/${encodeURIComponent(id)}`);
  },
  getLineageMap(query: {
    mode?: 'full' | 'overview' | 'neighborhood';
    scope?: 'global' | 'current';
    nodeId?: string;
    q?: string;
    depth?: number;
    refresh?: boolean;
  } = {}) {
    const params = new URLSearchParams();
    if (query.mode) params.set('mode', query.mode);
    if (query.scope) params.set('scope', query.scope);
    if (query.nodeId) params.set('nodeId', query.nodeId);
    if (query.q) params.set('q', query.q);
    if (query.depth) params.set('depth', String(query.depth));
    if (query.refresh) params.set('refresh', 'true');
    const suffix = params.toString();
    return requestClient.get<LineageMap>(`/lineage/map${suffix ? `?${suffix}` : ''}`);
  },
  listTenants() {
    return requestClient.get<TenantSummary[]>('/admin/tenants');
  },
  createTenant(payload: CreateTenantPayload) {
    return requestClient.post<TenantSummary>('/admin/tenants', payload);
  },
  updateTenant(id: string, payload: UpdateTenantPayload) {
    return requestClient.put<TenantSummary>(`/admin/tenants/${encodeURIComponent(id)}`, payload);
  },
  deleteTenant(id: string) {
    return requestClient.delete<void>(`/admin/tenants/${encodeURIComponent(id)}`);
  },
  listUsers() {
    return requestClient.get<ManagedUser[]>('/admin/users');
  },
  listPermissionGroups(tenantId?: string) {
    return requestClient.get<PermissionGroup[]>('/admin/permission-groups', tenantId ? { params: { tenantId } } : undefined);
  },
  createPermissionGroup(payload: CreatePermissionGroupPayload) {
    return requestClient.post<PermissionGroup>('/admin/permission-groups', payload);
  },
  updatePermissionGroup(id: string, payload: UpdatePermissionGroupPayload) {
    return requestClient.put<PermissionGroup>(`/admin/permission-groups/${encodeURIComponent(id)}`, payload);
  },
  deletePermissionGroup(id: string) {
    return requestClient.delete<void>(`/admin/permission-groups/${encodeURIComponent(id)}`);
  },
  getAmoroCatalog() {
    return requestClient.get<AmoroCatalog>('/catalog/amoro');
  },
  getAmoroOverview() {
    return requestClient.get<AmoroNativeOverview>('/amoro/overview');
  },
  getAmoroNativeOverview() {
    return requestClient.get<AmoroNativeOverview>('/amoro/overview');
  },
  listAmoroNativeCatalogs() {
    return requestClient.get<AmoroNativeCatalog[]>('/amoro/catalogs');
  },
  listAmoroNativeDatabases(catalog: string) {
    return requestClient.get<string[]>(`/amoro/catalogs/${encodeURIComponent(catalog)}/databases`);
  },
  listAmoroNativeTables(catalog: string, database: string) {
    return requestClient.get<AmoroNativeTable[]>(
      `/amoro/catalogs/${encodeURIComponent(catalog)}/databases/${encodeURIComponent(database)}/tables`,
    );
  },
  listAmoroNativeOptimizerGroups() {
    return requestClient.get<AmoroNativeOptimizerGroup[]>('/amoro/optimizer-groups');
  },
  listAmoroNativeOptimizerContainers() {
    return requestClient.get<string[]>('/amoro/optimizer-containers');
  },
  createAmoroNativeOptimizerGroup(payload: AmoroGroupMutationPayload) {
    return requestClient.post<AmoroNativeOptimizerGroup>('/amoro/optimizer-groups', payload);
  },
  updateAmoroNativeOptimizerGroup(id: string, payload: AmoroGroupMutationPayload) {
    return requestClient.put<AmoroNativeOptimizerGroup>(`/amoro/optimizer-groups/${encodeURIComponent(id)}`, payload);
  },
  deleteAmoroNativeOptimizerGroup(id: string) {
    return requestClient.delete<void>(`/amoro/optimizer-groups/${encodeURIComponent(id)}`);
  },
  listAmoroOptimizers(query: { group?: string; page?: number; pageSize?: number } = {}) {
    const params = new URLSearchParams();
    if (query.group) params.set('group', query.group);
    params.set('page', String(query.page ?? 1));
    params.set('pageSize', String(query.pageSize ?? 20));
    return requestClient.get<AmoroOptimizerPage>(`/amoro/optimizers?${params.toString()}`);
  },
  createAmoroOptimizer(payload: AmoroOptimizerCreatePayload) {
    return requestClient.post<unknown>('/amoro/optimizers', payload);
  },
  releaseAmoroOptimizer(resourceId: string) {
    return requestClient.delete<void>(`/amoro/optimizers/${encodeURIComponent(resourceId)}`);
  },
  listAmoroOptimizingProcesses(query: {
    catalog: string;
    database: string;
    table: string;
    page?: number;
    pageSize?: number;
  }) {
    const params = new URLSearchParams({
      catalog: query.catalog,
      database: query.database,
      table: query.table,
      page: String(query.page ?? 1),
      pageSize: String(query.pageSize ?? 20),
    });
    return requestClient.get<AmoroOptimizingProcessPage>(`/amoro/optimizing-processes?${params.toString()}`);
  },
  listAmoroOptimizingTasks(query: {
    catalog: string;
    database: string;
    table: string;
    processId: string;
    page?: number;
    pageSize?: number;
  }) {
    const params = new URLSearchParams({
      catalog: query.catalog,
      database: query.database,
      table: query.table,
      processId: query.processId,
      page: String(query.page ?? 1),
      pageSize: String(query.pageSize ?? 20),
    });
    return requestClient.get<AmoroOptimizingTaskPage>(`/amoro/optimizing-tasks?${params.toString()}`);
  },
  createUser(payload: CreateUserPayload) {
    return requestClient.post<ManagedUser>('/admin/users', payload);
  },
  updateUser(id: string, payload: UpdateUserPayload) {
    return requestClient.put<ManagedUser>(`/admin/users/${encodeURIComponent(id)}`, payload);
  },
  deleteUser(id: string) {
    return requestClient.delete<void>(`/admin/users/${encodeURIComponent(id)}`);
  },
  listOperationAudits(page = 1, pageSize = 20, query: OperationAuditQuery = {}) {
    const params = new URLSearchParams({ page: String(page), pageSize: String(pageSize) });
    if (query.q?.trim()) params.set('q', query.q.trim());
    if (query.method) params.set('method', query.method);
    if (typeof query.success === 'boolean') params.set('success', String(query.success));
    if (query.tenantId?.trim()) params.set('tenantId', query.tenantId.trim());
    if (query.userId?.trim()) params.set('userId', query.userId.trim());
    if (query.resourceType?.trim()) params.set('resourceType', query.resourceType.trim());
    if (query.startAt?.trim()) params.set('startAt', query.startAt.trim());
    if (query.endAt?.trim()) params.set('endAt', query.endAt.trim());
    return requestClient.get<OperationAuditPageResponse>(`/admin/audits?${params.toString()}`);
  },
  getOperationAudit(id: string) {
    return requestClient.get<OperationAudit>(`/admin/audits/${encodeURIComponent(id)}`);
  },
};
