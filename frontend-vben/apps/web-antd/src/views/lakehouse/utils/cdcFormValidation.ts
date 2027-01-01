import type { CdcRouteMode } from './cdcTargetMapping'
import {
  isPostgresEndpoint,
  resolveCdcTargetMapping,
} from './cdcTargetMapping'
import {
  resolveCdcExecutionEngine,
  sqlCdcSupportsMultipleTables,
} from './cdcExecutionEngine'

export interface CdcTableRuleLike {
  sourceTableId: string
  primaryKeys?: string[]
  partitionKeys?: string[]
  partitionExpressions?: Array<{ field: string; expression: string }>
  filter?: string
}

export interface CdcValidationInput {
  captureScope: 'database' | 'table'
  executionEngine?: 'sql' | 'yaml'
  mappingLocked?: boolean
  name: string
  primaryKeysByTable?: Record<string, string[]>
  publicationName: string
  routeMode: CdcRouteMode
  slotName: string
  sourceDatabase: string
  sourceId: string
  sourceTableIds: string[]
  sourceTableNames?: Record<string, string>
  sourceType: string
  startupMode: string
  startupOffsetFile: string
  startupOffsetPos: string
  startupTimestampMillis: string
  tableTransforms: ReadonlyArray<CdcTableRuleLike>
  targetCatalog: string
  targetDatabase: string
  targetSourceId: string
  targetTable: string
  targetType: string
}

export interface CdcValidationIssue {
  field: string
  message: string
  section: 'basic' | 'connection' | 'postgres' | 'rules' | 'runtime' | 'target'
  tableId?: string
}

const FIELD_PATTERN = /^[A-Za-z_][A-Za-z0-9_]*$/

export function normalizeFieldName(value: unknown) {
  const field = String(value ?? '').trim()
  return FIELD_PATTERN.test(field) ? field : ''
}

export function primaryKeysForTable(
  table: { primaryKey?: string } | null | undefined,
  detail?: {
    columns?: ReadonlyArray<{ isPrimaryKey?: boolean; name: string }>
    primaryKey?: string
  } | null,
) {
  const columnKeys = (detail?.columns ?? [])
    .filter((column) => column.isPrimaryKey)
    .map((column) => String(column.name ?? '').trim())
    .filter(Boolean)
  if (columnKeys.length > 0) {
    return [...new Set(columnKeys)]
  }
  const raw = detail?.primaryKey ?? table?.primaryKey ?? ''
  return [...new Set(
    String(raw)
      .split(/[,+]/)
      .map((field) => field.trim())
      .filter(Boolean),
  )]
}

