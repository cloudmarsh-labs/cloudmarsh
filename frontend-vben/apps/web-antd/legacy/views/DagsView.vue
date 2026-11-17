<template>
  <section class="admin-page">
    <div class="admin-toolbar">
      <div>
        <h3>DAG 编排</h3>
        <p class="muted">统一配置任务上下游关系，让同步任务由 DAG 总调度触发。</p>
      </div>
      <a-button type="primary" @click="openCreateModal">新建 DAG</a-button>
    </div>

    <AntDagsTable
      v-model:search-term="searchTerm"
      :dags="dags"
      :loading="dagsLoading"
      :total="dagTotal"
      :page="dagPage"
      :page-size="dagPageSize"
      :page-count="dagPageCount"
      @refresh="loadDAGs()"
      @page="goDAGPage"
      @design="openDesigner"
      @configure="openEditModal"
      @delete="deleteDAG"
    />

    <ToastStack :items="toasts" @dismiss="dismissToast" />

    <AntDagEditorModal
      :open="modalOpen"
      :editing-dag-id="editingDAGId"
      :form="form"
      @close="closeModal"
      @submit="submitDAG"
    />

    <ConfirmDialog
      :open="confirmDialog.open"
      :title="confirmDialog.title"
      :message="confirmDialog.message"
      :confirm-label="confirmDialog.confirmLabel"
      @confirm="resolveConfirmation(true)"
      @cancel="resolveConfirmation(false)"
    />
  </section>
</template>

<script setup lang="ts">
// @ts-nocheck -- 生产版本原样复用的血缘/DAG 页面。
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'

import { api, type UpdateDAGPayload } from '../api/client'
import AntDagEditorModal from '../components/AntDagEditorModal.vue'
import AntDagsTable from '../components/AntDagsTable.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ToastStack from '../components/ToastStack.vue'
import type { DAGWorkflow } from '../types/domain'

const router = useRouter()
const dags = ref<DAGWorkflow[]>([])
const dagsLoading = ref(false)
const searchTerm = ref('')
const dagPage = ref(1)
const dagPageSize = ref(20)
const dagTotal = ref(0)
const modalOpen = ref(false)
const editingDAGId = ref<string | null>(null)
const toasts = ref<Array<{ id: string; type: 'success' | 'error' | 'info'; title: string; text: string }>>([])
const confirmDialog = reactive({
  open: false,
  title: '确认操作',
  message: '',
  confirmLabel: '确认'
})
let confirmResolver: ((value: boolean) => void) | null = null
let dagSearchTimer: number | null = null
let dagRefreshTimer: number | null = null
let dagRequestId = 0
const DAG_REFRESH_INTERVAL_MS = 30000

const form = reactive<UpdateDAGPayload>({
  name: '',
  description: '',
  status: 'draft',
  schedule: {
    enabled: false,
    cron: ''
  }
})

const dagPageCount = computed(() => Math.max(1, Math.ceil(dagTotal.value / dagPageSize.value)))

function resetForm() {
  Object.assign(form, {
    name: '',
    description: '',
    status: 'draft',
    schedule: {
      enabled: false,
      cron: ''
    }
  })
}

function requestConfirmation(options: { title: string; message: string; confirmLabel: string }) {
  confirmDialog.title = options.title
  confirmDialog.message = options.message
  confirmDialog.confirmLabel = options.confirmLabel
  confirmDialog.open = true
  return new Promise<boolean>((resolve) => {
    confirmResolver = resolve
  })
}

function resolveConfirmation(result: boolean) {
  confirmDialog.open = false
  confirmResolver?.(result)
  confirmResolver = null
}

function openCreateModal() {
  editingDAGId.value = null
  resetForm()
  modalOpen.value = true
}

function openEditModal(dag: DAGWorkflow) {
  editingDAGId.value = dag.id
  form.name = dag.name
  form.description = dag.description
  form.status = dag.status
  form.schedule.enabled = dag.schedule.enabled
  form.schedule.cron = dag.schedule.cron ?? ''
  modalOpen.value = true
}

function closeModal() {
  modalOpen.value = false
  editingDAGId.value = null
  resetForm()
}

