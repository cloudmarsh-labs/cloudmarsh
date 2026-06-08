<template>
  <div class="ant-access-summary">
    <a-card class="ant-access-summary-card is-current" :bordered="false">
      <strong>{{ currentTenantName }}</strong>
      <span>{{ currentTenantCode || 'current-space' }}</span>
    </a-card>
    <a-card class="ant-access-summary-card" :bordered="false">
      <strong>{{ roleLabel }}</strong>
      <span>{{ username }}</span>
    </a-card>
    <a-card class="ant-access-summary-card" :bordered="false">
      <strong>{{ userCount }}</strong>
      <span>{{ isSuperAdmin ? '账号总数' : '当前租户成员' }}</span>
    </a-card>
  </div>
</template>

<script setup lang="ts">
defineProps<{
  currentTenantName: string
  currentTenantCode: string
  roleLabel: string
  username?: string
  userCount: number
  isSuperAdmin: boolean
}>()
</script>

<style scoped>
.ant-access-summary {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
}

.ant-access-summary-card {
  border: 1px solid rgba(148, 163, 184, 0.18);
  box-shadow: 0 14px 34px rgba(15, 23, 42, 0.06);
}

.ant-access-summary-card :deep(.ant-card-body) {
  display: grid;
  gap: 4px;
  min-width: 0;
  padding: 14px;
}

.ant-access-summary-card strong,
.ant-access-summary-card span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ant-access-summary-card span {
  color: #64748b;
  font-size: 12px;
}

@media (max-width: 760px) {
  .ant-access-summary {
    grid-template-columns: 1fr;
  }
}
</style>
