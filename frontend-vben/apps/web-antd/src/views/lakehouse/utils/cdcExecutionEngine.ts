import type { SyncJob } from '#/lakehouse-api'
import {
  normalizeEndpointType,
  type CdcEndpointType,
} from './cdcTargetMapping'

export type CdcExecutionEngine = 'auto' | 'sql' | 'yaml'
export type ResolvedCdcExecutionEngine = 'sql' | 'yaml'
export type CdcExecutionJobType = 'cdc_yaml' | 'sql_sync'

export const CDC_EXECUTION_ENGINE_LABELS: Record<CdcExecutionEngine, string> = {
  auto: '自动匹配',
  yaml: 'CDC YAML',
  sql: 'Flink SQL CDC',
}

export const CDC_RESOLVED_ENGINE_LABELS: Record<ResolvedCdcExecutionEngine, string> = {
  yaml: 'CDC YAML',
  sql: 'Flink SQL CDC',
}

export function normalizeCdcExecutionEngine(value: unknown): CdcExecutionEngine {
  return value === 'yaml' || value === 'sql' || value === 'auto' ? value : 'auto'
}

export function isYamlExecutionEngineAllowed(sourceType: unknown): boolean {
  return normalizeEndpointType(sourceType) === 'mysql'
}

export function isSqlExecutionEngineAllowed(sourceType: unknown): boolean {
  const type = normalizeEndpointType(sourceType)
  return type === 'mysql' || type === 'mongodb' || type === 'postgresql'
}

export function sqlCdcSupportsMultipleTables(sourceType: unknown): boolean {
  return normalizeEndpointType(sourceType) === 'mongodb'
}

/** Current image auto match: MySQL -> CDC YAML, MongoDB/PostgreSQL -> SQL. */
export function autoCdcExecutionEngine(sourceType: unknown): ResolvedCdcExecutionEngine {
  const type = normalizeEndpointType(sourceType)
  if (type === 'mongodb' || type === 'postgresql') return 'sql'
  return 'yaml'
}

export function resolveCdcExecutionEngine(
  selection: unknown,
  sourceType: unknown,
): ResolvedCdcExecutionEngine {
  const selected = normalizeCdcExecutionEngine(selection)
  const type: CdcEndpointType = normalizeEndpointType(sourceType)
  if (selected === 'yaml' && isYamlExecutionEngineAllowed(type)) return 'yaml'
  if (selected === 'sql' && isSqlExecutionEngineAllowed(type)) return 'sql'
  if (selected === 'auto') return autoCdcExecutionEngine(type)
  // Unsupported explicit selections fall back to the source's auto match so
  // an incompatible engine can never be submitted.
  if (selected === 'yaml' || selected === 'sql') {
    return autoCdcExecutionEngine(type)
  }
  return autoCdcExecutionEngine(type)
}

export function cdcJobTypeForEngine(
  engine: ResolvedCdcExecutionEngine,
): CdcExecutionJobType {
  return engine === 'yaml' ? 'cdc_yaml' : 'sql_sync'
}

export function cdcEngineFromJobType(jobType: unknown): ResolvedCdcExecutionEngine | undefined {
  if (jobType === 'cdc_yaml') return 'yaml'
  if (jobType === 'sql_sync') return 'sql'
  return undefined
}

/** Actual engine of a persisted task; jobType is authoritative. */
export function cdcExecutionEngineForJob(
  job: Pick<SyncJob, 'cdc' | 'jobType'> | null | undefined,
): ResolvedCdcExecutionEngine | undefined {
  if (!job) return undefined
  const fromJobType = cdcEngineFromJobType(job.jobType)
  if (fromJobType) return fromJobType
  const cdc = (job.cdc ?? {}) as Record<string, unknown>
  const selected = cdc.executionEngine
  if (selected === 'yaml' || selected === 'sql') return selected
  return undefined
}

/**
 * Selection shown when editing an existing task. Historical tasks without
 * `cdc.executionEngine` display their actual jobType instead of `auto`, so
 * editing never migrates engines implicitly.
 */
