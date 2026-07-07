<template>
  <component
    :is="drawerMode ? 'a-drawer' : 'a-modal'"
    class="lakehouse-asset-acceleration-modal"
    :closable="!(props.submitting ?? false)"
    destroy-on-close
    :footer="drawerMode ? undefined : null"
    :keyboard="!(props.submitting ?? false)"
    :mask-closable="false"
    :open="open"
    :placement="drawerMode ? 'right' : undefined"
    :title="title || '任务加速'"
    :width="drawerMode ? 720 : 760"
    :centered="drawerMode ? undefined : true"
    @close="$emit('close')"
    @cancel="$emit('close')"
  >
    <div v-if="props.loading" class="lakehouse-asset-acceleration-loading">
      <a-spin />
    </div>
    <div v-else-if="draftConfig && resolvedPreview" class="lakehouse-asset-acceleration-simple">
      <section class="lakehouse-asset-acceleration-config-section">
        <div class="lakehouse-asset-acceleration-simple-head">
          <div>
            <h3>{{ props.asset?.path }}</h3>
            <p>{{ resolvedPreview.targetDatabase }}.{{ resolvedPreview.targetTable }}</p>
          </div>
          <span class="lakehouse-asset-acceleration-pill" :class="draftConfig.enabled ? 'is-enabled' : 'is-disabled'">
            {{ draftConfig.enabled ? '已开启' : '未开启' }}
          </span>
        </div>

        <a-form class="lakehouse-asset-acceleration-form" :model="draftConfig" layout="vertical">
          <a-form-item label="启用加速">
            <a-switch v-model:checked="draftConfig.enabled" :disabled="formDisabled" />
          </a-form-item>

          <div class="lakehouse-asset-acceleration-grid">
            <a-form-item label="CK 数据源">
              <a-select
                v-model:value="draftConfig.targetSourceId"
                :disabled="formDisabled"
                :options="resolvedTargetSourceOptions"
                placeholder="选择 ClickHouse 数据源"
              />
            </a-form-item>

            <a-form-item label="引擎模式">
              <a-select v-model:value="draftConfig.engineMode" :disabled="formDisabled" :options="engineModeOptions" />
            </a-form-item>

            <a-form-item v-if="draftConfig.engineMode === 'replacing_merge_tree'" label="版本字段">
              <a-select
                v-model:value="draftConfig.versionField"
                allow-clear
                :disabled="formDisabled"
                :options="fieldOptions"
                placeholder="选择最新版本判断字段"
              />
            </a-form-item>

            <a-form-item label="启用分区">
              <a-switch v-model:checked="draftConfig.partitionEnabled" :disabled="formDisabled" />
            </a-form-item>

            <a-form-item v-if="draftConfig.partitionEnabled" class="lakehouse-asset-acceleration-grid-wide" label="分区表达式">
              <a-input
                v-model:value="draftConfig.partitionExpression"
                :disabled="formDisabled"
                :placeholder="partitionExpressionPlaceholder"
              />
            </a-form-item>

            <a-form-item label="数据保留天数">
              <a-input-number
                v-model:value="draftConfig.ttlDays"
                class="lakehouse-asset-acceleration-number"
                :disabled="formDisabled"
                :min="0"
                :max="3650"
              />
            </a-form-item>
          </div>
        </a-form>
      </section>

      <section v-if="showPreviewSummary" class="lakehouse-asset-acceleration-config-section">
        <div class="lakehouse-asset-acceleration-summary">
          <span>预览</span>
          <strong>{{ resolvedPreview.engineLabel }} · ORDER BY {{ resolvedPreview.orderByLabel || 'tuple()' }}</strong>
          <em>{{ resolvedPreview.partitionByLabel }} · {{ resolvedPreview.ttlLabel }}</em>
          <em v-if="accelerationDeploymentName">FlinkDeployment：{{ accelerationDeploymentName }}</em>
        </div>
      </section>

      <section v-if="accelerationOverview?.enabled" class="lakehouse-asset-acceleration-config-section">
        <div class="lakehouse-asset-acceleration-runtime-strip">
          <span class="lakehouse-asset-acceleration-pill" :class="pillClass(accelerationOverview.status)">
            {{ accelerationOverview.statusLabel || '-' }}
          </span>
          <span>在线版本 <strong>{{ accelerationOverview.onlineVersion || '-' }}</strong></span>
          <span>切换时间 <strong>{{ formatDateTime(accelerationOverview.onlineSwitchedAt) }}</strong></span>
          <span>资源 <strong>{{ accelerationOverview.deploymentName || accelerationDeploymentName || '-' }}</strong></span>
          <span>snapshot <strong>{{ accelerationOverview.lastSnapshotId || '-' }}</strong></span>
        </div>

        <a-tabs
          v-model:active-key="runtimeActiveTab"
          size="small"
          class="lakehouse-asset-acceleration-runtime-tabs"
        >
          <a-tab-pane key="overview" tab="运行概况">
            <div class="lakehouse-asset-acceleration-runtime-kv">
              <div class="lakehouse-asset-acceleration-runtime-kv-row">
                <span>当前在线表</span>
                <strong>{{ accelerationOverview.onlineDistributedTable || '-' }}</strong>
              </div>
              <div class="lakehouse-asset-acceleration-runtime-kv-row">
                <span>当前本地表</span>
                <strong>{{ accelerationOverview.onlineLocalTable || '-' }}</strong>
              </div>
              <div class="lakehouse-asset-acceleration-runtime-kv-row">
                <span>上一版本</span>
                <strong>{{ accelerationOverview.previousVersion || '-' }}</strong>
              </div>
              <div class="lakehouse-asset-acceleration-runtime-kv-row">
                <span>引擎模式</span>
                <strong>{{ resolvedPreview.engineLabel }}</strong>
              </div>
            </div>
          </a-tab-pane>

          <a-tab-pane :key="'versions'" :tab="`版本记录 ${accelerationOverview.versions?.length ?? 0}`">
            <a-table
              size="small"
              class="lakehouse-asset-acceleration-runtime-table"
              :columns="versionColumns"
              :data-source="accelerationOverview.versions ?? []"
              :pagination="false"
              :locale="{ emptyText: '暂无版本记录' }"
              row-key="id"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'status'">
                  <span class="lakehouse-asset-acceleration-pill" :class="pillClass(record.statusTone)">
                    {{ record.statusLabel }}
                  </span>
                </template>
                <template v-else-if="column.key === 'distributedTable'">
                  <span class="lakehouse-asset-acceleration-runtime-cell lakehouse-asset-acceleration-runtime-cell-mono">
                    {{ record.distributedTable || '-' }}
                  </span>
                </template>
                <template v-else-if="column.key === 'switchedAt'">
                  {{ formatDateTime(record.switchedAt) }}
                </template>
              </template>
            </a-table>
          </a-tab-pane>

          <a-tab-pane :key="'builds'" :tab="`构建记录 ${accelerationOverview.buildHistory?.length ?? 0}`">
            <a-table
              size="small"
              class="lakehouse-asset-acceleration-runtime-table"
              :columns="buildColumns"
              :data-source="accelerationOverview.buildHistory ?? []"
              :pagination="false"
              :locale="{ emptyText: '暂无构建记录' }"
              row-key="id"
            >
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'status'">
                  <span class="lakehouse-asset-acceleration-pill" :class="pillClass(record.statusTone)">
                    {{ record.statusLabel }}
                  </span>
                </template>
                <template v-else-if="column.key === 'snapshotId'">
                  <span class="lakehouse-asset-acceleration-runtime-cell lakehouse-asset-acceleration-runtime-cell-mono">
                    {{ record.snapshotId || '-' }}
                  </span>
                </template>
                <template v-else-if="column.key === 'finishedAt'">
                  {{ formatDateTime(record.finishedAt || record.startedAt) }}
                </template>
              </template>
            </a-table>
          </a-tab-pane>
        </a-tabs>
      </section>

      <section v-if="showArtifactEditor && artifact" class="lakehouse-asset-acceleration-config-section">
        <ArtifactViewer
          ref="artifactViewerRef"
          :artifact="artifact"
          :editable="true"
          :saving="artifactSaving"
          primary-label="config.yaml"
          :show-cron="false"
          :show-actions="false"
          @change="(nextArtifact) => $emit('change-artifact', nextArtifact)"
        />
      </section>

      <div class="lakehouse-asset-acceleration-actions">
        <a-button v-if="showRestoreRecommended" html-type="button" :disabled="formDisabled" @click="restoreRecommended">恢复推荐</a-button>
        <a-space>
          <a-button html-type="button" :disabled="props.submitting ?? false" @click="$emit('close')">取消</a-button>
          <a-button type="primary" html-type="button" :loading="props.submitting ?? false" @click="applyConfig">
            {{ submitButtonLabel }}
          </a-button>
        </a-space>
      </div>
    </div>
  </component>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { TableColumnsType } from 'ant-design-vue'
