import YAML from 'yaml'
import type { UsableSourceTable } from '../api/client'
import type { CdcYamlCaptureScope, CdcYamlRouteMode, CdcYamlTableTransform } from '../types/domain'

export type CdcYamlUpgradeMode = 'savepoint' | 'last-state' | 'stateless'

export interface CdcYamlPreviewForm {
  name: string
  captureScope: CdcYamlCaptureScope
  sourceDatabase: string
  sourceTableIds: string[]
  targetDatabase: string
  targetTable: string
  routeMode: CdcYamlRouteMode
  schemaEvolution: string
  icebergFormatVersion: string
  startupMode: string
  startupTimestampMillis: string
  startupOffsetFile: string
  startupOffsetPos: string
  serverId: string
  serverTimeZone: string
  upgradeMode: CdcYamlUpgradeMode
  checkpointInterval: string
  parallelism: number
  taskManagerReplicas: number
  tableTransforms: CdcYamlTableTransform[]
}

export interface CdcYamlPreviewContext {
  form: CdcYamlPreviewForm
  sourceType: 'mysql' | 'mongodb' | 'lakehouse' | 'unknown'
  targetType: 'mysql' | 'mongodb' | 'lakehouse' | 'unknown'
  sourceTables: ReadonlyArray<UsableSourceTable>
}

export interface CdcYamlPreviewArtifacts {
  sql: string
  flinkDeploymentYaml: string
}

export function patchCdcYamlPreview(
  artifacts: CdcYamlPreviewArtifacts,
  context: CdcYamlPreviewContext
): CdcYamlPreviewArtifacts {
  if (!pipelineMatchesEndpoints(artifacts.sql, context)) {
    return artifacts
  }
  return {
    sql: patchPipelineYaml(artifacts.sql, context),
    flinkDeploymentYaml: patchFlinkDeploymentYaml(artifacts.flinkDeploymentYaml, context)
  }
}

function pipelineMatchesEndpoints(yaml: string, context: CdcYamlPreviewContext) {
  const document = YAML.parseDocument(yaml || '{}')
  if (document.errors.length > 0) return false
  const sourceType = String(document.getIn(['source', 'type']) ?? '')
  const sinkType = String(document.getIn(['sink', 'type']) ?? '')
  const expectedSinkType = context.targetType === 'lakehouse' ? 'iceberg' : context.targetType
  return sourceType === context.sourceType && sinkType === expectedSinkType
}

function patchPipelineYaml(yaml: string, context: CdcYamlPreviewContext) {
  return updateYamlDocument(yaml, (document) => {
    const { form } = context
    const selectedTables = selectedSourceTables(form, context.sourceTables)
    const defaultNameSource = form.captureScope === 'database'
      ? form.sourceDatabase.trim()
      : selectedTables[0]?.tableName ?? form.sourceDatabase.trim()
    setScalar(document, ['pipeline', 'name'], form.name.trim() || `${defaultNameSource}-cdc-yaml`)
    setScalar(document, ['pipeline', 'parallelism'], positiveInteger(form.parallelism, 1))

    if (context.targetType === 'lakehouse') {
      setScalar(document, ['pipeline', 'schema.change.behavior'], form.schemaEvolution)
      setScalar(document, ['sink', 'table.properties.format-version'], form.icebergFormatVersion)
    }

    if (context.sourceType === 'mysql') {
      if (form.serverId.trim()) {
        setScalar(document, ['source', 'server-id'], form.serverId.trim())
      }
      setScalar(document, ['source', 'server-time-zone'], form.serverTimeZone.trim() || 'Asia/Shanghai')
    }
    setScalar(document, ['source', 'scan.startup.mode'], form.startupMode)
    updateStartupOptions(document, form)
    updateSourceSelector(document, context)
    updateRoute(document, context)
    updateTransforms(document, context)
  })
}

function patchFlinkDeploymentYaml(yaml: string, context: CdcYamlPreviewContext) {
  return updateYamlDocument(yaml, (document) => {
    const { form } = context
    const parallelism = positiveInteger(form.parallelism, 1)
    setScalar(document, ['spec', 'job', 'parallelism'], parallelism)
    setScalar(document, ['spec', 'job', 'upgradeMode'], form.upgradeMode)
    setScalar(document, ['spec', 'flinkConfiguration', 'parallelism.default'], String(parallelism))
    setScalar(document, ['spec', 'flinkConfiguration', 'table.exec.resource.default-parallelism'], String(parallelism))
    setScalar(document, ['spec', 'flinkConfiguration', 'execution.checkpointing.interval'], form.checkpointInterval)
    setScalar(document, ['spec', 'taskManager', 'replicas'], positiveInteger(form.taskManagerReplicas, 1))
  })
}

