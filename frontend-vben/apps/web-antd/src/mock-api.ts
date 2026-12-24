import type { AxiosAdapter, AxiosRequestConfig, AxiosResponse, InternalAxiosRequestConfig } from 'axios';

import type {
  BackfillSensorEvent,
  BackfillSensorSummary,
  ArtifactPreview,
  ArtifactResources,
  DAGEdge,
  DAGNode,
  DAGWorkflow,
  DashboardSummary,
  PermissionGroup,
  AmoroBindingScope,
  AmoroOptimizerAudit,
  AmoroOptimizerBinding,
  AmoroOptimizerGroup,
  AmoroOptimizerRun,
  AmoroOptimizerTask,
  JobRunStatus,
  JobRunOverview,
  JobRelease,
  LineageMap,
  ManagedUser,
  ManualBackfillBatch,
  ManualBackfillInstance,
  ManualBackfillTarget,
  OperationAudit,
  SourceTable,
  SourceTablePageResponse,
  SyncJob,
  TenantSummary,
  UsableSourceTable,
  UsableSourceTableDetail,
  LakehouseCatalogTable,
  LakehouseTableStructure,
  LineageEdge,
  LineageNode,
  RuntimeLogSnapshot,
} from '#/lakehouse-api';
import { buildManualBackfillRange } from '../legacy/utils/manualBackfillRange';

const MOCK_STORAGE_KEY = 'lakehouse-platform-vben:mock-enabled';
// Bump the local seed when the DAG topology changes so an older browser
// snapshot cannot hide the fan-in demonstration graph or its new nodes.
const MOCK_STATE_STORAGE_KEY = 'lakehouse-platform-vben:mock-state-v7';

let mockStateHydrated = false;

export function isLakehouseMockEnabled() {
  if (!import.meta.env.DEV) return false;
  const query = new URLSearchParams(window.location.search).get('mock');
  if (query === '1') {
    window.localStorage.setItem(MOCK_STORAGE_KEY, '1');
    return true;
  }
  if (query === '0') {
    window.localStorage.removeItem(MOCK_STORAGE_KEY);
    return false;
  }
  // A previous UI regression run may have left mock=1 in localStorage. Do not
  // let that browser state silently switch a normal local platform session to
  // demo data; mock mode must be explicit in the URL or build environment.
  return import.meta.env.VITE_LAKEHOUSE_MOCK === 'true';
}

export function createLakehouseMockAdapter(): AxiosAdapter {
  return async (config) => {
    const response = createMockResponse(config);
    return response;
  };
}

interface SourceRecord {
  id: string;
  name: string;
  type: string;
  host: string;
  port: number;
  databaseName: string;
  protocol?: string;
  username?: string;
  connectionUri?: string;
  connectionOptions?: string;
  brokers?: string;
  topic?: string;
  consumerGroup?: string;
  securityProtocol?: string;
  status: string;
  createdAt: string;
}

let sources: SourceRecord[] = [
  { id: 'src-orders-mysql', name: '订单 MySQL', type: 'mysql', host: 'mysql.demo.local', port: 3306, databaseName: 'orders', connectionOptions: 'charset=utf8mb4\nparseTime=true', status: 'connected', createdAt: '2026-11-05T08:30:00+08:00' },
  { id: 'src-analytics-postgresql', name: '分析 PostgreSQL', type: 'postgresql', host: 'postgres.demo.local', port: 5432, databaseName: 'analytics', connectionOptions: 'sslmode=disable\nconnect_timeout=10', status: 'connected', createdAt: '2026-11-04T09:20:00+08:00' },
  { id: 'src-growth-clickhouse', name: '增长 ClickHouse', type: 'clickhouse', protocol: 'http', host: 'clickhouse.demo.local', port: 8123, databaseName: 'growth', connectionOptions: 'connection_timeout=60000', status: 'connected', createdAt: '2026-11-03T11:20:00+08:00' },
  { id: 'src-orders-kafka', name: '订单 Kafka', type: 'kafka', host: 'kafka-1.demo.local', port: 9092, databaseName: 'kafka', brokers: 'kafka-1.demo.local:9092,kafka-2.demo.local:9092', topic: 'orders.events', consumerGroup: 'lakehouse-orders-sync', securityProtocol: 'SASL_SSL', username: 'lakehouse-reader', connectionOptions: 'sasl.mechanism=SCRAM-SHA-512\nauto.offset.reset=earliest', status: 'connected', createdAt: '2026-11-02T12:10:00+08:00' },
  { id: 'src-profile-mongodb', name: '用户画像 MongoDB', type: 'mongodb', host: 'mongo.demo.local', port: 27017, databaseName: 'profile', status: 'observing', createdAt: '2026-10-28T16:10:00+08:00' },
];

const usableSourceTables: Record<string, UsableSourceTable[]> = {
  'src-orders-mysql': [
    { id: 'orders.orders', databaseName: 'orders', tableName: 'orders', primaryKey: 'id', updateColumn: 'updated_at' },
    { id: 'orders.order_items', databaseName: 'orders', tableName: 'order_items', primaryKey: 'id', updateColumn: 'updated_at' },
    // Keep the seeded jobs backed by discoverable source metadata so the
    // legacy incremental-field validation can load the table structure before
    // allowing a configuration save.
    { id: 'orders.ods_orders', databaseName: 'orders', tableName: 'ods_orders', primaryKey: 'id', updateColumn: 'updated_at' },
    { id: 'orders.ods_orders_failed', databaseName: 'orders', tableName: 'ods_orders_failed', primaryKey: 'id', updateColumn: 'updated_at' },
    { id: 'growth.dws_growth_day', databaseName: 'growth', tableName: 'dws_growth_day', primaryKey: 'id', updateColumn: 'updated_at' },
    { id: 'orders.refund_order', databaseName: 'orders', tableName: 'refund_order', primaryKey: 'id', updateColumn: 'updated_at' },
    { id: 'orders.shipment_order', databaseName: 'orders', tableName: 'shipment_order', primaryKey: 'id', updateColumn: 'updated_at' },
    { id: 'inventory.stock_snapshot', databaseName: 'inventory', tableName: 'stock_snapshot', primaryKey: 'id', updateColumn: 'updated_at' },
    { id: 'inventory.stock_change', databaseName: 'inventory', tableName: 'stock_change', primaryKey: 'id', updateColumn: 'updated_at' },
    { id: 'channel.channel_day', databaseName: 'channel', tableName: 'channel_day', primaryKey: 'id', updateColumn: 'updated_at' },
  ],
  'src-growth-clickhouse': [
    { id: 'growth.events', databaseName: 'growth', tableName: 'events', primaryKey: 'event_id', updateColumn: 'event_time' },
  ],
  'src-analytics-postgresql': [
    { id: 'analytics.public_orders', databaseName: 'analytics', tableName: 'public_orders', primaryKey: 'id', updateColumn: 'updated_at' },
  ],
  'src-orders-kafka': [
    { id: 'kafka.orders.events', databaseName: 'kafka', tableName: 'orders.events', primaryKey: 'message_key', updateColumn: 'event_time' },
    { id: 'kafka.channel.events', databaseName: 'kafka', tableName: 'channel.events', primaryKey: 'message_key', updateColumn: 'event_time' },
  ],
  'src-profile-mongodb': [
    { id: 'profile.user_profile', databaseName: 'profile', tableName: 'user_profile' },
  ],
};

function sourceTablesFor(sourceId: string): SourceTable[] {
  return (usableSourceTables[sourceId] ?? []).map((table) => ({
    ...table,
    sourceId,
    columns: [
      { name: table.primaryKey || 'id', dataType: 'BIGINT', nullable: false, isPrimaryKey: true },
      { name: table.updateColumn || 'updated_at', dataType: 'TIMESTAMP', nullable: true },
    ],
    lastDiscoveredAt: '2026-11-11T10:00:00+08:00',
  }));
}

const lakehouseCatalogTables: LakehouseCatalogTable[] = [
  { catalog: 'lakehouse', database: 'ods', table: 'orders' },
  { catalog: 'lakehouse', database: 'dws', table: 'growth_day' },
  { catalog: 'lakehouse', database: 'ads', table: 'growth_report' },
];

function sourceTableDetailFor(sourceId: string, tableId: string): UsableSourceTableDetail | undefined {
  const table = (usableSourceTables[sourceId] ?? []).find((item) => item.id === tableId);
  if (!table) return undefined;
  return {
    ...table,
    sourceId,
    columns: [
      { name: table.primaryKey || 'id', dataType: 'BIGINT', nullable: false, isPrimaryKey: true },
      { name: table.updateColumn || 'updated_at', dataType: 'TIMESTAMP', nullable: true },
      { name: 'payload', dataType: 'STRING', nullable: true },
    ],
  };
}

function lakehouseTableStructureFor(catalog: string, database: string, table: string): LakehouseTableStructure {
  return {
    catalog,
    database,
    table,
    fields: [
      { name: 'id', dataType: 'BIGINT', nullable: false, isPrimaryKey: true, isPartitionKey: false },
      { name: 'dt', dataType: 'DATE', nullable: false, isPrimaryKey: false, isPartitionKey: true },
      { name: 'amount', dataType: 'DECIMAL(18,2)', nullable: true, isPrimaryKey: false, isPartitionKey: false },
    ],
    identifierKeys: ['id'],
    partitionFields: ['dt'],
  };
}

let jobs: SyncJob[] = [
  buildJob('job-orders-ods', '订单 ODS 入湖', 'orders', 'ods_orders', 'published', 'success', 'overwrite'),
  buildJob('job-growth-day', '增长日报汇总', 'growth', 'dws_growth_day', 'published', 'running', 'incremental'),
  buildJob('job-profile-cdc', '用户画像 CDC', 'profile', 'ods_profile', 'published', 'running', 'cdc'),
  buildJob('job-retail-draft', '零售测试任务', 'retail', 'dwd_retail_test', 'draft', undefined, 'overwrite'),
  buildJob('job-orders-failed', '订单失败任务', 'orders', 'ods_orders_failed', 'published', 'failed', 'overwrite'),
  {
    ...buildJob('job-profile-cdc-yaml', '用户画像 CDC YAML', 'profile', 'ods_profile', 'published', 'running', 'cdc'),
    jobType: 'cdc_yaml',
    sourceId: 'src-profile-mongodb',
    // CDC YAML jobs normalize the source catalog to an empty string in the
    // backend; the source connector type is derived from sourceId instead.
    sourceCatalog: '',
    sourceDatabase: 'profile',
    sourceTable: 'user_profile',
    sourceTableId: 'profile.user_profile',
    cdcYaml: { captureScope: 'table', sourceTableIds: ['profile.user_profile'], targetCatalog: 'lakehouse', targetDatabase: 'profile', targetTable: 'ods_profile', startupMode: 'initial', schemaEvolution: 'lenient', icebergFormatVersion: '2' },
  },
  {
    ...buildJob('job-growth-acceleration', '增长事件加速', 'growth', 'events', 'published', 'running', 'overwrite'),
    jobType: 'acceleration',
    sourceId: '__lakehouse__',
    sourceCatalog: 'lakehouse',
    sourceDatabase: 'growth',
    sourceTable: 'events',
    sourceTableId: '',
    targetSourceId: 'src-growth-clickhouse',
    targetCatalog: '',
    targetTable: 'events',
    clickHouseSink: { columnsSql: 'event_id UInt64, event_time DateTime64(3), payload String' },
    lastRun: { id: 'job-growth-acceleration-run', status: 'running', triggeredAt: '2026-11-11T10:26:00+08:00', startedAt: '2026-11-11T10:26:10+08:00' },
    updatedAt: '2026-11-11T10:26:00+08:00',
  },
  {
    ...buildJob('job-kafka-orders-ingest', 'Kafka 订单事件入湖', 'growth', 'events', 'published', 'running', 'cdc'),
    sourceId: 'src-orders-kafka',
    sourceTableId: 'kafka.orders.events',
    sourceCatalog: '',
    sourceDatabase: 'kafka',
    sourceTable: 'orders.events',
    lastRun: { id: 'job-kafka-orders-ingest-run', status: 'running', triggeredAt: '2026-11-11T10:32:00+08:00', startedAt: '2026-11-11T10:32:10+08:00' },
    updatedAt: '2026-11-11T10:32:00+08:00',
  },
  {
    ...buildJob('job-growth-clickhouse-export', '增长指标导出 ClickHouse', 'ads', 'order_metrics', 'published', 'success', 'overwrite'),
    sourceId: '__lakehouse__',
    sourceTableId: 'lakehouse.ads.order_metrics',
    sourceCatalog: 'lakehouse',
    sourceDatabase: 'ads',
    sourceTable: 'order_metrics',
    targetSourceId: 'src-growth-clickhouse',
    targetCatalog: '',
    targetDatabase: 'analytics_growth',
    targetTable: 'order_metrics_sink',
    sqlMode: 'custom',
    sqlOverride: 'INSERT INTO default_catalog.default_database.ck_order_metrics_sink\nSELECT order_date, order_count, total_amount\nFROM lakehouse.ads.order_metrics;',
    clickHouseSink: { columnsSql: 'order_date String, order_count UInt64, total_amount Decimal(18,2)' },
  },
  buildRecentJob('job-orders-dwd', '订单明细 DWD 清洗', 'dwd', 'order_items', 'published', 'success', 'incremental', {
    lastRun: buildMockRun('job-orders-dwd', 'success', 145, 18),
    source: { sourceId: 'src-orders-mysql', sourceTableId: 'orders.order_items', sourceCatalog: 'mysql', sourceDatabase: 'orders', sourceTable: 'order_items' },
  }),
  buildRecentJob('job-orders-refund', '订单退款增量同步', 'dwd', 'refund_order', 'published', 'success', 'incremental', {
    lastRun: buildMockRun('job-orders-refund', 'success', 190, 12),
    source: { sourceId: 'src-orders-mysql', sourceTableId: 'orders.refund_order', sourceCatalog: 'mysql', sourceDatabase: 'orders', sourceTable: 'refund_order' },
  }),
  buildRecentJob('job-orders-payment-reconcile', '订单支付对账', 'ads', 'payment_reconcile', 'published', 'failed', 'incremental', {
    lastRun: buildMockRun('job-orders-payment-reconcile', 'failed', 34, 5, '支付流水与订单金额存在差异，已保留失败分区等待重跑'),
    source: { sourceId: 'src-analytics-postgresql', sourceTableId: 'analytics.public_orders', sourceCatalog: 'postgresql', sourceDatabase: 'analytics', sourceTable: 'public_orders' },
  }),
  buildRecentJob('job-orders-logistics', '订单物流全量同步', 'dwd', 'shipment_order', 'published', 'success', 'overwrite', {
    lastRun: buildMockRun('job-orders-logistics', 'success', 260, 22),
    source: { sourceId: 'src-orders-mysql', sourceTableId: 'orders.shipment_order', sourceCatalog: 'mysql', sourceDatabase: 'orders', sourceTable: 'shipment_order' },
  }),
  buildRecentJob('job-inventory-snapshot', '库存快照全量同步', 'dws', 'inventory_day', 'published', 'success', 'overwrite', {
    lastRun: buildMockRun('job-inventory-snapshot', 'success', 58, 14),
    source: { sourceId: 'src-orders-mysql', sourceTableId: 'inventory.stock_snapshot', sourceCatalog: 'mysql', sourceDatabase: 'inventory', sourceTable: 'stock_snapshot' },
  }),
  buildRecentJob('job-inventory-cdc', '库存变更 CDC 入湖', 'ods', 'inventory_stock_change', 'published', 'success', 'cdc', {
    lastRun: buildMockRun('job-inventory-cdc', 'success', 330, 8),
    source: { sourceId: 'src-orders-mysql', sourceTableId: 'inventory.stock_change', sourceCatalog: 'mysql', sourceDatabase: 'inventory', sourceTable: 'stock_change' },
  }),
  buildRecentJob('job-inventory-turnover', '库存周转指标汇总', 'dws', 'inventory_turnover_day', 'published', 'success', 'incremental', {
    lastRun: buildMockRun('job-inventory-turnover', 'success', 420, 25),
    source: { sourceId: '__lakehouse__', sourceTableId: '', sourceCatalog: 'lakehouse', sourceDatabase: 'ods', sourceTable: 'inventory_stock_change' },
  }),
  buildRecentJob('job-inventory-alert', '库存预警计算', 'ads', 'inventory_alert', 'published', 'success', 'incremental', {
    lastRun: buildMockRun('job-inventory-alert', 'success', 500, 10),
    source: { sourceId: '__lakehouse__', sourceTableId: '', sourceCatalog: 'lakehouse', sourceDatabase: 'dws', sourceTable: 'inventory_turnover_day' },
  }),
  buildRecentJob('job-user-profile-sync', '用户资料增量同步', 'dwd', 'user_profile', 'published', 'success', 'incremental', {
    lastRun: buildMockRun('job-user-profile-sync', 'success', 82, 10),
    source: { sourceId: 'src-profile-mongodb', sourceTableId: 'profile.user_profile', sourceCatalog: '', sourceDatabase: 'profile', sourceTable: 'user_profile' },
  }),
  buildRecentJob('job-user-behavior-dws', '用户行为日报汇总', 'dws', 'user_behavior_day', 'published', 'success', 'incremental', {
    lastRun: buildMockRun('job-user-behavior-dws', 'success', 600, 28),
    source: { sourceId: 'src-growth-clickhouse', sourceTableId: 'growth.events', sourceCatalog: 'clickhouse', sourceDatabase: 'growth', sourceTable: 'events' },
  }),
  buildRecentJob('job-user-tag-cdc', '用户标签 CDC 更新', 'profile', 'user_tag', 'published', 'success', 'cdc', {
    lastRun: buildMockRun('job-user-tag-cdc', 'success', 720, 9),
    source: { sourceId: 'src-profile-mongodb', sourceTableId: 'profile.user_profile', sourceCatalog: '', sourceDatabase: 'profile', sourceTable: 'user_profile' },
  }),
  buildRecentJob('job-channel-daily', '渠道日报汇总', 'dws', 'channel_day', 'published', 'success', 'overwrite', {
    lastRun: buildMockRun('job-channel-daily', 'success', 110, 16),
    source: { sourceId: 'src-orders-mysql', sourceTableId: 'channel.channel_day', sourceCatalog: 'mysql', sourceDatabase: 'channel', sourceTable: 'channel_day' },
  }),
  buildRecentJob('job-channel-touch-cdc', '渠道触点事件 CDC', 'ods', 'channel_touch', 'published', 'running', 'cdc', {
    lastRun: buildMockRun('job-channel-touch-cdc', 'running', 14, 0),
    source: { sourceId: 'src-orders-kafka', sourceTableId: 'kafka.channel.events', sourceCatalog: '', sourceDatabase: 'kafka', sourceTable: 'channel.events' },
  }),
  buildRecentJob('job-channel-roi-dws', '渠道投放 ROI 汇总', 'dws', 'channel_roi_day', 'published', 'success', 'incremental', {
    lastRun: buildMockRun('job-channel-roi-dws', 'success', 810, 24),
    source: { sourceId: '__lakehouse__', sourceTableId: '', sourceCatalog: 'lakehouse', sourceDatabase: 'ods', sourceTable: 'channel_touch' },
  }),
  buildRecentJob('job-channel-experiment', '渠道实验指标同步', 'ads', 'channel_experiment', 'paused', undefined, 'overwrite', {
    source: { sourceId: 'src-orders-mysql', sourceTableId: 'channel.channel_day', sourceCatalog: 'mysql', sourceDatabase: 'channel', sourceTable: 'channel_day' },
    schedule: { enabled: false, cron: '' },
    updatedAt: mockIsoMinutesAgo(180),
  }),
  buildRecentJob('job-channel-attribution', '渠道归因指标汇总', 'dws', 'channel_attribution_day', 'published', 'success', 'incremental', {
    lastRun: buildMockRun('job-channel-attribution', 'success', 960, 20),
    source: { sourceId: '__lakehouse__', sourceTableId: '', sourceCatalog: 'lakehouse', sourceDatabase: 'dws', sourceTable: 'channel_roi_day' },
  }),
];

