<template>
  <section class="admin-page">
    <div class="admin-toolbar">
      <div>
        <h3>数据源管理</h3>
        <p class="muted">在当前页完成新增、编辑、密码更新、连接测试和探表。</p>
      </div>
      <div class="button-row">
        <UiButton variant="ghost" label="上传 Excel" @click="openExcelUploadModal" />
        <UiButton variant="primary" label="添加数据源" @click="openCreateModal" />
      </div>
    </div>

    <PanelCard title="数据源列表">
      <div class="table-actions">
        <UiButton variant="ghost" label="刷新列表" @click="loadSources" />
      </div>
      <div class="admin-table-wrap">
        <table class="admin-table source-admin-table">
          <thead>
            <tr>
              <th>名称</th>
              <th>类型</th>
              <th>连接地址</th>
              <th>库名</th>
              <th>状态</th>
              <th>最近测试</th>
              <th class="source-col-actions">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="source in sources" :key="source.id">
              <td><strong>{{ source.name }}</strong></td>
              <td><span class="badge">{{ source.type }}</span></td>
              <td>{{ sourceAddress(source) }}</td>
              <td>{{ source.databaseName }}</td>
              <td><span class="badge status-badge" :class="source.status">{{ source.status }}</span></td>
              <td>{{ formatDate(source.lastTestedAt) }}</td>
              <td class="source-actions-cell">
                <div class="table-row-actions source-row-actions">
                  <UiButton v-if="source.type !== 'excel'" variant="ghost" size="small" label="编辑" @click="openEditModal(source)" />
                  <UiButton v-if="source.type !== 'excel'" variant="ghost" size="small" label="测试" @click="runTest(source.id)" />
                  <UiButton variant="ghost" size="small" label="探表" @click="openDiscoveryDrawer(source)" />
                  <UiButton variant="danger" size="small" label="删除" @click="deleteSource(source)" />
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="!sources.length" class="muted">当前还没有数据源，先新增一个数据源。</p>
    </PanelCard>

    <div v-if="message" class="notice-banner" :class="message.type">
      {{ message.text }}
    </div>

    <OverlayModal :open="createOpen" :title="editingSourceId ? '编辑数据源' : '新增数据源'" @close="closeCreateModal">
      <form class="form-grid" @submit.prevent="submitSource">
        <label>
          <span>数据源名称</span>
          <input v-model="form.name" required placeholder="sample-mysql" />
        </label>
        <label>
          <span>类型</span>
          <SearchSelect v-model="form.type" :options="sourceTypeOptions" placeholder="选择类型" />
        </label>
        <label v-if="form.type === 'clickhouse'">
          <span>协议</span>
          <SearchSelect
            v-model="form.protocol"
            :options="clickhouseProtocolOptions"
            placeholder="选择协议"
          />
        </label>
        <label>
          <span>主机</span>
          <input v-model="form.host" required placeholder="svc-9c202c3e.example.invalid" />
        </label>
        <label>
          <span>端口</span>
          <input v-model.number="form.port" type="number" required />
        </label>
        <label>
          <span>数据库</span>
          <input v-model="form.databaseName" required placeholder="sample" />
        </label>
        <label>
          <span>用户名</span>
          <input v-model="form.username" required placeholder="readonly" />
        </label>
        <label class="full-row">
          <span>密码</span>
          <input
            v-model="form.password"
            type="password"
            :required="!editingSourceId"
            :placeholder="editingSourceId ? '留空则保持当前密码不变' : '请输入数据库密码'"
          />
        </label>
        <div class="form-actions full-row">
          <UiButton variant="primary" type="submit" :label="editingSourceId ? '保存修改' : '保存数据源'" />
          <UiButton variant="ghost" label="取消" @click="closeCreateModal" />
        </div>
      </form>
    </OverlayModal>

    <OverlayModal :open="excelUploadOpen" title="上传 Excel 数据源" @close="closeExcelUploadModal">
      <form class="form-grid" @submit.prevent="submitExcelUpload">
        <label class="full-row">
          <span>Excel 文件</span>
          <input type="file" accept=".xlsx" required @change="handleExcelFileChange" />
        </label>
        <p class="muted full-row">
          上传后会自动解析每个 sheet，生成一个 Excel 数据源和多张 sheet 表；同步任务里选择对应 sheet 后，平台会生成默认 Flink SQL。
        </p>
        <div class="form-actions full-row">
          <UiButton
            variant="primary"
            type="submit"
            label="上传并生成表"
            :loading="excelUploading"
            loading-text="上传解析中..."
          />
          <UiButton variant="ghost" label="取消" @click="closeExcelUploadModal" />
        </div>
      </form>
    </OverlayModal>

    <SlideDrawer
      :open="discoveryOpen"
      title="连接测试与探表"
      @close="closeDiscoveryDrawer"
    >
      <div v-if="activeSource" class="stack">
        <div class="detail-grid">
          <div>
            <span class="detail-label">名称</span>
            <strong>{{ activeSource.name }}</strong>
          </div>
          <div>
            <span class="detail-label">类型</span>
            <strong>{{ activeSource.type }}</strong>
          </div>
          <div>
            <span class="detail-label">连接地址</span>
            <strong>{{ sourceAddress(activeSource) }}</strong>
          </div>
          <div>
            <span class="detail-label">数据库</span>
            <strong>{{ activeSource.databaseName }}</strong>
          </div>
        </div>

        <div class="button-row">
          <UiButton v-if="activeSource.type !== 'excel'" variant="ghost" label="测试" @click="runTest(activeSource.id)" />
          <UiButton
            variant="primary"
            :label="activeSource.type === 'excel' ? '刷新表' : '探表'"
            @click="runDiscovery(activeSource.id)"
          />
        </div>

        <div v-if="drawerMessage" class="notice-banner" :class="drawerMessage.type">
          {{ drawerMessage.text }}
        </div>

        <div class="admin-table-wrap">
          <table class="admin-table">
            <thead>
              <tr>
                <th>表名</th>
                <th>主键</th>
                <th>索引</th>
                <th>更新时间字段</th>
                <th>字段摘要</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="table in tables" :key="table.id">
                <td><strong>{{ table.tableName }}</strong></td>
                <td>{{ table.primaryKey || '-' }}</td>
                <td class="table-ellipsis" :title="formatIndexes(table)">{{ formatIndexes(table) }}</td>
                <td>{{ table.updateColumn || '-' }}</td>
                <td class="table-ellipsis">{{ formatColumns(table) }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-if="!tables.length" class="muted">当前还没有探测结果，先执行一次“探测表”。</p>
      </div>
    </SlideDrawer>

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
import { onMounted, reactive, ref, watch } from 'vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import OverlayModal from '../components/OverlayModal.vue'
import PanelCard from '../components/PanelCard.vue'
import SearchSelect from '../components/SearchSelect.vue'
import SlideDrawer from '../components/SlideDrawer.vue'
import UiButton from '../components/UiButton.vue'
import { api, type CreateSourcePayload, type UpdateSourcePayload } from '../api/client'
import type { ClickHouseProtocol, SourceIndex, SourceInstance, SourceTable } from '../types/domain'

const sources = ref<SourceInstance[]>([])
const tables = ref<SourceTable[]>([])
const message = ref<{ type: 'success' | 'error'; text: string } | null>(null)
const drawerMessage = ref<{ type: 'success' | 'error'; text: string } | null>(null)
const createOpen = ref(false)
const excelUploadOpen = ref(false)
const discoveryOpen = ref(false)
const activeSource = ref<SourceInstance | null>(null)
const editingSourceId = ref<string | null>(null)
const excelFile = ref<File | null>(null)
const excelUploading = ref(false)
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
  password: ''
})

