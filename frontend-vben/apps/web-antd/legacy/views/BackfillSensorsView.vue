<template>
  <div class="backfill-sensors-page">
    <ToastStack :items="toasts" @dismiss="dismissToast" />

    <ManualBackfillWorkspace
      @sensor-activate="ensureSensorsLoaded"
      @toast="showToast($event.type, $event.title, $event.text)"
    >
      <template #sensors>
        <BackfillSensorTable
          v-model:keyword="keyword"
          v-model:status="status"
          :sensors="sensors"
          :loading="loading"
          :action-loading-by-id="actionLoadingById"
          :error-text="listError"
          :page="page"
          :page-size="pageSize"
          :total="total"
          @page-change="handlePageChange"
          @refresh="refreshSensors"
          @create="openCreate"
          @edit="openEdit"
          @events="openEvents"
          @run="runSensor"
          @toggle="toggleSensor"
        />
      </template>
    </ManualBackfillWorkspace>

    <BackfillSensorConfigDrawer
      :open="configOpen"
      :sensor="editingSensor"
      :sensor-summary="editingSensorSummary"
      :loading="configLoading"
      :load-error="configLoadError"
      :saving="configSaving"
      @close="closeConfig"
      @reload-sensor="reloadEditingSensor"
      @save="saveSensor"
    />

    <BackfillSensorEventsModal
      :open="eventsOpen"
      :sensor="activeEventsSensor"
      :events="events"
      :loading="eventsLoading"
      :error-text="eventsError"
      :page="eventsPage"
      :page-size="eventsPageSize"
      :total="eventsTotal"
      @close="closeEvents"
      @page-change="handleEventsPageChange"
    />
  </div>
</template>

<script setup lang="ts">
// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import { onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { api } from '../api/client'
import BackfillSensorConfigDrawer from '../components/backfill-sensors/BackfillSensorConfigDrawer.vue'
import BackfillSensorEventsModal from '../components/backfill-sensors/BackfillSensorEventsModal.vue'
import { listBackfillSensorEventsPage } from '../components/backfill-sensors/backfillSensorPagedApi'
import BackfillSensorTable from '../components/backfill-sensors/BackfillSensorTable.vue'
import ManualBackfillWorkspace from '../components/manual-backfill/ManualBackfillWorkspace.vue'
import ToastStack from '../components/ToastStack.vue'
import type {
  BackfillSensor,
  BackfillSensorDraft,
  BackfillSensorEvent,
  BackfillSensorStatus,
  BackfillSensorSummary,
  BackfillSensorUpsertPayload
} from '../types/backfill-sensors'

type BackfillSensorRecord = BackfillSensorSummary
type BackfillSensorEventRecord = BackfillSensorEvent
type BackfillSensorDraftPayload = Omit<
  BackfillSensorDraft,
  'timeField' | 'granularity' | 'recentWindowCount' | 'specificTimeValues' | 'timeRangeStart' | 'timeRangeEnd'
> & {
  timeField: string
  granularity: BackfillSensor['granularity']
  recentWindowCount: number
  specificTimeValues: string[]
  timeRangeStart: string
  timeRangeEnd: string
  strategy: BackfillSensor['strategy']
  isTimePartitionKey: boolean
  partitionTransform: string
}

type ToastType = 'success' | 'error' | 'info'

const sensors = shallowRef<BackfillSensorRecord[]>([])
const events = shallowRef<BackfillSensorEventRecord[]>([])
const keyword = ref('')
const appliedKeyword = ref('')
const status = ref<BackfillSensorStatus | ''>('')
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const loading = ref(false)
const listError = ref('')
const configOpen = ref(false)
const configLoading = ref(false)
const configLoadError = ref('')
const configSaving = ref(false)
const editingSensor = shallowRef<BackfillSensor | null>(null)
const editingSensorSummary = shallowRef<BackfillSensorRecord | null>(null)
const actionLoadingById = ref<Record<string, 'run' | 'toggle'>>({})
const eventsOpen = ref(false)
const eventsLoading = ref(false)
const eventsError = ref('')
const activeEventsSensor = shallowRef<BackfillSensorRecord | null>(null)
const eventsPage = ref(1)
const eventsPageSize = ref(20)
const eventsTotal = ref(0)
const toasts = ref<Array<{ id: string; type: ToastType; title: string; text: string }>>([])
let searchTimer: ReturnType<typeof window.setTimeout> | undefined
let requestId = 0
let eventsRequestId = 0
let configRequestId = 0
let sensorsLoaded = false

watch([keyword, status], ([nextKeyword]) => {
  if (searchTimer) {
    window.clearTimeout(searchTimer)
  }
  loading.value = true
  searchTimer = window.setTimeout(() => {
    appliedKeyword.value = nextKeyword
    page.value = 1
    void loadSensors(1, pageSize.value)
  }, 180)
})

