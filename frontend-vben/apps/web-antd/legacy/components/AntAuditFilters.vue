<template>
  <a-card class="audit-filter-card" :bordered="false">
    <div class="audit-filter-grid">
      <a-input-search
        :value="filters.q"
        allow-clear
        enter-button="搜索"
        placeholder="搜索用户、租户、任务 ID、路径、动作或错误"
        @search="$emit('search')"
        @update:value="updateFilter('q', String($event ?? ''))"
      />
      <a-select
        :value="filters.method || undefined"
        allow-clear
        placeholder="请求方法"
        :options="methodOptions"
        @change="handleMethodChange"
      />
      <a-select
        :value="filters.success || undefined"
        allow-clear
        placeholder="执行结果"
        :options="resultOptions"
        @change="handleSuccessChange"
      />
      <a-select
        :value="filters.resourceType || undefined"
        allow-clear
        placeholder="资源类型"
        :options="resourceTypeOptions"
        @change="handleResourceTypeChange"
      />
      <a-space class="audit-filter-actions">
        <a-button @click="$emit('reset')">重置</a-button>
        <a-button type="primary" :loading="loading" @click="$emit('search')">刷新</a-button>
      </a-space>
    </div>
  </a-card>
</template>

<script setup lang="ts">
import type { AuditFilterState } from '../types/audit'

defineProps<{
  filters: AuditFilterState
  loading?: boolean
}>()

const emit = defineEmits<{
  search: []
  reset: []
  update: [Partial<AuditFilterState>]
}>()

const methodOptions = [
  { label: 'POST', value: 'POST' },
  { label: 'PUT', value: 'PUT' },
  { label: 'PATCH', value: 'PATCH' },
  { label: 'DELETE', value: 'DELETE' }
]

const resultOptions = [
  { label: '成功', value: 'true' },
  { label: '失败', value: 'false' }
]

const resourceTypeOptions = [
  { label: '同步任务', value: 'job' },
  { label: '数据源', value: 'source' },
  { label: 'DAG', value: 'dag' },
  { label: '租户', value: 'tenant' },
  { label: '账号', value: 'user' },
  { label: 'AI 工具', value: 'ai_tool_call' }
]

function updateFilter(key: keyof AuditFilterState, value: string) {
  emit('update', { [key]: value } as Partial<AuditFilterState>)
}

function handleMethodChange(value: string | undefined) {
  updateFilter('method', value ?? '')
}

function handleSuccessChange(value: 'true' | 'false' | undefined) {
  updateFilter('success', value ?? '')
}

function handleResourceTypeChange(value: string | undefined) {
  updateFilter('resourceType', value ?? '')
}
</script>