const sourceTypeOptions = [
  { label: 'MySQL', value: 'mysql' },
  { label: 'ClickHouse', value: 'clickhouse', keywords: ['ck'] }
]

const clickhouseProtocolOptions = [
  { label: 'HTTP', value: 'http' },
  { label: 'native', value: 'native' }
]

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '未测试'
}

function sourceAddress(source: SourceInstance) {
  if (source.type === 'excel') {
    return 'Excel 文件'
  }
  return `${source.host}:${source.port}`
}

function formatColumns(table: SourceTable) {
  return table.columns.map((column) => {
    const comment = column.comment ? `(${column.comment})` : ''
    return `${column.name}:${column.dataType}${comment}`
  }).join(', ')
}

function formatIndex(index: SourceIndex) {
  const tags: string[] = []
  if (index.unique && index.name.toUpperCase() !== 'PRIMARY') {
    tags.push('UNIQUE')
  }
  if (index.type && !['BTREE', 'PRIMARY', 'PRIMARY_KEY'].includes(index.type.toUpperCase())) {
    tags.push(index.type)
  }

  const header = tags.length ? `${index.name}[${tags.join('/')}]` : index.name
  const columns = index.columns?.length ? index.columns.join(', ') : '-'
  return `${header}(${columns})`
}

function formatIndexes(table: SourceTable) {
  if (!table.indexes?.length) {
    return '-'
  }
  return table.indexes.map(formatIndex).join(' ; ')
}

