import type {
  LakehouseAssetAcceleration,
  LakehouseAssetAccelerationRun,
  LakehouseAssetDetail,
  LakehouseAssetField,
  LakehouseAssetQuality
} from './lakehouseAssetPresentation'

type MaybeRecord = Record<string, unknown>

export type LakehouseAccelerationEngineMode = 'merge_tree' | 'replacing_merge_tree'

export interface LakehouseAccelerationConfig {
  enabled: boolean
  targetSourceId: string
  targetCluster: string
  engineMode: LakehouseAccelerationEngineMode
  versionField?: string
  partitionEnabled: boolean
  partitionExpression: string
  ttlDays: number
}

export interface LakehouseAccelerationArtifact {
  key: 'ck-ddl' | 'flink-sql' | 'flink-deployment'
  label: string
  language: 'sql' | 'yaml'
  content: string
  description: string
}

export interface LakehouseAccelerationStatus {
  enabled: boolean
  tone: LakehouseAssetQuality
  label: string
  modeLabel: string
  syncMethodLabel: string
  targetCluster: string
  targetDatabase: string
  targetTable: string
  lastSyncDisplay: string
  lagDisplay: string
  lastSnapshotId: string
  recentRuns: LakehouseAssetAccelerationRun[]
}

export interface LakehouseAccelerationPreview {
  enabled: boolean
  targetCluster: string
  targetDatabase: string
  targetTable: string
  syncModeLabel: string
  engineName: string
  engineLabel: string
  engineExpression: string
  engineDescription: string
  orderByLabel: string
  partitionByLabel: string
  partitionBySql: string
  ttlLabel: string
  ttlSql: string
  ddl: string
  resources: {
    namespace?: string
    baseName?: string
    configMapName?: string
    flinkDeploymentName?: string
    cronJobName?: string
    jobManagerPodPrefix?: string
    taskManagerPodPrefix?: string
    labelSelector?: string
  }
  syncPolicies: Array<{
    label: string
    value: string
  }>
  artifacts: LakehouseAccelerationArtifact[]
}

interface PreviewBuildOptions {
  preferSourceArtifacts?: boolean
  preferSourceDynamicFields?: boolean
}

const ENGINE_MODE_LABELS: Record<LakehouseAccelerationEngineMode, string> = {
  merge_tree: '明细追加',
  replacing_merge_tree: '主键合并'
}

const SNAPSHOT_SYNC_LABEL = 'Iceberg snapshot 增量感知'
const DEFAULT_CLUSTER = '{cluster}'
const DEFAULT_FLINK_IMAGE = 'flink:1.18-lakehouse'

export function buildLakehouseAccelerationConfig(
  asset: LakehouseAssetDetail,
  options: { ignorePersisted?: boolean; source?: unknown } = {}
): LakehouseAccelerationConfig {
  if (options.ignorePersisted) {
    const preferred = asRecord(options.source)
    return preferred ? normalizeSourceConfig(asset, preferred) : buildRecommendedConfig(asset)
  }
  const source = asRecord(options.source) ?? asRecord(asset.acceleration)
  if (source) {
    return normalizeSourceConfig(asset, source)
  }
  return buildRecommendedConfig(asset)
}

export function cloneLakehouseAccelerationConfig(
  config: LakehouseAccelerationConfig
): LakehouseAccelerationConfig {
  return {
    ...config,
    enabled: config.enabled,
    versionField: readOptionalString(config.versionField)
  }
}

