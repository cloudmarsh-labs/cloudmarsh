const API_BASE_PATH = '/api/v1';
const ABSOLUTE_HTTP_URL = /^https?:\/\//i;
const API_URL_QUERY_PARAMETER = 'apiUrl';

/**
 * Kubernetes NodePort deployments commonly expose the web and API Services on
 * different host ports. An explicit query parameter lets the operator give the
 * browser the reachable API origin without rebuilding the frontend image.
 */
export function apiBaseURLWithPageOverride(
  configured: unknown,
  search: string | undefined = typeof window === 'undefined'
    ? undefined
    : window.location.search,
  currentOrigin: string | undefined = currentPageOrigin(),
): string {
  if (!search) return String(configured ?? '');
  const override = new URLSearchParams(search).get(API_URL_QUERY_PARAMETER)?.trim();
  if (!override) return String(configured ?? '');
  if (!override.startsWith('//') && !ABSOLUTE_HTTP_URL.test(override)) {
    if (!currentOrigin) invalidApiBaseURL('a relative page override requires a page origin');
    return normalizeApiBaseURL(new URL(override, currentOrigin).href);
  }
  return normalizeApiBaseURL(override);
}

function invalidApiBaseURL(reason: string): never {
  throw new Error(`Invalid VITE_GLOB_API_URL: ${reason}`);
}

/**
 * Validates the configured API base while preserving the same-origin
 * `/api/v1` form used by the default deployment.
 */
export function normalizeApiBaseURL(value: unknown): string {
  if (typeof value !== 'string' || !value) {
    invalidApiBaseURL('the value must not be blank');
  }
  if (value !== value.trim() || /\s/.test(value)) {
    invalidApiBaseURL('whitespace and newlines are not allowed');
  }
  if (value === API_BASE_PATH) return value;
  if (value.startsWith('//')) {
    invalidApiBaseURL('protocol-relative URLs are not allowed');
  }
  if (!ABSOLUTE_HTTP_URL.test(value)) {
    invalidApiBaseURL(`only ${API_BASE_PATH} or an absolute HTTP(S) URL is allowed`);
  }
  if (value.includes('?') || value.includes('#')) {
    invalidApiBaseURL('query strings and fragments are not allowed');
  }

  let url: URL;
  try {
    url = new URL(value);
  } catch {
    invalidApiBaseURL('the absolute URL is malformed');
  }
  if (url.protocol !== 'http:' && url.protocol !== 'https:') {
    invalidApiBaseURL('the URL protocol must be HTTP or HTTPS');
  }
  if (!url.hostname) {
    invalidApiBaseURL('the URL must include a host');
  }
  if (url.username || url.password) {
    invalidApiBaseURL('URL credentials are not allowed');
  }
  if (url.pathname !== API_BASE_PATH) {
    invalidApiBaseURL(`the URL path must be exactly ${API_BASE_PATH}`);
  }

  return `${url.origin}${url.pathname}`;
}

function normalizeApiPath(path: string): string {
  if (!path || /[\r\n]/.test(path)) {
    throw new Error('API request path must not be blank or contain newlines');
  }
  if (path.startsWith('//') || ABSOLUTE_HTTP_URL.test(path)) {
    throw new Error('API request path must be relative to the configured API base');
  }

  let normalized = path.startsWith('/') ? path : `/${path}`;
  if (normalized === API_BASE_PATH) return '';
  if (
    normalized.startsWith(`${API_BASE_PATH}/`) ||
    normalized.startsWith(`${API_BASE_PATH}?`) ||
    normalized.startsWith(`${API_BASE_PATH}#`)
  ) {
    normalized = normalized.slice(API_BASE_PATH.length);
  }
  return normalized;
}

function currentPageOrigin(): string | undefined {
  return typeof window === 'undefined' ? undefined : window.location.origin;
}

/**
 * Builds an absolute request URL. A relative API base stays on the current
 * deployment origin, while an explicitly configured API origin is preserved.
 */
export function buildApiRequestURL(
  apiBaseURL: unknown,
  path: string,
  pageOrigin: string | undefined = currentPageOrigin(),
): string {
  const normalizedBaseURL = normalizeApiBaseURL(apiBaseURL);
  const normalizedPath = normalizeApiPath(path);

  let absoluteBaseURL: URL;
  if (normalizedBaseURL.startsWith('/')) {
    if (!pageOrigin) {
      throw new Error('Cannot resolve a relative API base without a page origin');
    }
    absoluteBaseURL = new URL(normalizedBaseURL, pageOrigin);
  } else {
    absoluteBaseURL = new URL(normalizedBaseURL);
  }

  return new URL(`${absoluteBaseURL.pathname}${normalizedPath}`, absoluteBaseURL.origin).href;
}
