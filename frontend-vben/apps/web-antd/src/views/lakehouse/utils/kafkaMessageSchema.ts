import type { KafkaField, KafkaJobConfig, KafkaSchemaResult } from '#/lakehouse-api';

export type KafkaMessageSchemaMode = 'fields' | 'schema';
export type KafkaSchemaOrigin = 'fields' | 'json';

export interface KafkaSubmissionOptions {
  /**
   * In schema mode, "fields" means the JSON draft was generated from the
   * field table. The backend reparses non-empty JSON and drops metadata such as
   * primary keys and comments, so converted schemas submit the lossless fields
   * payload instead. Native JSON input keeps the direct schema path.
   */
  schemaOrigin?: KafkaSchemaOrigin;
}

export type KafkaSubmissionResult =
  | { kafka: KafkaJobConfig; ok: true }
  | { message: string; ok: false; section: 'identity' | 'schema' };

export interface KafkaJsonSchemaParseOptions {
  allowEmptyProperties?: boolean;
}

export interface KafkaFieldsToJsonSchemaOptions {
  existingSchema?: string;
  /**
   * `fields` means the existing schema was generated from the field table, so
   * explicit field edits/removals win. `json` (default) is an unsynced draft:
   * its extra properties/required entries are preserved and type conflicts
   * are rejected instead of overwritten.
   */
  schemaOrigin?: KafkaSchemaOrigin;
}

export type KafkaJsonSchemaParseResult =
  | {
      fields: KafkaField[];
      ok: true;
      schema: Record<string, unknown>;
    }
  | { message: string; ok: false };

export type KafkaFieldsToJsonSchemaResult =
  | { jsonSchema: string; ok: true }
  | { message: string; ok: false };

const KAFKA_SQL_TYPE_PATTERN =
  /^(STRING|BOOLEAN|TINYINT|SMALLINT|INT|BIGINT|DOUBLE|DATE|TIMESTAMP(?:\([0-9]{1,3}\))?|DECIMAL\([0-9]{1,3}(?:\s*,\s*[0-9]{1,3})?\))$/;

const KAFKA_TYPE_ALIASES: Record<string, string> = {
  BOOL: 'BOOLEAN',
  CHAR: 'STRING',
  FLOAT: 'DOUBLE',
  INTEGER: 'INT',
  NUMBER: 'DOUBLE',
  REAL: 'DOUBLE',
  TEXT: 'STRING',
  VARCHAR: 'STRING',
};

const KAFKA_TYPE_EXTENSION_KEY = 'x-kafka-type';
const KAFKA_PRIMARY_KEY_EXTENSION_KEY = 'x-primary-key';

function isTimestampFormat(format: string) {
  return (
    format === 'date-time' || format === 'datetime' || format === 'timestamp'
  );
}

function isTemporalFormat(format: unknown) {
  if (typeof format !== 'string') return false;
  const normalized = format.trim().toLowerCase();
  return normalized === 'date' || isTimestampFormat(normalized);
}

export function kafkaMessageSchemaModeFor(
  config?: KafkaJobConfig | null,
): KafkaMessageSchemaMode {
  return String(config?.jsonSchema ?? '').trim() ? 'schema' : 'fields';
}

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function normalizedFieldKey(name: string) {
  return name.trim().toLowerCase();
}

function normalizedKafkaSqlType(value: string): string {
  const upper = String(value ?? '').trim().toUpperCase();
  if (!upper) return '';
  if (KAFKA_SQL_TYPE_PATTERN.test(upper)) return upper;
  return KAFKA_TYPE_ALIASES[upper] ?? '';
}

function hasOwn(object: object, key: string) {
  return Object.prototype.hasOwnProperty.call(object, key);
}

function kafkaJsonTypeInfo(
  dataType: string,
): { format?: string; type: 'boolean' | 'integer' | 'number' | 'string' } | null {
  const canonical = normalizedKafkaSqlType(dataType);
  if (!canonical) return null;
  if (canonical === 'STRING') return { type: 'string' };
  if (canonical === 'BOOLEAN') {
    return { type: 'boolean' };
  }
  if (
    canonical === 'TINYINT' ||
    canonical === 'SMALLINT' ||
    canonical === 'INT' ||
    canonical === 'BIGINT'
  ) {
    return { type: 'integer' };
  }
  if (canonical === 'DOUBLE' || canonical.startsWith('DECIMAL')) {
    return { type: 'number' };
  }
  if (canonical === 'DATE') {
    return { format: 'date', type: 'string' };
  }
  if (canonical.startsWith('TIMESTAMP')) {
    return { format: 'date-time', type: 'string' };
  }
  return null;
}

