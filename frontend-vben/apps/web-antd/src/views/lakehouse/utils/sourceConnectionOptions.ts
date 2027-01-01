export const POSTGRES_CONNECTION_OPTIONS_PLACEHOLDER =
  'sslmode=disable\nconnect_timeout=10';

export const POSTGRES_CDC_CONNECTION_OPTION_ERROR =
  '这是平台部署配置，不能作为数据库连接参数';

export const POSTGRES_CONNECTION_OPTION_FORMAT_ERROR =
  '连接参数格式错误，请使用 key=value';

export const POSTGRES_CONNECTION_OPTION_UNSUPPORTED_ERROR =
  '连接参数包含暂不支持的字段';

export const POSTGRES_CONNECTION_OPTION_TIMEOUT_ERROR =
  '超时类连接参数必须填写整数秒数';

export const POSTGRES_CONNECTION_OPTION_EMPTY_ERROR =
  '连接参数的值不能为空';

export const POSTGRES_SLOT_PUBLICATION_CONNECTION_OPTION_ERROR =
  '复制槽和 Publication 请在 CDC 任务表单中配置，不要写入数据库连接参数';

const POSTGRES_CDC_PREFIX = /^POSTGRES_CDC/i;
const SLOT_PUBLICATION_KEY = /^(slot|slot_?name|publication|publication_?name)$/i;
const INTEGER_VALUE = /^[+-]?\d+$/;

// Keep this list in sync with the backend PostgreSQL connection options parser.
const SUPPORTED_POSTGRES_CONNECTION_OPTIONS = new Set([
  'sslmode',
  'connect_timeout',
  'application_name',
  'statement_timeout',
  'lock_timeout',
  'idle_in_transaction_session_timeout',
  'options',
  'timezone',
]);

/**
 * Validate PostgreSQL connection parameters with the same accepted syntax as
 * the backend parser: optional leading `?`, and `&`, `;`, CR/LF separators.
 * Platform deployment variables such as POSTGRES_CDC_* must never be mixed
 * into a database source configuration, and errors never echo the raw input.
 */
export function validatePostgresConnectionOptions(value: unknown): string {
  const raw = String(value ?? '').trim();
  if (!raw) return '';
  const normalized = raw.startsWith('?') ? raw.slice(1) : raw;
  const parts = normalized.split(/[&;\r\n]+/);
  for (const rawPart of parts) {
    const part = rawPart.trim();
    if (!part) continue;
    const separator = part.indexOf('=');
    const rawKey = separator >= 0 ? part.slice(0, separator).trim() : part.trim();
    if (POSTGRES_CDC_PREFIX.test(rawKey) || POSTGRES_CDC_PREFIX.test(part)) {
      return POSTGRES_CDC_CONNECTION_OPTION_ERROR;
    }
    if (SLOT_PUBLICATION_KEY.test(rawKey)) {
      return POSTGRES_SLOT_PUBLICATION_CONNECTION_OPTION_ERROR;
    }
    if (separator < 0) {
      return POSTGRES_CONNECTION_OPTION_FORMAT_ERROR;
    }
    const key = rawKey.toLowerCase();
    const optionValue = part.slice(separator + 1).trim();
    if (!key) continue;
    if (!SUPPORTED_POSTGRES_CONNECTION_OPTIONS.has(key)) {
      return POSTGRES_CONNECTION_OPTION_UNSUPPORTED_ERROR;
    }
    if (!optionValue) {
      return POSTGRES_CONNECTION_OPTION_EMPTY_ERROR;
    }
    if (key.endsWith('_timeout') && !INTEGER_VALUE.test(optionValue)) {
      return POSTGRES_CONNECTION_OPTION_TIMEOUT_ERROR;
    }
  }
  return '';
}
