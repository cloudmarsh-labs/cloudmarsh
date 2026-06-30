export type LakehouseAssetQuality = 'healthy' | 'observing' | 'error' | 'unknown'

export interface LakehouseAssetField {
  name: string
  type: string
  isPrimaryKey?: boolean
  isPartitionKey?: boolean
}

export interface LakehouseAssetCheck {
  key: string
  label: string
  value: string
  level: LakehouseAssetQuality
  updatedAt?: string
}

export interface LakehouseAssetTask {
  id: string
  name: string
  modeLabel: string
  statusLabel: string
  statusTone: LakehouseAssetQuality
  updatedAt?: string
}

export interface LakehouseAssetSummary {
  id: string
  catalog: string
  database: string
  table: string
  path: string
  sourceName: string
  sourceModeLabel: string
  latestWriteAt?: string
  latestWriteDisplay: string
  rowCountDisplay: string
  sizeDisplay: string
  partitionKeys?: string[]
  partitionDisplay: string
  quality: LakehouseAssetQuality
  qualityLabel: string
  relatedTasks: LakehouseAssetTask[]
}

export interface LakehouseAssetDetail extends LakehouseAssetSummary {
  owner: string
  domain: string
  description: string
  checks: LakehouseAssetCheck[]
  fields: LakehouseAssetField[]
}

export interface LakehouseAssetListQuery {
  keyword?: string
  refresh?: boolean
}

export interface LakehouseAssetTableRef {
  catalog: string
  database: string
  table: string
}
