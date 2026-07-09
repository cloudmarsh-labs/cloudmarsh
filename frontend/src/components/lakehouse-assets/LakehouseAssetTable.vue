<template>
  <a-card class="ant-admin-card" :bordered="false">
    <template #title>
      <div class="ant-admin-title">
        <span>资产列表</span>
        <a-tag color="blue">{{ total }} 张表</a-tag>
      </div>
    </template>

    <div class="ant-admin-toolbar">
      <div class="asset-toolbar-filters">
        <a-input-search
          :value="keyword"
          allow-clear
          class="ant-admin-search"
          placeholder="搜索表名 / 库名 / 来源任务"
          @search="handleKeywordChange"
          @update:value="handleKeywordChange"
        />
        <a-select
          :value="qualityFilter || undefined"
          allow-clear
          class="asset-filter-select"
          :options="qualityFilterOptions"
          placeholder="质量"
          @change="handleQualityFilterChange"
        />
        <a-select
          :value="sourceModeFilter || undefined"
          allow-clear
          class="asset-filter-select"
          :options="sourceModeOptions"
          placeholder="来源模式"
          @change="handleSourceModeFilterChange"
        />
        <a-select
          :value="partitionFilter || undefined"
          allow-clear
          class="asset-filter-select"
          :options="partitionFilterOptions"
          placeholder="分区状态"
          @change="handlePartitionFilterChange"
        />
      </div>
      <a-button :loading="loading" @click="$emit('refresh')">
        <template #icon><ReloadOutlined /></template>
        刷新列表
      </a-button>
    </div>

    <p v-if="filterActive" class="ant-admin-empty">当前页匹配 {{ assets.length }} 张表</p>

    <a-table
      class="ant-admin-table"
      size="small"
      :columns="columns"
      :data-source="assets"
      :loading="loading"
      :locale="tableLocale"
      :pagination="false"
      :row-key="(record: LakehouseAssetSummary) => record.id"
      :scroll="{ x: 1320 }"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'table'">
          <div class="asset-table-name">
            <strong>{{ record.path }}</strong>
            <span>{{ record.catalog }}</span>
          </div>
        </template>

        <template v-else-if="column.key === 'source'">
          <div class="asset-table-source">
            <strong>{{ record.sourceName }}</strong>
            <span>{{ record.sourceModeLabel }}</span>
          </div>
        </template>

        <template v-else-if="column.key === 'latestWrite'">
          <div class="asset-table-stack">
            <strong>{{ record.latestWriteDisplay }}</strong>
            <span>{{ formatDate(record.latestWriteAt) }}</span>
          </div>
        </template>

        <template v-else-if="column.key === 'rows' || column.key === 'size' || column.key === 'partition'">
          <span class="asset-value">
            {{
              column.key === 'rows'
                ? record.rowCountDisplay
                : column.key === 'size'
                  ? record.sizeDisplay
                  : record.partitionDisplay
            }}
          </span>
        </template>

        <template v-else-if="column.key === 'quality'">
          <a-tag class="asset-quality-tag" :color="qualityColor(record.quality)">{{ record.qualityLabel }}</a-tag>
        </template>

        <template v-else-if="column.key === 'acceleration'">
          <div class="asset-table-stack">
            <a-tag :color="record.acceleration?.enabled ? qualityColor('healthy') : 'default'">
              {{ record.acceleration?.enabled ? '已开启' : '未开启' }}
            </a-tag>
            <span v-if="record.acceleration?.enabled">{{ record.acceleration?.onlineVersion || record.acceleration?.modeLabel }}</span>
          </div>
        </template>

        <template v-else-if="column.key === 'action'">
          <a-space :size="2" class="ant-row-actions">
            <a-button type="link" size="small" @click="$emit('configureAcceleration', record)">配置加速</a-button>
            <a-button type="link" size="small" @click="$emit('view', record)">查看</a-button>
          </a-space>
        </template>
      </template>
    </a-table>

    <div class="asset-pagination">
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
        @show-size-change="handlePageChange"
      />
    </div>
  </a-card>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { ReloadOutlined } from '@ant-design/icons-vue'
import type { TableColumnsType } from 'ant-design-vue'
import type { LakehouseAssetSummary } from './lakehouseAssetPresentation'
import { qualityColor } from './lakehouseAssetPresentation'

