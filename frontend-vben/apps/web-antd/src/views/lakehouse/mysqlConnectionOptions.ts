export const MYSQL_SSL_MODES = [
  'DISABLED',
  'PREFERRED',
  'REQUIRED',
  'VERIFY_CA',
  'VERIFY_IDENTITY',
] as const;

export type MySqlSslMode = (typeof MYSQL_SSL_MODES)[number];

export const DEFAULT_MYSQL_SSL_MODE: MySqlSslMode = 'PREFERRED';
export const DEFAULT_MYSQL_ALLOW_PUBLIC_KEY_RETRIEVAL = false;

export const MYSQL_SSL_MODE_OPTIONS: ReadonlyArray<{
  label: string;
  value: MySqlSslMode;
}> = [
  { label: '禁用 SSL', value: 'DISABLED' },
  { label: '优先 SSL', value: 'PREFERRED' },
  { label: '强制 SSL', value: 'REQUIRED' },
  { label: '校验 CA 证书', value: 'VERIFY_CA' },
  { label: '校验证书与主机名', value: 'VERIFY_IDENTITY' },
];

export const MYSQL_CONNECTION_OPTIONS_PLACEHOLDER =
  'charset=utf8mb4\nconnectTimeout=10000\nserverTimezone=Asia/Shanghai';

export const MYSQL_CONNECTION_OPTION_FORMAT_ERROR =
  'MySQL 连接参数格式错误，请使用 key=value';
export const MYSQL_CONNECTION_OPTION_UNSUPPORTED_ERROR =
  'MySQL 连接参数包含暂不支持的字段';
export const MYSQL_CONNECTION_OPTION_CREDENTIAL_ERROR =
  'MySQL 连接参数不能包含用户名、密码或地址等凭据字段';
export const MYSQL_CONNECTION_OPTION_EMPTY_ERROR =
  'MySQL 连接参数的值不能为空';
export const MYSQL_CONNECTION_OPTION_VALUE_ERROR =
  'MySQL 连接参数的值不合法';
export const MYSQL_CONNECTION_OPTION_TIMEOUT_ERROR =
  'MySQL 超时参数格式不正确';
export const MYSQL_CONNECTION_OPTION_SSL_MODE_ERROR =
  'MySQL SSL 模式不合法';
export const MYSQL_CONNECTION_OPTION_PUBLIC_KEY_ERROR =
  'allowPublicKeyRetrieval 仅支持 true 或 false';
export const MYSQL_CONNECTION_OPTION_TLS_ERROR =
  'MySQL tls 仅支持 true、false、skip-verify 或 preferred';
export const MYSQL_CONNECTION_OPTION_CONFLICT_ERROR =
  'MySQL 连接参数 sslMode 与 tls 不能同时配置';
export const MYSQL_CONNECTION_OPTION_MANAGED_KEY_ERROR =
  'SSL 模式与公钥获取请使用对应配置项，不要写入额外连接参数';

interface MySqlConnectionOptionEntry {
  key: string;
  value: string;
}

export interface ParsedMySqlConnectionOptions {
  allowPublicKeyRetrieval: boolean;
  allowPublicKeyRetrievalRaw: string;
  entries: MySqlConnectionOptionEntry[];
  extraEntries: MySqlConnectionOptionEntry[];
  extraOptions: string;
  hasAllowPublicKeyRetrieval: boolean;
  hasSslMode: boolean;
  hasTls: boolean;
  sslMode: MySqlSslMode;
  sslModeRaw: string;
}

const SSL_MODE_SET = new Set<string>(MYSQL_SSL_MODES);

// Keep this map and validation in sync with the backend
// parseMySQLConnectionOptions / normalizeMySQLConnectionOptionValue helpers.
const MYSQL_CONNECTION_OPTION_CANONICAL_KEYS: Record<string, string> = {
  sslmode: 'sslMode',
  allowpublickeyretrieval: 'allowPublicKeyRetrieval',
  charset: 'charset',
  parsetime: 'parseTime',
  loc: 'loc',
  timeout: 'timeout',
  readtimeout: 'readTimeout',
  writetimeout: 'writeTimeout',
  tls: 'tls',
  allowcleartextpasswords: 'allowCleartextPasswords',
  connecttimeout: 'connectTimeout',
  sockettimeout: 'socketTimeout',
  servertimezone: 'serverTimezone',
  characterencoding: 'characterEncoding',
};

