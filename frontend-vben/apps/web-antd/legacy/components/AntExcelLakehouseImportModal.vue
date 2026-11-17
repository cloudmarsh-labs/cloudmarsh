<template>
  <a-modal
    class="excel-lakehouse-import-modal"
    :open="open"
    title="Excel 入湖"
    :width="720"
    :footer="null"
    destroy-on-close
    keyboard
    :mask-closable="false"
    @cancel="$emit('close')"
  >
    <a-form class="excel-import-form" layout="vertical">
      <div class="excel-import-grid">
        <div>
          <a-form-item label="Excel 文件" required>
            <div class="excel-upload-panel">
              <input
                ref="fileInputRef"
                class="excel-native-file-input"
                type="file"
                accept=".xlsx"
                tabindex="-1"
                aria-hidden="true"
                @change="handleFileChange"
              />
              <a-button :disabled="controlsDisabled" @click="openFileDialog">
                <template #icon><CloudUploadOutlined /></template>
                选择 Excel 文件
              </a-button>

              <div v-if="form.file" class="excel-selected-file">
                <FileExcelOutlined />
                <span class="excel-selected-file-name">{{ form.file.name }}</span>
                <a-button type="link" danger size="small" :disabled="controlsDisabled" @click="removeFile">
                  移除
                </a-button>
              </div>
              <span v-else class="excel-upload-hint">仅支持 .xlsx 文件</span>
            </div>
          </a-form-item>
        </div>

        <div>
          <div class="excel-target-row">
            <div>
              <a-form-item label="Catalog" required>
                <a-input v-model:value="form.targetCatalog" :disabled="controlsDisabled" placeholder="lakehouse" />
              </a-form-item>
            </div>
            <div>
              <a-form-item label="Database" required>
                <a-input v-model:value="form.targetDatabase" :disabled="controlsDisabled" placeholder="ods" />
              </a-form-item>
            </div>
          </div>

          <a-form-item label="表" required>
            <a-input v-model:value="form.targetTable" :disabled="controlsDisabled" placeholder="ods_excel_table" />
          </a-form-item>

          <a-form-item label="模式" required>
            <a-select v-model:value="form.mode" :disabled="controlsDisabled" :options="modeOptions" />
          </a-form-item>
        </div>
      </div>

      <a-alert
        v-if="localError"
        class="excel-import-alert"
        type="error"
        show-icon
        :message="localError"
      />
      <a-alert
        v-else-if="message"
        class="excel-import-alert"
        :type="message.type"
        show-icon
        :message="message.text"
      />

      <a-table
        v-if="resultRows.length"
        class="excel-import-result-table"
        size="small"
        :columns="resultColumns"
        :data-source="resultRows"
        :pagination="false"
        row-key="key"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'status'">
            <a-tag :color="record.status === 'released' ? 'green' : 'red'">
              {{ record.status === 'released' ? '已发布' : '失败' }}
            </a-tag>
          </template>
          <template v-else-if="column.key === 'job'">
            <span class="excel-import-cell-wrap">{{ record.jobName || '-' }}</span>
          </template>
          <template v-else-if="column.key === 'error'">
            <span class="excel-import-error">{{ record.error || '-' }}</span>
          </template>
        </template>
      </a-table>

      <div class="excel-import-actions">
        <a-button :disabled="submitting" @click="$emit('close')">{{ importCompleted ? '关闭' : '取消' }}</a-button>
        <a-button type="primary" :loading="submitting" @click="handlePrimaryAction">
          {{ primaryButtonLabel }}
        </a-button>
      </div>
    </a-form>
  </a-modal>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { CloudUploadOutlined, FileExcelOutlined } from '@ant-design/icons-vue'
import type {
  ExcelLakehouseImportForm,
  ExcelLakehouseImportRequest,
  ExcelLakehouseImportResult
} from '../types/excelImport'
import { defaultExcelLakehouseImportForm } from '../utils/excelLakehouseImport'

const props = defineProps<{
  open: boolean
  submitting: boolean
  message?: {
    type: 'success' | 'error' | 'info' | 'warning'
    text: string
  } | null
  result?: ExcelLakehouseImportResult | null
}>()

const emit = defineEmits<{
  (event: 'close'): void
  (event: 'submit', payload: ExcelLakehouseImportRequest): void
}>()

