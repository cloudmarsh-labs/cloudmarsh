<template>
  <section class="admin-page">
    <div class="admin-toolbar">
      <div>
        <h3>数据源管理</h3>
        <p class="muted">在当前页完成新增、编辑、密码更新、连接测试和探表。</p>
      </div>
      <a-space>
        <a-button @click="openExcelImportModal">
          <template #icon><CloudUploadOutlined /></template>
          Excel 入湖
        </a-button>
        <a-button type="primary" @click="openCreateModal">
          <template #icon><PlusOutlined /></template>
          添加数据源
        </a-button>
      </a-space>
    </div>

    <AntSourcesTable
      :sources="sources"
      :loading="sourcesLoading"
      @refresh="loadSources"
      @edit="openEditModal"
      @test="runTest"
      @discover="openDiscoveryDrawer"
      @delete="deleteSource"
    />

    <div v-if="message" class="notice-banner" :class="message.type">
      {{ message.text }}
    </div>

    <AntSourceEditorModal
      :open="createOpen"
      :editing-source-id="editingSourceId"
      :form="form"
      @close="closeCreateModal"
      @submit="submitSource"
    />

    <AntExcelLakehouseImportModal
      :open="excelImportOpen"
      :submitting="excelImportSubmitting"
      :message="excelImportMessage"
      :result="excelImportResult"
      @close="closeExcelImportModal"
      @submit="submitExcelLakehouseImport"
    />

    <AntSourceDiscoveryDrawer
      :open="discoveryOpen"
      :active-source="activeSource"
      :tables="tables"
      :drawer-message="drawerMessage"
      @close="closeDiscoveryDrawer"
      @test="runTest"
      @discover="runDiscovery"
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
import { onMounted, reactive, ref } from 'vue'
import { CloudUploadOutlined, PlusOutlined } from '@ant-design/icons-vue'
import AntExcelLakehouseImportModal from '../components/AntExcelLakehouseImportModal.vue'
import AntSourceDiscoveryDrawer from '../components/AntSourceDiscoveryDrawer.vue'
import AntSourceEditorModal from '../components/AntSourceEditorModal.vue'
import AntSourcesTable from '../components/AntSourcesTable.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import { api, type CreateSourcePayload, type UpdateSourcePayload } from '../api/client'
import { importExcelToLakehouse } from '../composables/useExcelLakehouseImport'
import type { SourceInstance, SourceTable } from '../types/domain'
import type { ExcelLakehouseImportRequest, ExcelLakehouseImportResult } from '../types/excelImport'

const sources = ref<SourceInstance[]>([])
const tables = ref<SourceTable[]>([])
const sourcesLoading = ref(false)
const message = ref<{ type: 'success' | 'error'; text: string } | null>(null)
const drawerMessage = ref<{ type: 'success' | 'error'; text: string } | null>(null)
const createOpen = ref(false)
const excelImportOpen = ref(false)
const discoveryOpen = ref(false)
const activeSource = ref<SourceInstance | null>(null)
const editingSourceId = ref<string | null>(null)
const excelImportSubmitting = ref(false)
const excelImportMessage = ref<{ type: 'success' | 'error' | 'info' | 'warning'; text: string } | null>(null)
const excelImportResult = ref<ExcelLakehouseImportResult | null>(null)
const confirmDialog = reactive({
  open: false,
  title: '确认操作',
  message: '',
  confirmLabel: '确认'
})

let confirmResolver: ((value: boolean) => void) | null = null

const form = reactive<UpdateSourcePayload>({
  name: '',
  type: 'mysql',
  protocol: undefined,
  host: '',
  port: 3306,
  databaseName: '',
  username: '',
  password: '',
  connectionUri: '',
  connectionOptions: ''
})

