export type BackfillSensorStatus = 'active' | 'paused' | 'error'
export type BackfillSensorRangeType = 'recent_windows' | 'specific_times' | 'time_range'
export type BackfillSensorCanonicalRangeType = BackfillSensorRangeType
export type BackfillSensorLegacyRangeType = 'recent_partitions' | 'partition_values' | 'partition_range'
export type BackfillSensorIncomingRangeType = BackfillSensorRangeType | BackfillSensorLegacyRangeType
export type BackfillSensorTriggerType = 'job' | 'dag'
export type BackfillSensorGranularity = 'month' | 'day' | 'hour'
export type BackfillSensorStrategy = 'partition' | 'data_files'
export type BackfillSensorEventStatus = 'triggered' | 'skipped' | 'failed' | 'pending'
export type BackfillSensorIntervalUnit = 'hour' | 'day' | 'month'

export const BACKFILL_SENSOR_MAX_WINDOWS = 256

export interface BackfillSensorSummary {
  id: string
  name: string
  cronJobName: string
  tableId: string
  catalog: string
  database: string
  table: string
  timeField: string
  granularity: BackfillSensorGranularity
  rangeSummary: string
  triggerType: BackfillSensorTriggerType
  triggerTargetId: string
  triggerTargetName: string
  status: BackfillSensorStatus
  lastScanAt: string
  lastEventAt: string
  lastResult: string
  eventCount: number
  scanIntervalValue: number
  scanIntervalUnit: BackfillSensorIntervalUnit
  scanIntervalSeconds: number
  scanIntervalLabel: string
}

export interface BackfillSensor extends BackfillSensorSummary {
  strategy: BackfillSensorStrategy
  isTimePartitionKey: boolean
  partitionTransform?: string
  rangeType: BackfillSensorRangeType
  recentWindowCount: number
  specificTimeValues: string[]
  timeRangeStart?: string
  timeRangeEnd?: string
  createdAt: string
  updatedAt: string
}

export interface BackfillSensorTableSummary {
  id: string
  catalog: string
  database: string
  table: string
  latestWrite?: string
}

export interface BackfillSensorTableFieldOption {
  name: string
  dataType: string
  isPartitionKey: boolean
  partitionTransform?: string
  supportedGranularities: BackfillSensorGranularity[]
  partitionStrategyGranularities: BackfillSensorGranularity[]
  dataFileStrategyGranularities?: BackfillSensorGranularity[]
}

export interface BackfillSensorTableDetail {
  id: string
  catalog: string
  database: string
  table: string
  partitionFields: string[]
  timeFields: BackfillSensorTableFieldOption[]
  defaultDataFileFormat?: string
  dataFileStrategySupported?: boolean
  dataFileStrategyReason?: string
}

export interface BackfillSensorTableOption extends BackfillSensorTableSummary {
  partitionFields: string[]
  timeFields: BackfillSensorTableFieldOption[]
}

export interface BackfillSensorTriggerTarget {
  id: string
  name: string
}

export interface BackfillSensorEventTriggerTargetDetail {
  type: BackfillSensorTriggerType
  id: string
  name: string
}

export interface BackfillSensorEventTimeWindow {
  field: string
  granularity: BackfillSensorGranularity
  value: string
  start: string
  end: string
}

export interface BackfillSensorEvent {
  id: string
  snapshotId: string
  operation: string
  status: BackfillSensorEventStatus
  summary: string
  happenedAt: string
  timeWindow: BackfillSensorEventTimeWindow
  triggerTarget: BackfillSensorEventTriggerTargetDetail
  runtimeVariables?: Record<string, string>
}

export interface BackfillSensorPagedResult<T> {
  items: T[]
  total: number
  page: number
  pageSize: number
}

export interface BackfillSensorPage extends BackfillSensorPagedResult<BackfillSensorSummary> {}

export interface BackfillSensorTablePage extends BackfillSensorPagedResult<BackfillSensorTableSummary> {}

export interface BackfillSensorTriggerTargetPage extends BackfillSensorPagedResult<BackfillSensorTriggerTarget> {}

export interface BackfillSensorEventPage extends BackfillSensorPagedResult<BackfillSensorEvent> {}

export interface BackfillSensorPageQuery {
  query?: string
  status?: BackfillSensorStatus | ''
}

export interface BackfillSensorOptionPageQuery {
  query?: string
}

export interface BackfillSensorUpsertPayload {
  name: string
  tableId: string
  timeField: string
  granularity: BackfillSensorGranularity
  rangeType: BackfillSensorRangeType
  recentWindowCount?: number
  specificTimeValues?: string[]
  timeRangeStart?: string
  timeRangeEnd?: string
  triggerType: BackfillSensorTriggerType
  triggerTargetId: string
  scanIntervalValue: number
  scanIntervalUnit: BackfillSensorIntervalUnit
  scanIntervalSeconds: number
}

export interface BackfillSensorDraft {
  id?: string
  name: string
  tableId: string
  timeField?: string
  granularity?: BackfillSensorGranularity
  strategy?: BackfillSensorStrategy
  isTimePartitionKey?: boolean
  partitionTransform?: string
  rangeType: BackfillSensorRangeType
  recentWindowCount?: number
  specificTimeValues?: string[]
  timeRangeStart?: string
  timeRangeEnd?: string
  triggerType: BackfillSensorTriggerType
  triggerTargetId: string
  triggerTargetName: string
  scanIntervalValue: number
  scanIntervalUnit: BackfillSensorIntervalUnit
  scanIntervalSeconds: number
}