jobs.forEach((job) => {
  // Keep the lifecycle seed visible in the default local demo tenant so the
  // draft -> published flow can be verified without changing tenant context.
  job.tenantId = 'tenant-growth';
});

// DAG nodes are owned by the DAG scheduler in the legacy console. Keep the
// demo graph internally runnable by disabling each node's independent CronJob.
for (const jobId of [
  'job-orders-ods',
  'job-growth-day',
  'job-growth-clickhouse-export',
  'job-orders-failed',
  'job-growth-acceleration',
  'job-kafka-orders-ingest',
]) {
  const job = jobs.find((item) => item.id === jobId);
  if (job) job.schedule = { enabled: false, cron: '' };
}

const jobArtifacts: Record<string, ArtifactPreview> = {};
const jobReleases: Record<string, JobRelease[]> = {
  'job-orders-ods': [
    { id: 'release-orders-2', jobId: 'job-orders-ods', version: 2, sql: 'INSERT INTO lakehouse.orders.ods_orders SELECT * FROM mysql.orders.orders;', createdAt: '2026-11-11T10:00:00+08:00' },
    { id: 'release-orders-1', jobId: 'job-orders-ods', version: 1, sql: 'INSERT INTO lakehouse.orders.ods_orders SELECT * FROM mysql.orders.orders;', createdAt: '2026-11-08T09:30:00+08:00' },
  ],
  'job-profile-cdc': [
    { id: 'release-profile-1', jobId: 'job-profile-cdc', version: 1, sql: 'INSERT INTO lakehouse.profile.ods_profile SELECT * FROM mysql.profile.ods_profile;', createdAt: '2026-11-10T09:00:00+08:00' },
  ],
  'job-orders-dwd': [
    { id: 'release-orders-dwd-2', jobId: 'job-orders-dwd', version: 2, sql: 'INSERT INTO lakehouse.dwd.order_items SELECT * FROM mysql.orders.order_items WHERE updated_at >= CURRENT_DATE;', createdAt: mockIsoMinutesAgo(2400) },
    { id: 'release-orders-dwd-1', jobId: 'job-orders-dwd', version: 1, sql: 'INSERT INTO lakehouse.dwd.order_items SELECT * FROM mysql.orders.order_items;', createdAt: mockIsoMinutesAgo(7200) },
  ],
  'job-orders-refund': [
    { id: 'release-orders-refund-1', jobId: 'job-orders-refund', version: 1, sql: 'INSERT INTO lakehouse.dwd.refund_order SELECT * FROM mysql.orders.refund_order;', createdAt: mockIsoMinutesAgo(2880) },
  ],
  'job-inventory-snapshot': [
    { id: 'release-inventory-snapshot-1', jobId: 'job-inventory-snapshot', version: 1, sql: 'INSERT INTO lakehouse.dws.inventory_day SELECT * FROM mysql.inventory.stock_snapshot;', createdAt: mockIsoMinutesAgo(4320) },
  ],
  'job-inventory-cdc': [
    { id: 'release-inventory-cdc-1', jobId: 'job-inventory-cdc', version: 1, sql: 'INSERT INTO lakehouse.ods.inventory_stock_change SELECT * FROM mysql.inventory.stock_change;', createdAt: mockIsoMinutesAgo(5760) },
  ],
  'job-user-profile-sync': [
    { id: 'release-user-profile-sync-1', jobId: 'job-user-profile-sync', version: 1, sql: 'INSERT INTO lakehouse.dwd.user_profile SELECT * FROM mongodb.profile.user_profile;', createdAt: mockIsoMinutesAgo(3600) },
  ],
  'job-user-behavior-dws': [
    { id: 'release-user-behavior-dws-1', jobId: 'job-user-behavior-dws', version: 1, sql: 'INSERT INTO lakehouse.dws.user_behavior_day SELECT * FROM clickhouse.growth.events;', createdAt: mockIsoMinutesAgo(3000) },
  ],
  'job-channel-daily': [
    { id: 'release-channel-daily-1', jobId: 'job-channel-daily', version: 1, sql: 'INSERT INTO lakehouse.dws.channel_day SELECT * FROM mysql.channel.channel_day;', createdAt: mockIsoMinutesAgo(5040) },
  ],
  'job-channel-touch-cdc': [
    { id: 'release-channel-touch-cdc-1', jobId: 'job-channel-touch-cdc', version: 1, sql: 'INSERT INTO lakehouse.ods.channel_touch SELECT * FROM kafka.channel.events;', createdAt: mockIsoMinutesAgo(4000) },
  ],
};

function mockDagNode(id: string, dagId: string, jobId: string, x: number, y: number): DAGNode {
  return { id, dagId, jobId, x, y, job: jobs.find((job) => job.id === jobId) };
}

let dags: DAGWorkflow[] = [
  {
    id: 'dag-orders-day',
    name: '订单日批编排',
    description: '订单入湖和指标汇总',
    status: 'active',
    schedule: { enabled: true, cron: '0 30 2 * * ?' },
    nodes: [
      mockDagNode('dag-orders-day-node-orders', 'dag-orders-day', 'job-orders-ods', 60, 80),
      mockDagNode('dag-orders-day-node-growth', 'dag-orders-day', 'job-growth-day', 380, 80),
      mockDagNode('dag-orders-day-node-export', 'dag-orders-day', 'job-growth-clickhouse-export', 700, 80),
      mockDagNode('dag-orders-day-node-failed', 'dag-orders-day', 'job-orders-failed', 380, 260),
    ],
    edges: [
      { id: 'dag-orders-day-edge-1', dagId: 'dag-orders-day', upstreamNodeId: 'dag-orders-day-node-orders', downstreamNodeId: 'dag-orders-day-node-growth' },
      { id: 'dag-orders-day-edge-2', dagId: 'dag-orders-day', upstreamNodeId: 'dag-orders-day-node-growth', downstreamNodeId: 'dag-orders-day-node-export' },
      { id: 'dag-orders-day-edge-3', dagId: 'dag-orders-day', upstreamNodeId: 'dag-orders-day-node-orders', downstreamNodeId: 'dag-orders-day-node-failed' },
    ],
    lastRun: { status: 'success', triggeredAt: '2026-11-11T02:30:00+08:00', finishedAt: '2026-11-11T02:48:00+08:00' },
    // A DAG's node cards render the last DAG run, not each job's unrelated
    // latest run. Keep the seeded snapshot explicit so a running/failed task
    // elsewhere cannot make a completed DAG look partially active on open.
    lastNodeRuns: [
      { dagNodeId: 'dag-orders-day-node-orders', jobId: 'job-orders-ods', status: 'success', finishedAt: '2026-11-11T02:38:00+08:00' },
      { dagNodeId: 'dag-orders-day-node-growth', jobId: 'job-growth-day', status: 'success', finishedAt: '2026-11-11T02:42:00+08:00' },
      { dagNodeId: 'dag-orders-day-node-export', jobId: 'job-growth-clickhouse-export', status: 'success', finishedAt: '2026-11-11T02:46:00+08:00' },
      { dagNodeId: 'dag-orders-day-node-failed', jobId: 'job-orders-failed', status: 'success', finishedAt: '2026-11-11T02:48:00+08:00' },
    ],
    updatedAt: '2026-11-11T02:48:00+08:00',
  },
  {
    // This graph is deliberately seeded with a fan-in so the local Vben
    // preview can prove the scheduler contract: both branches become ready
    // together and the export node stays pending until both finish.
    id: 'dag-orders-fanin-demo',
    name: '订单多源汇聚演示（mock）',
    description: '两个上游分支并行完成后，再启动汇聚导出节点',
    status: 'active',
    schedule: { enabled: false, cron: '' },
    nodes: [
      mockDagNode('dag-orders-fanin-node-root', 'dag-orders-fanin-demo', 'job-orders-ods', 60, 70),
      mockDagNode('dag-orders-fanin-node-growth', 'dag-orders-fanin-demo', 'job-growth-day', 380, 70),
      mockDagNode('dag-orders-fanin-node-acceleration', 'dag-orders-fanin-demo', 'job-growth-acceleration', 380, 270),
      mockDagNode('dag-orders-fanin-node-export', 'dag-orders-fanin-demo', 'job-growth-clickhouse-export', 700, 170),
    ],
    edges: [
      { id: 'dag-orders-fanin-edge-root-growth', dagId: 'dag-orders-fanin-demo', upstreamNodeId: 'dag-orders-fanin-node-root', downstreamNodeId: 'dag-orders-fanin-node-growth' },
      { id: 'dag-orders-fanin-edge-growth-export', dagId: 'dag-orders-fanin-demo', upstreamNodeId: 'dag-orders-fanin-node-growth', downstreamNodeId: 'dag-orders-fanin-node-export' },
      { id: 'dag-orders-fanin-edge-acceleration-export', dagId: 'dag-orders-fanin-demo', upstreamNodeId: 'dag-orders-fanin-node-acceleration', downstreamNodeId: 'dag-orders-fanin-node-export' },
    ],
    lastRun: { status: 'success', triggeredAt: '2026-11-11T03:00:00+08:00', finishedAt: '2026-11-11T03:20:00+08:00' },
    lastNodeRuns: [
      { dagNodeId: 'dag-orders-fanin-node-root', jobId: 'job-orders-ods', status: 'success', finishedAt: '2026-11-11T03:05:00+08:00' },
      { dagNodeId: 'dag-orders-fanin-node-growth', jobId: 'job-growth-day', status: 'success', finishedAt: '2026-11-11T03:12:00+08:00' },
      { dagNodeId: 'dag-orders-fanin-node-acceleration', jobId: 'job-growth-acceleration', status: 'success', finishedAt: '2026-11-11T03:12:00+08:00' },
      { dagNodeId: 'dag-orders-fanin-node-export', jobId: 'job-growth-clickhouse-export', status: 'success', finishedAt: '2026-11-11T03:18:00+08:00' },
    ],
    updatedAt: '2026-11-11T03:20:00+08:00',
  },
  { id: 'dag-growth-hour', name: '增长小时编排', description: '小时级增长指标同步', status: 'paused', schedule: { enabled: false, cron: '' }, nodes: [], edges: [], lastRun: { status: 'canceled', triggeredAt: '2026-11-10T18:00:00+08:00' }, updatedAt: '2026-11-10T18:05:00+08:00' },
];

interface MockDagRuntimeState {
  nodeIds: string[];
  nodeStatuses: Record<string, string>;
  polls: number;
  runKey: string;
}

const dagRuntimeStates = new Map<string, MockDagRuntimeState>();

function resolveMockDagRunNodeIds(dag: DAGWorkflow, startNodeId?: string) {
  const nodes = dag.nodes ?? [];
  const nodeOrder = new Map(nodes.map((node, index) => [node.id, index]));
  const adjacency = new Map<string, string[]>();
  const reverse = new Map<string, string[]>();
  for (const edge of dag.edges ?? []) {
    adjacency.set(edge.upstreamNodeId, [...(adjacency.get(edge.upstreamNodeId) ?? []), edge.downstreamNodeId]);
    reverse.set(edge.downstreamNodeId, [...(reverse.get(edge.downstreamNodeId) ?? []), edge.upstreamNodeId]);
  }
  const participating = new Set<string>();
  if (!startNodeId) {
    for (const node of nodes) participating.add(node.id);
  } else {
    if (!nodes.some((node) => node.id === startNodeId)) {
      throw new Error('指定的 DAG 起跑节点不存在');
    }
    // Match the backend scheduler's restart semantics: run the selected node
    // and its descendants, then add only the ancestor branches required to
    // satisfy a downstream fan-in. The selected node remains the restart
    // boundary, so its own upstream chain is not rerun.
    const walk = (graph: Map<string, string[]>) => {
      const stack = [startNodeId];
      while (stack.length) {
        const current = stack.pop();
        if (!current || participating.has(current)) continue;
        participating.add(current);
        stack.push(...(graph.get(current) ?? []));
      }
    };
    walk(adjacency);
    // Match the backend's dagRunParticipatingNodeIDs implementation. The
    // selected node is the restart boundary, so its own upstream branch is
    // not rerun. Parents are added only when they are needed by a downstream
    // join (for example, the other side of a fan-in).
    const upstreamQueue = [...participating].filter((nodeId) => nodeId !== startNodeId);
    while (upstreamQueue.length) {
      const current = upstreamQueue.shift();
      if (!current) continue;
      for (const parentId of reverse.get(current) ?? []) {
        if (participating.has(parentId) || parentId === startNodeId) continue;
        participating.add(parentId);
        upstreamQueue.push(parentId);
      }
    }
  }

  // Match the backend scheduler: a downstream node only advances after its
  // participating upstream dependencies have completed.
  const indegree = new Map<string, number>([...participating].map((id) => [id, 0]));
  for (const edge of dag.edges ?? []) {
    if (participating.has(edge.upstreamNodeId) && participating.has(edge.downstreamNodeId)) {
      indegree.set(edge.downstreamNodeId, (indegree.get(edge.downstreamNodeId) ?? 0) + 1);
    }
  }
  const ready = nodes
    .filter((node) => participating.has(node.id) && indegree.get(node.id) === 0)
    .map((node) => node.id);
  const ordered: string[] = [];
  while (ready.length) {
    ready.sort((left, right) => (nodeOrder.get(left) ?? 0) - (nodeOrder.get(right) ?? 0));
    const current = ready.shift();
    if (!current) continue;
    ordered.push(current);
    for (const child of adjacency.get(current) ?? []) {
      if (!participating.has(child)) continue;
      const next = (indegree.get(child) ?? 0) - 1;
      indegree.set(child, next);
      if (next === 0) ready.push(child);
    }
  }
  for (const node of nodes) {
    if (participating.has(node.id) && !ordered.includes(node.id)) ordered.push(node.id);
  }
  return ordered;
}

function validateMockDagGraph(dag: DAGWorkflow) {
  const nodes = dag.nodes ?? [];
  const nodeIds = new Set(nodes.map((node) => node.id));
  if (nodes.some((node) => !String(node.id ?? '').trim())) {
    throw new Error('DAG 节点 ID 不能为空');
  }
  if (nodeIds.size !== nodes.length) {
    throw new Error('DAG 节点 ID 重复');
  }
  const graph = new Map<string, string[]>();
  for (const node of nodes) graph.set(node.id, []);
  for (const edge of dag.edges ?? []) {
    if (!nodeIds.has(edge.upstreamNodeId) || !nodeIds.has(edge.downstreamNodeId)) {
      throw new Error('DAG 连线引用了不存在的节点');
    }
    if (edge.upstreamNodeId === edge.downstreamNodeId) {
      throw new Error('DAG 节点不能连接到自身');
    }
    graph.get(edge.upstreamNodeId)?.push(edge.downstreamNodeId);
  }
  const visiting = new Set<string>();
  const visited = new Set<string>();
  const visit = (nodeId: string): boolean => {
    if (visiting.has(nodeId)) return true;
    if (visited.has(nodeId)) return false;
    visiting.add(nodeId);
    for (const child of graph.get(nodeId) ?? []) {
      if (visit(child)) return true;
    }
    visiting.delete(nodeId);
    visited.add(nodeId);
    return false;
  };
  if (nodes.some((node) => visit(node.id))) {
    throw new Error('DAG 不能存在环形依赖');
  }
}

function validateMockRunnableDag(dag: DAGWorkflow, startNodeId?: string) {
  if (!(dag.nodes ?? []).length) {
    throw new Error('DAG 至少需要一个同步任务节点才能运行');
  }
  if (dag.status !== 'active') {
    throw new Error('DAG 只有启用状态才允许运行，请先将状态改为启用');
  }
  for (const node of dag.nodes ?? []) {
    const job = jobs.find((item) => item.id === node.jobId);
    if (!job) {
      throw new Error('DAG 节点引用的同步任务不存在');
    }
    if (job.jobType === 'cdc_yaml') {
      throw new Error(`任务“${job.name}”为 CDC YAML 常驻任务，暂不支持通过 DAG 运行`);
    }
    if (job.schedule?.enabled) {
      throw new Error(`任务“${job.name}”已启用独立调度，运行 DAG 前请先关闭该任务调度`);
    }
  }
  validateMockDagGraph(dag);
  if (startNodeId && !(dag.nodes ?? []).some((node) => node.id === startNodeId)) {
    throw new Error('指定的 DAG 起跑节点不存在');
  }
}

function normalizeMockDagGraphInput(
  dagId: string,
  input: { nodes?: Array<{ id?: string; jobId?: string; x?: number; y?: number }>; edges?: Array<{ id?: string; upstreamNodeId?: string; downstreamNodeId?: string }> },
) {
  const nodeIds = new Set<string>();
  const jobIds = new Set<string>();
  const nodes = (Array.isArray(input.nodes) ? input.nodes : []).map((node, index) => {
    const id = String(node.id ?? '').trim() || `${dagId}-node-${index + 1}`;
    const jobId = String(node.jobId ?? '').trim();
    if (!jobId) throw new Error('DAG 节点必须选择同步任务');
    if (nodeIds.has(id)) throw new Error('DAG 节点 ID 重复');
    if (jobIds.has(jobId)) throw new Error('同一个同步任务不能在一个 DAG 中重复添加');
    if (!jobs.some((job) => job.id === jobId)) throw new Error('DAG 节点引用的同步任务不存在');
    nodeIds.add(id);
    jobIds.add(jobId);
    return {
      id,
      dagId,
      jobId,
      x: Number.isFinite(Number(node.x)) ? Number(node.x) : index * 300,
      y: Number.isFinite(Number(node.y)) ? Number(node.y) : 80,
      job: jobs.find((job) => job.id === jobId),
    } satisfies DAGNode;
  });
  const nodeIdByJob = new Map(nodes.map((node) => [node.jobId, node.id]));
  const edgeKeys = new Set<string>();
  const edges = (Array.isArray(input.edges) ? input.edges : []).map((edge, index) => {
    const upstreamNodeId = nodeIdByJob.get(String(edge.upstreamNodeId ?? '').trim()) ?? String(edge.upstreamNodeId ?? '').trim();
    const downstreamNodeId = nodeIdByJob.get(String(edge.downstreamNodeId ?? '').trim()) ?? String(edge.downstreamNodeId ?? '').trim();
    if (!upstreamNodeId || !downstreamNodeId) throw new Error('DAG 连线缺少上下游节点');
    if (upstreamNodeId === downstreamNodeId) throw new Error('DAG 节点不能连接到自身');
    if (!nodeIds.has(upstreamNodeId)) throw new Error('DAG 连线引用了不存在的上游节点');
    if (!nodeIds.has(downstreamNodeId)) throw new Error('DAG 连线引用了不存在的下游节点');
    const key = `${upstreamNodeId}->${downstreamNodeId}`;
    if (edgeKeys.has(key)) return null;
    edgeKeys.add(key);
    return {
      id: String(edge.id ?? '').trim() || `${dagId}-edge-${index + 1}`,
      dagId,
      upstreamNodeId,
      downstreamNodeId,
    } satisfies DAGEdge;
  }).filter((edge): edge is DAGEdge => Boolean(edge));
  const normalized = { id: dagId, name: '', description: '', status: 'draft' as const, schedule: { enabled: false, cron: '' }, nodes, edges };
  validateMockDagGraph(normalized);
  return { nodes, edges };
}

function hydrateMockDag(dag: DAGWorkflow) {
  return {
    ...dag,
    nodes: (dag.nodes ?? []).map((node) => ({
      ...node,
      job: jobs.find((job) => job.id === node.jobId),
    })),
  } satisfies DAGWorkflow;
}

