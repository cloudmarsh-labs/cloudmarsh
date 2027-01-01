export type JobCreationPurpose = 'batch' | 'cdc' | 'kafka' | 'sql';

const CDC_SOURCE_TYPES = new Set(['mysql', 'mongodb']);
const POSTGRES_SOURCE_TYPES = new Set(['postgres', 'postgresql', 'pgsql']);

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

/** Sources offered by each creation entry. */
export function sourceAllowedForEntry(
  entry: 'batch' | 'cdc' | 'kafka',
  sourceType?: string,
) {
  const type = String(sourceType ?? '').toLowerCase();
  if (!type) return false;
  if (entry === 'kafka') return isKafkaSourceType(type);
  if (entry === 'cdc') return isCdcSourceType(type);
  if (entry === 'batch') {
    // Batch sync currently supports MySQL/PostgreSQL sources only; Kafka is
    // stream-only, MongoDB uses CDC and ClickHouse is a sink.
    return type === 'mysql' || isPostgresSourceType(type);
  }
  return false;
}
