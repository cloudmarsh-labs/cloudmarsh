import YAML from 'yaml';

import type { ArtifactPreview } from '#/lakehouse-api';
import { patchFlinkDeploymentComponentMetrics } from './flinkComponentMetrics';

type FormResourceValues = {
  jobManagerCpu?: string;
  jobManagerMemory?: string;
  taskManagerCpu?: string;
  taskManagerMemory?: string;
  taskManagerReplicas?: number;
  parallelism?: number;
  componentMetricsEnabled?: boolean;
};

type SqlArtifactForm = {
  sourceCatalog?: string;
  sourceDatabase?: string;
  sourceTable?: string;
  targetCatalog?: string;
  targetDatabase?: string;
  targetTable?: string;
  sqlMode?: 'custom' | 'template';
  syncMode?: 'cdc' | 'incremental' | 'overwrite';
  incremental?: {
    enabled?: boolean;
    conditions?: Array<{ field?: string; logic?: 'AND' | 'OR' }>;
  };
  resources?: FormResourceValues;
  componentMetricsEnabled?: boolean;
  schedule?: { enabled?: boolean; cron?: string };
};

type AccelerationArtifactForm = {
  sourceCatalog?: string;
  sourceDatabase?: string;
  sourceTable?: string;
  resources?: FormResourceValues;
};

export function patchSqlArtifactFromForm(
  artifact: ArtifactPreview,
  form: SqlArtifactForm,
): Partial<ArtifactPreview> {
  const next: Partial<ArtifactPreview> = {};
  if (form.sqlMode !== 'custom') {
    next.sql = buildTemplateSql(form, artifact.sql);
  }
  next.flinkDeploymentYaml = patchFlinkDeploymentYaml(
    artifact.flinkDeploymentYaml,
    form.resources
      ? { ...form.resources, componentMetricsEnabled: form.componentMetricsEnabled }
      : undefined,
  );
  next.cronJobYaml = patchCronJobYaml(artifact.cronJobYaml, form.schedule);
  return next;
}

export function patchAccelerationArtifactFromForm(
  artifact: ArtifactPreview,
  form: AccelerationArtifactForm,
): Partial<ArtifactPreview> {
  return {
    sql: buildTemplateSql(
      {
        ...form,
        targetCatalog: '',
        targetDatabase: form.sourceDatabase,
        targetTable: form.sourceTable,
        sqlMode: 'template',
      },
      artifact.sql,
    ),
    flinkDeploymentYaml: patchFlinkDeploymentYaml(
      artifact.flinkDeploymentYaml,
      form.resources,
    ),
  };
}

export function readArtifactResources(artifact: ArtifactPreview) {
  const document = parseYaml(artifact.flinkDeploymentYaml);
  if (!document) return {};
  const jobManagerCpu =
    readString(document, ['spec', 'jobManager', 'resource', 'cpu']) ??
    readString(document, ['spec', 'flinkConfiguration', 'kubernetes.jobmanager.cpu.amount']);
  const taskManagerCpu =
    readString(document, ['spec', 'taskManager', 'resource', 'cpu']) ??
    readString(document, ['spec', 'flinkConfiguration', 'kubernetes.taskmanager.cpu.amount']);
  return {
    jobManagerCpu,
    jobManagerMemory: readString(document, ['spec', 'jobManager', 'resource', 'memory']),
    taskManagerCpu,
    taskManagerMemory: readString(document, ['spec', 'taskManager', 'resource', 'memory']),
    taskManagerReplicas: readNumber(document, ['spec', 'taskManager', 'replicas']),
    parallelism: readNumber(document, ['spec', 'job', 'parallelism']),
  };
}

export function readArtifactComponentMetrics(artifact: ArtifactPreview) {
  return /metrics\.reporter\.prom\.factory\.class\s*:/i.test(
    artifact.flinkDeploymentYaml ?? '',
  );
}

export function readArtifactSchedule(artifact: ArtifactPreview) {
  const document = parseYaml(artifact.cronJobYaml);
  if (!document) return {};
  const cron = readString(document, ['spec', 'schedule']);
  const suspend = document.getIn(['spec', 'suspend']);
  const isSuspended = suspend === true || String(suspend ?? '').toLowerCase() === 'true';
  return {
    enabled: suspend === undefined ? Boolean(cron) : !isSuspended,
    cron: cron ?? '',
  };
}

