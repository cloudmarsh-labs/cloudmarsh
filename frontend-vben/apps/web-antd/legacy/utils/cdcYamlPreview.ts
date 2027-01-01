import YAML from 'yaml'
import {
  mysqlConnectionOptionsToCdcProperties,
  YAML_JDBC_CONNECTION_KEYS,
} from '../../src/views/lakehouse/mysqlConnectionOptions'
import type { UsableSourceTable } from '../api/client'
import type { CdcYamlCaptureScope, CdcYamlRouteMode, CdcYamlTableTransform } from '../types/domain'

export type CdcYamlUpgradeMode = 'savepoint' | 'last-state' | 'stateless'

export interface CdcYamlPreviewResources {
  jobManagerCpu?: string
  jobManagerMemory?: string
  taskManagerCpu?: string
  taskManagerMemory?: string
  parallelism?: number
  taskManagerReplicas?: number
}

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
  mysqlConnectionOptions?: string
  upgradeMode: CdcYamlUpgradeMode
  checkpointInterval: string
  parallelism: number
  taskManagerReplicas: number
  resources?: CdcYamlPreviewResources
  tableTransforms: CdcYamlTableTransform[]
}

export interface CdcYamlPreviewContext {
  form: CdcYamlPreviewForm
  sourceType: 'mysql' | 'mongodb' | 'lakehouse' | 'unknown'
  targetType: 'mysql' | 'mongodb' | 'lakehouse' | 'unknown'
  sourceTables: ReadonlyArray<UsableSourceTable>
  sourceConnectionOptions?: string
}

export interface CdcYamlPreviewArtifacts {
  sql: string
  flinkDeploymentYaml: string
}

export function patchCdcYamlPreview(
  artifacts: CdcYamlPreviewArtifacts,
  context: CdcYamlPreviewContext,
  previousForm?: CdcYamlPreviewForm
): CdcYamlPreviewArtifacts {
  if (!previousForm) {
    if (!pipelineMatchesEndpoints(artifacts.sql, context)) {
      return artifacts
    }
    return {
      sql: patchPipelineYaml(artifacts.sql, context),
      flinkDeploymentYaml: patchFlinkDeploymentYaml(artifacts.flinkDeploymentYaml, context)
    }
  }
  const pipelineMatches = pipelineMatchesEndpoints(artifacts.sql, context)
  return {
    sql: pipelineMatches
      ? patchPipelineYamlForEdit(artifacts.sql, context, previousForm)
      : artifacts.sql,
    flinkDeploymentYaml: patchFlinkDeploymentYamlForEdit(
      artifacts.flinkDeploymentYaml,
      context,
      previousForm
    )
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
      const mysqlProperties = mysqlConnectionOptionsToCdcProperties(
        context.sourceConnectionOptions,
        form.mysqlConnectionOptions
      )
      const properties = new Map(mysqlProperties)
      for (const key of YAML_JDBC_CONNECTION_KEYS) {
        const path = ['source', `jdbc.properties.${key}`]
        const value = properties.get(key)
        if (value !== undefined) {
          setScalar(document, path, value)
        } else {
          deletePath(document, path)
        }
      }
      const sslMode = properties.get('sslMode')
      if (sslMode !== undefined) {
        setScalar(document, ['source', 'debezium.database.ssl.mode'], sslMode.toLowerCase())
      } else {
        deletePath(document, ['source', 'debezium.database.ssl.mode'])
      }
    }
    setScalar(document, ['source', 'scan.startup.mode'], form.startupMode)
    updateStartupOptions(document, form)
    updateSourceSelector(document, context)
    updateRoute(document, context)
    updateTransforms(document, context)
  })
}