function mockDagRuntimeSnapshot(dag: DAGWorkflow) {
  const runtime = dagRuntimeStates.get(dag.id);
  if (runtime && dag.lastRun?.status === 'running') {
    runtime.polls += 1;
    const participating = new Set(runtime.nodeIds);
    const statuses: Record<string, string> = { ...runtime.nodeStatuses };
    const dependenciesSatisfied = (nodeId: string) =>
      (dag.edges ?? [])
        .filter((edge) => edge.downstreamNodeId === nodeId && participating.has(edge.upstreamNodeId))
        .every((edge) => ['success', 'bypassed'].includes(statuses[edge.upstreamNodeId] ?? ''));

    // The backend reconciler starts every ready branch together. Keep a small
    // deterministic delay so the local card can visibly show pending/running
    // states while still respecting fan-out/fan-in dependencies.
    if (runtime.polls % 2 === 0) {
      for (const node of dag.nodes ?? []) {
        if (!participating.has(node.id) || statuses[node.id] !== 'running') continue;
        statuses[node.id] = jobs.find((job) => job.id === node.jobId)?.lastRun?.status === 'failed'
          ? 'failed'
          : 'success';
      }
    }

    if (!Object.values(statuses).some((status) => status === 'failed')) {
      for (const node of dag.nodes ?? []) {
        if (participating.has(node.id) && statuses[node.id] === 'pending' && dependenciesSatisfied(node.id)) {
          statuses[node.id] = 'running';
        }
      }
    }
    runtime.nodeStatuses = statuses;
    dag.lastNodeRuns = (dag.nodes ?? []).map((node) => ({
      dagNodeId: node.id,
      jobId: node.jobId,
      dagRunId: runtime.runKey,
      status: statuses[node.id] ?? 'idle',
    }));
    if (Object.values(statuses).some((status) => status === 'failed')) {
      for (const node of dag.nodes ?? []) {
        if (participating.has(node.id) && statuses[node.id] === 'pending') statuses[node.id] = 'skipped';
      }
      runtime.nodeStatuses = statuses;
      dag.lastRun = { ...dag.lastRun, status: 'failed', finishedAt: new Date().toISOString() };
      dag.lastNodeRuns = (dag.nodes ?? []).map((node) => ({
        dagNodeId: node.id,
        jobId: node.jobId,
        dagRunId: runtime.runKey,
        status: statuses[node.id] ?? 'idle',
        finishedAt: statuses[node.id] === 'failed' || statuses[node.id] === 'skipped' ? new Date().toISOString() : undefined,
      }));
      dagRuntimeStates.delete(dag.id);
    } else if (runtime.nodeIds.every((nodeId) => ['success', 'bypassed'].includes(statuses[nodeId] ?? ''))) {
      dag.lastRun = { ...dag.lastRun, status: 'success', finishedAt: new Date().toISOString() };
      for (const nodeId of runtime.nodeIds) statuses[nodeId] = 'success';
      dag.lastNodeRuns = (dag.nodes ?? []).map((node) => ({
        dagNodeId: node.id,
        jobId: node.jobId,
        dagRunId: runtime.runKey,
        status: statuses[node.id] ?? 'idle',
        finishedAt: new Date().toISOString(),
      }));
      dagRuntimeStates.delete(dag.id);
    }
    return {
      dagId: dag.id,
      dagStatus: dag.status,
      runStatus: dag.lastRun?.status,
      nodes: (dag.nodes ?? []).map((node) => ({
        dagNodeId: node.id,
        jobId: node.jobId,
        jobStatus: jobs.find((job) => job.id === node.jobId)?.status,
        runStatus: statuses[node.id] ?? 'idle',
      })),
    };
  }
  return {
    dagId: dag.id,
    dagStatus: dag.status,
    runStatus: dag.lastRun?.status,
    nodes: (dag.nodes ?? []).map((node) => ({
      dagNodeId: node.id,
      jobId: node.jobId,
      jobStatus: jobs.find((job) => job.id === node.jobId)?.status,
      runStatus: dag.lastNodeRuns?.find((run) => run.dagNodeId === node.id)?.status ?? jobs.find((job) => job.id === node.jobId)?.lastRun?.status ?? 'idle',
    })),
  };
}

function encodeMockLakehouseAssetId(catalog: string, database: string, table: string) {
  const raw = [catalog, database, table].map((value) => value.trim()).join('\x1f');
  let binary = '';
  for (const byte of new TextEncoder().encode(raw)) binary += String.fromCharCode(byte);
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '');
}

function decodeMockLakehouseAssetId(value: string) {
  try {
    const normalized = value.replace(/-/g, '+').replace(/_/g, '/');
    const padded = normalized.padEnd(Math.ceil(normalized.length / 4) * 4, '=');
    const binary = atob(padded);
    const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0));
    const parts = new TextDecoder().decode(bytes).split('\x1f');
    return parts.length === 3 ? parts : null;
  } catch {
    return null;
  }
}

const assets = [
  { id: encodeMockLakehouseAssetId('lakehouse', 'ods', 'orders'), catalog: 'lakehouse', database: 'ods', table: 'orders', path: 'lakehouse.ods.orders', sourceName: '订单 ODS 入湖', sourceModeLabel: '批量入湖', latestWriteAt: '2026-11-11T10:30:00+08:00', latestWriteDisplay: '8 分钟前', rowCountDisplay: '3,284,901', sizeDisplay: '1.8 GB', partitionKeys: ['dt'], partitionDisplay: 'dt（日）', quality: 'healthy' as const, qualityLabel: '正常', relatedTasks: [] },
  { id: encodeMockLakehouseAssetId('lakehouse', 'dws', 'growth_day'), catalog: 'lakehouse', database: 'dws', table: 'growth_day', path: 'lakehouse.dws.growth_day', sourceName: '增长日报汇总', sourceModeLabel: '增量同步', latestWriteAt: '2026-11-11T09:00:00+08:00', latestWriteDisplay: '1 小时前', rowCountDisplay: '82,640', sizeDisplay: '96 MB', partitionKeys: ['dt'], partitionDisplay: 'dt（日）', quality: 'observing' as const, qualityLabel: '观察中', relatedTasks: [] },
  { id: encodeMockLakehouseAssetId('lakehouse', 'ods', 'profile'), catalog: 'lakehouse', database: 'ods', table: 'profile', path: 'lakehouse.ods.profile', sourceName: '用户画像 CDC', sourceModeLabel: 'CDC YAML 入湖', latestWriteAt: '2026-11-11T10:12:00+08:00', latestWriteDisplay: '26 分钟前', rowCountDisplay: '5,801,209', sizeDisplay: '4.2 GB', partitionKeys: [], partitionDisplay: '未分区', quality: 'error' as const, qualityLabel: '异常', relatedTasks: [] },
  { id: encodeMockLakehouseAssetId('lakehouse', 'dwd', 'order_items'), catalog: 'lakehouse', database: 'dwd', table: 'order_items', path: 'lakehouse.dwd.order_items', sourceName: '订单明细 DWD 清洗', sourceModeLabel: '增量同步', latestWriteAt: mockIsoMinutesAgo(126), latestWriteDisplay: '2 小时前', rowCountDisplay: '12,480,320', sizeDisplay: '6.4 GB', partitionKeys: ['dt'], partitionDisplay: 'dt（日）', quality: 'healthy' as const, qualityLabel: '正常', relatedTasks: [] },
  { id: encodeMockLakehouseAssetId('lakehouse', 'dwd', 'refund_order'), catalog: 'lakehouse', database: 'dwd', table: 'refund_order', path: 'lakehouse.dwd.refund_order', sourceName: '订单退款增量同步', sourceModeLabel: '增量同步', latestWriteAt: mockIsoMinutesAgo(168), latestWriteDisplay: '3 小时前', rowCountDisplay: '184,230', sizeDisplay: '140 MB', partitionKeys: ['dt'], partitionDisplay: 'dt（日）', quality: 'healthy' as const, qualityLabel: '正常', relatedTasks: [] },
  { id: encodeMockLakehouseAssetId('lakehouse', 'dwd', 'shipment_order'), catalog: 'lakehouse', database: 'dwd', table: 'shipment_order', path: 'lakehouse.dwd.shipment_order', sourceName: '订单物流全量同步', sourceModeLabel: '全量覆盖', latestWriteAt: mockIsoMinutesAgo(238), latestWriteDisplay: '4 小时前', rowCountDisplay: '742,860', sizeDisplay: '620 MB', partitionKeys: ['dt'], partitionDisplay: 'dt（日）', quality: 'healthy' as const, qualityLabel: '正常', relatedTasks: [] },
  { id: encodeMockLakehouseAssetId('lakehouse', 'dws', 'inventory_day'), catalog: 'lakehouse', database: 'dws', table: 'inventory_day', path: 'lakehouse.dws.inventory_day', sourceName: '库存快照全量同步', sourceModeLabel: '全量覆盖', latestWriteAt: mockIsoMinutesAgo(43), latestWriteDisplay: '43 分钟前', rowCountDisplay: '268,410', sizeDisplay: '310 MB', partitionKeys: ['dt'], partitionDisplay: 'dt（日）', quality: 'healthy' as const, qualityLabel: '正常', relatedTasks: [] },
  { id: encodeMockLakehouseAssetId('lakehouse', 'ods', 'inventory_stock_change'), catalog: 'lakehouse', database: 'ods', table: 'inventory_stock_change', path: 'lakehouse.ods.inventory_stock_change', sourceName: '库存变更 CDC 入湖', sourceModeLabel: 'CDC 实时', latestWriteAt: mockIsoMinutesAgo(310), latestWriteDisplay: '5 小时前', rowCountDisplay: '6,742,180', sizeDisplay: '3.1 GB', partitionKeys: ['dt'], partitionDisplay: 'dt（日）', quality: 'observing' as const, qualityLabel: '观察中', relatedTasks: [] },
  { id: encodeMockLakehouseAssetId('lakehouse', 'dwd', 'user_profile'), catalog: 'lakehouse', database: 'dwd', table: 'user_profile', path: 'lakehouse.dwd.user_profile', sourceName: '用户资料增量同步', sourceModeLabel: '增量同步', latestWriteAt: mockIsoMinutesAgo(71), latestWriteDisplay: '1 小时前', rowCountDisplay: '4,920,610', sizeDisplay: '2.6 GB', partitionKeys: ['dt'], partitionDisplay: 'dt（日）', quality: 'healthy' as const, qualityLabel: '正常', relatedTasks: [] },
  { id: encodeMockLakehouseAssetId('lakehouse', 'dws', 'user_behavior_day'), catalog: 'lakehouse', database: 'dws', table: 'user_behavior_day', path: 'lakehouse.dws.user_behavior_day', sourceName: '用户行为日报汇总', sourceModeLabel: '增量同步', latestWriteAt: mockIsoMinutesAgo(560), latestWriteDisplay: '9 小时前', rowCountDisplay: '920,340', sizeDisplay: '480 MB', partitionKeys: ['dt'], partitionDisplay: 'dt（日）', quality: 'healthy' as const, qualityLabel: '正常', relatedTasks: [] },
  { id: encodeMockLakehouseAssetId('lakehouse', 'dws', 'channel_day'), catalog: 'lakehouse', database: 'dws', table: 'channel_day', path: 'lakehouse.dws.channel_day', sourceName: '渠道日报汇总', sourceModeLabel: '全量覆盖', latestWriteAt: mockIsoMinutesAgo(94), latestWriteDisplay: '1 小时前', rowCountDisplay: '86,420', sizeDisplay: '72 MB', partitionKeys: ['dt'], partitionDisplay: 'dt（日）', quality: 'healthy' as const, qualityLabel: '正常', relatedTasks: [] },
  { id: encodeMockLakehouseAssetId('lakehouse', 'ads', 'payment_reconcile'), catalog: 'lakehouse', database: 'ads', table: 'payment_reconcile', path: 'lakehouse.ads.payment_reconcile', sourceName: '订单支付对账', sourceModeLabel: '增量同步', latestWriteAt: mockIsoMinutesAgo(28), latestWriteDisplay: '28 分钟前', rowCountDisplay: '48,210', sizeDisplay: '38 MB', partitionKeys: ['dt'], partitionDisplay: 'dt（日）', quality: 'error' as const, qualityLabel: '异常', relatedTasks: [] },
  { id: encodeMockLakehouseAssetId('lakehouse', 'dws', 'channel_roi_day'), catalog: 'lakehouse', database: 'dws', table: 'channel_roi_day', path: 'lakehouse.dws.channel_roi_day', sourceName: '渠道投放 ROI 汇总', sourceModeLabel: '增量同步', latestWriteAt: mockIsoMinutesAgo(760), latestWriteDisplay: '12 小时前', rowCountDisplay: '5,860', sizeDisplay: '6 MB', partitionKeys: ['dt'], partitionDisplay: 'dt（日）', quality: 'observing' as const, qualityLabel: '观察中', relatedTasks: [] },
];

let sensors: BackfillSensorSummary[] = [
  buildSensor('sensor-orders', '订单历史窗口感知', 'lakehouse', 'ods', 'orders', 'active', '订单 ODS 入湖'),
  buildSensor('sensor-growth', '增长日报补数感知', 'lakehouse', 'dws', 'growth_day', 'paused', '增长日报汇总'),
];

let batches: ManualBackfillBatch[] = [
  { id: 'batch-orders-1110', targetType: 'job', targetId: 'job-orders-ods', targetName: '订单 ODS 入湖', targetLabel: '同步任务', rangeLabel: '2026-11-08 至 2026-11-10', granularity: 'day', concurrency: 2, instanceCount: 3, completedCount: 3, successCount: 3, status: 'success', submittedBy: 'admin', submittedAt: '2026-11-10T12:00:00+08:00', finishedAt: '2026-11-10T12:24:00+08:00' },
  { id: 'batch-growth-1111', targetType: 'dag', targetId: 'dag-orders-day', targetName: '订单日批编排', targetLabel: 'DAG', rangeLabel: '2026-11-11', granularity: 'day', concurrency: 1, instanceCount: 1, completedCount: 0, queuedCount: 1, status: 'queued', submittedBy: 'admin', submittedAt: '2026-11-11T10:40:00+08:00' },
];

const batchValues = new Map<string, string[]>([
  ['batch-orders-1110', ['2026-11-08', '2026-11-09', '2026-11-10']],
  ['batch-growth-1111', ['2026-11-11']],
]);

const tenants: TenantSummary[] = [
  { id: 'tenant-growth', code: 'growth', name: '增长业务部', description: '增长指标和实验平台', builtIn: false, memberCount: 4, sourceCount: 2, jobCount: jobs.filter((job) => job.tenantId === 'tenant-growth').length },
  { id: 'tenant-retail', code: 'retail', name: '零售业务部', description: '零售数据链路', builtIn: false, memberCount: 3, sourceCount: 1, jobCount: 5 },
];

const permissionGroups: PermissionGroup[] = [
  {
    id: 'perm-group-growth-analyst',
    tenantId: 'tenant-growth',
    name: '增长分析只读',
    description: '增长团队查询 ODS 和 DWS 数据',
    rules: [
      { id: 'rule-growth-ods', database: 'ods', table: '*', actions: ['select'], columns: [{ name: 'email', mask: "substr(email, 1, 2) || '***'", maskEnvironment: { user: 'growth-analyst' } }] },
      { id: 'rule-growth-dws', database: 'dws', table: 'growth_day', actions: ['select'] },
    ],
    memberCount: 1,
    createdAt: '2026-10-12T10:00:00+08:00',
    updatedAt: '2026-11-10T15:30:00+08:00',
  },
  {
    id: 'perm-group-growth-operator',
    tenantId: 'tenant-growth',
    name: '增长任务运维',
    description: '允许写入和维护增长数据表',
    rules: [
      { id: 'rule-growth-operator-ods', database: 'ods', table: '*', actions: ['select', 'insert'] },
      { id: 'rule-growth-operator-dws', database: 'dws', table: 'growth_day', actions: ['select', 'insert', 'update'] },
    ],
    memberCount: 1,
    createdAt: '2026-10-15T10:00:00+08:00',
    updatedAt: '2026-11-11T09:30:00+08:00',
  },
  {
    id: 'perm-group-retail-reader',
    tenantId: 'tenant-retail',
    name: '零售数据查看',
    description: '零售业务只读访问订单表',
    rules: [{ id: 'rule-retail-orders', database: 'ods', table: 'orders', actions: ['select'] }],
    memberCount: 1,
    createdAt: '2026-10-20T10:00:00+08:00',
    updatedAt: '2026-11-09T16:00:00+08:00',
  },
];

const amoroCatalog = {
  catalog: 'lakehouse',
  databases: [
    { name: 'ods', tables: ['orders', 'order_items', 'profile'] },
    { name: 'dws', tables: ['growth_day'] },
    { name: 'ads', tables: ['growth_report', 'order_metrics'] },
  ],
};

let amoroGroups: AmoroOptimizerGroup[] = [
  { id: 'amoro-group-growth', tenantId: 'tenant-growth', name: '增长明细优化组', description: '负责增长域 ODS 与 DWS 表的文件合并和重写', status: 'running', bindingCount: 4, optimizerCount: 2, lastRunAt: '2026-11-23T09:42:00+08:00', nextRunAt: '2026-11-23T10:00:00+08:00', createdAt: '2026-10-18T09:00:00+08:00', updatedAt: '2026-11-23T09:42:00+08:00' },
  { id: 'amoro-group-ads', tenantId: 'tenant-growth', name: '广告报表优化组', description: '保障广告报表查询性能和小文件数量', status: 'degraded', bindingCount: 2, optimizerCount: 1, lastRunAt: '2026-11-23T09:20:00+08:00', nextRunAt: '2026-11-23T10:20:00+08:00', createdAt: '2026-10-21T14:30:00+08:00', updatedAt: '2026-11-23T09:20:00+08:00' },
  { id: 'amoro-group-retail', tenantId: 'tenant-retail', name: '零售数据治理', description: '零售业务表按日执行 Major Compaction', status: 'paused', bindingCount: 1, optimizerCount: 1, lastRunAt: '2026-11-22T18:30:00+08:00', nextRunAt: undefined, createdAt: '2026-10-28T11:00:00+08:00', updatedAt: '2026-11-22T18:30:00+08:00' },
];

let amoroBindings: AmoroOptimizerBinding[] = [
  { id: 'amoro-binding-1', groupId: 'amoro-group-growth', scope: 'database', catalog: 'lakehouse', database: 'ods', displayName: 'lakehouse.ods', status: 'active', createdAt: '2026-10-18T09:10:00+08:00' },
  { id: 'amoro-binding-2', groupId: 'amoro-group-growth', scope: 'table', catalog: 'lakehouse', database: 'dws', table: 'growth_day', displayName: 'lakehouse.dws.growth_day', status: 'active', createdAt: '2026-10-18T09:12:00+08:00' },
  { id: 'amoro-binding-3', groupId: 'amoro-group-growth', scope: 'table', catalog: 'lakehouse', database: 'ods', table: 'orders', displayName: 'lakehouse.ods.orders', status: 'active', createdAt: '2026-10-20T10:00:00+08:00' },
  { id: 'amoro-binding-4', groupId: 'amoro-group-growth', scope: 'table', catalog: 'lakehouse', database: 'ods', table: 'order_items', displayName: 'lakehouse.ods.order_items', status: 'paused', createdAt: '2026-10-20T10:20:00+08:00' },
  { id: 'amoro-binding-5', groupId: 'amoro-group-ads', scope: 'table', catalog: 'lakehouse', database: 'ads', table: 'growth_report', displayName: 'lakehouse.ads.growth_report', status: 'active', createdAt: '2026-10-21T14:40:00+08:00' },
  { id: 'amoro-binding-6', groupId: 'amoro-group-ads', scope: 'table', catalog: 'lakehouse', database: 'ads', table: 'order_metrics', displayName: 'lakehouse.ads.order_metrics', status: 'active', createdAt: '2026-10-21T14:42:00+08:00' },
  { id: 'amoro-binding-7', groupId: 'amoro-group-retail', scope: 'database', catalog: 'lakehouse', database: 'retail', displayName: 'lakehouse.retail', status: 'paused', createdAt: '2026-10-28T11:10:00+08:00' },
];