import ArtifactViewer from '../ArtifactViewer.vue'
import type { LakehouseAssetAccelerationBuild, LakehouseAssetAccelerationVersion, LakehouseAssetDetail } from './lakehouseAssetPresentation'
import type { ArtifactPreview } from '../../types/domain'
import {
  buildLakehouseAccelerationConfig,
  buildLakehouseAccelerationPreview,
  cloneLakehouseAccelerationConfig,
  lakehouseAccelerationEngineModeLabel,
  type LakehouseAccelerationConfig
} from './lakehouseAssetAcceleration'

const props = defineProps<{
  open: boolean
  loading?: boolean
  asset: LakehouseAssetDetail | null
  title?: string
  config?: unknown | null
  preview?: unknown | null
  recommendedConfig?: unknown | null
  status?: unknown | null
  artifact?: ArtifactPreview | null
  artifactSaving?: boolean
  presentation?: 'modal' | 'drawer'
  showPreviewSummary?: boolean
  showArtifactEditor?: boolean
  showRestoreRecommended?: boolean
  targetSourceOptions?: Array<{ label: string; value: string; keywords?: string[] }>
  submitting?: boolean
  submitLabel?: string
  autoCloseOnSubmit?: boolean
}>()

const emit = defineEmits<{
  (event: 'close'): void
  (event: 'submit', config: LakehouseAccelerationConfig): void
  (event: 'change', config: LakehouseAccelerationConfig): void
  (event: 'change-artifact', artifact: ArtifactPreview): void
}>()