const MANAGED_OPTION_KEYS = new Set(['sslMode', 'allowPublicKeyRetrieval']);

const CREDENTIAL_OPTION_KEYS = new Set([
  'user',
  'username',
  'password',
  'passwd',
  'pwd',
  'host',
  'hostname',
  'port',
  'database',
  'dbname',
  'db',
  'schema',
  'url',
  'jdbcurl',
  'driver',
  'connectionuri',
  'connectionstring',
  'credential',
  'credentials',
  'secret',
  'token',
]);

const BOOLEAN_OPTIONS = new Set([
  'allowPublicKeyRetrieval',
  'parseTime',
  'allowCleartextPasswords',
]);
const DURATION_OPTIONS = new Set(['timeout', 'readTimeout', 'writeTimeout']);
const MILLISECOND_OPTIONS = new Set(['connectTimeout', 'socketTimeout']);
const SAFE_KEY_PATTERN = /^[A-Za-z][A-Za-z0-9]*$/;
const SAFE_CHARSET_PATTERN = /^[A-Za-z0-9_-]+$/;
const SAFE_LOC_PATTERN = /^[A-Za-z0-9_+\-/]+$/;
const SAFE_SERVER_TIMEZONE_PATTERN = /^[A-Za-z0-9_+\-./]+$/;
const GO_DURATION_PATTERN =
  /^(?:\d+(?:\.\d+)?(?:ns|us|µs|ms|s|m|h))+$/;
const MILLISECOND_PATTERN = /^\d+$/;
const FORBIDDEN_VALUE_CHARACTERS = /[\u0000-\u001f\u007f]/;

function optionParts(raw: unknown): string[] {
  const trimmed = String(raw ?? '').trim();
  if (!trimmed) return [];
  const normalized = trimmed.startsWith('?') ? trimmed.slice(1) : trimmed;
  return normalized
    .split(/[&;\r\n]+/)
    .map((part) => part.trim())
    .filter(Boolean);
}

function canonicalOptionKey(rawKey: string) {
  return MYSQL_CONNECTION_OPTION_CANONICAL_KEYS[rawKey.toLowerCase()] ?? rawKey;
}

function isSafeKey(key: string) {
  return key.length > 0 && key.length <= 64 && SAFE_KEY_PATTERN.test(key);
}

function isValidLoc(value: string) {
  if (!SAFE_LOC_PATTERN.test(value)) return false;
  if (value === 'Local') return true;
  try {
    new Intl.DateTimeFormat('en', { timeZone: value }).format(new Date());
    return true;
  } catch {
    return false;
  }
}

function durationToMillis(value: string) {
  if (!GO_DURATION_PATTERN.test(value)) return undefined;
  const units: Record<string, number> = {
    ns: 1e-6,
    us: 1e-3,
    'µs': 1e-3,
    ms: 1,
    s: 1000,
    m: 60_000,
    h: 3_600_000,
  };
  const amounts = value.matchAll(/(\d+(?:\.\d+)?)(ns|us|µs|ms|s|m|h)/g);
  let total = 0;
  for (const match of amounts) {
    total += Number(match[1]) * (units[match[2] ?? ''] ?? 0);
  }
  return Math.max(1, Math.trunc(total));
}

function positiveDuration(value: string) {
  const millis = durationToMillis(value);
  return millis !== undefined && millis > 0;
}

function normalizeMysqlJdbcCharset(value: string) {
  const normalized = value.trim().toLowerCase();
  return normalized === 'utf8' ||
    normalized === 'utf8mb3' ||
    normalized === 'utf8mb4'
    ? 'UTF-8'
    : value.trim();
}

