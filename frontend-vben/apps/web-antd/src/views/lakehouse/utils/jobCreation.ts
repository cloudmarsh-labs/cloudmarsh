import type { JobCreationPurpose, SyncJob } from '#/lakehouse-api';
import { autoCdcExecutionEngine } from './cdcExecutionEngine';

/**
 * First-level task entries. The console starts from what the user wants to do
 * instead of exposing the execution engine (SQL vs YAML) first.
 */
export type JobEntryKey = 'acceleration' | 'batch' | 'cdc' | 'kafka' | 'sql';

export type JobEntrySourceKind =
  | 'batch'
  | 'cdc'
  | 'kafka'
  | 'sql';

const CREATION_PURPOSES: readonly JobCreationPurpose[] = [
  'batch',
  'cdc',
  'kafka',
  'sql',
];

export const CREATION_PURPOSE_LABELS: Record<JobCreationPurpose, string> = {
  batch: '批同步',
  cdc: 'CDC 任务',
  kafka: 'Kafka 流式',
  sql: 'SQL 加工',
};

export const JOB_ENTRY_LABELS: Record<JobEntryKey, string> = {
  acceleration: '数据加速',
  batch: '批同步',
  cdc: 'CDC 任务',
  kafka: 'Kafka',
  sql: 'SQL 加工',
};

const CDC_SOURCE_TYPES = new Set(['mysql', 'mongodb']);
const POSTGRES_SOURCE_TYPES = new Set(['postgres', 'postgresql', 'pgsql']);

export function normalizeCreationPurpose(
  value: unknown,
): JobCreationPurpose | undefined {
  return CREATION_PURPOSES.includes(value as JobCreationPurpose)
    ? (value as JobCreationPurpose)
    : undefined;
}

export function isPostgresSourceType(type?: string) {
  return POSTGRES_SOURCE_TYPES.has(String(type ?? '').toLowerCase());
}

export function isKafkaSourceType(type?: string) {
  const normalized = String(type ?? '').toLowerCase();
  return normalized === 'kafka' || normalized.startsWith('kafka_');
}

export function isCdcSourceType(type?: string) {
  return CDC_SOURCE_TYPES.has(String(type ?? '').toLowerCase());
}

/**
 * Whether a task runs as a CDC job. New tasks persist `creationPurpose`, but
 * older `cdc_yaml` / `sql_sync + syncMode=cdc` tasks keep their historical
 * shape and must still be recognised without guessing the purpose.
 */
export function isCdcJob(
  job: Pick<SyncJob, 'creationPurpose' | 'jobType' | 'syncMode'>,
) {
  const purpose = normalizeCreationPurpose(job.creationPurpose);
  if (purpose && purpose !== 'cdc') return false;
  return job.jobType === 'cdc_yaml' || job.syncMode === 'cdc';
}

/**
 * Resolve the entry a task belongs to. Returns `undefined` for legacy
 * `sql_sync` batch/SQL tasks: the saved record cannot tell those apart, so the
 * console must not guess and migrate them based on SQL text.
 */
export function jobEntryKey(
  job: Pick<SyncJob, 'creationPurpose' | 'jobType' | 'syncMode'>,
): JobEntryKey | undefined {
  if (job.jobType === 'acceleration') return 'acceleration';
  const purpose = normalizeCreationPurpose(job.creationPurpose);
  if (purpose) return purpose;
  if (job.jobType === 'cdc_yaml') return 'cdc';
  if (job.syncMode === 'cdc') return 'cdc';
  return undefined;
}

/** Type label used by the task list, detail page and prompts. */
export function jobKindLabel(
  job: Pick<SyncJob, 'creationPurpose' | 'jobType' | 'syncMode'>,
) {
  if (job.jobType === 'acceleration') return '数据加速';
  const purpose = normalizeCreationPurpose(job.creationPurpose);
  if (purpose === 'kafka') return 'Kafka 流式同步';
  if (purpose === 'sql') return 'SQL 加工';
  if (purpose === 'batch') return '批同步';
  if (isCdcJob(job)) return 'CDC 任务';
  return '数据同步';
}

/**
 * Short label for the task-list mode column. CDC YAML is an implementation
 * detail: users see “CDC 任务”, never “CDC YAML”.
 */
export function jobModeLabel(
  job: Pick<SyncJob, 'creationPurpose' | 'jobType' | 'syncMode'>,
) {
  if (job.jobType === 'acceleration') return '数据加速';
  const purpose = normalizeCreationPurpose(job.creationPurpose);
  if (purpose === 'kafka') return 'Kafka 流式';
  if (purpose === 'sql') return 'SQL 加工';
  if (isCdcJob(job)) return 'CDC 任务';
  const labels: Record<string, string> = {
    incremental: '增量同步',
    overwrite: '全量覆盖',
  };
  return labels[job.syncMode] ?? job.syncMode;
}

export function jobModeColor(
  job: Pick<SyncJob, 'creationPurpose' | 'jobType' | 'syncMode'>,
) {
  if (job.jobType === 'acceleration') return 'gold';
  const purpose = normalizeCreationPurpose(job.creationPurpose);
  if (purpose === 'kafka') return 'cyan';
  if (purpose === 'sql') return 'geekblue';
  if (isCdcJob(job)) return 'purple';
  const colors: Record<string, string> = {
    incremental: 'green',
    overwrite: 'blue',
  };
  return colors[job.syncMode] ?? 'default';
}

/** Sources offered by each entry, before the capability gate is applied. */
export function sourceAllowedForEntry(
  entry: JobEntrySourceKind,
  sourceType?: string,
) {
  const type = String(sourceType ?? '').toLowerCase();
  if (!type) return false;
  if (entry === 'kafka') return isKafkaSourceType(type);
  if (entry === 'cdc') {
    return isCdcSourceType(type) || isPostgresSourceType(type);
  }
  if (entry === 'batch') {
    // ClickHouse is a sink in the current platform; Kafka is stream-only.
    return type !== 'kafka' && type !== 'clickhouse';
  }
  return true;
}

/**
 * The persisted identifiers for a new task. PostgreSQL CDC reuses the SQL
 * execution engine (`sql_sync`) but is explicitly tagged as a CDC task.
 */
export function creationIdentifiers(entry: JobEntrySourceKind, sourceType?: string) {
  if (entry === 'cdc') {
    if (autoCdcExecutionEngine(sourceType) === 'sql') {
      return {
        creationPurpose: 'cdc' as JobCreationPurpose,
        jobType: 'sql_sync' as const,
        syncMode: 'cdc' as const,
      };
    }
    return {
      creationPurpose: 'cdc' as JobCreationPurpose,
      jobType: 'cdc_yaml' as const,
      syncMode: 'cdc' as const,
    };
  }
  if (entry === 'kafka') {
    return {
      creationPurpose: 'kafka' as JobCreationPurpose,
      jobType: 'sql_sync' as const,
      syncMode: 'cdc' as const,
    };
  }
  if (entry === 'batch') {
    return {
      creationPurpose: 'batch' as JobCreationPurpose,
      jobType: 'sql_sync' as const,
      syncMode: 'overwrite' as const,
    };
  }
  return {
    creationPurpose: 'sql' as JobCreationPurpose,
    jobType: 'sql_sync' as const,
    syncMode: 'overwrite' as const,
  };
}

export function isSupportedCreationPurpose(value: unknown) {
  return normalizeCreationPurpose(value) !== undefined;
}
