<template>
  <section v-if="target" class="manual-backfill-section">
    <div class="manual-backfill-section-heading">
      <h3>补数范围</h3>
      <span>每个时间分片生成一个运行实例</span>
    </div>

    <div class="manual-backfill-form-grid">
      <a-form-item label="补数方式">
        <a-segmented
          :value="draft.selectionMode"
          block
          :options="selectionModeOptions"
          @update:value="updateDraft('selectionMode', $event)"
        />
      </a-form-item>
      <a-form-item label="时间粒度">
        <a-select
          :value="draft.granularity"
          :options="granularityOptions"
          @update:value="updateGranularity"
        />
      </a-form-item>
      <a-form-item label="运行并发">
        <a-input-number
          :value="draft.concurrency"
          :min="1"
          :max="8"
          class="full-width"
          @update:value="updateDraft('concurrency', $event ?? 1)"
        />
      </a-form-item>
      <a-form-item v-if="draft.selectionMode === 'range'" label="开始时间">
        <a-date-picker
          :value="draft.start"
          :picker="draft.granularity === 'month' ? 'month' : 'date'"
          :show-time="draft.granularity === 'hour'"
          :value-format="partitionFormat"
          class="full-width"
          @update:value="updateDraft('start', $event ?? '')"
        />
      </a-form-item>
      <a-form-item v-if="draft.selectionMode === 'range'" label="结束时间">
        <a-date-picker
          :value="draft.end"
          :picker="draft.granularity === 'month' ? 'month' : 'date'"
          :show-time="draft.granularity === 'hour'"
          :value-format="partitionFormat"
          class="full-width"
          @update:value="updateDraft('end', $event ?? '')"
        />
      </a-form-item>
      <a-form-item v-else label="指定分区" class="manual-backfill-form-wide">
        <div class="manual-backfill-specific-input">
          <a-date-picker
            :value="draft.specificValue"
            :picker="draft.granularity === 'month' ? 'month' : 'date'"
            :show-time="draft.granularity === 'hour'"
            :value-format="partitionFormat"
            class="full-width"
            @update:value="updateDraft('specificValue', $event ?? '')"
          />
          <a-button :disabled="!draft.specificValue" @click="addSpecificValue">添加</a-button>
        </div>
        <div v-if="draft.specificValues.length" class="manual-backfill-specific-values">
          <a-tag v-for="value in draft.specificValues" :key="value" closable @close="removeSpecificValue(value)">
            {{ value }}
          </a-tag>
        </div>
      </a-form-item>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type {
  ManualBackfillDraft,
  ManualBackfillGranularity,
  ManualBackfillSelectionMode,
  ManualBackfillTarget
} from '../../types/manual-backfill'
import { manualBackfillValueFormat } from '../../utils/manualBackfillRange'
import { currentRuntimePartition } from '../../utils/runtimeVariables'

const props = defineProps<{
  target: ManualBackfillTarget | null
  draft: ManualBackfillDraft
}>()

const emit = defineEmits<{
  (event: 'update:draft', value: ManualBackfillDraft): void
}>()

const partitionFormat = computed(() => manualBackfillValueFormat(props.draft.granularity))
const selectionModeOptions: Array<{ label: string; value: ManualBackfillSelectionMode }> = [
  { label: '指定分区', value: 'specific' },
  { label: '连续范围', value: 'range' }
]
const granularityOptions = computed(() =>
  (['day', 'hour', 'month'] as ManualBackfillGranularity[]).map((value) => ({
    label: granularityLabel(value),
    value
  }))
)

function updateDraft<Key extends keyof ManualBackfillDraft>(key: Key, value: ManualBackfillDraft[Key]) {
  emit('update:draft', { ...props.draft, [key]: value })
}

function updateGranularity(value: ManualBackfillGranularity) {
  const normalizedDefault = currentRuntimePartition(value)
  emit('update:draft', {
    ...props.draft,
    granularity: value,
    start: normalizedDefault,
    end: normalizedDefault,
    specificValue: '',
    specificValues: normalizedDefault ? [normalizedDefault] : []
  })
}

function addSpecificValue() {
  const value = props.draft.specificValue.trim()
  if (!value || props.draft.specificValues.includes(value)) return
  emit('update:draft', {
    ...props.draft,
    specificValue: '',
    specificValues: [...props.draft.specificValues, value]
  })
}

function removeSpecificValue(value: string) {
  emit('update:draft', {
    ...props.draft,
    specificValues: props.draft.specificValues.filter((item) => item !== value)
  })
}

function granularityLabel(value: ManualBackfillGranularity) {
  if (value === 'hour') return '按小时'
  if (value === 'month') return '按月'
  return '按天'
}
</script>

