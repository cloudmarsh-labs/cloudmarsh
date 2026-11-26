import type {
  QueryPriority,
  QueryQueueEntry,
  QueryQueueOverview,
  QueryResourceGroup,
  SubmitQueryQueueInput,
} from './queryQueue';

export const QUERY_RESOURCE_GROUPS: QueryResourceGroup[] = [
  {
    available: true,
    concurrency: 6,
    cpuCores: 16,
    description: '交互分析、临时取数和明细核对',
    estimatedWaitSeconds: 12,
    id: 'adhoc',
    maxRuntimeSeconds: 1800,
    memoryGb: 64,
    name: '即席分析',
    tags: ['交互查询', '30 分钟'],
    waiting: 0,
    running: 0,
  },
  {
    available: true,
    concurrency: 3,
    cpuCores: 32,
    description: '跨分区汇总、月95与业务贡献',
    estimatedWaitSeconds: 48,
    id: 'batch',
    maxRuntimeSeconds: 7200,
    memoryGb: 128,
    name: '批量计算',
    tags: ['重查询', '2 小时'],
    waiting: 0,
    running: 0,
  },
  {
    available: true,
    concurrency: 2,
    cpuCores: 8,
    description: '节点、机房及特殊算法专项核查',
    estimatedWaitSeconds: 35,
    id: 'business',
    maxRuntimeSeconds: 3600,
    memoryGb: 48,
    name: '业务专项',
    tags: ['业务口径', '1 小时'],
    waiting: 0,
    running: 0,
  },
];

const DEMO_GROUPS = QUERY_RESOURCE_GROUPS.map((group) => ({
  ...group,
  tags: [...group.tags],
}));

function minuteAgo(minutes: number) {
  return new Date(Date.now() - minutes * 60_000).toISOString();
}

function seedActiveQueries(): QueryQueueEntry[] {
  return [
    {
      catalog: 'lakehouse',
      groupId: 'batch',
      groupName: '批量计算',
      id: 'qjob-business-month',
      owner: 'tenant-growth',
      position: 1,
      priority: 'normal',
      sqlPreview:
        'SELECT first_name, total_contribution_month_95 FROM lakehouse.business_data_agg.ads_traffic_data_zcdn_month_95_di WHERE calc_day >= DATE \'2026-06-01\'',
      status: 'queued',
      submittedAt: minuteAgo(4),
      submitter: '王鹏',
    },
    {
      catalog: 'warehouse',
      groupId: 'adhoc',
      groupName: '即席分析',
      id: 'qjob-orders-detail',
      owner: 'tenant-growth',
      priority: 'interactive',
      sqlPreview:
        'SELECT order_id, amount FROM lakehouse.ods.orders WHERE dt >= DATE \'2026-11-20\'',
      status: 'running',
      startedAt: minuteAgo(1),
      submittedAt: minuteAgo(2),
      submitter: '李思雨',
    },
    {
      catalog: 'lakehouse',
      groupId: 'business',
      groupName: '业务专项',
      id: 'qjob-growth-peak',
      owner: 'tenant-growth',
      priority: 'normal',
      sqlPreview:
        'SELECT first_name, SUM(max_atribute) FROM lakehouse.business_data_agg.ads_traffic_data_prov_max_day_mf WHERE first_name LIKE \'KA%\' GROUP BY first_name',
      status: 'running',
      startedAt: minuteAgo(3),
      submittedAt: minuteAgo(5),
      submitter: '周辰',
    },
  ];
}