function resetForm() {
  Object.assign(form, {
    name: '',
    type: 'mysql',
    protocol: undefined,
    host: '',
    port: 3306,
    databaseName: '',
    username: '',
    password: '',
    connectionUri: '',
    connectionOptions: ''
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
  if (confirmResolver) {
    confirmResolver(result)
    confirmResolver = null
  }
}

function openCreateModal() {
  editingSourceId.value = null
  resetForm()
  createOpen.value = true
}

function openExcelImportModal() {
  excelImportMessage.value = null
  excelImportResult.value = null
  excelImportOpen.value = true
}

function closeExcelImportModal() {
  excelImportOpen.value = false
  excelImportMessage.value = null
  excelImportResult.value = null
}

async function openEditModal(source: SourceInstance) {
  if (source.type === 'excel') {
    return
  }
  let detail = source
  try {
    detail = await api.getSource(source.id)
  } catch (error) {
    showError(error)
    return
  }
  editingSourceId.value = source.id
  Object.assign(form, {
    name: detail.name,
    type: detail.type,
    protocol: detail.type === 'clickhouse' ? (detail.protocol ?? 'http') : detail.type === 'mongodb' ? (detail.protocol ?? 'mongodb') : undefined,
    host: detail.type === 'mongodb' ? '' : detail.host,
    port: detail.type === 'mongodb' ? 0 : detail.port,
    databaseName: detail.databaseName,
    username: detail.type === 'mongodb' ? '' : detail.username,
    password: '',
    connectionUri: '',
    connectionOptions: detail.connectionOptions ?? ''
  })
  createOpen.value = true
}

function closeCreateModal() {
  createOpen.value = false
  editingSourceId.value = null
  resetForm()
}

function openDiscoveryDrawer(source: SourceInstance) {
  activeSource.value = source
  discoveryOpen.value = true
  drawerMessage.value = null
  void loadSourceTables(source.id)
}

function closeDiscoveryDrawer() {
  discoveryOpen.value = false
}

async function loadSources() {
  sourcesLoading.value = true
  try {
    sources.value = await api.listSources()
    if (activeSource.value) {
      activeSource.value = sources.value.find((item) => item.id === activeSource.value?.id) ?? activeSource.value
    }
  } catch (error) {
    showError(error)
  } finally {
    sourcesLoading.value = false
  }
}

async function loadSourceTables(id: string) {
  try {
    tables.value = await api.listSourceTables(id)
  } catch (error) {
    showDrawerError(error)
  }
}

async function submitSource() {
  const isEditing = Boolean(editingSourceId.value)
  try {
    const source = editingSourceId.value
      ? await api.updateSource(editingSourceId.value, form)
      : await api.createSource(form as CreateSourcePayload)
    message.value = {
      type: 'success',
      text: isEditing ? `数据源已更新：${source.name}` : '数据源已创建。'
    }
    closeCreateModal()
    await loadSources()
    if (!isEditing) {
      openDiscoveryDrawer(source)
    }
  } catch (error) {
    showError(error)
  }
}

async function submitExcelLakehouseImport(payload: ExcelLakehouseImportRequest) {
  if (excelImportSubmitting.value) {
    return
  }

  excelImportSubmitting.value = true
  excelImportMessage.value = { type: 'info', text: '正在上传 Excel，并生成入湖任务。' }
  excelImportResult.value = null
  try {
    const result = await importExcelToLakehouse(payload)
    excelImportResult.value = result
    const failedCount = result.jobs.filter((item) => item.status === 'failed').length
    const releasedCount = result.jobs.filter((item) => item.status === 'released').length
    if (failedCount > 0) {
      excelImportMessage.value = {
        type: 'warning',
        text: `已发布 ${releasedCount} 个任务，${failedCount} 个 sheet 处理失败。`
      }
      message.value = {
        type: 'error',
        text: `Excel 入湖部分失败：${failedCount} 个 sheet 未完成。`
      }
    } else {
      excelImportMessage.value = {
        type: 'success',
        text: `Excel 入湖完成，已发布 ${releasedCount} 个任务。`
      }
      message.value = {
        type: 'success',
        text: `Excel 入湖完成：${result.source.name}`
      }
    }
    await loadSources()
  } catch (error) {
    excelImportMessage.value = {
      type: 'error',
      text: error instanceof Error ? error.message : 'Excel 入湖失败'
    }
    showError(error)
  } finally {
    excelImportSubmitting.value = false
  }
}

async function deleteSource(source: SourceInstance) {
  const confirmed = await requestConfirmation({
    title: '删除数据源',
    message: `确认删除数据源“${source.name}”吗？如果它仍被同步任务引用，将无法删除。`,
    confirmLabel: '确认删除'
  })
  if (!confirmed) {
    return
  }

  try {
    await api.deleteSource(source.id)
    message.value = { type: 'success', text: `数据源已删除：${source.name}` }
    if (activeSource.value?.id === source.id) {
      closeDiscoveryDrawer()
      activeSource.value = null
      tables.value = []
    }
    await loadSources()
  } catch (error) {
    showError(error)
  }
}

async function runTest(id: string) {
  try {
    const source = await api.testSource(id)
    const databaseCount = source.databases?.length ?? 0
    const suffix = databaseCount > 0 ? `，发现 ${databaseCount} 个库` : ''
    message.value = { type: 'success', text: `连接测试成功：${source.name}${suffix}` }
    if (activeSource.value?.id === id) {
      activeSource.value = source
      drawerMessage.value = { type: 'success', text: `连接测试成功：${source.name}${suffix}` }
    }
    await loadSources()
  } catch (error) {
    showError(error)
    showDrawerError(error)
  }
}

async function runDiscovery(id: string, databaseNames?: string[]) {
  try {
    const discoveredTables = await api.discoverSource(id, databaseNames)
    await loadSourceTables(id)
    const databaseLabel = databaseNames?.length ? `：${databaseNames.join('、')}` : ''
    drawerMessage.value = { type: 'success', text: `探测完成${databaseLabel}，发现 ${discoveredTables.length} 张表。` }
    await loadSources()
  } catch (error) {
    showDrawerError(error)
  }
}

function showError(error: unknown) {
  message.value = {
    type: 'error',
    text: error instanceof Error ? error.message : '请求失败'
  }
}

function showDrawerError(error: unknown) {
  drawerMessage.value = {
    type: 'error',
    text: error instanceof Error ? error.message : '请求失败'
  }
}

onMounted(loadSources)
</script>
