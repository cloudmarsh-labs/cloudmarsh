import type { TrinoQueryResult } from '#/lakehouse-api';

export const queryCatalogTables = [
  { catalog: 'lakehouse', database: 'business_data_agg', table: 'dws_colletor_business_finve_real_mf' },
  { catalog: 'lakehouse', database: 'business_data_agg', table: 'ads_traffic_data_prov_max_day_mf' },
  { catalog: 'lakehouse', database: 'business_data_agg', table: 'ads_traffic_data_95_day_mf' },
  { catalog: 'lakehouse', database: 'business_data_agg', table: 'ads_traffic_data_95_month_mi' },
  { catalog: 'lakehouse', database: 'business_data_agg', table: 'ads_traffic_data_zcdn_month_95_di' },
  { catalog: 'lakehouse', database: 'business_data_agg', table: 'ads_traffic_data_za_carrier_month_95_di' },
];

export const exampleCatalogTables = [
  { catalog: 'lakehouse', database: 'ods', table: 'orders' },
  { catalog: 'lakehouse', database: 'dws', table: 'growth_day' },
  { catalog: 'lakehouse', database: 'ads', table: 'growth_report' },
];

export function mockTableColumns() {
  return {
    'table:lakehouse\u001fbusiness_data_agg\u001fdws_colletor_business_finve_real_mf': [
      { name: 'timestmp', type: 'timestamp' },
      { name: 'first_name', type: 'varchar' },
      { name: 'jd_name_org', type: 'varchar' },
      { name: 'dp_sent_g', type: 'decimal' },
      { name: 'jd_sent_g', type: 'decimal' },
      { name: 'not_jd_sent', type: 'decimal' },
    ],
    'table:lakehouse\u001fbusiness_data_agg\u001fads_traffic_data_prov_max_day_mf': [
      { name: 'timestmp_day', type: 'date' },
      { name: 'first_name', type: 'varchar' },
      { name: 'max_atribute', type: 'double' },
    ],
    'table:lakehouse\u001fbusiness_data_agg\u001fads_traffic_data_95_day_mf': [
      { name: 'timestmp_day', type: 'date' },
      { name: 'first_name', type: 'varchar' },
      { name: 'max_atribute', type: 'double' },
    ],
    'table:lakehouse\u001fbusiness_data_agg\u001fads_traffic_data_95_month_mi': [
      { name: 'calc_day', type: 'date' },
      { name: 'first_name', type: 'varchar' },
      { name: 'atribute_sent1_g', type: 'double' },
    ],
    'table:lakehouse\u001fbusiness_data_agg\u001fads_traffic_data_zcdn_month_95_di': [
      { name: 'calc_day', type: 'date' },
      { name: 'first_name', type: 'varchar' },
      { name: 'jd_name', type: 'varchar' },
      { name: 'total_contribution_month_95', type: 'double' },
    ],
    'table:lakehouse\u001fbusiness_data_agg\u001fads_traffic_data_za_carrier_month_95_di': [
      { name: 'calc_day', type: 'date' },
      { name: 'first_name', type: 'varchar' },
      { name: 'jd_name', type: 'varchar' },
      { name: 'contribution_month_95', type: 'double' },
    ],
  };
}

export function exampleTableColumns() {
  return {
    'table:lakehouse\u001fods\u001forders': [
      { name: 'order_id', type: 'varchar' },
      { name: 'order_date', type: 'date' },
      { name: 'amount', type: 'decimal(18,2)' },
      { name: 'status', type: 'varchar' },
    ],
    'table:lakehouse\u001fdws\u001fgrowth_day': [
      { name: 'dt', type: 'date' },
      { name: 'channel', type: 'varchar' },
      { name: 'orders', type: 'bigint' },
      { name: 'gmv', type: 'decimal(18,2)' },
    ],
  };
}

export function buildSampleQuery() {
  return `SELECT first_name, jd_name_org,
       dp_sent_g, jd_sent_g, not_jd_sent
FROM lakehouse.business_data_agg.dws_colletor_business_finve_real_mf
WHERE timestmp >= TIMESTAMP '2026-06-01'
  AND timestmp < TIMESTAMP '2026-07-01'
  AND first_name LIKE 'KA'
ORDER BY timestmp
LIMIT 100`;
}

export function isExampleQuery(sql: string) {
  return (/lakehouse\.ods\.orders/i.test(sql) && !/business_data_agg/i.test(sql)) ||
    (/lakehouse\.dws\.growth_day/i.test(sql) && !/business_data_agg/i.test(sql)) ||
    /lakehouse\.ads\.growth_report/i.test(sql);
}

function dailyValues(base: number, rowCount: number) {
  const days = Math.max(1, rowCount - 1);
  return Array.from({ length: days }, (_, index) =>
    Number((base + Math.sin(index / 3.7) * 52 + ((index * 19) % 31)).toFixed(2)),
  );
}