function patchPipelineYamlForEdit(
  yaml: string,
  context: CdcYamlPreviewContext,
  previousForm: CdcYamlPreviewForm
) {
  const { form } = context
  const pipelineKeys: Array<keyof CdcYamlPreviewForm> = [
    'name',
    'parallelism',
    'schemaEvolution',
    'icebergFormatVersion',
    'serverId',
    'serverTimeZone',
    'startupMode',
    'startupTimestampMillis',
    'startupOffsetFile',
    'startupOffsetPos',
    'captureScope',
    'sourceDatabase',
    'sourceTableIds',
    'targetDatabase',
    'targetTable',
    'routeMode',
    'tableTransforms'
  ]
  if (pipelineKeys.every(
    (key) => JSON.stringify(form[key]) === JSON.stringify(previousForm[key])
  )) {
    return yaml
  }
  return updateYamlDocument(yaml, (document) => {
    const { form } = context
    const changed = (key: keyof CdcYamlPreviewForm) =>
      JSON.stringify(form[key]) !== JSON.stringify(previousForm[key])

    if (changed('name')) {
      const selectedTables = selectedSourceTables(form, context.sourceTables)
      const defaultNameSource = form.captureScope === 'database'
        ? form.sourceDatabase.trim()
        : selectedTables[0]?.tableName ?? form.sourceDatabase.trim()
      setScalar(document, ['pipeline', 'name'], form.name.trim() || `${defaultNameSource}-cdc-yaml`)
    }
    if (changed('parallelism')) {
      setScalar(document, ['pipeline', 'parallelism'], positiveInteger(form.parallelism, 1))
    }
    if (context.targetType === 'lakehouse') {
      if (changed('schemaEvolution')) {
        setScalar(document, ['pipeline', 'schema.change.behavior'], form.schemaEvolution)
      }
      if (changed('icebergFormatVersion')) {
        setScalar(document, ['sink', 'table.properties.format-version'], form.icebergFormatVersion)
      }
    }
    if (context.sourceType === 'mysql') {
      if (changed('serverId') && form.serverId.trim()) {
        setScalar(document, ['source', 'server-id'], form.serverId.trim())
      }
      if (changed('serverTimeZone')) {
        setScalar(document, ['source', 'server-time-zone'], form.serverTimeZone.trim() || 'Asia/Shanghai')
      }
      // Connection options and SSL stay owned by the artifact in edit mode.
    }
    const startupModeChanged = changed('startupMode')
    if (startupModeChanged) {
      setScalar(document, ['source', 'scan.startup.mode'], form.startupMode)
    }
    if (startupModeChanged || changed('startupTimestampMillis')) {
      if (form.startupMode === 'timestamp') {
        const timestamp = form.startupTimestampMillis.trim()
        if (timestamp) {
          setScalar(document, ['source', 'scan.startup.timestamp-millis'], timestamp)
        } else {
          deletePath(document, ['source', 'scan.startup.timestamp-millis'])
        }
      } else if (startupModeChanged) {
        deletePath(document, ['source', 'scan.startup.timestamp-millis'])
      }
    }
    if (startupModeChanged || changed('startupOffsetFile')) {
      if (form.startupMode === 'specific-offset') {
        setOrDeleteScalar(
          document,
          ['source', 'scan.startup.specific-offset.file'],
          form.startupOffsetFile.trim()
        )
      } else if (startupModeChanged) {
        deletePath(document, ['source', 'scan.startup.specific-offset.file'])
      }
    }
    if (startupModeChanged || changed('startupOffsetPos')) {
      if (form.startupMode === 'specific-offset') {
        setOrDeleteScalar(
          document,
          ['source', 'scan.startup.specific-offset.pos'],
          form.startupOffsetPos.trim()
        )
      } else if (startupModeChanged) {
        deletePath(document, ['source', 'scan.startup.specific-offset.pos'])
      }
    }
    if (
      changed('captureScope') ||
      changed('sourceDatabase') ||
      changed('sourceTableIds')
    ) {
      updateSourceSelector(document, context)
    }
    patchRouteForEdit(document, context, previousForm, changed)
    patchTransformsForEdit(document, context, previousForm, changed)
    // Fields not listed above (SSL, unknown custom keys) stay untouched.
  })
}