export function buildLakehouseAccelerationPreview(
  asset: LakehouseAssetDetail,
  config: LakehouseAccelerationConfig,
  source?: unknown,
  options: PreviewBuildOptions = {}
): LakehouseAccelerationPreview {
  const preferSourceDynamicFields = options.preferSourceDynamicFields ?? true
  const preferSourceArtifacts = options.preferSourceArtifacts ?? preferSourceDynamicFields
  const sourceRecord = asRecord(source) ?? asRecord(asset.acceleration)
  const fields = asset.fields.length ? asset.fields : fallbackFields(asset)
  const timeField = fields.find((field) => field.name === config.versionField) ?? fields.find((field) => field.name === pickTimeField(fields))
  const orderKeys = resolveOrderKeys(fields)
  const derivedOrderBy = orderKeys.join(', ')
  const engine = buildEngine(config.engineMode, config.versionField, orderKeys)
  const defaultTargetDatabase = sanitizeIdentifier(asset.database) || 'lakehouse'
  const derivedTargetDatabase = defaultTargetDatabase
  const derivedTargetTable = sanitizeIdentifier(asset.table) || 'accelerated_table'
  const partitionBySql = config.partitionEnabled
    ? normalizePartitionExpression(config.partitionExpression, timeField?.name)
    : 'tuple()'
  const partitionByLabel = config.partitionEnabled ? partitionBySql : '不分区'
  const ttlSql = config.ttlDays > 0 && timeField?.name ? `${timeField.name} + INTERVAL ${config.ttlDays} DAY` : ''
  const ttlLabel = config.ttlDays > 0 && ttlSql ? ttlSql : '不淘汰'
  const syncModeLabel = readOptionalString(sourceRecord?.syncMethod ?? sourceRecord?.syncModeLabel) ?? SNAPSHOT_SYNC_LABEL
  const resources = normalizeAccelerationResources(sourceRecord?.resources, asset)

  let engineExpression = engine.expression
  let engineLabel = ENGINE_MODE_LABELS[config.engineMode]
  let engineDescription = engine.description
  let orderByLabel = derivedOrderBy
  let previewPartitionBySql = partitionBySql
  let previewPartitionByLabel = partitionByLabel
  let previewTtlSql = ttlSql
  let previewTtlLabel = ttlLabel

  if (preferSourceDynamicFields && sourceRecord) {
    const sourceEngineExpression = normalizeEngineExpression(
      readOptionalString(sourceRecord.engineExpression ?? sourceRecord.enginePreview ?? sourceRecord.engine)
    )
    engineExpression = sourceEngineExpression ?? engineExpression
    engineLabel = ENGINE_MODE_LABELS[config.engineMode] ?? inferEngineLabel(engineExpression, config.engineMode)
    engineDescription =
      readOptionalString(sourceRecord.engineDescription ?? sourceRecord.description) ??
      describeEngineExpression(engineExpression, config.versionField, orderByLabel)
    orderByLabel = readOptionalString(sourceRecord.orderBy ?? sourceRecord.order) ?? orderByLabel
    previewPartitionBySql = normalizePreviewPartition(
      readOptionalString(sourceRecord.partitionBy ?? sourceRecord.partition),
      previewPartitionBySql
    )
    previewPartitionByLabel = previewPartitionBySql === 'tuple()' ? '不分区' : previewPartitionBySql
    previewTtlSql = readOptionalString(sourceRecord.ttlSql ?? sourceRecord.ttlExpression ?? sourceRecord.ttl) ?? previewTtlSql
    previewTtlLabel = previewTtlSql ? previewTtlSql : '不淘汰'
  }

  const ddlFallback = buildDDL({
    targetCluster: config.targetCluster,
    targetDatabase: derivedTargetDatabase,
    targetTable: derivedTargetTable,
    fields,
    engineExpression,
    partitionBySql: previewPartitionBySql,
    orderByLabel,
    ttlSql: previewTtlSql
  })

  const ddl = preferSourceDynamicFields
    ? readOptionalString(
        sourceRecord?.ddl ?? sourceRecord?.ddlPreview ?? sourceRecord?.ckDdl ?? sourceRecord?.ckDDL ?? sourceRecord?.createTableSql
      ) ?? ddlFallback
    : ddlFallback

  const previewCore = {
    enabled: config.enabled,
    targetCluster: config.targetCluster,
    targetDatabase: derivedTargetDatabase,
    targetTable: derivedTargetTable,
    syncModeLabel,
    engineName: inferEngineName(engineExpression),
    engineLabel,
    engineExpression,
    engineDescription,
    orderByLabel,
    partitionByLabel: previewPartitionByLabel,
    partitionBySql: previewPartitionBySql,
    ttlLabel: previewTtlLabel,
    ttlSql: previewTtlSql,
    ddl,
    resources
  }

  const statusLabel = readOptionalString(sourceRecord?.statusLabel ?? sourceRecord?.stateLabel)
  const lastSyncDisplay = readOptionalString(sourceRecord?.lastSyncDisplay ?? sourceRecord?.latestSyncDisplay)

  return {
    ...previewCore,
    syncPolicies: buildSyncPolicies(asset, previewCore, statusLabel, lastSyncDisplay),
    artifacts: buildLakehouseAccelerationArtifacts(asset, config, previewCore, sourceRecord, {
      preferSourceArtifacts
    })
  }
}