function updateStartupOptions(document: YAML.Document, form: CdcYamlPreviewForm) {
  if (form.startupMode === 'timestamp' && form.startupTimestampMillis.trim()) {
    setScalar(document, ['source', 'scan.startup.timestamp-millis'], form.startupTimestampMillis.trim())
  } else {
    deletePath(document, ['source', 'scan.startup.timestamp-millis'])
  }

  if (form.startupMode === 'specific-offset') {
    setOrDeleteScalar(document, ['source', 'scan.startup.specific-offset.file'], form.startupOffsetFile.trim())
    setOrDeleteScalar(document, ['source', 'scan.startup.specific-offset.pos'], form.startupOffsetPos.trim())
  } else {
    deletePath(document, ['source', 'scan.startup.specific-offset.file'])
    deletePath(document, ['source', 'scan.startup.specific-offset.pos'])
  }
}

function updateSourceSelector(document: YAML.Document, context: CdcYamlPreviewContext) {
  const { form } = context
  const database = form.sourceDatabase.trim()
  if (!database) return

  const selectedTables = selectedSourceTables(form, context.sourceTables)
  const selector = sourceSelector(database, selectedTables, form.captureScope)
  if (!selector) return
  if (context.sourceType === 'mongodb') {
    setScalar(document, ['source', 'database'], database)
    setScalar(document, ['source', 'collections'], selector)
  } else if (context.sourceType === 'mysql') {
    setScalar(document, ['source', 'tables'], selector)
  }
}

function updateRoute(document: YAML.Document, context: CdcYamlPreviewContext) {
  const { form } = context
  const database = form.targetDatabase.trim()
  if (!database) return
  // The sink database is an endpoint setting, independent of whether the
  // route uses the generated convention or a user-authored sink-table. The
  // legacy form keeps custom route text intact, but still mirrors a target
  // database edit into the sink block for both MongoDB and Iceberg targets.
  setScalar(document, ['sink', 'database'], database)
  // A custom route is authored directly in pipeline.yaml. Keep it intact
  // while other form fields (for example parallelism) are mirrored into the
  // artifact; this is the legacy console's route ownership rule.
  if (form.routeMode === 'custom') return
  const selectedTables = selectedSourceTables(form, context.sourceTables)
  const routeTable = selectedTables[0]
  const expandsNames = form.captureScope === 'database' || selectedTables.length > 1
  let sinkTable = ''
  if (expandsNames) {
    sinkTable = `${database}.<>`
    setScalar(document, ['route', 0, 'replace-symbol'], '<>')
  } else if (routeTable) {
    const targetName = form.routeMode === 'database-prefix'
      ? `${routeTable.databaseName || form.sourceDatabase}_${routeTable.tableName}`
      : form.targetTable.trim() || routeTable.tableName
    sinkTable = `${database}.${form.routeMode === 'database-prefix' ? sqlIdentifier(targetName) : targetName}`
    deletePath(document, ['route', 0, 'replace-symbol'])
  }
  if (sinkTable) {
    setScalar(document, ['route', 0, 'sink-table'], sinkTable)
  }

  const sourceDatabase = form.sourceDatabase.trim()
  if (sourceDatabase) {
    const sourceSelectorValue = sourceSelector(sourceDatabase, selectedTables, form.captureScope)
    if (sourceSelectorValue) setScalar(document, ['route', 0, 'source-table'], sourceSelectorValue)
  }
}

function updateTransforms(document: YAML.Document, context: CdcYamlPreviewContext) {
  if (context.targetType !== 'lakehouse' || document.getIn(['transform']) === undefined) return

  const { form } = context
  const selectedTables = selectedSourceTables(form, context.sourceTables)
  const rules = new Map(form.tableTransforms.map((rule) => [rule.sourceTableId, rule]))
  const configuredRules = form.tableTransforms.filter(hasConfiguredRule)
  const dynamicProjection = form.captureScope === 'database' || (selectedTables.length > 1 && configuredRules.length === 0)

  if (dynamicProjection) {
    const selector = sourceSelector(form.sourceDatabase.trim(), selectedTables, form.captureScope)
    document.setIn(['transform'], [{
      'source-table': selector,
      projection: buildProjection(context.sourceType, selectedTables[0], undefined, true)
    }])
    return
  }

  const transforms = selectedTables.map((table) => {
    const rule = rules.get(table.id)
    const transform: Record<string, string> = {
      'source-table': `${table.databaseName}.${table.tableName}`,
      projection: buildProjection(context.sourceType, table, rule, false)
    }
    const filter = rule?.filter?.trim()
    const primaryKeys = joinFields(rule?.primaryKeys)
    const partitionKeys = joinFields(rule?.partitionKeys)
    if (filter) transform.filter = filter
    if (primaryKeys) transform['primary-keys'] = primaryKeys
    if (partitionKeys) transform['partition-keys'] = partitionKeys
    return transform
  })
  if (transforms.length > 0) document.setIn(['transform'], transforms)
}