function normalizeOptionValue(
  key: string,
  value: string,
): { error?: string; normalized: string } {
  switch (key) {
    case 'sslMode': {
      const normalized = value.trim().toUpperCase();
      return SSL_MODE_SET.has(normalized)
        ? { normalized }
        : { error: MYSQL_CONNECTION_OPTION_SSL_MODE_ERROR, normalized: value };
    }
    case 'allowPublicKeyRetrieval':
    case 'parseTime':
    case 'allowCleartextPasswords': {
      const normalized = value.trim().toLowerCase();
      return normalized === 'true' || normalized === 'false'
        ? { normalized }
        : { error: MYSQL_CONNECTION_OPTION_VALUE_ERROR, normalized: value };
    }
    case 'charset':
    case 'characterEncoding':
      return SAFE_CHARSET_PATTERN.test(value)
        ? { normalized: value }
        : { error: MYSQL_CONNECTION_OPTION_VALUE_ERROR, normalized: value };
    case 'loc':
      return isValidLoc(value)
        ? { normalized: value }
        : { error: MYSQL_CONNECTION_OPTION_VALUE_ERROR, normalized: value };
    case 'serverTimezone':
      return SAFE_SERVER_TIMEZONE_PATTERN.test(value)
        ? { normalized: value }
        : { error: MYSQL_CONNECTION_OPTION_VALUE_ERROR, normalized: value };
    case 'timeout':
    case 'readTimeout':
    case 'writeTimeout':
      return positiveDuration(value)
        ? { normalized: value }
        : { error: MYSQL_CONNECTION_OPTION_TIMEOUT_ERROR, normalized: value };
    case 'connectTimeout':
    case 'socketTimeout': {
      if (
        !MILLISECOND_PATTERN.test(value) ||
        !Number.isFinite(Number(value)) ||
        Number(value) <= 0
      ) {
        return { error: MYSQL_CONNECTION_OPTION_TIMEOUT_ERROR, normalized: value };
      }
      return { normalized: String(Number(value)) };
    }
    case 'tls': {
      const normalized = value.trim().toLowerCase();
      return normalized === 'true' ||
        normalized === 'false' ||
        normalized === 'skip-verify' ||
        normalized === 'preferred'
        ? { normalized }
        : { error: MYSQL_CONNECTION_OPTION_TLS_ERROR, normalized: value };
    }
    default:
      return { error: MYSQL_CONNECTION_OPTION_UNSUPPORTED_ERROR, normalized: value };
  }
}

/**
 * Parse MySQL connection options without throwing. Keys are canonicalized like
 * the backend parser and extra lines are returned so editing old sources keeps
 * legacy options such as `tls`.
 */
export function parseMySqlConnectionOptions(
  raw: unknown,
): ParsedMySqlConnectionOptions {
  let sslModeRaw = '';
  let allowPublicKeyRetrievalRaw = '';
  let hasSslMode = false;
  let hasAllow = false;
  let hasTls = false;
  const entries: MySqlConnectionOptionEntry[] = [];
  const extraEntries: MySqlConnectionOptionEntry[] = [];

  for (const part of optionParts(raw)) {
    const separator = part.indexOf('=');
    if (separator < 0) continue;
    const rawKey = part.slice(0, separator).trim();
    const rawValue = part.slice(separator + 1).trim();
    if (!rawKey || !rawValue) continue;
    const key = canonicalOptionKey(rawKey);
    if (!MYSQL_CONNECTION_OPTION_CANONICAL_KEYS[rawKey.toLowerCase()]) continue;
    const normalized = normalizeOptionValue(key, rawValue);
    const value = normalized.error ? rawValue : normalized.normalized;
    const entry = { key, value };
    entries.push(entry);
    if (key === 'sslMode') {
      hasSslMode = true;
      sslModeRaw = value;
    } else if (key === 'allowPublicKeyRetrieval') {
      hasAllow = true;
      allowPublicKeyRetrievalRaw = value;
    } else {
      if (key === 'tls') hasTls = true;
      extraEntries.push(entry);
    }
  }

  return {
    allowPublicKeyRetrieval:
      allowPublicKeyRetrievalRaw.toLowerCase() === 'true',
    allowPublicKeyRetrievalRaw,
    entries,
    extraEntries,
    extraOptions: extraEntries
      .map((entry) => `${entry.key}=${entry.value}`)
      .join('\n'),
    hasAllowPublicKeyRetrieval: hasAllow,
    hasSslMode,
    hasTls,
    sslMode: SSL_MODE_SET.has(sslModeRaw.toUpperCase())
      ? (sslModeRaw.toUpperCase() as MySqlSslMode)
      : DEFAULT_MYSQL_SSL_MODE,
    sslModeRaw,
  };
}

/**
 * Validate MySQL connection options with the same keys, canonicalization and
 * value rules as the backend parser. Errors never echo the raw input or any
 * credential value.
 */
