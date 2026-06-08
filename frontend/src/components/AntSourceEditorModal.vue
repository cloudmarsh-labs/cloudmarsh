<template>
  <a-modal
    class="ant-source-editor-modal"
    :open="open"
    :title="editingSourceId ? '编辑数据源' : '新增数据源'"
    :width="680"
    :footer="null"
    destroy-on-close
    keyboard
    :mask-closable="false"
    @cancel="$emit('close')"
  >
    <a-form class="ant-editor-form" :model="form" layout="vertical" @finish="$emit('submit')">
      <div class="ant-editor-grid">
        <a-form-item label="数据源名称" name="name" :rules="requiredRule('请输入数据源名称')">
          <a-input v-model:value="form.name" placeholder="sample-mysql" />
        </a-form-item>

        <a-form-item label="类型" name="type" :rules="requiredRule('请选择类型')">
          <a-select v-model:value="form.type" :options="sourceTypeOptions" placeholder="选择类型" />
        </a-form-item>

        <a-form-item
          v-if="form.type === 'clickhouse'"
          label="协议"
          name="protocol"
          :rules="requiredRule('请选择协议')"
        >
          <a-select v-model:value="form.protocol" :options="clickhouseProtocolOptions" placeholder="选择协议" />
        </a-form-item>

        <a-form-item label="主机" name="host" :rules="requiredRule('请输入主机地址')">
          <a-input v-model:value="form.host" placeholder="svc-9c202c3e.example.invalid" />
        </a-form-item>

        <a-form-item label="端口" name="port" :rules="requiredRule('请输入端口')">
          <a-input-number v-model:value="form.port" :min="1" :max="65535" />
        </a-form-item>

        <a-form-item label="数据库" name="databaseName" :rules="requiredRule('请输入数据库')">
          <a-input v-model:value="form.databaseName" placeholder="sample" />
        </a-form-item>

        <a-form-item label="用户名" name="username" :rules="requiredRule('请输入用户名')">
          <a-input v-model:value="form.username" placeholder="readonly" />
        </a-form-item>

        <a-form-item class="ant-editor-full" label="密码" name="password" :rules="passwordRules">
          <a-input-password
            v-model:value="form.password"
            autocomplete="new-password"
            :placeholder="editingSourceId ? '留空则保持当前密码不变' : '请输入数据库密码'"
          />
        </a-form-item>
      </div>

      <div class="ant-modal-actions">
        <a-button html-type="button" @click="$emit('close')">取消</a-button>
        <a-button type="primary" html-type="submit">{{ editingSourceId ? '保存修改' : '保存数据源' }}</a-button>
      </div>
    </a-form>
  </a-modal>
</template>

<script setup lang="ts">
import { computed, watch } from 'vue'

import type { UpdateSourcePayload } from '../api/client'
import type { ClickHouseProtocol } from '../types/domain'

const props = defineProps<{
  open: boolean
  editingSourceId: string | null
  form: UpdateSourcePayload
}>()

defineEmits<{
  (event: 'close'): void
  (event: 'submit'): void
}>()

const sourceTypeOptions = [
  { label: 'MySQL', value: 'mysql' },
  { label: 'ClickHouse', value: 'clickhouse' }
]

const clickhouseProtocolOptions = [
  { label: 'HTTP', value: 'http' },
  { label: 'Native', value: 'native' }
]

const passwordRules = computed(() => (
  props.editingSourceId ? [] : requiredRule('请输入数据库密码')
))

watch(
  () => props.form.type,
  (type) => {
    if (type === 'clickhouse') {
      props.form.protocol = (props.form.protocol as ClickHouseProtocol | undefined) ?? 'http'
      if (props.form.port === 3306) {
        props.form.port = 8123
      }
      return
    }

    props.form.protocol = undefined
    if (props.form.port === 8123 || props.form.port === 9000 || props.form.port === 8443 || props.form.port === 9440) {
      props.form.port = 3306
    }
  }
)

function requiredRule(message: string) {
  return [{ required: true, message }]
}
</script>

<style scoped>
.ant-editor-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  column-gap: 16px;
}

.ant-editor-full {
  grid-column: 1 / -1;
}

.ant-editor-form :deep(.ant-input-number) {
  width: 100%;
}

.ant-modal-actions {
  display: flex;
  justify-content: flex-end;
  gap: 10px;
  padding-top: 8px;
}

@media (max-width: 640px) {
  .ant-editor-grid {
    grid-template-columns: 1fr;
  }
}
</style>
