import YAML from 'yaml'
import type { UsableSourceTable } from '../components/legacy-form-types'
import type { CdcYamlCaptureScope, CdcYamlTableTransform } from '../components/legacy-form-types'
import type { CdcRouteMode } from './cdcTargetMapping'
import {
  parseMySqlConnectionOptions,
  readMysqlYamlConnectionOptions,
  YAML_JDBC_CONNECTION_KEYS,
} from '../mysqlConnectionOptions'

type CdcYamlEndpointType = 'lakehouse' | 'mongodb' | 'mysql' | 'postgresql' | 'unknown'
type CdcYamlUpgradeMode = 'savepoint' | 'last-state' | 'stateless'

interface CdcYamlFormValues {
  name: string
  sourceId: string
  targetSourceId: string
  captureScope: CdcYamlCaptureScope
  sourceDatabase: string
  sourceTableId: string
  sourceTableIds: string[]
  targetCatalog: string
  targetDatabase: string
  targetTable: string
  routeMode: CdcRouteMode
  schemaEvolution: 'lenient' | 'evolve' | 'try_evolve' | 'exception' | 'ignore'
  icebergFormatVersion: '2'
  startupMode: 'initial' | 'earliest-offset' | 'latest-offset' | 'specific-offset' | 'timestamp'
  startupTimestampMillis: string
  startupOffsetFile: string
  startupOffsetPos: string
  serverId: string
  serverTimeZone: string
  mysqlConnectionOptions?: string
  mysqlConnectionInherit?: boolean
  mysqlSslMode?: string
  mysqlAllowPublicKeyRetrieval?: boolean
  mysqlExtraOptions?: string
  upgradeMode: CdcYamlUpgradeMode
  checkpointInterval: '30s' | '60s' | '5min'
  parallelism: number
  taskManagerReplicas: number
  tableTransforms: CdcYamlTableTransform[]
}

interface ParseContext {
  sourceTables: ReadonlyArray<UsableSourceTable>
  sourceType: CdcYamlEndpointType
  targetType: CdcYamlEndpointType
  current: CdcYamlFormValues
}

interface ArtifactTexts {
  sql: string
  flinkDeploymentYaml: string
}