function formRouteTarget(form: CdcYamlPreviewForm, context: CdcYamlPreviewContext) {
  if (form.routeMode === 'custom') return ''
  const database = form.targetDatabase.trim()
  if (!database) return ''
  const selectedTables = selectedSourceTables(form, context.sourceTables)
  const routeTable = selectedTables[0]
  const expandsNames = form.captureScope === 'database' || selectedTables.length > 1
  if (expandsNames) return `${database}.<>`
  if (!routeTable) return ''
  const targetName = form.routeMode === 'database-prefix'
    ? `${routeTable.databaseName || form.sourceDatabase}_${routeTable.tableName}`
    : form.targetTable.trim() || routeTable.tableName
  return `${database}.${form.routeMode === 'database-prefix' ? sqlIdentifier(targetName) : targetName}`
}

function formRouteSourceSelector(form: CdcYamlPreviewForm, context: CdcYamlPreviewContext) {
  const sourceDatabase = form.sourceDatabase.trim()
  if (!sourceDatabase) return ''
  return sourceSelector(
    sourceDatabase,
    selectedSourceTables(form, context.sourceTables),
    form.captureScope
  )
}

function patchRouteForEdit(
  document: YAML.Document,
  context: CdcYamlPreviewContext,
  previousForm: CdcYamlPreviewForm,
  changed: (key: keyof CdcYamlPreviewForm) => boolean
) {
  const { form } = context
  const targetChanged =
    changed('targetDatabase') || changed('targetTable') || changed('routeMode')
  const sourceChanged =
    changed('captureScope') || changed('sourceDatabase') || changed('sourceTableIds')
  if (!targetChanged && !sourceChanged) return
  if (form.routeMode === 'custom') return
  const route = yamlSequenceItems(document.getIn(['route']))
  if (route.length === 0) return

  if (targetChanged) {
    const previousTarget = formRouteTarget(previousForm, context)
    const nextTarget = formRouteTarget(form, context)
    if (previousTarget && nextTarget && previousTarget !== nextTarget) {
      for (let index = 0; index < route.length; index += 1) {
        const existing = String(document.getIn(['route', index, 'sink-table']) ?? '')
        if (existing !== previousTarget) continue
        setScalar(document, ['route', index, 'sink-table'], nextTarget)
        if (nextTarget.endsWith('.<>')) {
          setScalar(document, ['route', index, 'replace-symbol'], '<>')
        } else if (document.getIn(['route', index, 'replace-symbol']) === '<>') {
          deletePath(document, ['route', index, 'replace-symbol'])
        }
      }
    }
  }

  if (sourceChanged) {
    const previousSource = formRouteSourceSelector(previousForm, context)
    const nextSource = formRouteSourceSelector(form, context)
    if (previousSource && nextSource && previousSource !== nextSource) {
      for (let index = 0; index < route.length; index += 1) {
        const existing = String(document.getIn(['route', index, 'source-table']) ?? '')
        if (existing !== previousSource) continue
        setScalar(document, ['route', index, 'source-table'], nextSource)
      }
    }
  }
}

