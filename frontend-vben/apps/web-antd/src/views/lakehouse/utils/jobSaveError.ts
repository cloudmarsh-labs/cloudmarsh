export interface JobSaveErrorInfo {
  conflict: boolean;
  message: string;
  currentUpdatedAt?: string;
}

const CONFLICT_HINTS = [
  'version conflict',
  'version_conflict',
  'stale_version',
  'staleversion',
  '已被其他',
  '已被更新',
  '版本冲突',
  '配置已更新',
  '任务已更新',
  '任务不存在或已更新',
];

function readResponseBody(error: unknown): Record<string, unknown> {
  const maybe = error as {
    response?: { data?: unknown; status?: number };
  };
  const data = maybe?.response?.data;
  return data && typeof data === 'object'
    ? (data as Record<string, unknown>)
    : {};
}

function readStatus(error: unknown) {
  return Number(
    (error as { response?: { status?: number } })?.response?.status ?? 0,
  );
}

/**
 * Detect the stale-write rejection so the editor can keep the draft, tell the
 * user that someone else saved first and offer a reload instead of silently
 * overwriting newer content.
 */
export function parseJobSaveError(error: unknown): JobSaveErrorInfo {
  const body = readResponseBody(error);
  const status = readStatus(error);
  const rawMessage =
    String(body.error ?? body.message ?? '').trim() ||
    (error instanceof Error ? error.message : '') ||
    '保存失败';
  const code = String(body.code ?? body.errorCode ?? '').toLowerCase();
  const conflictByStatus = status === 409 || status === 412;
  const conflictByCode = CONFLICT_HINTS.some((hint) =>
    code.includes(hint.replaceAll(' ', '_')),
  );
  const conflictByMessage = CONFLICT_HINTS.some((hint) =>
    rawMessage.toLowerCase().includes(hint),
  );
  const currentUpdatedAt = String(
    body.currentUpdatedAt ?? body.updatedAt ?? '',
  ).trim();
  const conflict = conflictByStatus || conflictByCode || conflictByMessage;
  return {
    conflict,
    message: conflict
      ? `任务已被其他人更新，当前修改尚未保存。${rawMessage}`
      : rawMessage,
    currentUpdatedAt: currentUpdatedAt || undefined,
  };
}

export function isStaleWriteError(error: unknown) {
  return parseJobSaveError(error).conflict;
}
