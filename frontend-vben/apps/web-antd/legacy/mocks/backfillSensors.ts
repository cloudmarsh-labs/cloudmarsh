// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import type {
  BackfillSensor,
  BackfillSensorCanonicalRangeType,
  BackfillSensorEvent,
  BackfillSensorEventStatus,
  BackfillSensorEventTimeWindow,
  BackfillSensorGranularity,
  BackfillSensorSummary,
  BackfillSensorTableDetail,
  BackfillSensorTableSummary,
  BackfillSensorTriggerTarget,
  BackfillSensorTriggerType
} from '../types/backfill-sensors'
import {
  backfillSensorIntervalLabel,
  backfillSensorScanIntervalLabel,
  buildBackfillSensorRangeSummary,
  deriveBackfillSensorInterval
} from '../components/backfill-sensors/backfillSensorPresentation'

interface MockBackfillSensorTableSummaryRecord extends BackfillSensorTableSummary {
  latestWrite: string
}

interface MockBackfillSensorTableDetailRecord extends BackfillSensorTableDetail {
  latestWrite: string
}

interface MockBackfillSensorTableRecord {
  summary: MockBackfillSensorTableSummaryRecord
  detail: MockBackfillSensorTableDetailRecord
}

interface MockBackfillSensorTriggerTargetDetail extends BackfillSensorTriggerTarget {
  type: BackfillSensorTriggerType
  path: string
  owner: string
  status: string
  description: string
}

interface MockBackfillSensorTriggerTargetRecord {
  summary: BackfillSensorTriggerTarget
  detail: MockBackfillSensorTriggerTargetDetail
}

interface MockBackfillSensorTriggerTargetRef {
  type: BackfillSensorTriggerType
  id: string
  name: string
}

interface MockBackfillSensorRangeDetail {
  type: BackfillSensorCanonicalRangeType
  recentWindowCount?: number
  specificTimeValues?: string[]
  timeRangeStart?: string
  timeRangeEnd?: string
}

interface MockBackfillSensorSummaryRecord {
  id: string
  name: string
  cronJobName?: string
  tableId: string
  catalog: string
  database: string
  table: string
  timeField: string
  granularity: BackfillSensor['granularity']
  triggerTarget: MockBackfillSensorTriggerTargetRef
  status: BackfillSensor['status']
  lastScanAt: string
  lastEventAt: string
  lastResult: string
  eventCount: number
}

interface MockBackfillSensorDetailRecord {
  strategy: BackfillSensor['strategy']
  isTimePartitionKey: boolean
  partitionTransform?: string
  range: MockBackfillSensorRangeDetail
  scanIntervalSeconds: number
  createdAt: string
  updatedAt: string
}

interface MockBackfillSensorRecord {
  summary: MockBackfillSensorSummaryRecord
  detail: MockBackfillSensorDetailRecord
  triggerTarget: MockBackfillSensorTriggerTargetDetail
}

interface MockBackfillSensorRunDetail {
  type: 'job_run' | 'dag_run'
  id: string
  label: string
  path: string
  status: string
}

interface MockBackfillSensorEventSummaryRecord {
  id: string
  sensorId: string
  happenedAt: string
  catalog: string
  databaseName: string
  tableName: string
  timeField: string
  granularity: BackfillSensorGranularity
  timeBucketValue: string
  status: BackfillSensorEventStatus
  message: string
}

interface MockBackfillSensorEventDetailRecord {
  snapshotId: string
  operation: string
  detail: string
  runtimeVariables?: Record<string, string>
  triggerRun?: MockBackfillSensorRunDetail
}

interface MockBackfillSensorEventRecord {
  summary: MockBackfillSensorEventSummaryRecord
  detail: MockBackfillSensorEventDetailRecord
  triggerTarget: MockBackfillSensorTriggerTargetDetail
}