function patchTransformsForEdit(
  document: YAML.Document,
  context: CdcYamlPreviewContext,
  previousForm: CdcYamlPreviewForm,
  changed: (key: keyof CdcYamlPreviewForm) => boolean
) {
  if (context.targetType !== 'lakehouse' || document.getIn(['transform']) === undefined) return
  const transformChanged = changed('tableTransforms')
  const sourceChanged =
    changed('captureScope') || changed('sourceDatabase') || changed('sourceTableIds')
  if (!transformChanged && !sourceChanged) return
  const transforms = yamlSequenceItems(document.getIn(['transform']))
  if (transforms.length === 0) return

  const { form } = context
  const selectedTables = selectedSourceTables(form, context.sourceTables)
  const previousSelectedTables = selectedSourceTables(previousForm, context.sourceTables)
  const rules = new Map(form.tableTransforms.map((rule) => [rule.sourceTableId, rule]))
  const previousRules = new Map(previousForm.tableTransforms.map((rule) => [rule.sourceTableId, rule]))
  const configuredRules = form.tableTransforms.filter(hasConfiguredRule)
  const dynamicProjection =
    form.captureScope === 'database' ||
    (selectedTables.length > 1 && configuredRules.length === 0)

  if (dynamicProjection) {
    const previousSelector = formRouteSourceSelector(previousForm, context)
    const nextSelector = formRouteSourceSelector(form, context)
    const projection = buildProjection(
      context.sourceType,
      selectedTables[0],
      undefined,
      true
    )
    for (let index = 0; index < transforms.length; index += 1) {
      const existing = String(document.getIn(['transform', index, 'source-table']) ?? '')
      const matched = sourceChanged
        ? existing === previousSelector
        : index === 0
      if (!matched) continue
      if (nextSelector && existing !== nextSelector) {
        setScalar(document, ['transform', index, 'source-table'], nextSelector)
      }
      const existingProjection = String(document.getIn(['transform', index, 'projection']) ?? '')
      if (existingProjection !== projection) {
        setScalar(document, ['transform', index, 'projection'], projection)
      }
    }
    return
  }

  for (const table of selectedTables) {
    const rule = rules.get(table.id)
    const previousRule = previousRules.get(table.id)
    const ruleChanged = JSON.stringify(rule ?? null) !== JSON.stringify(previousRule ?? null)
    if (!ruleChanged && !sourceChanged) continue
    const nextSourceTable = `${table.databaseName}.${table.tableName}`
    const previousTable = previousSelectedTables.find((item) => item.id === table.id)
    const previousSourceTable = previousTable
      ? `${previousTable.databaseName}.${previousTable.tableName}`
      : nextSourceTable
    let targetIndex = -1
    for (let index = 0; index < transforms.length; index += 1) {
      const existing = String(document.getIn(['transform', index, 'source-table']) ?? '')
      if (existing === nextSourceTable || (sourceChanged && existing === previousSourceTable)) {
        targetIndex = index
        break
      }
    }
    if (targetIndex < 0) {
      if (!sourceChanged || transforms.length > 0 && transforms.some((item: any) =>
        String(item?.get?.('source-table') ?? '')
      )) {
        continue
      }
      targetIndex = transforms.length
    }
    const expected: Record<string, string> = {
      'source-table': nextSourceTable,
      projection: buildProjection(context.sourceType, table, rule, false)
    }
    const filter = rule?.filter?.trim()
    const primaryKeys = joinFields(rule?.primaryKeys)
    const partitionKeys = joinFields(rule?.partitionKeys)
    if (filter) expected.filter = filter
    if (primaryKeys) expected['primary-keys'] = primaryKeys
    if (partitionKeys) expected['partition-keys'] = partitionKeys

    for (const [key, value] of Object.entries(expected)) {
      const existing = document.getIn(['transform', targetIndex, key])
      if (String(existing ?? '') !== value) {
        setScalar(document, ['transform', targetIndex, key], value)
      }
    }
    for (const key of ['filter', 'primary-keys', 'partition-keys']) {
      if (expected[key] !== undefined) continue
      if (document.getIn(['transform', targetIndex, key]) !== undefined) {
        deletePath(document, ['transform', targetIndex, key])
      }
    }
  }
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
    patchResourceScalars(document, form.resources)
  })
}

