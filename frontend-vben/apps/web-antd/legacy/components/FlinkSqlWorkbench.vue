<template>
  <Teleport to="body">
    <div v-if="open" class="flink-sql-workbench-backdrop">
      <section class="flink-sql-workbench-window" role="dialog" aria-modal="true" aria-label="Flink SQL 工作台">
        <header class="flink-sql-workbench-header">
          <strong>Flink SQL 工作台</strong>
          <a-space size="small">
            <a-button size="small" @click="cancel">取消</a-button>
            <a-button size="small" type="primary" :loading="saving" @click="save">保存</a-button>
          </a-space>
        </header>
        <div ref="editorHost" class="flink-sql-editor-host" />
      </section>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useFlinkSqlEditor } from '../composables/useFlinkSqlEditor'
import { clearFlinkSqlDraft, restoreFlinkSqlDraft, writeFlinkSqlDraft } from '../utils/flinkSqlDraft'
import type { FlinkSqlSchemaTable } from '../utils/flinkSqlLanguage'

const DRAFT_SAVE_INTERVAL_MS = 5000

const props = withDefaults(defineProps<{
  open: boolean
  sql: string
  draftKey?: string
  saving?: boolean
  schema?: FlinkSqlSchemaTable[]
  jobId?: string
  jobName?: string
}>(), {
  draftKey: '',
  saving: false,
  schema: () => [],
  jobId: '',
  jobName: ''
})

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'save', sql: string): void
}>()

const editorHost = ref<HTMLDivElement | null>(null)
const { mount, destroy, getDoc, isCompletionActive } = useFlinkSqlEditor()

let draftTimer: number | undefined
let editorOpen = false
let discardDraft = false

watch(
  [() => props.open, editorHost],
  ([open, host]) => {
    if (open && host) {
      if (!editorOpen) openEditor(host)
      return
    }
    if (!open && editorOpen) {
      persistDraft()
      closeEditor()
    }
  },
  { flush: 'post' }
)

watch(
  () => props.open,
  (open) => {
    if (open) {
      window.addEventListener('keydown', handleEscape, true)
      window.addEventListener('beforeunload', persistDraft)
      document.addEventListener('visibilitychange', handleVisibilityChange)
      return
    }
    window.removeEventListener('keydown', handleEscape, true)
    window.removeEventListener('beforeunload', persistDraft)
    document.removeEventListener('visibilitychange', handleVisibilityChange)
  }
)

onBeforeUnmount(() => {
  persistDraft()
  closeEditor()
  window.removeEventListener('keydown', handleEscape, true)
  window.removeEventListener('beforeunload', persistDraft)
  document.removeEventListener('visibilitychange', handleVisibilityChange)
})

function openEditor(host: HTMLElement) {
  discardDraft = false
  mount(host, {
    doc: restoreFlinkSqlDraft(props.draftKey, props.sql ?? ''),
    schema: props.schema,
    onSave: save
  })
  editorOpen = true
  startDraftTimer()
}

function closeEditor() {
  stopDraftTimer()
  destroy()
  editorOpen = false
}

function persistDraft() {
  if (!editorOpen || discardDraft) return
  writeFlinkSqlDraft(props.draftKey, getDoc())
}

function startDraftTimer() {
  stopDraftTimer()
  draftTimer = window.setInterval(() => {
    persistDraft()
  }, DRAFT_SAVE_INTERVAL_MS)
}

function stopDraftTimer() {
  if (draftTimer === undefined) return
  window.clearInterval(draftTimer)
  draftTimer = undefined
}

function cancel() {
  discardDraft = true
  stopDraftTimer()
  clearFlinkSqlDraft(props.draftKey)
  emit('close')
}

function save() {
  persistDraft()
  emit('save', getDoc())
}

function handleVisibilityChange() {
  if (document.hidden) persistDraft()
}

function handleEscape(event: KeyboardEvent) {
  if (event.key !== 'Escape' || !props.open) return
  if (isCompletionActive()) return
  event.preventDefault()
  event.stopPropagation()
  persistDraft()
  emit('close')
}
</script>

<style scoped>
.flink-sql-workbench-backdrop {
  position: fixed;
  inset: 0;
  z-index: 1300;
  display: grid;
  place-items: center;
  padding: 20px;
  background: rgba(15, 23, 42, 0.52);
}

.flink-sql-workbench-window {
  display: grid;
  grid-template-rows: auto minmax(0, 1fr);
  width: min(1440px, calc(100vw - 40px));
  height: calc(100vh - 40px);
  overflow: hidden;
  border: 1px solid #1e293b;
  border-radius: 16px;
  background: #0b1220;
  box-shadow: 0 32px 80px rgba(15, 23, 42, 0.45);
}

.flink-sql-workbench-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  border-bottom: 1px solid #1e293b;
  background: #111827;
  color: #e2e8f0;
}

.flink-sql-workbench-header strong {
  font-size: 14px;
}

.flink-sql-editor-host {
  min-width: 0;
  min-height: 0;
  overflow: hidden;
  background: #0f172a;
}

.flink-sql-editor-host :deep(.cm-editor) {
  height: 100%;
}
</style>