export const mockBackfillSensorTableRecords: MockBackfillSensorTableRecord[] = [
  {
    summary: {
      id: 'bfs-table-collector',
      catalog: 'lakehouse',
      database: 'mysql_sync_sample',
      table: 'collector',
      latestWrite: '2026-06-29 09:11:18'
    },
    detail: {
      id: 'bfs-table-collector',
      catalog: 'lakehouse',
      database: 'mysql_sync_sample',
      table: 'collector',
      latestWrite: '2026-06-29 09:11:18',
      defaultDataFileFormat: 'PARQUET',
      dataFileStrategySupported: true,
      partitionFields: ['dt'],
      timeFields: [
        {
          name: 'dt',
          dataType: 'DATE',
          isPartitionKey: true,
          partitionTransform: 'day',
          supportedGranularities: ['month', 'day'],
          partitionStrategyGranularities: ['month', 'day'],
          dataFileStrategyGranularities: ['month', 'day']
        },
        {
          name: 'updated_at',
          dataType: 'TIMESTAMP',
          isPartitionKey: false,
          supportedGranularities: ['month', 'day', 'hour'],
          partitionStrategyGranularities: [],
          dataFileStrategyGranularities: ['month', 'day', 'hour']
        }
      ]
    }
  },
  {
    summary: {
      id: 'bfs-table-aggcollector-real-isp',
      catalog: 'lakehouse',
      database: 'mysql_sync_sample',
      table: 'aggcollector_real_isp',
      latestWrite: '2026-06-28 22:18:11'
    },
    detail: {
      id: 'bfs-table-aggcollector-real-isp',
      catalog: 'lakehouse',
      database: 'mysql_sync_sample',
      table: 'aggcollector_real_isp',
      latestWrite: '2026-06-28 22:18:11',
      defaultDataFileFormat: 'ORC',
      dataFileStrategySupported: false,
      dataFileStrategyReason: '当前表默认数据文件格式为 ORC，暂不支持按增量 data file 精确读取业务时间字段',
      partitionFields: ['dt'],
      timeFields: [
        {
          name: 'dt',
          dataType: 'DATE',
          isPartitionKey: true,
          partitionTransform: 'day',
          supportedGranularities: ['month', 'day'],
          partitionStrategyGranularities: ['month', 'day'],
          dataFileStrategyGranularities: []
        },
        {
          name: 'created_at',
          dataType: 'TIMESTAMP',
          isPartitionKey: false,
          supportedGranularities: ['month', 'day', 'hour'],
          partitionStrategyGranularities: [],
          dataFileStrategyGranularities: []
        }
      ]
    }
  },
  {
    summary: {
      id: 'bfs-table-traffic-hourly',
      catalog: 'lakehouse',
      database: 'dwd',
      table: 'traffic_hourly',
      latestWrite: '2026-06-29 08:02:02'
    },
    detail: {
      id: 'bfs-table-traffic-hourly',
      catalog: 'lakehouse',
      database: 'dwd',
      table: 'traffic_hourly',
      latestWrite: '2026-06-29 08:02:02',
      defaultDataFileFormat: 'PARQUET',
      dataFileStrategySupported: true,
      partitionFields: ['biz_date', 'hour_bucket'],
      timeFields: [
        {
          name: 'event_time',
          dataType: 'TIMESTAMP',
          isPartitionKey: false,
          supportedGranularities: ['month', 'day', 'hour'],
          partitionStrategyGranularities: [],
          dataFileStrategyGranularities: ['month', 'day', 'hour']
        },
        {
          name: 'biz_date',
          dataType: 'DATE',
          isPartitionKey: true,
          partitionTransform: 'day',
          supportedGranularities: ['month', 'day'],
          partitionStrategyGranularities: ['month', 'day'],
          dataFileStrategyGranularities: ['month', 'day']
        },
        {
          name: 'hour_bucket',
          dataType: 'TIMESTAMP',
          isPartitionKey: true,
          partitionTransform: 'hour',
          supportedGranularities: ['month', 'day', 'hour'],
          partitionStrategyGranularities: ['month', 'day', 'hour'],
          dataFileStrategyGranularities: ['month', 'day', 'hour']
        }
      ]
    }
  },
  {
    summary: {
      id: 'bfs-table-server-profile',
      catalog: 'lakehouse',
      database: 'dim',
      table: 'server_profile',
      latestWrite: '2026-06-29 01:20:00'
    },
    detail: {
      id: 'bfs-table-server-profile',
      catalog: 'lakehouse',
      database: 'dim',
      table: 'server_profile',
      latestWrite: '2026-06-29 01:20:00',
      defaultDataFileFormat: 'PARQUET',
      dataFileStrategySupported: true,
      partitionFields: [],
      timeFields: [
        {
          name: 'updated_at',
          dataType: 'TIMESTAMP',
          isPartitionKey: false,
          supportedGranularities: ['month', 'day', 'hour'],
          partitionStrategyGranularities: [],
          dataFileStrategyGranularities: ['month', 'day', 'hour']
        },
        {
          name: 'created_at',
          dataType: 'TIMESTAMP',
          isPartitionKey: false,
          supportedGranularities: ['month', 'day', 'hour'],
          partitionStrategyGranularities: [],
          dataFileStrategyGranularities: ['month', 'day', 'hour']
        }
      ]
    }
  },
  {
    summary: {
      id: 'bfs-table-legacy-orders',
      catalog: 'lakehouse',
      database: 'legacy',
      table: 'orders_orc',
      latestWrite: '2026-06-27 18:40:12'
    },
    detail: {
      id: 'bfs-table-legacy-orders',
      catalog: 'lakehouse',
      database: 'legacy',
      table: 'orders_orc',
      latestWrite: '2026-06-27 18:40:12',
      defaultDataFileFormat: 'ORC',
      dataFileStrategySupported: false,
      dataFileStrategyReason: '当前表默认数据文件格式为 ORC，暂不支持按增量 data file 精确读取业务时间字段',
      partitionFields: [],
      timeFields: [
        {
          name: 'created_at',
          dataType: 'TIMESTAMP',
          isPartitionKey: false,
          supportedGranularities: ['month', 'day', 'hour'],
          partitionStrategyGranularities: [],
          dataFileStrategyGranularities: []
        }
      ]
    }
  }
]

