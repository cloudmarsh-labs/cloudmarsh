<template>
  <a-drawer
    class="ant-source-drawer ant-source-discovery"
    :open="open"
    title="连接测试与探表"
    :width="960"
    keyboard
    :mask-closable="false"
    @close="$emit('close')"
  >
    <div v-if="activeSource" class="ant-discovery-layout">
      <div class="ant-discovery-summary">
        <div>
          <span>名称</span>
          <strong>{{ activeSource.name }}</strong>
        </div>
        <div>
          <span>类型</span>
          <strong>{{ sourceTypeLabel(activeSource.type) }}</strong>
        </div>
        <div>
          <span>连接地址</span>
          <strong class="ant-code-text">{{ sourceAddress(activeSource) }}</strong>
        </div>
        <div>
          <span>数据库</span>
          <strong>{{ activeSource.databaseName }}</strong>
        </div>
      </div>

      <div class="ant-discovery-actions">
        <a-button v-if="activeSource.type !== 'excel'" @click="$emit('test', activeSource.id)">测试连接</a-button>
        <a-button type="primary" @click="$emit('discover', activeSource.id)">
          {{ activeSource.type === 'excel' ? '刷新表' : '探测表' }}
        </a-button>
      </div>

      <a-alert
        v-if="drawerMessage"
        show-icon
        :type="drawerMessage.type === 'success' ? 'success' : 'error'"
        :message="drawerMessage.text"
      />

      <a-table
        class="ant-admin-table"
        size="small"
        :columns="columns"
        :data-source="tables"
        :pagination="{ pageSize: 8, size: 'small' }"
        :row-key="rowKey"
        table-layout="fixed"
        :scroll="{ x: 900 }"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'tableName'">
            <strong class="ant-discovery-wrap">{{ record.tableName }}</strong>
          </template>
          <template v-else-if="column.key === 'primaryKey'">
            <span class="ant-discovery-wrap">{{ record.primaryKey || '-' }}</span>
          </template>
          <template v-else-if="column.key === 'indexes'">
            <span class="ant-discovery-long-text" :title="formatIndexes(record)">{{ formatIndexes(record) }}</span>
          </template>
          <template v-else-if="column.key === 'updateColumn'">
            <span class="ant-discovery-wrap">{{ record.updateColumn || '-' }}</span>
          </template>
          <template v-else-if="column.key === 'columns'">
            <span class="ant-discovery-long-text" :title="formatColumns(record)">{{ formatColumns(record) }}</span>
          </template>
        </template>
      </a-table>

      <p v-if="!tables.length" class="ant-admin-empty">当前还没有探测结果，先执行一次探测表。</p>
    </div>
  </a-drawer>
</template>

<script setup lang="ts">
import type { SourceIndex, SourceInstance, SourceTable, SourceType } from '../types/domain'

defineProps<{
  open: boolean
  activeSource: SourceInstance | null
  tables: SourceTable[]
  drawerMessage: { type: 'success' | 'error'; text: string } | null
}>()

defineEmits<{
  (event: 'close'): void
  (event: 'test', id: string): void
  (event: 'discover', id: string): void
}>()

const columns = [
  { title: '表名', key: 'tableName', width: 180 },
  { title: '主键', key: 'primaryKey', width: 120 },
  { title: '索引', key: 'indexes', width: 180 },
  { title: '更新时间字段', key: 'updateColumn', width: 120 },
  { title: '字段摘要', key: 'columns', width: 320 }
]

function rowKey(record: SourceTable) {
  return record.id
}

function sourceAddress(source: SourceInstance) {
  if (source.type === 'excel') {
    return 'Excel 文件'
  }
  if (source.type === 'mongodb') {
    return source.host
  }
  return `${source.host}:${source.port}`
}

function sourceTypeLabel(type: SourceType) {
  if (type === 'clickhouse') return 'ClickHouse'
  if (type === 'excel') return 'Excel'
  if (type === 'mongodb') return 'MongoDB'
  return 'MySQL'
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
  const columnsText = index.columns?.length ? index.columns.join(', ') : '-'
  return `${header}(${columnsText})`
}

function formatIndexes(table: SourceTable) {
  if (!table.indexes?.length) {
    return '-'
  }
  return table.indexes.map(formatIndex).join(' ; ')
}
</script>

<style scoped>
.ant-discovery-layout {
  display: grid;
  gap: 16px;
  min-width: 0;
}

.ant-discovery-summary {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  padding: 14px;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #f8fafc;
}

.ant-discovery-summary div {
  display: grid;
  gap: 4px;
  min-width: 0;
}

.ant-discovery-summary span {
  color: #64748b;
  font-size: 12px;
}

.ant-discovery-summary strong {
  min-width: 0;
  overflow: hidden;
  color: #0f172a;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ant-discovery-actions {
  display: flex;
  justify-content: flex-start;
  gap: 10px;
  flex-wrap: wrap;
}

.ant-ellipsis-text {
  display: inline-block;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  vertical-align: bottom;
  white-space: nowrap;
}

.ant-discovery-wrap,
.ant-discovery-long-text {
  max-width: 100%;
  overflow-wrap: anywhere;
  word-break: break-word;
}

.ant-discovery-long-text {
  display: block;
  line-height: 1.6;
  white-space: normal;
}

:global(.ant-source-discovery .ant-drawer-body) {
  overflow-x: auto;
}

:global(.ant-source-discovery .ant-table-cell) {
  vertical-align: top;
}

@media (max-width: 760px) {
  .ant-discovery-summary {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 520px) {
  .ant-discovery-summary {
    grid-template-columns: 1fr;
  }
}
</style>