export function cdcExecutionSelectionForJob(
  job: Pick<SyncJob, 'cdc' | 'jobType'> | null | undefined,
): CdcExecutionEngine {
  if (!job) return 'auto'
  const cdc = (job.cdc ?? {}) as Record<string, unknown>
  if (cdc.executionEngine === 'auto' || cdc.executionEngine === 'yaml' || cdc.executionEngine === 'sql') {
    return cdc.executionEngine
  }
  return cdcExecutionEngineForJob(job) ?? 'auto'
}

export function cdcExecutionEngineFromJob(
  job: Pick<SyncJob, 'cdc' | 'jobType'> | null | undefined,
): ResolvedCdcExecutionEngine | undefined {
  return cdcExecutionEngineForJob(job)
}

export function isSqlCdcJob(
  job: Pick<SyncJob, 'cdc' | 'creationPurpose' | 'jobType' | 'syncMode'> | null | undefined,
): boolean {
  if (!job) return false
  if (job.creationPurpose && job.creationPurpose !== 'cdc') return false
  return job.jobType === 'sql_sync' && job.syncMode === 'cdc' && job.creationPurpose === 'cdc'
}

export function isCdcYamlJob(
  job: Pick<SyncJob, 'cdc' | 'creationPurpose' | 'jobType' | 'syncMode'> | null | undefined,
): boolean {
  return Boolean(job && job.jobType === 'cdc_yaml')
}

export function cdcEngineOptionsForSource(sourceType: unknown): Array<{
  disabled?: boolean
  label: string
  value: CdcExecutionEngine
}> {
  const yamlAllowed = isYamlExecutionEngineAllowed(sourceType)
  const sqlAllowed = isSqlExecutionEngineAllowed(sourceType)
  return [
    { label: CDC_EXECUTION_ENGINE_LABELS.auto, value: 'auto' },
    {
      disabled: !yamlAllowed,
      label: CDC_EXECUTION_ENGINE_LABELS.yaml,
      value: 'yaml',
    },
    {
      disabled: !sqlAllowed,
      label: CDC_EXECUTION_ENGINE_LABELS.sql,
      value: 'sql',
    },
  ]
}

export function autoEngineLabel(sourceType: unknown): string {
  const matched = autoCdcExecutionEngine(sourceType)
  return `${CDC_EXECUTION_ENGINE_LABELS.auto}（${CDC_RESOLVED_ENGINE_LABELS[matched]}）`
}

export function cdcExecutionEngineForCreateInput(input: {
  executionEngine: unknown
  sourceType: unknown
}): ResolvedCdcExecutionEngine {
  return resolveCdcExecutionEngine(input.executionEngine, input.sourceType)
}

export function normalizeSqlSourceTableIds(sourceTableIds: ReadonlyArray<unknown>): string[] {
  const seen = new Set<string>()
  const ordered: string[] = []
  for (const value of sourceTableIds) {
    const id = String(value ?? '').trim()
    if (!id || seen.has(id)) continue
    seen.add(id)
    ordered.push(id)
  }
  return ordered
}

/** SQL sends the first selected table as sourceTableId; multi collections use '*'. */
export function sqlCdcTargetTable(sourceType: unknown, sourceTableIds: ReadonlyArray<unknown>): string {
  return sqlCdcSupportsMultipleTables(sourceType) && normalizeSqlSourceTableIds(sourceTableIds).length > 1
    ? '*'
    : ''
}

export function cdcExecutionEngineSelectionForSourceChange(
  current: CdcExecutionEngine,
  sourceType: unknown,
): CdcExecutionEngine {
  if (current === 'yaml' && !isYamlExecutionEngineAllowed(sourceType)) {
    return 'auto'
  }
  if (current === 'sql' && !isSqlExecutionEngineAllowed(sourceType)) {
    return 'auto'
  }
  return current
}

export const cdcExecutionEngineSelectionForJob = cdcExecutionSelectionForJob
export const resolveCdcEngine = resolveCdcExecutionEngine

/** Historical MongoDB CDC YAML tasks must be copied into the SQL form, never migrated in place. */
export function isLegacyMongoCdcYamlJob(
  job: Pick<SyncJob, 'jobType'> | null | undefined,
  sourceType: unknown,
): boolean {
  return Boolean(job && job.jobType === 'cdc_yaml' && normalizeEndpointType(sourceType) === 'mongodb')
}
