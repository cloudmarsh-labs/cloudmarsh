/**
 * Static reference model for the lakehouse architecture panorama.
 *
 * This file is intentionally independent from jobs, sources, tenants and any
 * backend response: the panorama is a product architecture illustration and
 * must render identically with zero jobs, pending requests or API failures.
 */

export type ArchStageId = 'app' | 'collect' | 'model' | 'source' | 'storage';
export type ArchIcon =
  | 'capture'
  | 'chart'
  | 'database'
  | 'engine'
  | 'format'
  | 'layer'
  | 'query'
  | 'stream'
  | 'table';

export interface ArchPoint {
  x: number;
  y: number;
  z: number;
}

export interface ArchStage {
  accent: number;
  accentCss: string;
  compact: { platformY: number; width: number; x: number; y: number };
  description: string;
  en: string;
  id: ArchStageId;
  order: string;
  title: string;
  wide: { platformY: number; width: number; x: number };
}

export interface ArchNode {
  compact: ArchPoint;
  description: string;
  icon: ArchIcon;
  id: string;
  name: string;
  role: string;
  stage: ArchStageId;
  wide: ArchPoint;
}

export interface ArchLink {
  from: string;
  to: string;
}

export const ARCH_STAGES: ArchStage[] = [
  {
    accent: 0x2563eb,
    accentCss: '#2563eb',
    compact: { platformY: 2.955, width: 9.2, x: 0, y: 4.4 },
    description: '业务数据库、消息队列与文档库中的原始数据。',
    en: 'DATA SOURCES',
    id: 'source',
    order: '01',
    title: '数据源',
    wide: { platformY: -4, width: 3.4, x: -9.4 },
  },
  {
    accent: 0x7c3aed,
    accentCss: '#7c3aed',
    compact: { platformY: 0.455, width: 9.2, x: 0, y: 1.9 },
    description: '使用 Flink 与 CDC 完成实时采集、转换和入湖写入。',
    en: 'DATA INGESTION',
    id: 'collect',
    order: '02',
    title: '数据采集',
    wide: { platformY: -4, width: 3.4, x: -5.3 },
  },
  {
    accent: 0x0d9488,
    accentCss: '#0d9488',
    compact: { platformY: -2.045, width: 9.2, x: 0, y: -0.6 },
    description: '以 Iceberg 表格式承载可靠的湖仓数据。',
    en: 'LAKEHOUSE STORAGE',
    id: 'storage',
    order: '03',
    title: '湖仓存储',
    wide: { platformY: -4, width: 3.8, x: -1 },
  },
  {
    accent: 0xd97706,
    accentCss: '#d97706',
    compact: { platformY: -4.545, width: 9.2, x: 0, y: -3.1 },
    description: '按 ODS → DWD → DWS → ADS 逐层加工，形成可复用数据资产。',
    en: 'DATA MODELING',
    id: 'model',
    order: '04',
    title: '数据建模',
    wide: { platformY: -4, width: 5.4, x: 4.3 },
  },
  {
    accent: 0xbe123c,
    accentCss: '#be123c',
    compact: { platformY: -7.045, width: 9.2, x: 0, y: -5.6 },
    description: '通过查询引擎与分析数据库支撑 BI 报表和业务应用。',
    en: 'DATA APPLICATIONS',
    id: 'app',
    order: '05',
    title: '数据应用',
    wide: { platformY: -4, width: 3.4, x: 9.4 },
  },
];

