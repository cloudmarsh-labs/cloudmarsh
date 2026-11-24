<template>
  <a-card class="ant-admin-card" :bordered="false">
    <template #title>
      <div class="ant-admin-title">
        <span>数据源列表</span>
        <a-tag color="blue">{{ sources.length }} 个数据源</a-tag>
      </div>
    </template>

    <div class="ant-admin-toolbar">
      <span class="ant-admin-muted">连接、测试、探表和删除都在当前列表完成。</span>
      <a-button :loading="loading" @click="$emit('refresh')">
        <template #icon><ReloadOutlined /></template>
        刷新列表
      </a-button>
    </div>

    <a-table
      class="ant-admin-table"
      size="small"
      :columns="columns"
      :data-source="sources"
      :loading="loading"
      :pagination="false"
      :row-key="rowKey"
      :scroll="{ x: 736 }"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'name'">
          <div class="ant-source-name">
            <strong>{{ record.name }}</strong>
            <span>{{ record.id }}</span>
          </div>
        </template>

        <template v-else-if="column.key === 'type'">
          <a-tag :color="sourceTypeColor(record.type)">{{ sourceTypeLabel(record.type) }}</a-tag>
        </template>

        <template v-else-if="column.key === 'address'">
          <div class="ant-source-stack">
            <span class="ant-code-text">{{ sourceAddress(record) }}</span>
            <span>{{ databaseSummary(record) }}</span>
          </div>
        </template>

        <template v-else-if="column.key === 'status'">
          <div class="ant-source-stack">
            <a-tag :color="sourceStatusColor(record.status)">{{ record.status }}</a-tag>
            <span>{{ formatDate(record.lastTestedAt) }}</span>
          </div>
        </template>

        <template v-else-if="column.key === 'actions'">
          <a-space :size="2" class="ant-row-actions">
            <a-button
              v-if="record.type !== 'excel'"
              type="link"
              size="small"
              @click="$emit('edit', record)"
            >
              编辑
            </a-button>
            <a-button
              v-if="record.type !== 'excel'"
              type="link"
              size="small"
              @click="$emit('test', record.id)"
            >
              测试
            </a-button>
            <a-button type="link" size="small" @click="$emit('discover', record)">探表</a-button>
            <a-button type="link" danger size="small" @click="$emit('delete', record)">删除</a-button>
          </a-space>
        </template>
      </template>
    </a-table>
  </a-card>
</template>

<script setup lang="ts">
import { ReloadOutlined } from '@ant-design/icons-vue'

import type { SourceInstance, SourceType } from '../types/domain'

defineProps<{
  sources: SourceInstance[]
  loading: boolean
}>()

defineEmits<{
  (event: 'refresh'): void
  (event: 'edit', source: SourceInstance): void
  (event: 'test', id: string): void
  (event: 'discover', source: SourceInstance): void
  (event: 'delete', source: SourceInstance): void
}>()

const columns = [
  { title: '名称', key: 'name', width: 190 },
  { title: '类型', key: 'type', width: 86 },
  { title: '连接 / 库', key: 'address', width: 240 },
  { title: '状态 / 最近测试', key: 'status', width: 146 },
  { title: '操作', key: 'actions', width: 140 }
]

function rowKey(record: SourceInstance) {
  return record.id
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '未测试'
}

function sourceAddress(source: SourceInstance) {
  if (source.type === 'excel') {
    return 'Excel 文件'
  }
  if (source.type === 'mongodb') {
    return source.host
  }
  if (source.type === 'kafka') {
    return source.brokers || `${source.host}:${source.port}`
  }
  return `${source.host}:${source.port}`
}

function databaseSummary(source: SourceInstance) {
  const databases = source.databases?.length ? source.databases : source.databaseName ? [source.databaseName] : []
  if (databases.length === 0) {
    return '未设置默认库'
  }
  if (databases.length === 1) {
    return `默认库 ${databases[0]}`
  }
  return `默认库 ${source.databaseName || databases[0]} · 已探测 ${databases.length} 个库`
}

function sourceTypeLabel(type: SourceType) {
  if (type === 'clickhouse') return 'ClickHouse'
  if (type === 'excel') return 'Excel'
  if (type === 'mongodb') return 'MongoDB'
  if (type === 'kafka') return 'Kafka'
  if (type === 'postgresql') return 'PostgreSQL'
  return 'MySQL'
}

function sourceTypeColor(type: SourceType) {
  if (type === 'clickhouse') return 'gold'
  if (type === 'excel') return 'purple'
  if (type === 'mongodb') return 'green'
  if (type === 'kafka') return 'orange'
  return 'blue'
}

function sourceStatusColor(status: string) {
  if (status === 'ready' || status === 'success') return 'green'
  if (status === 'failed' || status === 'error') return 'red'
  return 'default'
}
</script>

<style scoped>
.ant-source-name {
  display: grid;
  gap: 2px;
}

.ant-source-name strong {
  color: #0f172a;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ant-source-name span,
.ant-source-stack span {
  color: #64748b;
  font-size: 12px;
}

.ant-source-stack {
  display: grid;
  gap: 3px;
}

.ant-source-stack :deep(.ant-tag) {
  width: fit-content;
  max-width: 100%;
  justify-self: start;
  margin-inline-end: 0;
}
</style>