function unsupportedTypeMessage(name: string) {
  return `Kafka JSON Schema 字段 "${name}" 仅支持 string、integer、number、boolean 类型`;
}

function normalizeField(field: KafkaField): KafkaField {
  return {
    ...field,
    name: String(field.name ?? '').trim(),
    dataType: String(field.dataType ?? '').trim(),
    comment: String(field.comment ?? '').trim() || undefined,
  };
}

function normalizeSampledField(field: KafkaField): KafkaField {
  const next: KafkaField = {
    name: String(field?.name ?? '').trim(),
    dataType: String(field?.dataType ?? '').trim(),
    nullable: Boolean(field?.nullable),
  };
  if (field?.isPrimaryKey !== undefined) {
    next.isPrimaryKey = Boolean(field.isPrimaryKey);
  }
  const comment = String(field?.comment ?? '').trim();
  if (comment) next.comment = comment;
  return next;
}

/** Normalize the backend topic sample; an empty or invalid sample yields no fields. */
export function kafkaSchemaFieldsFromSample(
  response?: Partial<KafkaSchemaResult> | null,
): KafkaField[] {
  const fields = Array.isArray(response?.fields) ? response.fields : [];
  return fields
    .map((field) => normalizeSampledField(field))
    .filter((field) => Boolean(field.name && field.dataType));
}

function validateKafkaFields(
  fields: KafkaField[],
  options: { allowEmpty?: boolean } = {},
):
  | { fields: KafkaField[]; ok: true }
  | { message: string; ok: false } {
  const normalized = (Array.isArray(fields) ? fields : [])
    .map(normalizeField)
    .filter((field) => field.name || field.dataType);
  if (!normalized.length) {
    if (options.allowEmpty) return { fields: [], ok: true };
    return {
      message: '请至少添加一条 Kafka 消息字段',
      ok: false,
    };
  }
  if (normalized.some((field) => !field.name || !field.dataType)) {
    return {
      message: 'Kafka 消息字段需要填写名称和类型',
      ok: false,
    };
  }
  const seen = new Set<string>();
  for (const field of normalized) {
    const key = normalizedFieldKey(field.name);
    if (seen.has(key)) {
      return {
        message: `Kafka 消息字段 "${field.name}" 重复`,
        ok: false,
      };
    }
    seen.add(key);
    if (!normalizedKafkaSqlType(field.dataType)) {
      return {
        message: `Kafka 消息字段 "${field.name}" 类型 "${field.dataType}" 不支持，请使用 STRING、BOOLEAN、BIGINT、DOUBLE、DECIMAL、DATE 或 TIMESTAMP`,
        ok: false,
      };
    }
  }
  return { fields: normalized, ok: true };
}

/**
 * JSON.parse silently keeps only the last of duplicate object keys. Tokenize
 * complete strings/braces and reject duplicate keys per object layer; case
 * insensitive property duplicates are also checked by seenProperties below.
 */
function hasDuplicateJsonKeys(text: string) {
  const stack: Array<Set<string>> = [];
  let index = 0;
  while (index < text.length) {
    const char = text[index];
    if (char === '"') {
      const start = index;
      index += 1;
      while (index < text.length) {
        const current = text[index];
        if (current === '\\') {
          index += 2;
          continue;
        }
        index += 1;
        if (current === '"') break;
      }
      let next = index;
      while (next < text.length && /\s/.test(text[next] ?? '')) next += 1;
      if (text[next] === ':' && stack.length) {
        const key = JSON.parse(text.slice(start, index)) as string;
        const keys = stack[stack.length - 1]!;
        if (keys.has(key)) return true;
        keys.add(key);
      }
      continue;
    }
    if (char === '{') stack.push(new Set());
    else if (char === '}') stack.pop();
    index += 1;
  }
  return false;
}