export const ARCH_NODES: ArchNode[] = [
  {
    compact: { x: -2.75, y: 4.4, z: 0.15 },
    description: '业务库与事务数据，通过 JDBC 批量同步或 CDC 增量接入湖仓。',
    icon: 'database',
    id: 'mysql',
    name: 'MySQL',
    role: '关系型数据库',
    stage: 'source',
    wide: { x: -9.4, y: 2.4, z: 0.2 },
  },
  {
    compact: { x: 0, y: 4.4, z: -0.2 },
    description: '实时事件与日志消息流，作为流式入湖的数据源。',
    icon: 'stream',
    id: 'kafka',
    name: 'Kafka',
    role: '消息队列',
    stage: 'source',
    wide: { x: -9.4, y: 0, z: -0.2 },
  },
  {
    compact: { x: 2.75, y: 4.4, z: 0.15 },
    description: '半结构化文档数据，经 CDC 捕获变更后写入湖仓。',
    icon: 'database',
    id: 'mongodb',
    name: 'MongoDB',
    role: '文档数据库',
    stage: 'source',
    wide: { x: -9.4, y: -2.4, z: 0.2 },
  },
  {
    compact: { x: -1.4, y: 1.9, z: 0.05 },
    description: '统一的流批计算引擎，承担数据抽取、转换与湖仓写入。',
    icon: 'engine',
    id: 'flink',
    name: 'Flink',
    role: '流批计算引擎',
    stage: 'collect',
    wide: { x: -5.3, y: 1.6, z: 0.05 },
  },
  {
    compact: { x: 1.4, y: 1.9, z: 0.15 },
    description: '捕获数据库增量变更日志，实现低延迟、不丢数据的同步。',
    icon: 'capture',
    id: 'cdc',
    name: 'CDC',
    role: '变更数据捕获',
    stage: 'collect',
    wide: { x: -5.3, y: -1.6, z: 0.15 },
  },
  {
    compact: { x: 0, y: -0.6, z: 0.05 },
    description: '开放湖仓表格式，支持快照、模式演进与时间旅行查询。',
    icon: 'format',
    id: 'iceberg',
    name: 'Iceberg',
    role: '开放表格式',
    stage: 'storage',
    wide: { x: -1, y: 0, z: 0.05 },
  },
  {
    compact: { x: -3.45, y: -3.1, z: 0.1 },
    description: '原始数据层：贴源存放业务明细与变更记录，保留最完整的数据口径。',
    icon: 'layer',
    id: 'ods',
    name: 'ODS',
    role: '原始数据层',
    stage: 'model',
    wide: { x: 2.75, y: -2.4, z: -0.1 },
  },
  {
    compact: { x: -1.15, y: -3.1, z: -0.1 },
    description: '明细数据层：完成清洗、去重、规范化后的明细事实数据。',
    icon: 'layer',
    id: 'dwd',
    name: 'DWD',
    role: '明细数据层',
    stage: 'model',
    wide: { x: 2.75, y: 2.4, z: 0.15 },
  },
  {
    compact: { x: 1.15, y: -3.1, z: -0.1 },
    description: '汇总数据层：按主题与时间粒度聚合的宽表和汇总指标。',
    icon: 'layer',
    id: 'dws',
    name: 'DWS',
    role: '汇总数据层',
    stage: 'model',
    wide: { x: 5.85, y: 2.4, z: 0.15 },
  },
  {
    compact: { x: 3.45, y: -3.1, z: 0.1 },
    description: '应用数据层：面向报表、看板与数据接口的应用结果数据。',
    icon: 'layer',
    id: 'ads',
    name: 'ADS',
    role: '应用数据层',
    stage: 'model',
    wide: { x: 5.85, y: -2.4, z: -0.1 },
  },
  {
    compact: { x: -2.75, y: -5.6, z: 0.1 },
    description: '跨湖仓表的分布式 SQL 查询引擎，服务即席分析与联邦查询。',
    icon: 'query',
    id: 'trino',
    name: 'Trino',
    role: '交互式查询',
    stage: 'app',
    wide: { x: 9.4, y: 2.4, z: 0.1 },
  },
  {
    compact: { x: 0, y: -5.6, z: -0.2 },
    description: '面向高并发聚合查询的实时分析数据库，承载低延迟分析场景。',
    icon: 'chart',
    id: 'clickhouse',
    name: 'ClickHouse',
    role: '实时分析数据库',
    stage: 'app',
    wide: { x: 9.4, y: 0, z: -0.2 },
  },
  {
    compact: { x: 2.75, y: -5.6, z: 0.1 },
    description: '面向业务人员的可视化报表、看板与自助分析入口。',
    icon: 'table',
    id: 'bi',
    name: 'BI',
    role: '报表与看板',
    stage: 'app',
    wide: { x: 9.4, y: -2.4, z: 0.1 },
  },
];

export const ARCH_LINKS: ArchLink[] = [
  // 数据源 → 数据采集
  { from: 'mysql', to: 'flink' },
  { from: 'mysql', to: 'cdc' },
  { from: 'kafka', to: 'flink' },
  { from: 'kafka', to: 'cdc' },
  { from: 'mongodb', to: 'cdc' },
  // 数据采集 → 湖仓存储
  { from: 'flink', to: 'iceberg' },
  { from: 'cdc', to: 'iceberg' },
  // 湖仓存储 → 数据建模
  { from: 'iceberg', to: 'ods' },
  // 数据建模内部分层
  { from: 'ods', to: 'dwd' },
  { from: 'dwd', to: 'dws' },
  { from: 'dws', to: 'ads' },
  // 数据建模 → 数据应用
  { from: 'ads', to: 'trino' },
  { from: 'ads', to: 'clickhouse' },
  { from: 'ads', to: 'bi' },
];

export const ARCH_STAGE_BY_ID = new Map(
  ARCH_STAGES.map((stage) => [stage.id, stage]),
);

export const ARCH_NODE_BY_ID = new Map(
  ARCH_NODES.map((node) => [node.id, node]),
);

export function stageOfNode(nodeId: string): ArchStage | undefined {
  const node = ARCH_NODE_BY_ID.get(nodeId);
  return node ? ARCH_STAGE_BY_ID.get(node.stage) : undefined;
}

export function upstreamOf(nodeId: string): ArchNode[] {
  return ARCH_LINKS.filter((link) => link.to === nodeId)
    .map((link) => ARCH_NODE_BY_ID.get(link.from))
    .filter((node): node is ArchNode => Boolean(node));
}

export function downstreamOf(nodeId: string): ArchNode[] {
  return ARCH_LINKS.filter((link) => link.from === nodeId)
    .map((link) => ARCH_NODE_BY_ID.get(link.to))
    .filter((node): node is ArchNode => Boolean(node));
}
