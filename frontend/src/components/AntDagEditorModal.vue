<template>
  <a-modal
    class="ant-dag-editor-modal"
    :open="open"
    :title="editingDagId ? '配置 DAG' : '新建 DAG'"
    :width="620"
    :footer="null"
    destroy-on-close
    keyboard
    :mask-closable="false"
    @cancel="$emit('close')"
  >
    <a-form class="ant-editor-form" :model="form" layout="vertical" @finish="$emit('submit')">
      <a-form-item label="DAG 名称" name="name" :rules="requiredRule('请输入 DAG 名称')">
        <a-input v-model:value="form.name" placeholder="sample-hourly-pipeline" />
      </a-form-item>

      <a-form-item label="状态" name="status" :rules="requiredRule('请选择状态')">
        <a-select v-model:value="form.status" :options="dagStatusOptions" placeholder="选择状态" />
      </a-form-item>

      <a-form-item label="描述" name="description">
        <a-textarea v-model:value="form.description" :auto-size="{ minRows: 3, maxRows: 5 }" placeholder="描述这条编排链路的业务含义" />
      </a-form-item>

      <section class="ant-schedule-panel">
        <div class="ant-schedule-head">
          <div>
            <strong>总调度配置</strong>
            <span>DAG 调度会统一触发起点任务。</span>
          </div>
          <a-switch v-model:checked="form.schedule.enabled" />
        </div>

        <a-form-item
          v-if="form.schedule.enabled"
          label="Cron 表达式"
          :name="['schedule', 'cron']"
          :rules="requiredRule('请输入 Cron 表达式')"
        >
          <a-input v-model:value="form.schedule.cron" placeholder="0 * * * *" />
        </a-form-item>
      </section>

      <div class="ant-modal-actions">
        <a-button html-type="button" @click="$emit('close')">取消</a-button>
        <a-button type="primary" html-type="submit">{{ editingDagId ? '保存配置' : '创建 DAG' }}</a-button>
      </div>
    </a-form>
  </a-modal>
</template>

<script setup lang="ts">
import type { UpdateDAGPayload } from '../api/client'

defineProps<{
  open: boolean
  editingDagId: string | null
  form: UpdateDAGPayload
}>()

defineEmits<{
  (event: 'close'): void
  (event: 'submit'): void
}>()

const dagStatusOptions = [
  { label: '草稿', value: 'draft' },
  { label: '启用', value: 'active' },
  { label: '暂停', value: 'paused' }
]

function requiredRule(message: string) {
  return [{ required: true, message }]
}
</script>

<style scoped>
.ant-schedule-panel {
  display: grid;
  gap: 14px;
  padding: 14px;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #f8fafc;
}

.ant-schedule-head {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: center;
}

.ant-schedule-head div {
  display: grid;
  gap: 3px;
}

.ant-schedule-head span {
  color: #64748b;
  font-size: 12px;
}

.ant-modal-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  padding-top: 18px;
}
</style>
