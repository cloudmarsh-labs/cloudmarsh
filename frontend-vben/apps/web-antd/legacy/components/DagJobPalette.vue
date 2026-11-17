<template>
  <a-card class="ant-dag-palette" :bordered="false">
    <template #title>
      <div class="ant-dag-palette-title">
        <span>同步任务</span>
        <a-tag color="blue">{{ total }} 个任务</a-tag>
      </div>
    </template>

    <div class="ant-dag-palette-toolbar">
      <a-input-search
        :value="query"
        allow-clear
        placeholder="搜索任务名 / Job ID / 目标表"
        @search="updateQuery"
        @update:value="updateQuery"
      />
      <a-button class="ant-dag-refresh-button" :loading="loading" @click="$emit('refresh')">
        <template #icon><ReloadOutlined /></template>
        刷新
      </a-button>
    </div>

    <p v-if="query" class="ant-dag-palette-hint">匹配 {{ total }} 个任务</p>

    <div class="ant-dag-task-list">
      <article
        v-for="job in jobs"
        :key="job.id"
        class="ant-dag-task-card"
        :class="{ 'is-added': isJobAdded(job.id), 'is-conflict': job.schedule.enabled }"
      >
        <div class="ant-dag-task-main">
          <strong>{{ job.name }}</strong>
          <span :title="job.id">{{ job.id }}</span>
          <span>{{ job.targetDatabase }}.{{ job.targetTable }}</span>
        </div>
        <div class="ant-dag-task-meta">
          <a-tag :color="jobStatusColor(job.status)">{{ jobStatusLabel(job.status) }}</a-tag>
          <a-tag v-if="job.schedule.enabled" color="orange">有调度</a-tag>
        </div>
        <a-button
          size="small"
          :disabled="isJobAdded(job.id) || job.schedule.enabled"
          @click="$emit('add', job.id)"
        >
          <template #icon><PlusOutlined /></template>
          {{ isJobAdded(job.id) ? '已添加' : job.schedule.enabled ? '先关调度' : '添加' }}
        </a-button>
      </article>
    </div>

    <p v-if="!loading && !jobs.length" class="ant-dag-palette-empty">没有找到匹配任务。</p>

    <div v-if="total > pageSize" class="ant-dag-palette-page">
      <span>第 {{ page }} / {{ pageCount }} 页</span>
      <a-space>
        <a-button size="small" :disabled="loading || page <= 1" @click="$emit('previous')">上一页</a-button>
        <a-button size="small" :disabled="loading || page >= pageCount" @click="$emit('next')">下一页</a-button>
      </a-space>
    </div>
  </a-card>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons-vue'

import type { JobStatus, SyncJob } from '../types/domain'

const props = defineProps<{
  jobs: SyncJob[]
  query: string
  loading: boolean
  page: number
  pageSize: number
  total: number
  addedJobIds: string[]
}>()

const emit = defineEmits<{
  (event: 'update:query', value: string): void
  (event: 'refresh'): void
  (event: 'previous'): void
  (event: 'next'): void
  (event: 'add', jobId: string): void
}>()

const pageCount = computed(() => Math.max(1, Math.ceil(props.total / props.pageSize)))

function isJobAdded(jobId: string) {
  return props.addedJobIds.includes(jobId)
}

function updateQuery(value: string) {
  emit('update:query', value)
}

function jobStatusLabel(status: JobStatus) {
  if (status === 'published') return '已发布'
  if (status === 'paused') return '已暂停'
  return '草稿'
}

function jobStatusColor(status: JobStatus) {
  if (status === 'published') return 'green'
  if (status === 'paused') return 'orange'
  return 'default'
}
</script>

<style scoped>
.ant-dag-palette {
  min-width: 0;
  border: 1px solid rgba(148, 163, 184, 0.18);
  box-shadow: 0 18px 48px rgba(15, 23, 42, 0.08);
}

.ant-dag-palette-title,
.ant-dag-palette-toolbar,
.ant-dag-palette-page {
  display: flex;
  align-items: center;
}

.ant-dag-palette-title {
  gap: 10px;
}

.ant-dag-palette-toolbar {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 8px;
  align-items: center;
  margin-bottom: 12px;
}

.ant-dag-palette-toolbar :deep(.ant-input-search) {
  min-width: 0;
}

.ant-dag-palette-toolbar :deep(.ant-input-affix-wrapper),
.ant-dag-palette-toolbar :deep(.ant-btn) {
  height: 32px;
}

.ant-dag-palette-toolbar :deep(.ant-btn) {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  line-height: 1;
  white-space: nowrap;
}

.ant-dag-refresh-button :deep(.ant-btn-icon) {
  display: inline-flex;
  align-items: center;
}

.ant-dag-palette-hint,
.ant-dag-palette-empty,
.ant-dag-palette-page {
  color: #64748b;
  font-size: 12px;
}

.ant-dag-palette-hint {
  margin: -4px 0 10px;
}

.ant-dag-task-list {
  display: grid;
  gap: 10px;
  max-height: 620px;
  overflow: auto;
}

.ant-dag-task-card {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 10px;
  align-items: center;
  padding: 12px;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #fff;
  transition:
    border-color 160ms ease,
    box-shadow 160ms ease,
    transform 160ms ease;
}

.ant-dag-task-card:hover {
  border-color: rgba(59, 130, 246, 0.24);
  box-shadow: 0 10px 24px rgba(15, 23, 42, 0.07);
  transform: translateY(-1px);
}

.ant-dag-task-card.is-added {
  background: #f8fafc;
}

.ant-dag-task-card.is-conflict {
  border-color: rgba(245, 158, 11, 0.22);
  background: #fffbeb;
}

.ant-dag-task-main {
  display: grid;
  gap: 4px;
  min-width: 0;
}

.ant-dag-task-main strong,
.ant-dag-task-main span {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.ant-dag-task-main span {
  color: #64748b;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 12px;
}

.ant-dag-task-meta {
  grid-column: 1 / -1;
}

.ant-dag-task-meta :deep(.ant-tag) {
  width: fit-content;
}

.ant-dag-palette-page {
  justify-content: space-between;
  gap: 10px;
  margin-top: 12px;
}

@media (max-width: 520px) {
  .ant-dag-palette-toolbar {
    grid-template-columns: 1fr;
  }

  .ant-dag-palette-page {
    align-items: stretch;
    flex-direction: column;
  }

  .ant-dag-task-card {
    grid-template-columns: 1fr;
  }
}
</style>