export function readCdcYamlFormFromArtifacts(
  artifacts: ArtifactTexts,
  context: ParseContext
): CdcYamlFormValues {
  const pipeline = parseObject(artifacts.sql)
  const deployment = parseObject(artifacts.flinkDeploymentYaml)
  const source = asRecord(pipeline.source)
  const sink = asRecord(pipeline.sink)
  const route = firstRecord(pipeline.route)
  const pipelineConfig = asRecord(pipeline.pipeline)
  const spec = asRecord(deployment.spec)
  const job = asRecord(spec.job)
  const flinkConfiguration = asRecord(spec.flinkConfiguration)

  const sourceSelector = textValue(
    context.sourceType === 'mongodb' ? source.collections : source.tables
  )
  const selector = parseSelector(sourceSelector, textValue(source.database))
  const sourceDatabase = selector.database || context.current.sourceDatabase
  const captureScope = selector.isDatabaseScope
    ? 'database'
    : sourceSelector
      ? 'table'
      : context.current.captureScope
  const sourceTableIds = captureScope === 'database'
    ? []
    : resolveTableIds(context.sourceTables, sourceDatabase, selector.tableSelector)
  const selectedTableIds = sourceTableIds.length > 0
    ? sourceTableIds
    : captureScope === 'table'
      ? context.current.sourceTableIds
      : []

  const targetRoute = parseRouteTarget(textValue(route['sink-table']))
  const sinkDatabase = textValue(sink.database)
  const targetDatabase = context.targetType === 'lakehouse'
    ? targetRoute.database || sinkDatabase || context.current.targetDatabase
    : sinkDatabase || targetRoute.database || context.current.targetDatabase
  const targetTable = targetRoute.table === '<>' ? '' : targetRoute.table || context.current.targetTable
  const routeMode = inferRouteMode(
    context,
    targetTable,
    selectedTableIds,
    context.sourceTables,
    targetRoute.table
  )

  const upgradeMode = readUpgradeMode(job.upgradeMode, context.current.upgradeMode)
  const parallelism = positiveInteger(
    // pipeline.yaml is the editable CDC artifact. Prefer its explicit value
    // over the deployment copy so artifact edits round-trip into the form.
    pipelineConfig.parallelism ?? job.parallelism,
    context.current.parallelism
  )
  const checkpointInterval = readCheckpointInterval(
    flinkConfiguration['execution.checkpointing.interval'],
    context.current.checkpointInterval
  )
  const tableManagerReplicas = positiveInteger(
    asRecord(spec.taskManager).replicas,
    context.current.taskManagerReplicas
  )

  const currentMysqlOptions = context.current.mysqlConnectionOptions ?? ''
  const currentMysql = parseMySqlConnectionOptions(currentMysqlOptions)
  const yamlMysql = context.sourceType === 'mysql'
    ? readMysqlYamlConnectionOptions(source)
    : null
  const hasYamlMysql = Boolean(yamlMysql?.mysqlConnectionOptions.trim())
  const mysqlLines: string[] = []
  if (hasYamlMysql && yamlMysql) {
    mysqlLines.push(yamlMysql.mysqlConnectionOptions)
    const yamlKeys = new Set<string>(YAML_JDBC_CONNECTION_KEYS)
    const preservedExtras = currentMysql.extraEntries.filter((entry) =>
      !yamlKeys.has(entry.key) &&
      !(entry.key === 'tls' && yamlMysql.sslMode !== undefined)
    )
    if (preservedExtras.length > 0) {
      mysqlLines.push(
        preservedExtras.map((entry) => `${entry.key}=${entry.value}`).join('\n')
      )
    }
  }
  const mysqlConnectionOptions = hasYamlMysql
    ? mysqlLines.join('\n')
    : currentMysqlOptions
  const parsedMysql = parseMySqlConnectionOptions(mysqlConnectionOptions)

  return {
    ...context.current,
    mysqlConnectionOptions,
    mysqlConnectionInherit: !mysqlConnectionOptions.trim(),
    mysqlSslMode: parsedMysql.sslMode,
    mysqlAllowPublicKeyRetrieval: parsedMysql.allowPublicKeyRetrieval,
    mysqlExtraOptions: parsedMysql.extraOptions,
    name: textValue(pipelineConfig.name) || context.current.name,
    captureScope,
    sourceDatabase,
    sourceTableIds: selectedTableIds,
    sourceTableId: selectedTableIds[0] ?? '',
    targetCatalog: textValue(sink.catalog) || context.current.targetCatalog,
    targetDatabase,
    targetTable,
    routeMode,
    schemaEvolution: readSchemaEvolution(
      pipelineConfig['schema.change.behavior'],
      context.current.schemaEvolution
    ),
    icebergFormatVersion: readIcebergVersion(
      sink['table.properties.format-version'],
      context.current.icebergFormatVersion
    ),
    startupMode: readStartupMode(
      source['scan.startup.mode'],
      context.current.startupMode
    ),
    startupTimestampMillis: textValue(source['scan.startup.timestamp-millis']) || '',
    startupOffsetFile: textValue(source['scan.startup.specific-offset.file']) || '',
    startupOffsetPos: textValue(source['scan.startup.specific-offset.pos']) || '',
    serverId: textValue(source['server-id']) || '',
    serverTimeZone: textValue(source['server-time-zone']) || context.current.serverTimeZone,
    upgradeMode,
    checkpointInterval,
    parallelism,
    taskManagerReplicas: tableManagerReplicas,
    tableTransforms: context.targetType === 'lakehouse'
      ? parseTableTransforms(
          pipeline.transform,
          context.sourceTables,
          selectedTableIds,
          sourceDatabase,
          context.current.tableTransforms
        )
      : []
  }
}

function parseObject(value: string): Record<string, unknown> {
  try {
    const document = YAML.parseDocument(value || '{}')
    if (document.errors.length > 0) return {}
    return asRecord(document.toJS())
  } catch {
    return {}
  }
}