const draftConfig = ref<LakehouseAccelerationConfig | null>(null)
const artifactViewerRef = ref<{ flush: () => void } | null>(null)
const runtimeActiveTab = ref('overview')
const drawerMode = computed(() => props.presentation === 'drawer')
const showPreviewSummary = computed(() => props.showPreviewSummary !== false)
const showArtifactEditor = computed(() => props.showArtifactEditor === true)
const showRestoreRecommended = computed(() => props.showRestoreRecommended !== false)

const engineModeOptions = [
  { label: lakehouseAccelerationEngineModeLabel('merge_tree'), value: 'merge_tree' },
  { label: lakehouseAccelerationEngineModeLabel('replacing_merge_tree'), value: 'replacing_merge_tree' }
]

const resolvedBaseConfig = computed(() => {
  if (!props.asset) {
    return null
  }
  return buildLakehouseAccelerationConfig(props.asset, {
    source: props.config ?? props.asset.acceleration
  })
})

const fieldOptions = computed(() => {
  if (!props.asset) {
    return []
  }
  return props.asset.fields.length
    ? props.asset.fields.map((field) => ({ label: `${field.name} (${field.type})`, value: field.name }))
    : [
        { label: 'id (bigint)', value: 'id' },
        { label: 'updated_at (timestamp)', value: 'updated_at' }
      ]
})

const resolvedTargetSourceOptions = computed(() => {
  const options = props.targetSourceOptions ?? []
  const current = draftConfig.value?.targetSourceId?.trim()
  if (!current || options.some((option) => option.value === current)) {
    return options
  }
  return [...options, { label: current, value: current }]
})

const formDisabled = computed(() => Boolean(props.loading || props.submitting))

const resolvedPreview = computed(() => {
  if (!props.asset || !draftConfig.value) {
    return null
  }
  return buildLakehouseAccelerationPreview(props.asset, draftConfig.value, props.preview ?? props.asset.acceleration, {
    preferSourceArtifacts: false,
    preferSourceDynamicFields: false
  })
})

const partitionExpressionPlaceholder = computed(() => {
  if (!draftConfig.value?.versionField) {
    return '例如：toYYYYMMDD(updated_at)'
  }
  return `例如：toYYYYMMDD(${draftConfig.value.versionField})`
})

const submitButtonLabel = computed(() => props.submitLabel || '保存配置')

const accelerationDeploymentName = computed(() => {
  return resolvedPreview.value?.resources?.flinkDeploymentName?.trim() || ''
})

const accelerationOverview = computed(() => props.asset?.acceleration ?? null)

const versionColumns: TableColumnsType<LakehouseAssetAccelerationVersion> = [
  { title: '版本', key: 'label', dataIndex: 'label', width: 136 },
  { title: '状态', key: 'status', width: 96 },
  { title: '在线表', key: 'distributedTable', dataIndex: 'distributedTable' },
  { title: '切换时间', key: 'switchedAt', width: 168 }
]

const buildColumns: TableColumnsType<LakehouseAssetAccelerationBuild> = [
  { title: '构建', key: 'label', dataIndex: 'label', width: 150 },
  { title: '状态', key: 'status', width: 96 },
  { title: '版本', key: 'versionId', dataIndex: 'versionId', width: 110 },
  { title: 'Rows', key: 'rowsDisplay', dataIndex: 'rowsDisplay', width: 92 },
  { title: '完成时间', key: 'finishedAt', width: 168 },
  { title: 'Snapshot', key: 'snapshotId', dataIndex: 'snapshotId' }
]