export function buildLakehouseAccelerationStatus(
  asset: LakehouseAssetDetail,
  config?: LakehouseAccelerationConfig | null,
  source?: unknown
): LakehouseAccelerationStatus {
  const resolvedConfig = config ?? buildLakehouseAccelerationConfig(asset)
  const sourceRecord = asRecord(source) ?? asRecord(asset.acceleration)
  const preview = buildLakehouseAccelerationPreview(asset, resolvedConfig, sourceRecord, {
    preferSourceArtifacts: false,
    preferSourceDynamicFields: true
  })
  const recentRuns = normalizeRecentRuns(sourceRecord?.recentRuns)
  const enabled = readBoolean(sourceRecord?.enabled ?? sourceRecord?.isEnabled, preview.enabled)
  const hasRuntimeSignal = Boolean(
    readOptionalString(sourceRecord?.status ?? sourceRecord?.state) ||
      readOptionalString(sourceRecord?.statusLabel ?? sourceRecord?.stateLabel) ||
      readOptionalString(sourceRecord?.lastSyncAt ?? sourceRecord?.latestSyncAt ?? sourceRecord?.lastSyncDisplay) ||
      readOptionalString(sourceRecord?.lastSnapshotId ?? sourceRecord?.snapshotId) ||
      readOptionalString(sourceRecord?.lagDisplay ?? sourceRecord?.lag) ||
      recentRuns.length
  )
  const tone = hasRuntimeSignal
    ? readQuality(sourceRecord?.status ?? sourceRecord?.state, enabled ? 'healthy' : 'unknown')
    : 'unknown'
  const label = hasRuntimeSignal
    ? readOptionalString(sourceRecord?.statusLabel ?? sourceRecord?.stateLabel) ?? (enabled ? '已开启' : '未开启')
    : enabled ? '待回传' : '未开启'

  return {
    enabled,
    tone,
    label,
    modeLabel: readOptionalString(sourceRecord?.modeLabel ?? sourceRecord?.modePreview ?? sourceRecord?.writeModePreview) ?? '湖仓加速',
    syncMethodLabel: preview.syncModeLabel,
    targetCluster: preview.targetCluster,
    targetDatabase: preview.targetDatabase,
    targetTable: preview.targetTable,
    lastSyncDisplay:
      readOptionalString(sourceRecord?.lastSyncDisplay ?? sourceRecord?.latestSyncDisplay ?? sourceRecord?.frequency) ??
      (enabled ? '待回传' : '未启用'),
    lagDisplay: readOptionalString(sourceRecord?.lagDisplay ?? sourceRecord?.lag) ?? (enabled ? '待回传' : '未启用'),
    lastSnapshotId:
      readOptionalString(sourceRecord?.lastSnapshotId ?? sourceRecord?.snapshotId ?? recentRuns[0]?.snapshotId) ??
      (enabled ? '待回传' : '未启用'),
    recentRuns
  }
}

export function buildLakehouseAccelerationArtifacts(
  asset: LakehouseAssetDetail,
  config: LakehouseAccelerationConfig,
  preview: Pick<
    LakehouseAccelerationPreview,
    'ddl' | 'targetCluster' | 'targetDatabase' | 'targetTable' | 'syncModeLabel' | 'engineExpression'
  >,
  source?: unknown,
  options: { preferSourceArtifacts?: boolean } = {}
): LakehouseAccelerationArtifact[] {
  const sourceRecord = asRecord(source) ?? asRecord(asset.acceleration)
  const preferSourceArtifacts = options.preferSourceArtifacts ?? true
  const ckDdl =
    (preferSourceArtifacts ? readArtifactContent(sourceRecord, 'ck-ddl') : undefined) ??
    preview.ddl
  const flinkSql =
    (preferSourceArtifacts ? readArtifactContent(sourceRecord, 'flink-sql') : undefined) ??
    readOptionalString(sourceRecord?.flinkSql) ??
    buildFlinkSql(asset, preview)
  const flinkDeployment =
    (preferSourceArtifacts ? readArtifactContent(sourceRecord, 'flink-deployment') : undefined) ??
    buildFlinkDeployment(asset, config, preview, sourceRecord)

  return [
    {
      key: 'ck-ddl',
      label: 'CK DDL',
      language: 'sql',
      content: ckDdl,
      description: `${preview.targetDatabase}.${preview.targetTable}`
    },
    {
      key: 'flink-sql',
      label: 'Flink SQL',
      language: 'sql',
      content: flinkSql,
      description: `${asset.database}.${asset.table} -> ${preview.targetDatabase}.${preview.targetTable}`
    },
    {
      key: 'flink-deployment',
      label: 'FlinkDeployment',
      language: 'yaml',
      content: flinkDeployment,
      description: `${preview.targetCluster} 集群投递清单`
    }
  ]
}

export function persistLakehouseAccelerationConfig(
  _assetId: string,
  _config: LakehouseAccelerationConfig
) {}

export function readLakehouseAccelerationConfig(_assetId: string): LakehouseAccelerationConfig | null {
  return null
}

