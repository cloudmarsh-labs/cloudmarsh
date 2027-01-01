export type CdcEndpointType =
  | 'lakehouse'
  | 'mongodb'
  | 'mysql'
  | 'postgresql'
  | 'unknown'

export type CdcRouteMode =
  | 'custom'
  | 'custom-table'
  | 'database-prefix'
  | 'same-name'

export interface CdcTableRef {
  id?: string
  databaseName: string
  tableName: string
}

export interface CdcTargetMappingInput {
  captureScope: 'database' | 'table'
  managedTarget?: string
  routeMode: CdcRouteMode
  sourceDatabase: string
  sourceTables: ReadonlyArray<CdcTableRef>
  targetCatalog?: string
  targetDatabase: string
  targetTable?: string
  targetType?: string
}

export interface CdcMappingRow {
  sourceId: string
  sourceLabel: string
  targetTable: string
  fullName: string
}

export interface CdcTargetMapping {
  conflicts: string[][]
  fullName: string
  managed: boolean
  reason: string
  resolved: boolean
  routeMode: CdcRouteMode
  rows: CdcMappingRow[]
  targetTable: string
  valid: boolean
}

const TARGET_TABLE_PATTERN = /^[A-Za-z_][A-Za-z0-9_$]*$/

export function normalizeEndpointType(type: unknown): CdcEndpointType {
  const normalized = String(type ?? '').trim().toLocaleLowerCase()
  if (normalized === 'postgres' || normalized === 'postgresql' || normalized === 'pg') {
    return 'postgresql'
  }
  if (normalized === 'mysql') return 'mysql'
  if (normalized === 'mongodb' || normalized === 'mongo') return 'mongodb'
  if (normalized === 'lakehouse' || normalized === 'iceberg') return 'lakehouse'
  return 'unknown'
}

export function isPostgresEndpoint(type: unknown) {
  return normalizeEndpointType(type) === 'postgresql'
}

export function normalizeCdcRouteMode(value: unknown): CdcRouteMode {
  if (value === 'custom' || value === 'custom-table' || value === 'database-prefix') {
    return value
  }
  return 'same-name'
}

export function isLegacyYamlRoute(mode: CdcRouteMode) {
  return mode === 'custom'
}

export function isValidTargetTableName(value: unknown) {
  return TARGET_TABLE_PATTERN.test(String(value ?? '').trim())
}

export function unqualifiedTableName(value: unknown) {
  const tableName = String(value ?? '').trim()
  const separator = tableName.lastIndexOf('.')
  return separator >= 0 ? tableName.slice(separator + 1) : tableName
}

export function targetTableNameForRoute(
  routeMode: CdcRouteMode,
  sourceDatabase: string,
  sourceTableName: string,
) {
  if (routeMode === 'database-prefix') {
    return `${sourceDatabase}_${sourceTableName}`
  }
  return sourceTableName
}

export function qualifiedTargetName(
  catalog: string,
  database: string,
  table: string,
) {
  const parts = [catalog, database, table].map((part) => part.trim()).filter(Boolean)
  return parts.join('.')
}

export function suggestCdcJobName(input: {
  captureScope: 'database' | 'table'
  sourceDatabase: string
  sourceType?: string
  tableName: string
}) {
  const base = input.captureScope === 'database'
    ? input.sourceDatabase.trim()
    : input.tableName.trim() || input.sourceDatabase.trim()
  if (!base) return ''
  const prefix = isPostgresEndpoint(input.sourceType) ? 'pg-' : ''
  return `${prefix}${base.replace(/\s+/g, '-')}-cdc`
}

export function findCdcMappingConflicts(rows: ReadonlyArray<CdcMappingRow>) {
  const groups = new Map<string, CdcMappingRow[]>()
  for (const row of rows) {
    const key = row.targetTable.trim().toLocaleLowerCase()
    if (!key || key === '*') continue
    const current = groups.get(key) ?? []
    current.push(row)
    groups.set(key, current)
  }
  return [...groups.values()]
    .filter((group) => group.length > 1)
    .map((group) => group.map((row) => row.sourceLabel))
}

