<template>
  <div class="artifact-stack">
    <a-tabs v-model:active-key="current" class="artifact-tabs" size="small">
      <a-tab-pane v-for="item in tabs" :key="item.key" :tab="item.label" />
    </a-tabs>

    <a-textarea
      v-if="editable"
      v-model:value="currentContent"
      class="artifact-code-editor"
      :rows="18"
      spellcheck="false"
      @blur="flushChange"
    />
    <pre v-else class="artifact-code-preview">{{ currentContent }}</pre>

    <a-space v-if="editable && showActions !== false" class="artifact-actions" wrap>
      <a-button type="primary" :loading="saving" @click="emitSave">保存产物</a-button>
      <a-button :disabled="saving" @click="emit('reset')">恢复生成产物</a-button>
    </a-space>
  </div>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import type { ArtifactPreview } from '../types/domain'

const props = withDefaults(defineProps<{
  artifact: ArtifactPreview
  editable?: boolean
  saving?: boolean
  primaryLabel?: string
  showCron?: boolean
  showActions?: boolean
}>(), {
  showActions: true
})

const emit = defineEmits<{
  (e: 'save', artifact: ArtifactPreview): void
  (e: 'reset'): void
  (e: 'change', artifact: ArtifactPreview): void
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
const sqlDraft = ref('')
const flinkDraft = ref('')
const cronDraft = ref('')
const lastEmittedSignature = ref('')
let changeTimer: number | undefined

watch(
  () => props.artifact,
  (value) => {
    clearPendingChange()
    sqlDraft.value = value.sql ?? ''
    flinkDraft.value = value.flinkDeploymentYaml ?? ''
    cronDraft.value = value.cronJobYaml ?? ''
    lastEmittedSignature.value = artifactSignature(buildDraft())
  },
  { immediate: true }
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
      return flinkDraft.value
    }
    if (current.value === 'cron') {
      return cronDraft.value
    }
    return sqlDraft.value
  },
  set(value: string) {
    if (current.value === 'flink') {
      flinkDraft.value = value
    } else if (current.value === 'cron') {
      cronDraft.value = value
    } else {
      sqlDraft.value = value
    }
    scheduleChange()
  }
})

onBeforeUnmount(() => {
  clearPendingChange()
})

function buildDraft(): ArtifactPreview {
  return {
    ...props.artifact,
    sql: sqlDraft.value,
    flinkDeploymentYaml: flinkDraft.value,
    cronJobYaml: cronDraft.value
  }
}

function artifactSignature(value: ArtifactPreview) {
  return [
    value.sql,
    value.flinkDeploymentYaml,
    value.cronJobYaml
  ].join('\u0000')
}

function clearPendingChange() {
  if (changeTimer !== undefined) {
    window.clearTimeout(changeTimer)
    changeTimer = undefined
  }
}

function scheduleChange() {
  clearPendingChange()
  changeTimer = window.setTimeout(() => {
    changeTimer = undefined
    emitChange()
  }, 350)
}

function emitChange() {
  const next = buildDraft()
  const signature = artifactSignature(next)
  if (signature === lastEmittedSignature.value) {
    return
  }
  lastEmittedSignature.value = signature
  emit('change', next)
}

function flushChange() {
  clearPendingChange()
  emitChange()
}

function emitSave() {
  flushChange()
  emit('save', buildDraft())
}

defineExpose({
  flush: flushChange
})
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
  display: block;
  width: 100%;
  height: 420px;
  min-height: 420px;
  max-height: 420px;
  box-sizing: border-box;
  border-radius: 8px;
  background: #0f172a;
  color: #dbeafe;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 12px;
  line-height: 1.62;
  white-space: pre;
  tab-size: 2;
  resize: none;
}

.artifact-code-editor :deep(textarea) {
  height: 100%;
  min-height: 100%;
  max-height: 100%;
  background: #0f172a;
  color: #dbeafe;
  font-family: inherit;
  font-size: inherit;
  line-height: inherit;
  white-space: pre;
  overflow: auto;
  resize: none;
}

.artifact-code-editor :deep(textarea::placeholder) {
  color: #94a3b8;
}

.artifact-code-preview {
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