function asRecord(value: unknown): Record<string, unknown> {
  return value && typeof value === 'object' && !Array.isArray(value)
    ? value as Record<string, unknown>
    : {}
}

function firstRecord(value: unknown): Record<string, unknown> {
  if (!Array.isArray(value)) return {}
  return asRecord(value[0])
}

function textValue(value: unknown) {
  return value === undefined || value === null ? '' : String(value).trim()
}

function positiveInteger(value: unknown, fallback: number) {
  const parsed = Number(value)
  return Number.isFinite(parsed) && parsed > 0 ? Math.floor(parsed) : fallback
}

function parseSelector(value: string, fallbackDatabase: string) {
  const normalized = value.trim()
  const separator = normalized.indexOf('.')
  if (separator < 0) {
    return {
      database: fallbackDatabase,
      tableSelector: normalized,
      isDatabaseScope: isWildcard(normalized)
    }
  }
  const database = normalized.slice(0, separator).trim()
  const tableSelector = normalized.slice(separator + 1).trim()
  return {
    database: database || fallbackDatabase,
    tableSelector,
    isDatabaseScope: isWildcard(tableSelector)
  }
}

function isWildcard(value: string) {
  const normalized = value.split('\\').join('').trim()
  return normalized === '*' || normalized === '.*'
}

function resolveTableIds(
  tables: ReadonlyArray<UsableSourceTable>,
  database: string,
  selector: string
) {
  if (!selector) return []
  return tables
    .filter((table) => table.databaseName === database && selectorMatches(selector, table.tableName))
    .map((table) => table.id)
}

function selectorMatches(selector: string, tableName: string) {
  const normalized = selector.split('\\').join('').trim()
  if (isWildcard(normalized)) return true
  if (normalized.startsWith('(') && normalized.endsWith(')')) {
    return normalized
      .slice(1, -1)
      .split('|')
      .map((name: string) => name.trim())
      .includes(tableName)
  }
  return normalized === tableName
}

function parseRouteTarget(value: string) {
  if (!value) return { database: '', table: '' }
  const separator = value.indexOf('.')
  if (separator < 0) return { database: '', table: value }
  return {
    database: value.slice(0, separator).trim(),
    table: value.slice(separator + 1).trim()
  }
}

function inferRouteMode(
  context: ParseContext,
  targetTable: string,
  sourceTableIds: string[],
  sourceTables: ReadonlyArray<UsableSourceTable>,
  rawTargetTable: string
): CdcRouteMode {
  // A task whose route was authored directly in pipeline.yaml keeps the
  // legacy custom mode. The form treats it as read-only instead of guessing a
  // route from whichever table currently happens to be selected.
  if (context.current.routeMode === 'custom') {
    return 'custom'
  }
  if (context.targetType !== 'lakehouse' || !targetTable || rawTargetTable === '<>') {
    return context.current.routeMode
  }
  if (sourceTableIds.length !== 1) return 'same-name'
  const sourceTable = sourceTables.find((table) => table.id === sourceTableIds[0])
  if (!sourceTable) return context.current.routeMode
  if (targetTable === sourceTable.tableName) return 'same-name'
  if (targetTable === `${sourceTable.databaseName}_${sourceTable.tableName}`) {
    return 'database-prefix'
  }
  return 'custom-table'
}

function readUpgradeMode(value: unknown, fallback: CdcYamlUpgradeMode) {
  const mode = textValue(value)
  return mode === 'savepoint' || mode === 'last-state' || mode === 'stateless' ? mode : fallback
}

function readStartupMode(value: unknown, fallback: CdcYamlFormValues['startupMode']) {
  const mode = textValue(value)
  return mode === 'initial' ||
    mode === 'earliest-offset' ||
    mode === 'latest-offset' ||
    mode === 'specific-offset' ||
    mode === 'timestamp'
    ? mode
    : fallback
}

function readSchemaEvolution(
  value: unknown,
  fallback: CdcYamlFormValues['schemaEvolution']
) {
  const mode = textValue(value)
  return mode === 'lenient' ||
    mode === 'evolve' ||
    mode === 'try_evolve' ||
    mode === 'exception' ||
    mode === 'ignore'
    ? mode
    : fallback
}

