<template>
  <div class="artifact-stack">
    <a-tabs v-model:active-key="current" class="artifact-tabs" size="small">
      <a-tab-pane v-for="item in tabs" :key="item.key" :tab="item.label" />
    </a-tabs>

    <a-textarea
      v-if="editable"
      v-model:value="currentContent"
      class="artifact-code-editor"
      :auto-size="{ minRows: 16, maxRows: 24 }"
      spellcheck="false"
    />
    <pre v-else class="artifact-code-preview">{{ currentContent }}</pre>

    <a-space v-if="editable" class="artifact-actions" wrap>
      <a-button type="primary" :loading="saving" @click="emitSave">保存产物</a-button>
      <a-button :disabled="saving" @click="emit('reset')">恢复生成产物</a-button>
    </a-space>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { ArtifactPreview } from '../types/domain'

const props = defineProps<{
  artifact: ArtifactPreview
  editable?: boolean
  saving?: boolean
  primaryLabel?: string
  showCron?: boolean
}>()

const emit = defineEmits<{
  (e: 'save', artifact: ArtifactPreview): void
  (e: 'reset'): void
}>()

const tabs = computed(() => {
  const items = [
    { key: 'sql', label: props.primaryLabel || 'Flink SQL' },
    { key: 'flink', label: 'FlinkDeployment' }
  ]
  if (props.showCron !== false) {
    items.push({ key: 'cron', label: 'CronJob' })
  }
  return items
})

const current = ref<'sql' | 'flink' | 'cron'>('sql')
const draft = ref<ArtifactPreview>({ ...props.artifact })

watch(
  () => props.artifact,
  (value) => {
    draft.value = { ...value }
  },
  { deep: true, immediate: true }
)

watch(
  tabs,
  (items) => {
    if (!items.some((item) => item.key === current.value)) {
      current.value = 'sql'
    }
  },
  { immediate: true }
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

<style scoped>
.artifact-stack {
  display: grid;
  gap: 12px;
  min-width: 0;
}

.artifact-tabs {
  margin-bottom: -8px;
}

.artifact-code-editor,
.artifact-code-preview {
  width: 100%;
  border-radius: 8px;
  background: #0f172a;
  color: #dbeafe;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 12px;
  line-height: 1.62;
  white-space: pre;
  tab-size: 2;
}

.artifact-code-editor :deep(textarea) {
  background: #0f172a;
  color: #dbeafe;
  font-family: inherit;
  font-size: inherit;
  line-height: inherit;
  white-space: pre;
}

.artifact-code-editor :deep(textarea::placeholder) {
  color: #94a3b8;
}

.artifact-code-preview {
  min-height: 380px;
  max-height: 620px;
  margin: 0;
  overflow: auto;
  padding: 12px;
  border: 1px solid #1e293b;
}

.artifact-actions {
  width: 100%;
  justify-content: flex-start;
}
</style>