export const mockBackfillSensorTables: BackfillSensorTableSummary[] = mockBackfillSensorTableRecords.map(
  ({ summary }) => summary
)

export const mockBackfillSensorTableDetails: BackfillSensorTableDetail[] = mockBackfillSensorTableRecords.map(
  ({ detail }) => detail
)

export const mockBackfillSensorTableDetailsById = indexById(
  mockBackfillSensorTableRecords.map(({ detail }) => detail)
)

export const mockBackfillSensorTriggerTargetRecords: Record<
  BackfillSensorTriggerType,
  MockBackfillSensorTriggerTargetRecord[]
> = {
  job: [
    {
      summary: { id: 'job-ads-traffic-day', name: 'ads-traffic-day' },
      detail: {
        type: 'job',
        id: 'job-ads-traffic-day',
        name: 'ads-traffic-day',
        path: '/jobs/job-ads-traffic-day',
        owner: 'ads-team',
        status: 'published',
        description: '每日汇总站点流量并生成 ADS 指标。'
      }
    },
    {
      summary: { id: 'job-hourly-traffic-rollup', name: 'dwd-hourly-traffic-rollup' },
      detail: {
        type: 'job',
        id: 'job-hourly-traffic-rollup',
        name: 'dwd-hourly-traffic-rollup',
        path: '/jobs/job-hourly-traffic-rollup',
        owner: 'traffic-etl',
        status: 'published',
        description: '按小时聚合流量明细并回填宽表。'
      }
    },
    {
      summary: { id: 'job-server-profile-monthly', name: 'dim-server-profile-monthly' },
      detail: {
        type: 'job',
        id: 'job-server-profile-monthly',
        name: 'dim-server-profile-monthly',
        path: '/jobs/job-server-profile-monthly',
        owner: 'dim-team',
        status: 'draft',
        description: '按月刷新服务器画像维表。'
      }
    }
  ],
  dag: [
    {
      summary: { id: 'dag-network-quality', name: '网络质量指标 DAG' },
      detail: {
        type: 'dag',
        id: 'dag-network-quality',
        name: '网络质量指标 DAG',
        path: '/dags/dag-network-quality',
        owner: 'network-ops',
        status: 'active',
        description: '串联网络质量原子任务、聚合任务和修复任务。'
      }
    },
    {
      summary: { id: 'dag-business-daily', name: '经营日报 DAG' },
      detail: {
        type: 'dag',
        id: 'dag-business-daily',
        name: '经营日报 DAG',
        path: '/dags/dag-business-daily',
        owner: 'ops-bi',
        status: 'paused',
        description: '面向经营日报的统一日调度编排。'
      }
    },
    {
      summary: { id: 'dag-traffic-repair', name: '流量修复 DAG' },
      detail: {
        type: 'dag',
        id: 'dag-traffic-repair',
        name: '流量修复 DAG',
        path: '/dags/dag-traffic-repair',
        owner: 'traffic-etl',
        status: 'draft',
        description: '针对小时流量补写和重跑场景的修复链路。'
      }
    }
  ]
}

export const mockBackfillSensorTriggerTargets: Record<BackfillSensorTriggerType, BackfillSensorTriggerTarget[]> = {
  job: mockBackfillSensorTriggerTargetRecords.job.map(({ summary }) => summary),
  dag: mockBackfillSensorTriggerTargetRecords.dag.map(({ summary }) => summary)
}

export const mockBackfillSensorTriggerTargetDetails: Record<
  BackfillSensorTriggerType,
  MockBackfillSensorTriggerTargetDetail[]