let amoroTasks: AmoroOptimizerTask[] = [
  { id: 'amoro-task-orders-minor', groupId: 'amoro-group-growth', groupName: '增长明细优化组', catalog: 'lakehouse', database: 'ods', table: 'orders', type: 'minor_compaction', status: 'running', schedule: '每 30 分钟', lastRunAt: '2026-11-23T09:42:00+08:00', nextRunAt: '2026-11-23T10:12:00+08:00', lastDurationMs: 182000, lastMessage: '正在合并 38 个增量文件', runCount: 218, updatedAt: '2026-11-23T09:43:00+08:00' },
  { id: 'amoro-task-growth-major', groupId: 'amoro-group-growth', groupName: '增长明细优化组', catalog: 'lakehouse', database: 'dws', table: 'growth_day', type: 'major_compaction', status: 'success', schedule: '每天 03:00', lastRunAt: '2026-11-23T03:00:00+08:00', nextRunAt: '2026-11-24T03:00:00+08:00', lastDurationMs: 642000, lastMessage: '已完成 1,240 个数据文件重写', runCount: 32, updatedAt: '2026-11-23T03:12:00+08:00' },
  { id: 'amoro-task-growth-rewrite', groupId: 'amoro-group-growth', groupName: '增长明细优化组', catalog: 'lakehouse', database: 'ods', table: 'order_items', type: 'rewrite', status: 'queued', schedule: '每天 04:00', nextRunAt: '2026-11-24T04:00:00+08:00', runCount: 17, updatedAt: '2026-11-23T09:00:00+08:00' },
  { id: 'amoro-task-ads-major', groupId: 'amoro-group-ads', groupName: '广告报表优化组', catalog: 'lakehouse', database: 'ads', table: 'growth_report', type: 'major_compaction', status: 'failed', schedule: '每天 02:00', lastRunAt: '2026-11-23T02:00:00+08:00', nextRunAt: '2026-11-24T02:00:00+08:00', lastDurationMs: 93000, lastMessage: '目标表存在 2 个不可读数据文件', runCount: 14, updatedAt: '2026-11-23T02:02:00+08:00' },
  { id: 'amoro-task-ads-rewrite', groupId: 'amoro-group-ads', groupName: '广告报表优化组', catalog: 'lakehouse', database: 'ads', table: 'order_metrics', type: 'rewrite', status: 'success', schedule: '每 6 小时', lastRunAt: '2026-11-23T06:00:00+08:00', nextRunAt: '2026-11-23T12:00:00+08:00', lastDurationMs: 338000, lastMessage: '已完成分区重写', runCount: 47, updatedAt: '2026-11-23T06:06:00+08:00' },
  { id: 'amoro-task-retail-major', groupId: 'amoro-group-retail', groupName: '零售数据治理', catalog: 'lakehouse', database: 'retail', table: 'orders', type: 'major_compaction', status: 'paused', schedule: '每天 01:00', lastRunAt: '2026-11-22T01:00:00+08:00', runCount: 8, updatedAt: '2026-11-22T01:04:00+08:00' },
];

let amoroRuns: AmoroOptimizerRun[] = [
  { id: 'amoro-run-1', taskId: 'amoro-task-orders-minor', groupId: 'amoro-group-growth', status: 'running', startedAt: '2026-11-23T09:42:00+08:00', summary: '正在合并 38 个增量文件', inputFiles: 38, outputFiles: 11 },
  { id: 'amoro-run-2', taskId: 'amoro-task-growth-major', groupId: 'amoro-group-growth', status: 'success', startedAt: '2026-11-23T03:00:00+08:00', finishedAt: '2026-11-23T03:10:42+08:00', durationMs: 642000, summary: '已完成 1,240 个数据文件重写', inputFiles: 1240, outputFiles: 86 },
  { id: 'amoro-run-3', taskId: 'amoro-task-ads-major', groupId: 'amoro-group-ads', status: 'failed', startedAt: '2026-11-23T02:00:00+08:00', finishedAt: '2026-11-23T02:01:33+08:00', durationMs: 93000, summary: '目标表存在 2 个不可读数据文件', inputFiles: 188, outputFiles: 0 },
  { id: 'amoro-run-4', taskId: 'amoro-task-ads-rewrite', groupId: 'amoro-group-ads', status: 'success', startedAt: '2026-11-23T06:00:00+08:00', finishedAt: '2026-11-23T06:05:38+08:00', durationMs: 338000, summary: '已完成分区重写', inputFiles: 420, outputFiles: 34 },
  { id: 'amoro-run-5', taskId: 'amoro-task-retail-major', groupId: 'amoro-group-retail', status: 'paused', startedAt: '2026-11-22T01:00:00+08:00', finishedAt: '2026-11-22T01:04:00+08:00', durationMs: 240000, summary: '任务已暂停', inputFiles: 0, outputFiles: 0 },
];

let amoroAudits: AmoroOptimizerAudit[] = [
  { id: 'amoro-audit-1', groupId: 'amoro-group-growth', taskId: 'amoro-task-orders-minor', action: '启动优化任务', resourceType: 'optimizer_run', resourceId: 'amoro-run-1', operator: 'growth-operator', status: 'success', detail: '手动触发 orders Minor Compaction', createdAt: '2026-11-23T09:42:00+08:00' },
  { id: 'amoro-audit-2', groupId: 'amoro-group-ads', taskId: 'amoro-task-ads-major', action: '任务失败', resourceType: 'optimizer_run', resourceId: 'amoro-run-3', operator: 'optimizer-worker', status: 'failed', detail: '目标表存在 2 个不可读数据文件', createdAt: '2026-11-23T02:01:33+08:00' },
  { id: 'amoro-audit-3', groupId: 'amoro-group-growth', action: '新增绑定', resourceType: 'optimizer_binding', resourceId: 'amoro-binding-3', operator: 'admin', status: 'success', detail: '绑定 lakehouse.ods.orders', createdAt: '2026-11-20T10:00:00+08:00' },
  { id: 'amoro-audit-4', groupId: 'amoro-group-retail', action: '暂停优化组', resourceType: 'optimizer_group', resourceId: 'amoro-group-retail', operator: 'admin', status: 'success', detail: '零售数据治理进入暂停状态', createdAt: '2026-11-22T18:30:00+08:00' },
];

const users: ManagedUser[] = [
  { id: 'user-admin', username: 'admin', displayName: '平台管理员', globalRole: 'super_admin', sessionNeverExpires: true, createdAt: '2026-01-01T09:00:00+08:00', lastLoginAt: '2026-11-11T09:01:00+08:00', memberships: tenants.map((tenant) => ({ tenantId: tenant.id, tenantCode: tenant.code, tenantName: tenant.name, role: 'admin' as const })), permissionGroupIds: permissionGroups.map((group) => group.id) },
  { id: 'user-growth', username: 'growth-operator', displayName: '增长运营', globalRole: 'user', sessionNeverExpires: false, createdAt: '2026-02-12T09:00:00+08:00', lastLoginAt: '2026-11-10T18:20:00+08:00', memberships: [{ tenantId: 'tenant-growth', tenantCode: 'growth', tenantName: '增长业务部', role: 'admin' }], permissionGroupIds: ['perm-group-growth-operator'] },
  { id: 'user-retail', username: 'retail-viewer', displayName: '零售观察员', globalRole: 'user', sessionNeverExpires: false, createdAt: '2026-03-20T09:00:00+08:00', lastLoginAt: '2026-11-09T16:00:00+08:00', memberships: [{ tenantId: 'tenant-retail', tenantCode: 'retail', tenantName: '零售业务部', role: 'member' }], permissionGroupIds: ['perm-group-retail-reader'] },
];

const audits: OperationAudit[] = Array.from({ length: 28 }, (_, index) => ({
  id: `audit-${index + 1}`,
  tenantId: 'tenant-growth',
  tenantCode: 'growth',
  tenantName: '增长业务部',
  resourceScope: 'tenant_private',
  userId: index % 3 === 0 ? 'user-admin' : 'user-growth',
  username: index % 3 === 0 ? 'admin' : 'growth-operator',
  displayName: index % 3 === 0 ? '平台管理员' : '增长运营',
  globalRole: index % 3 === 0 ? 'super_admin' : 'user',
  method: index % 4 === 0 ? 'POST' : 'GET',
  path: index % 4 === 0 ? '/api/v1/jobs/job-orders-ods/release' : '/api/v1/jobs/page',
  route: index % 4 === 0 ? '/jobs/:id/release' : '/jobs/page',
  action: index % 4 === 0 ? 'release_job' : 'list_jobs',
  resourceType: index % 4 === 0 ? 'job' : 'job',
  resourceId: index % 4 === 0 ? 'job-orders-ods' : '',
  queryJson: index % 4 === 0 ? '{}' : '{"page":1}',
  requestJson: index % 4 === 0 ? '{"version":"v12"}' : '{}',
  statusCode: index === 7 ? 500 : 200,
  success: index !== 7,
  error: index === 7 ? 'Flink deployment is not ready' : undefined,
  clientIp: '198.51.100.46',
  userAgent: 'Mozilla/5.0 (Vben Demo)',
  latencyMs: 20 + index * 7,
  createdAt: new Date(Date.now() - index * 18 * 60_000).toISOString(),
}));

function buildMockLineageFromJobs(): LineageMap {
  const nodesById = new Map<string, LineageNode>();
  const edges: LineageEdge[] = [];

  function ensureNode(ref: {
    id: string;
    label: string;
    fullName: string;
    catalog?: string;
    database: string;
    table: string;
    kind: 'lakehouse' | 'external';
    sourceId?: string;
  }) {
    if (nodesById.has(ref.id)) return nodesById.get(ref.id)!;
    const node: LineageNode = {
      ...ref,
      status: 'normal',
      upstream: 0,
      downstream: 0,
      searchText: [ref.fullName, ref.label, ref.sourceId].filter(Boolean).join(' ').toLowerCase(),
    };
    nodesById.set(ref.id, node);
    return node;
  }

  function sourceRef(job: SyncJob) {
    const lakehouse = job.sourceId === '__lakehouse__' || job.sourceCatalog === 'lakehouse';
    const catalog = lakehouse ? (job.sourceCatalog || 'lakehouse') : (job.sourceCatalog || job.sourceId || 'source');
    const database = job.sourceDatabase || 'default';
    const table = job.sourceTable || '*';
    const fullName = [catalog, database, table].filter(Boolean).join('.');
    return {
      id: `lineage:${lakehouse ? 'lakehouse' : 'external'}:${fullName}`,
      label: table,
      fullName,
      catalog,
      database,
      table,
      kind: lakehouse ? 'lakehouse' as const : 'external' as const,
      sourceId: lakehouse ? job.sourceId : job.sourceId,
    };
  }

  function targetRef(job: SyncJob) {
    const lakehouse = job.targetSourceId === '__lakehouse__' || job.targetSourceId === 'lakehouse';
    const catalog = lakehouse ? (job.targetCatalog || 'lakehouse') : (job.targetSourceId || 'external');
    const database = job.targetDatabase || 'default';
    const table = job.targetTable || '*';
    const fullName = [catalog, database, table].filter(Boolean).join('.');
    return {
      id: `lineage:${lakehouse ? 'lakehouse' : 'external'}:${fullName}`,
      label: table,
      fullName,
      catalog,
      database,
      table,
      kind: lakehouse ? 'lakehouse' as const : 'external' as const,
      sourceId: lakehouse ? job.targetSourceId : job.targetSourceId,
    };
  }

  for (const job of jobs) {
    const source = ensureNode(sourceRef(job));
    const target = ensureNode(targetRef(job));
    source.downstream += 1;
    target.upstream += 1;
    const failed = job.lastRun?.status === 'failed';
    if (failed) target.status = 'failed';
    edges.push({
      id: `lineage-edge:${job.id}`,
      source: source.id,
      target: target.id,
      label: job.name,
      jobId: job.id,
      jobName: job.name,
      tenantId: job.tenantId,
      lineageType: source.kind === 'external' && target.kind === 'lakehouse'
        ? 'ingest'
        : source.kind === 'lakehouse' && target.kind === 'external'
          ? 'export'
          : source.kind === 'lakehouse' && target.kind === 'lakehouse'
            ? 'model'
            : 'external',
      status: failed ? 'failed' : 'normal',
      lastRunStatus: job.lastRun?.status,
      errorSummary: job.lastRun?.errorSummary,
      updatedAt: job.updatedAt || job.createdAt || new Date().toISOString(),
    });
  }

  // A failed upstream task marks its reachable downstream edges as impacted,
  // matching the lineage status propagation in the legacy mock.
  const failedTargets = new Set(edges.filter((edge) => edge.status === 'failed').map((edge) => edge.target));
  for (const edge of edges) {
    if (edge.status === 'normal' && failedTargets.has(edge.source)) edge.status = 'impacted';
  }
  return {
    nodes: [...nodesById.values()],
    edges,
    stats: {
      nodeCount: nodesById.size,
      edgeCount: edges.length,
      failedEdgeCount: edges.filter((edge) => edge.status === 'failed').length,
      impactedEdgeCount: edges.filter((edge) => edge.status === 'impacted').length,
      tenantCount: new Set(jobs.map((job) => job.tenantId).filter(Boolean)).size || 1,
    },
  };
}

function buildJob(id: string, name: string, database: string, table: string, status: SyncJob['status'], runStatus: JobRunStatus | undefined, syncMode: SyncJob['syncMode']): SyncJob {
  return {
    id, name, jobType: 'sql_sync', targetSourceId: '__lakehouse__', sourceId: 'src-orders-mysql', sourceTableId: `${database}.${table}`, sourceCatalog: 'mysql', sourceDatabase: database, sourceTable: table, targetCatalog: 'lakehouse', targetDatabase: database, targetTable: table, syncMode, status, schedule: { enabled: syncMode !== 'cdc', cron: syncMode !== 'cdc' ? '0 0 * * * ?' : '' }, resources: { jobManagerCpu: '500m', jobManagerMemory: '1024m', taskManagerCpu: '1', taskManagerMemory: '2048m', taskManagerReplicas: 2, parallelism: 2 }, clickHouseSink: { columnsSql: '' }, incremental: { enabled: syncMode === 'incremental', conditions: syncMode === 'incremental' ? [{ field: 'updated_at' }] : [] }, lastRun: runStatus ? { id: `${id}-run`, status: runStatus, triggeredAt: '2026-11-11T10:00:00+08:00', startedAt: '2026-11-11T10:01:00+08:00', finishedAt: runStatus === 'success' ? '2026-11-11T10:08:00+08:00' : undefined } : undefined, createdAt: '2026-10-01T09:00:00+08:00', updatedAt: '2026-11-11T10:00:00+08:00',
  };
}

function mockIsoMinutesAgo(minutesAgo: number) {
  return new Date(Date.now() - minutesAgo * 60_000).toISOString();
}

function buildMockRun(id: string, status: JobRunStatus, triggeredMinutesAgo: number, durationMinutes: number, errorSummary?: string): NonNullable<SyncJob['lastRun']> {
  const triggeredAt = new Date(Date.now() - triggeredMinutesAgo * 60_000);
  const startedAt = new Date(triggeredAt.getTime() + 60_000);
  const finishedAt = status === 'success' || status === 'failed'
    ? new Date(startedAt.getTime() + durationMinutes * 60_000)
    : undefined;
  return {
    id: `${id}-run`,
    status,
    triggeredAt: triggeredAt.toISOString(),
    startedAt: startedAt.toISOString(),
    finishedAt: finishedAt?.toISOString(),
    errorSummary,
  };
}

function buildRecentJob(
  id: string,
  name: string,
  database: string,
  table: string,
  status: SyncJob['status'],
  runStatus: JobRunStatus | undefined,
  syncMode: SyncJob['syncMode'],
  options: {
    lastRun?: NonNullable<SyncJob['lastRun']>;
    source?: Partial<Pick<SyncJob, 'sourceId' | 'sourceTableId' | 'sourceCatalog' | 'sourceDatabase' | 'sourceTable'>>;
    schedule?: SyncJob['schedule'];
    updatedAt?: string;
  } = {},
): SyncJob {
  const base = buildJob(id, name, database, table, status, runStatus, syncMode);
  const lastRun = options.lastRun ?? base.lastRun;
  return {
    ...base,
    ...options.source,
    ...(options.schedule ? { schedule: options.schedule } : {}),
    lastRun,
    updatedAt: options.updatedAt ?? lastRun?.finishedAt ?? lastRun?.startedAt ?? lastRun?.triggeredAt ?? base.updatedAt,
  };
}

function mockDateKey(date: Date) {
  const pad = (part: number) => String(part).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

function mockSeededFraction(value: string) {
  let hash = 2166136261;
  for (let index = 0; index < value.length; index += 1) {
    hash ^= value.charCodeAt(index);
    hash = Math.imul(hash, 16777619);
  }
  hash += hash << 13;
  hash ^= hash >>> 7;
  hash += hash << 3;
  hash ^= hash >>> 17;
  hash += hash << 5;
  return (hash >>> 0) / 4294967296;
}

function buildArtifactResources(job: SyncJob): ArtifactResources {
  const baseName = job.id;
  return {
    namespace: 'lakehouse-platform',
    baseName,
    configMapName: `${baseName}-artifacts`,
    flinkDeploymentName: baseName,
    cronJobName: `${baseName}-scheduler`,
    jobManagerPodPrefix: `${baseName}-jm`,
    taskManagerPodPrefix: `${baseName}-tm`,
    labelSelector: `app.kubernetes.io/part-of=lakehouse-platform,lakehouse-platform/job-id=${job.id}`,
  };
}

function buildArtifactPreview(job: SyncJob): ArtifactPreview {
  const sourcePath = [job.sourceCatalog, job.sourceDatabase, job.sourceTable]
    .filter(Boolean)
    .join('.') || 'source.table';
  const targetPath = [job.targetCatalog, job.targetDatabase, job.targetTable]
    .filter(Boolean)
    .join('.') || 'lakehouse.default.target';
  const resources = job.resources;
  const metrics = job.componentMetricsEnabled
    ? '    metrics.reporters: prom\n    metrics.reporter.prom.factory.class: org.apache.flink.metrics.prometheus.PrometheusReporterFactory\n    metrics.reporter.prom.port: "9249"\n'
    : '';
  const schedule = job.schedule?.enabled
    ? `\n  schedule: "${job.schedule.cron}"\n  suspend: false`
    : '\n  schedule: "0 0 * * *"\n  suspend: true';
  const incrementalWhere = buildMockIncrementalWhere(job);
  const generatedSql = job.jobType === 'cdc_yaml'
    ? buildCdcPipelineYaml(job)
    : `INSERT INTO ${targetPath}\nSELECT *\nFROM ${sourcePath}${incrementalWhere ? `\n${incrementalWhere}` : ''};`;
  const sql = job.sqlOverride?.trim() || generatedSql;
  const generatedFlinkDeploymentYaml = `apiVersion: flink.apache.org/v1beta1\nkind: FlinkDeployment\nmetadata:\n  name: ${job.id}\nspec:\n  image: flink:1.18\n  flinkVersion: v1_18\n  flinkConfiguration:\n${metrics}    taskmanager.numberOfTaskSlots: ${resources?.taskManagerReplicas ?? 1}\n    parallelism.default: ${resources?.parallelism ?? 1}\n    table.exec.resource.default-parallelism: ${resources?.parallelism ?? 1}\n    execution.checkpointing.interval: ${String((job.cdcYaml as any)?.checkpointInterval ?? '60s')}\n  jobManager:\n    resource:\n      cpu: ${resources?.jobManagerCpu ?? '500m'}\n      memory: ${resources?.jobManagerMemory ?? '1024m'}\n    replicas: 1\n  taskManager:\n    resource:\n      cpu: ${resources?.taskManagerCpu ?? '1'}\n      memory: ${resources?.taskManagerMemory ?? '2048m'}\n    replicas: ${resources?.taskManagerReplicas ?? 1}\n  job:\n    state: running\n    parallelism: ${resources?.parallelism ?? 1}\n    upgradeMode: ${String((job.cdcYaml as any)?.upgradeMode ?? 'savepoint')}`;
  const generatedCronJobYaml = job.jobType === 'cdc_yaml'
    ? '# CDC YAML tasks run as a long-lived FlinkDeployment; CronJob disabled.'
    : job.jobType === 'acceleration'
      ? '# Acceleration tasks require ClickHouse preparation before each run; CronJob disabled.'
      : `apiVersion: batch/v1\nkind: CronJob\nmetadata:\n  name: ${job.id}-scheduler\nspec:${schedule}`;
  const useCronOverride = job.jobType !== 'cdc_yaml' &&
    job.jobType !== 'acceleration' &&
    Boolean(job.schedule?.enabled);
  return {
    sql,
    flinkDeploymentYaml: job.flinkDeploymentOverride?.trim() || generatedFlinkDeploymentYaml,
    cronJobYaml: useCronOverride && job.cronJobOverride?.trim()
      ? job.cronJobOverride.trim()
      : generatedCronJobYaml,
    resources: buildArtifactResources(job),
  };
}

function buildMockIncrementalWhere(job: SyncJob) {
  if (job.syncMode !== 'incremental' || !job.incremental?.enabled) return '';
  const conditions = (job.incremental.conditions ?? [])
    .map((condition, index) => ({
      field: String(condition.field ?? '').trim(),
      logic: index === 0 ? '' : condition.logic === 'OR' ? 'OR ' : 'AND ',
    }))
    .filter((condition) => condition.field);
  if (!conditions.length) return '';
  const lines = conditions.map((condition) => {
    const field = `\`${condition.field.replace(/`/g, '')}\``;
    return `  ${condition.logic}(${field} >= TIMESTAMP '\${WINDOW_START}' AND ${field} < TIMESTAMP '\${WINDOW_END}')`;
  });
  return `WHERE (\n${lines.join('\n')}\n)`;
}

