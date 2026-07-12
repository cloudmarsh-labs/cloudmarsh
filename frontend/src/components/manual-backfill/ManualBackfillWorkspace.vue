<template>
  <a-tabs v-model:active-key="activeTab" class="backfill-workspace-tabs">
    <a-tab-pane key="manual" tab="手动补数">
      <ManualBackfillPanel
        :targets="targets"
        :target-loading="activeTargetState.loading"
        :target-has-more="activeTargetState.page * targetPageSize < activeTargetState.total"
        :target-error="activeTargetState.error"
        :submitting="submitting"
        @target-type-change="handleTargetTypeChange"
        @target-search="handleTargetSearch"
        @target-load-more="loadMoreTargets"
        @target-select="loadTargetDetail"
        @submit="submitManualBackfill"
      />
    </a-tab-pane>
    <a-tab-pane key="sensors" tab="自动感知">
      <slot name="sensors" />
    </a-tab-pane>
    <a-tab-pane key="records" tab="补数记录">
      <ManualBackfillRunsTable
        :batches="batches"
        :loading="loading"
        :error-text="recordsError"
        :status="status"
        :page="page"
        :page-size="pageSize"
        :total="total"
        @status-change="handleStatusChange"
        @page-change="handlePageChange"
        @refresh="loadBatches(false)"
      />
    </a-tab-pane>
  </a-tabs>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, shallowRef, watch } from 'vue'
import { api } from '../../api/client'
import type {
  CreateManualBackfillBatchPayload,
  ManualBackfillBatch,
  ManualBackfillBatchStatus,
  ManualBackfillSubmission,
  ManualBackfillTarget,
  ManualBackfillTargetType
} from '../../types/manual-backfill'
import ManualBackfillPanel from './ManualBackfillPanel.vue'
import ManualBackfillRunsTable from './ManualBackfillRunsTable.vue'

type WorkspaceTab = 'manual' | 'sensors' | 'records'
type TargetState = { page: number; total: number; query: string; loading: boolean; error: string; requestId: number }

const emit = defineEmits<{
  (event: 'sensor-activate'): void
  (event: 'toast', value: { type: 'success' | 'error'; title: string; text: string }): void
}>()

const targetPageSize = 20
const activeTab = ref<WorkspaceTab>('manual')
const activeTargetType = ref<ManualBackfillTargetType>('job')
const targets = shallowRef<ManualBackfillTarget[]>([])
const targetStates = reactive<Record<ManualBackfillTargetType, TargetState>>({
  job: { page: 0, total: 0, query: '', loading: false, error: '', requestId: 0 },
  dag: { page: 0, total: 0, query: '', loading: false, error: '', requestId: 0 }
})
const activeTargetState = computed(() => targetStates[activeTargetType.value])
const batches = shallowRef<ManualBackfillBatch[]>([])
const status = ref<ManualBackfillBatchStatus | ''>('')
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const loading = ref(false)
const submitting = ref(false)
const recordsError = ref('')
let recordsRequestId = 0
let searchTimer: ReturnType<typeof window.setTimeout> | undefined
let refreshTimer: ReturnType<typeof window.setInterval> | undefined

watch(activeTab, (nextTab) => {
  if (nextTab === 'sensors') emit('sensor-activate')
  if (nextTab === 'records') {
    void loadBatches(false)
    startRecordsRefresh()
  } else {
    stopRecordsRefresh()
  }
})

onMounted(() => {
  void loadTargets('job', true, '')
  document.addEventListener('visibilitychange', handleVisibilityChange)
})

onBeforeUnmount(() => {
  if (searchTimer) window.clearTimeout(searchTimer)
  stopRecordsRefresh()
  document.removeEventListener('visibilitychange', handleVisibilityChange)
})

async function loadTargets(type: ManualBackfillTargetType, reset: boolean, query: string) {
  const state = targetStates[type]
  if (state.loading && !reset) return
  const nextPage = reset ? 1 : state.page + 1
  const requestId = ++state.requestId
  state.loading = true
  state.error = ''
  try {
    const result = await api.listManualBackfillTargets(type, nextPage, targetPageSize, { query })
    if (requestId !== state.requestId) return
    const incoming = Array.isArray(result.items) ? result.items : []
    const retained = reset ? targets.value.filter((target) => target.type !== type) : targets.value
    targets.value = mergeTargets(retained, incoming)
    state.page = Number(result.page ?? nextPage)
    state.total = Number(result.total ?? incoming.length)
    state.query = query
  } catch (error) {
    if (requestId === state.requestId) {
      state.error = errorMessage(error, '补数执行对象加载失败')
    }
  } finally {
    if (requestId === state.requestId) state.loading = false
  }
}