function seriesResult(
  days: string[],
  name: string,
  values: number[],
  unit: string,
  filters: string,
  queueId?: string,
): TrinoQueryResult {
  const total = values.reduce((sum, value) => sum + value, 0);
  const average = total / Math.max(1, values.length);
  const peak = Math.max(...values);
  const rows = values.map((value, index) => [days[index], name, value]);
  rows.push([
    '2026-06',
    `${name} · 汇总`,
    Number(total.toFixed(2)),
  ] as unknown as string[]);
  return {
    columns: [
      { name: 'dt', type: 'VARCHAR' },
      { name: 'first_name', type: 'VARCHAR' },
      { name: 'metric_g', type: 'DOUBLE' },
    ],
    elapsedMs: 1240,
    queryId: queueId || `demo-query-${Date.now()}`,
    rows: rows as unknown[][],
    stats: {
      analysis: {
        average: Number(average.toFixed(2)),
        days: days.length,
        filters,
        peak: Number(peak.toFixed(2)),
        total: Number(total.toFixed(2)),
        unit,
      },
      queueJobId: queueId,
      summary: `${name} 共 ${days.length} 个 ${unit}，峰值 ${peak.toFixed(2)}G，均值 ${average.toFixed(2)}G。`,
    },
    truncated: false,
    warnings: ['演示数据按本地样例生成，不具备生产查询完整性。'],
  };
}

function detailResult(filters: string, queueId?: string): TrinoQueryResult {
  const rows: unknown[][] = [];
  const catalogs = [
    { name: 'KA', suffix: 'I' },
    { name: 'ZAP_D', suffix: 'II' },
    { name: 'BW', suffix: 'III' },
  ];
  const days = Array.from({ length: 6 }, (_, index) => `2026-06-${String(index + 1).padStart(2, '0')}`);
  for (const [namespace, category] of catalogs.entries()) {
    const baseG = [1380, 930, 610][namespace] ?? 610;
    for (const [dayIndex, day] of days.entries()) {
      const peak = baseG + dayIndex * 18 + namespace * 41;
      const idle = baseG - 170 + dayIndex * 9;
      rows.push([
        `${day} 00:00:00`,
        day,
        category.name,
        '8187-2',
        peak,
        idle,
        peak - idle,
      ]);
    }
  }
  return {
    columns: [
      { name: 'timestmp', type: 'VARCHAR' },
      { name: 'dt', type: 'VARCHAR' },
      { name: 'first_name', type: 'VARCHAR' },
      { name: 'jd_name_org', type: 'VARCHAR' },
      { name: 'dp_sent_g', type: 'DOUBLE' },
      { name: 'jd_sent_g', type: 'DOUBLE' },
      { name: 'not_jd_sent', type: 'DOUBLE' },
    ],
    elapsedMs: 1680,
    queryId: queueId || `demo-query-${Date.now()}`,
    rows,
    stats: {
      analysis: {
        categories: ['KA', 'ZAP_D', 'BW'],
        filters,
        metric: '节点流入流量 G',
        rows: rows.length,
        unit: 'G',
      },
      queueJobId: queueId,
      summary: '演示数据已按业务大类与节点展示大盘、节点和剔本群流量。',
    },
    truncated: false,
    warnings: ['演示数据按本地样例生成，不具备生产查询完整性。'],
  };
}

export function createDemoQueryResult(sql: string, queueId?: string): TrinoQueryResult {
  if (/business_data_agg\.dws_colletor_business_finve_real_mf/i.test(sql)) {
    return detailResult('2026 年 6 月 · KA · 节点 8187-2', queueId);
  }
  const days = Array.from({ length: 30 }, (_, index) =>
    `2026-06-${String(index + 1).padStart(2, '0')}`,
  );
  if (/ads_traffic_data_prov_max_day_mf/i.test(sql)) {
    return seriesResult(days, 'KA · 日峰贡献', dailyValues(1760, 31), '日峰贡献', '2026 年 6 月 · KA', queueId);
  }
  if (/ads_traffic_data_95_day_mf/i.test(sql)) {
    return seriesResult(days, 'ZAP_D · 日95贡献', dailyValues(1540, 31), '日 95 贡献', '2026 年 6 月 · ZAP_D', queueId);
  }
  if (/ads_traffic_data_95_month_mi/i.test(sql)) {
    return seriesResult(days, 'BW · 区间月95贡献', dailyValues(1380, 31), '区间月 95', '2026 年 6 月 · BW', queueId);
  }
  if (/ads_traffic_data_zcdn_month_95_di/i.test(sql)) {
    return seriesResult(days, 'ZCDN · 特殊算法', dailyValues(1660, 31), '月 95 贡献', '2026 年 6 月 · ZCDN', queueId);
  }
  if (/ads_traffic_data_za_carrier_month_95_di/i.test(sql)) {
    return seriesResult(days, 'ZACDN · 特殊算法', dailyValues(1180, 31), '月 95 贡献', '2026 年 6 月 · ZACDN', queueId);
  }
  if (isExampleQuery(sql)) {
    const base = /orders/i.test(sql) ? 320 : 420;
    return seriesResult(days, /orders/i.test(sql) ? '订单明细' : '增长日汇总',
      dailyValues(base, 31), /orders/i.test(sql) ? '订单金额' : 'GMV', '本地样例', queueId);
  }
  return seriesResult(days, '演示查询', dailyValues(980, 31), '示例指标', '本地演示', queueId);
}

