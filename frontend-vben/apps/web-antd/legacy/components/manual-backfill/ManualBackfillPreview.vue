<template>
  <section class="manual-backfill-preview-pane">
    <div class="manual-backfill-section-heading">
      <h3>执行预览</h3>
      <a-tag :color="range.exceedsLimit ? 'red' : 'blue'">
        {{ range.exceedsLimit ? '超过 31 个实例' : `${range.values.length} 个实例` }}
      </a-tag>
    </div>

    <div class="manual-backfill-preview-summary">
      <div>
        <span>补数对象</span>
        <strong>{{ target?.name ?? '待选择' }}</strong>
      </div>
      <div>
        <span>{{ draft.selectionMode === 'specific' ? '指定分区' : '时间范围' }}</span>
        <strong>{{ rangeLabel }}</strong>
      </div>
      <div>
        <span>预计节点运行</span>
        <strong>{{ estimatedNodeRuns }}</strong>
      </div>
      <div>
        <span>运行并发</span>
        <strong>{{ draft.concurrency }}</strong>
      </div>
    </div>

    <div class="manual-backfill-preview-block">
      <div class="manual-backfill-preview-title">
        <span>时间分片</span>
        <small>最多展示前 8 个</small>
      </div>
      <div v-if="range.values.length" class="manual-backfill-partition-list">
        <a-tag v-for="value in previewValues" :key="value">{{ value }}</a-tag>
        <span v-if="range.values.length > previewValues.length">+{{ range.values.length - previewValues.length }}</span>
      </div>
      <a-empty v-else :image="emptyImage" description="请选择有效的补数范围" />
    </div>

    <div class="manual-backfill-preview-block">
      <div class="manual-backfill-preview-title">
        <span>运行变量</span>
        <small>{{ runtimePreviewHint }}</small>
      </div>
      <a-table
        size="small"
        :columns="runtimeColumns"
        :data-source="runtimeRows"
        :pagination="false"
        :row-key="(record: RuntimeRow) => record.key"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'name'">
            <code>{{ record.name }}</code>
          </template>
          <template v-else-if="column.key === 'value'">
            <strong class="manual-backfill-rendered-value">{{ record.value }}</strong>
          </template>
          <template v-else-if="column.key === 'source'">
            <span class="manual-backfill-variable-source">{{ record.source }}</span>
          </template>
        </template>
      </a-table>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { Empty } from 'ant-design-vue'
import type { TableColumnsType } from 'ant-design-vue'
import type { ManualBackfillDraft, ManualBackfillTarget } from '../../types/manual-backfill'
import type { ManualBackfillRangePreview } from '../../utils/manualBackfillRange'
import { buildRuntimeVariables, currentExecutionTime } from '../../utils/runtimeVariables'

const props = defineProps<{
  target: ManualBackfillTarget | null
  draft: ManualBackfillDraft
  range: ManualBackfillRangePreview
}>()

interface RuntimeRow {
  key: string
  name: string
  value: string
  source: string
}

const emptyImage = Empty.PRESENTED_IMAGE_SIMPLE
const previewValues = computed(() => props.range.values.slice(0, 8))
const estimatedNodeRuns = computed(() => {
  if (!props.target || props.range.values.length === 0) return '待计算'
  return `${props.range.values.length * props.target.nodeCount} 次`
})
const rangeLabel = computed(() => {
  if (props.draft.selectionMode === 'specific') {
    return props.range.values.length ? `${props.range.values.length} 个离散分区` : '待添加'
  }
  if (!props.draft.start || !props.draft.end) return '待选择'
  return `${props.draft.start} 至 ${props.draft.end}`
})
const runtimePreviewHint = computed(() =>
  props.range.values.length > 1 ? '展示首个实例，其余实例按分片变化' : '提交时由服务端冻结'
)

const runtimeRows = computed<RuntimeRow[]>(() => {
  const partitionValue = props.range.values[0]
  if (!partitionValue) return []
  const variables = buildRuntimeVariables(
    partitionValue,
    props.draft.granularity,
    currentExecutionTime()
  )
  return Object.entries(variables).map(([name, value]) => ({
    key: name,
    name,
    value,
    source: runtimeVariableSource(name)
  }))
})

const runtimeColumns: TableColumnsType<RuntimeRow> = [
  { title: '变量', key: 'name', width: 180 },
  { title: '本次渲染值', key: 'value', width: 240 },
  { title: '来源', key: 'source', width: 160 }
]

function runtimeVariableSource(name: string) {
  if (name === 'backfill_time') return '当前补数分片时间'
  if (name === 'window_start') return '当前分片窗口起点'
  if (name === 'window_end') return '下一分片窗口起点'
  if (name === 'last_fill_time') return '上一分片起始时间'
  if (name === 'latest_time') return '本次执行冻结时间'
  return '系统运行变量'
}
</script>