export function resolveCdcTargetMapping(input: CdcTargetMappingInput): CdcTargetMapping {
  const targetType = normalizeEndpointType(input.targetType ?? 'lakehouse')
  const catalog = String(input.targetCatalog ?? '').trim()
  const database = String(input.targetDatabase ?? '').trim()
  const routeMode = normalizeCdcRouteMode(input.routeMode)
  const sourceTables = input.sourceTables
    .map((table) => ({
      ...table,
      tableName: unqualifiedTableName(table.tableName),
    }))
    .filter((table) => table.tableName !== '')

  if (isLegacyYamlRoute(routeMode)) {
    const rawTable = String(input.targetTable ?? '').trim()
    // The form does not own the route text of a legacy custom YAML task. Only
    // display a write location when the shared artifact parser explicitly
    // supplies one; otherwise keep the original value and the restriction.
    const managedTarget = String(input.managedTarget ?? '').trim()
    const resolved = Boolean(managedTarget)
    return {
      conflicts: [],
      fullName: resolved ? managedTarget : '',
      managed: true,
      reason: resolved
        ? ''
        : '自定义 YAML 由产物编辑器管理，当前无法解析最终湖仓写入位置',
      resolved,
      routeMode,
      rows: [],
      targetTable: rawTable,
      valid: true,
    }
  }

  const expandsTables = input.captureScope === 'database' || sourceTables.length > 1
  if (expandsTables) {
    const rows = sourceTables.map((table) => ({
      fullName: qualifiedTargetName(catalog, database, table.tableName),
      sourceId: table.id ?? '',
      sourceLabel: `${table.databaseName}.${table.tableName}`,
      targetTable: table.tableName,
    }))
    const conflicts = findCdcMappingConflicts(rows)
    let reason = ''
    if (!database) {
      reason = '请选择目标库'
    } else if (targetType === 'lakehouse' && !catalog) {
      reason = '请填写目标 Catalog'
    } else if (conflicts.length > 0) {
      reason = `目标表重名：${conflicts.map((sources) => sources.join(' / ')).join('；')}`
    }
    return {
      conflicts,
      fullName: database
        ? targetType === 'lakehouse'
          ? `${catalog}.${database}.<源表名>`
          : `${database}.<源表名>`
        : '',
      managed: false,
      reason,
      resolved: Boolean(database && (targetType !== 'lakehouse' || catalog)),
      routeMode: 'same-name',
      rows,
      targetTable: '*',
      valid: reason === '',
    }
  }

  const source = sourceTables[0]
  if (!source) {
    return {
      conflicts: [],
      fullName: '',
      managed: false,
      reason: '请选择源表',
      resolved: false,
      routeMode,
      rows: [],
      targetTable: '',
      valid: false,
    }
  }

  let targetTable = ''
  if (routeMode === 'custom-table') {
    targetTable = String(input.targetTable ?? '').trim()
  } else {
    targetTable = targetTableNameForRoute(
      routeMode,
      source.databaseName || input.sourceDatabase,
      source.tableName,
    )
  }

  let reason = ''
  if (!targetTable) {
    reason = '请填写目标表名'
  } else if (!isValidTargetTableName(targetTable)) {
    reason = '目标表名只能填写表名，不能包含库名、路径、空格或通配符'
  } else if (!database) {
    reason = '请选择目标库'
  } else if (targetType === 'lakehouse' && !catalog) {
    reason = '请填写目标 Catalog'
  }

  const rows: CdcMappingRow[] = [{
    fullName: qualifiedTargetName(catalog, database, targetTable),
    sourceId: source.id ?? '',
    sourceLabel: `${source.databaseName}.${source.tableName}`,
    targetTable,
  }]
  return {
    conflicts: [],
    fullName: qualifiedTargetName(catalog, database, targetTable),
    managed: false,
    reason,
    resolved: reason === '',
    routeMode,
    rows,
    targetTable,
    valid: reason === '',
  }
}
