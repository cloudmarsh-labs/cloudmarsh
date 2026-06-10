import { api } from '../api/client'
import type {
  ExcelLakehouseImportJobResult,
  ExcelLakehouseImportRequest,
  ExcelLakehouseImportResult
} from '../types/excelImport'
import {
  buildExcelImportJobName,
  buildExcelImportTargetTable,
  defaultExcelImportResources,
  excelImportModeToSyncMode
} from '../utils/excelLakehouseImport'

export async function importExcelToLakehouse(request: ExcelLakehouseImportRequest): Promise<ExcelLakehouseImportResult> {
  const upload = await api.uploadExcelSource(request.file)
  const syncMode = excelImportModeToSyncMode(request.mode)
  const jobs: ExcelLakehouseImportJobResult[] = []

  for (const table of upload.tables) {
    const targetTable = buildExcelImportTargetTable(request.targetTable, table.tableName, upload.tables.length)
    try {
      const job = await api.createJob({
        name: buildExcelImportJobName(upload.source.name, table.tableName, targetTable),
        sourceId: upload.source.id,
        sourceTableId: table.id,
        sourceCatalog: '',
        sourceDatabase: table.databaseName,
        sourceTable: table.tableName,
        targetSourceId: '__lakehouse__',
        targetCatalog: request.targetCatalog.trim() || 'lakehouse',
        targetDatabase: request.targetDatabase.trim(),
        targetTable,
        syncMode,
        sqlMode: 'template',
        schedule: {
          enabled: false,
          cron: ''
        },
        resources: defaultExcelImportResources(),
        incremental: {
          enabled: false,
          conditions: []
        },
        clickHouseSink: {
          columnsSql: ''
        },
        sqlOverride: ''
      })

      const release = await api.releaseJob(job.id)
      jobs.push({ table, targetTable, job, release, status: 'released' })
    } catch (error) {
      jobs.push({
        table,
        targetTable,
        status: 'failed',
        error: error instanceof Error ? error.message : '任务创建或发布失败'
      })
    }
  }

  return {
    source: upload.source,
    tables: upload.tables,
    jobs
  }
}
