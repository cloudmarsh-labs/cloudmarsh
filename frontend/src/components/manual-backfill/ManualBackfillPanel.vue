<template>
  <div class="manual-backfill-panel">
    <div class="manual-backfill-toolbar">
      <div>
        <h3>发起手动补数</h3>
        <p>选择同步任务或整条 DAG，为每个历史分片生成独立运行实例。</p>
      </div>
      <a-space>
        <a-button @click="resetDraft">重置</a-button>
        <a-button type="primary" :disabled="submitDisabled" :loading="submitting" @click="submitBackfill">
          <template #icon><PlayCircleOutlined /></template>
          {{ submitting ? '提交中' : `提交 ${rangePreview.values.length || 0} 个实例` }}
        </a-button>
      </a-space>
    </div>

    <a-alert
      v-if="rangePreview.exceedsLimit"
      type="error"
      show-icon
      :message="`单次最多提交 ${instanceLimit} 个运行实例，请缩小补数范围`"
    />
    <a-alert
      v-else-if="selectedTarget && targetDetailError"
      type="error"
      show-icon
      :message="targetDetailError"
    >
      <template #action>
        <a-button size="small" @click="retryTargetDetail">重试</a-button>
      </template>
    </a-alert>
    <a-alert
      v-else-if="selectedTarget && (targetDetailLoading || !targetDetailReady)"
      type="info"
      show-icon
      message="正在加载执行对象运行信息"
    />

    <div class="manual-backfill-layout">
      <div class="manual-backfill-form-pane">
        <ManualBackfillTargetSelector
          :target-type="draft.targetType"
          :target-id="draft.targetId"
          :targets="targets"
          :loading="targetLoading"
          :has-more="targetHasMore"
          :error-text="targetError"
          @update:target-type="changeTargetType"
          @update:target-id="changeTarget"
          @search="(query) => $emit('target-search', { type: draft.targetType, query })"
          @load-more="$emit('target-load-more', draft.targetType)"
        />
        <ManualBackfillRangeForm :target="selectedTarget" :draft="draft" @update:draft="draft = $event" />
      </div>

      <ManualBackfillPreview :target="selectedTarget" :draft="draft" :range="rangePreview" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { PlayCircleOutlined } from '@ant-design/icons-vue'
import type {
  ManualBackfillDraft,
  ManualBackfillSubmission,
  ManualBackfillTarget,
  ManualBackfillTargetType
} from '../../types/manual-backfill'
import { buildManualBackfillRange, MANUAL_BACKFILL_MAX_INSTANCES } from '../../utils/manualBackfillRange'
import { currentRuntimePartition } from '../../utils/runtimeVariables'
import ManualBackfillPreview from './ManualBackfillPreview.vue'
import ManualBackfillRangeForm from './ManualBackfillRangeForm.vue'
import ManualBackfillTargetSelector from './ManualBackfillTargetSelector.vue'
import '../../styles/manual-backfill.css'

const props = defineProps<{
  targets: ManualBackfillTarget[]
  targetLoading: boolean
  targetHasMore: boolean
  targetError: string
  targetDetailLoading: boolean
  targetDetailError: string
  submitting: boolean
}>()

const emit = defineEmits<{
  (event: 'submit', value: ManualBackfillSubmission): void
  (event: 'target-type-change', value: ManualBackfillTargetType): void
  (event: 'target-search', value: { type: ManualBackfillTargetType; query: string }): void
  (event: 'target-load-more', value: ManualBackfillTargetType): void
  (event: 'target-select', value: { type: ManualBackfillTargetType; id: string }): void
}>()

const draft = ref<ManualBackfillDraft>(buildInitialDraft('job'))
const selectedTarget = computed(() => findTarget(draft.value.targetType, draft.value.targetId) ?? null)
const targetDetailReady = computed(() => Boolean(selectedTarget.value?.runtimeVariables))
const instanceLimit = MANUAL_BACKFILL_MAX_INSTANCES
const rangePreview = computed(() => {
  if (draft.value.selectionMode === 'range') {
    return buildManualBackfillRange(draft.value.start, draft.value.end, draft.value.granularity, instanceLimit)
  }
  const values = Array.from(new Set(draft.value.specificValues.map((value) => value.trim()).filter(Boolean)))
    .filter((value) => buildManualBackfillRange(value, value, draft.value.granularity, 1).values.length === 1)
  return {
    values: values.slice(0, instanceLimit),
    exceedsLimit: values.length > instanceLimit
  }
})
const submitDisabled = computed(
  () =>
    !selectedTarget.value ||
    !targetDetailReady.value ||
    rangePreview.value.values.length === 0 ||
    rangePreview.value.exceedsLimit ||
    props.submitting
)

watch(
  () => props.targets,
  () => {
    if (props.targets.some((target) => target.id === draft.value.targetId && target.type === draft.value.targetType)) return
    const target = props.targets.find((item) => item.type === draft.value.targetType)
    if (target) {
      draft.value = buildDraftForTarget(target)
      emit('target-select', { type: target.type, id: target.id })
    }
  },
  { immediate: true }
)

function changeTargetType(value: ManualBackfillTargetType) {
  draft.value = emptyDraft(value)
  emit('target-type-change', value)
}

function changeTarget(value: string) {
  const target = findTarget(draft.value.targetType, value)
  if (!target) return
  draft.value = buildDraftForTarget(target)
  emit('target-select', { type: target.type, id: target.id })
}

function retryTargetDetail() {
  if (!selectedTarget.value) return
  emit('target-select', { type: selectedTarget.value.type, id: selectedTarget.value.id })
}

function resetDraft() {
  draft.value = buildInitialDraft(draft.value.targetType)
}

function submitBackfill() {
  if (!selectedTarget.value || submitDisabled.value) return
  const submittedDraft = cloneDraft(draft.value)
  if (submittedDraft.selectionMode === 'specific') {
    submittedDraft.specificValues = [...rangePreview.value.values]
  }
  emit('submit', {
    draft: submittedDraft,
    target: selectedTarget.value,
    instanceCount: rangePreview.value.values.length
  })
}

function buildInitialDraft(type: ManualBackfillTargetType) {
  const target = props.targets.find((item) => item.type === type)
  return target ? buildDraftForTarget(target) : emptyDraft(type)
}

function findTarget(type: ManualBackfillTargetType, id: string) {
  return props.targets.find((item) => item.type === type && item.id === id)
}

function buildDraftForTarget(target: ManualBackfillTarget): ManualBackfillDraft {
  const defaultPartition = currentRuntimePartition('day')
  return {
    targetType: target.type,
    targetId: target.id,
    selectionMode: 'specific',
    granularity: 'day',
    start: defaultPartition,
    end: defaultPartition,
    specificValue: '',
    specificValues: [defaultPartition],
    concurrency: 1
  }
}

function emptyDraft(type: ManualBackfillTargetType): ManualBackfillDraft {
  return {
    targetType: type,
    targetId: '',
    selectionMode: 'specific',
    granularity: 'day',
    start: '',
    end: '',
    specificValue: '',
    specificValues: [],
    concurrency: 1
  }
}

function cloneDraft(value: ManualBackfillDraft): ManualBackfillDraft {
  return { ...value, specificValues: [...value.specificValues] }
}
</script>
