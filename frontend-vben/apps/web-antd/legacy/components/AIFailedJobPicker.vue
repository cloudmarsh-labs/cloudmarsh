<template>
  <PanelCard class="diagnosis-picker-card" title="失败任务">
    <div class="diagnosis-search" aria-label="搜索失败任务">
      <span class="diagnosis-search-icon">⌕</span>
      <input :value="query" type="text" placeholder="搜索任务名 / Job ID / 目标表" @input="updateQuery" />
      <button v-if="query" type="button" @click="$emit('update:query', '')">清空</button>
    </div>

    <p v-if="errorMessage" class="notice-banner error">{{ errorMessage }}</p>
    <p v-else-if="!loading && jobs.length === 0" class="diagnosis-empty">
      暂无失败任务。
    </p>

    <div class="diagnosis-job-list">
      <button
        v-for="job in jobs"
        :key="job.id"
        class="diagnosis-job-card"
        :class="{ active: selectedJobId === job.id }"
        type="button"
        @click="$emit('select', job.id)"
      >
        <span class="diagnosis-job-main">
          <strong>{{ job.name }}</strong>
          <span>{{ job.targetDatabase }}.{{ job.targetTable }}</span>
        </span>
        <span class="diagnosis-job-meta">
          <span class="diagnosis-status failed">失败</span>
          <span>{{ formatDate(job.lastRun?.finishedAt || job.lastRun?.updatedAt || job.updatedAt) }}</span>
        </span>
        <span v-if="job.lastRun?.errorSummary" class="diagnosis-error">
          {{ job.lastRun.errorSummary }}
        </span>
      </button>
    </div>

    <div v-if="total > pageSize" class="diagnosis-pagination">
      <button type="button" :disabled="loading || page <= 1" @click="$emit('page', page - 1)">上一页</button>
      <span>{{ page }} / {{ pageCount }} · 共 {{ total }} 个失败任务</span>
      <button type="button" :disabled="loading || page >= pageCount" @click="$emit('page', page + 1)">下一页</button>
    </div>
  </PanelCard>
</template>

<script setup lang="ts">
import { computed } from 'vue'

import type { SyncJob } from '../types/domain'
import PanelCard from './PanelCard.vue'

const props = defineProps<{
  jobs: SyncJob[]
  selectedJobId: string
  query: string
  loading: boolean
  errorMessage: string
  page: number
  pageSize: number
  total: number
}>()

const emit = defineEmits<{
  (event: 'update:query', value: string): void
  (event: 'select', jobId: string): void
  (event: 'page', page: number): void
}>()

const pageCount = computed(() => Math.max(1, Math.ceil(props.total / props.pageSize)))

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-'
}

function updateQuery(event: Event) {
  emit('update:query', (event.target as HTMLInputElement).value)
}
</script>

<style scoped>
.diagnosis-search {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 44px;
  margin-bottom: 14px;
  padding: 0 12px;
  border: 1px solid rgba(14, 165, 233, 0.18);
  border-radius: 16px;
  background: linear-gradient(135deg, rgba(240, 249, 255, 0.95), rgba(255, 247, 237, 0.78));
}

.diagnosis-search-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border-radius: 999px;
  background: #0f172a;
  color: #f8fafc;
  font-weight: 800;
}

.diagnosis-search input {
  width: 100%;
  border: 0;
  outline: 0;
  background: transparent;
  color: #0f172a;
  font: inherit;
  font-weight: 700;
}

.diagnosis-search button {
  border: 0;
  border-radius: 999px;
  padding: 6px 10px;
  background: rgba(15, 23, 42, 0.08);
  color: #334155;
  cursor: pointer;
  font-weight: 700;
}

.diagnosis-job-list {
  display: grid;
  gap: 10px;
  max-height: 620px;
  overflow: auto;
  padding-right: 4px;
}

.diagnosis-job-card {
  display: grid;
  gap: 8px;
  width: 100%;
  padding: 14px;
  border: 1px solid rgba(148, 163, 184, 0.22);
  border-radius: 18px;
  background: rgba(255, 255, 255, 0.78);
  box-shadow: 0 12px 28px rgba(15, 23, 42, 0.05);
  color: inherit;
  cursor: pointer;
  text-align: left;
  transition: transform 180ms ease, border-color 180ms ease, box-shadow 180ms ease;
}

.diagnosis-job-card:hover,
.diagnosis-job-card.active {
  transform: translateY(-1px);
  border-color: rgba(234, 88, 12, 0.36);
  box-shadow: 0 18px 36px rgba(234, 88, 12, 0.11);
}

.diagnosis-job-main,
.diagnosis-job-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.diagnosis-job-main strong {
  color: #0f172a;
}

.diagnosis-job-main span,
.diagnosis-job-meta {
  color: #64748b;
  font-size: 0.85rem;
}

.diagnosis-error {
  display: -webkit-box;
  overflow: hidden;
  color: #b91c1c;
  font-size: 0.82rem;
  line-height: 1.45;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.diagnosis-status {
  display: inline-flex;
  align-items: center;
  width: fit-content;
  padding: 6px 10px;
  border-radius: 999px;
  font-size: 0.78rem;
  font-weight: 800;
}

.diagnosis-status.failed {
  background: rgba(239, 68, 68, 0.12);
  color: #b91c1c;
}

.diagnosis-empty {
  display: grid;
  min-height: 180px;
  place-items: center;
  border: 1px dashed rgba(148, 163, 184, 0.35);
  border-radius: 20px;
  color: #64748b;
  text-align: center;
}

.diagnosis-pagination {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 14px;
  color: #64748b;
  font-size: 0.86rem;
  font-weight: 700;
}

.diagnosis-pagination button {
  border: 1px solid rgba(148, 163, 184, 0.24);
  border-radius: 12px;
  padding: 8px 12px;
  background: #fff;
  color: #334155;
  cursor: pointer;
  font-weight: 800;
}

.diagnosis-pagination button:disabled {
  cursor: not-allowed;
  opacity: 0.48;
}
</style>
