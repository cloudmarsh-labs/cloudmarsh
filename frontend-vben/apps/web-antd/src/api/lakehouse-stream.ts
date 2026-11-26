import type { AnalyzeRuntimeLogsPayload } from '#/lakehouse-api';

import { authState, clearSession } from '#/auth';
import { api } from '#/lakehouse-api';
import { isLakehouseMockEnabled } from '#/mock-api';
import { useAppConfig } from '@vben/hooks';

import { apiBaseURLWithPageOverride, buildApiRequestURL, normalizeApiBaseURL } from './api-url';

interface StreamOptions {
  signal?: AbortSignal;
  onChunk?: (chunk: string) => void;
}

const { apiURL } = useAppConfig(import.meta.env, import.meta.env.PROD);
const apiBaseURL = normalizeApiBaseURL(apiBaseURLWithPageOverride(apiURL));

function headers() {
  const result = new Headers({
    Accept: 'text/plain',
    'Content-Type': 'application/json',
  });
  if (authState.token) result.set('Authorization', `Bearer ${authState.token}`);
  if (authState.currentTenantId) {
    result.set('X-Tenant-ID', authState.currentTenantId);
  }
  return result;
}

async function streamText(
  path: string,
  payload: AnalyzeRuntimeLogsPayload,
  options: StreamOptions,
) {
  const response = await fetch(buildApiRequestURL(apiBaseURL, path), {
    body: JSON.stringify(payload),
    headers: headers(),
    method: 'POST',
    signal: options.signal,
  });
  if (!response.ok) {
    const detail = await response.text().catch(() => '');
    if (response.status === 401) {
      clearSession();
      if (window.location.pathname !== '/login') window.location.href = '/login';
    }
    let message = detail;
    try {
      const parsed = JSON.parse(detail) as { error?: string; message?: string };
      message = parsed.error ?? parsed.message ?? detail;
    } catch {
      // Keep plain text error bodies as-is.
    }
    throw new Error(message || `流式请求失败（${response.status}）`);
  }
  if (!response.body) throw new Error('当前浏览器不支持流式响应');

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let content = '';
  while (true) {
    const { done, value } = await reader.read();
    if (done) break;
    const chunk = decoder.decode(value, { stream: true });
    if (!chunk) continue;
    content += chunk;
    options.onChunk?.(chunk);
  }
  const tail = decoder.decode();
  if (tail) {
    content += tail;
    options.onChunk?.(tail);
  }
  return content;
}

export async function streamJobDiagnosis(
  id: string,
  payload: AnalyzeRuntimeLogsPayload,
  options: StreamOptions = {},
) {
  if (isLakehouseMockEnabled()) {
    const result = await api.diagnoseJob(id, payload);
    options.onChunk?.(result.summary);
    return result.summary;
  }
  return streamText(
    `/jobs/${encodeURIComponent(id)}/ai-diagnosis/stream`,
    payload,
    options,
  );
}

export async function streamJobRuntimeLogAnalysis(
  id: string,
  payload: AnalyzeRuntimeLogsPayload,
  options: StreamOptions = {},
) {
  if (isLakehouseMockEnabled()) {
    const result = await api.analyzeJobRuntimeLogs(id, payload);
    options.onChunk?.(result.summary);
    return result.summary;
  }
  return streamText(
    `/jobs/${encodeURIComponent(id)}/runtime-logs/ai-analysis/stream`,
    payload,
    options,
  );
}
