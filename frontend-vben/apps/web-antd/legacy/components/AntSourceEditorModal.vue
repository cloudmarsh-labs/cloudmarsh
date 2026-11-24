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
          v-if="form.type === 'kafka'"
          class="ant-editor-full"
          label="Kafka Brokers"
          name="brokers"
          :rules="requiredRule('请输入 Kafka Brokers')"
        >
          <a-input v-model:value="form.brokers" placeholder="broker-1:9092,broker-2:9092" />
        </a-form-item>

        <a-form-item v-if="form.type === 'kafka'" label="Topic" name="topic" :rules="requiredRule('请输入 Kafka Topic')">
          <a-input v-model:value="form.topic" placeholder="orders.events" />
        </a-form-item>

        <a-form-item v-if="form.type === 'kafka'" label="Consumer Group" name="consumerGroup" :rules="requiredRule('请输入 Consumer Group')">
          <a-input v-model:value="form.consumerGroup" placeholder="lakehouse-sync" />
        </a-form-item>

        <a-form-item v-if="form.type === 'kafka'" label="安全协议" name="securityProtocol" :rules="requiredRule('请选择安全协议')">
          <a-select v-model:value="form.securityProtocol" :options="kafkaSecurityProtocolOptions" />
        </a-form-item>

        <a-form-item
          v-if="form.type === 'mongodb'"
          class="ant-editor-full"
          label="MongoDB URI"
          name="connectionUri"
          :rules="mongodbUriRules"
        >
          <a-textarea
            v-model:value="form.connectionUri"
            :auto-size="{ minRows: 3, maxRows: 5 }"
            :placeholder="editingSourceId ? '留空则保持当前连接信息不变' : 'mongodb://user:password@host1:3717,host2:3717/admin?replicaSet=rs0'"
          />
        </a-form-item>

        <a-form-item
          v-if="form.type === 'clickhouse'"
          label="协议"
          name="protocol"
          :rules="requiredRule('请选择协议')"
        >
          <a-select v-model:value="form.protocol" :options="clickhouseProtocolOptions" placeholder="选择协议" />
        </a-form-item>

        <a-form-item v-if="form.type !== 'mongodb' && form.type !== 'kafka'" label="主机" name="host" :rules="requiredRule('请输入主机地址')">
          <a-input v-model:value="form.host" placeholder="mysql.example.com" />
        </a-form-item>

        <a-form-item v-if="form.type !== 'mongodb' && form.type !== 'kafka'" label="端口" name="port" :rules="requiredRule('请输入端口')">
          <a-input-number v-model:value="form.port" :min="1" :max="65535" />
        </a-form-item>

        <a-form-item v-if="form.type !== 'kafka'" :label="form.type === 'mongodb' ? '默认探测库' : '默认数据库'" name="databaseName" :rules="requiredRule('请输入默认数据库')">
          <a-input v-model:value="form.databaseName" :placeholder="form.type === 'mongodb' ? '业务库名，例如 sample' : 'sample'" />
        </a-form-item>

        <a-form-item v-if="form.type !== 'mongodb' && form.type !== 'kafka'" label="用户名" name="username" :rules="requiredRule('请输入用户名')">
          <a-input v-model:value="form.username" placeholder="readonly" />
        </a-form-item>

        <a-form-item v-if="form.type !== 'mongodb' && form.type !== 'kafka'" class="ant-editor-full" label="密码" name="password" :rules="passwordRules">
          <a-input-password
            v-model:value="form.password"
            autocomplete="new-password"
            :placeholder="editingSourceId ? '留空则保持当前密码不变' : '请输入数据库密码'"
          />
        </a-form-item>

        <a-form-item v-if="form.type === 'kafka'" label="SASL 用户名">
          <a-input v-model:value="form.username" placeholder="仅 SASL 协议需要" />
        </a-form-item>

        <a-form-item v-if="form.type === 'kafka'" label="SASL 密码">
          <a-input-password v-model:value="form.password" placeholder="仅 SASL 协议需要" />
        </a-form-item>

        <a-form-item
          v-if="form.type === 'clickhouse' || form.type === 'kafka'"
          class="ant-editor-full"
          label="连接参数"
          name="connectionOptions"
        >
          <a-textarea
            v-model:value="form.connectionOptions"
            :auto-size="{ minRows: 3, maxRows: 5 }"
             :placeholder="form.type === 'kafka' ? 'sasl.mechanism=SCRAM-SHA-512&#10;auto.offset.reset=earliest' : 'connection_timeout=60000&#10;socket_timeout=1800000&#10;socket_keepalive=true'"
          />
        </a-form-item>

        <a-alert
          v-if="form.type === 'mongodb'"
          class="ant-editor-full ant-mongodb-tip"
          type="info"
          show-icon
          message="URI 会在后端拆分保存，密码不会回显；MongoDB 当前用于 CDC 实时入湖。"
        />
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
  { label: 'PostgreSQL', value: 'postgresql' },
  { label: 'ClickHouse', value: 'clickhouse' },
  { label: 'Kafka', value: 'kafka' },
  { label: 'MongoDB', value: 'mongodb' }
]

const clickhouseProtocolOptions = [
  { label: 'HTTP（8123）', value: 'http' },
  { label: 'HTTPS（8443）', value: 'https' },
  { label: 'Native', value: 'native' }
]

const kafkaSecurityProtocolOptions = [
  { label: 'PLAINTEXT', value: 'PLAINTEXT' },
  { label: 'SSL', value: 'SSL' },
  { label: 'SASL_PLAINTEXT', value: 'SASL_PLAINTEXT' },
  { label: 'SASL_SSL', value: 'SASL_SSL' }
]

const passwordRules = computed(() => (
  props.form.type === 'mongodb' || props.form.type === 'kafka' || props.editingSourceId ? [] : requiredRule('请输入数据库密码')
))

const mongodbUriRules = computed(() => (
  props.editingSourceId ? [] : requiredRule('请输入 MongoDB URI')
))

watch(
  () => props.form.type,
  (type) => {
    if (type === 'mongodb') {
      props.form.protocol = 'mongodb'
      props.form.host = ''
      props.form.port = 0
      props.form.username = ''
      props.form.password = ''
      return
    }

    if (type === 'kafka') {
      props.form.protocol = undefined
      props.form.host = ''
      props.form.port = 9092
      props.form.databaseName = 'kafka'
      props.form.securityProtocol = props.form.securityProtocol ?? 'PLAINTEXT'
      return
    }

    if (type === 'clickhouse') {
      props.form.protocol = (props.form.protocol as ClickHouseProtocol | undefined) ?? 'http'
      if ([0, 3306, 5432, 8123, 8443, 9000, 9440].includes(props.form.port)) {
        props.form.port = props.form.protocol === 'https' ? 8443 : props.form.protocol === 'native' ? 9000 : 8123
      }
      return
    }

    props.form.protocol = undefined
    if (props.form.port === 0 || props.form.port === 8123 || props.form.port === 9000 || props.form.port === 8443 || props.form.port === 9440) {
      props.form.port = 3306
    }
  }
)

watch(
  () => props.form.protocol,
  (protocol, previousProtocol) => {
    if (props.form.type !== 'clickhouse' || protocol === previousProtocol) return
    if ([0, 3306, 5432, 8123, 8443, 9000, 9440].includes(props.form.port)) {
      props.form.port = protocol === 'https' ? 8443 : protocol === 'native' ? 9000 : 8123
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

.ant-mongodb-tip {
  margin-bottom: 8px;
}

@media (max-width: 640px) {
  .ant-editor-grid {
    grid-template-columns: 1fr;
  }
}
</style>
