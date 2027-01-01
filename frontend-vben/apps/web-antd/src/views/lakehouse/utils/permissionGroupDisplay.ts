const PERMISSION_GROUP_ERROR_PATH =
  /(?:^|\/)admin\/(?:permission-groups|users)(?:\/|$)/;

export function isPermissionGroupRelatedRequest(url?: string) {
  if (!url) return false;
  const path = url.split(/[?#]/, 1)[0] ?? '';
  return PERMISSION_GROUP_ERROR_PATH.test(path);
}

function readErrorMessage(cause: unknown) {
  if (typeof cause === 'string') return cause;
  if (!cause || typeof cause !== 'object') return '';

  const record = cause as Record<string, unknown>;
  const responseData = (record.response as { data?: unknown } | undefined)?.data;
  if (responseData && typeof responseData === 'object') {
    const data = responseData as Record<string, unknown>;
    for (const key of ['error', 'message']) {
      const value = data[key];
      if (typeof value === 'string' && value) return value;
    }
  }
  for (const key of ['error', 'message']) {
    const value = record[key];
    if (typeof value === 'string' && value) return value;
  }
  return '';
}

export function normalizePermissionGroupErrorText(message: unknown) {
  if (typeof message !== 'string') return '';
  return message
    .replace(/权限组/g, '数据角色')
    .replace(/permission group not found/gi, '数据角色不存在');
}

export function displayPermissionGroupError(cause: unknown, fallback: string) {
  const message = readErrorMessage(cause);
  return message ? normalizePermissionGroupErrorText(message) : fallback;
}