function readIcebergVersion(value: unknown, fallback: '2') {
  return textValue(value) === '2' ? '2' : fallback
}

function readCheckpointInterval(value: unknown, fallback: CdcYamlFormValues['checkpointInterval']) {
  const interval = textValue(value)
  return interval === '30s' || interval === '60s' || interval === '5min' ? interval : fallback
}

function parseTableTransforms(
  value: unknown,
  sourceTables: ReadonlyArray<UsableSourceTable>,
  selectedTableIds: string[],
  sourceDatabase: string,
  existingRules: CdcYamlTableTransform[]
) {
  if (!Array.isArray(value)) return existingRules
  const selected = new Set(selectedTableIds)
  const result = new Map<string, CdcYamlTableTransform>()
  const existing = new Map(existingRules.map((rule) => [rule.sourceTableId, rule]))

  for (const item of value) {
    const transform = asRecord(item)
    const selector = textValue(transform['source-table'])
    const parsed = parseSelector(selector, sourceDatabase)
    const matchingTables = sourceTables.filter((table) =>
      (!parsed.database || table.databaseName === parsed.database) &&
      selectorMatches(parsed.tableSelector, table.tableName)
    )
    const fields = readTransformFields(transform)
    for (const table of matchingTables) {
      if (selected.size > 0 && !selected.has(table.id)) continue
      result.set(table.id, {
        ...(existing.get(table.id) ?? { sourceTableId: table.id }),
        ...fields,
        sourceTableId: table.id
      })
    }
  }

  return [...result.values()]
}

function readTransformFields(transform: Record<string, unknown>): Partial<CdcYamlTableTransform> {
  const primaryKeys = readFieldList(transform['primary-keys'])
  const partitionKeys = readFieldList(transform['partition-keys'])
  const filter = textValue(transform.filter)
  const partitionExpressions = parseProjectionExpressions(textValue(transform.projection))
  const result: Partial<CdcYamlTableTransform> = {}
  if (transform['primary-keys'] !== undefined) result.primaryKeys = primaryKeys
  if (transform['partition-keys'] !== undefined) result.partitionKeys = partitionKeys
  if (filter) result.filter = filter
  if (partitionExpressions.length > 0) result.partitionExpressions = partitionExpressions
  return result
}

function readFieldList(value: unknown) {
  if (Array.isArray(value)) return value.map(textValue).filter(Boolean)
  return textValue(value)
    .split(',')
    .map((field) => field.trim())
    .filter(Boolean)
}

function parseProjectionExpressions(projection: string) {
  if (!projection) return []
  const standardFields = new Set([
    'data_source',
    'ingest_ts',
    'cdc_op',
    'cdc_op_ts',
    'window_start',
    'window_end',
    'batch_id'
  ])
  const result: Array<{ field: string; expression: string }> = []
  for (const item of splitTopLevelComma(projection)) {
    const aliasPosition = item.toLocaleUpperCase().lastIndexOf(' AS ')
    if (aliasPosition < 0) continue
    const expression = item.slice(0, aliasPosition).trim()
    const field = item.slice(aliasPosition + 4).trim()
    if (!expression || !field || field === '*' || standardFields.has(field.toLocaleLowerCase())) {
      continue
    }
    result.push({ field, expression })
  }
  return result
}

function splitTopLevelComma(value: string) {
  const result: string[] = []
  let start = 0
  let depth = 0
  let quote = ''
  for (let index = 0; index < value.length; index += 1) {
    const character = value[index]
    if (quote) {
      if (character === quote && value[index - 1] !== '\\') quote = ''
      continue
    }
    if (character === "'" || character === '"') {
      quote = character
      continue
    }
    if (character === '(') depth += 1
    if (character === ')') depth = Math.max(0, depth - 1)
    if (character === ',' && depth === 0) {
      result.push(value.slice(start, index).trim())
      start = index + 1
    }
  }
  result.push(value.slice(start).trim())
  return result.filter(Boolean)
}