> = {
  job: mockBackfillSensorTriggerTargetRecords.job.map(({ detail }) => detail),
  dag: mockBackfillSensorTriggerTargetRecords.dag.map(({ detail }) => detail)
}

export const mockBackfillSensorRecords: MockBackfillSensorRecord[] = [
  {
    summary: {
      id: 'sensor-collector-dt',
      name: 'collector 历史分区感知',
      tableId: 'bfs-table-collector',
      catalog: 'lakehouse',
      database: 'mysql_sync_sample',
      table: 'collector',
      timeField: 'dt',
      granularity: 'day',
      triggerTarget: triggerTargetRef('job', 'job-ads-traffic-day'),
      status: 'active',
      lastScanAt: '2026-06-29 09:12:41',
      lastEventAt: '2026-06-29 09:11:18',
      lastResult: '发现新增日分区提交，已触发任务',
      eventCount: 4
    },
    detail: {
      strategy: 'partition',
      isTimePartitionKey: true,
      partitionTransform: 'day',
      range: {
        type: 'recent_windows',
        recentWindowCount: 3
      },
      scanIntervalSeconds: 3600,
      createdAt: '2026-06-27T02:30:00.000Z',
      updatedAt: '2026-06-29T01:12:41.000Z'
    },
    triggerTarget: requireTriggerTargetDetail('job', 'job-ads-traffic-day')
  },
  {
    summary: {
      id: 'sensor-traffic-hourly-specific',
      name: '小时汇总指定时点回溯',
      tableId: 'bfs-table-traffic-hourly',
      catalog: 'lakehouse',
      database: 'dwd',
      table: 'traffic_hourly',
      timeField: 'hour_bucket',
      granularity: 'hour',
      triggerTarget: triggerTargetRef('job', 'job-hourly-traffic-rollup'),
      status: 'active',
      lastScanAt: '2026-06-29 08:03:19',
      lastEventAt: '2026-06-29 08:02:02',
      lastResult: '指定小时窗口检测到补写，已触发任务',
      eventCount: 1
    },
    detail: {
      strategy: 'partition',
      isTimePartitionKey: true,
      partitionTransform: 'hour',
      range: {
        type: 'specific_times',
        specificTimeValues: ['2026-06-29 06:00:00', '2026-06-29 07:00:00']
      },
      scanIntervalSeconds: 3600,
      createdAt: '2026-06-27T04:15:00.000Z',
      updatedAt: '2026-06-29T00:03:19.000Z'
    },
    triggerTarget: requireTriggerTargetDetail('job', 'job-hourly-traffic-rollup')
  },
  {
    summary: {
      id: 'sensor-isp-fixed-range',
      name: '运营商数据固定窗口补偿',
      tableId: 'bfs-table-aggcollector-real-isp',
      catalog: 'lakehouse',
      database: 'mysql_sync_sample',
      table: 'aggcollector_real_isp',
      timeField: 'dt',
      granularity: 'day',
      triggerTarget: triggerTargetRef('dag', 'dag-network-quality'),
      status: 'paused',
      lastScanAt: '2026-06-28 23:40:00',
      lastEventAt: '2026-06-28 22:18:11',
      lastResult: '已暂停',
      eventCount: 1
    },
    detail: {
      strategy: 'partition',
      isTimePartitionKey: true,
      partitionTransform: 'day',
      range: {
        type: 'time_range',
        timeRangeStart: '2026-06-20',
        timeRangeEnd: '2026-06-27'
      },
      scanIntervalSeconds: 21600,
      createdAt: '2026-06-26T10:20:00.000Z',
      updatedAt: '2026-06-28T15:40:00.000Z'
    },
    triggerTarget: requireTriggerTargetDetail('dag', 'dag-network-quality')
  },
  {
    summary: {
      id: 'sensor-profile-monthly',
      name: '服务器画像月粒度回溯',
      tableId: 'bfs-table-server-profile',
      catalog: 'lakehouse',
      database: 'dim',
      table: 'server_profile',
      timeField: 'updated_at',
      granularity: 'month',
      triggerTarget: triggerTargetRef('dag', 'dag-business-daily'),
      status: 'error',
      lastScanAt: '2026-06-29 01:20:00',
      lastEventAt: '2026-06-29 01:20:00',
      lastResult: '最近一次触发失败：目标 DAG 当前不可运行',
      eventCount: 1
    },
    detail: {
      strategy: 'data_files',
      isTimePartitionKey: false,
      range: {
        type: 'recent_windows',
        recentWindowCount: 2
      },
      scanIntervalSeconds: 43200,
      createdAt: '2026-06-25T08:00:00.000Z',
      updatedAt: '2026-06-28T17:20:00.000Z'
    },
    triggerTarget: requireTriggerTargetDetail('dag', 'dag-business-daily')
  }
]

