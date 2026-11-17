<template>
  <a-card class="ant-admin-card" :bordered="false">
    <template #title>
      <div class="ant-admin-title">
        <span>DAG 列表</span>
        <a-tag color="blue">{{ total }} 个 DAG</a-tag>
      </div>
    </template>

    <div class="ant-admin-toolbar">
      <a-input-search
        :value="searchTerm"
        allow-clear
        class="ant-admin-search"
        placeholder="搜索 DAG 名称 / Job ID / 调度"
        @search="handleSearch"
        @update:value="handleSearch"
      />
      <a-button :loading="loading" @click="$emit('refresh')">
        <template #icon><ReloadOutlined /></template>
        刷新列表
      </a-button>
    </div>

    <a-table
      class="ant-admin-table"
      size="small"
      :columns="columns"
      :data-source="dags"
      :loading="loading"
      :pagination="false"
      :row-key="rowKey"
      :scroll="{ x: 696 }"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'name'">
          <div class="ant-dag-name">
            <strong>{{ record.name }}</strong>
            <span v-if="record.description">{{ record.description }}</span>
          </div>
        </template>

        <template v-else-if="column.key === 'status'">
          <a-tag :color="dagStatusColor(record.status)">{{ dagStatusLabel(record.status) }}</a-tag>
        </template>

        <template v-else-if="column.key === 'schedule'">
          <span class="ant-code-text">{{ record.schedule.enabled ? record.schedule.cron : '未启用' }}</span>
        </template>

        <template v-else-if="column.key === 'lastRun'">
          <div class="ant-dag-stack">
            <a-tag v-if="record.lastRun" :color="dagRunStatusColor(record.lastRun.status)">
              {{ dagRunStatusLabel(record.lastRun.status) }}
            </a-tag>
            <span v-else class="ant-admin-muted">暂无记录</span>
            <span>{{ formatDate(record.updatedAt) }}</span>
          </div>
        </template>

        <template v-else-if="column.key === 'actions'">
          <a-space :size="2" class="ant-row-actions">
            <a-button type="link" size="small" @click="$emit('design', record.id)">设计</a-button>
            <a-button type="link" size="small" @click="$emit('configure', record)">配置</a-button>
            <a-button type="link" danger size="small" @click="$emit('delete', record)">删除</a-button>
          </a-space>
        </template>
      </template>
    </a-table>

    <p v-if="total > 0 && !dags.length" class="ant-admin-empty">没有找到匹配的 DAG。</p>

    <div class="ant-dag-pagination">
      <span class="ant-admin-muted">第 {{ page }} / {{ pageCount }} 页 · 共 {{ total }} 个 DAG · 每页 {{ pageSize }} 条</span>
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
import { ReloadOutlined } from '@ant-design/icons-vue'

import type { DAGRunStatus, DAGStatus, DAGWorkflow } from '../types/domain'

defineProps<{
  dags: DAGWorkflow[]
  loading: boolean
  searchTerm: string
  total: number
  page: number
  pageSize: number
  pageCount: number
}>()

const emit = defineEmits<{
  (event: 'update:searchTerm', value: string): void
  (event: 'refresh'): void
  (event: 'page', page: number, pageSize: number): void
  (event: 'design', id: string): void
  (event: 'configure', dag: DAGWorkflow): void
  (event: 'delete', dag: DAGWorkflow): void
}>()

const columns = [
  { title: '名称', key: 'name', width: 220 },
  { title: '状态', key: 'status', width: 80 },
  { title: '总调度', key: 'schedule', width: 116 },
  { title: '最近运行 / 更新时间', key: 'lastRun', width: 150 },
  { title: '操作', key: 'actions', width: 130 }
]

function rowKey(record: DAGWorkflow) {
  return record.id
}

function handleSearch(value: string) {
  emit('update:searchTerm', value)
}

function handlePageChange(page: number, pageSize: number) {
  emit('page', page, pageSize)
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-'
}

function dagStatusLabel(status: DAGStatus) {
  if (status === 'active') return '启用'
  if (status === 'paused') return '暂停'
  return '草稿'
}

function dagStatusColor(status: DAGStatus) {
  if (status === 'active') return 'green'
  if (status === 'paused') return 'orange'
  return 'default'
}

function dagRunStatusLabel(status: DAGRunStatus) {
  if (status === 'running') return '运行中'
  if (status === 'success') return '成功'
  if (status === 'failed') return '失败'
  if (status === 'canceled') return '已取消'
  return '等待中'
}

function dagRunStatusColor(status: DAGRunStatus) {
  if (status === 'success') return 'green'
  if (status === 'failed') return 'red'
  if (status === 'running') return 'processing'
  if (status === 'canceled') return 'default'
  return 'blue'
}
</script>

<style scoped>
.ant-dag-name {
  display: grid;
  gap: 3px;
}

.ant-dag-name strong {
  color: #0f172a;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ant-dag-name span,
.ant-dag-stack span {
  color: #64748b;
  font-size: 12px;
}

.ant-dag-stack {
  display: grid;
  gap: 3px;
}

.ant-dag-stack :deep(.ant-tag) {
  width: fit-content;
  max-width: 100%;
  justify-self: start;
  margin-inline-end: 0;
}

.ant-dag-pagination {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-top: 16px;
}

@media (max-width: 720px) {
  .ant-dag-pagination {
    align-items: flex-start;
    flex-direction: column;
  }
}
</style>