function handleTargetTypeChange(type: ManualBackfillTargetType) {
  activeTargetType.value = type
  const state = targetStates[type]
  if (state.page === 0) void loadTargets(type, true, '')
}

function handleTargetSearch(value: { type: ManualBackfillTargetType; query: string }) {
  if (searchTimer) window.clearTimeout(searchTimer)
  searchTimer = window.setTimeout(() => {
    void loadTargets(value.type, true, value.query.trim())
  }, 220)
}

function loadMoreTargets(type: ManualBackfillTargetType) {
  const state = targetStates[type]
  if (state.loading || state.page * targetPageSize >= state.total) return
  void loadTargets(type, false, state.query)
}

async function loadTargetDetail(value: { type: ManualBackfillTargetType; id: string }) {
  try {
    const detail = await api.getManualBackfillTarget(value.type, value.id)
    targets.value = mergeTargets(
      targets.value.filter((target) => target.type !== detail.type || target.id !== detail.id),
      [detail]
    )
  } catch (error) {
    emit('toast', { type: 'error', title: '配置加载失败', text: errorMessage(error, '执行对象详情加载失败') })
  }
}

async function submitManualBackfill(submission: ManualBackfillSubmission) {
  if (submitting.value) return
  submitting.value = true
  try {
    const requestKey = createManualBackfillRequestKey()
    const payload: CreateManualBackfillBatchPayload = {
      targetType: submission.draft.targetType,
      targetId: submission.draft.targetId,
      selectionMode: submission.draft.selectionMode,
      granularity: submission.draft.granularity,
      start: submission.draft.start,
      end: submission.draft.end,
      specificValues: submission.draft.specificValues,
      concurrency: submission.draft.concurrency,
      requestKey
    }
    const batch = await api.createManualBackfillBatch(payload)
    page.value = 1
    activeTab.value = 'records'
    await loadBatches(false, 1, pageSize.value)
    emit('toast', {
      type: 'success',
      title: '补数批次已提交',
      text: `${batch.targetName} 已创建 ${batch.instanceCount} 个运行实例`
    })
  } catch (error) {
    emit('toast', { type: 'error', title: '提交失败', text: errorMessage(error, '补数批次提交失败') })
  } finally {
    submitting.value = false
  }
}

async function loadBatches(silent = false, nextPage = page.value, nextPageSize = pageSize.value) {
  if (loading.value && silent) return
  const requestId = ++recordsRequestId
  if (!silent) loading.value = true
  recordsError.value = ''
  try {
    const result = await api.listManualBackfillBatches(nextPage, nextPageSize, { status: status.value })
    if (requestId !== recordsRequestId) return
    batches.value = Array.isArray(result.items) ? result.items : []
    total.value = Number(result.total ?? 0)
    page.value = Number(result.page ?? nextPage)
    pageSize.value = Number(result.pageSize ?? nextPageSize)
  } catch (error) {
    if (requestId === recordsRequestId && !silent) {
      recordsError.value = errorMessage(error, '补数记录加载失败')
    }
  } finally {
    if (requestId === recordsRequestId && !silent) loading.value = false
  }
}

function handleStatusChange(value: ManualBackfillBatchStatus | '') {
  status.value = value
  page.value = 1
  void loadBatches(false, 1, pageSize.value)
}

function handlePageChange(nextPage: number, nextPageSize: number) {
  page.value = nextPage
  pageSize.value = nextPageSize
  void loadBatches(false, nextPage, nextPageSize)
}

function startRecordsRefresh() {
  stopRecordsRefresh()
  refreshTimer = window.setInterval(() => {
    if (activeTab.value === 'records' && document.visibilityState === 'visible') void loadBatches(true)
  }, 30_000)
}

function stopRecordsRefresh() {
  if (refreshTimer) window.clearInterval(refreshTimer)
  refreshTimer = undefined
}

function handleVisibilityChange() {
  if (document.visibilityState === 'visible' && activeTab.value === 'records') void loadBatches(true)
}

function mergeTargets(current: ManualBackfillTarget[], incoming: ManualBackfillTarget[]) {
  const byKey = new Map(current.map((target) => [`${target.type}:${target.id}`, target]))
  for (const target of incoming) {
    const key = `${target.type}:${target.id}`
    const existing = byKey.get(key)
    byKey.set(key, {
      ...existing,
      ...target,
      runtimeVariables: target.runtimeVariables ?? existing?.runtimeVariables
    })
  }
  return Array.from(byKey.values())
}

function errorMessage(error: unknown, fallback: string) {
  return error instanceof Error && error.message.trim() ? error.message : fallback
}

function createManualBackfillRequestKey() {
  if (typeof crypto !== 'undefined' && 'randomUUID' in crypto) {
    return crypto.randomUUID()
  }
  return `mbf-${Date.now()}-${Math.random().toString(36).slice(2)}`
}
</script>

