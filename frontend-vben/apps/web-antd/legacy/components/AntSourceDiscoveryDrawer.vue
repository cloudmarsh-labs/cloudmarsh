<template>
  <a-drawer
    class="ant-source-drawer ant-source-discovery"
    :open="open"
    title="连接测试与探表"
    width="min(1280px, calc(100vw - 16px))"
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
          <strong :title="discoveredDatabases.join(' / ')">{{ databaseSummary }}</strong>
        </div>
      </div>

      <div class="ant-discovery-actions">
        <div class="ant-discovery-filters">
          <a-input-search
            v-model:value="searchValue"
            class="ant-discovery-search"
            allow-clear
            placeholder="搜索表名或 库名.表名"
            @search="submitSearch"
            @change="handleSearchInputChange"
          />
          <a-select
            class="ant-discovery-database-picker"
            :value="databaseFilter || '__all__'"
            :options="databaseOptions"
            placeholder="按库筛选"
            @change="handleDatabaseChange"
          />
        </div>
        <a-space class="ant-discovery-commands">
          <a-button v-if="activeSource.type !== 'excel'" @click="$emit('test', activeSource.id)">测试连接</a-button>
          <a-button type="primary" @click="emitDiscover">
            {{ discoverButtonLabel }}
          </a-button>
        </a-space>
      </div>

      <a-alert
        v-if="drawerMessage"
        show-icon
        :type="drawerMessage.type === 'success' ? 'success' : 'error'"
        :message="drawerMessage.text"
      />

      <div class="ant-discovery-table-wrap">
        <a-table
          class="ant-admin-table"
          size="small"
          :columns="columns"
          :data-source="tables"
          :loading="loading"
          :locale="{ emptyText }"
          :pagination="false"
          :row-key="rowKey"
          table-layout="fixed"
          :scroll="{ x: 1200 }"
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
      </div>

      <div class="ant-discovery-pagination">
        <span class="ant-admin-muted">第 {{ page }} / {{ pageCount }} 页 · 共 {{ total }} 张表 · 每页 {{ pageSize }} 条</span>
        <a-pagination
          :current="page"
          :page-size="pageSize"
          :page-size-options="['20', '50', '100']"
          :total="total"
          size="small"
          show-less-items
          show-size-changer
          @change="handlePageChange"
        />
      </div>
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
  loading: boolean
  page: number
  pageSize: number
  total: number
  databaseNames: string[]
  query: string
  databaseFilter: string
  drawerMessage: { type: 'success' | 'error'; text: string } | null
}>()

const emit = defineEmits<{
  (event: 'close'): void
  (event: 'test', id: string): void
  (event: 'discover', id: string, databaseNames?: string[]): void
  (event: 'search', query: string): void
  (event: 'database-change', database: string): void
  (event: 'page-change', page: number, pageSize: number): void
}>()

const searchValue = ref('')
const submittedQuery = ref('')

const discoveredDatabases = computed(() => {
  const names = new Set<string>()
  props.databaseNames.forEach((database) => names.add(database))
  props.activeSource?.databases?.forEach((database) => names.add(database))
  return Array.from(names).sort((left, right) => left.localeCompare(right))
})

const databaseOptions = computed(() => [
  { label: '全部库', value: '__all__' },
  ...discoveredDatabases.value.map((database) => ({
    label: database,
    value: database
  }))
])

const databaseSummary = computed(() => {
  if (!discoveredDatabases.value.length) {
    return '-'
  }
  if (discoveredDatabases.value.length <= 3) {
    return discoveredDatabases.value.join(' / ')
  }
  return `${discoveredDatabases.value.slice(0, 3).join(' / ')} 等 ${discoveredDatabases.value.length} 个库`
})

const pageCount = computed(() => Math.max(1, Math.ceil(props.total / props.pageSize)))

const emptyText = computed(() => (
  props.query || props.databaseFilter
    ? '没有匹配的表'
    : '当前还没有探测结果'
))

const discoverButtonLabel = computed(() => {
  if (props.activeSource?.type === 'excel') {
    return '刷新表'
  }
  return props.databaseFilter ? '探测当前库' : '探测默认库'
})

watch(
  () => props.query,
  (value) => {
    searchValue.value = value
    submittedQuery.value = value
  },
  { immediate: true }
)

const columns = [
  { title: '库名', key: 'databaseName', width: 130 },
  { title: '表名', key: 'tableName', width: 200 },
  { title: '主键', key: 'primaryKey', width: 130 },
  { title: '索引', key: 'indexes', width: 220 },
  { title: '更新时间字段', key: 'updateColumn', width: 150 },
  { title: '字段摘要', key: 'columns', width: 370 }
]

function rowKey(record: SourceTable) {
  return record.id
}

function emitDiscover() {
  const source = props.activeSource
  if (!source) {
    return
  }
  const databaseName = props.databaseFilter || source.databaseName
  emit('discover', source.id, databaseName ? [databaseName] : undefined)
}

function submitSearch(value: string) {
  const normalized = value.trim()
  if (normalized === submittedQuery.value) {
    return
  }
  submittedQuery.value = normalized
  emit('search', normalized)
}

function handleSearchInputChange(event: Event) {
  const value = (event.target as HTMLInputElement | null)?.value ?? searchValue.value
  if (!value) {
    submitSearch('')
  }
}

function handleDatabaseChange(value: string) {
  emit('database-change', value === '__all__' ? '' : value)
}

function handlePageChange(page: number, pageSize: number) {
  emit('page-change', page, pageSize)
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

function sourceTypeLabel(type: SourceType) {
  if (type === 'clickhouse') return 'ClickHouse'
  if (type === 'excel') return 'Excel'
  if (type === 'mongodb') return 'MongoDB'
  if (type === 'kafka') return 'Kafka'
  if (type === 'postgresql') return 'PostgreSQL'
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
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.ant-discovery-filters {
  display: flex;
  flex: 1 1 520px;
  gap: 10px;
  min-width: 0;
}

.ant-discovery-search {
  flex: 1 1 320px;
  max-width: 420px;
  min-width: 240px;
}

.ant-discovery-database-picker {
  flex: 0 1 240px;
  min-width: 200px;
}

.ant-discovery-commands {
  margin-left: auto;
}

.ant-discovery-table-wrap {
  min-width: 0;
  overflow: hidden;
}

.ant-discovery-pagination {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-width: 0;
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
  overflow-x: hidden;
}

:global(.ant-source-discovery .ant-table-cell) {
  vertical-align: top;
}

@media (max-width: 760px) {
  .ant-discovery-summary {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .ant-discovery-filters {
    flex-basis: 100%;
  }
}

@media (max-width: 520px) {
  .ant-discovery-summary {
    grid-template-columns: 1fr;
  }

  .ant-discovery-filters {
    display: grid;
  }

  .ant-discovery-search,
  .ant-discovery-database-picker {
    width: 100%;
    max-width: none;
    min-width: 0;
  }

  .ant-discovery-pagination {
    align-items: flex-start;
  }
}
</style>
