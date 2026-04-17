<template>
  <div class="artifact-stack">
    <div class="artifact-tabs">
      <button
        v-for="item in tabs"
        :key="item.key"
        class="ghost-button"
        :class="{ active: current === item.key }"
        @click="current = item.key"
      >
        {{ item.label }}
      </button>
    </div>
    <textarea v-if="editable" v-model="currentContent" class="artifact-editor" rows="16" />
    <pre v-else class="artifact-preview">{{ currentContent }}</pre>
    <div v-if="editable" class="form-actions">
      <button class="primary-button" type="button" :disabled="saving" @click="emitSave">
        {{ saving ? '保存中...' : '保存产物修改' }}
      </button>
      <button class="ghost-button" type="button" :disabled="saving" @click="emit('reset')">恢复生成产物</button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { ArtifactPreview } from '../types/domain'

const props = defineProps<{
  artifact: ArtifactPreview
  editable?: boolean
  saving?: boolean
}>()

const emit = defineEmits<{
  (e: 'save', artifact: ArtifactPreview): void
  (e: 'reset'): void
}>()

const tabs = [
  { key: 'sql', label: 'Flink SQL' },
  { key: 'flink', label: 'FlinkDeployment' },
  { key: 'cron', label: 'CronJob' }
] as const

const current = ref<(typeof tabs)[number]['key']>('sql')
const draft = ref<ArtifactPreview>({ ...props.artifact })

watch(
  () => props.artifact,
  (value) => {
    draft.value = { ...value }
  },
  { deep: true, immediate: true }
)

const currentContent = computed({
  get() {
    if (current.value === 'flink') {
      return draft.value.flinkDeploymentYaml
    }
    if (current.value === 'cron') {
      return draft.value.cronJobYaml
    }
    return draft.value.sql
  },
  set(value: string) {
    if (current.value === 'flink') {
      draft.value.flinkDeploymentYaml = value
      return
    }
    if (current.value === 'cron') {
      draft.value.cronJobYaml = value
      return
    }
    draft.value.sql = value
  }
})

function emitSave() {
  emit('save', { ...draft.value })
}
</script>
