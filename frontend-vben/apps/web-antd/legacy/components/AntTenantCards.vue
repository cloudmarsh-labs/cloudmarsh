<template>
  <a-card class="ant-tenant-card-panel" title="租户空间" :bordered="false">
    <template #extra>
      <a-button size="small" @click="$emit('refresh')">
        <template #icon><ReloadOutlined /></template>
        刷新
      </a-button>
    </template>

    <div class="ant-tenant-list">
      <article
        v-for="tenant in tenants"
        :key="tenant.id"
        class="ant-tenant-card"
        :class="{ active: tenant.id === currentTenantId }"
      >
        <div class="ant-tenant-card-head">
          <div>
            <strong>{{ tenant.name }}</strong>
            <span>{{ tenant.code }}</span>
          </div>
          <a-tag v-if="tenant.builtIn" color="blue">内置</a-tag>
        </div>
        <p>{{ tenant.description || '暂无描述' }}</p>
        <div class="ant-tenant-stats">
          <a-tag>成员 {{ tenant.memberCount }}</a-tag>
          <a-tag>数据源 {{ tenant.sourceCount }}</a-tag>
          <a-tag>任务 {{ tenant.jobCount }}</a-tag>
        </div>
        <a-space>
          <a-button size="small" @click="$emit('edit', tenant)">编辑</a-button>
          <a-button size="small" danger :disabled="tenant.builtIn" @click="$emit('delete', tenant)">删除</a-button>
        </a-space>
      </article>
    </div>
    <p v-if="!tenants.length" class="ant-empty-note">当前还没有业务租户，可先新增一个租户空间。</p>
  </a-card>
</template>

<script setup lang="ts">
import { ReloadOutlined } from '@ant-design/icons-vue'

import type { TenantSummary } from '../api/client'

defineProps<{
  tenants: TenantSummary[]
  currentTenantId: string
}>()

defineEmits<{
  refresh: []
  edit: [tenant: TenantSummary]
  delete: [tenant: TenantSummary]
}>()
</script>

<style scoped>
.ant-tenant-card-panel {
  border: 1px solid rgba(148, 163, 184, 0.18);
  box-shadow: 0 18px 48px rgba(15, 23, 42, 0.08);
}

.ant-tenant-list {
  display: grid;
  gap: 12px;
}

.ant-tenant-card {
  display: grid;
  gap: 10px;
  padding: 12px;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #fff;
}

.ant-tenant-card.active {
  border-color: rgba(37, 99, 235, 0.32);
  background: #eff6ff;
}

.ant-tenant-card-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}

.ant-tenant-card-head div {
  display: grid;
  gap: 3px;
  min-width: 0;
}

.ant-tenant-card strong,
.ant-tenant-card span,
.ant-tenant-card p {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}

.ant-tenant-card span,
.ant-tenant-card p,
.ant-empty-note {
  color: #64748b;
  font-size: 12px;
}

.ant-tenant-card p {
  margin: 0;
  line-height: 1.6;
}

.ant-tenant-stats {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.ant-tenant-stats :deep(.ant-tag) {
  margin-inline-end: 0;
}

.ant-empty-note {
  margin: 0;
}
</style>
