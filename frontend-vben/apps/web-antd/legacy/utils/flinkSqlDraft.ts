const DRAFT_STORAGE_PREFIX = 'lakehouse-platform:flink-sql-draft:'

export function readFlinkSqlDraft(draftKey: string): string | null {
  const key = storageKey(draftKey)
  if (!key) return null
  try {
    return window.localStorage.getItem(key)
  } catch {
    return null
  }
}

export function writeFlinkSqlDraft(draftKey: string, sql: string) {
  const key = storageKey(draftKey)
  if (!key) return
  try {
    window.localStorage.setItem(key, sql)
  } catch {
    return
  }
}

export function clearFlinkSqlDraft(draftKey: string) {
  const key = storageKey(draftKey)
  if (!key) return
  try {
    window.localStorage.removeItem(key)
  } catch {
    return
  }
}

export function restoreFlinkSqlDraft(draftKey: string, fallbackSql = '') {
  return readFlinkSqlDraft(draftKey) ?? fallbackSql
}

function storageKey(draftKey: string) {
  const value = String(draftKey ?? '').trim()
  return value ? `${DRAFT_STORAGE_PREFIX}${value}` : ''
}