const props = defineProps<{
  assets: LakehouseAssetSummary[]
  keyword: string
  qualityFilter: string
  sourceModeFilter: string
  partitionFilter: string
  sortBy: 'latest_write_desc' | 'latest_write_asc' | 'table_asc' | 'table_desc'
  loading: boolean
  errorText?: string
  page: number
  pageSize: number
  total: number
  pageCount: number
}>()

const emit = defineEmits<{
  (event: 'update:keyword', value: string): void
  (event: 'update:qualityFilter', value: string): void
  (event: 'update:sourceModeFilter', value: string): void
  (event: 'update:partitionFilter', value: string): void
  (event: 'refresh'): void
  (event: 'page', page: number, pageSize: number): void
  (event: 'view', asset: LakehouseAssetSummary): void
  (event: 'configureAcceleration', asset: LakehouseAssetSummary): void
}>()

const columns: TableColumnsType<LakehouseAssetSummary> = [
  { title: '表', key: 'table', width: 300 },
  { title: '来源', key: 'source', width: 280 },
  { title: '最新写入', key: 'latestWrite', width: 160 },
  { title: '行数', key: 'rows', width: 140 },
  { title: '大小', key: 'size', width: 140 },
  { title: '分区', key: 'partition', width: 140 },
  { title: '质量', key: 'quality', width: 128 },
  { title: '加速', key: 'acceleration', width: 112 },
  { title: '操作', key: 'action', width: 154, fixed: 'right' }
]

const tableLocale = computed(() => ({
  emptyText: props.loading
    ? '正在加载湖仓资产...'
    : props.errorText?.trim()
      ? props.errorText.trim()
      : filterActive.value
        ? '当前筛选没有匹配的湖仓资产'
        : '暂无湖仓资产'
}))

const qualityFilterOptions = [
  { label: '正常', value: 'healthy' },
  { label: '观察中', value: 'observing' },
  { label: '异常', value: 'error' },
  { label: '未知', value: 'unknown' }
]

const sourceModeOptions = [
  { label: 'CDC YAML 入湖', value: 'CDC YAML 入湖' },
  { label: '批量入湖', value: '批量入湖' }
]

const partitionFilterOptions = [
  { label: '已分区', value: 'partitioned' },
  { label: '未分区', value: 'unpartitioned' }
]

const filterActive = computed(
  () => Boolean(props.keyword.trim() || props.qualityFilter || props.sourceModeFilter || props.partitionFilter)
)

function handleKeywordChange(value: string) {
  emit('update:keyword', value)
}

function handleQualityFilterChange(value: string | undefined) {
  emit('update:qualityFilter', value ?? '')
}

function handleSourceModeFilterChange(value: string | undefined) {
  emit('update:sourceModeFilter', value ?? '')
}

function handlePartitionFilterChange(value: string | undefined) {
  emit('update:partitionFilter', value ?? '')
}

function handlePageChange(page: number, pageSize: number) {
  emit('page', page, pageSize)
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '暂无记录'
}
</script>

<style scoped>
.asset-toolbar-filters {
  display: flex;
  align-items: center;
  flex: 1 1 720px;
  gap: 10px;
  min-width: 0;
  flex-wrap: wrap;
}

.asset-filter-select {
  width: 120px;
}

.asset-table-name,
.asset-table-source,
.asset-table-stack {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.asset-pagination {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 16px;
}

.asset-table-name strong,
.asset-table-source strong,
.asset-table-stack strong,
.asset-value {
  color: #0f172a;
}

.asset-table-name strong,
.asset-table-source strong {
  overflow-wrap: anywhere;
  white-space: normal;
  word-break: break-word;
}

.asset-table-name span,
.asset-table-source span,
.asset-table-stack span {
  color: #64748b;
  font-size: 12px;
}

.asset-table-stack :deep(.ant-tag) {
  width: fit-content;
  max-width: 100%;
  justify-self: start;
  margin-inline-end: 0;
}

.asset-value {
  display: inline-block;
  min-width: 48px;
}

.asset-quality-tag {
  margin-inline-end: 0;
}

@media (max-width: 900px) {
  .asset-toolbar-filters,
  .asset-filter-select {
    width: 100%;
  }

  .asset-pagination {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
