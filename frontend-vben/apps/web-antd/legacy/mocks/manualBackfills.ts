// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import type {
  CreateManualBackfillBatchPayload,
  ManualBackfillBatch,
  ManualBackfillBatchDetail,
  ManualBackfillBatchQuery,
  ManualBackfillInstance,
  ManualBackfillSubmission,
  ManualBackfillTarget,
  ManualBackfillTargetSummary,
  ManualBackfillTargetQuery,
  ManualBackfillTargetType
} from '../types/manual-backfill'
import { buildManualBackfillRange } from '../utils/manualBackfillRange'
import { buildRuntimeVariables, currentExecutionTime, currentRuntimePartition } from '../utils/runtimeVariables'

const mockRuntimeVariables = () =>
	buildRuntimeVariables(currentRuntimePartition('day'), 'day', currentExecutionTime())

export const mockManualBackfillTargets: ManualBackfillTarget[] = [
  {
    id: 'job-growth-orders-ods',
    type: 'job',
    name: '增长订单入湖',
    description: '订单明细按业务日期写入湖仓分区',
    targetLabel: 'ods.orders_ods',
    nodeCount: 1,
    runtimeVariables: mockRuntimeVariables()
  },
  {
    id: 'job-growth-order-metrics',
    type: 'job',
    name: '增长订单指标汇总',
    description: '按统计日期重算订单指标',
    targetLabel: 'ads.order_metrics',
    nodeCount: 1,
    runtimeVariables: mockRuntimeVariables()
  },
  {
    id: 'dag-growth-daily',
    type: 'dag',
    name: '增长业务每日加工链路',
    description: '订单入湖、指标汇总和 ClickHouse 导出',
    targetLabel: '3 个节点',
    nodeCount: 3,
    runtimeVariables: mockRuntimeVariables()
  },
  {
    id: 'dag-customer-refresh',
    type: 'dag',
    name: '客户维度重算链路',
    description: '客户维表重算及下游宽表刷新',
    targetLabel: '2 个节点',
    nodeCount: 2,
    runtimeVariables: mockRuntimeVariables()
  }
]

const initialMockManualBackfillBatches: ManualBackfillBatch[] = [
  {
    id: 'backfill-batch-growth-0701',
    targetType: 'dag',
    targetId: 'dag-growth-daily',
    targetName: '增长业务每日加工链路',
    targetLabel: '3 个节点',
    rangeLabel: '2026-07-01 至 2026-07-03',
    granularity: 'day',
    concurrency: 2,
    instanceCount: 3,
    completedCount: 3,
    queuedCount: 0,
    successCount: 3,
    failedCount: 0,
    runningCount: 0,
    status: 'success',
    submittedBy: 'admin',
    submittedAt: '2026-07-09 18:32:16'
  },
  {
    id: 'backfill-batch-orders-0628',
    targetType: 'job',
    targetId: 'job-growth-orders-ods',
    targetName: '增长订单入湖',
    targetLabel: 'ods.orders_ods',
    rangeLabel: '2026-06-28 至 2026-06-30',
    granularity: 'day',
    concurrency: 1,
    instanceCount: 3,
    completedCount: 2,
    queuedCount: 0,
    successCount: 2,
    failedCount: 0,
    runningCount: 1,
    status: 'running',
    submittedBy: 'admin',
    submittedAt: '2026-07-10 20:46:08'
  },
  {
    id: 'backfill-batch-metrics-0601',
    targetType: 'job',
    targetId: 'job-growth-order-metrics',
    targetName: '增长订单指标汇总',
    targetLabel: 'ads.order_metrics',
    rangeLabel: '2026-06-01 至 2026-06-07',
    granularity: 'day',
    concurrency: 2,
    instanceCount: 7,
    completedCount: 7,
    queuedCount: 0,
    successCount: 4,
    failedCount: 3,
    runningCount: 0,
    status: 'failed',
    submittedBy: 'platform-ops',
    submittedAt: '2026-07-08 11:20:43'
  }
]

let mockBatchSequence = 0
let mockManualBackfillBatches = initialMockManualBackfillBatches.map((item) => ({ ...item }))
const mockManualBackfillInstances = new Map<string, ManualBackfillInstance[]>([
  [
    'backfill-batch-growth-0701',
    ['2026-07-01', '2026-07-02', '2026-07-03'].map((value, index) =>
      buildMockInstance('backfill-batch-growth-0701', index + 1, value, 'success', 'dag')
    )
  ],
  [
    'backfill-batch-orders-0628',
    [
      buildMockInstance('backfill-batch-orders-0628', 1, '2026-06-28', 'success', 'job'),
      buildMockInstance('backfill-batch-orders-0628', 2, '2026-06-29', 'success', 'job'),
      buildMockInstance('backfill-batch-orders-0628', 3, '2026-06-30', 'running', 'job')
    ]
  ],
  [
    'backfill-batch-metrics-0601',
    ['2026-06-01', '2026-06-02', '2026-06-03', '2026-06-04', '2026-06-05', '2026-06-06', '2026-06-07'].map(
      (value, index) =>
        buildMockInstance(
          'backfill-batch-metrics-0601',
          index + 1,
          value,
          index < 4 ? 'success' : 'failed',
          'job'
        )
    )
  ]
])

