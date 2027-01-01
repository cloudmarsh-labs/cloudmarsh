export interface ReleaseVersionLike {
  version?: unknown;
}

export interface ReleaseCurrentUser {
  displayName?: string;
  id?: string;
  username?: string;
}

export type JobRuntimeTone =
  | 'danger'
  | 'info'
  | 'neutral'
  | 'success'
  | 'warning';

export interface JobRuntimeTag {
  color: string;
  label: string;
}

export interface RunDurationInput {
  finishedAt?: string;
  id?: string;
  startedAt?: string;
  status?: string;
}

interface LiveRunJob {
  lastRun?: {
    id?: string;
    status?: string;
  } | null;
  status?: string;
}

interface JobRuntimeJobLike {
  jobType?: string;
  lastRun?: {
    status?: string;
  } | null;
  status?: string;
  syncMode?: string;
}

interface JobRuntimeAvailability {
  label: string;
  tone: JobRuntimeTone;
}

export function jobStatusDisplayLabel(status?: string): string {
  if (status === 'published') return '已发布';
  if (status === 'paused') return '已暂停';
  if (status === 'draft') return '草稿';
  return status || '-';
}

export function jobStatusTagColor(status?: string): string {
  if (status === 'published') return 'success';
  if (status === 'paused') return 'warning';
  return 'default';
}

export function latestReleaseVersion(
  releases?: readonly (ReleaseVersionLike | null | undefined)[] | null,
): number | null {
  let latest: number | null = null;
  for (const release of releases ?? []) {
    const version = Number(release?.version);
    if (!Number.isInteger(version) || version <= 0) continue;
    if (latest === null || version > latest) latest = version;
  }
  return latest;
}

export function releaseStatusLabel(
  release: ReleaseVersionLike | null | undefined,
  latestVersion: number | null,
  jobStatus?: string,
): string {
  const version = Number(release?.version);
  if (latestVersion === null || !Number.isInteger(version) || version !== latestVersion) {
    return '历史版本';
  }
  return jobStatus === 'published' ? '当前版本' : '最近发布';
}

export function releaseStatusColor(
  release: ReleaseVersionLike | null | undefined,
  latestVersion: number | null,
  jobStatus?: string,
): string {
  const version = Number(release?.version);
  if (latestVersion === null || !Number.isInteger(version) || version !== latestVersion) {
    return 'default';
  }
  return jobStatus === 'published' ? 'success' : 'warning';
}

export function jobVersionTagText(
  jobStatus: string | undefined,
  latestVersion: number | null,
): string {
  const status = jobStatusDisplayLabel(jobStatus);
  return latestVersion === null ? status : `${status} · v${latestVersion}`;
}

function jobRuntimeAvailability(
  job: JobRuntimeJobLike | null | undefined,
): JobRuntimeAvailability {
  if (!job) return { label: '未启动', tone: 'neutral' };
  if (job.status === 'paused') return { label: '已停止', tone: 'neutral' };
  if (job.status === 'draft') return { label: '未启动', tone: 'neutral' };

  const runStatus = job.lastRun?.status;
  if (!runStatus) return { label: '未启动', tone: 'neutral' };
  if (runStatus === 'offline') return { label: '已停止', tone: 'neutral' };
  if (runStatus === 'failed') return { label: '失败', tone: 'danger' };
  if (runStatus === 'canceled') return { label: '已取消', tone: 'neutral' };
  if (runStatus === 'success') return { label: '已完成', tone: 'success' };
  if (runStatus === 'deploying') return { label: '启动中', tone: 'info' };
  if (runStatus === 'running') return { label: '运行中', tone: 'info' };
  return { label: '状态未知', tone: 'neutral' };
}

export function jobRuntimeTag(job: JobRuntimeJobLike | null | undefined): JobRuntimeTag {
  const availability = jobRuntimeAvailability(job);
  const colorByTone: Record<JobRuntimeTone, string> = {
    danger: 'red',
    info: 'blue',
    neutral: 'default',
    success: 'green',
    warning: 'orange',
  };
  return {
    color: colorByTone[availability.tone] ?? 'default',
    label: availability.label,
  };
}

export function releasePublisherName(
  createdBy: string | null | undefined,
  currentUser: ReleaseCurrentUser | null | undefined,
): string {
  const raw = (createdBy ?? '').trim();
  if (!raw) return '—';
  const currentId = (currentUser?.id ?? '').trim();
  if (currentId && raw === currentId) {
    return (
      currentUser?.displayName?.trim() ||
      currentUser?.username?.trim() ||
      raw
    );
  }
  return raw;
}

export function isLiveRun(
  run: Pick<RunDurationInput, 'finishedAt' | 'id' | 'status'> | null | undefined,
  job: LiveRunJob | null | undefined,
): boolean {
  if (!run || !job) return false;
  if (job.status !== 'published' || run.status !== 'running') return false;
  if (run.finishedAt) return false;
  return Boolean(
    run.id &&
      job.lastRun?.id === run.id &&
      job.lastRun?.status === 'running',
  );
}

function parseTimestamp(value?: string): number | null {
  if (!value) return null;
  const timestamp = new Date(value).getTime();
  return Number.isFinite(timestamp) ? timestamp : null;
}

export function formatDurationMs(duration: number): string {
  if (duration < 1000) return `${Math.round(duration)}ms`;
  if (duration < 60_000) return `${Math.round(duration / 1000)}s`;
  return `${Math.round(duration / 60_000)}min`;
}

export function formatRunDuration(
  run: RunDurationInput,
  options: { live?: boolean; now?: number } = {},
): string {
  const startedAt = parseTimestamp(run.startedAt);
  if (startedAt === null) return '-';
  let finishedAt: number | null;
  if (options.live && !run.finishedAt) {
    finishedAt = options.now ?? Date.now();
  } else {
    finishedAt = parseTimestamp(run.finishedAt);
  }
  if (finishedAt === null || !Number.isFinite(finishedAt)) return '-';
  const duration = finishedAt - startedAt;
  if (!Number.isFinite(duration) || duration < 0) return '-';
  return formatDurationMs(duration);
}