export const mockBackfillSensorSummaries: BackfillSensorSummary[] = mockBackfillSensorRecords.map((record) =>
  toBackfillSensorSummary(record)
)

export const mockBackfillSensorDetailsById = indexById(
  mockBackfillSensorRecords.map(({ summary, detail, triggerTarget }) => ({
    id: summary.id,
    tableId: summary.tableId,
    catalog: summary.catalog,
    database: summary.database,
    table: summary.table,
    timeField: summary.timeField,
    granularity: summary.granularity,
    triggerTarget,
    ...detail
  }))
)

export const mockBackfillSensors: BackfillSensor[] = mockBackfillSensorRecords.map((record) => toBackfillSensor(record))

export const mockBackfillSensorEventRecords: MockBackfillSensorEventRecord[] = [
  {
    summary: {
      id: 'evt-collector-0',
      sensorId: 'sensor-collector-dt',
      happenedAt: '2026-06-29T01:18:05.000Z',
      catalog: 'lakehouse',
      databaseName: 'mysql_sync_sample',
      tableName: 'collector',
      timeField: 'dt',
      granularity: 'day',
      timeBucketValue: '2026-06-29',
      status: 'pending',
      message: '新分区已命中，等待触发结果回写'
    },
    detail: {
      snapshotId: '874529441908',
      operation: 'append',
      detail: 'Iceberg snapshot 874529441908 已识别到 dt=2026-06-29，当前正在等待任务触发结果回写。',
      runtimeVariables: {
        backfill_time: '2026-06-29 00:00:00',
        window_start: '2026-06-29 00:00:00',
        window_end: '2026-06-30 00:00:00',
        latest_time: '2026-06-29 09:18:05',
        last_fill_time: '2026-06-28 00:00:00'
      }
    },
    triggerTarget: requireTriggerTargetDetail('job', 'job-ads-traffic-day')
  },
  {
    summary: {
      id: 'evt-collector-1',
      sensorId: 'sensor-collector-dt',
      happenedAt: '2026-06-29T01:11:18.000Z',
      catalog: 'lakehouse',
      databaseName: 'mysql_sync_sample',
      tableName: 'collector',
      timeField: 'dt',
      granularity: 'day',
      timeBucketValue: '2026-06-28',
      status: 'triggered',
      message: '发现昨天分区新增提交，已触发任务'
    },
    detail: {
      snapshotId: '874529338120',
      operation: 'append',
      detail: 'Iceberg snapshot 874529338120 追加 dt=2026-06-28，命中最近 3 个历史日窗口并触发任务运行。',
      runtimeVariables: {
        backfill_time: '2026-06-28 00:00:00',
        window_start: '2026-06-28 00:00:00',
        window_end: '2026-06-29 00:00:00',
        latest_time: '2026-06-29 09:11:18',
        last_fill_time: '2026-06-27 00:00:00'
      },
      triggerRun: {
        type: 'job_run',
        id: 'run-17829',
        label: 'ads-traffic-day / run-17829',
        path: '/jobs/job-ads-traffic-day/runs/run-17829',
        status: 'success'
      }
    },
    triggerTarget: requireTriggerTargetDetail('job', 'job-ads-traffic-day')
  },
  {
    summary: {
      id: 'evt-collector-2',
      sensorId: 'sensor-collector-dt',
      happenedAt: '2026-06-28T17:20:00.000Z',
      catalog: 'lakehouse',
      databaseName: 'mysql_sync_sample',
      tableName: 'collector',
      timeField: 'dt',
      granularity: 'day',
      timeBucketValue: '2026-06-27',
      status: 'triggered',
      message: '历史分区被覆盖写入，已触发任务'
    },
    detail: {
      snapshotId: '874529191008',
      operation: 'overwrite',
      detail: '覆盖写入更新了 dt=2026-06-27 的业务窗口，感知规则按日粒度再次触发任务。',
      runtimeVariables: {
        backfill_time: '2026-06-27 00:00:00',
        window_start: '2026-06-27 00:00:00',
        window_end: '2026-06-28 00:00:00',
        latest_time: '2026-06-29 01:20:00',
        last_fill_time: '2026-06-26 00:00:00'
      },
      triggerRun: {
        type: 'job_run',
        id: 'run-17821',
        label: 'ads-traffic-day / run-17821',
        path: '/jobs/job-ads-traffic-day/runs/run-17821',
        status: 'success'
      }
    },
    triggerTarget: requireTriggerTargetDetail('job', 'job-ads-traffic-day')
  },
  {
    summary: {
      id: 'evt-collector-3',
      sensorId: 'sensor-collector-dt',
      happenedAt: '2026-06-28T15:12:00.000Z',
      catalog: 'lakehouse',
      databaseName: 'mysql_sync_sample',
      tableName: 'collector',
      timeField: 'dt',
      granularity: 'day',
      timeBucketValue: '2026-06-26',
      status: 'skipped',
      message: 'rewrite 文件整理已忽略'
    },
    detail: {
      snapshotId: '874528771234',
      operation: 'rewrite',
      detail: '本次 rewrite 仅整理数据文件布局，没有形成新的业务时间桶事件。'
    },
    triggerTarget: requireTriggerTargetDetail('job', 'job-ads-traffic-day')
  },
  {
    summary: {
      id: 'evt-traffic-hour-1',
      sensorId: 'sensor-traffic-hourly-specific',
      happenedAt: '2026-06-29T00:02:02.000Z',
      catalog: 'lakehouse',
      databaseName: 'dwd',
      tableName: 'traffic_hourly',
      timeField: 'hour_bucket',
      granularity: 'hour',
      timeBucketValue: '2026-06-29 07:00:00',
      status: 'triggered',
      message: '指定小时窗口发生补写，已触发任务'
    },
    detail: {
      snapshotId: '762319889012',
      operation: 'append',
      detail: '指定业务时间 2026-06-29 07:00:00 发生补写，命中精确时点规则并触发小时聚合任务。',
      runtimeVariables: {
        backfill_time: '2026-06-29 07:00:00',
        window_start: '2026-06-29 07:00:00',
        window_end: '2026-06-29 08:00:00',
        latest_time: '2026-06-29 08:02:02',
        last_fill_time: '2026-06-29 06:00:00'
      },
      triggerRun: {
        type: 'job_run',
        id: 'run-17822',
        label: 'dwd-hourly-traffic-rollup / run-17822',
        path: '/jobs/job-hourly-traffic-rollup/runs/run-17822',
        status: 'success'
      }
    },
    triggerTarget: requireTriggerTargetDetail('job', 'job-hourly-traffic-rollup')
  },
  {
    summary: {
      id: 'evt-isp-1',
      sensorId: 'sensor-isp-fixed-range',
      happenedAt: '2026-06-28T14:18:11.000Z',
      catalog: 'lakehouse',
      databaseName: 'mysql_sync_sample',
      tableName: 'aggcollector_real_isp',
      timeField: 'dt',
      granularity: 'day',
      timeBucketValue: '2026-06-23',
      status: 'failed',
      message: '触发失败：目标 DAG 当前不可运行'
    },
    detail: {
      snapshotId: '552891003451',
      operation: 'append',
      detail: '固定窗口 2026-06-20 ~ 2026-06-27 内检测到 2026-06-23 补写，但目标 DAG 当前处于不可运行状态。',
      runtimeVariables: {
        backfill_time: '2026-06-23 00:00:00',
        window_start: '2026-06-23 00:00:00',
        window_end: '2026-06-24 00:00:00',
        latest_time: '2026-06-28 22:18:11',
        last_fill_time: '2026-06-22 00:00:00'
      },
      triggerRun: {
        type: 'dag_run',
        id: 'dag-run-17818',
        label: '网络质量指标 DAG / dag-run-17818',
        path: '/dags/dag-network-quality/runs/dag-run-17818',
        status: 'failed'
      }
    },
    triggerTarget: requireTriggerTargetDetail('dag', 'dag-network-quality')
  },
  {
    summary: {
      id: 'evt-profile-1',
      sensorId: 'sensor-profile-monthly',
      happenedAt: '2026-06-28T17:20:00.000Z',
      catalog: 'lakehouse',
      databaseName: 'dim',
      tableName: 'server_profile',
      timeField: 'updated_at',
      granularity: 'month',
      timeBucketValue: '2026-06',
      status: 'failed',
      message: '月粒度回溯触发失败，目标 DAG 当前不可运行'
    },
    detail: {
      snapshotId: '901241004552',
      operation: 'append',
      detail: '月粒度窗口 2026-06 检测到新文件提交，进入 DAG 编排前校验阶段即被暂停策略拦截。',
      triggerRun: {
        type: 'dag_run',
        id: 'dag-run-17840',
        label: '经营日报 DAG / dag-run-17840',
        path: '/dags/dag-business-daily/runs/dag-run-17840',
        status: 'failed'
      }
    },
    triggerTarget: requireTriggerTargetDetail('dag', 'dag-business-daily')
  }
]