export function submitMockManualBackfillBatch(submission: ManualBackfillSubmission): ManualBackfillBatch {
  return createMockManualBackfillBatch({
    targetType: submission.draft.targetType,
    targetId: submission.draft.targetId,
    selectionMode: submission.draft.selectionMode,
    granularity: submission.draft.granularity,
    start: submission.draft.start,
    end: submission.draft.end,
    specificValues: submission.draft.specificValues,
    concurrency: submission.draft.concurrency
  })
}

export function listMockManualBackfillTargets(
  type: ManualBackfillTargetType,
  page: number,
  pageSize: number,
  query: ManualBackfillTargetQuery = {}
) {
  const keyword = query.query?.trim().toLowerCase() ?? ''
  const filtered = mockManualBackfillTargets.filter(
    (item) =>
      item.type === type &&
      (!keyword ||
        item.id.toLowerCase().includes(keyword) ||
        item.name.toLowerCase().includes(keyword) ||
        item.description.toLowerCase().includes(keyword) ||
        item.targetLabel.toLowerCase().includes(keyword))
  )
  const safePage = Math.max(1, page)
  const safePageSize = Math.min(50, Math.max(1, pageSize))
  const offset = (safePage - 1) * safePageSize
  return {
    items: filtered.slice(offset, offset + safePageSize).map(toTargetSummary),
    total: filtered.length,
    page: safePage,
    pageSize: safePageSize
  }
}

export function getMockManualBackfillTarget(type: ManualBackfillTargetType, id: string) {
  const target = mockManualBackfillTargets.find((item) => item.type === type && item.id === id)
  if (!target) throw new Error('补数执行对象不存在')
  return cloneTarget(target)
}

export function createMockManualBackfillBatch(payload: CreateManualBackfillBatchPayload): ManualBackfillBatch {
  const target = getMockManualBackfillTarget(payload.targetType, payload.targetId)
  const values =
    payload.selectionMode === 'range'
      ? buildManualBackfillRange(payload.start, payload.end, payload.granularity).values
      : Array.from(new Set(payload.specificValues.map((value) => value.trim()).filter(Boolean)))
  if (!values.length) throw new Error('请至少选择一个补数分区')
  mockBatchSequence += 1
  const batch: ManualBackfillBatch = {
    id: `manual-backfill-${Date.now()}-${mockBatchSequence}`,
    targetType: target.type,
    targetId: target.id,
    targetName: target.name,
    targetLabel: target.targetLabel,
    rangeLabel:
      payload.selectionMode === 'specific' ? `指定 ${values.length} 个分区` : `${values[0]} 至 ${values[values.length - 1]}`,
    granularity: payload.granularity,
    concurrency: payload.concurrency,
    instanceCount: values.length,
    completedCount: 0,
    queuedCount: values.length,
    status: 'queued',
    submittedBy: 'admin',
    submittedAt: formatSubmittedAt(new Date())
  }
  mockManualBackfillBatches = [batch, ...mockManualBackfillBatches]
  mockManualBackfillInstances.set(
    batch.id,
    values.map((value, index) => buildMockInstance(batch.id, index + 1, value, 'queued', batch.targetType))
  )
  return { ...batch }
}

export function getMockManualBackfillBatch(id: string): ManualBackfillBatchDetail {
  const batch = mockManualBackfillBatches.find((item) => item.id === id)
  if (!batch) throw new Error('补数批次不存在')
  return {
    batch: { ...batch },
    instances: (mockManualBackfillInstances.get(id) ?? []).map((instance) => ({
      ...instance,
      relatedTask: instance.relatedTask ? { ...instance.relatedTask } : undefined
    }))
  }
}

export function cancelMockManualBackfillBatch(id: string): ManualBackfillBatch {
  const batchIndex = mockManualBackfillBatches.findIndex((item) => item.id === id)
  if (batchIndex < 0) throw new Error('补数批次不存在')
  const current = mockManualBackfillBatches[batchIndex]
  if (current.status === 'success' || current.status === 'failed') {
    throw new Error('补数批次当前状态不可取消')
  }

  const finishedAt = formatSubmittedAt(new Date())
  const instances = (mockManualBackfillInstances.get(id) ?? []).map((instance) => {
    if (!['queued', 'dispatching', 'running'].includes(instance.status)) return instance
    return {
      ...instance,
      status: 'canceled' as const,
      finishedAt,
      updatedAt: finishedAt,
      relatedTask: instance.relatedTask
        ? { ...instance.relatedTask, runStatus: 'canceled' }
        : undefined
    }
  })
  mockManualBackfillInstances.set(id, instances)

  const successCount = instances.filter((instance) => instance.status === 'success').length
  const failedCount = instances.filter((instance) => instance.status === 'failed').length
  const canceledCount = instances.filter((instance) => instance.status === 'canceled').length
  const batch: ManualBackfillBatch = {
    ...current,
    status: 'canceled',
    queuedCount: 0,
    runningCount: 0,
    successCount,
    failedCount,
    canceledCount,
    completedCount: successCount + failedCount + canceledCount,
    finishedAt
  }
  mockManualBackfillBatches[batchIndex] = batch
  return { ...batch }
}