function buildCdcPipelineYaml(job: SyncJob) {
  const cdcYaml = (job.cdcYaml ?? {}) as Record<string, any>;
  const sourceType = job.sourceCatalog || sources.find((source) => source.id === job.sourceId)?.type || 'mysql';
  const sourceDatabase = job.sourceDatabase || 'default';
  const sourceCandidates = usableSourceTables[job.sourceId ?? ''] ?? [];
  const sourceTables = Array.isArray(cdcYaml.sourceTableIds)
    ? cdcYaml.sourceTableIds
        .map((id: unknown) => sourceCandidates.find((table) => table.id === String(id)))
        .filter(Boolean)
    : [];
  const sourceNames = sourceTables.map((table) => table!.tableName).filter(Boolean);
  const sourceTable = job.sourceTable || '*';
  const captureScope = cdcYaml.captureScope === 'database' || sourceTable === '*' ? 'database' : 'table';
  const sourceSelector = captureScope === 'database'
    ? `${sourceDatabase}.\\.*`
    : sourceNames.length > 1
      ? `${sourceDatabase}.(${sourceNames.map(escapeCdcRegex).join('|')})`
      : `${sourceDatabase}.${sourceNames[0] || sourceTable}`;
  const targetDatabase = job.targetDatabase || 'default_database';
  const targetTable = sourceNames.length === 1 && job.targetTable && job.targetTable !== '*' ? job.targetTable : '<>';
  const targetType = job.targetSourceId === '__lakehouse__' ? 'iceberg' : 'mongodb';
  const startupMode = String(job.cdc?.startupMode ?? cdcYaml.startupMode ?? 'initial');
  const sourceLines = sourceType === 'mongodb'
    ? [
        'source:',
        '  type: mongodb',
        `  database: ${sourceDatabase}`,
        `  collections: "${sourceSelector}"`,
        `  scan.startup.mode: "${startupMode}"`,
      ]
    : [
        'source:',
        '  type: mysql',
        `  tables: "${sourceSelector}"`,
        `  scan.startup.mode: "${startupMode}"`,
      ];
  if (startupMode === 'timestamp' && String(job.cdc?.startupTimestampMillis ?? cdcYaml.startupTimestampMillis ?? '').trim()) {
    sourceLines.push(`  scan.startup.timestamp-millis: "${String(job.cdc?.startupTimestampMillis ?? cdcYaml.startupTimestampMillis).trim()}"`);
  }
  if (startupMode === 'specific-offset') {
    const file = String(job.cdc?.startupOffsetFile ?? cdcYaml.startupOffsetFile ?? '').trim();
    const pos = String(job.cdc?.startupOffsetPos ?? cdcYaml.startupOffsetPos ?? '').trim();
    if (file) sourceLines.push(`  scan.startup.specific-offset.file: "${file}"`);
    if (pos) sourceLines.push(`  scan.startup.specific-offset.pos: "${pos}"`);
  }
  if (sourceType !== 'mongodb') {
    const serverId = String(job.cdc?.serverId ?? cdcYaml.serverId ?? '').trim();
    if (serverId) sourceLines.push(`  server-id: "${serverId}"`);
    sourceLines.push(`  server-time-zone: "${String(job.cdc?.serverTimeZone ?? cdcYaml.serverTimeZone ?? 'Asia/Shanghai')}"`);
  }
  const sinkLines = targetType === 'iceberg'
    ? [
        'sink:',
        '  type: iceberg',
        `  catalog: ${job.targetCatalog || 'lakehouse'}`,
        `  database: ${targetDatabase}`,
        `  table.properties.format-version: "${String(cdcYaml.icebergFormatVersion ?? '2')}"`,
      ]
    : ['sink:', '  type: mongodb', `  database: ${targetDatabase}`];
  const routeLines = [
    'route:',
    `  - source-table: "${sourceSelector}"`,
    `    sink-table: "${targetDatabase}.${targetTable}"`,
  ];
  if (captureScope === 'database') routeLines.push('    replace-symbol: "<>"');
  const configuredRules = Array.isArray(cdcYaml.tableTransforms) ? cdcYaml.tableTransforms : [];
  const transformBody = (configuredRules.length > 0 ? configuredRules : [{ sourceTableId: '', sourceSelector }])
    .map((rule: any) => {
      const tableId = String(rule?.sourceTableId ?? sourceTable);
      const tableName = tableId.includes('.') ? tableId.split('.').slice(-1)[0] : tableId;
      const expressions = Array.isArray(rule?.partitionExpressions)
        ? rule.partitionExpressions
            .map((item: any) => `${String(item?.expression ?? '').trim()} AS ${String(item?.field ?? '').trim()}`)
            .filter((item: string) => item !== ' AS ')
        : [];
      const projection = ['*', ...expressions].join(', ');
      const lines = [`  - source-table: "${rule?.sourceSelector || `${sourceDatabase}.${tableName}`}"`, `    projection: "${projection.replace(/"/g, '\\"')}"`];
      if (Array.isArray(rule?.primaryKeys) && rule.primaryKeys.length) lines.push(`    primary-keys: "${rule.primaryKeys.join(', ')}"`);
      if (Array.isArray(rule?.partitionKeys) && rule.partitionKeys.length) lines.push(`    partition-keys: "${rule.partitionKeys.join(', ')}"`);
      if (String(rule?.filter ?? '').trim()) lines.push(`    filter: "${String(rule.filter).replace(/"/g, '\\"')}"`);
      return lines.join('\n');
    })
    .join('\n');
  const transformLines = targetType === 'iceberg' ? ['transform:', transformBody] : [];
  return [
    ...sourceLines,
    ...sinkLines,
    ...transformLines,
    ...routeLines,
    'pipeline:',
    `  name: "${job.name || job.id}"`,
    `  schema.change.behavior: "${String(cdcYaml.schemaEvolution ?? 'lenient')}"`,
    `  parallelism: ${Math.max(1, Number(job.resources?.parallelism ?? 1))}`,
  ].join('\n');
}

function escapeCdcRegex(value: string) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
}

function buildSensor(id: string, name: string, catalog: string, database: string, table: string, status: BackfillSensorSummary['status'], targetName: string): BackfillSensorSummary {
  return { id, name, cronJobName: `${id}-cron`, tableId: `${catalog}.${database}.${table}`, catalog, database, table, timeField: 'dt', granularity: 'day', rangeSummary: '最近 3 个日窗口', triggerType: 'job', triggerTargetId: jobs.find((job) => job.name === targetName)?.id ?? 'job-orders-ods', triggerTargetName: targetName, status, lastScanAt: '2026-11-11 10:00:00', lastEventAt: '2026-11-11 09:45:00', lastResult: status === 'error' ? '扫描失败' : '发现 1 个新窗口', eventCount: status === 'active' ? 12 : 4, scanIntervalValue: 1, scanIntervalUnit: 'hour', scanIntervalSeconds: 3600, scanIntervalLabel: '1 小时' };
}

const mockSensorTables = [
  { id: 'lakehouse.ods.orders', catalog: 'lakehouse', database: 'ods', table: 'orders', latestWrite: '2026-11-12 09:00:00' },
  { id: 'lakehouse.dws.growth_day', catalog: 'lakehouse', database: 'dws', table: 'growth_day', latestWrite: '2026-11-12 08:00:00' },
  { id: 'lakehouse.ads.growth_report', catalog: 'lakehouse', database: 'ads', table: 'growth_report', latestWrite: '2026-11-12 07:30:00' },
];

const mockSensorDetails = new Map<string, Record<string, unknown>>();

interface PersistedMockState {
  sources?: SourceRecord[];
  usableSourceTables?: Record<string, UsableSourceTable[]>;
  jobs?: SyncJob[];
  jobArtifacts?: Record<string, ArtifactPreview>;
  jobReleases?: Record<string, JobRelease[]>;
  dags?: DAGWorkflow[];
  dagRuntimeStates?: Array<[string, MockDagRuntimeState]>;
  sensors?: BackfillSensorSummary[];
  batches?: ManualBackfillBatch[];
  batchValues?: Array<[string, string[]]>;
  tenants?: TenantSummary[];
  users?: ManagedUser[];
  permissionGroups?: PermissionGroup[];
  amoroGroups?: AmoroOptimizerGroup[];
  amoroBindings?: AmoroOptimizerBinding[];
  amoroTasks?: AmoroOptimizerTask[];
  amoroRuns?: AmoroOptimizerRun[];
  amoroAudits?: AmoroOptimizerAudit[];
  mockSensorDetails?: Array<[string, Record<string, unknown>]>;
}

function ensureMockStateHydrated() {
  if (mockStateHydrated || typeof window === 'undefined') return;
  mockStateHydrated = true;

  if (new URLSearchParams(window.location.search).get('mockReset') === '1') {
    window.localStorage.removeItem(MOCK_STATE_STORAGE_KEY);
    return;
  }

  try {
    const raw = window.localStorage.getItem(MOCK_STATE_STORAGE_KEY);
    if (!raw) return;
    const persisted = JSON.parse(raw) as PersistedMockState;
    if (Array.isArray(persisted.sources)) sources = persisted.sources;
    if (persisted.usableSourceTables && typeof persisted.usableSourceTables === 'object') {
      for (const key of Object.keys(usableSourceTables)) delete usableSourceTables[key];
      Object.assign(usableSourceTables, persisted.usableSourceTables);
    }
    if (Array.isArray(persisted.jobs)) jobs = persisted.jobs;
    if (persisted.jobArtifacts && typeof persisted.jobArtifacts === 'object') {
      for (const key of Object.keys(jobArtifacts)) delete jobArtifacts[key];
      Object.assign(jobArtifacts, persisted.jobArtifacts);
    }
    if (persisted.jobReleases && typeof persisted.jobReleases === 'object') {
      for (const key of Object.keys(jobReleases)) delete jobReleases[key];
      Object.assign(jobReleases, persisted.jobReleases);
    }
    if (Array.isArray(persisted.dags)) dags = persisted.dags;
    if (Array.isArray(persisted.dagRuntimeStates)) {
      dagRuntimeStates.clear();
      for (const [key, value] of persisted.dagRuntimeStates) {
        if (value && Array.isArray(value.nodeIds) && value.nodeStatuses) {
          dagRuntimeStates.set(key, value);
        }
      }
    }
    if (Array.isArray(persisted.sensors)) sensors = persisted.sensors;
    if (Array.isArray(persisted.batches)) batches = persisted.batches;
    if (Array.isArray(persisted.batchValues)) {
      batchValues.clear();
      for (const [key, value] of persisted.batchValues) {
        if (Array.isArray(value)) batchValues.set(key, value);
      }
    }
    if (Array.isArray(persisted.tenants)) {
      tenants.splice(0, tenants.length, ...persisted.tenants);
    }
    if (Array.isArray(persisted.users)) {
      users.splice(0, users.length, ...persisted.users);
    }
    if (Array.isArray(persisted.permissionGroups)) {
      permissionGroups.splice(0, permissionGroups.length, ...persisted.permissionGroups);
    }
    if (Array.isArray(persisted.amoroGroups)) {
      amoroGroups = persisted.amoroGroups;
    }
    if (Array.isArray(persisted.amoroBindings)) {
      amoroBindings = persisted.amoroBindings;
    }
    if (Array.isArray(persisted.amoroTasks)) {
      amoroTasks = persisted.amoroTasks;
    }
    if (Array.isArray(persisted.amoroRuns)) {
      amoroRuns = persisted.amoroRuns;
    }
    if (Array.isArray(persisted.amoroAudits)) {
      amoroAudits = persisted.amoroAudits;
    }
    if (Array.isArray(persisted.mockSensorDetails)) {
      mockSensorDetails.clear();
      for (const [key, value] of persisted.mockSensorDetails) {
        if (value && typeof value === 'object') mockSensorDetails.set(key, value);
      }
    }
  } catch {
    window.localStorage.removeItem(MOCK_STATE_STORAGE_KEY);
  }
}

function persistMockState() {
  if (!mockStateHydrated || typeof window === 'undefined') return;
  const snapshot: PersistedMockState = {
    sources,
    usableSourceTables,
    jobs,
    jobArtifacts,
    jobReleases,
    dags,
    dagRuntimeStates: Array.from(dagRuntimeStates.entries()),
    sensors,
    batches,
    batchValues: Array.from(batchValues.entries()),
    tenants,
    users,
    permissionGroups,
    amoroGroups,
    amoroBindings,
    amoroTasks,
    amoroRuns,
    amoroAudits,
    mockSensorDetails: Array.from(mockSensorDetails.entries()),
  };
  try {
    window.localStorage.setItem(MOCK_STATE_STORAGE_KEY, JSON.stringify(snapshot));
  } catch {
    // A full mock state is best effort; browser quota or private mode must
    // never prevent a local UI request from completing.
  }
}

function page<T>(items: T[], url: URL) {
  const current = Math.max(1, Number(url.searchParams.get('page') ?? 1));
  const size = Math.max(1, Number(url.searchParams.get('pageSize') ?? 20));
  return { items: items.slice((current - 1) * size, current * size), total: items.length, page: current, pageSize: size };
}

function bodyOf(config: AxiosRequestConfig) {
  if (!config.data) return {};
  try { return typeof config.data === 'string' ? JSON.parse(config.data) : config.data; } catch { return {}; }
}

