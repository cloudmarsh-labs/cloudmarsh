<template>
  <section class="admin-page">
    <div class="admin-toolbar">
      <div>
        <h3>DAG 编排</h3>
        <p class="muted">统一配置任务上下游关系，让同步任务由 DAG 总调度触发。</p>
      </div>
      <button class="primary-button" type="button" @click="openCreateModal">新建 DAG</button>
    </div>

    <PanelCard title="DAG 列表">
      <div class="table-actions">
        <label class="dag-search" aria-label="搜索 DAG">
          <span class="dag-search-icon">⌕</span>
          <input v-model="searchTerm" class="dag-search-input" type="text" placeholder="搜索 DAG 名称 / 调度" />
          <button v-if="searchTerm" class="dag-search-clear" type="button" @click="searchTerm = ''">清空</button>
        </label>
        <button class="ghost-button" type="button" @click="loadDAGs">刷新列表</button>
      </div>

      <div class="admin-table-wrap dag-table-wrap">
        <table class="admin-table dag-table">
          <thead>
            <tr>
              <th>名称</th>
              <th>状态</th>
              <th>总调度</th>
              <th>最近运行</th>
              <th>更新时间</th>
              <th class="dag-col-actions">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="dag in filteredDAGs" :key="dag.id">
              <td>
                <strong>{{ dag.name }}</strong>
                <p v-if="dag.description" class="dag-description">{{ dag.description }}</p>
              </td>
              <td><span class="badge status-badge" :class="dag.status">{{ dagStatusLabel(dag.status) }}</span></td>
              <td class="dag-mono">{{ dag.schedule.enabled ? dag.schedule.cron : '未启用' }}</td>
              <td>
                <span v-if="dag.lastRun" class="run-pill" :class="dagRunStatusClass(dag.lastRun.status)">
                  <span class="run-pill-dot"></span>
                  {{ dagRunStatusLabel(dag.lastRun.status) }}
                </span>
                <span v-else class="muted">暂无记录</span>
              </td>
              <td>{{ formatDate(dag.updatedAt) }}</td>
              <td class="dag-actions-cell">
                <div class="table-row-actions dag-row-actions">
                  <button class="ghost-button small" type="button" @click="openDesigner(dag.id)">设计</button>
                  <button class="ghost-button small" type="button" @click="openEditModal(dag)">配置</button>
                  <button class="ghost-button small danger-button" type="button" @click="deleteDAG(dag)">删除</button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="!dags.length" class="muted">当前还没有 DAG，先新建一个编排。</p>
      <p v-else-if="!filteredDAGs.length" class="muted">没有找到匹配的 DAG。</p>
    </PanelCard>

    <div v-if="message" class="notice-banner" :class="message.type">
      {{ message.text }}
    </div>

    <OverlayModal :open="modalOpen" :title="editingDAGId ? '配置 DAG' : '新建 DAG'" @close="closeModal">
      <form class="form-grid" @submit.prevent="submitDAG">
        <label>
          <span>DAG 名称</span>
          <input v-model="form.name" required placeholder="sample-hourly-pipeline" />
        </label>
        <label>
          <span>状态</span>
          <SearchSelect v-model="form.status" :options="dagStatusOptions" placeholder="选择状态" />
        </label>
        <label class="full-row">
          <span>描述</span>
          <textarea v-model="form.description" rows="3" placeholder="描述这条编排链路的业务含义" />
        </label>
        <section class="config-section full-row">
          <button class="section-toggle" type="button" @click="scheduleOpen = !scheduleOpen">
            <span>总调度配置</span>
            <span>{{ scheduleOpen ? '收起' : form.schedule.enabled ? '已启用' : '未启用' }}</span>
          </button>
          <div v-if="scheduleOpen" class="schedule-panel">
            <label class="checkbox-row">
              <input v-model="form.schedule.enabled" type="checkbox" />
              <span>启用 DAG Cron 调度</span>
            </label>
            <label v-if="form.schedule.enabled">
              <span>Cron 表达式</span>
              <input v-model="form.schedule.cron" placeholder="0 * * * *" />
            </label>
            <p class="muted">DAG 调度会统一触发起点任务；加入 DAG 的同步任务应关闭自身调度。</p>
          </div>
        </section>
        <div class="form-actions full-row">
          <button class="primary-button" type="submit">{{ editingDAGId ? '保存配置' : '创建 DAG' }}</button>
          <button class="ghost-button" type="button" @click="closeModal">取消</button>
        </div>
      </form>
    </OverlayModal>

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
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'