function parseJsonSchemaProperty(
  rawName: string,
  rawProperty: unknown,
  requiredKeys: Set<string>,
):
  | { field: KafkaField; ok: true }
  | { message: string; ok: false } {
  const name = String(rawName ?? '').trim();
  if (!name) {
    return { message: 'Kafka JSON Schema 字段名称不能为空', ok: false };
  }
  if (!isPlainObject(rawProperty)) {
    return {
      message: `Kafka JSON Schema 字段 "${name}" 格式错误`,
      ok: false,
    };
  }

  const rawType =
    typeof rawProperty.type === 'string'
      ? rawProperty.type.trim().toLowerCase()
      : '';
  if (rawProperty.format !== undefined && typeof rawProperty.format !== 'string') {
    return {
      message: `Kafka JSON Schema 字段 "${name}" 的 format 必须是字符串`,
      ok: false,
    };
  }
  if (
    rawProperty.description !== undefined &&
    typeof rawProperty.description !== 'string'
  ) {
    return {
      message: `Kafka JSON Schema 字段 "${name}" 的 description 必须是字符串`,
      ok: false,
    };
  }
  const rawFormat =
    typeof rawProperty.format === 'string'
      ? rawProperty.format.trim().toLowerCase()
      : '';
  let dataType = '';
  if (hasOwn(rawProperty, KAFKA_TYPE_EXTENSION_KEY)) {
    const extensionType = rawProperty[KAFKA_TYPE_EXTENSION_KEY];
    if (typeof extensionType !== 'string' || !extensionType.trim()) {
      return {
        message: `Kafka JSON Schema 字段 "${name}" 的 x-kafka-type 必须是字符串`,
        ok: false,
      };
    }
    const typeInfo = kafkaJsonTypeInfo(extensionType);
    if (!typeInfo) {
      return { message: unsupportedTypeMessage(name), ok: false };
    }
    if (rawType !== typeInfo.type) {
      return {
        message: `Kafka JSON Schema 字段 "${name}" 的 type 与 x-kafka-type 不兼容`,
        ok: false,
      };
    }
    const formatMatches =
      typeInfo.format === 'date-time'
        ? isTimestampFormat(rawFormat)
        : rawFormat === typeInfo.format;
    if (typeInfo.format) {
      if (!formatMatches) {
        return {
          message: `Kafka JSON Schema 字段 "${name}" 的 format 与 x-kafka-type 不兼容`,
          ok: false,
        };
      }
    } else if (isTemporalFormat(rawFormat)) {
      return {
        message: `Kafka JSON Schema 字段 "${name}" 的 format 与 x-kafka-type 不兼容`,
        ok: false,
      };
    }
    // Keep the exact Kafka type (e.g. DECIMAL(10,2), TIMESTAMP(3), TINYINT)
    // instead of collapsing it through the coarse JSON primitive type.
    dataType = extensionType.trim();
  } else {
    if (rawType === 'string') {
      if (rawFormat === 'date') dataType = 'DATE';
      else if (isTimestampFormat(rawFormat)) dataType = 'TIMESTAMP(3)';
      else dataType = 'STRING';
    } else if (rawType === 'integer') {
      dataType = 'BIGINT';
    } else if (rawType === 'number') {
      dataType = 'DOUBLE';
    } else if (rawType === 'boolean') {
      dataType = 'BOOLEAN';
    } else {
      return { message: unsupportedTypeMessage(name), ok: false };
    }
  }

  let isPrimaryKey = false;
  if (hasOwn(rawProperty, KAFKA_PRIMARY_KEY_EXTENSION_KEY)) {
    const value = rawProperty[KAFKA_PRIMARY_KEY_EXTENSION_KEY];
    if (typeof value !== 'boolean') {
      return {
        message: `Kafka JSON Schema 字段 "${name}" 的 x-primary-key 必须是布尔值`,
        ok: false,
      };
    }
    isPrimaryKey = value;
  }
  const rawDescription =
    rawProperty.description ?? rawProperty['x-comment'];
  const comment =
    typeof rawDescription === 'string' ? rawDescription.trim() : '';
  const field: KafkaField = {
    name,
    dataType,
    nullable: !requiredKeys.has(normalizedFieldKey(name)),
    isPrimaryKey,
  };
  if (comment) field.comment = comment;
  return { field, ok: true };
}