function seedRecentQueries(): QueryQueueEntry[] {
  return [
    {
      catalog: 'lakehouse',
      durationMs: 2860,
      groupId: 'business',
      groupName: '业务专项',
      id: 'qjob-growth-95-done',
      owner: 'tenant-growth',
      priority: 'normal',
      queryId: 'demo-query-0095',
      rowCount: 18,
      sqlPreview:
        'SELECT first_name, AVG(max_atribute) FROM lakehouse.business_data_agg.ads_traffic_data_95_day_mf WHERE timestmp_day >= DATE \'2026-06-01\' GROUP BY first_name',
      status: 'success',
      startedAt: minuteAgo(10),
      submittedAt: minuteAgo(11),
      finishedAt: minuteAgo(9),
      submitter: '赵宁',
    },
    {
      catalog: 'lakehouse',
      durationMs: 1180,
      groupId: 'adhoc',
      groupName: '即席分析',
      id: 'qjob-zacdn-special-done',
      owner: 'tenant-growth',
      priority: 'interactive',
      queryId: 'demo-query-0094',
      rowCount: 12,
      sqlPreview:
        'SELECT first_name, contribution_month_95 FROM lakehouse.business_data_agg.ads_traffic_data_za_carrier_month_95_di WHERE calc_day >= DATE \'2026-06-01\'',
      status: 'success',
      startedAt: minuteAgo(17),
      submittedAt: minuteAgo(17),
      finishedAt: minuteAgo(16),
      submitter: '陈立',
    },
  ];
}

class QueryQueueDemo {
  active: QueryQueueEntry[] = seedActiveQueries();

  recent: QueryQueueEntry[] = seedRecentQueries();

  private sequence = 100;

  private groups() {
    return DEMO_GROUPS.map((group) => ({
      ...group,
      running: this.active.filter(
        (item) => item.groupId === group.id && item.status === 'running',
      ).length,
      waiting: this.active.filter(
        (item) => item.groupId === group.id && item.status === 'queued',
      ).length,
    }));
  }

  private syncPositions() {
    for (const group of DEMO_GROUPS) {
      this.active
        .filter((item) => item.groupId === group.id && item.status === 'queued')
        .sort((left, right) => {
          if (left.priority !== right.priority) {
            return left.priority === 'interactive' ? -1 : 1;
          }
          return left.submittedAt.localeCompare(right.submittedAt);
        })
        .forEach((item, index) => {
          item.position = index + 1;
        });
    }
  }

  overview(): QueryQueueOverview {
    this.syncPositions();
    const groups = this.groups();
    const waiting = this.active.filter((item) => item.status === 'queued').length;
    const running = groups.reduce((sum, group) => sum + group.running, 0);
    const successToday =
      42 + this.recent.filter((item) => item.status === 'success').length;
    return {
      active: this.active.map((item) => ({ ...item })),
      recent: this.recent.map((item) => ({ ...item })),
      refreshedAt: new Date().toISOString(),
      resources: {
        groups,
        refreshedAt: new Date().toISOString(),
        stats: {
          p95WaitSeconds: 24,
          running,
          successToday,
          waiting,
        },
      },
    };
  }

  resources() {
    return this.overview().resources;
  }

  submit(input: SubmitQueryQueueInput) {
    const group = this.groups().find((item) => item.id === input.groupId);
    if (!group) throw new Error('所选查询资源分组不可用');
    this.sequence += 1;
    const priority: QueryPriority = input.priority;
    const entry: QueryQueueEntry = {
      catalog: input.catalog,
      groupId: group.id,
      groupName: group.name,
      id: `qjob-demo-${this.sequence}`,
      owner: 'tenant-growth',
      priority,
      sqlPreview: input.sql.replace(/\s+/g, ' ').trim(),
      status: 'queued',
      submittedAt: new Date().toISOString(),
      submitter: '平台管理员',
    };
    this.active.unshift(entry);
    this.syncPositions();
    return { ...entry };
  }

  cancel(id: string) {
    const entry = this.active.find((item) => item.id === id);
    if (!entry) throw new Error('队列中的查询不存在或已经结束');
    entry.status = 'cancelled';
    entry.finishedAt = new Date().toISOString();
    entry.queuedMs = entry.startedAt
      ? new Date(entry.startedAt).getTime() -
        new Date(entry.submittedAt).getTime()
      : undefined;
    entry.durationMs = entry.startedAt
      ? new Date(entry.finishedAt).getTime() -
        new Date(entry.startedAt).getTime()
      : 0;
    this.active = this.active.filter((item) => item.id !== id);
    this.recent.unshift({ ...entry });
    return { ...entry };
  }
}

export const queryQueueDemo = new QueryQueueDemo();