watch(
  () => [resolvedBaseConfig.value, props.open] as const,
  ([config, open]) => {
    if (!config || !open) {
      return
    }
    draftConfig.value = cloneLakehouseAccelerationConfig(config)
  },
  { immediate: true }
)

watch(
  draftConfig,
  (value) => {
    if (!value || !props.open) {
      return
    }
    emit('change', cloneLakehouseAccelerationConfig(value))
  },
  { deep: true }
)

function restoreRecommended() {
  if (!props.asset) {
    return
  }
  draftConfig.value = buildLakehouseAccelerationConfig(props.asset, {
    ignorePersisted: true,
    source: props.recommendedConfig
  })
}

function applyConfig() {
  if (!draftConfig.value || props.submitting) {
    return
  }
  artifactViewerRef.value?.flush()
  const saved = cloneLakehouseAccelerationConfig(draftConfig.value)
  emit('submit', saved)
}

function formatDateTime(value?: string) {
  if (!value) return '-'
  const timestamp = new Date(value).getTime()
  if (Number.isNaN(timestamp)) return value
  return new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false
  }).format(new Date(timestamp))
}

function pillClass(tone?: string) {
  if (tone === 'healthy') return 'is-healthy'
  if (tone === 'observing') return 'is-observing'
  if (tone === 'error') return 'is-error'
  return 'is-disabled'
}

</script>

<style scoped>
.lakehouse-asset-acceleration-config-section {
  border-bottom: 1px solid #e2e8f0;
  padding-bottom: 18px;
}

.lakehouse-asset-acceleration-loading {
  min-height: 280px;
  display: flex;
  align-items: center;
  justify-content: center;
}

.lakehouse-asset-acceleration-simple {
  display: grid;
  gap: 16px;
}

.lakehouse-asset-acceleration-simple-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 14px;
}

.lakehouse-asset-acceleration-simple-head h3 {
  margin: 0;
  color: #0f172a;
  font-size: 15px;
  line-height: 1.45;
}

.lakehouse-asset-acceleration-simple-head p {
  margin: 4px 0 0;
  color: #64748b;
  font-size: 12px;
}

.lakehouse-asset-acceleration-summary {
  display: grid;
  gap: 4px;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  padding: 12px 14px;
  background: #f8fafc;
}

.lakehouse-asset-acceleration-summary span {
  color: #64748b;
  font-size: 12px;
}

.lakehouse-asset-acceleration-summary strong {
  color: #0f172a;
  font-size: 13px;
  font-weight: 700;
  line-height: 1.45;
}

.lakehouse-asset-acceleration-summary em {
  color: #475569;
  font-size: 12px;
  font-style: normal;
  line-height: 1.45;
}

.lakehouse-asset-acceleration-summary-plain {
  margin-bottom: 12px;
}

.lakehouse-asset-acceleration-runtime-strip {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 14px;
  align-items: center;
  margin-bottom: 12px;
}

.lakehouse-asset-acceleration-runtime-strip span {
  color: #64748b;
  font-size: 12px;
}

.lakehouse-asset-acceleration-runtime-strip strong {
  color: #0f172a;
  font-size: 12px;
}

.lakehouse-asset-acceleration-runtime-tabs {
  margin-top: 2px;
}

.lakehouse-asset-acceleration-runtime-kv {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 18px;
}

.lakehouse-asset-acceleration-runtime-kv-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  min-height: 36px;
  border-bottom: 1px solid #eef2f7;
}

.lakehouse-asset-acceleration-runtime-kv-row span {
  color: #64748b;
  font-size: 12px;
}

.lakehouse-asset-acceleration-runtime-kv-row strong {
  color: #0f172a;
  font-size: 12px;
  text-align: right;
}

.lakehouse-asset-acceleration-runtime-table :deep(.ant-table) {
  background: transparent;
  table-layout: fixed;
}

.lakehouse-asset-acceleration-runtime-table :deep(.ant-table-container) {
  overflow-x: auto;
}

.lakehouse-asset-acceleration-runtime-table :deep(.ant-table-thead > tr > th) {
  color: #64748b;
  font-size: 12px;
  font-weight: 500;
  background: #f8fafc;
}

.lakehouse-asset-acceleration-runtime-table :deep(.ant-table-tbody > tr > td) {
  font-size: 12px;
  vertical-align: top;
  word-break: break-word;
}