export function kafkaJsonSchemaToFields(
  raw: string,
  options: KafkaJsonSchemaParseOptions = {},
): KafkaJsonSchemaParseResult {
  const text = String(raw ?? '');
  if (!text.trim()) {
    return { message: '请填写 Kafka JSON Schema', ok: false };
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(text);
  } catch {
    return { message: 'Kafka JSON Schema 不是合法 JSON', ok: false };
  }
  if (!isPlainObject(parsed)) {
    return {
      message: 'Kafka JSON Schema 顶层必须是 object，并包含 properties',
      ok: false,
    };
  }
  if (hasDuplicateJsonKeys(text)) {
    return {
      message: 'Kafka JSON Schema properties 存在重复字段',
      ok: false,
    };
  }
  const hasType =
    parsed.type !== undefined && parsed.type !== null && parsed.type !== '';
  const hasProperties = parsed.properties !== undefined;
  if (!hasType) {
    return {
      message: 'Kafka JSON Schema 顶层必须是 object，并包含 properties',
      ok: false,
    };
  } else if (
    typeof parsed.type !== 'string' ||
    parsed.type.trim().toLowerCase() !== 'object'
  ) {
    return {
      message: 'Kafka JSON Schema 顶层必须是 object，并包含 properties',
      ok: false,
    };
  }
  if (!hasProperties || !isPlainObject(parsed.properties)) {
    return {
      message: 'Kafka JSON Schema 顶层必须是 object，并包含 properties',
      ok: false,
    };
  }
  const properties = parsed.properties;
  if (!Object.keys(properties).length && !options.allowEmptyProperties) {
    return {
      message: 'Kafka JSON Schema 需要至少一个 properties 字段',
      ok: false,
    };
  }

  let requiredNames: string[] = [];
  if (parsed.required !== undefined) {
    if (
      !Array.isArray(parsed.required) ||
      parsed.required.some((name) => typeof name !== 'string')
    ) {
      return {
        message: 'Kafka JSON Schema required 必须是字符串数组',
        ok: false,
      };
    }
    requiredNames = parsed.required.map((name) => name.trim());
  }
  const propertyKeys = new Set(
    Object.keys(properties).map((name) => normalizedFieldKey(name)),
  );
  const requiredKeys = new Set<string>();
  for (const name of requiredNames) {
    if (!name) {
      return {
        message: 'Kafka JSON Schema required 字段名称不能为空',
        ok: false,
      };
    }
    const key = normalizedFieldKey(name);
    if (requiredKeys.has(key)) {
      return {
        message: `Kafka JSON Schema required 字段 "${name}" 重复`,
        ok: false,
      };
    }
    if (!propertyKeys.has(key)) {
      return {
        message: `Kafka JSON Schema required 字段 "${name}" 不存在于 properties`,
        ok: false,
      };
    }
    requiredKeys.add(key);
  }

  const fields: KafkaField[] = [];
  const seenProperties = new Set<string>();
  for (const [rawName, rawProperty] of Object.entries(properties)) {
    const key = normalizedFieldKey(rawName);
    if (seenProperties.has(key)) {
      return {
        message: `Kafka 消息字段 "${String(rawName).trim()}" 重复`,
        ok: false,
      };
    }
    seenProperties.add(key);
    const parsedProperty = parseJsonSchemaProperty(
      rawName,
      rawProperty,
      requiredKeys,
    );
    if (!parsedProperty.ok) return parsedProperty;
    fields.push(parsedProperty.field);
  }
  return { fields, ok: true, schema: parsed };
}