export const mockBackfillSensorEventSummaries = mockBackfillSensorEventRecords.map(({ summary }) => summary)

export const mockBackfillSensorEventDetailsById = indexById(
  mockBackfillSensorEventRecords.map(({ summary, detail, triggerTarget }) => ({
    id: summary.id,
    sensorId: summary.sensorId,
    happenedAt: summary.happenedAt,
    triggerTarget,
    ...detail
  }))
)

export const mockBackfillSensorEvents: BackfillSensorEvent[] = mockBackfillSensorEventRecords.map((record) =>
  toBackfillSensorEvent(record)
)

function toBackfillSensor(record: MockBackfillSensorRecord): BackfillSensor {
  const { summary, detail, triggerTarget } = record
  const specificTimeValues = [...(detail.range.specificTimeValues ?? [])]
  const recentWindowCount = detail.range.recentWindowCount ?? 3
  const interval = deriveBackfillSensorInterval(detail.scanIntervalSeconds)

  return {
    id: summary.id,
    name: summary.name,
    cronJobName: summary.cronJobName || buildMockBackfillSensorCronJobName(summary.id),
    tableId: summary.tableId,
    catalog: summary.catalog,
    database: summary.database,
    table: summary.table,
    timeField: summary.timeField,
    granularity: summary.granularity,
    strategy: detail.strategy,
    isTimePartitionKey: detail.isTimePartitionKey,
    partitionTransform: detail.partitionTransform,
    rangeType: detail.range.type,
    rangeSummary: buildBackfillSensorRangeSummary({
      rangeType: detail.range.type,
      granularity: summary.granularity,
      recentWindowCount,
      specificTimeValues,
      timeRangeStart: detail.range.timeRangeStart,
      timeRangeEnd: detail.range.timeRangeEnd
    }),
    recentWindowCount,
    specificTimeValues,
    timeRangeStart: detail.range.timeRangeStart,
    timeRangeEnd: detail.range.timeRangeEnd,
    triggerType: triggerTarget.type,
    triggerTargetId: triggerTarget.id,
    triggerTargetName: triggerTarget.name,
    status: summary.status,
    lastScanAt: summary.lastScanAt,
    lastEventAt: summary.lastEventAt,
    lastResult: summary.lastResult,
    eventCount: summary.eventCount,
    scanIntervalValue: interval.value,
    scanIntervalUnit: interval.unit,
    scanIntervalSeconds: detail.scanIntervalSeconds,
    scanIntervalLabel: backfillSensorIntervalLabel(interval.value, interval.unit),
    createdAt: detail.createdAt,
    updatedAt: detail.updatedAt
  }
}