export function lakehouseAccelerationEngineModeLabel(value: LakehouseAccelerationEngineMode) {
  return ENGINE_MODE_LABELS[value]
}

export function lakehouseAccelerationEngineModeDescription(value: LakehouseAccelerationEngineMode) {
  if (value === 'replacing_merge_tree') {
    return '同一主键保留最新版本，适合最新态查询。'
  }
  return '原样写入 ClickHouse，结构最简单，适合直接加速读取。'
}

function normalizeSourceConfig(asset: LakehouseAssetDetail, source: MaybeRecord): LakehouseAccelerationConfig {
  const fallback = buildRecommendedConfig(asset)
  const engineMode = normalizeEngineMode(
    source.engineMode ??
      source.writeMode ??
      source.engineStrategy ??
      inferEngineModeFromExpression(
        normalizeEngineExpression(readOptionalString(source.engineExpression ?? source.enginePreview ?? source.engine))
      )
  )
  const versionField =
    readOptionalString(source.versionField ?? source.businessTimeField ?? source.timeField) ??
    extractReplacingVersionField(readOptionalString(source.engineExpression ?? source.enginePreview ?? source.engine))
  const partitionExpression = readOptionalString(
    source.partitionExpression ?? source.partitionBy ?? source.partition ?? source.partitionSql
  )
  const partitionEnabled = normalizePartitionEnabled(
    source.partitionEnabled,
    partitionExpression,
    fallback.partitionEnabled
  )

  return {
    enabled: readBoolean(source.enabled ?? source.isEnabled, fallback.enabled),
    targetSourceId: readOptionalString(source.targetSourceId ?? source.targetSourceID ?? source.targetSource) ?? fallback.targetSourceId,
    targetCluster: readOptionalString(source.targetCluster ?? source.cluster) ?? fallback.targetCluster,
    engineMode,
    versionField: engineMode === 'replacing_merge_tree' ? versionField : undefined,
    partitionEnabled,
    partitionExpression: partitionEnabled ? partitionExpression ?? fallback.partitionExpression : '',
    ttlDays: normalizeTtlDays(source, fallback.ttlDays)
  }
}

function buildRecommendedConfig(asset: LakehouseAssetDetail): LakehouseAccelerationConfig {
  const primaryKeys = asset.fields.filter((field) => field.isPrimaryKey).map((field) => field.name)
  const engineMode: LakehouseAccelerationEngineMode =
    primaryKeys.length > 0 ? 'replacing_merge_tree' : 'merge_tree'

  return {
    enabled: false,
    targetSourceId: '',
    targetCluster: DEFAULT_CLUSTER,
    engineMode,
    partitionEnabled: false,
    partitionExpression: '',
    ttlDays: 0
  }
}

function normalizePartitionEnabled(value: unknown, partitionExpression: string | undefined, fallback: boolean) {
  if (typeof value === 'boolean') {
    return value
  }
  if (partitionExpression && partitionExpression !== 'tuple()') {
    return true
  }
  return fallback
}

function normalizeTtlDays(source: MaybeRecord, fallback: number) {
  const ttlDays = readFiniteNumber(source.ttlDays)
  if (typeof ttlDays === 'number') {
    return Math.max(0, Math.floor(ttlDays))
  }

  const intervalValue =
    readFiniteNumber(source.hotRetentionValue) ??
    readFiniteNumber(source.hotDataRetentionValue) ??
    readFiniteNumber(source.ttlValue)
  if (typeof intervalValue === 'number') {
    return Math.max(0, Math.floor(convertToDays(intervalValue, readWindowUnit(source.hotRetentionUnit ?? source.ttlUnit))))
  }

  const ttlExpression = readOptionalString(source.ttlExpression ?? source.ttl)
  if (!ttlExpression) {
    return fallback
  }
  const parsed = parseInterval(ttlExpression)
  if (!parsed) {
    return fallback
  }
  return Math.max(0, Math.floor(convertToDays(parsed.value, parsed.unit)))
}

function buildSyncPolicies(
  asset: LakehouseAssetDetail,
  preview: Pick<LakehouseAccelerationPreview, 'syncModeLabel' | 'targetDatabase' | 'targetTable' | 'ttlLabel'>,
  statusLabel?: string,
  lastSyncDisplay?: string
) {
  const items = []
  if (statusLabel) {
    items.push({
      label: '运行状态',
      value: lastSyncDisplay ? `${statusLabel} · ${lastSyncDisplay}` : statusLabel
    })
  }
  items.push(
    {
      label: '同步方式',
      value: preview.syncModeLabel
    },
    {
      label: '写入链路',
      value: `${asset.sourceName} -> Flink 加速任务 -> ${preview.targetDatabase}.${preview.targetTable}`
    },
    {
      label: '保留策略',
      value: preview.ttlLabel === '不淘汰' ? '默认长期保留，不自动淘汰数据' : `按 ${preview.ttlLabel} 执行淘汰`
    }
  )
  return items
}

