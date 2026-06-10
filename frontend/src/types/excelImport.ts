import type { JobRelease, SourceInstance, SourceTable, SyncJob } from './domain'

export type ExcelLakehouseImportMode = 'overwrite' | 'append'

export interface ExcelLakehouseImportForm {
  file: File | null
  targetCatalog: string
  targetDatabase: string
  targetTable: string
  mode: ExcelLakehouseImportMode
}

export interface ExcelLakehouseImportRequest extends ExcelLakehouseImportForm {
  file: File
}

export interface ExcelLakehouseImportJobResult {
  table: SourceTable
  targetTable: string
  job?: SyncJob
  release?: JobRelease
  status: 'released' | 'created' | 'failed'
  error?: string
}

export interface ExcelLakehouseImportResult {
  source: SourceInstance
  tables: SourceTable[]
  jobs: ExcelLakehouseImportJobResult[]
}