function createMockResponse(config: InternalAxiosRequestConfig): AxiosResponse {
  ensureMockStateHydrated();
  const rawUrl = `${config.baseURL ?? ''}${config.url ?? ''}`;
  const url = new URL(rawUrl, window.location.origin);
  const path = url.pathname.replace(/^\/api\/v1/, '') || '/';
  const method = String(config.method ?? 'GET').toUpperCase();
  const body = bodyOf(config);
  const tenantHeader = String(
    (config.headers as any)?.get?.('X-Tenant-ID') ??
      (config.headers as any)?.['X-Tenant-ID'] ??
      '',
  );
  let data: unknown;

  if (path === '/auth/login' && method === 'POST') {
    data = { token: 'vben-demo-token', accessToken: 'vben-demo-token', expiresAt: '2099-01-01T00:00:00Z', tokenType: 'Bearer', user: { id: 'user-admin', username: body.username || 'admin', displayName: '平台管理员' }, globalRole: 'super_admin', currentTenantId: 'tenant-growth', currentTenantCode: 'growth', currentTenantName: '增长业务部', currentTenantRole: 'admin', tenants: tenants.map((tenant) => ({ id: tenant.id, code: tenant.code, name: tenant.name, role: 'admin' as const })) };
  } else if (path === '/auth/me') {
    data = { user: { id: 'user-admin', username: 'admin', displayName: '平台管理员' }, globalRole: 'super_admin', currentTenantRole: 'admin', currentTenantId: 'tenant-growth' };
  } else if (path === '/features' && method === 'GET') {
    data = {
      dsh: { enabled: import.meta.env.VITE_DSH_ENABLED === 'true' },
      // Keep the local mock fail-closed by default. Set VITE_AI_ENABLED=true
      // when intentionally previewing AI-only routes in the mock build.
      ai: { enabled: import.meta.env.VITE_AI_ENABLED === 'true' },
    };
  } else if (path === '/dashboard') {
    const visibleJobs = jobs.filter((job) => !tenantHeader || job.tenantId === tenantHeader);
    data = { sourceCount: sources.length, tableCount: assets.length, jobCount: visibleJobs.length, releaseCount: 12, publishedJobs: visibleJobs.filter((job) => job.status === 'published').length, scheduledJobs: visibleJobs.filter((job) => job.schedule?.enabled).length, aiUsageCount: 6 } satisfies DashboardSummary;
  } else if (path === '/dashboard/run-trend' && method === 'GET') {
    const days = Math.min(31, Math.max(1, Number(url.searchParams.get('days') ?? 7)));
    const today = new Date();
    today.setHours(0, 0, 0, 0);
    const visibleJobs = jobs.filter((job) => !tenantHeader || job.tenantId === tenantHeader);
    const publishedJobs = visibleJobs.filter((job) => job.status === 'published');
    const tenantKey = tenantHeader || 'all';
    const points = Array.from({ length: days }, (_, index) => {
      const date = new Date(today);
      date.setDate(today.getDate() - (days - index - 1));
      const dateKey = mockDateKey(date);
      const point = { date: dateKey, success: 0, running: 0, failed: 0 };
      if (publishedJobs.length > 0) {
        const base = publishedJobs.length;
        const successRatio = 0.52 + 0.26 * mockSeededFraction(`${tenantKey}:${dateKey}:success`) + 0.12 * Math.sin((index + 1) * 1.15);
        const runningRatio = 0.04 + 0.14 * mockSeededFraction(`${tenantKey}:${dateKey}:running`);
        const failedRatio = 0.02 + 0.1 * mockSeededFraction(`${tenantKey}:${dateKey}:failed`);
        point.success = Math.max(1, Math.round(base * successRatio));
        point.running = Math.max(1, Math.round(base * runningRatio));
        point.failed = Math.max(1, Math.round(base * failedRatio));
      }
      return point;
    });
    const latestPoint = points[points.length - 1];
    if (latestPoint && visibleJobs.length > 0) {
      let success = 0;
      let running = 0;
      let failed = 0;
      for (const job of visibleJobs) {
        if (job.status !== 'published') continue;
        const status = job.lastRun?.status;
        if (status === 'success') success += 1;
        else if (status === 'running' || status === 'deploying') running += 1;
        else if (status === 'failed' || status === 'canceled' || status === 'offline') failed += 1;
      }
      if (success + running + failed > 0) {
        latestPoint.success = success;
        latestPoint.running = running;
        latestPoint.failed = failed;
      }
    }
    data = { points, refreshedAt: new Date().toISOString() };
  } else if (path === '/sources' && method === 'GET') data = sources;
  else if (path === '/sources' && method === 'POST') {
    const id = `src-${Date.now()}`;
    const now = new Date().toISOString();
    const type = String(body.type ?? 'mysql');
    const brokers = String(body.brokers ?? '').trim();
    const primaryBroker = brokers.split(',')[0]?.trim() ?? '';
    const brokerSeparator = primaryBroker.lastIndexOf(':');
    const brokerPort = brokerSeparator > 0 ? Number(primaryBroker.slice(brokerSeparator + 1)) : Number.NaN;
    const created: SourceRecord = {
      id,
      name: String(body.name ?? '未命名数据源').trim(),
      type,
      protocol: body.protocol ? String(body.protocol) : undefined,
      host: String(body.host ?? (type === 'kafka' ? (brokerSeparator > 0 ? primaryBroker.slice(0, brokerSeparator) : primaryBroker) : '')),
      port: Number(body.port ?? (type === 'kafka' && Number.isFinite(brokerPort) ? brokerPort : type === 'postgresql' ? 5432 : type === 'clickhouse' ? 8123 : 3306)),
      databaseName: String(body.databaseName ?? (type === 'kafka' ? 'kafka' : '')),
      username: body.username ? String(body.username) : undefined,
      connectionUri: body.connectionUri ? String(body.connectionUri) : undefined,
      connectionOptions: body.connectionOptions ? String(body.connectionOptions) : undefined,
      brokers: type === 'kafka' ? brokers : undefined,
      topic: type === 'kafka' ? String(body.topic ?? '').trim() : undefined,
      consumerGroup: type === 'kafka' ? String(body.consumerGroup ?? '').trim() : undefined,
      securityProtocol: type === 'kafka' ? String(body.securityProtocol ?? 'PLAINTEXT') : undefined,
      status: 'ready',
      createdAt: now,
    };
    sources = [created, ...sources];
    usableSourceTables[id] = type === 'kafka'
      ? [{ id: `${created.databaseName}.${created.topic || 'topic'}`, databaseName: created.databaseName, tableName: created.topic || 'topic', primaryKey: 'message_key', updateColumn: 'event_time' }]
      : [{ id: `${created.databaseName}.sample_table`, databaseName: created.databaseName, tableName: 'sample_table', primaryKey: 'id', updateColumn: 'updated_at' }];
    data = created;
  } else if (path.match(/^\/sources\/[^/]+\/tables$/) && method === 'GET') {
    const sourceId = path.split('/')[2] ?? '';
    const allTables = sourceTablesFor(sourceId);
    const query = String(url.searchParams.get('query') ?? '').toLowerCase();
    const database = String(url.searchParams.get('database') ?? '');
    const filtered = allTables.filter((table) =>
      (!database || table.databaseName === database) &&
      (!query || `${table.databaseName}.${table.tableName}`.toLowerCase().includes(query)),
    );
    data = { ...page(filtered, url), databaseNames: [...new Set(allTables.map((table) => table.databaseName))] } satisfies SourceTablePageResponse;
  } else if (path.match(/^\/sources\/[^/]+\/test$/) && method === 'POST') {
    const sourceId = path.split('/')[2] ?? '';
    data = sources.find((source) => source.id === sourceId) ?? sources[0];
  } else if (path.match(/^\/sources\/[^/]+\/discover$/) && method === 'POST') {
    const sourceId = path.split('/')[2] ?? '';
    data = { discoveredCount: sourceTablesFor(sourceId).length };
  } else if (path.match(/^\/sources\/[^/]+$/) && method === 'GET') {
    data = sources.find((source) => source.id === path.split('/').pop()) ?? sources[0];
  } else if (path.match(/^\/sources\/[^/]+$/) && method === 'PUT') {
    const id = path.split('/').pop()!;
    sources = sources.map((source) => source.id === id ? { ...source, ...body } : source);
    data = sources.find((source) => source.id === id);
  } else if (path.match(/^\/sources\/[^/]+$/) && method === 'DELETE') {
    const id = path.split('/').pop()!;
    sources = sources.filter((source) => source.id !== id);
    delete usableSourceTables[id];
    data = undefined;
  }
  else if (path === '/sources/excel' && method === 'POST') {
    const formData = config.data instanceof FormData ? config.data : undefined;
    const file = formData?.get('file');
    const fileName = file instanceof File ? file.name : 'excel_import.xlsx';
    const base = fileName.replace(/\.[^.]+$/, '') || 'excel_import';
    const id = `src-excel-${Date.now()}`;
    const databaseName = base.toLowerCase().replace(/[^a-z0-9]+/g, '_').replace(/^_|_$/g, '') || 'excel_import';
    const created: SourceRecord = { id, name: `${base} Excel`, type: 'excel', host: 'upload.local', port: 0, databaseName, status: 'ready', createdAt: new Date().toISOString() };
    const table = { id: `${databaseName}.${databaseName}`, databaseName, tableName: databaseName, primaryKey: 'id', updateColumn: 'updated_at' };
    sources = [created, ...sources];
    usableSourceTables[id] = [table];
    data = { source: created, tables: sourceTablesFor(id) };
  }
  else if (path.match(/^\/jobs\/catalog\/sources\/[^/]+\/tables$/) && method === 'GET') {
    data = usableSourceTables[path.split('/')[4] ?? ''] ?? [];
  } else if (path === '/jobs' && method === 'POST') {
    const sourceTable = (usableSourceTables[String(body.sourceId)] ?? []).find((table) => table.id === body.sourceTableId);
    const now = new Date().toISOString();
    const requestCdc = body.cdc && typeof body.cdc === 'object' ? body.cdc as Record<string, unknown> : undefined;
    const requestKafka = body.kafka ?? requestCdc?.kafka;
    const normalizedCdc = requestCdc
      ? { ...requestCdc, ...(requestKafka ? { kafka: requestKafka } : {}) }
      : requestKafka
        ? { enabled: false, kafka: requestKafka }
        : body.cdc;
    const created: SyncJob = {
      id: `job-${Date.now()}`,
      tenantId: tenantHeader || 'tenant-growth',
      jobType: body.jobType ?? 'sql_sync',
      name: String(body.name ?? '未命名任务').trim(),
      targetSourceId: body.targetSourceId ?? '__lakehouse__',
      sourceId: body.sourceId,
      sourceTableId: body.sourceTableId ?? sourceTable?.id,
      sourceCatalog: body.jobType === 'cdc_yaml'
        ? ''
        : body.sourceCatalog ?? sources.find((source) => source.id === body.sourceId)?.type ?? '',
      sourceDatabase: body.sourceDatabase ?? sourceTable?.databaseName ?? '',
      sourceTable: body.sourceTable ?? sourceTable?.tableName ?? '',
      targetCatalog: body.targetCatalog ?? 'lakehouse',
      targetDatabase: body.targetDatabase ?? sourceTable?.databaseName ?? '',
      targetTable: body.targetTable ?? sourceTable?.tableName ?? '',
      syncMode: body.syncMode ?? 'overwrite',
      status: 'draft',
      schedule: body.schedule ?? { enabled: false, cron: '' },
      resources: body.resources,
      clickHouseSink: body.clickHouseSink ?? { columnsSql: '' },
      incremental: body.incremental ?? { enabled: false, conditions: [] },
      cdc: normalizedCdc,
      kafka: requestKafka,
      cdcYaml: body.cdcYaml,
      sqlMode: body.sqlMode ?? 'template',
      sqlOverride: body.sqlOverride ?? '',
      componentMetricsEnabled: Boolean(body.componentMetricsEnabled),
      createdAt: now,
      updatedAt: now,
    };
    jobs = [created, ...jobs];
    data = created;
  } else if (path === '/jobs' && method === 'GET') {
    data = jobs.filter((job) => !tenantHeader || job.tenantId === tenantHeader);
  } else if (path === '/jobs/page') {
    const query = String(url.searchParams.get('query') ?? '').toLowerCase();
    const mode = url.searchParams.get('syncMode');
    const runStatus = url.searchParams.get('lastRunStatus');
    data = page(jobs.filter((job) =>
      (!tenantHeader || job.tenantId === tenantHeader) &&
      (!query || `${job.name} ${job.id} ${job.targetDatabase}.${job.targetTable}`.toLowerCase().includes(query)) &&
      (!mode || job.syncMode === mode) &&
      (!runStatus || job.lastRun?.status === runStatus)
    ), url);
  }
  else if (path.match(/^\/jobs\/catalog\/sources\/[^/]+\/tables\/[^/]+$/) && method === 'GET') {
    const parts = path.split('/');
    const sourceId = parts[4] ?? '';
    const tableId = decodeURIComponent(parts[6] ?? '');
    data = sourceTableDetailFor(sourceId, tableId) ?? sourceTableDetailFor(sourceId, parts[6] ?? '');
  }
  else if (path === '/jobs/catalog/sources' && method === 'GET') data = sources.map((source) => ({ databaseName: source.databaseName, databases: [source.databaseName], id: source.id, name: source.name, scope: 'platform_internal', type: source.type }));
  else if (path === '/jobs/catalog/lakehouse/tables' && method === 'GET') data = lakehouseCatalogTables;
  else if (path === '/trino/query' && method === 'POST') {
    const sql = String(body.sql ?? '');
    const rows = body.catalog === 'clickhouse'
      ? /^SHOW SCHEMAS\b/i.test(sql)
        ? [['analytics'], ['information_schema']]
        : /^SHOW TABLES\b/i.test(sql)
          ? [['events'], ['page_views']]
          : /^DESCRIBE\b/i.test(sql)
            ? [['event_time', 'timestamp'], ['event_type', 'varchar']]
            : [['查询已执行']]
      : [['查询已执行']];
    data = {
      queryId: 'mock-trino-' + Date.now(),
      columns: [{ name: 'status', type: 'VARCHAR' }],
      rows,
      truncated: false,
      elapsedMs: 42,
    };
  }
  else if (path === '/trino/catalogs' && method === 'GET') data = ['lakehouse', 'clickhouse'];
  else if (path === '/catalog/amoro' && method === 'GET') data = amoroCatalog;
  else if (path === '/amoro/overview' && method === 'GET') {
    data = {
      catalog: amoroCatalog,
      summary: {
        groupCount: amoroGroups.length,
        activeGroupCount: amoroGroups.filter((group) => group.status === 'running').length,
        bindingCount: amoroBindings.length,
        taskCount: amoroTasks.length,
        runningTaskCount: amoroTasks.filter((task) => task.status === 'running').length,
        failedTaskCount: amoroTasks.filter((task) => task.status === 'failed').length,
      },
      groups: amoroGroups,
      tasks: amoroTasks,
      audits: amoroAudits.slice(0, 8),
    };
  }
  else if (path === '/amoro/groups' && method === 'GET') {
    const tenantId = String(url.searchParams.get('tenantId') ?? '');
    data = amoroGroups.filter((group) => !tenantId || group.tenantId === tenantId);
  }
  else if (path === '/amoro/groups' && method === 'POST') {
    const now = new Date().toISOString();
    const group: AmoroOptimizerGroup = {
      id: `amoro-group-${Date.now()}`,
      tenantId: String(body.tenantId ?? 'tenant-growth'),
      name: String(body.name ?? '新建优化组').trim(),
      description: String(body.description ?? '').trim(),
      status: (body.status ?? 'paused') as AmoroOptimizerGroup['status'],
      bindingCount: 0,
      optimizerCount: 0,
      createdAt: now,
      updatedAt: now,
    };
    amoroGroups = [group, ...amoroGroups];
    amoroAudits = [{ id: `amoro-audit-${Date.now()}`, groupId: group.id, action: '新增优化组', resourceType: 'optimizer_group', resourceId: group.id, operator: 'admin', status: 'success', detail: `创建优化组 ${group.name}`, createdAt: now }, ...amoroAudits];
    data = group;
  }
  else if (path.match(/^\/amoro\/groups\/[^/]+$/) && method === 'PUT') {
    const id = decodeURIComponent(path.split('/').pop() ?? '');
    const group = amoroGroups.find((item) => item.id === id);
    if (group) {
      Object.assign(group, { name: body.name ?? group.name, description: body.description ?? group.description, status: body.status ?? group.status, updatedAt: new Date().toISOString() });
      data = group;
    } else data = null;
  }
  else if (path.match(/^\/amoro\/groups\/[^/]+$/) && method === 'DELETE') {
    const id = decodeURIComponent(path.split('/').pop() ?? '');
    amoroGroups = amoroGroups.filter((group) => group.id !== id);
    amoroBindings = amoroBindings.filter((binding) => binding.groupId !== id);
    amoroTasks = amoroTasks.filter((task) => task.groupId !== id);
    data = undefined;
  }
  else if (path === '/amoro/bindings' && method === 'GET') {
    const groupId = String(url.searchParams.get('groupId') ?? '');
    data = amoroBindings.filter((binding) => !groupId || binding.groupId === groupId);
  }
  else if (path === '/amoro/bindings' && method === 'POST') {
    const now = new Date().toISOString();
    const groupId = String(body.groupId ?? '');
    const scope = (body.scope ?? 'table') as AmoroBindingScope;
    const catalog = String(body.catalog ?? 'lakehouse');
    const database = body.database ? String(body.database) : undefined;
    const table = body.table ? String(body.table) : undefined;
    const displayName = [catalog, database, table].filter(Boolean).join('.');
    const binding: AmoroOptimizerBinding = { id: `amoro-binding-${Date.now()}`, groupId, scope, catalog, database, table, displayName, status: 'active', createdAt: now };
    amoroBindings = [binding, ...amoroBindings];
    const group = amoroGroups.find((item) => item.id === groupId);
    if (group) { group.bindingCount = amoroBindings.filter((item) => item.groupId === groupId).length; group.updatedAt = now; }
    data = binding;
  }
  else if (path.match(/^\/amoro\/bindings\/[^/]+$/) && method === 'PUT') {
    const id = decodeURIComponent(path.split('/').pop() ?? '');
    const binding = amoroBindings.find((item) => item.id === id);
    if (binding) Object.assign(binding, { status: body.status ?? binding.status });
    data = binding ?? null;
  }
  else if (path.match(/^\/amoro\/bindings\/[^/]+$/) && method === 'DELETE') {
    const id = decodeURIComponent(path.split('/').pop() ?? '');
    const binding = amoroBindings.find((item) => item.id === id);
    amoroBindings = amoroBindings.filter((item) => item.id !== id);
    const group = binding ? amoroGroups.find((item) => item.id === binding.groupId) : undefined;
    if (group) group.bindingCount = amoroBindings.filter((item) => item.groupId === group.id).length;
    data = undefined;
  }
  else if (path === '/amoro/tasks' && method === 'GET') {
    const groupId = String(url.searchParams.get('groupId') ?? '');
    const status = String(url.searchParams.get('status') ?? '');
    data = amoroTasks.filter((task) => (!groupId || task.groupId === groupId) && (!status || task.status === status));
  }
  else if (path.match(/^\/amoro\/tasks\/[^/]+\/run$/) && method === 'POST') {
    const id = decodeURIComponent(path.split('/')[3] ?? '');
    const task = amoroTasks.find((item) => item.id === id);
    if (task) {
      const now = new Date().toISOString();
      task.status = 'running';
      task.lastRunAt = now;
      task.updatedAt = now;
      task.lastMessage = '手动触发，等待优化器领取';
      task.runCount += 1;
      const run: AmoroOptimizerRun = { id: `amoro-run-${Date.now()}`, taskId: task.id, groupId: task.groupId, status: 'running', startedAt: now, summary: task.lastMessage, inputFiles: 0, outputFiles: 0 };
      amoroRuns = [run, ...amoroRuns];
      amoroAudits = [{ id: `amoro-audit-${Date.now()}`, groupId: task.groupId, taskId: task.id, action: '启动优化任务', resourceType: 'optimizer_run', resourceId: run.id, operator: 'admin', status: 'success', detail: `手动触发 ${task.table} 优化`, createdAt: now }, ...amoroAudits];
      data = task;
    } else data = null;
  }
  else if (path.match(/^\/amoro\/tasks\/[^/]+\/runs$/) && method === 'GET') {
    const taskId = decodeURIComponent(path.split('/')[3] ?? '');
    data = page(amoroRuns.filter((run) => run.taskId === taskId), url);
  }
  else if (path === '/amoro/audits' && method === 'GET') {
    data = page(amoroAudits, url);
  }
  else if (path === '/jobs/catalog/lakehouse/table-structure' && method === 'GET') {
    data = lakehouseTableStructureFor(String(url.searchParams.get('catalog') ?? 'lakehouse'), String(url.searchParams.get('database') ?? 'default'), String(url.searchParams.get('table') ?? 'table'));
  }
  else if (path.match(/^\/jobs\/[^/]+\/runs$/)) {
    const id = path.split('/')[2] ?? '';
    const job = jobs.find((item) => item.id === id);
    const latest = job?.lastRun;
    const status = latest?.status ?? 'success';
    const triggeredAt = latest?.triggeredAt ?? '2026-11-11T10:00:00+08:00';
    const startedAt = latest?.startedAt ?? '2026-11-11T10:01:00+08:00';
    const finishedAt = latest?.finishedAt ?? (status === 'success' ? '2026-11-11T10:08:00+08:00' : undefined);
    const flinkJobId = status === 'deploying' ? undefined : `${id}-flink`;
    const kubernetesJobName = `${id}-job`;
    data = {
      recentRuns: [{
        id: latest?.id ?? `${id}-run-1`,
        jobId: id,
        runKey: `manual:${id}:20261111100000`,
        status,
        triggeredAt,
        startedAt,
        finishedAt,
        flinkJobId,
        flinkJobName: flinkJobId ? `${id}-runtime` : undefined,
        kubernetesJobName,
        errorSummary: status === 'failed' ? 'Mock 运行失败，请查看执行事件。' : undefined,
        events: [
          {
            id: `${id}-event-deploying`,
            jobRunId: latest?.id ?? `${id}-run-1`,
            jobId: id,
            runKey: `manual:${id}:20261111100000`,
            toStatus: 'deploying',
            source: 'manual_release',
            message: '已提交 Kubernetes 运行资源',
            kubernetesJobName,
            observedAt: triggeredAt,
          },
          {
            id: `${id}-event-${status}`,
            jobRunId: latest?.id ?? `${id}-run-1`,
            jobId: id,
            runKey: `manual:${id}:20261111100000`,
            fromStatus: 'deploying',
            toStatus: status,
            source: status === 'offline' ? 'offline' : 'flink',
            message: status === 'failed' ? 'Mock Flink 运行失败' : status === 'success' ? 'Mock Flink 运行完成' : undefined,
            flinkJobId,
            flinkJobName: flinkJobId ? `${id}-runtime` : undefined,
            kubernetesJobName,
            observedAt: finishedAt ?? triggeredAt,
          },
        ],
      }],
      refreshedAt: new Date().toISOString(),
    } satisfies JobRunOverview;
  }
  else if (path.match(/^\/jobs\/[^/]+\/flink-summary$/)) {
    const id = path.split('/')[2] ?? '';
    const job = jobs.find((item) => item.id === id);
    const streamCapable = job?.jobType === 'cdc_yaml' || job?.syncMode === 'cdc';
    const activeRun = ['running', 'deploying'].includes(job?.lastRun?.status ?? '');
    // A completed batch job has already cleaned up its FlinkDeployment. Keep
    // the API nullable so the Vben monitor can show an empty state instead of
    // pretending that a live dashboard still exists.
    data = job && job.status === 'published' && (streamCapable || activeRun)
      ? { flinkJobId: 'flink-demo-001', jobName: job.name, state: 'RUNNING', uptimeSeconds: 7260, checkpoint: { completed: 18, failed: 1, inProgress: 0, lastDurationMs: 820, lastCompletedAt: '2026-11-11T10:02:00+08:00' } }
      : null;
  }
  else if (path.match(/^\/jobs\/[^/]+\/grafana-embed-url$/)) data = { url: 'data:text/html,<html><body style="font-family:sans-serif;padding:24px"><h3>Grafana mock dashboard</h3><p>仅本地演示，不连接外部 Grafana。</p></body></html>', expiresAt: '2026-11-11T18:00:00+08:00' };
  else if (path.match(/^\/jobs\/[^/]+\/runtime-logs$/) && method === 'GET') {
    const id = path.split('/')[2] ?? '';
    const job = jobs.find((item) => item.id === id) ?? jobs[0];
    const logLines = [
      `[INFO] ${job?.name ?? id} started`,
      ...Array.from({ length: 78 }, (_, index) => {
        const step = index + 1;
        if (step === 23) return `[WARN] checkpoint ${step} took 1.8s, continuing`;
        return `[INFO] checkpoint ${step} completed: records=${step * 1280}, latency=${420 + (step % 7) * 36}ms`;
      }),
      '[INFO] mock runtime log output',
    ];
    data = {
      podName: `${id}-jobmanager-0`,
      container: 'main',
      collectedAt: new Date().toISOString(),
      content: logLines.join('\n'),
    } satisfies RuntimeLogSnapshot;
  }
  else if (path.match(/^\/jobs\/[^/]+\/preview$/) && method === 'POST') {
    const id = path.split('/')[2] ?? '';
    const job = jobs.find((item) => item.id === id) ?? jobs[0];
    const artifact = job ? buildArtifactPreview(job) : (jobArtifacts[id] ?? { sql: '', flinkDeploymentYaml: '', cronJobYaml: '', resources: { namespace: '', baseName: '', configMapName: '', flinkDeploymentName: '', cronJobName: '', jobManagerPodPrefix: '', taskManagerPodPrefix: '', labelSelector: '' } });
    data = artifact;
  }
  else if (path.match(/^\/jobs\/[^/]+\/artifacts$/) && method === 'PUT') {
    const id = path.split('/')[2] ?? '';
    const currentJob = jobs.find((job) => job.id === id);
    const artifact = { sql: String(body.sql ?? ''), flinkDeploymentYaml: String(body.flinkDeploymentYaml ?? ''), cronJobYaml: String(body.cronJobYaml ?? ''), resources: body.resources ?? (currentJob ? buildArtifactResources(currentJob) : { namespace: '', baseName: '', configMapName: '', flinkDeploymentName: '', cronJobName: '', jobManagerPodPrefix: '', taskManagerPodPrefix: '', labelSelector: '' }) } satisfies ArtifactPreview;
    jobArtifacts[id] = artifact;
    jobs = jobs.map((job) => {
      if (job.id !== id) return job;
      return {
        ...job,
        sqlMode: 'custom',
        sqlOverride: artifact.sql,
        flinkDeploymentOverride: artifact.flinkDeploymentYaml,
        cronJobOverride: artifact.cronJobYaml,
        componentMetricsEnabled: artifact.flinkDeploymentYaml.includes('metrics.reporter.prom.factory.class'),
        updatedAt: new Date().toISOString(),
      };
    });
    const updatedJob = jobs.find((job) => job.id === id);
    data = updatedJob ? buildArtifactPreview(updatedJob) : artifact;
  }
  else if (path.match(/^\/jobs\/[^/]+\/artifacts$/) && method === 'DELETE') {
    const id = path.split('/')[2] ?? '';
    delete jobArtifacts[id];
    jobs = jobs.map((job) => job.id === id ? { ...job, sqlMode: 'template', sqlOverride: '', flinkDeploymentOverride: '', cronJobOverride: '', componentMetricsEnabled: false, updatedAt: new Date().toISOString() } : job);
    const job = jobs.find((item) => item.id === id);
    data = job ? buildArtifactPreview(job) : {};
  }
  else if (path.match(/^\/jobs\/[^/]+\/releases$/) && method === 'GET') {
    data = jobReleases[path.split('/')[2] ?? ''] ?? [];
  }
  else if (path.match(/^\/jobs\/[^/]+\/releases\/[^/]+\/rollback$/) && method === 'POST') {
    const parts = path.split('/');
    const id = parts[2] ?? '';
    const releaseId = parts[4] ?? '';
    const release = (jobReleases[id] ?? []).find((item) => item.id === releaseId);
    if (release) {
      jobs = jobs.map((job) => job.id === id ? {
        ...job,
        status: 'published',
        sqlMode: 'custom',
        sqlOverride: release.sql ?? '',
        flinkDeploymentOverride: release.flinkDeploymentYaml ?? '',
        cronJobOverride: release.cronJobYaml ?? '',
        updatedAt: new Date().toISOString(),
      } : job);
    }
    data = release ?? {};
  }
  else if (path.match(/^\/jobs\/[^/]+\/releases\/[^/]+$/) && method === 'DELETE') {
    const parts = path.split('/');
    const id = parts[2] ?? '';
    const releaseId = parts[4] ?? '';
    jobReleases[id] = (jobReleases[id] ?? []).filter((item) => item.id !== releaseId);
    data = undefined;
  }
  else if (path.match(/^\/jobs\/[^/]+\/clone$/) && method === 'POST') {
    const id = path.split('/')[2] ?? '';
    const source = jobs.find((item) => item.id === id);
    const now = new Date().toISOString();
    const copy = source ? {
      ...source,
      id: `job-${Date.now()}`,
      name: String(body.name ?? `${source.name}-副本`),
      status: 'draft' as const,
      lastRun: undefined,
      createdAt: now,
      updatedAt: now,
      sqlMode: body.copySqlOverride && source.sqlOverride ? source.sqlMode ?? 'custom' : 'template',
      sqlOverride: body.copySqlOverride ? source.sqlOverride ?? '' : '',
      flinkDeploymentOverride: body.copyFlinkDeploymentOverride ? source.flinkDeploymentOverride ?? '' : '',
      cronJobOverride: body.copyCronJobOverride ? source.cronJobOverride ?? '' : '',
      componentMetricsEnabled: Boolean(body.copyFlinkDeploymentOverride && source.componentMetricsEnabled),
    } : undefined;
    if (copy) jobs = [copy, ...jobs];
    data = copy;
  }
  else if (path.match(/^\/jobs\/[^/]+\/runtime$/) && method === 'DELETE') {
    const id = path.split('/')[2] ?? '';
    jobs = jobs.map((job) => job.id === id ? { ...job, status: 'paused', lastRun: { ...(job.lastRun ?? { id: `${id}-offline` }), status: 'offline' }, updatedAt: new Date().toISOString() } : job);
    for (const dag of dags) {
      const runtime = dagRuntimeStates.get(dag.id);
      const activeStatuses = new Set(['pending', 'running', 'deploying']);
      const runtimeHasJob = runtime
        ? (dag.nodes ?? []).some((node) => node.jobId === id && runtime.nodeIds.includes(node.id))
        : false;
      // The real DELETE /jobs/:id/runtime endpoint always cleans up the
      // requested task's Kubernetes resources, even after the first task has
      // already closed the enclosing DAG run. Keep accepting subsequent
      // cleanup calls so fan-out branches do not remain visually running in
      // the local mock.
      const storedRunHasJob = (dag.lastNodeRuns ?? []).some((nodeRun) => nodeRun.jobId === id && activeStatuses.has(nodeRun.status));
      if (!((runtime && runtimeHasJob) || storedRunHasJob)) continue;
      const now = new Date().toISOString();
      // DELETE /jobs/:id/runtime is the existing backend lifecycle endpoint.
      // It pauses the cleaned-up job, fails the enclosing DAG run, and skips
      // the remaining pending nodes. Keep the mock response aligned with
      // that contract so a post-cancel poll cannot resurrect the run.
      dag.lastRun = { ...dag.lastRun, status: 'failed', finishedAt: now };
      dag.lastNodeRuns = (dag.nodes ?? []).map((node) => {
        const previous = dag.lastNodeRuns?.find((run) => run.dagNodeId === node.id);
        const previousStatus = previous?.status ?? (runtime?.nodeStatuses[node.id] ?? 'idle');
        const participating = runtime?.nodeIds.includes(node.id) ?? activeStatuses.has(previousStatus);
        const active = activeStatuses.has(previousStatus);
        const shouldFail = node.jobId === id && active;
        const terminalStatus = new Set(['success', 'failed', 'canceled', 'skipped', 'bypassed']);
        const nextStatus = terminalStatus.has(previousStatus)
          ? previousStatus
          : participating
            ? shouldFail
              ? 'failed'
              : previousStatus === 'pending'
                ? 'skipped'
                : previousStatus
            : 'bypassed';
        return {
          dagNodeId: node.id,
          jobId: node.jobId,
          dagRunId: previous?.dagRunId,
          status: nextStatus,
          finishedAt: participating && (shouldFail || previousStatus === 'pending') ? now : previous?.finishedAt,
        };
      });
      dagRuntimeStates.delete(dag.id);
    }
    data = undefined;
  }
  else if (path.match(/^\/jobs\/[^/]+$/) && method === 'DELETE') {
    const id = path.split('/').pop()!;
    jobs = jobs.filter((job) => job.id !== id);
    delete jobArtifacts[id];
    delete jobReleases[id];
    data = undefined;
  }
  else if (path.match(/^\/jobs\/[^/]+\/ai-diagnosis$/) && method === 'POST') data = { analyzedAt: new Date().toISOString(), model: 'mock', summary: `Mock 诊断：任务 ${path.split('/')[2]} 最近一次运行失败。\n\n1. 检查源表连接与账号权限。\n2. 检查目标表分区字段是否匹配。\n3. 查看运行日志中的异常堆栈，必要时回滚最近一次发布。` };
  else if (path.match(/^\/jobs\/[^/]+\/resource-scale\/plan$/) && method === 'POST') data = { message: '检测到 Checkpoint 超时，建议提升并行度并增加 TaskManager 内存。', released: false, requiresConfirmation: true, before: 'parallelism: 2\ntaskManager.memory: 2048m', after: 'parallelism: 4\ntaskManager.memory: 4096m' };
  else if (path.match(/^\/jobs\/[^/]+\/resource-scale\/apply$/) && method === 'POST') data = { message: '资源规格已提交，等待 Flink 重启。', released: true, requiresConfirmation: false, before: 'parallelism: 2', after: 'parallelism: 4' };
  else if (path.match(/^\/jobs\/[^/]+\/runtime-logs\/ai-analysis$/) && method === 'POST') data = { analyzedAt: new Date().toISOString(), model: 'mock', summary: 'Mock 日志分析：检测到 Checkpoint 超时和源端反压。\n\n建议：\n1. 提高并行度或 TaskManager 内存。\n2. 检查源库连接数。\n3. 观察 checkpoint 间隔。' };
  else if (path.match(/^\/jobs\/[^/]+\/ai-sql$/) && method === 'POST') data = { currentSql: String(body.currentSql ?? ''), generatedSql: `${String(body.currentSql ?? '')}\n\n-- AI 建议：${String(body.userPrompt ?? '')}\n-- 请确认后应用` };
  else if (path.match(/^\/jobs\/[^/]+\/ai-sql$/) && method === 'PUT') {
    const id = path.split('/')[2]!;
    const current = jobs.find((item) => item.id === id);
    if (current?.jobType === 'cdc_yaml') {
      throw new Error('CDC YAML 任务暂不支持 AI 生成 Flink SQL');
    }
    jobs = jobs.map((job) => job.id === id ? { ...job, sqlMode: 'custom', sqlOverride: String(body.sql ?? ''), updatedAt: new Date().toISOString() } : job);
    const job = jobs.find((item) => item.id === id);
    data = job ? buildArtifactPreview(job) : null;
  }
  else if (path.match(/^\/jobs\/[^/]+\/schedule\/sync$/) && method === 'POST') { const job = jobs.find((item) => item.id === path.split('/')[2]); data = job ? buildArtifactPreview(job) : null; }
  else if (path === '/jobs/monitors' && method === 'GET') data = jobs.map((job) => ({ jobId: job.id, jobName: job.name, status: job.status, namespace: 'lakehouse', serviceName: `${job.id}-rest`, serviceUrl: `http://${job.id}-rest.lakehouse.svc.cluster.local:8081`, available: job.status === 'published', schedule: job.schedule, updatedAt: job.updatedAt }));
  else if (path.match(/^\/jobs\/[^/]+\/monitor$/) && method === 'GET') { const job = jobs.find((item) => item.id === path.split('/')[2]); data = job ? { jobId: job.id, jobName: job.name, status: job.status, namespace: 'lakehouse', serviceName: `${job.id}-rest`, serviceUrl: `http://${job.id}-rest.lakehouse.svc.cluster.local:8081`, available: job.status === 'published', schedule: job.schedule, updatedAt: job.updatedAt } : null; }
  else if (path.match(/^\/jobs\/[^/]+\/flink-sql\/ai\/chat$/) && method === 'POST') data = { conversationId: 'mock-flink-ai', message: String(body.message ?? '已调整 SQL'), sql: `${String(body.currentSql ?? '')}\n\n-- AI 调整：${String(body.message ?? '')}`, warnings: [] };
  else if (path.match(/^\/jobs\/[^/]+\/flink-sql\/plan$/) && method === 'POST') data = { plan: 'mock plan', sql: String(body.sql ?? '') };
  else if (path.match(/^\/jobs\/[^/]+\/flink-sql\/publish$/) && method === 'POST') data = { id: `release-${Date.now()}`, jobId: path.split('/')[2], version: 1, createdAt: new Date().toISOString() };
  else if (path.match(/^\/jobs\/[^/]+$/) && method === 'GET') data = jobs.find((job) => job.id === path.split('/').pop()) ?? jobs[0];
  else if (path.match(/^\/jobs\/[^/]+$/) && method === 'PUT') {
    const id = path.split('/').pop()!;
    jobs = jobs.map((job) => {
      if (job.id !== id) return job;
      const requestCdc = body.cdc && typeof body.cdc === 'object' ? body.cdc as Record<string, unknown> : undefined;
      const requestKafka = body.kafka ?? requestCdc?.kafka;
      const hasKafka = body.kafka !== undefined || requestCdc?.kafka !== undefined;
      const sourceType = sources.find((source) => source.id === (body.sourceId ?? job.sourceId))?.type;
      const nextKafka = hasKafka ? requestKafka : sourceType === 'kafka' ? job.kafka : undefined;
      const nextCdc = body.cdc === undefined
        ? job.cdc
        : requestCdc
          ? { ...requestCdc, ...(nextKafka ? { kafka: nextKafka } : {}) }
          : body.cdc;
      const nextSchedule = body.schedule === undefined ? job.schedule : body.schedule;
      const scheduleChanged = Boolean(
        job.schedule?.enabled !== nextSchedule?.enabled ||
        (nextSchedule?.enabled && job.schedule?.cron !== nextSchedule?.cron),
      );
      return {
        ...job,
        ...body,
        sourceCatalog: (body.jobType === 'cdc_yaml' || job.jobType === 'cdc_yaml')
          ? ''
          : body.sourceCatalog === undefined
            ? job.sourceCatalog
            : body.sourceCatalog,
        cdc: nextCdc,
        kafka: nextKafka,
        cdcYaml: body.cdcYaml === undefined ? job.cdcYaml : body.cdcYaml,
        // The real UpdateJob API does not accept SQL mode or SQL override.
        // Those values change only through artifact/AI/release endpoints.
        sqlMode: job.sqlMode ?? 'template',
        sqlOverride: job.sqlOverride,
        flinkDeploymentOverride: job.flinkDeploymentOverride,
        // The backend invalidates a custom CronJob when schedule changes so
        // the next preview is rendered from the new schedule.
        cronJobOverride: scheduleChanged ? '' : job.cronJobOverride,
        componentMetricsEnabled: body.componentMetricsEnabled === undefined ? job.componentMetricsEnabled : Boolean(body.componentMetricsEnabled),
        clickHouseSink: body.clickHouseSink === undefined ? job.clickHouseSink : body.clickHouseSink,
        updatedAt: new Date().toISOString(),
      };
    });
    data = jobs.find((job) => job.id === id);
  }
  else if (path.match(/^\/jobs\/[^/]+\/release$/) && method === 'POST') {
    const id = path.split('/')[2]!;
    const job = jobs.find((item) => item.id === id);
    if (job) {
      const release: JobRelease = { id: `release-${Date.now()}`, jobId: id, version: (jobReleases[id]?.length ?? 0) + 1, ...buildArtifactPreview(job), createdAt: new Date().toISOString() };
      jobReleases[id] = [release, ...(jobReleases[id] ?? [])];
    }
    jobs = jobs.map((item) => item.id === id ? { ...item, status: 'published', lastRun: { id: `${id}-release`, status: 'deploying', triggeredAt: new Date().toISOString() } } : item);
    data = jobReleases[id]?.[0] ?? {};
  }
  else if (path === '/lakehouse/assets/overview') data = { totalRows: assets.reduce((sum, asset) => sum + (Number(asset.rowCountDisplay.replace(/,/g, '')) || 0), 0), tableCount: assets.length, todayIncrement: 182430, errorTableCount: assets.filter((asset) => asset.quality === 'error').length };
  else if (path === '/lakehouse/assets') data = page(assets, url);
  else if (path.match(/^\/lakehouse\/assets\/[^/]+$/)) {
    const requestedId = decodeURIComponent(path.split('/').pop() ?? '');
    const decoded = decodeMockLakehouseAssetId(requestedId);
    const asset = assets.find((item) =>
      item.id === requestedId ||
      (decoded && item.catalog === decoded[0] && item.database === decoded[1] && item.table === decoded[2]),
    );
    data = asset
      ? { ...asset, owner: '增长数据组', domain: '增长', description: '云泽大数据管理平台 mock 资产', checks: [{ key: 'freshness', label: '新鲜度', value: asset.quality === 'error' ? '异常' : '正常', level: asset.quality, updatedAt: asset.latestWriteAt }], fields: [{ name: 'id', type: 'BIGINT', isPrimaryKey: true }, { name: 'dt', type: 'DATE', isPartitionKey: true }, { name: 'amount', type: 'DECIMAL(18,2)' }] }
      : null;
  }
  else if (path === '/dags' && method === 'GET') data = dags;
  else if (path === '/dags/page') data = page(dags, url);
  else if (path.match(/^\/dags\/[^/]+\/runtime$/) && method === 'GET') {
    const id = path.split('/')[2] ?? '';
    const dag = dags.find((item) => item.id === id);
    data = dag ? mockDagRuntimeSnapshot(dag) : { dagId: id, dagStatus: 'draft', nodes: [] };
  }
  else if (path.match(/^\/dags\/[^/]+\/graph$/) && method === 'PUT') {
    const id = path.split('/')[2] ?? '';
    const dag = dags.find((item) => item.id === id);
    if (!dag) throw new Error('DAG 不存在');
    if (dag.lastRun?.status === 'running' || dagRuntimeStates.has(id)) {
      throw new Error('DAG 正在运行中，请等待本次运行结束后再修改编排');
    }
    const normalized = normalizeMockDagGraphInput(id, body);
    Object.assign(dag, { ...normalized, updatedAt: new Date().toISOString() });
    data = hydrateMockDag(dag);
  }
  else if (path.match(/^\/dags\/[^/]+\/run$/) && method === 'POST') {
    const id = path.split('/')[2] ?? '';
    const dag = dags.find((item) => item.id === id);
    if (!dag) throw new Error('DAG 不存在');
    const startNodeId = String(body.startNodeId ?? '').trim() || undefined;
    validateMockRunnableDag(dag, startNodeId);
    const existingRuntime = dagRuntimeStates.get(id);
    const isRunning = Boolean(existingRuntime && dag.lastRun?.status === 'running');
    const runKey = existingRuntime?.runKey ?? `dag-run-${Date.now()}`;
    const nodeIds = resolveMockDagRunNodeIds(dag, startNodeId);
    const participating = new Set(nodeIds);
    const now = new Date().toISOString();
    if (isRunning) {
      const existingRuns = new Map((dag.lastNodeRuns ?? []).map((run) => [run.dagNodeId, run]));
      dag.lastNodeRuns = (dag.nodes ?? []).map((node) => {
        const existing = existingRuns.get(node.id);
        if (!participating.has(node.id)) {
          return existing ?? { dagNodeId: node.id, jobId: node.jobId, dagRunId: runKey, status: 'bypassed', finishedAt: now };
        }
        return {
          ...(existing ?? {}),
          dagNodeId: node.id,
          jobId: node.jobId,
          dagRunId: runKey,
          status: 'pending',
          jobRunId: undefined,
          startedAt: undefined,
          finishedAt: undefined,
          errorSummary: '',
        };
      });
      dag.lastRun = { ...(dag.lastRun ?? {}), status: 'running' };
      dagRuntimeStates.set(id, { nodeIds, nodeStatuses: Object.fromEntries((dag.lastNodeRuns ?? []).map((run) => [run.dagNodeId, run.status])), polls: 0, runKey });
    } else {
      dag.lastRun = { status: 'running', triggeredAt: now };
      dag.lastNodeRuns = (dag.nodes ?? []).map((node) => ({
        dagNodeId: node.id,
        jobId: node.jobId,
        dagRunId: runKey,
        status: participating.has(node.id) ? 'pending' : 'bypassed',
        finishedAt: participating.has(node.id) ? undefined : now,
      }));
      dagRuntimeStates.set(id, { nodeIds, nodeStatuses: Object.fromEntries((dag.lastNodeRuns ?? []).map((run) => [run.dagNodeId, run.status])), polls: 0, runKey });
    }
    dag.updatedAt = now;
    data = { runKey, status: 'running' };
  }
  else if (path.match(/^\/dags\/[^/]+$/) && method === 'GET') {
    const dag = dags.find((item) => item.id === path.split('/').pop());
    data = dag ? hydrateMockDag(dag) : dags[0];
  }
  else if (path === '/dags' && method === 'POST') { const dag = { id: `dag-${Date.now()}`, ...body, nodes: [], edges: [], updatedAt: new Date().toISOString() } as DAGWorkflow; dags = [dag, ...dags]; data = dag; }
  else if (path.match(/^\/dags\/[^/]+$/) && method === 'PUT') { const id = path.split('/').pop()!; dags = dags.map((dag) => dag.id === id ? { ...dag, ...body, updatedAt: new Date().toISOString() } : dag); data = dags.find((dag) => dag.id === id); }
  else if (path.match(/^\/dags\/[^/]+$/) && method === 'DELETE') { dags = dags.filter((dag) => dag.id !== path.split('/').pop()); data = undefined; }
  else if (path === '/backfill-sensors') data = page(sensors.filter((sensor) => (!url.searchParams.get('query') || `${sensor.name} ${sensor.table}`.toLowerCase().includes(String(url.searchParams.get('query')).toLowerCase())) && (!url.searchParams.get('status') || sensor.status === url.searchParams.get('status'))), url);
  else if (path === '/backfill-sensors' && method === 'POST') {
    const table = mockSensorTables.find((item) => item.id === body.tableId) ?? mockSensorTables[0]!;
    const created: any = {
      ...buildSensor(`sensor-${Date.now()}`, String(body.name ?? '新建感知'), table.catalog, table.database, table.table, 'paused', jobs.find((job) => job.id === body.triggerTargetId)?.name ?? String(body.triggerTargetId ?? '')),
      ...body,
      createdAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
      recentWindowCount: Number(body.recentWindowCount ?? 3),
      rangeType: body.rangeType ?? 'recent_windows',
      specificTimeValues: body.specificTimeValues ?? [],
      timeRangeEnd: body.timeRangeEnd ?? '',
      timeRangeStart: body.timeRangeStart ?? '',
      triggerType: body.triggerType ?? 'job',
    };
    sensors = [created, ...sensors];
    mockSensorDetails.set(created.id, created);
    data = created;
  }
  else if (path === '/backfill-sensors/tables') data = page(mockSensorTables, url);
  else if (path.match(/^\/backfill-sensors\/tables\/[^/]+$/)) {
    const id = decodeURIComponent(path.split('/').pop() ?? '');
    const table = mockSensorTables.find((item) => item.id === id) ?? mockSensorTables[0]!;
    data = {
      ...table,
      partitionFields: ['dt'],
      timeFields: [
        { name: 'dt', dataType: 'DATE', isPartitionKey: true, supportedGranularities: ['day', 'month'], partitionStrategyGranularities: ['day', 'month'], dataFileStrategyGranularities: ['day', 'month'] },
        { name: 'created_at', dataType: 'TIMESTAMP', isPartitionKey: false, supportedGranularities: ['hour', 'day', 'month'], partitionStrategyGranularities: ['hour', 'day', 'month'], dataFileStrategyGranularities: ['hour', 'day', 'month'] },
      ],
    };
  }
  else if (path === '/backfill-sensors/trigger-targets') {
    const type = url.searchParams.get('type') === 'dag' ? 'dag' : 'job';
    data = page((type === 'dag' ? dags.map((item) => ({ id: item.id, name: item.name })) : jobs.map((item) => ({ id: item.id, name: item.name }))), url);
  }
  else if (path.match(/^\/backfill-sensors\/[^/]+$/) && method === 'GET') {
    const id = decodeURIComponent(path.split('/').pop() ?? '');
    const summary = sensors.find((item) => item.id === id);
    data = mockSensorDetails.get(id) ?? (summary ? { ...summary, rangeType: 'recent_windows', recentWindowCount: 3, specificTimeValues: [], timeRangeStart: '', timeRangeEnd: '', createdAt: '2026-10-01T09:00:00+08:00', updatedAt: '2026-11-12T09:00:00+08:00' } : null);
  }
  else if (path.match(/^\/backfill-sensors\/[^/]+$/) && method === 'PUT') {
    const id = decodeURIComponent(path.split('/').pop() ?? '');
    sensors = sensors.map((item) => item.id === id ? { ...item, ...body, updatedAt: new Date().toISOString() } : item);
    const detail: any = { ...(sensors.find((item) => item.id === id) ?? {}), ...body, recentWindowCount: Number(body.recentWindowCount ?? 3), rangeType: body.rangeType ?? 'recent_windows', specificTimeValues: body.specificTimeValues ?? [], timeRangeEnd: body.timeRangeEnd ?? '', timeRangeStart: body.timeRangeStart ?? '', updatedAt: new Date().toISOString() };
    mockSensorDetails.set(id, detail);
    data = detail;
  }
  else if (path.match(/^\/backfill-sensors\/[^/]+\/events$/)) data = page([{ id: 'event-1', snapshotId: 'snapshot-20261111', operation: 'trigger_job', status: 'triggered', summary: '发现新的日分区并触发同步任务', happenedAt: '2026-11-11 09:45:00', timeWindow: { field: 'dt', granularity: 'day', value: '2026-11-11', start: '2026-11-11 00:00:00', end: '2026-11-12 00:00:00' }, triggerTarget: { type: 'job', id: 'job-orders-ods', name: '订单 ODS 入湖' }, runtimeVariables: { backfill_time: '2026-11-11' } } satisfies BackfillSensorEvent], url);
  else if (path.match(/^\/backfill-sensors\/[^/]+\/status$/) && method === 'PUT') { const id = path.split('/')[2]; sensors = sensors.map((sensor) => sensor.id === id ? { ...sensor, status: body.status } : sensor); data = sensors.find((sensor) => sensor.id === id); }
  else if (path.match(/^\/backfill-sensors\/[^/]+\/run$/) && method === 'POST') { const id = path.split('/')[2]; sensors = sensors.map((sensor) => sensor.id === id ? { ...sensor, lastScanAt: '2026-11-11 11:00:00', lastResult: '发现 1 个新窗口', eventCount: sensor.eventCount + 1 } : sensor); data = sensors.find((sensor) => sensor.id === id); }
  else if (path.match(/^\/manual-backfills\/targets\/[^/]+\/[^/]+$/)) {
    const type = path.split('/')[3] as 'job' | 'dag';
    const id = decodeURIComponent(path.split('/')[4] ?? '');
    const target = type === 'dag' ? dags.find((item) => item.id === id) : jobs.find((item) => item.id === id);
    data = target ? { description: 'mock 执行对象', id, name: target.name, nodeCount: type === 'dag' ? (target as any).nodes?.length ?? 0 : 1, runtimeVariables: { backfill_time: '2026-11-11' }, targetLabel: type === 'dag' ? 'DAG' : '同步任务', type } : null;
  }
  else if (path === '/manual-backfills/targets') { const type = url.searchParams.get('type') as 'job' | 'dag'; const targets: ManualBackfillTarget[] = type === 'dag' ? dags.map((item) => ({ id: item.id, type, name: item.name, description: 'mock 执行对象', targetLabel: 'DAG', nodeCount: item.nodes?.length ?? 0 })) : jobs.map((item) => ({ id: item.id, type, name: item.name, description: 'mock 执行对象', targetLabel: '同步任务', nodeCount: 1 })); data = page(targets, url); }
  else if (path === '/manual-backfills' && method === 'GET') data = page(batches, url);
  else if (path.match(/^\/manual-backfills\/[^/]+$/) && method === 'GET') {
    const batch = batches.find((item) => item.id === path.split('/').pop());
    if (batch) {
      const values = batchValues.get(batch.id) ?? buildManualBackfillRange(
        batch.rangeLabel.split(' 至 ')[0] ?? '',
        batch.rangeLabel.split(' 至 ')[1] ?? '',
        batch.granularity,
        31,
      ).values;
      const normalizedValues = values.length > 0
        ? values
        : Array.from({ length: Math.max(1, batch.instanceCount) }, (_, index) => `2026-11-${String(10 + index).padStart(2, '0')}`);
      const successCount = Number(batch.successCount ?? 0);
      const failedCount = Number(batch.failedCount ?? 0);
      const completedCount = Number(batch.completedCount ?? successCount + failedCount);
      const instances: ManualBackfillInstance[] = normalizedValues.map((value, index) => {
        const status = batch.status === 'canceled'
          ? 'canceled'
          : index < successCount
            ? 'success'
            : index < successCount + failedCount
              ? 'failed'
              : batch.status === 'running' && index === completedCount
                ? 'running'
                : 'queued';
        const window = backfillWindow(value, batch.granularity);
        const done = status === 'success' || status === 'failed';
        return {
          attempt: status === 'queued' ? 0 : 1,
          backfillTime: window.start,
          finishedAt: done ? `${window.start.slice(0, 10)} 00:30:00` : undefined,
          id: `${batch.id}-instance-${index + 1}`,
          partitionValue: value,
          relatedTask: status === 'queued' ? undefined : { id: `${batch.targetId}-clone-${index + 1}`, name: `${batch.targetName} 补数 #${index + 1}`, runStatus: status, runtimeName: `${batch.targetName}-backfill-${index + 1}`, type: batch.targetType },
          sequence: index + 1,
          startedAt: done || status === 'running' ? window.start : undefined,
          status,
          updatedAt: new Date().toISOString(),
          windowEnd: window.end,
          windowStart: window.start,
        };
      });
      data = { batch, instances };
    }
  }
  else if (path === '/manual-backfills' && method === 'POST') {
    const target = (typeOf(body.targetType) === 'dag' ? dags : jobs).find((item) => item.id === body.targetId);
    const values: string[] = body.selectionMode === 'specific'
      ? Array.from(new Set((Array.isArray(body.specificValues) ? body.specificValues : []).map((value: unknown) => String(value).trim()).filter(Boolean)))
      : buildManualBackfillRange(String(body.start ?? ''), String(body.end ?? ''), body.granularity, 31).values;
    const id = `batch-${Date.now()}`;
    const batch: ManualBackfillBatch = {
      id,
      targetType: body.targetType,
      targetId: body.targetId,
      targetName: target?.name ?? body.targetId,
      targetLabel: body.targetType === 'dag' ? 'DAG' : '同步任务',
      rangeLabel: body.selectionMode === 'specific' ? `指定 ${values.length} 个分区` : `${values[0] ?? body.start} 至 ${values[values.length - 1] ?? body.end}`,
      granularity: body.granularity,
      concurrency: Math.min(8, Math.max(1, Number(body.concurrency) || 1)),
      instanceCount: values.length,
      completedCount: 0,
      queuedCount: values.length,
      successCount: 0,
      failedCount: 0,
      runningCount: 0,
      status: 'queued',
      submittedBy: 'admin',
      submittedAt: new Date().toISOString(),
    };
    batchValues.set(id, values);
    batches = [batch, ...batches];
    data = batch;
  }
  else if (path.match(/^\/manual-backfills\/[^/]+\/cancel$/) && method === 'POST') { const id = path.split('/')[2]; batches = batches.map((batch) => batch.id === id ? { ...batch, status: 'canceled' } : batch); data = batches.find((batch) => batch.id === id); }
  else if (path.match(/^\/manual-backfills\/[^/]+$/) && method === 'DELETE') { const id = path.split('/').pop()!; batches = batches.filter((batch) => batch.id !== id); batchValues.delete(id); data = undefined; }
  else if (path === '/lineage/map') data = buildMockLineageFromJobs();
  else if (path === '/admin/tenants' && method === 'GET') data = tenants;
  else if (path === '/admin/tenants' && method === 'POST') { const tenant = { id: `tenant-${Date.now()}`, ...body, builtIn: false, memberCount: 0, sourceCount: 0, jobCount: 0 } as TenantSummary; tenants.push(tenant); data = tenant; }
  else if (path.match(/^\/admin\/tenants\/[^/]+$/) && method === 'PUT') { const tenant = tenants.find((item) => item.id === path.split('/').pop()); if (tenant) Object.assign(tenant, body); data = tenant; }
  else if (path.match(/^\/admin\/tenants\/[^/]+$/) && method === 'DELETE') { const index = tenants.findIndex((item) => item.id === path.split('/').pop()); if (index >= 0) tenants.splice(index, 1); data = undefined; }
  else if (path === '/admin/users' && method === 'GET') data = users;
  else if (path === '/admin/users' && method === 'POST') { const user = { id: `user-${Date.now()}`, ...body, createdAt: new Date().toISOString(), memberships: (body.memberships ?? []).map((membership: { tenantId: string; role: 'admin' | 'member' }) => { const tenant = tenants.find((item) => item.id === membership.tenantId); return { ...membership, tenantCode: tenant?.code ?? '', tenantName: tenant?.name ?? '' }; }) } as ManagedUser; users.push(user); data = user; }
  else if (path.match(/^\/admin\/users\/[^/]+$/) && method === 'PUT') { const user = users.find((item) => item.id === path.split('/').pop()); if (user) Object.assign(user, body); data = user; }
  else if (path.match(/^\/admin\/users\/[^/]+$/) && method === 'DELETE') { const index = users.findIndex((item) => item.id === path.split('/').pop()); if (index >= 0) users.splice(index, 1); data = undefined; }
  else if (path === '/admin/permission-groups' && method === 'GET') { const tenantId = String(url.searchParams.get('tenantId') ?? ''); data = permissionGroups.filter((group) => !tenantId || group.tenantId === tenantId); }
  else if (path === '/admin/permission-groups' && method === 'POST') { const group = { id: `perm-group-${Date.now()}`, ...body, createdAt: new Date().toISOString(), updatedAt: new Date().toISOString(), memberCount: 0 } as PermissionGroup; permissionGroups.unshift(group); data = group; }
  else if (path.match(/^\/admin\/permission-groups\/[^/]+$/) && method === 'PUT') { const group = permissionGroups.find((item) => item.id === path.split('/').pop()); if (group) Object.assign(group, body, { updatedAt: new Date().toISOString() }); data = group; }
  else if (path.match(/^\/admin\/permission-groups\/[^/]+$/) && method === 'DELETE') { const id = path.split('/').pop()!; permissionGroups.splice(0, permissionGroups.length, ...permissionGroups.filter((group) => group.id !== id)); for (const user of users) user.permissionGroupIds = (user.permissionGroupIds ?? []).filter((groupId) => groupId !== id); data = undefined; }
  else if (path === '/admin/audits') {
    const keyword = String(url.searchParams.get('q') ?? '').trim().toLowerCase();
    const methodFilter = String(url.searchParams.get('method') ?? '').trim().toUpperCase();
    const tenantFilter = String(url.searchParams.get('tenantId') ?? '').trim();
    const userFilter = String(url.searchParams.get('userId') ?? '').trim();
    const resourceFilter = String(url.searchParams.get('resourceType') ?? '').trim();
    const successFilter = url.searchParams.get('success');
    const startAt = url.searchParams.get('startAt');
    const endAt = url.searchParams.get('endAt');
    const filtered = audits.filter((audit) => {
      if (keyword && ![audit.id, audit.tenantId, audit.tenantCode, audit.tenantName, audit.userId, audit.username, audit.displayName, audit.method, audit.path, audit.route, audit.action, audit.resourceType, audit.resourceId, audit.error ?? ''].some((value) => value.toLowerCase().includes(keyword))) return false;
      if (methodFilter && audit.method !== methodFilter) return false;
      if (tenantFilter && audit.tenantId !== tenantFilter) return false;
      if (userFilter && audit.userId !== userFilter) return false;
      if (resourceFilter && audit.resourceType !== resourceFilter) return false;
      if (successFilter === 'true' && !audit.success) return false;
      if (successFilter === 'false' && audit.success) return false;
      if (startAt && audit.createdAt < startAt) return false;
      if (endAt && audit.createdAt > endAt) return false;
      return true;
    });
    data = page(filtered, url);
  }
  else if (path.match(/^\/admin\/audits\/[^/]+$/)) data = audits.find((audit) => audit.id === path.split('/').pop()) ?? audits[0];
  else data = {};

  persistMockState();
  return { data, status: 200, statusText: 'OK', headers: {}, config };
}