import { api, type UpdateDAGPayload } from '../api/client'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import OverlayModal from '../components/OverlayModal.vue'
import PanelCard from '../components/PanelCard.vue'
import SearchSelect from '../components/SearchSelect.vue'
import type { DAGStatus, DAGWorkflow, DAGRunStatus } from '../types/domain'

const router = useRouter()
const dags = ref<DAGWorkflow[]>([])
const searchTerm = ref('')
const modalOpen = ref(false)
const scheduleOpen = ref(false)
const editingDAGId = ref<string | null>(null)
const message = ref<{ type: 'success' | 'error'; text: string } | null>(null)
const confirmDialog = reactive({
  open: false,
  title: '确认操作',
  message: '',
  confirmLabel: '确认'
})
let confirmResolver: ((value: boolean) => void) | null = null

const form = reactive<UpdateDAGPayload>({
  name: '',
  description: '',
  status: 'draft',
  schedule: {
    enabled: false,
    cron: ''
  }
})

const dagStatusOptions = [
  { label: '草稿', value: 'draft' },
  { label: '启用', value: 'active' },
  { label: '暂停', value: 'paused' }
] as const

const filteredDAGs = computed(() => {
  const keyword = searchTerm.value.trim().toLowerCase()
  if (!keyword) return dags.value
  return dags.value.filter((dag) =>
    [dag.id, dag.name, dag.description, dag.status, dag.schedule.cron]
      .some((item) => item?.toLowerCase().includes(keyword))
  )
})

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

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-'
}

function dagStatusLabel(status: DAGStatus) {
  if (status === 'active') return '启用'
  if (status === 'paused') return '暂停'
  return '草稿'
}

function dagRunStatusLabel(status: DAGRunStatus) {
  if (status === 'running') return '运行中'
  if (status === 'success') return '成功'
  if (status === 'failed') return '失败'
  if (status === 'canceled') return '已取消'
  return '等待中'
}

function dagRunStatusClass(status: DAGRunStatus) {
  if (status === 'pending') return 'run-status-deploying'
  return `run-status-${status}`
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
  scheduleOpen.value = false
  modalOpen.value = true
}

function openEditModal(dag: DAGWorkflow) {
  editingDAGId.value = dag.id
  form.name = dag.name
  form.description = dag.description
  form.status = dag.status
  form.schedule.enabled = dag.schedule.enabled
  form.schedule.cron = dag.schedule.cron ?? ''
  scheduleOpen.value = dag.schedule.enabled
  modalOpen.value = true
}

function closeModal() {
  modalOpen.value = false
  editingDAGId.value = null
  resetForm()
}

async function loadDAGs() {
  try {
    dags.value = await api.listDAGs()
  } catch (error) {
    showError(error)
  }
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
    message.value = { type: 'success', text: isEditing ? 'DAG 配置已保存。' : 'DAG 已创建。' }
    closeModal()
    await loadDAGs()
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
    message.value = { type: 'success', text: `DAG 已删除：${dag.name}` }
    await loadDAGs()
  } catch (error) {
    showError(error)
  }
}

function openDesigner(id: string) {
  void router.push(`/dags/${id}`)
}

function showError(error: unknown) {
  message.value = {
    type: 'error',
    text: error instanceof Error ? error.message : '请求失败'
  }
}

onMounted(loadDAGs)
</script>

<style scoped>
.dag-search {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  min-width: min(420px, 100%);
  padding: 0.58rem 0.78rem;
  border: 1px solid rgba(148, 163, 184, 0.22);
  border-radius: 999px;
  background: rgba(248, 250, 252, 0.92);
}

.dag-search-icon {
  color: #0e7490;
  font-weight: 800;
}

.dag-search-input {
  flex: 1;
  border: 0;
  outline: 0;
  background: transparent;
  color: #0f172a;
}

.dag-search-clear {
  border: 0;
  background: #e0f2fe;
  color: #0369a1;
  border-radius: 999px;
  padding: 0.28rem 0.62rem;
  cursor: pointer;
}

.dag-table {
  min-width: 1040px;
}

.dag-description {
  margin: 0.32rem 0 0;
  color: #64748b;
  font-size: 0.82rem;
}

.dag-mono {
  font-family: "IBM Plex Mono", "SFMono-Regular", monospace;
  color: #334155;
}

.dag-col-actions {
  width: 1%;
  min-width: 230px;
  text-align: center;
}

.dag-actions-cell {
  width: 1%;
  white-space: nowrap;
}

.dag-row-actions {
  justify-content: flex-end;
  flex-wrap: nowrap;
}

.dag-row-actions :deep(button) {
  flex: 0 0 auto;
  white-space: nowrap;
}
</style>