function buildProjection(
  sourceType: CdcYamlPreviewContext['sourceType'],
  table: UsableSourceTable | undefined,
  rule: CdcYamlTableTransform | undefined,
  dynamicTable: boolean
) {
  if (!table && !dynamicTable) return ''
  const dataSource = dynamicTable
    ? `'${sourceType}.' || __namespace_name__ || '.' || __table_name__ AS data_source`
    : `'${sourceType}.${table?.databaseName}.${table?.tableName}' AS data_source`
  const expressions = (rule?.partitionExpressions ?? [])
    .filter((item) => item.field.trim() && item.expression.trim())
    .map((item) => `${item.expression.trim()} AS ${item.field.trim()}`)
  return [
    '*',
    dataSource,
    'localtimestamp AS ingest_ts',
    "'CDC' AS cdc_op",
    'CAST(localtimestamp AS TIMESTAMP) AS cdc_op_ts',
    'CAST(NULL AS TIMESTAMP) AS window_start',
    'CAST(NULL AS TIMESTAMP) AS window_end',
    "DATE_FORMAT(localtimestamp, 'yyyyMMddHHmmss') AS batch_id",
    ...expressions
  ].join(', ')
}

function selectedSourceTables(form: CdcYamlPreviewForm, tables: ReadonlyArray<UsableSourceTable>) {
  const tablesByID = new Map(tables.map((table) => [table.id, table]))
  return form.sourceTableIds
    .map((tableID) => tablesByID.get(tableID))
    .filter((table): table is UsableSourceTable => Boolean(table && (!form.sourceDatabase || table.databaseName === form.sourceDatabase)))
}

function sourceSelector(database: string, tables: ReadonlyArray<UsableSourceTable>, scope: CdcYamlCaptureScope) {
  if (scope === 'database') return `${database}.\\.*`
  if (tables.length > 1) {
    const names = tables.map((table) => escapeRegex(table.tableName)).join('|')
    return `${database}.(${names})`
  }
  return tables[0] ? `${database}.${tables[0].tableName}` : ''
}

function updateYamlDocument(yaml: string, updater: (document: YAML.Document) => void) {
  const document = YAML.parseDocument(yaml || '{}')
  if (document.errors.length > 0) return yaml
  updater(document)
  return document.toString()
}

function setScalar(document: YAML.Document, path: Array<string | number>, value: string | number) {
  document.setIn(path, value)
}

function setOrDeleteScalar(document: YAML.Document, path: Array<string | number>, value: string) {
  if (value) {
    setScalar(document, path, value)
    return
  }
  deletePath(document, path)
}

function deletePath(document: YAML.Document, path: Array<string | number>) {
  if (document.getIn(path) !== undefined) document.deleteIn(path)
}

function positiveInteger(value: number, fallback: number) {
  return Number.isFinite(Number(value)) && Number(value) > 0 ? Math.floor(Number(value)) : fallback
}

function joinFields(values: string[] | undefined) {
  return (values ?? []).map((value) => value.trim()).filter(Boolean).join(', ')
}

function hasConfiguredRule(rule: CdcYamlTableTransform) {
  return Boolean(
    rule.primaryKeys !== undefined ||
    rule.partitionKeys !== undefined ||
    rule.partitionExpressions !== undefined ||
    rule.filter?.trim()
  )
}

function escapeRegex(value: string) {
  const special = new Set(['.', '*', '+', '?', '^', '$', '{', '}', '(', ')', '|', '[', ']', '\\'])
  return [...value].map((character) => special.has(character) ? `\\${character}` : character).join('')
}

function sqlIdentifier(value: string) {
  let normalized = ''
  let separatorPending = false
  for (const character of value.toLowerCase()) {
    const isLetter = character >= 'a' && character <= 'z'
    const isDigit = character >= '0' && character <= '9'
    if (isLetter || isDigit || character === '_') {
      if (separatorPending && normalized) normalized += '_'
      normalized += character
      separatorPending = false
    } else if (normalized) {
      separatorPending = true
    }
  }
  while (normalized.startsWith('_')) normalized = normalized.slice(1)
  while (normalized.endsWith('_')) normalized = normalized.slice(0, -1)
  return (normalized || 'lakehouse_snapshot').slice(0, 63)
}
