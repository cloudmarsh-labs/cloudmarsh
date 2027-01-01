/**
 * SQL 加工 draft state.
 *
 * The saved version, the current editor draft and an optional regenerated
 * candidate are separate values. Metadata refreshes, tab switches, resource or
 * schedule edits and late preview responses must never write into
 * `draftSql`; only explicit user actions do.
 */
export interface SqlDraft {
  savedSql: string;
  savedUpdatedAt?: string;
  draftSql: string;
  candidateSql?: string;
}

export function createSqlDraft(savedSql = '', savedUpdatedAt?: string): SqlDraft {
  return {
    savedSql,
    savedUpdatedAt,
    draftSql: savedSql,
  };
}

export function editSqlDraft(draft: SqlDraft, nextSql: string): SqlDraft {
  return { ...draft, draftSql: nextSql };
}

export function isSqlDraftDirty(draft: SqlDraft) {
  return draft.draftSql !== draft.savedSql;
}

export function hasSqlDraftContent(draft: SqlDraft) {
  return draft.draftSql.trim().length > 0;
}

export function setSqlCandidate(draft: SqlDraft, candidateSql: string): SqlDraft {
  return { ...draft, candidateSql };
}

export function applySqlCandidate(draft: SqlDraft): SqlDraft {
  if (draft.candidateSql === undefined) return draft;
  return {
    ...draft,
    candidateSql: undefined,
    draftSql: draft.candidateSql,
  };
}

export function cancelSqlCandidate(draft: SqlDraft): SqlDraft {
  if (draft.candidateSql === undefined) return draft;
  return { ...draft, candidateSql: undefined };
}

export function markSqlDraftSaved(
  draft: SqlDraft,
  savedSql: string,
  savedUpdatedAt?: string,
): SqlDraft {
  return {
    savedSql,
    savedUpdatedAt: savedUpdatedAt ?? draft.savedUpdatedAt,
    draftSql: savedSql,
    candidateSql: undefined,
  };
}

/**
 * A failed save keeps the draft untouched; only the baseline timestamp may be
 * refreshed when the backend reports a newer version.
 */
export function keepDraftAfterFailedSave(
  draft: SqlDraft,
  savedUpdatedAt?: string,
): SqlDraft {
  return {
    ...draft,
    savedUpdatedAt: savedUpdatedAt ?? draft.savedUpdatedAt,
  };
}

export function restoreSavedSql(draft: SqlDraft): SqlDraft {
  return {
    ...draft,
    draftSql: draft.savedSql,
    candidateSql: undefined,
  };
}

export interface SqlPublishDecision {
  /** SQL that the publish request must send (the confirmed saved version). */
  sql: string;
  /** True when the editor contains unsaved changes that publish ignores. */
  usedSavedVersion: boolean;
  dirty: boolean;
}

/**
 * Publishing always targets the saved version. Callers must show a diff and
 * require confirmation when `usedSavedVersion` is true.
 */
export function decidePublishSql(draft: SqlDraft): SqlPublishDecision {
  const dirty = isSqlDraftDirty(draft);
  return {
    sql: draft.savedSql,
    usedSavedVersion: dirty,
    dirty,
  };
}

export type SqlDiffKind = 'added' | 'removed' | 'same';

export interface SqlDiffLine {
  kind: SqlDiffKind;
  text: string;
  oldLine?: number;
  newLine?: number;
}

const MAX_DIFF_CELLS = 250_000;

/**
 * Minimal line diff for the “publish saved version vs current draft” dialog.
 * Long inputs fall back to a coarse removed/added block to stay responsive.
 */
export function diffSqlLines(before: string, after: string): SqlDiffLine[] {
  const oldLines = String(before ?? '').split('\n');
  const newLines = String(after ?? '').split('\n');
  if (oldLines.length * newLines.length > MAX_DIFF_CELLS) {
    return [
      ...oldLines.map((text, index) => ({
        kind: 'removed' as const,
        oldLine: index + 1,
        text,
      })),
      ...newLines.map((text, index) => ({
        kind: 'added' as const,
        newLine: index + 1,
        text,
      })),
    ];
  }
  const table: number[][] = Array.from({ length: oldLines.length + 1 }, () =>
    Array.from({ length: newLines.length + 1 }, () => 0),
  );
  for (let i = oldLines.length - 1; i >= 0; i -= 1) {
    for (let j = newLines.length - 1; j >= 0; j -= 1) {
      table[i]![j] =
        oldLines[i] === newLines[j]
          ? table[i + 1]![j + 1]! + 1
          : Math.max(table[i + 1]![j]!, table[i]![j + 1]!);
    }
  }
  const result: SqlDiffLine[] = [];
  let i = 0;
  let j = 0;
  while (i < oldLines.length && j < newLines.length) {
    if (oldLines[i] === newLines[j]) {
      result.push({
        kind: 'same',
        oldLine: i + 1,
        newLine: j + 1,
        text: oldLines[i]!,
      });
      i += 1;
      j += 1;
    } else if (table[i + 1]![j]! >= table[i]![j + 1]!) {
      result.push({ kind: 'removed', oldLine: i + 1, text: oldLines[i]! });
      i += 1;
    } else {
      result.push({ kind: 'added', newLine: j + 1, text: newLines[j]! });
      j += 1;
    }
  }
  while (i < oldLines.length) {
    result.push({ kind: 'removed', oldLine: i + 1, text: oldLines[i]! });
    i += 1;
  }
  while (j < newLines.length) {
    result.push({ kind: 'added', newLine: j + 1, text: newLines[j]! });
    j += 1;
  }
  return result;
}

export function summarizeSqlDiff(before: string, after: string) {
  let added = 0;
  let removed = 0;
  for (const line of diffSqlLines(before, after)) {
    if (line.kind === 'added') added += 1;
    if (line.kind === 'removed') removed += 1;
  }
  return { added, removed };
}
