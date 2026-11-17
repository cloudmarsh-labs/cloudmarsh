import type { SyncMode, ResourceSpec } from '../types/domain'
import type { ExcelLakehouseImportForm, ExcelLakehouseImportMode } from '../types/excelImport'

export function defaultExcelLakehouseImportForm(): ExcelLakehouseImportForm {
  return {
    file: null,
    targetCatalog: 'lakehouse',
    targetDatabase: 'ods',
    targetTable: '',
    mode: 'overwrite'
  }
}

export function excelImportModeToSyncMode(mode: ExcelLakehouseImportMode): SyncMode {
  return mode === 'append' ? 'incremental' : 'overwrite'
}

export function defaultExcelImportResources(): ResourceSpec {
  return {
    jobManagerCpu: '',
    jobManagerMemory: '1024m',
    taskManagerCpu: '',
    taskManagerMemory: '1024m',
    taskManagerReplicas: 1,
    parallelism: 1
  }
}

export function buildExcelImportTargetTable(targetTable: string, sheetName: string, sheetCount: number) {
  const normalizedTarget = normalizeIdentifier(targetTable, '')
  if (!normalizedTarget) {
    return normalizeIdentifier(sheetName, 'excel_table')
  }
  if (sheetCount <= 1) {
    return normalizedTarget
  }
  const normalizedSheet = normalizeIdentifier(sheetName, 'sheet')
  if (normalizedTarget === normalizedSheet || normalizedTarget.endsWith(`_${normalizedSheet}`)) {
    return normalizedTarget
  }
  return truncateIdentifier(`${normalizedTarget}_${normalizedSheet}`)
}

export function buildExcelImportJobName(sourceName: string, sheetName: string, targetTable: string) {
  const source = normalizeIdentifier(sourceName, 'excel')
  const sheet = normalizeIdentifier(sheetName || targetTable, 'sheet')
  return truncateIdentifier(`excel_${source}_${sheet}_sync`, 120)
}

export function normalizeIdentifier(value: string, fallback: string) {
  const normalized = value
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9_]+/g, '_')
    .replace(/^_+|_+$/g, '')
  return truncateIdentifier(normalized || fallback)
}

function truncateIdentifier(value: string, maxLength = 63) {
  return value.length > maxLength ? value.slice(0, maxLength).replace(/_+$/g, '') : value
}
