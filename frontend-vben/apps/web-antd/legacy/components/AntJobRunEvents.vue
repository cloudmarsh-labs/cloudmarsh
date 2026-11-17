<template>
  <div class="ant-job-run-events">
    <a-empty v-if="!events.length" :image="simpleImage" description="暂无状态明细" />
    <a-timeline v-else>
      <a-timeline-item v-for="event in events" :key="event.id" :color="eventColor(event.toStatus)">
        <div class="ant-job-run-event">
          <div class="ant-job-run-event-head">
            <span class="ant-job-run-event-status">
              <template v-if="event.fromStatus">
                {{ statusLabel(event.fromStatus) }} -> {{ statusLabel(event.toStatus) }}
              </template>
              <template v-else>
                {{ statusLabel(event.toStatus) }}
              </template>
            </span>
            <span>{{ formatDate(event.observedAt) }}</span>
          </div>
          <div class="ant-job-run-event-meta">
            <span>{{ sourceLabel(event.source) }}</span>
            <span v-if="event.flinkJobId" class="ant-job-run-event-code">{{ event.flinkJobId }}</span>
            <span v-if="event.kubernetesJobName" class="ant-job-run-event-code">{{ event.kubernetesJobName }}</span>
          </div>
          <p v-if="event.message" class="ant-job-run-event-message">{{ event.message }}</p>
        </div>
      </a-timeline-item>
    </a-timeline>
  </div>
</template>

<script setup lang="ts">
import { Empty } from 'ant-design-vue'

import type { JobRunEvent, JobRunStatus } from '../types/domain'

defineProps<{
  events: JobRunEvent[]
}>()

const simpleImage = Empty.PRESENTED_IMAGE_SIMPLE

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-'
}

function statusLabel(status: JobRunStatus) {
  if (status === 'deploying') return '发布中'
  if (status === 'success') return '成功'
  if (status === 'failed') return '失败'
  if (status === 'canceled') return '已取消'
  if (status === 'offline') return '已下线'
  return '运行中'
}

function sourceLabel(source: string) {
  if (source === 'manual_release') return '手动发布'
  if (source === 'cronjob') return '调度任务'
  if (source === 'flink') return 'Flink 状态'
  if (source === 'offline') return '下线操作'
  return '运行同步'
}

function eventColor(status: JobRunStatus) {
  if (status === 'success') return 'green'
  if (status === 'failed') return 'red'
  if (status === 'deploying') return 'orange'
  if (status === 'canceled' || status === 'offline') return 'gray'
  return 'blue'
}
</script>

<style scoped>
.ant-job-run-events {
  min-width: 0;
  padding: 12px 14px 2px;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
  background: hsl(var(--muted) / 0.35);
}

.ant-job-run-event {
  display: grid;
  gap: 6px;
  min-width: 0;
}

.ant-job-run-event-head {
  display: flex;
  justify-content: space-between;
  gap: 12px;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
}

.ant-job-run-event-status {
  color: hsl(var(--foreground));
  font-weight: 700;
}

.ant-job-run-event-meta {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
}

.ant-job-run-event-code {
  max-width: 100%;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  overflow-wrap: anywhere;
}

.ant-job-run-event-message {
  margin: 0;
  color: hsl(var(--foreground));
  font-size: 12px;
  line-height: 1.6;
  overflow-wrap: anywhere;
  word-break: break-word;
}
</style>