onBeforeUnmount(() => {
  if (searchTimer) {
    window.clearTimeout(searchTimer)
  }
})

async function loadSensors(nextPage = page.value, nextPageSize = pageSize.value) {
  const currentRequestId = ++requestId
  loading.value = true
  listError.value = ''
  try {
    const result = await api.listBackfillSensors(nextPage, nextPageSize, {
      query: appliedKeyword.value,
      status: status.value
    })
    if (currentRequestId !== requestId) {
      return
    }
    sensors.value = Array.isArray(result.items) ? result.items : []
		sensorsLoaded = true
    total.value = Number(result.total ?? 0)
    page.value = Number(result.page ?? nextPage)
    pageSize.value = Number(result.pageSize ?? nextPageSize)
  } catch (error) {
    if (currentRequestId === requestId) {
      const message = errorMessage(error, '回溯感知任务加载失败')
      sensors.value = []
      total.value = 0
      page.value = nextPage
      pageSize.value = nextPageSize
      listError.value = message
      showToast('error', '加载失败', message)
    }
  } finally {
    if (currentRequestId === requestId) {
      loading.value = false
    }
  }
}

function handlePageChange(nextPage: number, nextPageSize: number) {
  page.value = nextPage
  pageSize.value = nextPageSize
  void loadSensors(nextPage, nextPageSize)
}

function refreshSensors() {
  void loadSensors()
}

function ensureSensorsLoaded() {
	if (!sensorsLoaded) void loadSensors()
}

function openCreate() {
  configRequestId++
  configLoading.value = false
  configLoadError.value = ''
  editingSensor.value = null
  editingSensorSummary.value = null
  configOpen.value = true
}

async function openEdit(id: string) {
  editingSensorSummary.value = sensors.value.find((sensor) => sensor.id === id) ?? null
  editingSensor.value = null
  configOpen.value = true
  await loadEditingSensor(id)
}

async function reloadEditingSensor() {
  const id = editingSensor.value?.id || editingSensorSummary.value?.id
  if (!id) {
    return
  }
  await loadEditingSensor(id)
}

async function loadEditingSensor(id: string) {
  const currentRequestId = ++configRequestId
  configLoading.value = true
  configLoadError.value = ''
  try {
    const sensor = await api.getBackfillSensor(id)
    if (currentRequestId !== configRequestId) {
      return
    }
    editingSensor.value = sensor
    editingSensorSummary.value = toSensorSummary(sensor)
  } catch (error) {
    if (currentRequestId === configRequestId) {
      const message = errorMessage(error, '回溯感知任务详情加载失败')
      configLoadError.value = message
      showToast('error', '配置加载失败', message)
    }
  } finally {
    if (currentRequestId === configRequestId) {
      configLoading.value = false
    }
  }
}

function closeConfig() {
  configRequestId++
  configOpen.value = false
  configLoading.value = false
  configLoadError.value = ''
  editingSensor.value = null
  editingSensorSummary.value = null
}

async function saveSensor(draft: BackfillSensorDraftPayload) {
  configSaving.value = true
  try {
    const payload: BackfillSensorUpsertPayload = {
      name: draft.name.trim(),
      tableId: draft.tableId,
      timeField: draft.timeField ?? '',
      granularity: draft.granularity ?? 'day',
      rangeType: draft.rangeType,
      recentWindowCount: draft.recentWindowCount ?? 3,
      specificTimeValues: [...(draft.specificTimeValues ?? [])],
      timeRangeStart: draft.timeRangeStart ?? '',
      timeRangeEnd: draft.timeRangeEnd ?? '',
      triggerType: draft.triggerType,
      triggerTargetId: draft.triggerTargetId,
      scanIntervalValue: draft.scanIntervalValue,
      scanIntervalUnit: draft.scanIntervalUnit,
      scanIntervalSeconds: draft.scanIntervalSeconds
    }
    if (draft.id) {
      await api.updateBackfillSensor(draft.id, payload)
    } else {
      await api.createBackfillSensor(payload)
    }
    configOpen.value = false
    configLoading.value = false
    configLoadError.value = ''
    editingSensor.value = null
    editingSensorSummary.value = null
    page.value = 1
    void loadSensors(1, pageSize.value)
    showToast('success', '配置已保存', '感知任务配置已更新，启用后开始扫描业务时间窗口')
  } catch (error) {
    showToast('error', '保存失败', errorMessage(error, '回溯感知任务保存失败'))
  } finally {
    configSaving.value = false
  }
}

async function openEvents(id: string) {
  eventsPage.value = 1
  const currentRequestId = ++eventsRequestId
  activeEventsSensor.value = sensors.value.find((sensor) => sensor.id === id) ?? null
  eventsOpen.value = true
  eventsLoading.value = true
  eventsError.value = ''
  events.value = []
  await loadEvents(id, 1, eventsPageSize.value, currentRequestId)
}

