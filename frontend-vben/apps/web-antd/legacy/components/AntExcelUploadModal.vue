<template>
  <a-modal
    class="ant-excel-upload-modal"
    :open="open"
    title="上传 Excel 数据源"
    :width="520"
    :footer="null"
    destroy-on-close
    keyboard
    :mask-closable="false"
    @cancel="$emit('close')"
  >
    <a-form class="ant-upload-form" layout="vertical">
      <a-form-item label="Excel 文件" required>
        <input ref="fileInputRef" class="ant-file-input" type="file" accept=".xlsx" @change="handleFileChange" />
      </a-form-item>

      <a-alert
        v-if="validationError"
        class="ant-upload-tip"
        type="error"
        show-icon
        message="请先选择 .xlsx 文件"
      />

      <a-alert
        v-else-if="message"
        class="ant-upload-tip"
        :type="message.type"
        show-icon
        :message="message.text"
      />

      <a-alert
        class="ant-upload-tip"
        type="info"
        show-icon
        message="上传后会自动解析每个 sheet，并生成 Excel 数据源与对应 sheet 表。"
      />

      <div class="ant-modal-actions">
        <a-button html-type="button" @click="$emit('close')">取消</a-button>
        <a-button type="primary" html-type="button" :loading="uploading" @click="submitUpload">
          上传并生成表
        </a-button>
      </div>
    </a-form>
  </a-modal>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'

const props = defineProps<{
  open: boolean
  uploading: boolean
  message?: {
    type: 'success' | 'error' | 'info' | 'warning'
    text: string
  } | null
}>()

const emit = defineEmits<{
  (event: 'close'): void
  (event: 'submit'): void
  (event: 'submitFailed'): void
  (event: 'fileChange', file: File | null): void
}>()

const fileInputRef = ref<HTMLInputElement | null>(null)
const selectedFile = ref<File | null>(null)
const validationError = ref(false)

watch(
  () => fileInputRef.value,
  () => {
    selectedFile.value = fileInputRef.value?.files?.[0] ?? null
  }
)

watch(
  () => props.open,
  (open) => {
    if (!open) {
      selectedFile.value = null
      validationError.value = false
      return
    }
    validationError.value = false
  }
)

function handleFileChange(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0] ?? null
  selectedFile.value = file
  validationError.value = false
  emit('fileChange', file)
}

function submitUpload() {
  const file = selectedFile.value ?? fileInputRef.value?.files?.[0] ?? null
  if (!file) {
    validationError.value = true
    emit('fileChange', null)
    emit('submitFailed')
    return
  }
  validationError.value = false
  emit('fileChange', file)
  emit('submit')
}
</script>

<style scoped>
.ant-file-input {
  width: 100%;
  padding: 9px 11px;
  border: 1px solid #d9d9d9;
  border-radius: 6px;
  background: #fff;
}

.ant-upload-tip {
  margin-top: 4px;
}

.ant-modal-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  padding-top: 18px;
}
</style>