function buildEngine(
  engineMode: LakehouseAccelerationEngineMode,
  versionField: string | undefined,
  orderKeys: string[]
) {
  if (engineMode === 'replacing_merge_tree') {
    return {
      name: 'ReplacingMergeTree',
      expression: versionField ? `ReplacingMergeTree(${versionField})` : 'ReplacingMergeTree()',
      description: `按 ${versionField || orderKeys[0] || '主键'} 保留最新版本，适合最新态查询和维度覆盖。`
    }
  }
  return {
    name: 'MergeTree',
    expression: 'MergeTree()',
    description: `原样写入 ClickHouse，围绕 ${orderKeys.join(', ')} 组织排序键，适合直接加速查询。`
  }
}

function normalizePartitionExpression(value: string, timeField?: string) {
  const text = value.trim()
  if (text) {
    return text
  }
  if (timeField) {
    return `toYYYYMMDD(${timeField})`
  }
  return 'tuple()'
}

function normalizePreviewPartition(value: string | undefined, fallback: string) {
  const text = value?.trim()
  if (!text) {
    return fallback
  }
  return text
}

function buildDDL(input: {
  targetCluster: string
  targetDatabase: string
  targetTable: string
  fields: LakehouseAssetField[]
  engineExpression: string
  partitionBySql: string
  orderByLabel: string
  ttlSql: string
}) {
  const columnLines = input.fields.map((field) => `  \`${field.name}\` ${toClickHouseType(field.type)}`).join(',\n')
  const ttlLine = input.ttlSql ? `\nTTL ${input.ttlSql}` : ''
  const localTable = `${input.targetTable}_local`
  const replicatedEngine = toReplicatedClickHouseEngine(input.engineExpression)
  const shardingSql = buildDistributedShardingSql(input.orderByLabel)
  const orderBySql = input.orderByLabel.trim() || 'tuple()'

  return `CREATE TABLE IF NOT EXISTS \`${input.targetDatabase}\`.\`${localTable}\`
ON CLUSTER '${DEFAULT_CLUSTER}'
(
${columnLines}
)
ENGINE = ${replicatedEngine}
PARTITION BY ${input.partitionBySql}
ORDER BY (${orderBySql})${ttlLine}
SETTINGS index_granularity = 8192;

CREATE TABLE IF NOT EXISTS \`${input.targetDatabase}\`.\`${input.targetTable}\`
ON CLUSTER '${DEFAULT_CLUSTER}'
AS \`${input.targetDatabase}\`.\`${localTable}\`
ENGINE = Distributed(
  '${escapeClickHouseString(DEFAULT_CLUSTER)}',
  '${escapeClickHouseString(input.targetDatabase)}',
  '${escapeClickHouseString(localTable)}',
  ${shardingSql}
);`
}

function buildFlinkSql(
  asset: LakehouseAssetDetail,
  preview: Pick<LakehouseAccelerationPreview, 'targetDatabase' | 'targetTable' | 'syncModeLabel'>
) {
  const fields = asset.fields.length ? asset.fields : fallbackFields(asset)
  const selectLines = fields.map((field) => `  \`${field.name}\``).join(',\n')

  return `-- ${preview.syncModeLabel}
INSERT INTO \`clickhouse\`.\`${preview.targetDatabase}\`.\`${preview.targetTable}\`
SELECT
${selectLines}
FROM \`lakehouse\`.\`${asset.database}\`.\`${asset.table}\`;`
}

function buildFlinkDeployment(
  asset: LakehouseAssetDetail,
  config: LakehouseAccelerationConfig,
  preview: Pick<
    LakehouseAccelerationPreview,
    'targetCluster' | 'targetDatabase' | 'targetTable' | 'syncModeLabel' | 'engineExpression'
  >,
  source?: MaybeRecord | null
) {
  const deploymentName = `${sanitizeKubernetesName(asset.table)}-acceleration`
  const syncIntervalValue = readFiniteNumber(source?.syncIntervalValue ?? source?.intervalValue) ?? 5
  const syncIntervalUnit = readWindowUnit(source?.syncIntervalUnit ?? source?.intervalUnit) ?? 'minute'

  return `apiVersion: flink.apache.org/v1beta1
kind: FlinkDeployment
metadata:
  name: ${deploymentName}
  labels:
    app.kubernetes.io/component: lakehouse-acceleration
spec:
  image: ${readOptionalString(source?.flinkImage ?? source?.image) ?? DEFAULT_FLINK_IMAGE}
  flinkVersion: v1_18
  serviceAccount: lakehouse-platform
  flinkConfiguration:
    execution.checkpointing.interval: ${formatCheckpointInterval(syncIntervalValue, syncIntervalUnit)}
  job:
    parallelism: ${config.enabled ? 1 : 0}
    upgradeMode: stateless
    args:
      - --source-table
      - ${asset.database}.${asset.table}
      - --target-table
      - ${preview.targetDatabase}.${preview.targetTable}
      - --target-cluster
      - ${preview.targetCluster}
      - --engine
      - ${preview.engineExpression}
      - --sync-method
      - ${preview.syncModeLabel}`
}