export function deleteMockManualBackfillBatch(id: string) {
  const batchIndex = mockManualBackfillBatches.findIndex((item) => item.id === id)
  if (batchIndex < 0) throw new Error('补数批次不存在')
  mockManualBackfillBatches.splice(batchIndex, 1)
  mockManualBackfillInstances.delete(id)
}

export function listMockManualBackfillBatches(
  page: number,
  pageSize: number,
  query: ManualBackfillBatchQuery | ManualBackfillBatch['status'] | '' = ''
) {
  const normalizedQuery: ManualBackfillBatchQuery = typeof query === 'string' ? { status: query } : query
  const status = normalizedQuery.status ?? ''
  const keyword = normalizedQuery.query?.trim().toLowerCase() ?? ''
  const filtered = status
    ? mockManualBackfillBatches.filter((item) => item.status === status)
    : [...mockManualBackfillBatches]
  const matched = filtered.filter(
    (item) =>
      (!normalizedQuery.targetType || item.targetType === normalizedQuery.targetType) &&
      (!keyword ||
        item.id.toLowerCase().includes(keyword) ||
        item.targetName.toLowerCase().includes(keyword) ||
        item.targetLabel.toLowerCase().includes(keyword))
  )
  const safePageSize = Math.max(1, pageSize)
  const total = matched.length
  const pageCount = Math.max(1, Math.ceil(total / safePageSize))
  const safePage = Math.min(Math.max(1, page), pageCount)
  const offset = (safePage - 1) * safePageSize
  return {
    items: matched.slice(offset, offset + safePageSize).map((item) => ({ ...item })),
    total,
    page: safePage,
    pageSize: safePageSize
  }
}

function cloneTarget(target: ManualBackfillTarget): ManualBackfillTarget {
  return {
    ...target,
    runtimeVariables: target.runtimeVariables ? { ...target.runtimeVariables } : undefined
  }
}

function buildMockInstance(
  batchId: string,
  sequence: number,
  value: string,
  status: ManualBackfillInstance['status'],
  type: ManualBackfillTargetType
): ManualBackfillInstance {
  const timestamp = value.length === 10 ? `${value} 00:00:00` : value
  const activeOrdersClone = batchId === 'backfill-batch-orders-0628' && sequence === 3
  const relatedId = activeOrdersClone ? 'job-growth-orders-ods-backfill-20260710' : `${type}-${batchId}-${sequence}`
  return {
    id: `instance-${batchId}-${sequence}`,
    sequence,
    partitionValue: value,
    backfillTime: timestamp,
    windowStart: timestamp,
    status,
    attempt: status === 'queued' ? 0 : 1,
    relatedTask:
      status === 'queued'
        ? undefined
        : {
            type,
            id: relatedId,
            name: activeOrdersClone
              ? '增长订单入湖（补数 2026-06-30）'
              : `${type === 'dag' ? '增长业务每日加工链路' : '增长订单入湖'}（补数 ${value}）`,
            runtimeName: type === 'job' ? (activeOrdersClone ? 'growth-orders-ods-backfill-20260710' : `sync-${batchId}-${sequence}`) : undefined,
            runStatus: status
          },
    errorSummary: status === 'failed' ? 'TaskManager 网络缓冲区不足，克隆任务已保留' : undefined,
    startedAt: status === 'queued' ? undefined : '2026-07-10 20:46:08',
    finishedAt: status === 'success' || status === 'failed' ? '2026-07-10 20:52:31' : undefined,
    updatedAt: '2026-07-10 20:52:31'
  }
}

function toTargetSummary(target: ManualBackfillTarget): ManualBackfillTargetSummary {
  return {
    id: target.id,
    type: target.type,
    name: target.name,
    description: target.description,
    targetLabel: target.targetLabel,
    nodeCount: target.nodeCount
  }
}

function formatSubmittedAt(value: Date) {
  const parts = new Intl.DateTimeFormat('en-US', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hourCycle: 'h23'
  }).formatToParts(value)
  const byType = new Map(parts.map((part) => [part.type, part.value]))
  const date = [byType.get('year'), byType.get('month'), byType.get('day')].join('-')
  const time = [byType.get('hour'), byType.get('minute'), byType.get('second')].join(':')
  return `${date} ${time}`
}
