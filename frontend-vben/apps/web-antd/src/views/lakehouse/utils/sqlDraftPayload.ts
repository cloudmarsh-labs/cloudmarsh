import type {
  GenerateJobSqlDraftPayload,
  SyncMode,
} from '#/lakehouse-api';

export interface SqlDraftSelection {
  sourceId?: string;
  sourceTableId?: string;
  sourceCatalog?: string;
  sourceDatabase?: string;
  sourceTable?: string;
  targetSourceId?: string;
  targetCatalog?: string;
  targetDatabase?: string;
  targetTable?: string;
  syncMode: SyncMode;
  incremental?: {
    enabled?: boolean;
    conditions?: Array<{ field: string; logic?: 'AND' | 'OR' }>;
  };
  fields?: string[];
}

function text(value: unknown) {
  return String(value ?? '').trim();
}

function optional(value: unknown) {
  const next = text(value);
  return next || undefined;
}

/**
 * Build the request for `POST /jobs/sql-draft`. Only source/target identity,
 * the sync mode, incremental conditions and optional field names are sent.
 * Connection details and credentials never enter this payload.
 */
export function buildJobSqlDraftPayload(
  selection: SqlDraftSelection,
): GenerateJobSqlDraftPayload {
  const conditions = (selection.incremental?.conditions ?? [])
    .map((condition, index) => ({
      field: text(condition.field),
      logic:
        index === 0
          ? undefined
          : condition.logic === 'OR'
            ? ('OR' as const)
            : ('AND' as const),
    }))
    .filter((condition) => condition.field);
  const fields = [
    ...new Set((selection.fields ?? []).map((field) => text(field)).filter(Boolean)),
  ];
  const payload: GenerateJobSqlDraftPayload = {
    syncMode:
      selection.syncMode === 'incremental' ? 'incremental' : 'overwrite',
  };
  const endpoints = {
    sourceId: optional(selection.sourceId),
    sourceTableId: optional(selection.sourceTableId),
    sourceCatalog: optional(selection.sourceCatalog),
    sourceDatabase: optional(selection.sourceDatabase),
    sourceTable: optional(selection.sourceTable),
    targetSourceId: optional(selection.targetSourceId),
    targetCatalog: optional(selection.targetCatalog),
    targetDatabase: optional(selection.targetDatabase),
    targetTable: optional(selection.targetTable),
  };
  Object.assign(
    payload,
    Object.fromEntries(
      Object.entries(endpoints).filter(([, value]) => value !== undefined),
    ),
  );
  if (selection.incremental?.enabled && conditions.length) {
    payload.incremental = { enabled: true, conditions };
  }
  if (fields.length) {
    payload.fields = fields;
  }
  return payload;
}

/** The schema part of a PostgreSQL `schema.table` identifier. */
export function schemaFromQualifiedTable(tableName?: string) {
  const name = text(tableName);
  const dot = name.indexOf('.');
  return dot > 0 ? name.slice(0, dot) : '';
}

/**
 * PostgreSQL batch sync keeps `schema.table` for the source identity, but the
 * target table name must be the table part only: the target schema is chosen
 * by the target database, never copied from the source schema.
 */
export function targetTableForSourceSelection(
  sourceType: string | undefined,
  tableName?: string,
) {
  const name = text(tableName);
  const normalized = text(sourceType).toLowerCase();
  const postgres =
    normalized === 'postgres' ||
    normalized === 'postgresql' ||
    normalized === 'pgsql';
  if (!postgres) return name;
  const dot = name.indexOf('.');
  return dot >= 0 ? name.slice(dot + 1) : name;
}

/**
 * A draft may replace the editor body only without confirmation when the
 * editor was empty when generation started and the user has not typed since.
 */
export function needsSqlDraftConfirmation(
  currentSql: string | undefined,
  requestBaselineSql: string | undefined,
) {
  const current = String(currentSql ?? '');
  const baseline = String(requestBaselineSql ?? '');
  if (current.trim().length > 0) return true;
  // Whitespace-only text is still an empty editor. Only a baseline that had
  // real content and was cleared during the request needs confirmation.
  return current !== baseline && baseline.trim().length > 0;
}

export interface SqlDraftDiffLine {
  kind: 'added' | 'removed' | 'same';
  text: string;
}

/** Compact line diff used by the candidate confirmation dialog. */
export function describeSqlDraftChange(
  currentSql: string,
  candidateSql: string,
): SqlDraftDiffLine[] {
  const before = String(currentSql ?? '').split('\n');
  const after = String(candidateSql ?? '').split('\n');
  const rows: SqlDraftDiffLine[] = [];
  const max = Math.max(before.length, after.length);
  for (let index = 0; index < max; index += 1) {
    const oldLine = before[index];
    const newLine = after[index];
    if (oldLine === newLine) {
      if (oldLine !== undefined) rows.push({ kind: 'same', text: oldLine });
      continue;
    }
    if (oldLine !== undefined) rows.push({ kind: 'removed', text: oldLine });
    if (newLine !== undefined) rows.push({ kind: 'added', text: newLine });
  }
  return rows;
}