function typeOf(value: unknown): 'job' | 'dag' {
  return value === 'dag' ? 'dag' : 'job';
}

function backfillWindow(value: string, granularity: string) {
  const trimmed = String(value ?? '').trim();
  if (granularity === 'month') {
    const [year = 1970, month = 1] = trimmed.split('-').map(Number);
    const start = new Date(year, (month || 1) - 1, 1, 0, 0, 0);
    const end = new Date(year, (month || 1), 1, 0, 0, 0);
    return { start: formatBackfillDate(start), end: formatBackfillDate(end) };
  }
  const datePart = trimmed.slice(0, 10);
  const timePart = granularity === 'hour' ? trimmed.slice(11, 13) : '00';
  const [year = 1970, month = 1, day = 1] = datePart.split('-').map(Number);
  const start = new Date(year, (month || 1) - 1, day || 1, Number(timePart) || 0, 0, 0);
  const end = new Date(start.getTime());
  if (granularity === 'hour') end.setHours(end.getHours() + 1);
  else end.setDate(end.getDate() + 1);
  return { start: formatBackfillDate(start), end: formatBackfillDate(end) };
}

function formatBackfillDate(value: Date) {
  const pad = (part: number) => String(part).padStart(2, '0');
  return `${value.getFullYear()}-${pad(value.getMonth() + 1)}-${pad(value.getDate())} ${pad(value.getHours())}:${pad(value.getMinutes())}:${pad(value.getSeconds())}`;
}