export function kafkaFieldsToJsonSchema(
  fields: KafkaField[],
  options: KafkaFieldsToJsonSchemaOptions = {},
): KafkaFieldsToJsonSchemaResult {
  const schemaOrigin = options.schemaOrigin ?? 'json';
  const validation = validateKafkaFields(fields, {
    allowEmpty: schemaOrigin === 'fields',
  });
  if (!validation.ok) return validation;

  let base: Record<string, unknown> = {};
  let existingProperties: Record<string, unknown> = {};
  const existingFields = new Map<string, KafkaField>();
  const existingSchema = String(options.existingSchema ?? '').trim();
  if (existingSchema) {
    const parsed = kafkaJsonSchemaToFields(existingSchema, {
      allowEmptyProperties: true,
    });
    if (!parsed.ok) return parsed;
    base = { ...parsed.schema };
    if (isPlainObject(base.properties)) existingProperties = base.properties;
    for (const existingField of parsed.fields) {
      existingFields.set(
        normalizedFieldKey(existingField.name),
        existingField,
      );
    }
  }

  const fieldByKey = new Map(
    validation.fields.map((field) => [normalizedFieldKey(field.name), field]),
  );
  const findExistingKey = (name: string) => {
    if (hasOwn(existingProperties, name)) return name;
    const target = normalizedFieldKey(name);
    return Object.keys(existingProperties).find(
      (key) => normalizedFieldKey(key) === target,
    );
  };
  const unsupportedField = (field: KafkaField): KafkaFieldsToJsonSchemaResult => ({
    message: `Kafka 消息字段 "${field.name}" 类型 "${field.dataType}" 不支持，请使用 STRING、BOOLEAN、BIGINT、DOUBLE、DECIMAL、DATE 或 TIMESTAMP`,
    ok: false,
  });
  const buildProperty = (
    field: KafkaField,
    existingProperty: unknown,
  ): Record<string, unknown> | null => {
    const typeInfo = kafkaJsonTypeInfo(field.dataType);
    if (!typeInfo) return null;
    const property: Record<string, unknown> = isPlainObject(existingProperty)
      ? { ...existingProperty }
      : {};
    const existingType =
      typeof property.type === 'string'
        ? property.type.trim().toLowerCase()
        : '';
    const existingFormat =
      typeof property.format === 'string'
        ? property.format.trim().toLowerCase()
        : '';
    property.type = typeInfo.type;
    if (typeInfo.format) {
      const compatibleFormat =
        typeInfo.format === 'date-time'
          ? isTimestampFormat(existingFormat)
          : existingFormat === typeInfo.format;
      if (!compatibleFormat) property.format = typeInfo.format;
    } else if (
      (existingType && existingType !== typeInfo.type) ||
      isTemporalFormat(existingFormat)
    ) {
      delete property.format;
    }
    property[KAFKA_TYPE_EXTENSION_KEY] = field.dataType;
    if (field.isPrimaryKey) property[KAFKA_PRIMARY_KEY_EXTENSION_KEY] = true;
    else delete property[KAFKA_PRIMARY_KEY_EXTENSION_KEY];
    if (field.comment) property.description = field.comment;
    return property;
  };

  const propertyEntries: [string, unknown][] = [];
  if (schemaOrigin === 'fields') {
    for (const field of validation.fields) {
      const existingKey = findExistingKey(field.name);
      const property = buildProperty(
        field,
        existingKey === undefined
          ? undefined
          : existingProperties[existingKey],
      );
      if (!property) return unsupportedField(field);
      propertyEntries.push([field.name, property]);
    }
  } else {
    for (const field of validation.fields) {
      if (findExistingKey(field.name) === undefined) continue;
      const existingField = existingFields.get(normalizedFieldKey(field.name));
      if (
        !existingField ||
        normalizedKafkaSqlType(existingField.dataType) !==
          normalizedKafkaSqlType(field.dataType)
      ) {
        return {
          message: `Kafka JSON Schema 字段 "${field.name}" 与已有同名字段类型不兼容`,
          ok: false,
        };
      }
    }
    const appended = new Set<string>();
    for (const [key, rawProperty] of Object.entries(existingProperties)) {
      const normalized = normalizedFieldKey(key);
      const field = fieldByKey.get(normalized);
      if (!field) {
        propertyEntries.push([key, rawProperty]);
        continue;
      }
      const property = buildProperty(field, rawProperty);
      if (!property) return unsupportedField(field);
      propertyEntries.push([field.name, property]);
      appended.add(normalized);
    }
    for (const field of validation.fields) {
      if (appended.has(normalizedFieldKey(field.name))) continue;
      const property = buildProperty(field, undefined);
      if (!property) return unsupportedField(field);
      propertyEntries.push([field.name, property]);
    }
  }

  const required: string[] = [];
  if (schemaOrigin === 'fields') {
    for (const field of validation.fields) {
      if (!field.nullable) required.push(field.name);
    }
  } else {
    const addedRequired = new Set<string>();
    const addRequired = (name: string) => {
      const normalized = normalizedFieldKey(name);
      if (addedRequired.has(normalized)) return;
      required.push(name);
      addedRequired.add(normalized);
    };
    const existingRequired = Array.isArray(base.required) ? base.required : [];
    for (const rawName of existingRequired) {
      const name = String(rawName ?? '').trim();
      if (!name) continue;
      const field = fieldByKey.get(normalizedFieldKey(name));
      if (field) {
        if (!field.nullable) addRequired(field.name);
      } else {
        addRequired(name);
      }
    }
    for (const field of validation.fields) {
      if (!field.nullable) addRequired(field.name);
    }
  }

  const nextSchema: Record<string, unknown> = {
    ...base,
    type: 'object',
    properties: Object.fromEntries(propertyEntries),
    required,
  };
  return {
    jsonSchema: JSON.stringify(nextSchema, null, 2),
    ok: true,
  };
}