function resetForm() {
  Object.assign(form, {
    name: '',
    type: 'mysql',
    protocol: undefined,
    host: '',
    port: 3306,
    databaseName: '',
    username: '',
    password: ''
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

function openExcelUploadModal() {
  excelFile.value = null
  excelUploadOpen.value = true
}

function closeExcelUploadModal() {
  excelUploadOpen.value = false
  excelFile.value = null
}

function handleExcelFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  excelFile.value = input.files?.[0] ?? null
}

function openEditModal(source: SourceInstance) {
  if (source.type === 'excel') {
    return
  }
  editingSourceId.value = source.id
  Object.assign(form, {
    name: source.name,
    type: source.type,
    protocol: source.type === 'clickhouse' ? (source.protocol ?? 'http') : undefined,
    host: source.host,
    port: source.port,
    databaseName: source.databaseName,
    username: source.username,
    password: ''
  })
  createOpen.value = true
}

watch(
  () => form.type,
  (type) => {
    if (type === 'clickhouse') {
      form.protocol = (form.protocol as ClickHouseProtocol | undefined) ?? 'http'
      if (form.port === 3306) {
        form.port = 8123
      }
      return
    }

    form.protocol = undefined
    if (form.port === 8123 || form.port === 9000 || form.port === 8443 || form.port === 9440) {
      form.port = 3306
    }
  }
)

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
  try {
    sources.value = await api.listSources()
    if (activeSource.value) {
      activeSource.value = sources.value.find((item) => item.id === activeSource.value?.id) ?? activeSource.value
    }
  } catch (error) {
    showError(error)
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

async function submitExcelUpload() {
  if (!excelFile.value) {
    message.value = { type: 'error', text: '请先选择 .xlsx 文件' }
    return
  }

  excelUploading.value = true
  try {
    const result = await api.uploadExcelSource(excelFile.value)
    message.value = {
      type: 'success',
      text: `Excel 数据源已创建：${result.source.name}，发现 ${result.tables.length} 个 sheet。`
    }
    closeExcelUploadModal()
    await loadSources()
    openDiscoveryDrawer(result.source)
  } catch (error) {
    showError(error)
  } finally {
    excelUploading.value = false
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
    message.value = { type: 'success', text: `连接测试成功：${source.name}` }
    if (activeSource.value?.id === id) {
      drawerMessage.value = { type: 'success', text: `连接测试成功：${source.name}` }
    }
    await loadSources()
  } catch (error) {
    showError(error)
    showDrawerError(error)
  }
}

async function runDiscovery(id: string) {
  try {
    tables.value = await api.discoverSource(id)
    drawerMessage.value = { type: 'success', text: `探测完成，发现 ${tables.value.length} 张表。` }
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

<style scoped>
.source-admin-table {
  min-width: 1040px;
}

.source-col-actions {
  width: 1%;
  min-width: 240px;
  text-align: center;
}

.source-actions-cell {
  width: 1%;
  white-space: nowrap;
}

.source-row-actions {
  flex-wrap: nowrap;
  justify-content: flex-end;
}

.source-row-actions :deep(button) {
  flex: 0 0 auto;
  white-space: nowrap;
}
</style>
