import type { QueryQueueEntry, QueryResourceSummary } from './queryQueue';
import { isLakehouseMockEnabled } from '#/mock-api';

export interface SqlPlaygroundTable {
  catalog: string;
  database: string;
  table: string;
}

export interface SqlPlaygroundColumn {
  name: string;
  type: string;
}

export interface SqlQueryHistoryItem {
  duration: string;
  id: string;
  queueEntryId?: string;
  sql: string;
  status: 'success';
  time: string;
}

export interface SqlPlaygroundState {
  catalogWidth: number;
  expandedKeys: string[];
  generatedSql?: string | null;
  queue: QueryQueueEntry[];
  queueFilter: 'all' | 'mine';
  queueGroup: string;
  queuePriority: 'interactive' | 'normal';
  queueSummary: QueryResourceSummary | null;
  recent: SqlQueryHistoryItem[];
  savedQueries: Array<{ id: string; label: string; sql: string }>;
  selectedCatalog: string;
  selectedKeys: string[];
  sql: string;
  tableColumns: Record<string, SqlPlaygroundColumn[]>;
  tables: SqlPlaygroundTable[];
  version: 1;
}

export const SQL_PLAYGROUND_VERSION = 1;

export function emptySqlPlaygroundState(): SqlPlaygroundState {
  return {
    catalogWidth: 300,
    expandedKeys: [],
    queue: [],
    queueFilter: 'all',
    queueGroup: 'adhoc',
    queuePriority: 'normal',
    queueSummary: null,
    recent: [],
    savedQueries: [],
    selectedCatalog: '',
    selectedKeys: [],
    sql: '',
    tableColumns: {},
    tables: [],
    version: SQL_PLAYGROUND_VERSION,
  };
}

export function loadSqlPlaygroundState(): SqlPlaygroundState {
  const empty = emptySqlPlaygroundState();
  if (typeof window === 'undefined') return empty;
  try {
    const raw = window.localStorage.getItem('lakehouse-query-playground');
    if (!raw) return empty;
    const persisted = JSON.parse(raw) as Partial<SqlPlaygroundState>;
    return {
      ...empty,
      ...persisted,
      catalogWidth: Math.min(
        560,
        Math.max(220, Number(persisted.catalogWidth) || empty.catalogWidth),
      ),
      expandedKeys: Array.isArray(persisted.expandedKeys)
        ? persisted.expandedKeys.map(String)
        : [],
      queue: Array.isArray(persisted.queue) ? persisted.queue : [],
      recent: Array.isArray(persisted.recent) ? persisted.recent : [],
      savedQueries: Array.isArray(persisted.savedQueries)
        ? persisted.savedQueries
        : defaultSavedQueries(),
      selectedKeys: Array.isArray(persisted.selectedKeys)
        ? persisted.selectedKeys.map(String)
        : [],
      tableColumns:
        persisted.tableColumns && typeof persisted.tableColumns === 'object'
          ? persisted.tableColumns
          : {},
      tables: Array.isArray(persisted.tables) ? persisted.tables : [],
      version: SQL_PLAYGROUND_VERSION,
    };
  } catch {
    return { ...empty, savedQueries: defaultSavedQueries() };
  }
}

export function saveSqlPlaygroundState(state: SqlPlaygroundState) {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(
      'lakehouse-query-playground',
      JSON.stringify({ ...state, version: SQL_PLAYGROUND_VERSION }),
    );
  } catch {
    // Quota or private mode must not prevent the query from being submitted.
  }
}

export function defaultSavedQueries() {
  if (!isLakehouseMockEnabled()) return [];
  return [
    {
      id: 'traffic-overview',
      label: '大盘、节点、剔本群',
      sql: `SELECT first_name, jd_name_org, timestmp,
       dp_sent_g, jd_sent_g, not_jd_sent
FROM lakehouse.business_data_agg.dws_colletor_business_finve_real_mf
WHERE timestmp >= TIMESTAMP '2026-06-01'
  AND timestmp < TIMESTAMP '2026-07-01'
  AND first_name LIKE 'KA'
ORDER BY timestmp`,
    },
    {
      id: 'daily-peak',
      label: 'KA 日峰贡献',
      sql: `SELECT first_name, timestmp_day,
       SUM(max_atribute) AS peak_contribution
FROM lakehouse.business_data_agg.ads_traffic_data_prov_max_day_mf
WHERE timestmp_day >= DATE '2026-06-01'
  AND timestmp_day < DATE '2026-07-01'
  AND first_name LIKE 'KA'
GROUP BY first_name, timestmp_day
ORDER BY timestmp_day`,
    },
    {
      id: 'daily-95',
      label: 'ZAP_D 日95贡献',
      sql: `SELECT first_name, timestmp_day, max_atribute
FROM lakehouse.business_data_agg.ads_traffic_data_95_day_mf
WHERE timestmp_day >= DATE '2026-06-01'
  AND timestmp_day < DATE '2026-07-01'
  AND first_name LIKE 'ZAP_D'
ORDER BY timestmp_day`,
    },
    {
      id: 'monthly-95',
      label: 'BW 区间月95贡献',
      sql: `SELECT first_name, calc_day, atribute_sent1_g
FROM lakehouse.business_data_agg.ads_traffic_data_95_month_mi
WHERE calc_day >= DATE '2026-06-01'
  AND calc_day < DATE '2026-07-01'
  AND first_name LIKE 'BW%'
ORDER BY calc_day`,
    },
    {
      id: 'node-peak',
      label: '节点 8187-2 明细',
      sql: `SELECT first_name, jd_name_org, timestmp,
       dp_sent_g, jd_sent_g, not_jd_sent
FROM lakehouse.business_data_agg.dws_colletor_business_finve_real_mf
WHERE timestmp >= TIMESTAMP '2026-06-01'
  AND timestmp < TIMESTAMP '2026-07-01'
  AND first_name LIKE 'KA'
  AND jd_name_org LIKE '%8187-2%'
ORDER BY timestmp`,
    },
    {
      id: 'zcdn',
      label: 'ZCDN 特殊算法',
      sql: `SELECT calc_day, first_name, jd_name,
       total_contribution_month_95,
       guarantee_contribution_month_95,
       peak_idle_contribution_month_95
FROM lakehouse.business_data_agg.ads_traffic_data_zcdn_month_95_di
WHERE calc_day >= DATE '2026-06-01'
  AND calc_day < DATE '2026-07-01'
ORDER BY contribution_month_95 DESC`,
    },
  ];
}
