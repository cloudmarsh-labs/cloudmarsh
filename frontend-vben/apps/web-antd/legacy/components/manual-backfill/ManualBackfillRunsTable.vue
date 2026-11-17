<template>
  <section class="manual-backfill-runs">
    <div class="manual-backfill-runs-toolbar">
      <div>
        <h3>补数记录</h3>
        <p>查看手动补数批次及各实例的运行进度。</p>
      </div>
      <a-space wrap>
        <span class="manual-backfill-filter-label">状态</span>
        <a-select
          :value="status || undefined"
          allow-clear
          class="manual-backfill-status-filter"
          :options="statusOptions"
          placeholder="全部"
          @update:value="$emit('status-change', $event ?? '')"
        />
        <a-button :loading="loading" @click="$emit('refresh')">刷新</a-button>
      </a-space>
    </div>

    <a-alert v-if="errorText" type="error" show-icon :message="errorText" />

    <a-table
      size="small"
      :columns="columns"
      :data-source="batches"
      :loading="loading"
      :pagination="false"
      :row-key="(record: ManualBackfillBatch) => record.id"
      :scroll="{ x: 1190 }"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'target'">
          <div class="manual-backfill-batch-target">
            <div>
              <a-tag :color="record.targetType === 'dag' ? 'purple' : 'geekblue'">
                {{ record.targetType === 'dag' ? 'DAG' : '任务' }}
              </a-tag>
              <strong>{{ record.targetName }}</strong>
            </div>
            <span>{{ record.targetLabel }}</span>
          </div>
        </template>
        <template v-else-if="column.key === 'range'">
          <div class="manual-backfill-batch-range">
            <strong>{{ record.rangeLabel }}</strong>
            <span>{{ granularityLabel(record.granularity) }} · {{ record.instanceCount }} 个实例</span>
          </div>
        </template>
        <template v-else-if="column.key === 'progress'">
          <div class="manual-backfill-progress">
            <div>
              <span>{{ record.completedCount }} / {{ record.instanceCount }}</span>
              <strong>{{ progressPercent(record) }}%</strong>
            </div>
            <div class="manual-backfill-progress-track">
              <span :style="{ width: `${progressPercent(record)}%` }" />
            </div>
          </div>
        </template>
        <template v-else-if="column.key === 'status'">
          <a-tag :color="statusColor(record.status)">{{ statusLabel(record.status) }}</a-tag>
        </template>
        <template v-else-if="column.key === 'submitted'">
          <div class="manual-backfill-submitted">
            <strong>{{ record.submittedAt }}</strong>
            <span>{{ record.submittedBy }}</span>
          </div>
        </template>
        <template v-else-if="column.key === 'actions'">
          <a-space size="small">
            <a-button type="link" size="small" @click="$emit('detail', record)">任务明细</a-button>
            <Popconfirm
              v-if="canCancel(record)"
              title="确认取消该补数批次？运行中的克隆任务及 Kubernetes 资源会被删除。"
              trigger="click"
              ok-text="确认取消"
              cancel-text="返回"
              @confirm="$emit('cancel', record)"
            >
              <a-button
                danger
                type="link"
                size="small"
                :disabled="deletingIds.includes(record.id)"
                :loading="cancelingIds.includes(record.id)"
              >
                <template #icon><StopOutlined /></template>
                取消
              </a-button>
            </Popconfirm>
            <Popconfirm
              title="确认永久删除该补数任务？关联的克隆任务、DAG、运行记录及 Kubernetes 资源都会被删除，且无法恢复。"
              trigger="click"
              ok-text="确认删除"
              cancel-text="返回"
              @confirm="$emit('delete', record)"
            >
              <a-button
                danger
                type="link"
                size="small"
                :disabled="cancelingIds.includes(record.id)"
                :loading="deletingIds.includes(record.id)"
              >
                <template #icon><DeleteOutlined /></template>
                删除
              </a-button>
            </Popconfirm>
          </a-space>
        </template>
      </template>
    </a-table>

    <div class="manual-backfill-runs-footer">
      <span>共 {{ total }} 个补数批次</span>
      <a-pagination
        :current="page"
        :page-size="pageSize"
        :total="total"
        :page-size-options="['20', '50', '100']"
        show-size-changer
        size="small"
        @change="(nextPage: number, nextPageSize: number) => $emit('page-change', nextPage, nextPageSize)"
      />
    </div>
  </section>
</template>

<script setup lang="ts">
import { DeleteOutlined, StopOutlined } from '@ant-design/icons-vue'
import { Popconfirm, type TableColumnsType } from 'ant-design-vue'
import type { ManualBackfillBatch, ManualBackfillBatchStatus } from '../../types/manual-backfill'

defineProps<{
  batches: ManualBackfillBatch[]
  loading: boolean
  errorText: string
  status: ManualBackfillBatchStatus | ''
  page: number
  pageSize: number
  total: number
  cancelingIds: string[]
  deletingIds: string[]
}>()

defineEmits<{
  (event: 'status-change', value: ManualBackfillBatchStatus | ''): void
  (event: 'page-change', page: number, pageSize: number): void
  (event: 'refresh'): void
  (event: 'detail', batch: ManualBackfillBatch): void
  (event: 'cancel', batch: ManualBackfillBatch): void
  (event: 'delete', batch: ManualBackfillBatch): void
}>()

const columns: TableColumnsType<ManualBackfillBatch> = [
  { title: '执行对象', key: 'target', width: 310 },
  { title: '补数范围', key: 'range', width: 280 },
  { title: '运行进度', key: 'progress', width: 190 },
  { title: '状态', key: 'status', width: 110 },
  { title: '提交信息', key: 'submitted', width: 220 },
  { title: '操作', key: 'actions', width: 230, fixed: 'right' }
]

const statusOptions = [
  { label: '排队中', value: 'queued' },
  { label: '运行中', value: 'running' },
  { label: '成功', value: 'success' },
  { label: '失败', value: 'failed' },
  { label: '已取消', value: 'canceled' }
]

function progressPercent(batch: ManualBackfillBatch) {
  if (batch.instanceCount <= 0) return 0
  return Math.min(100, Math.round((batch.completedCount / batch.instanceCount) * 100))
}

function statusLabel(status: ManualBackfillBatchStatus) {
  if (status === 'queued') return '排队中'
  if (status === 'running') return '运行中'
  if (status === 'success') return '成功'
  if (status === 'failed') return '失败'
  return '已取消'
}

function statusColor(status: ManualBackfillBatchStatus) {
  if (status === 'queued') return 'default'
  if (status === 'running') return 'processing'
  if (status === 'success') return 'success'
  if (status === 'failed') return 'error'
  return 'warning'
}

function canCancel(batch: ManualBackfillBatch) {
  return batch.status === 'queued' || batch.status === 'running'
}

function granularityLabel(granularity: ManualBackfillBatch['granularity']) {
  if (granularity === 'hour') return '按小时'
  if (granularity === 'month') return '按月'
  return '按天'
}
</script>