async function loadEvents(id: string, nextPage = eventsPage.value, nextPageSize = eventsPageSize.value, currentRequestId = ++eventsRequestId) {
  eventsLoading.value = true
  eventsError.value = ''
  try {
    const result = await listBackfillSensorEventsPage(id, nextPage, nextPageSize)
    if (currentRequestId !== eventsRequestId) {
      return
    }
    events.value = Array.isArray(result.items) ? result.items : []
    eventsTotal.value = Number(result.total ?? 0)
    eventsPage.value = Number(result.page ?? nextPage)
    eventsPageSize.value = Number(result.pageSize ?? nextPageSize)
  } catch (error) {
    if (currentRequestId === eventsRequestId) {
      const message = errorMessage(error, '请稍后再试')
      events.value = []
      eventsTotal.value = 0
      eventsError.value = message
      showToast('error', '事件加载失败', message)
    }
  } finally {
    if (currentRequestId === eventsRequestId) {
      eventsLoading.value = false
    }
  }
}

function handleEventsPageChange(nextPage: number, nextPageSize: number) {
  if (!activeEventsSensor.value) {
    return
  }
  eventsPage.value = nextPage
  eventsPageSize.value = nextPageSize
  void loadEvents(activeEventsSensor.value.id, nextPage, nextPageSize)
}

function closeEvents() {
  eventsRequestId++
  eventsOpen.value = false
  eventsLoading.value = false
  eventsPage.value = 1
  eventsTotal.value = 0
  eventsError.value = ''
  activeEventsSensor.value = null
  events.value = []
}

async function runSensor(id: string) {
  if (actionLoadingById.value[id]) {
    return
  }
  actionLoadingById.value = { ...actionLoadingById.value, [id]: 'run' }
  try {
    const updated = await api.runBackfillSensor(id)
    sensors.value = sensors.value.map((sensor) => (sensor.id === id ? toSensorSummary(updated) : sensor))
    showToast('success', '感知完成', '已提交一次手动感知')
  } catch (error) {
    showToast('error', '感知失败', errorMessage(error, '手动感知提交失败'))
  } finally {
    clearActionLoading(id)
  }
}

async function toggleSensor(id: string) {
  const current = sensors.value.find((sensor) => sensor.id === id)
  if (!current || actionLoadingById.value[id]) return
  actionLoadingById.value = { ...actionLoadingById.value, [id]: 'toggle' }
  try {
    const nextStatus: BackfillSensorStatus = current.status === 'active' ? 'paused' : 'active'
    const updated = await api.setBackfillSensorStatus(id, nextStatus)
    sensors.value = sensors.value.map((sensor) => (sensor.id === id ? toSensorSummary(updated) : sensor))
    showToast('success', nextStatus === 'active' ? '已启用' : '已暂停', updated.lastResult)
  } catch (error) {
    showToast('error', '状态更新失败', errorMessage(error, '请稍后再试'))
  } finally {
    clearActionLoading(id)
  }
}

function showToast(type: ToastType, title: string, text: string) {
  const id = `${Date.now()}-${Math.random().toString(16).slice(2)}`
  toasts.value = [...toasts.value, { id, type, title, text }]
  window.setTimeout(() => dismissToast(id), 3600)
}

function dismissToast(id: string) {
  toasts.value = toasts.value.filter((item) => item.id !== id)
}

function clearActionLoading(id: string) {
  const next = { ...actionLoadingById.value }
  delete next[id]
  actionLoadingById.value = next
}

function errorMessage(error: unknown, fallback: string) {
  return error instanceof Error && error.message ? error.message : fallback
}

function toSensorSummary(sensor: BackfillSensor): BackfillSensorRecord {
  return {
    id: sensor.id,
    name: sensor.name,
    cronJobName: sensor.cronJobName,
    tableId: sensor.tableId,
    catalog: sensor.catalog,
    database: sensor.database,
    table: sensor.table,
    timeField: sensor.timeField,
    granularity: sensor.granularity,
    rangeSummary: sensor.rangeSummary,
    triggerType: sensor.triggerType,
    triggerTargetId: sensor.triggerTargetId,
    triggerTargetName: sensor.triggerTargetName,
    status: sensor.status,
    lastScanAt: sensor.lastScanAt,
    lastEventAt: sensor.lastEventAt,
    lastResult: sensor.lastResult,
    eventCount: sensor.eventCount,
    scanIntervalValue: sensor.scanIntervalValue,
    scanIntervalUnit: sensor.scanIntervalUnit,
    scanIntervalSeconds: sensor.scanIntervalSeconds,
    scanIntervalLabel: sensor.scanIntervalLabel
  }
}
</script>

<style scoped>
.backfill-sensors-page {
  min-width: 0;
}
</style>
