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
          <span>默认库</span>
          <strong>{{ activeSource.databaseName || '-' }}</strong>
        </div>
        <div>
          <span>已探测库</span>
          <strong>{{ databaseSummary }}</strong>
        </div>
      </div>

      <div class="ant-discovery-actions">
        <a-select
          v-model:value="selectedDatabase"
          class="ant-discovery-database-picker"
          :options="databaseOptions"
          placeholder="按库筛选"
        />
        <a-button v-if="activeSource.type !== 'excel'" @click="$emit('test', activeSource.id)">测试连接</a-button>
        <a-button type="primary" @click="emitDiscover">
          {{ discoverButtonLabel }}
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
        :data-source="filteredTables"
        :pagination="{ pageSize: 8, size: 'small' }"
        :row-key="rowKey"
        table-layout="fixed"
        :scroll="{ x: 900 }"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'databaseName'">
            <a-tag color="blue">{{ record.databaseName }}</a-tag>
          </template>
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
import { computed, ref, watch } from 'vue'
import type { SourceIndex, SourceInstance, SourceTable, SourceType } from '../types/domain'

const props = defineProps<{
  open: boolean
  activeSource: SourceInstance | null
  tables: SourceTable[]
  drawerMessage: { type: 'success' | 'error'; text: string } | null
}>()

const emit = defineEmits<{
  (event: 'close'): void
  (event: 'test', id: string): void
  (event: 'discover', id: string, databaseNames?: string[]): void
}>()

const selectedDatabase = ref('__all__')

const discoveredDatabases = computed(() => {
  const names = new Set<string>()
  props.tables.forEach((table) => {
    if (table.databaseName) {
      names.add(table.databaseName)
    }
  })
  props.activeSource?.databases?.forEach((database) => names.add(database))
  return Array.from(names).sort((left, right) => left.localeCompare(right))
})

const databaseOptions = computed(() => [
  { label: `全部库（${props.tables.length} 张表）`, value: '__all__' },
  ...discoveredDatabases.value.map((database) => ({
    label: `${database}（${props.tables.filter((table) => table.databaseName === database).length} 张表）`,
    value: database
  }))
])

const filteredTables = computed(() => (
  selectedDatabase.value === '__all__'
    ? props.tables
    : props.tables.filter((table) => table.databaseName === selectedDatabase.value)
))

const databaseSummary = computed(() => (
  discoveredDatabases.value.length ? discoveredDatabases.value.join(' / ') : '-'
))

const discoverButtonLabel = computed(() => {
  if (props.activeSource?.type === 'excel') {
    return '刷新表'
  }
  return selectedDatabase.value === '__all__' ? '探测默认库' : '探测当前库'
})

watch(
  () => props.activeSource?.id,
  () => {
    selectedDatabase.value = '__all__'
  },
  { immediate: true }
)

const columns = [
  { title: '库名', key: 'databaseName', width: 130 },
  { title: '表名', key: 'tableName', width: 180 },
  { title: '主键', key: 'primaryKey', width: 120 },
  { title: '索引', key: 'indexes', width: 180 },
  { title: '更新时间字段', key: 'updateColumn', width: 120 },
  { title: '字段摘要', key: 'columns', width: 320 }
]

function rowKey(record: SourceTable) {
  return record.id
}

function emitDiscover() {
  const source = props.activeSource
  if (!source) {
    return
  }
  const databaseName = selectedDatabase.value === '__all__' ? source.databaseName : selectedDatabase.value
  emit('discover', source.id, databaseName ? [databaseName] : undefined)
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

.ant-discovery-database-picker {
  min-width: 220px;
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