function formatCheckpointInterval(value: number, unit: 'minute' | 'hour' | 'day' | 'month') {
  if (unit === 'hour') {
    return `${value} h`
  }
  if (unit === 'day') {
    return `${value} d`
  }
  if (unit === 'month') {
    return `${value * 30} d`
  }
  return `${value} min`
}

function resolveOrderKeys(fields: LakehouseAssetField[]) {
  const primaryKeys = fields.filter((field) => field.isPrimaryKey).map((field) => field.name)
  const fallback = fields.slice(0, 2).map((field) => field.name)
  return uniqueNames([...primaryKeys, ...fallback]).slice(0, 4)
}

function fallbackFields(asset: LakehouseAssetDetail): LakehouseAssetField[] {
  return [
    { name: 'id', type: 'bigint', isPrimaryKey: true },
    { name: `${sanitizeIdentifier(asset.table)}_name`, type: 'string' },
    { name: 'updated_at', type: 'timestamp' }
  ]
}

function pickTimeField(fields: LakehouseAssetField[]) {
  const preferred = ['updated_at', 'update_time', 'event_time', 'ts', 'timestamp', 'dt', 'created_at', 'create_time']
  for (const name of preferred) {
    const match = fields.find((field) => normalize(field.name) === normalize(name))
    if (match) {
      return match.name
    }
  }
  const fuzzy = fields.find((field) => /(time|date|dt|ts|version|updated|created)/i.test(field.name))
  return fuzzy?.name
}

function sanitizeIdentifier(value: string) {
  return value
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9_]+/g, '_')
    .replace(/^_+|_+$/g, '')
}

function sanitizeKubernetesName(value: string) {
  return sanitizeIdentifier(value).replace(/_/g, '-').slice(0, 48) || 'lakehouse'
}

function normalizeAccelerationResources(value: unknown, asset: LakehouseAssetDetail): LakehouseAccelerationPreview['resources'] {
  const record = asRecord(value)
  const fallbackName = `${sanitizeKubernetesName(asset.database)}-${sanitizeKubernetesName(asset.table)}-acceleration`
  return {
    namespace: readOptionalString(record?.namespace),
    baseName: readOptionalString(record?.baseName),
    configMapName: readOptionalString(record?.configMapName),
    flinkDeploymentName: readOptionalString(record?.flinkDeploymentName ?? record?.deploymentName) ?? fallbackName,
    cronJobName: readOptionalString(record?.cronJobName),
    jobManagerPodPrefix: readOptionalString(record?.jobManagerPodPrefix),
    taskManagerPodPrefix: readOptionalString(record?.taskManagerPodPrefix),
    labelSelector: readOptionalString(record?.labelSelector)
  }
}

function toReplicatedClickHouseEngine(expression: string) {
  const normalized = expression.trim()
  const path = "'/clickhouse/{installation}/{cluster}/tables/{shard}/{database}/{table}'"
  const replica = "'{replica}'"
  const replacing = normalized.match(/ReplacingMergeTree\s*\(([^)]*)\)/i)
  if (replacing) {
    const version = replacing[1]?.trim()
    return version
      ? `ReplicatedReplacingMergeTree(${path}, ${replica}, \`${version.replace(/`/g, '')}\`)`
      : `ReplicatedReplacingMergeTree(${path}, ${replica})`
  }
  return `ReplicatedMergeTree(${path}, ${replica})`
}