.lakehouse-asset-acceleration-runtime-cell {
  display: inline-block;
  min-width: 0;
  max-width: 100%;
  white-space: normal;
  word-break: break-word;
}

.lakehouse-asset-acceleration-runtime-cell-mono {
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 11px;
}

.lakehouse-asset-acceleration-config-section:last-of-type {
  border-bottom: 0;
  padding-bottom: 0;
}

.lakehouse-asset-acceleration-config-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  margin-bottom: 14px;
}

.lakehouse-asset-acceleration-config-head h3 {
  margin: 0;
  color: #0f172a;
  font-size: 14px;
  line-height: 1.45;
}

.lakehouse-asset-acceleration-config-head p,
.lakehouse-asset-acceleration-toggle p {
  margin: 4px 0 0;
  color: #64748b;
  font-size: 12px;
}

.lakehouse-asset-acceleration-status-pills {
  display: inline-flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  justify-content: flex-end;
}

.lakehouse-asset-acceleration-pill {
  display: inline-flex;
  align-items: center;
  border-radius: 999px;
  padding: 2px 10px;
  font-size: 11px;
  font-weight: 600;
}

.lakehouse-asset-acceleration-pill.is-enabled,
.lakehouse-asset-acceleration-pill.is-healthy {
  background: rgba(34, 197, 94, 0.12);
  color: #15803d;
}

.lakehouse-asset-acceleration-pill.is-observing {
  background: rgba(245, 158, 11, 0.14);
  color: #b45309;
}

.lakehouse-asset-acceleration-pill.is-error {
  background: rgba(239, 68, 68, 0.12);
  color: #b91c1c;
}

.lakehouse-asset-acceleration-pill.is-disabled {
  background: rgba(148, 163, 184, 0.16);
  color: #475569;
}

.lakehouse-asset-acceleration-toggle {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 12px 14px;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #f8fafc;
}

.lakehouse-asset-acceleration-toggle strong,
.lakehouse-asset-acceleration-preview-grid strong,
.lakehouse-asset-acceleration-policy strong,
.lakehouse-asset-acceleration-run-item strong {
  color: #0f172a;
}

.lakehouse-asset-acceleration-form {
  width: 100%;
}

.lakehouse-asset-acceleration-readonly {
  margin-top: 6px;
}

.lakehouse-asset-acceleration-grid,
.lakehouse-asset-acceleration-preview-grid,
.lakehouse-asset-acceleration-run-meta {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px 16px;
}

.lakehouse-asset-acceleration-grid-wide {
  grid-column: 1 / -1;
}

.lakehouse-asset-acceleration-preview-grid span,
.lakehouse-asset-acceleration-policy span,
.lakehouse-asset-acceleration-run-meta span {
  display: block;
  margin-bottom: 4px;
  color: #64748b;
  font-size: 11px;
}

.lakehouse-asset-acceleration-field-help {
  margin: 6px 0 0;
  color: #64748b;
  font-size: 12px;
  line-height: 1.5;
}

.lakehouse-asset-acceleration-number {
  width: 100%;
}

.lakehouse-asset-acceleration-policies {
  display: grid;
  gap: 10px;
  margin-top: 12px;
}

.lakehouse-asset-acceleration-policies-modal {
  margin: 14px 0 0;
}

.lakehouse-asset-acceleration-policy,
.lakehouse-asset-acceleration-run-item {
  padding-bottom: 10px;
  border-bottom: 1px solid #eef2f7;
}

.lakehouse-asset-acceleration-policy:last-child,
.lakehouse-asset-acceleration-run-item:last-child {
  padding-bottom: 0;
  border-bottom: 0;
}

.lakehouse-asset-acceleration-run-list {
  display: grid;
  gap: 10px;
  margin-top: 14px;
}

.lakehouse-asset-acceleration-run-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 8px;
}

.lakehouse-asset-acceleration-actions {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

@media (max-width: 900px) {
  .lakehouse-asset-acceleration-grid,
  .lakehouse-asset-acceleration-preview-grid,
  .lakehouse-asset-acceleration-run-meta,
  .lakehouse-asset-acceleration-runtime-kv {
    grid-template-columns: 1fr;
  }

  .lakehouse-asset-acceleration-actions,
  .lakehouse-asset-acceleration-toggle,
  .lakehouse-asset-acceleration-config-head,
  .lakehouse-asset-acceleration-run-head {
    align-items: flex-start;
    flex-direction: column;
  }

  .lakehouse-asset-acceleration-status-pills {
    justify-content: flex-start;
  }
}
</style>
