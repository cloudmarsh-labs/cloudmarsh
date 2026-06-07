<template>
  <aside class="dag-palette panel-shell">
    <div class="dag-palette-head">
      <div>
        <strong>同步任务</strong>
        <p class="muted">加入 DAG 前请关闭任务自身调度。</p>
      </div>
    </div>

    <div class="table-actions dag-palette-actions">
      <label class="job-search" aria-label="搜索同步任务">
        <span class="job-search-icon">⌕</span>
        <input
          :value="query"
          class="job-search-input"
          type="text"
          placeholder="搜索任务名 / Job ID / 目标表"
          @input="updateQuery"
        />
        <button
          v-if="query"
          class="job-search-clear"
          type="button"
          aria-label="清空搜索"
          @click="$emit('update:query', '')"
        >
          清空
        </button>
      </label>
      <UiButton
        class="job-refresh-button"
        variant="ghost"
        :label="loading ? '加载中...' : '刷新列表'"
        :disabled="loading"
        @click="$emit('refresh')"
      />
    </div>

    <p v-if="query" class="muted search-hint">
      匹配 {{ total }} 个任务
    </p>

    <div class="dag-task-list">
      <article
        v-for="job in jobs"
        :key="job.id"
        class="dag-task-card"
        :class="{ added: isJobAdded(job.id), conflict: job.schedule.enabled }"
      >
        <div>
          <strong>{{ job.name }}</strong>
          <p>{{ job.targetDatabase }}.{{ job.targetTable }}</p>
        </div>
        <div class="dag-task-meta">
          <span class="badge status-badge" :class="job.status">{{ job.status }}</span>
          <span v-if="job.schedule.enabled" class="dag-warning-tag">有调度</span>
        </div>
        <UiButton
          variant="ghost"
          size="small"
          :disabled="isJobAdded(job.id) || job.schedule.enabled"
          :label="isJobAdded(job.id) ? '已添加' : job.schedule.enabled ? '先关调度' : '添加'"
          @click="$emit('add', job.id)"
        />
      </article>
    </div>

    <p v-if="!loading && !jobs.length" class="dag-task-empty">没有找到匹配任务。</p>

    <div v-if="total > pageSize" class="job-pagination dag-task-pagination">
      <span class="muted">
        第 {{ page }} / {{ pageCount }} 页 · 共 {{ total }} 个任务 · 每页 {{ pageSize }} 条
      </span>
      <div class="button-row">
        <UiButton variant="ghost" size="small" label="上一页" :disabled="loading || page <= 1" @click="$emit('previous')" />
        <UiButton variant="ghost" size="small" label="下一页" :disabled="loading || page >= pageCount" @click="$emit('next')" />
      </div>
    </div>
  </aside>
</template>

<script setup lang="ts">
import { computed } from 'vue'

import type { SyncJob } from '../types/domain'
import UiButton from './UiButton.vue'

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

function updateQuery(event: Event) {
  emit('update:query', (event.target as HTMLInputElement).value)
}
</script>

<style scoped>
.dag-palette {
  padding: 1rem;
}

.dag-palette-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 1rem;
  margin-bottom: 0.9rem;
}

.dag-palette-actions {
  display: grid;
  grid-template-columns: minmax(15rem, 18rem) auto;
  align-items: center;
  justify-content: start;
  column-gap: 0.9rem;
  margin-bottom: 0.85rem;
}

.job-search {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  width: 18rem;
  max-width: 100%;
  min-height: 48px;
  box-sizing: border-box;
  padding: 12px 16px;
  border: 1px solid rgba(15, 23, 42, 0.08);
  border-radius: 16px;
  background:
    linear-gradient(180deg, rgba(255, 255, 255, 0.96), rgba(248, 250, 252, 0.94));
  box-shadow:
    0 8px 18px rgba(15, 23, 42, 0.06),
    inset 0 1px 0 rgba(255, 255, 255, 0.9);
}

.job-search:focus-within {
  border-color: rgba(14, 116, 144, 0.28);
  box-shadow:
    0 14px 34px rgba(14, 116, 144, 0.12),
    0 0 0 4px rgba(34, 211, 238, 0.12);
}

.job-search-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.35rem;
  color: rgba(14, 116, 144, 0.86);
  font-size: 0.98rem;
  line-height: 1;
}

.job-search-input {
  flex: 1;
  min-width: 0;
  border: none;
  outline: none;
  background: transparent;
  color: #0f172a;
  font-size: 0.95rem;
  line-height: 1.2;
}

.job-search-input::placeholder {
  color: #94a3b8;
}

.job-search-clear {
  border: none;
  border-radius: 999px;
  background: rgba(14, 116, 144, 0.08);
  color: #0f766e;
  padding: 0.28rem 0.62rem;
  font-size: 0.76rem;
  cursor: pointer;
  transition: background 0.2s ease, transform 0.2s ease;
}

.job-search-clear:hover {
  background: rgba(14, 116, 144, 0.14);
  transform: translateY(-1px);
}

.job-refresh-button {
  min-height: 48px;
}

.search-hint {
  margin: -0.2rem 0 0.75rem;
}

.dag-task-list {
  display: grid;
  gap: 0.72rem;
  max-height: 620px;
  overflow: auto;
}

.dag-task-card {
  display: grid;
  gap: 0.62rem;
  padding: 0.85rem;
  border: 1px solid rgba(148, 163, 184, 0.2);
  border-radius: 18px;
  background: rgba(255, 255, 255, 0.82);
}

.dag-task-card.added {
  background: #f8fafc;
  opacity: 0.74;
}

.dag-task-card.conflict {
  border-color: rgba(217, 119, 6, 0.35);
}

.dag-task-card p {
  margin: 0.32rem 0 0;
  color: #64748b;
  font-size: 0.82rem;
  word-break: break-word;
}

.dag-task-meta {
  display: flex;
  align-items: center;
  gap: 0.45rem;
  flex-wrap: wrap;
}

.dag-warning-tag {
  display: inline-flex;
  align-items: center;
  padding: 0.24rem 0.52rem;
  border-radius: 999px;
  background: #fffbeb;
  color: #b45309;
  font-size: 0.76rem;
  font-weight: 700;
}

.dag-task-empty {
  margin: 0.9rem 0 0;
  color: #64748b;
  font-size: 0.86rem;
}

.dag-task-pagination {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  margin-top: 0.9rem;
  flex-wrap: wrap;
}
</style>