function buildDistributedShardingSql(orderByLabel: string) {
  const keys = orderByLabel
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean)
  if (!keys.length || keys[0] === 'tuple()') {
    return 'rand()'
  }
  return `cityHash64(${keys.map((key) => `\`${key.replace(/`/g, '')}\``).join(', ')})`
}

function escapeClickHouseString(value: string) {
  return value.replace(/\\/g, '\\\\').replace(/'/g, "\\'")
}

function uniqueNames(values: string[]) {
  const seen = new Set<string>()
  const items: string[] = []
  for (const value of values.map((item) => item.trim()).filter(Boolean)) {
    const key = normalize(value)
    if (!key || seen.has(key)) {
      continue
    }
    seen.add(key)
    items.push(value)
  }
  return items.length ? items : ['id']
}

function normalize(value: string) {
  return value.trim().toLowerCase()
}

function readOptionalString(value: unknown) {
  const text = typeof value === 'string' ? value.trim() : value == null ? '' : String(value).trim()
  return text || undefined
}

function readFiniteNumber(value: unknown) {
  const numberValue = Number(value)
  return Number.isFinite(numberValue) ? numberValue : undefined
}

function readBoolean(value: unknown, fallback = false) {
  if (typeof value === 'boolean') {
    return value
  }
  if (typeof value === 'string') {
    const text = value.trim().toLowerCase()
    if (['true', '1', 'yes', 'on', 'enabled'].includes(text)) return true
    if (['false', '0', 'no', 'off', 'disabled'].includes(text)) return false
  }
  if (typeof value === 'number') {
    return value !== 0
  }
  return fallback
}

function readWindowUnit(value: unknown): 'minute' | 'hour' | 'day' | 'month' | undefined {
  const text = String(value ?? '').trim().toLowerCase()
  if (text === 'minute' || text === 'minutes' || text === 'min') return 'minute'
  if (text === 'hour' || text === 'hours' || text === 'h') return 'hour'
  if (text === 'day' || text === 'days' || text === 'd') return 'day'
  if (text === 'month' || text === 'months' || text === 'm') return 'month'
  return undefined
}

function readQuality(value: unknown, fallback: LakehouseAssetQuality = 'unknown'): LakehouseAssetQuality {
  const text = String(value ?? '').trim().toLowerCase()
  if (['healthy', 'success', 'normal', 'published', 'green'].includes(text)) return 'healthy'
  if (['observing', 'running', 'warning', 'gold', 'paused'].includes(text)) return 'observing'
  if (['error', 'failed', 'red', 'offline'].includes(text)) return 'error'
  return fallback
}

function normalizeEngineMode(value: unknown): LakehouseAccelerationEngineMode {
  if (value === 'replacing_merge_tree' || value === 'upsert_latest' || value === 'latest') {
    return 'replacing_merge_tree'
  }
  return 'merge_tree'
}

function inferEngineModeFromExpression(value: string | undefined): LakehouseAccelerationEngineMode | undefined {
  if (!value) {
    return undefined
  }
  return /replacingmergetree/i.test(value) ? 'replacing_merge_tree' : /mergetree/i.test(value) ? 'merge_tree' : undefined
}

function inferEngineName(expression: string) {
  if (/replacingmergetree/i.test(expression)) {
    return 'ReplacingMergeTree'
  }
  if (/mergetree/i.test(expression)) {
    return 'MergeTree'
  }
  return expression.replace(/\(.*/, '').trim()
}

function inferEngineLabel(expression: string, fallback: LakehouseAccelerationEngineMode) {
  if (/replacingmergetree/i.test(expression)) {
    return ENGINE_MODE_LABELS.replacing_merge_tree
  }
  if (/mergetree/i.test(expression)) {
    return ENGINE_MODE_LABELS.merge_tree
  }
  return ENGINE_MODE_LABELS[fallback]
}

function describeEngineExpression(expression: string, versionField: string | undefined, orderByLabel: string) {
  if (/replacingmergetree/i.test(expression)) {
    return `按 ${versionField || '版本字段'} 保留最新版本，适合最新态查询和维度覆盖。`
  }
  return `原样写入 ClickHouse，围绕 ${orderByLabel} 组织排序键，适合直接加速查询。`
}

function normalizeEngineExpression(value: string | undefined) {
  if (!value) {
    return undefined
  }
  return value.replace(/^ENGINE\s*=\s*/i, '').trim()
}

function extractReplacingVersionField(value: string | undefined) {
  if (!value) {
    return undefined
  }
  const match = value.match(/ReplacingMergeTree\s*\(([^)]+)\)/i)
  return match?.[1]?.trim()
}

function parseInterval(value: string) {
  const match = value.match(/INTERVAL\s+(\d+)\s+(MINUTE|HOUR|DAY|MONTH)/i)
  if (!match) {
    return undefined
  }
  const intervalValue = Number(match[1])
  const intervalUnit = readWindowUnit(match[2])
  if (!Number.isFinite(intervalValue) || !intervalUnit) {
    return undefined
  }
  return { value: intervalValue, unit: intervalUnit }
}

function convertToDays(value: number, unit: 'minute' | 'hour' | 'day' | 'month' | undefined) {
  if (unit === 'month') return value * 30
  if (unit === 'hour') return value / 24
  if (unit === 'minute') return value / 1440
  return value
}

function normalizeRecentRuns(value: unknown): LakehouseAssetAccelerationRun[] {
  if (!Array.isArray(value)) {
    return []
  }
  const runs: LakehouseAssetAccelerationRun[] = []
  value.forEach((item, index) => {
    const record = asRecord(item)
    if (!record) {
      return
    }
    runs.push({
      id: readOptionalString(record.id) ?? `run-${index}`,
      label: readOptionalString(record.label ?? record.name) ?? `最近同步 ${index + 1}`,
      statusLabel: readOptionalString(record.statusLabel ?? record.status) ?? '未知',
      statusTone: readQuality(record.statusTone ?? record.status, 'unknown'),
      finishedAt: readOptionalString(record.finishedAt ?? record.updatedAt),
      rowsDisplay: readOptionalString(record.rowsDisplay ?? record.rows) ?? '未知',
      lagDisplay: readOptionalString(record.lagDisplay ?? record.lag) ?? '未知',
      snapshotId: readOptionalString(record.snapshotId ?? record.snapshot) ?? '未知'
    })
  })
  return runs
}

function readArtifactContent(source: MaybeRecord | null | undefined, kind: LakehouseAccelerationArtifact['key']) {
  if (!source) {
    return undefined
  }

  const directAliasMap: Record<LakehouseAccelerationArtifact['key'], string[]> = {
    'ck-ddl': ['ckDdl', 'ckDDL', 'ddl', 'ddlPreview', 'createTableSql'],
    'flink-sql': ['flinkSql', 'flinkSQL', 'sql', 'sqlPreview', 'insertSql', 'syncSql', 'jobSql'],
    'flink-deployment': ['flinkDeployment', 'flinkDeploymentYaml', 'deploymentYaml', 'yaml', 'manifest']
  }

  const matcherMap: Record<LakehouseAccelerationArtifact['key'], string[]> = {
    'ck-ddl': ['ckddl', 'clickhouseddl', 'ddl'],
    'flink-sql': ['flinksql', 'sql'],
    'flink-deployment': ['flinkdeployment', 'deploymentyaml', 'yaml']
  }

  for (const candidate of collectArtifactContainers(source)) {
    if (Array.isArray(candidate)) {
      const matched = candidate
        .map((item) => asRecord(item))
        .find((item) => matchesArtifact(item, matcherMap[kind]))
      const content = matched ? readOptionalString(matched.content ?? matched.value ?? matched.sql ?? matched.yaml ?? matched.body) : undefined
      if (content) {
        return content
      }
      continue
    }
    const record = asRecord(candidate)
    if (!record) {
      continue
    }
    for (const alias of directAliasMap[kind]) {
      const direct = readOptionalString(record[alias])
      if (direct) {
        return direct
      }
    }
  }

  return undefined
}

function collectArtifactContainers(source: MaybeRecord) {
  return [
    source,
    source.artifacts,
    source.outputs,
    source.previewArtifacts,
    source.generatedArtifacts,
    source.clickhouse,
    source.ck,
    source.flink,
    source.deployment
  ]
}

function matchesArtifact(item: MaybeRecord | null | undefined, matchers: string[]) {
  if (!item) {
    return false
  }
  const tokens = [
    item.key,
    item.type,
    item.kind,
    item.name,
    item.label,
    item.title
  ]
    .map((value) => normalizeToken(String(value ?? '')))
    .filter(Boolean)

  return tokens.some((token) => matchers.some((matcher) => token.includes(matcher)))
}

function normalizeToken(value: string) {
  return value.trim().toLowerCase().replace(/[^a-z0-9]+/g, '')
}

function asRecord(value: unknown): MaybeRecord | null {
  return value && typeof value === 'object' && !Array.isArray(value) ? (value as MaybeRecord) : null
}

function toClickHouseType(value: string) {
  const text = value.trim().toLowerCase()
  if (/(bigint|int8|int64|long)/.test(text)) return 'Int64'
  if (/(int|integer|smallint|int32)/.test(text)) return 'Int32'
  if (/(double|float|real)/.test(text)) return 'Float64'
  if (/(decimal|numeric)/.test(text)) return 'Decimal(18, 2)'
  if (/(timestamp|datetime)/.test(text)) return 'DateTime'
  if (/(date)/.test(text)) return 'Date'
  if (/(bool|boolean)/.test(text)) return 'UInt8'
  return 'String'
}
