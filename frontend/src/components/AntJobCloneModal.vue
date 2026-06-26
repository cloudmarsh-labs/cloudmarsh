<template>
  <a-modal
    centered
    destroy-on-close
    :footer="null"
    :mask-closable="false"
    :open="open"
    title="克隆同步任务"
    :width="620"
    @cancel="$emit('cancel')"
  >
    <a-form class="clone-form" layout="vertical">
      <a-alert
        class="clone-alert"
        show-icon
        type="info"
        message="克隆后为草稿，不复制运行记录、发布版本、DAG 绑定和告警历史。"
      />

      <a-form-item label="新任务名">
        <a-input v-model:value="form.name" allow-clear placeholder="留空时后端自动生成" />
      </a-form-item>

      <div v-if="job" class="clone-summary">
        <div>
          <span>源</span>
          <strong>{{ sourcePath }}</strong>
        </div>
        <div>
          <span>目标</span>
          <strong>{{ targetPath }}</strong>
        </div>
      </div>

      <section class="clone-section">
        <span class="clone-section-title">复制产物</span>
        <a-checkbox v-model:checked="form.copySqlOverride" :disabled="!hasSqlOverride">
          {{ primaryArtifactLabel }}
        </a-checkbox>
        <a-checkbox v-model:checked="form.copyFlinkDeploymentOverride" :disabled="!hasFlinkDeploymentOverride">
          FlinkDeployment YAML
        </a-checkbox>
        <a-checkbox
          v-if="showCronOption"
          v-model:checked="form.copyCronJobOverride"
          :disabled="!hasCronJobOverride"
        >
          CronJob YAML
        </a-checkbox>
      </section>

      <div class="clone-actions">
        <a-button html-type="button" @click="$emit('cancel')">取消</a-button>
        <a-button type="primary" :loading="saving" @click="submit">
          {{ saving ? '创建中...' : '创建副本' }}
        </a-button>
      </div>
    </a-form>
  </a-modal>
</template>

<script setup lang="ts">
import { computed, reactive, watch } from 'vue'

import type { CloneJobPayload } from '../api/client'
import type { SyncJob } from '../types/domain'

const props = defineProps<{
  open: boolean
  job: SyncJob | null
  saving: boolean
}>()

const emit = defineEmits<{
  (event: 'submit', payload: CloneJobPayload): void
  (event: 'cancel'): void
}>()

const form = reactive({
  name: '',
  copySqlOverride: true,
  copyFlinkDeploymentOverride: false,
  copyCronJobOverride: false
})

const isCdcYaml = computed(() => props.job?.jobType === 'cdc_yaml')
const primaryArtifactLabel = computed(() => (isCdcYaml.value ? 'pipeline.yaml' : 'Flink SQL'))
const showCronOption = computed(() => !isCdcYaml.value)
const hasSqlOverride = computed(() => Boolean(props.job?.sqlOverride?.trim()))
const hasFlinkDeploymentOverride = computed(() => Boolean(props.job?.flinkDeploymentOverride?.trim()))
const hasCronJobOverride = computed(() => Boolean(props.job?.cronJobOverride?.trim()))
const sourcePath = computed(() => {
  if (!props.job) return '-'
  if (props.job.sourceId === '__lakehouse__') {
    return `${props.job.sourceCatalog}.${props.job.sourceDatabase}.${props.job.sourceTable}`
  }
  return `${props.job.sourceDatabase}.${props.job.sourceTable}`
})
const targetPath = computed(() => (props.job ? `${props.job.targetDatabase}.${props.job.targetTable}` : '-'))

watch(
  () => [props.open, props.job?.id],
  () => {
    if (!props.open || !props.job) return
    form.name = `${props.job.name}_copy`
    form.copySqlOverride = hasSqlOverride.value
    form.copyFlinkDeploymentOverride = false
    form.copyCronJobOverride = false
  },
  { immediate: true }
)

function submit() {
  emit('submit', {
    name: form.name.trim(),
    copySqlOverride: form.copySqlOverride && hasSqlOverride.value,
    copyFlinkDeploymentOverride: form.copyFlinkDeploymentOverride && hasFlinkDeploymentOverride.value,
    copyCronJobOverride: showCronOption.value && form.copyCronJobOverride && hasCronJobOverride.value
  })
}
</script>

<style scoped>
.clone-form {
  display: grid;
  gap: 14px;
}

.clone-alert {
  margin-bottom: 2px;
}

.clone-summary {
  display: grid;
  gap: 8px;
  padding: 10px 12px;
  border: 1px solid rgba(148, 163, 184, 0.24);
  border-radius: 8px;
  background: #f8fafc;
}

.clone-summary div {
  display: grid;
  gap: 2px;
}

.clone-summary span,
.clone-section-title {
  color: #64748b;
  font-size: 12px;
}

.clone-summary strong {
  color: #0f172a;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 12px;
  overflow-wrap: anywhere;
}

.clone-section {
  display: grid;
  gap: 10px;
}

.clone-section :deep(.ant-checkbox-wrapper) {
  margin-inline-start: 0;
}

.clone-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  margin-top: 2px;
}
</style>
