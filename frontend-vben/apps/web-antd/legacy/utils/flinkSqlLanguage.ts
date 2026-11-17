// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import { SQLDialect, type SQLNamespace } from '@codemirror/lang-sql'

export interface FlinkSqlSchemaTable {
  name: string
  columns: string[]
  detail?: string
}

export const FLINK_SQL_KEYWORDS = [
  'ADD',
  'ALL',
  'ALTER',
  'AND',
  'AS',
  'ASC',
  'BETWEEN',
  'BY',
  'CASE',
  'CAST',
  'CATALOG',
  'COMMENT',
  'CONSTRAINT',
  'CREATE',
  'CROSS',
  'CURRENT',
  'CURRENT_TIMESTAMP',
  'DATABASE',
  'DATE',
  'DESC',
  'DISTINCT',
  'DROP',
  'ELSE',
  'END',
  'EXCEPT',
  'EXISTS',
  'EXPLAIN',
  'FALSE',
  'FOR',
  'FROM',
  'FULL',
  'GROUP',
  'HAVING',
  'IF',
  'IN',
  'INNER',
  'INSERT',
  'INTO',
  'IS',
  'JOIN',
  'LEFT',
  'LIKE',
  'LIMIT',
  'LOCALTIMESTAMP',
  'NOT',
  'NULL',
  'ON',
  'OR',
  'ORDER',
  'OUTER',
  'OVER',
  'OVERWRITE',
  'PARTITION',
  'PARTITIONED',
  'PRIMARY',
  'PROCTIME',
  'RIGHT',
  'ROW',
  'ROWS',
  'ROWTIME',
  'SELECT',
  'SET',
  'STATEMENT',
  'TABLE',
  'THEN',
  'TRUE',
  'UNION',
  'UPDATE',
  'USING',
  'VALUES',
  'VIEW',
  'WATERMARK',
  'WHEN',
  'WHERE',
  'WINDOW',
  'WITH'
]

export const FLINK_SQL_TYPES = [
  'ARRAY',
  'BIGINT',
  'BINARY',
  'BOOLEAN',
  'BYTES',
  'DATE',
  'DECIMAL',
  'DOUBLE',
  'FLOAT',
  'INT',
  'MAP',
  'ROW',
  'STRING',
  'TIMESTAMP',
  'TIMESTAMP_LTZ',
  'TINYINT',
  'VARCHAR'
]

export const FLINK_SQL_DIALECT = SQLDialect.define({
  keywords: FLINK_SQL_KEYWORDS.join(' ').toLowerCase(),
  types: FLINK_SQL_TYPES.join(' ').toLowerCase()
})

export function mergeFlinkSqlSchema(tables: readonly FlinkSqlSchemaTable[] = []): FlinkSqlSchemaTable[] {
  const merged = new Map<string, FlinkSqlSchemaTable>()
  for (const table of tables) {
    const name = table.name.trim()
    if (!name) continue
    const current = merged.get(name)
    merged.set(name, {
      name,
      detail: table.detail || current?.detail,
      columns: uniqueNames([...(current?.columns ?? []), ...table.columns])
    })
  }
  return [...merged.values()]
}

export function toFlinkSqlNamespace(tables: FlinkSqlSchemaTable[]): SQLNamespace {
  const root: Record<string, unknown> = {}
  for (const table of tables) {
    const parts = table.name.split('.').map((part) => part.trim()).filter(Boolean)
    if (!parts.length) continue
    let cursor = root
    for (const part of parts.slice(0, -1)) {
      const next = cursor[part]
      if (!next || Array.isArray(next) || typeof next !== 'object') {
        cursor[part] = {}
      }
      cursor = cursor[part] as Record<string, unknown>
    }
    cursor[parts[parts.length - 1]] = table.columns
  }
  return root as SQLNamespace
}

function uniqueNames(values: string[]) {
  const seen = new Set<string>()
  const result: string[] = []
  for (const value of values) {
    const name = value.trim()
    if (!name || seen.has(name)) continue
    seen.add(name)
    result.push(name)
  }
  return result
}
