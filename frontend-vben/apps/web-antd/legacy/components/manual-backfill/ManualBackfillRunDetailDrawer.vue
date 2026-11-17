<template>
  <a-drawer
    class="manual-backfill-detail-drawer"
    :open="open"
    title="补数任务明细"
    width="min(1180px, 96vw)"
    destroy-on-close
    @close="$emit('close')"
  >
    <template #extra>
      <a-space>
        <Popconfirm
          v-if="canCancel"
          title="确认取消该补数批次？运行中的克隆任务及 Kubernetes 资源会被删除。"
          trigger="click"
          ok-text="确认取消"
          cancel-text="返回"
          @confirm="detail && $emit('cancel', detail.batch)"
        >
          <a-button danger :disabled="deleting" :loading="canceling">
            <template #icon><StopOutlined /></template>
            取消批次
          </a-button>
        </Popconfirm>
        <Popconfirm
          v-if="detail"
          title="确认永久删除该补数任务？关联的克隆任务、DAG、运行记录及 Kubernetes 资源都会被删除，且无法恢复。"
          trigger="click"
          ok-text="确认删除"
          cancel-text="返回"
          @confirm="detail && $emit('delete', detail.batch)"
        >
          <a-button danger :disabled="canceling" :loading="deleting">
            <template #icon><DeleteOutlined /></template>
            删除任务
          </a-button>
        </Popconfirm>
        <a-button :loading="loading" @click="loadDetail">刷新</a-button>
      </a-space>
    </template>

    <a-alert v-if="errorText" type="error" show-icon :message="errorText" />
    <a-skeleton v-if="loading && !detail" active :paragraph="{ rows: 8 }" />

    <div v-if="detail" class="manual-backfill-detail-content">
      <div class="manual-backfill-detail-summary">
        <div>
          <span>执行对象</span>
          <a-space size="small">
            <a-tag :color="detail.batch.targetType === 'dag' ? 'purple' : 'geekblue'">
              {{ targetTypeLabel(detail.batch.targetType) }}
            </a-tag>
            <strong>{{ detail.batch.targetName }}</strong>
          </a-space>
        </div>
        <div>
          <span>补数范围</span>
          <strong>{{ displayedRangeLabel }}</strong>
        </div>
        <div>
          <span>批次状态</span>
          <a-tag :color="statusColor(detail.batch.status)">{{ statusLabel(detail.batch.status) }}</a-tag>
        </div>
        <div>
          <span>实例进度</span>
          <strong>{{ detail.batch.completedCount }} / {{ detail.batch.instanceCount }}</strong>
        </div>
        <div>
          <span>并发数</span>
          <strong>{{ detail.batch.concurrency ?? '-' }}</strong>
        </div>
        <div>
          <span>提交信息</span>
          <strong>{{ detail.batch.submittedBy }}</strong>
          <small>{{ detail.batch.submittedAt }}</small>
        </div>
      </div>

      <div class="manual-backfill-detail-heading">
        <div>
          <h3>运行实例</h3>
          <span>各时间分片的关联任务与执行结果。</span>
        </div>
        <a-space wrap>
          <a-tag>排队 {{ queuedCount }}</a-tag>
          <a-tag color="processing">运行 {{ detail.batch.runningCount ?? 0 }}</a-tag>
          <a-tag color="success">成功 {{ detail.batch.successCount ?? 0 }}</a-tag>
          <a-tag color="error">失败 {{ detail.batch.failedCount ?? 0 }}</a-tag>
          <a-tag color="warning">取消 {{ detail.batch.canceledCount ?? 0 }}</a-tag>
        </a-space>
      </div>

      <a-table
        size="small"
        :columns="columns"
        :data-source="detail.instances"
        :pagination="{ pageSize: 10, showSizeChanger: true, pageSizeOptions: ['10', '20', '50'], size: 'small' }"
        :row-key="(instance: ManualBackfillInstance) => instance.id"
        :scroll="{ x: 1090 }"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'sequence'">
            <strong>#{{ record.sequence }}</strong>
          </template>
          <template v-else-if="column.key === 'partition'">
            <div class="manual-backfill-detail-stack">
              <strong>{{ record.partitionValue || record.backfillTime || '-' }}</strong>
              <span v-if="record.windowStart && record.windowEnd">
                {{ record.windowStart || '-' }} 至 {{ record.windowEnd || '-' }}
              </span>
              <span v-else-if="record.windowStart">起点：{{ record.windowStart }}</span>
            </div>
          </template>
          <template v-else-if="column.key === 'type'">
            <a-tag :color="relatedType(record) === 'dag' ? 'purple' : 'geekblue'">
              {{ targetTypeLabel(relatedType(record)) }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'related'">
            <div v-if="record.relatedTask" class="manual-backfill-detail-stack">
              <strong>{{ record.relatedTask.name }}</strong>
              <code>{{ record.relatedTask.id }}</code>
              <span v-if="record.relatedTask.runtimeName">{{ record.relatedTask.runtimeName }}</span>
            </div>
            <span v-else class="manual-backfill-detail-muted">等待创建克隆</span>
          </template>
          <template v-else-if="column.key === 'status'">
            <div class="manual-backfill-detail-stack">
              <a-tag :color="statusColor(effectiveStatus(record))">
                {{ statusLabel(effectiveStatus(record)) }}
              </a-tag>
              <span v-if="record.errorSummary" class="manual-backfill-detail-error" :title="record.errorSummary">
                {{ record.errorSummary }}
              </span>
            </div>
          </template>
          <template v-else-if="column.key === 'time'">
            <div class="manual-backfill-detail-stack">
              <span>开始：{{ record.startedAt || '-' }}</span>
              <span>结束：{{ record.finishedAt || '-' }}</span>
            </div>
          </template>
        </template>
      </a-table>
    </div>
  </a-drawer>
</template>

<script setup lang="ts">
// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import { DeleteOutlined, StopOutlined } from '@ant-design/icons-vue'
import { Popconfirm, type TableColumnsType } from 'ant-design-vue'
import { computed, ref, watch } from 'vue'
import { api } from '../../api/client'
import type {
  ManualBackfillBatchDetail,
  ManualBackfillInstance,
  ManualBackfillTargetType
} from '../../types/manual-backfill'

const props = defineProps<{
  open: boolean
  batchId: string
  canceling: boolean
  deleting: boolean
  refreshKey: number
}>()

defineEmits<{
  (event: 'close'): void
  (event: 'cancel', batch: ManualBackfillBatchDetail['batch']): void
  (event: 'delete', batch: ManualBackfillBatchDetail['batch']): void
}>()

const detail = ref<ManualBackfillBatchDetail | null>(null)
const loading = ref(false)
const errorText = ref('')
let requestId = 0

const columns: TableColumnsType<ManualBackfillInstance> = [
  { title: '序号', key: 'sequence', width: 70 },
  { title: '时间分片', key: 'partition', width: 250 },
  { title: '类型', key: 'type', width: 100 },
  { title: '关联任务', key: 'related', width: 300 },
  { title: '运行状态', key: 'status', width: 150 },
  { title: '执行时间', key: 'time', width: 220 }
]

const queuedCount = computed(() => {
  if (!detail.value) return 0
  if (typeof detail.value.batch.queuedCount === 'number') return detail.value.batch.queuedCount
  return detail.value.instances.filter((instance) => instance.status === 'queued').length
})

const canCancel = computed(() => detail.value?.batch.status === 'queued' || detail.value?.batch.status === 'running')

const displayedRangeLabel = computed(() => {
  if (!detail.value) return '-'
  if (detail.value.instances.length === 1) {
    const instance = detail.value.instances[0]
    return instance.partitionValue || instance.backfillTime || detail.value.batch.rangeLabel
  }
  return detail.value.batch.rangeLabel
})

watch(
  () => [props.open, props.batchId, props.refreshKey] as const,
  ([open, batchId]) => {
    if (open && batchId) void loadDetail()
    if (!open) {
      detail.value = null
      errorText.value = ''
    }
  },
  { immediate: true }
)

async function loadDetail() {
  const batchId = props.batchId.trim()
  if (!batchId) return
  const activeRequest = ++requestId
  loading.value = true
  errorText.value = ''
  try {
    const result = await api.getManualBackfillBatch(batchId)
    if (activeRequest === requestId) detail.value = result
  } catch (error) {
    if (activeRequest === requestId) {
      errorText.value = error instanceof Error ? error.message : '补数任务明细加载失败'
    }
  } finally {
    if (activeRequest === requestId) loading.value = false
  }
}

function relatedType(instance: ManualBackfillInstance): ManualBackfillTargetType {
  return instance.relatedTask?.type ?? detail.value?.batch.targetType ?? 'job'
}

function effectiveStatus(instance: ManualBackfillInstance) {
  return instance.relatedTask?.runStatus || instance.status
}

function targetTypeLabel(type: ManualBackfillTargetType) {
  return type === 'dag' ? 'DAG' : '同步任务'
}

function statusLabel(status: string) {
  if (status === 'queued' || status === 'pending') return '排队中'
  if (status === 'dispatching' || status === 'deploying') return '启动中'
  if (status === 'running') return '运行中'
  if (status === 'success' || status === 'finished') return '成功'
  if (status === 'failed') return '失败'
  if (status === 'canceled') return '已取消'
  if (status === 'offline') return '已下线'
  return status || '-'
}

function statusColor(status: string) {
  if (status === 'queued' || status === 'pending') return 'default'
  if (status === 'dispatching' || status === 'deploying' || status === 'running') return 'processing'
  if (status === 'success' || status === 'finished') return 'success'
  if (status === 'failed') return 'error'
  return 'warning'
}

</script>
