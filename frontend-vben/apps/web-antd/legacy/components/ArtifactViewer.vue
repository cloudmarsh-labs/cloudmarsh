<template>
  <div class="artifact-stack">
    <a-tabs v-model:active-key="current" class="artifact-tabs" size="small">
      <a-tab-pane v-for="item in tabs" :key="item.key" :tab="item.label" />
    </a-tabs>

    <div class="artifact-code-frame">
      <a-button
        v-if="showSqlWorkbench"
        class="artifact-workbench-trigger"
        size="small"
        title="SQL 工作台"
        @click="workbenchOpen = true"
      >
        <template #icon>
          <ConsoleSqlOutlined />
        </template>
      </a-button>
      <a-textarea
        v-if="editable"
        v-model:value="currentContent"
        class="artifact-code-editor"
        :rows="18"
        spellcheck="false"
        @blur="flushChange"
      />
      <pre v-else class="artifact-code-preview">{{ currentContent }}</pre>
    </div>

    <FlinkSqlWorkbench
      :open="workbenchOpen"
      :sql="sqlDraft"
      :draft-key="sqlDraftKey"
      :saving="saving"
      :schema="sqlSchema"
      :job-id="sqlJobId"
      :job-name="sqlJobName"
      @close="workbenchOpen = false"
      @save="applyWorkbenchSql"
    />

    <a-space v-if="editable && showActions !== false" class="artifact-actions" wrap>
      <a-button type="primary" :loading="saving" @click="emitSave">保存产物</a-button>
      <a-button :disabled="saving" @click="emit('reset')">恢复生成产物</a-button>
    </a-space>
  </div>
</template>

<script setup lang="ts">
import { ConsoleSqlOutlined } from '@ant-design/icons-vue'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import type { ArtifactPreview } from '../types/domain'
import FlinkSqlWorkbench from './FlinkSqlWorkbench.vue'
import type { FlinkSqlSchemaTable } from '../utils/flinkSqlLanguage'

const props = withDefaults(defineProps<{
  artifact: ArtifactPreview
  editable?: boolean
  saving?: boolean
  primaryLabel?: string
  showCron?: boolean
  showActions?: boolean
  sqlSchema?: FlinkSqlSchemaTable[]
  sqlDraftKey?: string
  sqlJobId?: string
  sqlJobName?: string
}>(), {
  showActions: true,
  sqlSchema: () => [],
  sqlDraftKey: '',
  sqlJobId: '',
  sqlJobName: ''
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
const workbenchOpen = ref(false)
let changeTimer: number | undefined

const showSqlWorkbench = computed(() => {
  const label = (props.primaryLabel || 'Flink SQL').toLowerCase()
  return props.editable && current.value === 'sql' && !label.includes('yaml')
})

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
  () => props.editable,
  (editable) => {
    if (!editable) {
      clearPendingChange()
      workbenchOpen.value = false
    }
  }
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
    if (!props.editable) return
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
  if (!props.editable) return
  clearPendingChange()
  changeTimer = window.setTimeout(() => {
    changeTimer = undefined
    emitChange()
  }, 350)
}

function emitChange() {
  if (!props.editable) return
  const next = buildDraft()
  const signature = artifactSignature(next)
  if (signature === lastEmittedSignature.value) {
    return
  }
  lastEmittedSignature.value = signature
  emit('change', next)
}

function flushChange() {
  if (!props.editable) return
  clearPendingChange()
  emitChange()
}

function emitSave() {
  flushChange()
  emit('save', buildDraft())
}

function applyWorkbenchSql(sql: string) {
  if (!props.editable) return
  sqlDraft.value = sql
  current.value = 'sql'
  workbenchOpen.value = false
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

.artifact-code-preview {
  user-select: text;
}

.artifact-code-frame {
  position: relative;
  min-width: 0;
}

.artifact-workbench-trigger {
  position: absolute;
  top: 10px;
  right: 10px;
  z-index: 2;
  width: 32px;
  height: 32px;
  padding: 0;
  border: 1px solid rgba(148, 163, 184, 0.22);
  border-radius: 8px;
  background: rgba(15, 23, 42, 0.72);
  color: #e2e8f0;
}

.artifact-workbench-trigger.ant-btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.artifact-workbench-trigger:hover {
  border-color: rgba(56, 189, 248, 0.32);
  background: rgba(15, 23, 42, 0.88);
  color: #f8fafc;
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