export function validateCdcForm(input: CdcValidationInput): CdcValidationIssue[] {
  const issues: CdcValidationIssue[] = []
  const add = (
    field: string,
    message: string,
    section: CdcValidationIssue['section'],
    tableId?: string,
  ) => {
    if (issues.some((issue) => issue.field === field && issue.tableId === tableId)) {
      return
    }
    issues.push({ field, message, section, tableId })
  }
  const pg = isPostgresEndpoint(input.sourceType)
  const resolvedEngine = input.executionEngine ?? resolveCdcExecutionEngine('auto', input.sourceType)
  const sqlEngine = resolvedEngine === 'sql'
  const sqlMultiAllowed = sqlCdcSupportsMultipleTables(input.sourceType)
  const sourceTableName = (tableId: string) =>
    input.sourceTableNames?.[tableId] ?? tableId

  if (!input.name.trim()) {
    add('name', '请输入任务名', 'basic')
  }

  if (!input.mappingLocked) {
    if (!input.sourceId) add('sourceId', '请选择同步源', 'basic')
    if (!input.targetSourceId) add('targetSourceId', '请选择同步目标', 'basic')
    if (!input.sourceDatabase.trim()) add('sourceDatabase', '请选择源库', 'basic')
    if (input.captureScope === 'table' && input.sourceTableIds.length === 0) {
      add('sourceTableIds', '请选择至少一张源表', 'basic')
    }
  }

  if (pg) {
    if (input.captureScope !== 'table') {
      add('captureScope', 'PostgreSQL CDC 仅支持单表同步', 'basic')
    }
    if (input.sourceTableIds.length !== 1) {
      add('sourceTableIds', 'PostgreSQL CDC 仅支持一张源表', 'basic')
    }
    if (!input.publicationName.trim()) {
      add('publicationName', '请填写 PostgreSQL Publication 名称', 'postgres')
    }
    if (input.slotName.trim().length > 59) {
      add(
        'slotName',
        '复制槽名称最多 59 个字符，需为平台自动追加的 _0 等后缀预留空间',
        'postgres',
      )
    }
    const selectedTableId = input.sourceTableIds[0]
    if (selectedTableId) {
      const primaryKeys = input.primaryKeysByTable?.[selectedTableId] ?? []
      if (primaryKeys.length === 0) {
        add(
          `table:${selectedTableId}:primaryKey`,
          `源表 ${sourceTableName(selectedTableId)} 未检测到真实主键，不能启用 PostgreSQL CDC`,
          'rules',
          selectedTableId,
        )
      }
    }
    if (input.startupMode !== 'initial') {
      add('startupMode', 'PostgreSQL CDC 固定使用初始快照启动', 'runtime')
    }
  }

  if (sqlEngine) {
    if (input.captureScope !== 'table') {
      add('captureScope', 'Flink SQL CDC 仅支持表级别同步', 'basic')
    }
    if (input.targetType !== 'lakehouse' || input.targetSourceId !== '__lakehouse__') {
      add('targetSourceId', 'Flink SQL CDC 仅支持写入平台湖仓', 'target')
    }
    if (!sqlMultiAllowed && input.sourceTableIds.length !== 1) {
      add(
        'sourceTableIds',
        pg ? 'PostgreSQL CDC 仅支持一张源表' : 'Flink SQL CDC 仅支持一张源表',
        'basic',
      )
    }
    if (sqlMultiAllowed && input.sourceTableIds.length > 0) {
      const database = input.sourceDatabase.trim()
      const databases = new Set(
        input.sourceTableIds.map((id) => {
          const separator = String(id).indexOf('.')
          return separator > 0 ? String(id).slice(0, separator) : database
        }),
      )
      if (database && [...databases].some((item) => item !== database)) {
        add('sourceTableIds', 'MongoDB Flink SQL CDC 多集合必须来自同一个源库', 'basic')
      }
      if (input.sourceTableIds.length > 1 && input.routeMode !== 'same-name') {
        add('routeMode', 'MongoDB Flink SQL CDC 多集合仅支持同名路由', 'target')
      }
    }
  }

  if (!input.mappingLocked) {
    if (!input.targetDatabase.trim()) {
      add('targetDatabase', '请选择目标库', 'target')
    } else if (input.targetDatabase.trim() === 'default_database') {
      add('targetDatabase', '请填写实际目标库，不能使用 default_database', 'target')
    }
    if (input.targetType === 'lakehouse' && !input.targetCatalog.trim()) {
      add('targetCatalog', '请填写目标 Catalog', 'target')
    }

    const mapping = resolveCdcTargetMapping({
      captureScope: input.captureScope,
      routeMode: input.routeMode,
      sourceDatabase: input.sourceDatabase,
      sourceTables: input.sourceTableIds.map((id) => ({
        id,
        databaseName: input.sourceDatabase,
        tableName: input.sourceTableNames?.[id] ?? id,
      })),
      targetCatalog: input.targetCatalog,
      targetDatabase: input.targetDatabase,
      targetTable: input.targetTable,
      targetType: input.targetType,
    })
    if (mapping.reason) {
      const field = mapping.reason.includes('目标表')
        ? 'targetTable'
        : mapping.reason.includes('Catalog')
          ? 'targetCatalog'
          : 'targetDatabase'
      add(field, mapping.reason, 'target')
    }
  }

  if (!pg) {
    if (input.startupMode === 'timestamp' && !input.startupTimestampMillis.trim()) {
      add('startupTimestampMillis', '按时间点启动时必须选择开始消费时间', 'runtime')
    }
    if (
      input.sourceType === 'mysql' &&
      input.startupMode === 'specific-offset' &&
      (!input.startupOffsetFile.trim() || !input.startupOffsetPos.trim())
    ) {
      add('startupOffsetFile', '指定 binlog 位点时必须填写文件和 pos', 'runtime')
    }
  }

  if (
    !input.mappingLocked &&
    input.captureScope !== 'database' &&
    input.targetType === 'lakehouse'
  ) {
    const selected = new Set(input.sourceTableIds)
    for (const rule of input.tableTransforms) {
      if (!selected.has(rule.sourceTableId)) continue
      const tableName = sourceTableName(rule.sourceTableId)
      if (pg && rule.primaryKeys !== undefined) {
        add(
          `table:${rule.sourceTableId}:rule`,
          `PostgreSQL CDC 的源表 ${tableName} 仅使用真实主键，不支持自定义唯一键`,
          'rules',
          rule.sourceTableId,
        )
      }
      if (
        rule.primaryKeys !== undefined &&
        !rule.primaryKeys.some((field) => normalizeFieldName(field))
      ) {
        add(
          `table:${rule.sourceTableId}:primaryKeys`,
          `源表 ${tableName} 已选择自定义唯一键，请至少选择一个字段`,
          'rules',
          rule.sourceTableId,
        )
      }
      if (
        rule.partitionKeys !== undefined &&
        !rule.partitionKeys.some((field) => normalizeFieldName(field))
      ) {
        add(
          `table:${rule.sourceTableId}:partitionKeys`,
          `源表 ${tableName} 已启用分区，请至少选择一个分区字段`,
          'rules',
          rule.sourceTableId,
        )
      }
      if (
        (rule.partitionExpressions ?? []).some(
          (item) =>
            !normalizeFieldName(item.field) ||
            !String(item.expression ?? '').trim(),
        )
      ) {
        add(
          `table:${rule.sourceTableId}:partitionExpressions`,
          `源表 ${tableName} 的分区表达式需要同时填写输出字段和表达式`,
          'rules',
          rule.sourceTableId,
        )
      }
    }
  }

  return issues
}
