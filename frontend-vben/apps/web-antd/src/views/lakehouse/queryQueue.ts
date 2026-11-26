export type QueryPriority = 'interactive' | 'normal';

export interface QueryResourceGroup {
  id: string;
  name: string;
  description: string;
  available: boolean;
  waiting: number;
  running: number;
  concurrency: number;
  estimatedWaitSeconds: number;
  maxRuntimeSeconds: number;
  cpuCores: number;
  memoryGb: number;
  tags: string[];
}

export interface QueryResourceSummary {
  groups: QueryResourceGroup[];
  stats: {
    waiting: number;
    running: number;
    successToday: number;
    p95WaitSeconds: number;
  };
  refreshedAt: string;
}

export type QueueJobStatus =
  | 'cancelled'
  | 'failed'
  | 'queued'
  | 'running'
  | 'success';

export interface QueryQueueEntry {
  id: string;
  queryId?: string;
  sqlPreview: string;
  catalog?: string;
  groupId: string;
  groupName: string;
  owner: string;
  submitter: string;
  priority: QueryPriority;
  status: QueueJobStatus;
  position?: number;
  submittedAt: string;
  startedAt?: string;
  finishedAt?: string;
  queuedMs?: number;
  durationMs?: number;
  rowCount?: number;
  errorSummary?: string;
}

export interface QueryQueueOverview {
  active: QueryQueueEntry[];
  recent: QueryQueueEntry[];
  resources: QueryResourceSummary;
  refreshedAt: string;
}

export interface SubmitQueryQueueInput {
  sql: string;
  catalog?: string;
  schema?: string;
  groupId: string;
  priority: QueryPriority;
}

const TERMINAL_STATUSES = new Set<QueueJobStatus>([
  'cancelled',
  'failed',
  'success',
]);

export function isQueueJobPending(status: QueueJobStatus) {
  return !TERMINAL_STATUSES.has(status);
}

export function queueStatusLabel(status: QueueJobStatus) {
  return {
    cancelled: '已取消',
    failed: '失败',
    queued: '等待中',
    running: '运行中',
    success: '成功',
  }[status];
}

export function queueStatusColor(status: QueueJobStatus) {
  return {
    cancelled: 'default',
    failed: 'red',
    queued: 'blue',
    running: 'processing',
    success: 'green',
  }[status];
}

export function compactQueueSql(sqlPreview: string, max = 78) {
  const compact = sqlPreview.replace(/\s+/g, ' ').trim();
  return compact.length > max ? `${compact.slice(0, max)}…` : compact;
}

export function formatQueueTimestamp(value?: string) {
  if (!value) return '-';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return value;
  return new Intl.DateTimeFormat('zh-CN', {
    day: '2-digit',
    hour: '2-digit',
    hour12: false,
    minute: '2-digit',
    month: '2-digit',
    second: '2-digit',
  }).format(date);
}

export function formatQueueDuration(milliseconds?: number) {
  if (milliseconds === undefined || !Number.isFinite(milliseconds)) return '-';
  if (milliseconds < 1000) return `${Math.round(milliseconds)} ms`;
  const seconds = Math.round(milliseconds / 1000);
  if (seconds < 60) return `${seconds} 秒`;
  return `${Math.floor(seconds / 60)} 分 ${seconds % 60} 秒`;
}
