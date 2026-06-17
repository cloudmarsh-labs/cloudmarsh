<template>
  <a-card class="audit-table-card" :bordered="false">
    <a-table
      :columns="columns"
      :data-source="items"
      :loading="loading"
      :pagination="false"
      :row-key="(record: OperationAudit) => record.id"
      :scroll="{ x: 1180 }"
      size="middle"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'createdAt'">
          <span class="audit-time">{{ formatTime(record.createdAt) }}</span>
        </template>
        <template v-else-if="column.key === 'user'">
          <div class="audit-user-cell">
            <strong>{{ record.displayName || record.username }}</strong>
            <span>{{ record.username }}</span>
          </div>
        </template>
        <template v-else-if="column.key === 'tenant'">
          <div class="audit-tenant-cell">
            <strong>{{ record.tenantName || record.tenantId }}</strong>
            <span>{{ record.tenantCode || record.tenantId }}</span>
          </div>
        </template>
        <template v-else-if="column.key === 'action'">
          <div class="audit-action-cell">
            <a-tag :color="methodColor(record.method)">{{ record.method }}</a-tag>
            <span>{{ record.action || '-' }}</span>
          </div>
        </template>
        <template v-else-if="column.key === 'resource'">
          <div class="audit-resource-cell">
            <strong>{{ resourceLabel(record.resourceType) }}</strong>
            <span>{{ record.resourceId || '-' }}</span>
          </div>
        </template>
        <template v-else-if="column.key === 'success'">
          <a-tag :color="record.success ? 'green' : 'red'">
            {{ record.success ? '成功' : '失败' }}
          </a-tag>
        </template>
        <template v-else-if="column.key === 'path'">
          <span class="audit-path">{{ record.path }}</span>
        </template>
        <template v-else-if="column.key === 'detail'">
          <a-button type="link" size="small" @click="$emit('detail', record)">详情</a-button>
        </template>
      </template>
    </a-table>

    <div class="audit-pagination">
      <span>共 {{ total }} 条</span>
      <a-pagination
        :current="page"
        :page-size="pageSize"
        :total="total"
        :show-size-changer="true"
        :page-size-options="['10', '20', '50', '100']"
        @change="handlePageChange"
        @showSizeChange="handlePageChange"
      />
    </div>
  </a-card>
</template>

<script setup lang="ts">
import type { OperationAudit } from '../types/audit'

defineProps<{
  items: OperationAudit[]
  total: number
  page: number
  pageSize: number
  loading?: boolean
}>()

const emit = defineEmits<{
  detail: [OperationAudit]
  pageChange: [number, number]
}>()

const columns = [
  { title: '时间', key: 'createdAt', width: 170 },
  { title: '账号', key: 'user', width: 150 },
  { title: '租户', key: 'tenant', width: 160 },
  { title: '动作', key: 'action', width: 190 },
  { title: '资源', key: 'resource', width: 190 },
  { title: '结果', key: 'success', width: 92 },
  { title: '耗时', dataIndex: 'latencyMs', key: 'latencyMs', width: 86 },
  { title: '路径', key: 'path', width: 260 },
  { title: '详情', key: 'detail', width: 84, fixed: 'right' }
]

function handlePageChange(nextPage: number, nextPageSize: number) {
  emit('pageChange', nextPage, nextPageSize)
}

function formatTime(value: string) {
  if (!value) return '-'
  return new Intl.DateTimeFormat('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false
  }).format(new Date(value))
}

function resourceLabel(value: string) {
  const labels: Record<string, string> = {
    job: '同步任务',
    source: '数据源',
    dag: 'DAG',
    tenant: '租户',
    user: '账号',
    ai_tool_call: 'AI 工具',
    ai_conversation: 'AI 会话'
  }
  return labels[value] ?? (value || '-')
}

function methodColor(method: string) {
  const colors: Record<string, string> = {
    POST: 'blue',
    PUT: 'gold',
    PATCH: 'purple',
    DELETE: 'red'
  }
  return colors[method] ?? 'default'
}
</script>