function kafkaFieldsEquivalent(left: KafkaField[], right: KafkaField[]) {
  if (left.length !== right.length) return false;
  return left.every((field, index) => {
    const other = right[index];
    return (
      other !== undefined &&
      field.name === other.name &&
      field.dataType === other.dataType &&
      Boolean(field.nullable) === Boolean(other.nullable) &&
      Boolean(field.isPrimaryKey) === Boolean(other.isPrimaryKey) &&
      String(field.comment ?? '') === String(other.comment ?? '')
    );
  });
}

function hasLosslessExtensions(schema: Record<string, unknown>) {
  if (!isPlainObject(schema.properties)) return false;
  return Object.values(schema.properties).some(
    (property) =>
      isPlainObject(property) &&
      (hasOwn(property, KAFKA_TYPE_EXTENSION_KEY) ||
        hasOwn(property, KAFKA_PRIMARY_KEY_EXTENSION_KEY)),
  );
}

export function buildKafkaSubmission(
  config: KafkaJobConfig,
  mode: KafkaMessageSchemaMode,
  options: KafkaSubmissionOptions = {},
): KafkaSubmissionResult {
  const consumerGroup = String(config.consumerGroup ?? '').trim();

  const base = {
    consumerGroup,
    startupMode:
      config.startupMode === 'latest-offset' ||
      config.startupMode === 'group-offsets'
        ? config.startupMode
        : ('earliest-offset' as const),
  };

  if (mode === 'schema') {
    const jsonSchema = String(config.jsonSchema ?? '');
    if (!jsonSchema.trim()) {
      return {
        message: '请填写 Kafka JSON Schema',
        ok: false,
        section: 'schema',
      };
    }
    const converted = options.schemaOrigin === 'fields';
    const parsed = kafkaJsonSchemaToFields(jsonSchema);
    if (!parsed.ok) {
      return {
        message: parsed.message,
        ok: false,
        section: 'schema',
      };
    }
    if (converted || hasLosslessExtensions(parsed.schema)) {
      const originalFields = (Array.isArray(config.fields) ? config.fields : [])
        .map(normalizeField)
        .filter((field) => field.name || field.dataType);
      // The converted JSON stays editable. If it was changed, sync those edits
      // back into fields so the submitted fields payload is lossless.
      const fields = kafkaFieldsEquivalent(originalFields, parsed.fields)
        ? originalFields
        : parsed.fields;
      return {
        kafka: { ...base, fields, jsonSchema: '' },
        ok: true,
      };
    }
    // Native JSON Schema input keeps the direct schema submission path.
    return {
      kafka: { ...base, fields: [], jsonSchema },
      ok: true,
    };
  }

  const validation = validateKafkaFields(config.fields);
  if (!validation.ok) {
    return {
      message: validation.message,
      ok: false,
      section: 'schema',
    };
  }
  // Only the active mode is submitted; hidden JSON Schema drafts stay local.
  return {
    kafka: { ...base, fields: validation.fields, jsonSchema: '' },
    ok: true,
  };
}