export function validateMysqlConnectionOptions(
  value: unknown,
  options: { rejectManagedKeys?: boolean } = {},
): string {
  let hasSslMode = false;
  let hasTls = false;
  for (const part of optionParts(value)) {
    const separator = part.indexOf('=');
    const rawKey = (separator >= 0 ? part.slice(0, separator) : part).trim();
    const lowerKey = rawKey.toLowerCase();
    if (CREDENTIAL_OPTION_KEYS.has(lowerKey)) {
      return MYSQL_CONNECTION_OPTION_CREDENTIAL_ERROR;
    }
    if (separator < 0 || !rawKey) {
      return MYSQL_CONNECTION_OPTION_FORMAT_ERROR;
    }
    if (!isSafeKey(rawKey)) {
      return MYSQL_CONNECTION_OPTION_FORMAT_ERROR;
    }
    const optionValue = part.slice(separator + 1).trim();
    const canonicalKey = MYSQL_CONNECTION_OPTION_CANONICAL_KEYS[lowerKey];
    if (!canonicalKey) {
      return MYSQL_CONNECTION_OPTION_UNSUPPORTED_ERROR;
    }
    if (options.rejectManagedKeys && MANAGED_OPTION_KEYS.has(canonicalKey)) {
      return MYSQL_CONNECTION_OPTION_MANAGED_KEY_ERROR;
    }
    if (!optionValue) return MYSQL_CONNECTION_OPTION_EMPTY_ERROR;
    if (FORBIDDEN_VALUE_CHARACTERS.test(optionValue)) {
      return MYSQL_CONNECTION_OPTION_VALUE_ERROR;
    }
    if (canonicalKey === 'sslMode') hasSslMode = true;
    if (canonicalKey === 'tls') hasTls = true;
    const normalized = normalizeOptionValue(canonicalKey, optionValue);
    if (normalized.error) return normalized.error;
    if (
      canonicalKey === 'allowPublicKeyRetrieval' &&
      normalized.normalized !== 'true' &&
      normalized.normalized !== 'false'
    ) {
      return MYSQL_CONNECTION_OPTION_PUBLIC_KEY_ERROR;
    }
    if (BOOLEAN_OPTIONS.has(canonicalKey)) continue;
    if (DURATION_OPTIONS.has(canonicalKey) || MILLISECOND_OPTIONS.has(canonicalKey)) {
      continue;
    }
  }
  if (hasSslMode && hasTls) return MYSQL_CONNECTION_OPTION_CONFLICT_ERROR;
  return '';
}

export function validateMysqlExtraConnectionOptions(value: unknown): string {
  return validateMysqlConnectionOptions(value, { rejectManagedKeys: true });
}

export interface ComposeMySqlConnectionOptionsInput {
  allowPublicKeyRetrieval?: boolean;
  extraOptions?: string;
  includeAllowPublicKeyRetrieval?: boolean;
  includeSslMode?: boolean;
  sslMode?: string;
}

function parseRawEntries(raw: unknown): Array<{ key: string; value: string }> {
  const entries: Array<{ key: string; value: string }> = [];
  for (const part of optionParts(raw)) {
    const separator = part.indexOf('=');
    if (separator < 0) continue;
    const rawKey = part.slice(0, separator).trim();
    const value = part.slice(separator + 1).trim();
    if (!rawKey) continue;
    entries.push({ key: canonicalOptionKey(rawKey), value });
  }
  return entries;
}

/**
 * Serialize the MySQL connection options form into the persisted
 * `connectionOptions` string. New sources explicitly persist both SSL fields;
 * legacy `tls` stays compatible and avoids an sslMode conflict.
 */
export function composeMysqlConnectionOptions(
  input: ComposeMySqlConnectionOptionsInput,
): string {
  const extra = String(input.extraOptions ?? '').trim();
  const extraEntries = parseRawEntries(extra);
  const hasLegacyTls = extraEntries.some((entry) => entry.key === 'tls');
  const lines: string[] = [];
  if (input.includeSslMode !== false && !hasLegacyTls) {
    const sslMode = SSL_MODE_SET.has(
      String(input.sslMode ?? '').toUpperCase(),
    )
      ? String(input.sslMode).toUpperCase()
      : DEFAULT_MYSQL_SSL_MODE;
    lines.push(`sslMode=${sslMode}`);
  }
  if (input.includeAllowPublicKeyRetrieval !== false) {
    lines.push(
      `allowPublicKeyRetrieval=${input.allowPublicKeyRetrieval === true ? 'true' : 'false'}`,
    );
  }
  if (extra) {
    // Preserve the user's extra lines and ordering after validating them.
    lines.push(
      ...extra
        .split(/\r?\n/)
        .map((line) => line.trim())
        .filter(Boolean),
    );
  }
  return lines.join('\n');
}

