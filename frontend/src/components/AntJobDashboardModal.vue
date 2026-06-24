<template>
  <a-modal
    class="ant-job-dashboard-modal"
    :open="open"
    :title="modalTitle"
    :footer="null"
    width="calc(100vw - 32px)"
    wrap-class-name="job-dashboard-modal-wrap"
    destroy-on-close
    keyboard
    :mask-closable="false"
    @cancel="$emit('close')"
  >
    <div class="job-dashboard-layout">
      <div v-if="job" class="job-dashboard-meta">
        <div class="job-dashboard-meta-main">
          <a-tag color="blue">{{ job.status === 'published' ? '已发布' : '未发布' }}</a-tag>
          <span class="job-dashboard-id" :title="job.id">{{ job.id }}</span>
        </div>
        <a-button size="small" @click="reloadDashboard">
          <template #icon><ReloadOutlined /></template>
          刷新页面
        </a-button>
      </div>

      <div class="job-dashboard-frame-shell">
        <iframe
          v-if="open && job"
          :key="`${job.id}-${frameKey}`"
          class="job-dashboard-frame"
          :src="dashboardUrl"
          loading="lazy"
          @load="bindFrameEscape"
        />
        <a-empty v-else description="请选择任务" />
      </div>
    </div>
  </a-modal>
</template>

<script setup lang="ts">
import { ReloadOutlined } from '@ant-design/icons-vue'
import { computed, onBeforeUnmount, ref, watch } from 'vue'

import type { SyncJob } from '../types/domain'

const props = defineProps<{
  open: boolean
  job: SyncJob | null
}>()

const emit = defineEmits<{
  (event: 'close'): void
}>()

const modalTitle = computed(() => (props.job ? `任务监控 · ${props.job.name}` : '任务监控'))
const dashboardUrl = computed(() => (props.job ? `/api/v1/jobs/${props.job.id}/dashboard/` : ''))
const frameKey = ref(0)

let frameWindow: Window | null = null

function closeDashboard() {
  emit('close')
}

function reloadDashboard() {
  unbindFrameEscape()
  frameKey.value += 1
}

function handleEscape(event: KeyboardEvent) {
  if (event.key === 'Escape' && props.open) {
    closeDashboard()
  }
}

function unbindFrameEscape() {
  frameWindow?.removeEventListener('keydown', handleEscape)
  frameWindow = null
}

function bindFrameEscape(event: Event) {
  unbindFrameEscape()
  const iframe = event.target as HTMLIFrameElement | null
  try {
    frameWindow = iframe?.contentWindow ?? null
    frameWindow?.addEventListener('keydown', handleEscape)
  } catch {
    frameWindow = null
  }
}

watch(
  () => props.open,
  (open) => {
    if (open) {
      window.addEventListener('keydown', handleEscape)
      return
    }
    window.removeEventListener('keydown', handleEscape)
    unbindFrameEscape()
  },
  { immediate: true }
)

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleEscape)
  unbindFrameEscape()
})
</script>

<style scoped>
.job-dashboard-layout {
  display: grid;
  grid-template-rows: auto minmax(0, 1fr);
  gap: 12px;
  height: calc(100dvh - 116px);
  min-width: 0;
}

.job-dashboard-meta {
  align-items: center;
  display: flex;
  gap: 10px;
  justify-content: space-between;
  min-width: 0;
}

.job-dashboard-meta-main {
  align-items: center;
  display: flex;
  gap: 10px;
  min-width: 0;
}

.job-dashboard-id {
  color: #64748b;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 12px;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.job-dashboard-frame-shell {
  background: #ffffff;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  height: 100%;
  min-height: 0;
  overflow: hidden;
}

.job-dashboard-frame {
  border: 0;
  height: 100%;
  width: 100%;
}

:global(.ant-job-dashboard-modal .ant-modal-content) {
  border-radius: 10px;
  padding: 18px 20px 20px;
}

:global(.job-dashboard-modal-wrap .ant-modal) {
  max-width: none;
  padding-bottom: 0;
  top: 12px;
}

:global(.ant-job-dashboard-modal .ant-modal-body) {
  padding-top: 12px;
}

@media (max-width: 820px) {
  .job-dashboard-layout {
    height: calc(100dvh - 96px);
    gap: 8px;
  }

  .job-dashboard-frame-shell {
    border-radius: 6px;
  }

  :global(.job-dashboard-modal-wrap .ant-modal) {
    max-width: none;
    top: 0;
    width: 100vw !important;
  }

  :global(.ant-job-dashboard-modal .ant-modal-content) {
    border-radius: 0;
    min-height: 100vh;
    padding: 12px;
  }
}
</style>
