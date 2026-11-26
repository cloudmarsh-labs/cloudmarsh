import type { ArtifactPreview } from '#/lakehouse-api';

import YAML from 'yaml';

import { patchFlinkDeploymentYaml } from './utils/jobArtifactPreview';

export const DORIS_DAILY_INCREMENTAL_CRON = '0 0 0,12 * * *';
export const DORIS_OVER_NIGHT_CRON = '0 0 0 * * *';

export interface DorisFormPayload {
  name: string;
  sourceCatalog: string;
  sourceDatabase: string;
  sourceTable: string;
  targetSourceId: string;
  targetDatabase: string;
  targetTable: string;
  syncMode: 'full' | 'incremental';
  incrementalField: string;
  lookbackHours?: number;
  columnsSql: string;
  scheduleHours?: number;
  completionMarginMinutes?: number;
  taskManagerReplicas?: number;
  parallelism?: number;
}

export type DorisFormPatch = Pick<
  DorisFormPayload,
  'sourceCatalog' | 'sourceDatabase' | 'sourceTable' | 'targetDatabase' | 'targetTable' | 'syncMode' | 'incrementalField' | 'columnsSql' | 'lookbackHours' | 'scheduleHours' | 'completionMarginMinutes' | 'taskManagerReplicas' | 'parallelism'
>;

export function patchDorisArtifactFromForm(
  artifact: ArtifactPreview,
  form: DorisFormPatch,
): Partial<ArtifactPreview> {
  const parallelism = Math.max(1, Number(form.parallelism) || 1);
  return {
    flinkDeploymentYaml: patchFlinkDeploymentYaml(artifact.flinkDeploymentYaml, {
      parallelism,
      taskManagerReplicas: Math.max(1, Number(form.taskManagerReplicas) || 1),
    }),
    cronJobYaml: patchDorisCronJob(artifact.cronJobYaml, form),
  };
}

export function dorisColumnNames(columnsSql: string) {
  return String(columnsSql ?? '')
    .split('\n')
    .map((line) => line.trim().replace(/,$/, '').trim())
    .filter(Boolean)
    .map((line) => line.split(/\s+/, 1)[0]!.replaceAll('`', ''))
    .filter(Boolean);
}

function patchDorisCronJob(yaml: string, form: DorisFormPatch) {
  if (form.syncMode !== 'incremental') return yaml;
  const document = parseYAML(yaml);
  if (!document) return yaml;
  document.setIn(['spec', 'schedule'], dorisScheduleCron(Number(form.scheduleHours) || 12));
  document.setIn(['spec', 'suspend'], false);
  return document.toString();
}

function parseYAML(yaml: string) {
  if (!String(yaml ?? '').trim()) return null;
  const document = YAML.parseDocument(yaml);
  return document.errors.length ? null : document;
}

function quoteColumn(value: string) {
  return `\`${String(value).replaceAll('`', '``')}\``;
}

export function buildDorisIncrementalPredicate(field: string, lookbackHours = 24) {
  const column = quoteColumn(field);
  const hours = Math.max(1, Math.trunc(Number(lookbackHours) || 0));
  return `-- 回看 ${hours} 小时；运行时按已完成的整点窗口替换占位符\nWHERE ${column} >= TIMESTAMP '${'${WINDOW_START}'}'\n  AND ${column} < TIMESTAMP '${'${WINDOW_END}'}';`;
}

export function dorisScheduleCron(hours: number) {
  return hours === 24 ? DORIS_OVER_NIGHT_CRON : DORIS_DAILY_INCREMENTAL_CRON;
}