function patchFlinkDeploymentYamlForEdit(
  yaml: string,
  context: CdcYamlPreviewContext,
  previousForm: CdcYamlPreviewForm
) {
  const { form } = context
  const deploymentKeys: Array<keyof CdcYamlPreviewForm> = [
    'parallelism',
    'upgradeMode',
    'checkpointInterval',
    'taskManagerReplicas'
  ]
  const resourceKeys: Array<keyof CdcYamlPreviewResources> = [
    'jobManagerCpu',
    'jobManagerMemory',
    'taskManagerCpu',
    'taskManagerMemory',
    'parallelism',
    'taskManagerReplicas'
  ]
  const hasChanges =
    deploymentKeys.some(
      (key) => JSON.stringify(form[key]) !== JSON.stringify(previousForm[key])
    ) ||
    resourceKeys.some(
      (key) =>
        JSON.stringify(form.resources?.[key]) !==
        JSON.stringify(previousForm.resources?.[key])
    )
  if (!hasChanges) return yaml
  return updateYamlDocument(yaml, (document) => {
    const { form } = context
    const changed = (key: keyof CdcYamlPreviewForm) =>
      JSON.stringify(form[key]) !== JSON.stringify(previousForm[key])
    const resourceChanged = (key: keyof CdcYamlPreviewResources) =>
      JSON.stringify(form.resources?.[key]) !== JSON.stringify(previousForm.resources?.[key])

    if (changed('parallelism') || resourceChanged('parallelism')) {
      const parallelism = positiveInteger(form.parallelism, 1)
      setScalar(document, ['spec', 'job', 'parallelism'], parallelism)
      setScalar(document, ['spec', 'flinkConfiguration', 'parallelism.default'], String(parallelism))
      setScalar(document, ['spec', 'flinkConfiguration', 'table.exec.resource.default-parallelism'], String(parallelism))
    }
    if (changed('upgradeMode')) {
      setScalar(document, ['spec', 'job', 'upgradeMode'], form.upgradeMode)
    }
    if (changed('checkpointInterval')) {
      setScalar(document, ['spec', 'flinkConfiguration', 'execution.checkpointing.interval'], form.checkpointInterval)
    }
    if (changed('taskManagerReplicas') || resourceChanged('taskManagerReplicas')) {
      setScalar(document, ['spec', 'taskManager', 'replicas'], positiveInteger(form.taskManagerReplicas, 1))
    }
    patchResourceScalars(
      document,
      form.resources,
      (key) => resourceChanged(key)
    )
    // Untouched deployment fields (including unknown custom keys) stay as-is.
  })
}

function patchResourceScalars(
  document: YAML.Document,
  resources?: CdcYamlPreviewResources,
  shouldPatch: (key: keyof CdcYamlPreviewResources) => boolean = () => true
) {
  if (!resources) return
  if (shouldPatch('jobManagerCpu')) {
    setOptionalCpuScalar(document, ['spec', 'jobManager', 'resource', 'cpu'], resources.jobManagerCpu)
    setOptionalScalar(document, ['spec', 'flinkConfiguration', 'kubernetes.jobmanager.cpu.amount'], resources.jobManagerCpu)
  }
  if (shouldPatch('jobManagerMemory')) {
    setOptionalScalar(document, ['spec', 'jobManager', 'resource', 'memory'], resources.jobManagerMemory)
  }
  if (shouldPatch('taskManagerCpu')) {
    setOptionalCpuScalar(document, ['spec', 'taskManager', 'resource', 'cpu'], resources.taskManagerCpu)
    setOptionalScalar(document, ['spec', 'flinkConfiguration', 'kubernetes.taskmanager.cpu.amount'], resources.taskManagerCpu)
  }
  if (shouldPatch('taskManagerMemory')) {
    setOptionalScalar(document, ['spec', 'taskManager', 'resource', 'memory'], resources.taskManagerMemory)
  }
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
  // Iceberg CDC sinks do not accept sink.database; the target database lives
  // in route.sink-table. Remove any stale value left by older previews even
  // for custom routes, without touching the rest of the sink block.
  if (context.targetType === 'lakehouse') {
    deletePath(document, ['sink', 'database'])
  } else if (context.targetType === 'mongodb' && database) {
    // MongoDB is the only target that still mirrors the form target database
    // into sink.database.
    setScalar(document, ['sink', 'database'], database)
  }
  if (!database) return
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

function yamlSequenceItems(value: unknown): any[] {
  if (YAML.isSeq(value)) return value.items
  return Array.isArray(value) ? value : []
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

function setOptionalScalar(document: YAML.Document, path: Array<string | number>, value?: string) {
  const normalized = String(value ?? '').trim()
  if (normalized) setScalar(document, path, normalized)
}

function setOptionalCpuScalar(document: YAML.Document, path: Array<string | number>, value?: string) {
  const normalized = normalizeCpuQuantity(value)
  if (normalized !== undefined) setScalar(document, path, normalized)
}

function normalizeCpuQuantity(value?: string) {
  const raw = String(value ?? '').trim().replace(/^"|"$/g, '')
  if (!raw) return undefined
  const parsed = raw.toLowerCase().endsWith('m')
    ? Number.parseFloat(raw.slice(0, -1)) / 1000
    : Number.parseFloat(raw)
  return Number.isFinite(parsed) && parsed > 0 ? parsed : undefined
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