function toBackfillSensorSummary(record: MockBackfillSensorRecord): BackfillSensorSummary {
  const { summary, triggerTarget } = record
  const detail = record.detail
  const interval = deriveBackfillSensorInterval(detail.scanIntervalSeconds)
  return {
    id: summary.id,
    name: summary.name,
    cronJobName: summary.cronJobName || buildMockBackfillSensorCronJobName(summary.id),
    tableId: summary.tableId,
    catalog: summary.catalog,
    database: summary.database,
    table: summary.table,
    timeField: summary.timeField,
    granularity: summary.granularity,
    rangeSummary: buildBackfillSensorRangeSummary({
      rangeType: detail.range.type,
      granularity: summary.granularity,
      recentWindowCount: detail.range.recentWindowCount,
      specificTimeValues: detail.range.specificTimeValues,
      timeRangeStart: detail.range.timeRangeStart,
      timeRangeEnd: detail.range.timeRangeEnd
    }),
    triggerType: triggerTarget.type,
    triggerTargetId: triggerTarget.id,
    triggerTargetName: triggerTarget.name,
    status: summary.status,
    lastScanAt: summary.lastScanAt,
    lastEventAt: summary.lastEventAt,
    lastResult: summary.lastResult,
    eventCount: summary.eventCount,
    scanIntervalValue: interval.value,
    scanIntervalUnit: interval.unit,
    scanIntervalSeconds: detail.scanIntervalSeconds,
    scanIntervalLabel: backfillSensorIntervalLabel(interval.value, interval.unit)
  }
}

function buildMockBackfillSensorCronJobName(sensorId: string) {
  return trimMockK8sToken(normalizeMockK8sName(`backfill-sensor-${shortMockK8sSuffix(sensorId)}`), 52)
}

