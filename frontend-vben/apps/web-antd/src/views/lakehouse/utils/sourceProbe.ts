export type SourceProbeKind = 'collection' | 'table' | 'topic';

export interface SourceProbeColumn {
  dataIndex?: string;
  key: string;
  title: string;
  width?: number;
}

export interface SourceProbeLabels {
  action: string;
  discover: string;
  discoverFailed: string;
  discoverSuccess: (count: number) => string;
  loadFailed: string;
  nameHeader: string;
  searchPlaceholder: string;
  showDatabase: boolean;
  title: string;
}

export function sourceProbeKind(type?: string | null): SourceProbeKind {
  const normalized = String(type ?? '').trim().toLowerCase();
  if (normalized === 'kafka') return 'topic';
  if (normalized === 'mongodb') return 'collection';
  return 'table';
}

export function sourceProbeLabels(type?: string | null): SourceProbeLabels {
  const kind = sourceProbeKind(type);
  if (kind === 'topic') {
    return {
      action: '探测 Topic',
      discover: '重新探测 Topic',
      discoverFailed: '探测 Topic 失败',
      discoverSuccess: (count) => `探测完成，发现 ${count} 个 Topic`,
      loadFailed: 'Topic 加载失败',
      nameHeader: 'Topic',
      searchPlaceholder: '搜索 Topic',
      showDatabase: false,
      title: 'Topic',
    };
  }
  if (kind === 'collection') {
    return {
      action: '探测集合',
      discover: '重新探测集合',
      discoverFailed: '探测集合失败',
      discoverSuccess: (count) => `探测完成，发现 ${count} 个集合`,
      loadFailed: '集合加载失败',
      nameHeader: '集合',
      searchPlaceholder: '搜索集合名',
      showDatabase: true,
      title: '集合',
    };
  }
  return {
    action: '探表',
    discover: '重新探表',
    discoverFailed: '探表失败',
    discoverSuccess: (count) => `探测完成，发现 ${count} 张表`,
    loadFailed: '源表加载失败',
    nameHeader: '表名',
    searchPlaceholder: '搜索库名 / 表名',
    showDatabase: true,
    title: '源表',
  };
}

/** Kafka only has topics; never surface its backend placeholder database. */
export function sourceProbeDatabaseNames(
  type: string | null | undefined,
  names?: string[] | null,
): string[] {
  if (!sourceProbeLabels(type).showDatabase) return [];
  return [
    ...new Set(
      (Array.isArray(names) ? names : [])
        .map((name) => String(name ?? '').trim())
        .filter(Boolean),
    ),
  ];
}

export function sourceProbeTableColumns(
  type?: string | null,
): SourceProbeColumn[] {
  const labels = sourceProbeLabels(type);
  const kind = sourceProbeKind(type);
  const columns: SourceProbeColumn[] = [];
  if (labels.showDatabase) {
    columns.push({
      dataIndex: 'databaseName',
      key: 'databaseName',
      title: '数据库',
      width: 160,
    });
  }
  columns.push({
    dataIndex: 'tableName',
    key: 'tableName',
    title: labels.nameHeader,
    width: 220,
  });
  if (kind !== 'topic') {
    columns.push(
      {
        dataIndex: 'primaryKey',
        key: 'primaryKey',
        title: '主键',
        width: 140,
      },
      {
        dataIndex: 'updateColumn',
        key: 'updateColumn',
        title: '更新时间字段',
        width: 160,
      },
    );
  }
  columns.push({
    dataIndex: 'lastDiscoveredAt',
    key: 'lastDiscoveredAt',
    title: '最近探测',
  });
  return columns;
}
