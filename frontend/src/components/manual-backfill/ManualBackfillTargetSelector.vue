<template>
  <section class="manual-backfill-section">
    <div class="manual-backfill-section-heading">
      <h3>执行对象</h3>
      <span>选择草稿、已发布或已下线的任务，或启用中的 DAG</span>
    </div>

    <a-segmented
      :value="targetType"
      block
      :options="targetTypeOptions"
      @update:value="$emit('update:target-type', $event)"
    />

    <a-select
      class="manual-backfill-target-select"
      :value="targetId"
      show-search
      :filter-option="false"
      :loading="loading"
      :options="targetOptions"
      :not-found-content="loading ? '加载中...' : errorText || '没有可运行的执行对象'"
      @search="$emit('search', $event)"
      @popup-scroll="handlePopupScroll"
      @update:value="$emit('update:target-id', $event)"
    />

    <dl v-if="target" class="manual-backfill-target-summary">
      <div>
        <dt>执行对象</dt>
        <dd>{{ target.name }}</dd>
      </div>
      <div>
        <dt>{{ target.type === 'dag' ? 'DAG 规模' : '目标表' }}</dt>
        <dd>{{ target.targetLabel }}</dd>
      </div>
      <div>
        <dt>运行单元</dt>
        <dd>{{ target.nodeCount }} 个节点</dd>
      </div>
    </dl>
    <p v-if="target" class="manual-backfill-target-description">{{ target.description }}</p>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { ManualBackfillTarget, ManualBackfillTargetType } from '../../types/manual-backfill'

const props = defineProps<{
  targetType: ManualBackfillTargetType
  targetId: string
  targets: ManualBackfillTarget[]
  loading: boolean
  hasMore: boolean
  errorText: string
}>()

const emit = defineEmits<{
  (event: 'update:target-type', value: ManualBackfillTargetType): void
  (event: 'update:target-id', value: string): void
  (event: 'search', value: string): void
  (event: 'load-more'): void
}>()

const targetTypeOptions = [
  { label: '同步任务', value: 'job' },
  { label: 'DAG 编排', value: 'dag' }
]

const targetOptions = computed(() =>
  props.targets
    .filter((item) => item.type === props.targetType)
    .map((item) => ({ label: item.name, value: item.id }))
)

const target = computed(() =>
  props.targets.find((item) => item.type === props.targetType && item.id === props.targetId) ?? null
)

function handlePopupScroll(event: Event) {
  if (!props.hasMore || props.loading) return
  const element = event.target as HTMLElement
  if (element.scrollTop + element.clientHeight >= element.scrollHeight - 24) {
    emit('load-more')
  }
}
</script>
