<template>
  <a-card class="ant-access-users-card" :title="isSuperAdmin ? '账号与成员分配' : '当前租户成员'" :bordered="false">
    <template #extra>
      <a-button size="small" @click="$emit('refresh')">
        <template #icon><ReloadOutlined /></template>
        刷新
      </a-button>
    </template>

    <a-table
      size="small"
      :columns="columns"
      :data-source="users"
      :pagination="{ pageSize: 8, size: 'small' }"
      :row-key="rowKey"
      :scroll="{ x: isSuperAdmin ? 1020 : 920 }"
    >
      <template #bodyCell="{ column, record }">
        <template v-if="column.key === 'displayName'">
          <strong class="ant-access-primary">{{ record.displayName }}</strong>
        </template>
        <template v-else-if="column.key === 'username'">
          <span class="ant-access-code" :title="record.username">{{ record.username }}</span>
        </template>
        <template v-else-if="column.key === 'globalRole'">
          <a-tag :color="record.globalRole === 'super_admin' ? 'red' : 'blue'">
            {{ record.globalRole === 'super_admin' ? '超级管理员' : '普通账号' }}
          </a-tag>
        </template>
        <template v-else-if="column.key === 'memberships'">
          <span class="ant-access-ellipsis" :title="formatMemberships(record)">
            {{ formatMemberships(record) }}
          </span>
        </template>
        <template v-else-if="column.key === 'lastLoginAt'">
          <span>{{ formatDate(record.lastLoginAt) }}</span>
        </template>
        <template v-else-if="column.key === 'sessionNeverExpires'">
          <a-tag :color="record.sessionNeverExpires ? 'orange' : 'blue'">
            {{ record.sessionNeverExpires ? '永不过期' : '8 小时' }}
          </a-tag>
        </template>
        <template v-else-if="column.key === 'createdAt'">
          <span>{{ formatDate(record.createdAt) }}</span>
        </template>
        <template v-else-if="column.key === 'actions'">
          <a-space :size="2">
            <a-button type="link" size="small" :disabled="!canEditUser(record)" @click="$emit('edit', record)">
              编辑
            </a-button>
            <a-button type="link" size="small" danger :disabled="!canDeleteUser(record)" @click="$emit('delete', record)">
              {{ isSuperAdmin ? '删除' : '移出' }}
            </a-button>
          </a-space>
        </template>
      </template>
    </a-table>
    <p v-if="!users.length" class="ant-empty-note">当前范围内还没有可管理的账号。</p>
  </a-card>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { ReloadOutlined } from '@ant-design/icons-vue'

import type { ManagedUser } from '../api/client'

const props = defineProps<{
  users: ManagedUser[]
  isSuperAdmin: boolean
  currentUserId?: string
}>()

defineEmits<{
  refresh: []
  edit: [user: ManagedUser]
  delete: [user: ManagedUser]
}>()

const columns = computed(() => [
  { title: '显示名称', key: 'displayName', width: 150 },
  { title: '账号', key: 'username', width: 160 },
  ...(props.isSuperAdmin ? [{ title: '全局角色', key: 'globalRole', width: 120 }] : []),
  { title: '成员关系', key: 'memberships', width: 280 },
  { title: '最后登录', key: 'lastLoginAt', width: 160 },
  { title: '会话策略', key: 'sessionNeverExpires', width: 150 },
  { title: '创建时间', key: 'createdAt', width: 150 },
  { title: '操作', key: 'actions', width: 120, fixed: 'right' as const }
])

function rowKey(record: ManagedUser) {
  return record.id
}

function canEditUser(user: ManagedUser) {
  return props.isSuperAdmin || user.globalRole !== 'super_admin'
}

function canDeleteUser(user: ManagedUser) {
  if (user.id === props.currentUserId) return false
  if (user.globalRole === 'super_admin') return false
  return true
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-'
}

function formatMemberships(user: ManagedUser) {
  const memberships = user.memberships ?? []
  if (!memberships.length) return '-'
  return memberships
    .map((membership) => `${membership.tenantName} · ${membership.role === 'admin' ? '管理员' : '成员'}`)
    .join(' ; ')
}
</script>

<style scoped>
.ant-access-users-card {
  min-width: 0;
  border: 1px solid rgba(148, 163, 184, 0.18);
  box-shadow: 0 18px 48px rgba(15, 23, 42, 0.08);
}

.ant-access-primary,
.ant-access-code,
.ant-access-ellipsis {
  display: inline-block;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  vertical-align: bottom;
  white-space: nowrap;
}

.ant-access-code {
  color: #475569;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 12px;
}

.ant-empty-note {
  margin: 12px 0 0;
  color: #64748b;
  font-size: 12px;
}
</style>
