import type {
  CdcJobConfig,
  PostgresCdcCapability,
} from '#/lakehouse-api';

import { isPostgresSourceType } from './jobCreation';

/**
 * The capability endpoint drives the entry. Only an explicit `enabled: true`
 * enables PostgreSQL CDC; a missing field or a failed request keeps it off.
 *
 * The backend `reason` is intentionally discarded: older deployments can put
 * deployment details (environment variables, images, JAR names or raw errors)
 * in it, and those must never be rendered in the console.
 */
export function normalizePostgresCdcCapability(
  value: unknown,
): PostgresCdcCapability {
  const record = (value ?? {}) as Record<string, unknown>;
  const data = (
    record.data && typeof record.data === 'object' ? record.data : record
  ) as Record<string, unknown>;
  return {
    enabled: data.enabled === true,
    reason: '',
  };
}

export function postgresCdcCapabilityFromError(cause: unknown): PostgresCdcCapability {
  void cause;
  return {
    enabled: false,
    reason: '',
  };
}

export type PostgresCdcEntryState = 'disabled' | 'enabled' | 'not-postgres';

export function postgresCdcEntryState(
  sourceType: string | undefined,
  capability: PostgresCdcCapability,
): PostgresCdcEntryState {
  if (!isPostgresSourceType(sourceType)) return 'not-postgres';
  return capability.enabled ? 'enabled' : 'disabled';
}

export function postgresCdcFields(input: {
  sourceDatabase: string;
  sourceTable: string;
  sourceTableId: string;
  publicationName: string;
  slotName: string;
}) {
  return {
    sourceDatabase: input.sourceDatabase,
    sourceTable: input.sourceTable,
    sourceTableId: input.sourceTableId,
    cdc: {
      enabled: true,
      startupMode: 'initial',
      upgradeMode: 'last-state',
      publicationName: input.publicationName.trim(),
      ...(input.slotName.trim() ? { slotName: input.slotName.trim() } : {}),
    } satisfies CdcJobConfig,
  };
}