export function parseSqlArtifactEndpoints(sql: string) {
  const target = sql.match(/\bINSERT\s+INTO\s+([\w.`"-]+)/i)?.[1];
  const source = sql.match(/\bFROM\s+([\w.`"-]+)/i)?.[1];
  return {
    source: splitPath(source),
    target: splitPath(target),
  };
}

/**
 * Read the managed window predicates that the legacy template renderer puts
 * in generated SQL. Custom SQL is intentionally left to the SQL editor and
 * is not interpreted here.
 */
export function parseSqlArtifactIncrementalConditions(sql: string) {
  const conditions: Array<{ field: string; logic?: 'AND' | 'OR' }> = [];
  const predicate = /(?:\b(AND|OR)\s+)?\(?\s*([`"A-Za-z_][`"A-Za-z0-9_.]*)\s*>=\s*TIMESTAMP\s+'\$\{WINDOW_START\}'\s+AND\s+\2\s*<\s*TIMESTAMP\s+'\$\{WINDOW_END\}'\s*\)?/gi;
  let match: RegExpExecArray | null;
  while ((match = predicate.exec(String(sql ?? '')))) {
    const field = match[2]!
      .replace(/^([`"])(.*)\1$/, '$2')
      .split('.')
      .pop()
      ?.trim();
    if (!field || conditions.some((condition) => condition.field === field)) continue;
    conditions.push({
      field,
      logic: conditions.length === 0 ? undefined : match[1]?.toUpperCase() === 'OR' ? 'OR' : 'AND',
    });
  }
  return conditions;
}

function splitPath(value?: string) {
  if (!value) return undefined;
  const parts = value
    .replace(/[;,].*$/s, '')
    .split('.')
    .map((part) => part.trim().replace(/^([`"])(.*)\1$/, '$2'))
    .filter(Boolean);
  return parts.length >= 2 ? parts : undefined;
}

function buildTemplateSql(form: SqlArtifactForm, currentSql: string) {
  const sourcePath = pathOf(form.sourceCatalog, form.sourceDatabase, form.sourceTable, 'source.table');
  const targetPath = pathOf(form.targetCatalog, form.targetDatabase, form.targetTable, 'lakehouse.default.target');
  const whereClause = renderIncrementalWhereClause(form);
  const statement = `INSERT INTO ${targetPath}\nSELECT *\nFROM ${sourcePath}${whereClause ? `\n${whereClause}` : ''};`;
  const current = String(currentSql ?? '').trim();
  if (!current) return statement;
  if (/^\s*INSERT\s+INTO\s+[^\n;]+/i.test(current) && /\bFROM\s+[^\n;]+/i.test(current)) {
    let patched = current
      .replace(/(^\s*INSERT\s+INTO\s+)[^\n;]+/i, `$1${targetPath}`)
      .replace(/(\bFROM\s+)[^\n;]+/i, `$1${sourcePath}`);
    patched = replaceManagedIncrementalWhere(patched, whereClause);
    if (whereClause && !patched.includes(whereClause)) {
      patched = insertIncrementalWhere(patched, sourcePath, whereClause);
    }
    return patched;
  }
  return statement;
}

function renderIncrementalWhereClause(form: SqlArtifactForm) {
  if (form.syncMode !== 'incremental' || !form.incremental?.enabled) return '';
  const conditions = (form.incremental.conditions ?? [])
    .map((condition, index) => ({
      field: String(condition.field ?? '').trim(),
      logic: index === 0 ? undefined : condition.logic === 'OR' ? 'OR' as const : 'AND' as const,
    }))
    .filter((condition) => condition.field);
  if (!conditions.length) return '';
  const predicates = conditions.map((condition, index) => {
    const field = quoteSqlIdentifier(condition.field);
    const prefix = index === 0 ? '' : `${condition.logic} `;
    return `  ${prefix}(${field} >= TIMESTAMP '${'${WINDOW_START}'}' AND ${field} < TIMESTAMP '${'${WINDOW_END}'}')`;
  });
  return `WHERE (\n${predicates.join('\n')}\n)`;
}

function replaceManagedIncrementalWhere(sql: string, whereClause: string) {
  const managedWhere = /\s+WHERE\s+\([\s\S]*?\$\{WINDOW_START\}[\s\S]*?\n\)/i;
  if (!managedWhere.test(sql)) return sql;
  return whereClause ? sql.replace(managedWhere, `\n${whereClause}`) : sql.replace(managedWhere, '');
}

function insertIncrementalWhere(sql: string, sourcePath: string, whereClause: string) {
  const fromPattern = new RegExp(`(\\bFROM\\s+${escapeRegExp(sourcePath)})(?=\\s*(?:;|$))`, 'i');
  if (fromPattern.test(sql)) return sql.replace(fromPattern, `$1\n${whereClause}`);
  const fromPathPattern = /(\bFROM\s+[`"A-Za-z0-9_.-]+)/i;
  return sql.replace(fromPathPattern, `$1\n${whereClause}`);
}

function quoteSqlIdentifier(value: string) {
  if (/^[`"].*[`"]$/.test(value)) return value;
  return `\`${value.replace(/`/g, '')}\``;
}

function escapeRegExp(value: string) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

function pathOf(catalog: string | undefined, database: string | undefined, table: string | undefined, fallback: string) {
  const path = [catalog, database, table]
    .map((value) => String(value ?? '').trim())
    .filter(Boolean)
    .join('.');
  return path || fallback;
}

export function patchFlinkDeploymentYaml(yaml: string, resources?: FormResourceValues) {
  const document = parseYaml(yaml);
  if (!document || !resources) return yaml;
  const parallelism = positiveInteger(resources.parallelism, 1);
  const taskManagerReplicas = positiveInteger(resources.taskManagerReplicas, 1);
  // The form parallelism is an explicit job-level value. Batch templates use
  // -1 in these two configuration keys to let AdaptiveBatch choose operator
  // parallelism; replacing it with the job value disables that production
  // tuning. Streaming deployments continue to mirror the form value.
  const runtimeMode = String(
    document.getIn(['spec', 'flinkConfiguration', 'execution.runtime-mode']) ?? '',
  ).trim().replace(/^["']|["']$/g, '').toLowerCase();
  setScalar(document, ['spec', 'job', 'parallelism'], parallelism);
  if (runtimeMode !== 'batch') {
    setScalar(document, ['spec', 'flinkConfiguration', 'parallelism.default'], String(parallelism));
    setScalar(document, ['spec', 'flinkConfiguration', 'table.exec.resource.default-parallelism'], String(parallelism));
  }
  setScalar(document, ['spec', 'taskManager', 'replicas'], taskManagerReplicas);
  setOptionalCpuScalar(document, ['spec', 'jobManager', 'resource', 'cpu'], resources.jobManagerCpu);
  setOptionalScalar(document, ['spec', 'jobManager', 'resource', 'memory'], resources.jobManagerMemory);
  setOptionalCpuScalar(document, ['spec', 'taskManager', 'resource', 'cpu'], resources.taskManagerCpu);
  setOptionalScalar(document, ['spec', 'taskManager', 'resource', 'memory'], resources.taskManagerMemory);
  setOptionalConfigCpu(
    document,
    'kubernetes.jobmanager.cpu.amount',
    resources.jobManagerCpu,
  );
  setOptionalConfigCpu(
    document,
    'kubernetes.taskmanager.cpu.amount',
    resources.taskManagerCpu,
  );
  const rendered = document.toString();
  return resources.componentMetricsEnabled === undefined
    ? rendered
    : patchFlinkDeploymentComponentMetrics(rendered, Boolean(resources.componentMetricsEnabled));
}

function patchCronJobYaml(yaml: string, schedule?: { enabled?: boolean; cron?: string }) {
  const document = parseYaml(yaml);
  if (!document || !schedule) return yaml;
  setScalar(document, ['spec', 'schedule'], schedule.enabled && schedule.cron?.trim() ? schedule.cron.trim() : '0 0 * * *');
  setScalar(document, ['spec', 'suspend'], !Boolean(schedule.enabled));
  return document.toString();
}

function parseYaml(value: string) {
  if (!String(value ?? '').trim()) return null;
  const document = YAML.parseDocument(value);
  return document.errors.length ? null : document;
}

function setScalar(document: YAML.Document, path: Array<string | number>, value: string | number | boolean) {
  document.setIn(path, value);
}

function setOptionalScalar(document: YAML.Document, path: Array<string | number>, value?: string) {
  if (String(value ?? '').trim()) setScalar(document, path, String(value).trim());
}

function setOptionalCpuScalar(document: YAML.Document, path: Array<string | number>, value?: string) {
  const normalized = normalizeCpuQuantity(value);
  if (normalized === undefined) return;
  setScalar(document, path, normalized);
}

function setOptionalConfigCpu(document: YAML.Document, key: string, value?: string) {
  const normalized = normalizeCpuQuantity(value);
  if (normalized === undefined) return;
  const path = ['spec', 'flinkConfiguration', key];
  if (document.getIn(path) !== undefined) {
    setScalar(document, path, String(normalized));
  }
}

function normalizeCpuQuantity(value?: string) {
  const raw = String(value ?? '').trim().replace(/^"|"$/g, '');
  if (!raw) return undefined;
  const parsed = raw.toLowerCase().endsWith('m')
    ? Number.parseFloat(raw.slice(0, -1)) / 1000
    : Number.parseFloat(raw);
  return Number.isFinite(parsed) && parsed > 0 ? parsed : undefined;
}

function readString(document: YAML.Document, path: Array<string | number>) {
  const value = document.getIn(path);
  return value === undefined || value === null ? undefined : String(value);
}

function readNumber(document: YAML.Document, path: Array<string | number>) {
  const value = Number(document.getIn(path));
  return Number.isFinite(value) ? value : undefined;
}

function positiveInteger(value: unknown, fallback: number) {
  const number = Number(value);
  return Number.isFinite(number) && number > 0 ? Math.floor(number) : fallback;
}