async function loadDAGs(page = dagPage.value, options: { silent?: boolean } = {}) {
  const requestId = ++dagRequestId
  if (!options.silent) {
    dagsLoading.value = true
  }
  try {
    const result = await api.listDAGsPage(page, dagPageSize.value, searchTerm.value.trim())
    if (requestId !== dagRequestId) {
      return
    }
    dags.value = result.items
    dagTotal.value = result.total
    dagPage.value = result.page
    dagPageSize.value = result.pageSize
  } catch (error) {
    showError(error)
  } finally {
    if (requestId === dagRequestId && !options.silent) {
      dagsLoading.value = false
    }
  }
}

async function goDAGPage(page: number, pageSize = dagPageSize.value) {
  dagPageSize.value = pageSize
  const targetPage = Math.min(Math.max(1, page), Math.max(1, Math.ceil(dagTotal.value / pageSize)))
  await loadDAGs(targetPage)
}

async function submitDAG() {
  try {
    const isEditing = Boolean(editingDAGId.value)
    const payload = {
      ...form,
      schedule: {
        enabled: form.schedule.enabled,
        cron: form.schedule.enabled ? form.schedule.cron : ''
      }
    }
    const dag = editingDAGId.value
      ? await api.updateDAG(editingDAGId.value, payload)
      : await api.createDAG(payload)
    pushToast('success', isEditing ? 'DAG 配置已保存' : 'DAG 已创建', isEditing ? dag.name : '正在打开 DAG 设计页。')
    closeModal()
    await loadDAGs(dagPage.value)
    if (!isEditing && dag.id) {
      await router.push(`/dags/${dag.id}`)
    }
  } catch (error) {
    showError(error)
  }
}

async function deleteDAG(dag: DAGWorkflow) {
  const confirmed = await requestConfirmation({
    title: '删除 DAG',
    message: `确认删除 DAG“${dag.name}”吗？这只会删除编排定义，不会删除同步任务。`,
    confirmLabel: '确认删除'
  })
  if (!confirmed) return
  try {
    await api.deleteDAG(dag.id)
    pushToast('success', 'DAG 已删除', dag.name)
    await loadDAGs(dagPage.value)
  } catch (error) {
    showError(error)
  }
}

function openDesigner(id: string) {
  void router.push(`/dags/${id}`)
}

function showError(error: unknown) {
  pushToast('error', '请求失败', error instanceof Error ? error.message : '请求失败')
}

function pushToast(type: 'success' | 'error' | 'info', title: string, text: string) {
  const id = `${Date.now()}-${Math.random().toString(16).slice(2, 8)}`
  toasts.value = [...toasts.value, { id, type, title, text }]
  window.setTimeout(() => dismissToast(id), 3200)
}

function dismissToast(id: string) {
  toasts.value = toasts.value.filter((item) => item.id !== id)
}

watch(searchTerm, () => {
  if (dagSearchTimer !== null) {
    window.clearTimeout(dagSearchTimer)
  }
  dagSearchTimer = window.setTimeout(() => {
    void loadDAGs(1)
  }, 250)
})

onMounted(() => {
  void loadDAGs()
  startDAGRefresh()
})

onBeforeUnmount(() => {
  if (dagSearchTimer !== null) {
    window.clearTimeout(dagSearchTimer)
  }
  stopDAGRefresh()
})

function startDAGRefresh() {
  if (typeof window === 'undefined') return
  stopDAGRefresh()
  dagRefreshTimer = window.setInterval(() => {
    if (document.hidden || dagsLoading.value) {
      return
    }
    void loadDAGs(dagPage.value, { silent: true })
  }, DAG_REFRESH_INTERVAL_MS)
  document.addEventListener('visibilitychange', handleDAGVisibilityChange)
}

function stopDAGRefresh() {
  if (typeof window === 'undefined') return
  if (dagRefreshTimer !== null) {
    window.clearInterval(dagRefreshTimer)
    dagRefreshTimer = null
  }
  document.removeEventListener('visibilitychange', handleDAGVisibilityChange)
}

function handleDAGVisibilityChange() {
  if (document.hidden || dagsLoading.value) {
    return
  }
  void loadDAGs(dagPage.value, { silent: true })
}
</script>