/**
 * CDC task options are empty when inheriting the data source. A non-empty task
 * value overlays the data source key by key, including explicit `false`.
 * Switching between legacy `tls` and `sslMode` replaces the inherited setting
 * instead of producing a conflicting configuration.
 */
export function mergeMysqlConnectionOptions(
  sourceRaw: unknown,
  taskRaw: unknown,
): string {
  const source = String(sourceRaw ?? '').trim();
  const task = String(taskRaw ?? '').trim();
  if (!task) return source;
  if (!source) return task;

  const sourceEntries = parseRawEntries(source);
  const taskEntries = parseRawEntries(task);
  const values = new Map<string, string>();
  for (const entry of sourceEntries) values.set(entry.key, entry.value);
  const taskKeys = new Set<string>();
  for (const entry of taskEntries) {
    values.set(entry.key, entry.value);
    taskKeys.add(entry.key);
  }
  if (values.has('tls')) {
    if (taskKeys.has('sslMode')) {
      values.delete('tls');
    } else if (sourceEntries.some((entry) => entry.key === 'sslMode')) {
      values.delete('sslMode');
    }
  }
  return [...values.entries()]
    .map(([key, value]) => `${key}=${value}`)
    .join('\n');
}

function legacyTlsSslMode(value: string): MySqlSslMode | undefined {
  const normalized = value.trim().toLowerCase();
  if (normalized === 'false') return 'DISABLED';
  if (normalized === 'preferred') return 'PREFERRED';
  if (normalized === 'skip-verify') return 'REQUIRED';
  if (normalized === 'true') return 'VERIFY_IDENTITY';
  return undefined;
}

export function mysqlConnectionOptionsToProperties(
  sourceRaw: unknown,
  taskRaw: unknown,
): {
  allowPublicKeyRetrieval: boolean;
  debeziumSslMode: string;
  jdbcSslMode: string;
} {
  const parsed = parseMySqlConnectionOptions(
    mergeMysqlConnectionOptions(sourceRaw, taskRaw),
  );
  const tlsEntry = parsed.entries.find((entry) => entry.key === 'tls');
  const sslMode = parsed.hasSslMode
    ? parsed.sslMode
    : (tlsEntry && legacyTlsSslMode(tlsEntry.value)) || DEFAULT_MYSQL_SSL_MODE;
  return {
    allowPublicKeyRetrieval: parsed.allowPublicKeyRetrieval,
    debeziumSslMode: sslMode.toLowerCase(),
    jdbcSslMode: sslMode,
  };
}

/**
 * Mirror the backend `jdbcOptionParams()` used by CDC JDBC properties.
 * charset/characterEncoding normalize to UTF-8, and Go durations convert to
 * integer milliseconds for connectTimeout/socketTimeout.
 */
export function mysqlConnectionOptionsToJdbcOptionParams(
  sourceRaw: unknown,
  taskRaw: unknown,
): Record<string, string> {
  const parsed = parseMySqlConnectionOptions(
    mergeMysqlConnectionOptions(sourceRaw, taskRaw),
  );
  const properties = mysqlConnectionOptionsToProperties(sourceRaw, taskRaw);
  const values = new Map(parsed.entries.map((entry) => [entry.key, entry.value]));
  const params: Record<string, string> = {
    sslMode: properties.jdbcSslMode,
    allowPublicKeyRetrieval: properties.allowPublicKeyRetrieval ? 'true' : 'false',
  };
  const connectTimeout = values.get('connectTimeout');
  if (connectTimeout !== undefined) {
    params.connectTimeout = connectTimeout;
  } else {
    const timeout = values.get('timeout');
    if (timeout !== undefined) {
      const millis = durationToMillis(timeout);
      if (millis !== undefined) params.connectTimeout = String(millis);
    }
  }
  const socketTimeout = values.get('socketTimeout');
  if (socketTimeout !== undefined) {
    params.socketTimeout = socketTimeout;
  } else {
    const readTimeout = values.get('readTimeout');
    if (readTimeout !== undefined) {
      const millis = durationToMillis(readTimeout);
      if (millis !== undefined) params.socketTimeout = String(millis);
    }
  }
  const serverTimezone = values.get('serverTimezone');
  if (serverTimezone !== undefined) params.serverTimezone = serverTimezone;
  const characterEncoding = values.get('characterEncoding');
  if (characterEncoding !== undefined) {
    params.characterEncoding = normalizeMysqlJdbcCharset(characterEncoding);
  } else {
    const charset = values.get('charset');
    if (charset !== undefined) {
      params.characterEncoding = normalizeMysqlJdbcCharset(charset);
    }
  }
  return params;
}