const form = reactive<ExcelLakehouseImportForm>(defaultExcelLakehouseImportForm())
const fileInputRef = ref<HTMLInputElement | null>(null)
const localError = ref('')

const modeOptions = [
  { label: '覆盖', value: 'overwrite' },
  { label: '追加', value: 'append' }
]

const resultColumns = [
  { title: 'Sheet', dataIndex: 'sheetName', key: 'sheetName', width: 140 },
  { title: '目标表', dataIndex: 'targetTable', key: 'targetTable', width: 180 },
  { title: '任务', dataIndex: 'jobName', key: 'job' },
  { title: '状态', dataIndex: 'status', key: 'status', width: 90 },
  { title: '错误', dataIndex: 'error', key: 'error', width: 160 }
]

const resultRows = computed(() => {
  return (props.result?.jobs ?? []).map((item) => ({
    key: item.table.id,
    sheetName: item.table.tableName,
    targetTable: item.targetTable,
    jobName: item.job?.name,
    status: item.status,
    error: item.error
  }))
})

const importCompleted = computed(() => {
  const jobs = props.result?.jobs ?? []
  return jobs.length > 0 && jobs.every((item) => item.status === 'released')
})

const controlsDisabled = computed(() => props.submitting || importCompleted.value)
const primaryButtonLabel = computed(() => (importCompleted.value ? '完成' : '上传并入湖'))

watch(
  () => props.open,
  (open) => {
    if (open) {
      resetForm()
    }
  }
)

function resetForm() {
  Object.assign(form, defaultExcelLakehouseImportForm())
  if (fileInputRef.value) {
    fileInputRef.value.value = ''
  }
  localError.value = ''
}

function openFileDialog() {
  if (controlsDisabled.value) return
  fileInputRef.value?.click()
}

function handleFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0] ?? null
  form.file = file
  localError.value = ''
}

function removeFile() {
  if (controlsDisabled.value) return
  form.file = null
  if (fileInputRef.value) {
    fileInputRef.value.value = ''
  }
}

function handlePrimaryAction() {
  if (importCompleted.value) {
    emit('close')
    return
  }
  submitImport()
}

function submitImport() {
  if (props.submitting) return
  localError.value = ''
  if (!form.file) {
    localError.value = '请先选择 .xlsx 文件'
    return
  }
  if (!form.targetCatalog.trim()) {
    localError.value = '请填写 Catalog'
    return
  }
  if (!form.targetDatabase.trim()) {
    localError.value = '请填写 Database'
    return
  }
  if (!form.targetTable.trim()) {
    localError.value = '请填写表'
    return
  }
  emit('submit', {
    ...form,
    file: form.file
  })
}
</script>

<style scoped>
:global(.excel-lakehouse-import-modal) {
  top: 24px;
  padding-bottom: 24px;
}

:global(.excel-lakehouse-import-modal .ant-modal-content) {
  max-height: calc(100vh - 48px);
  display: flex;
  flex-direction: column;
}

:global(.excel-lakehouse-import-modal .ant-modal-body) {
  overflow-y: auto;
}

.excel-upload-panel {
  position: relative;
  display: flex;
  min-height: 148px;
  flex-direction: column;
  align-items: flex-start;
  justify-content: center;
  gap: 12px;
  border: 1px dashed #d9d9d9;
  border-radius: 8px;
  padding: 18px;
  background: #fafafa;
}

.excel-import-grid {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 16px;
}

.excel-target-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 12px;
}

.excel-native-file-input {
  position: fixed;
  top: -10000px;
  left: -10000px;
  width: 1px;
  height: 1px;
  opacity: 0;
  pointer-events: none;
}

.excel-selected-file {
  display: flex;
  max-width: 100%;
  align-items: center;
  gap: 8px;
  color: #1f2937;
}

.excel-selected-file :deep(.anticon) {
  color: #16a34a;
}

.excel-selected-file-name,
.excel-import-cell-wrap,
.excel-import-error {
  min-width: 0;
  white-space: normal;
  word-break: break-word;
}

.excel-upload-hint {
  color: #64748b;
  font-size: 12px;
}

.excel-import-alert {
  margin-top: 4px;
}

.excel-import-result-table {
  margin-top: 16px;
}

.excel-import-error {
  color: #cf1322;
}

.excel-import-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  padding-top: 18px;
}

@media (max-width: 720px) {
  .excel-import-grid,
  .excel-target-row {
    grid-template-columns: 1fr;
  }
}
</style>