function normalizeMockK8sName(value: string) {
  const normalized = value
    .toLowerCase()
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/^-+|-+$/g, '')
  if (!normalized) {
    return 'lakehouse-job'
  }
  if (normalized.length > 53) {
    return normalized.slice(0, 53)
  }
  return normalized
}

function shortMockK8sSuffix(value: string) {
  const cleaned = value.toLowerCase().replace(/[^a-z0-9]+/g, '')
  if (!cleaned) {
    return 'runtime'
  }
  if (cleaned.length > 8) {
    return cleaned.slice(-8)
  }
  return cleaned
}

function trimMockK8sToken(value: string, maxLen: number) {
  const trimmed = value.replace(/^-+|-+$/g, '')
  if (maxLen <= 0 || trimmed.length <= maxLen) {
    return trimmed
  }
  return trimmed.slice(0, maxLen).replace(/-+$/g, '')
}

function toBackfillSensorEvent(record: MockBackfillSensorEventRecord): BackfillSensorEvent {
  const { summary, detail, triggerTarget } = record

  return {
    id: summary.id,
    snapshotId: detail.snapshotId,
    operation: detail.operation,
    status: summary.status,
    summary: summary.message,
    happenedAt: summary.happenedAt,
    timeWindow: buildEventTimeWindow(summary.timeField, summary.granularity, summary.timeBucketValue),
    triggerTarget: {
      type: triggerTarget.type,
      id: triggerTarget.id,
      name: triggerTarget.name
    },
    runtimeVariables: detail.runtimeVariables
  }
}

function triggerTargetRef(type: BackfillSensorTriggerType, id: string): MockBackfillSensorTriggerTargetRef {
  const target = requireTriggerTargetDetail(type, id)
  return {
    type: target.type,
    id: target.id,
    name: target.name
  }
}

function requireTriggerTargetDetail(type: BackfillSensorTriggerType, id: string): MockBackfillSensorTriggerTargetDetail {
  const target = mockBackfillSensorTriggerTargetRecords[type].find(({ summary }) => summary.id === id)
  if (!target) {
    throw new Error(`Unknown backfill sensor trigger target: ${type}/${id}`)
  }
  return target.detail
}

function buildEventTimeWindow(
  field: string,
  granularity: BackfillSensorGranularity,
  value: string
): BackfillSensorEventTimeWindow {
  const trimmed = value.trim()
  const range = deriveEventTimeWindowRange(trimmed, granularity)
  return {
    field,
    granularity,
    value: trimmed,
    start: range?.start ?? '',
    end: range?.end ?? ''
  }
}

function deriveEventTimeWindowRange(value: string, granularity: BackfillSensor['granularity']) {
  if (granularity === 'month') {
    const match = /^(\d{4})-(\d{2})$/.exec(value)
    if (!match) return null
    const start = new Date(Number(match[1]), Number(match[2]) - 1, 1, 0, 0, 0)
    const end = new Date(Number(match[1]), Number(match[2]), 1, 0, 0, 0)
    return {
      start: formatEventTimeWindowPoint(start),
      end: formatEventTimeWindowPoint(end)
    }
  }

  if (granularity === 'day') {
    const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value)
    if (!match) return null
    const start = new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]), 0, 0, 0)
    const end = new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]) + 1, 0, 0, 0)
    return {
      start: formatEventTimeWindowPoint(start),
      end: formatEventTimeWindowPoint(end)
    }
  }

  const match = /^(\d{4})-(\d{2})-(\d{2})[ T](\d{2})(?::(\d{2}))?(?::(\d{2}))?/.exec(value)
  if (!match) return null
  const start = new Date(
    Number(match[1]),
    Number(match[2]) - 1,
    Number(match[3]),
    Number(match[4]),
    Number(match[5] ?? '0'),
    Number(match[6] ?? '0')
  )
  const end = new Date(start)
  end.setHours(end.getHours() + 1)
  return {
    start: formatEventTimeWindowPoint(start),
    end: formatEventTimeWindowPoint(end)
  }
}

function formatEventTimeWindowPoint(value: Date) {
  const year = value.getFullYear()
  const month = String(value.getMonth() + 1).padStart(2, '0')
  const day = String(value.getDate()).padStart(2, '0')
  const hour = String(value.getHours()).padStart(2, '0')
  const minute = String(value.getMinutes()).padStart(2, '0')
  const second = String(value.getSeconds()).padStart(2, '0')
  return `${year}-${month}-${day} ${hour}:${minute}:${second}`
}

function indexById<T extends { id: string }>(items: T[]) {
  return Object.fromEntries(items.map((item) => [item.id, item])) as Record<string, T>
}