/**
 * Mirror the backend `cdcJDBCProperties()` ordered list used by pipeline.yaml.
 */
export function mysqlConnectionOptionsToCdcProperties(
  sourceRaw: unknown,
  taskRaw: unknown,
): Array<[string, string]> {
  const params = mysqlConnectionOptionsToJdbcOptionParams(sourceRaw, taskRaw);
  const result: Array<[string, string]> = [];
  for (const key of [
    'sslMode',
    'allowPublicKeyRetrieval',
    'connectTimeout',
    'socketTimeout',
    'serverTimezone',
    'characterEncoding',
  ]) {
    const value = params[key];
    if (value !== undefined) result.push([key, value]);
  }
  return result;
}

/**
 * Mirror the backend `jdbcParams()` including default timezone and tinyint
 * behavior so tests and previews can verify effective values.
 */
export function mysqlConnectionOptionsToJdbcParams(
  sourceRaw: unknown,
  taskRaw: unknown,
): Record<string, string> {
  const params = mysqlConnectionOptionsToJdbcOptionParams(sourceRaw, taskRaw);
  if (params.serverTimezone === undefined) {
    params.serverTimezone = 'Asia/Shanghai';
  }
  params.zeroDateTimeBehavior = 'convertToNull';
  params.tinyInt1isBit = 'false';
  return params;
}

export const YAML_JDBC_CONNECTION_KEYS = [
  'sslMode',
  'allowPublicKeyRetrieval',
  'connectTimeout',
  'socketTimeout',
  'serverTimezone',
  'characterEncoding',
] as const;

export function readMysqlYamlConnectionOptions(
  source: Record<string, unknown>,
): {
  allowPublicKeyRetrieval?: boolean;
  jdbcProperties: Record<string, string>;
  mysqlConnectionOptions: string;
  sslMode?: MySqlSslMode;
} {
  const jdbcProperties: Record<string, string> = {};
  for (const key of YAML_JDBC_CONNECTION_KEYS) {
    const raw = source[`jdbc.properties.${key}`];
    if (raw !== undefined && raw !== null && String(raw).trim() !== '') {
      jdbcProperties[key] = String(raw).trim();
    }
  }
  const jdbcSsl = jdbcProperties.sslMode?.toUpperCase() ?? '';
  const debeziumSsl = String(source['debezium.database.ssl.mode'] ?? '')
    .trim()
    .toUpperCase();
  const sslMode = SSL_MODE_SET.has(jdbcSsl)
    ? (jdbcSsl as MySqlSslMode)
    : SSL_MODE_SET.has(debeziumSsl)
      ? (debeziumSsl as MySqlSslMode)
      : undefined;
  if (sslMode && !jdbcProperties.sslMode) {
    jdbcProperties.sslMode = sslMode;
  }
  const rawPublicKey = jdbcProperties.allowPublicKeyRetrieval;
  const publicKeyText = (rawPublicKey ?? '').toLowerCase();
  const allowPublicKeyRetrieval =
    publicKeyText === 'true'
      ? true
      : publicKeyText === 'false'
        ? false
        : undefined;
  const lines: string[] = [];
  if (sslMode) lines.push(`sslMode=${sslMode}`);
  if (allowPublicKeyRetrieval !== undefined) {
    lines.push(
      `allowPublicKeyRetrieval=${allowPublicKeyRetrieval ? 'true' : 'false'}`,
    );
  }
  for (const key of [
    'connectTimeout',
    'socketTimeout',
    'serverTimezone',
    'characterEncoding',
  ] as const) {
    const value = jdbcProperties[key];
    if (value !== undefined) lines.push(`${key}=${value}`);
  }
  return {
    allowPublicKeyRetrieval,
    jdbcProperties,
    mysqlConnectionOptions: lines.join('\n'),
    sslMode,
  };
}

export function isMySqlSslMode(value: unknown): value is MySqlSslMode {
  return SSL_MODE_SET.has(String(value ?? ''));
}
