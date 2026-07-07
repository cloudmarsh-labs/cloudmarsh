<template>
  <section class="admin-page">
    <div class="admin-toolbar">
      <div>
        <h3>湖仓资产</h3>
        <p class="muted">统一查看湖仓表、来源任务和基础质量信息。</p>
      </div>
      <span class="muted">详情与字段信息按需加载</span>
    </div>

    <div v-if="errorText" class="notice-banner error">{{ errorText }}</div>

    <LakehouseAssetTable
      v-model:keyword="keyword"
      v-model:quality-filter="qualityFilter"
      v-model:source-mode-filter="sourceModeFilter"
      v-model:partition-filter="partitionFilter"
      v-model:sort-by="sortBy"
      :assets="filteredAssets"
      :loading="loading"
      :error-text="errorText"
      @refresh="() => void loadAssets(true)"
      @view="openAsset"
      @configure-acceleration="openAcceleration"
    />

    <LakehouseAssetDetailDrawer :open="detailOpen" :loading="detailLoading" :asset="activeAsset" @close="closeAsset" />
    <LakehouseAccelerationConfigModal
      :open="accelerationOpen"
      :loading="accelerationLoading"
      :asset="accelerationAsset"
      :config="accelerationConfig"
      :preview="accelerationPreview"
      :recommended-config="accelerationRecommendedConfig"
      :status="accelerationStatus"
      :submitting="accelerationSubmitting"
      :target-source-options="clickHouseSourceOptions"
      title="配置加速"
      submit-label="保存配置"
      @close="closeAcceleration"
      @submit="submitAcceleration"
    />
    <ToastStack :items="toasts" @dismiss="dismissToast" />
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { api, type UsableSource } from '../api/client'
import LakehouseAccelerationConfigModal from '../components/lakehouse-assets/LakehouseAccelerationConfigModal.vue'
import LakehouseAssetDetailDrawer from '../components/lakehouse-assets/LakehouseAssetDetailDrawer.vue'
import LakehouseAssetTable from '../components/lakehouse-assets/LakehouseAssetTable.vue'
import {
  buildFallbackLakehouseAssetDetail,
  buildLocalMockLakehouseAssetDetail,
  buildLakehouseAssetSummaries,
  buildLocalMockLakehouseAssets,
  normalizeLakehouseAssetDetail,
  normalizeLakehouseAssetSummaries,
  type LakehouseAssetDetail,
  type LakehouseAssetSummary
} from '../components/lakehouse-assets/lakehouseAssetPresentation'
import type { LakehouseAccelerationConfig } from '../components/lakehouse-assets/lakehouseAssetAcceleration'
import ToastStack from '../components/ToastStack.vue'

const route = useRoute()

const loading = ref(false)
const detailLoading = ref(false)
const detailOpen = ref(false)
const keyword = ref('')
const qualityFilter = ref('')
const sourceModeFilter = ref('')
const partitionFilter = ref('')
const sortBy = ref<'latest_write_desc' | 'latest_write_asc' | 'table_asc' | 'table_desc'>('latest_write_desc')
const errorText = ref('')
const assets = ref<LakehouseAssetSummary[]>([])
const activeAsset = ref<LakehouseAssetDetail | null>(null)
const sources = ref<UsableSource[]>([])
const accelerationOpen = ref(false)
const accelerationLoading = ref(false)
const accelerationSubmitting = ref(false)
const accelerationAsset = ref<LakehouseAssetDetail | null>(null)
const accelerationJobId = ref('')
const accelerationConfig = ref<unknown | null>(null)
const accelerationRecommendedConfig = ref<unknown | null>(null)
const accelerationPreview = ref<unknown | null>(null)
const accelerationStatus = ref<unknown | null>(null)
const toasts = ref<Array<{ id: string; type: 'success' | 'error' | 'info'; title: string; text: string }>>([])

const filteredAssets = computed(() => {
  let items = [...assets.value]
  const query = keyword.value.trim().toLowerCase()
  if (query) {
    items = items.filter((asset) =>
      [asset.path, asset.catalog, asset.database, asset.table, asset.sourceName, asset.sourceModeLabel].some((value) =>
        value.toLowerCase().includes(query)
      )
    )
  }

  if (qualityFilter.value) {
    items = items.filter((asset) => asset.quality === qualityFilter.value)
  }

  if (sourceModeFilter.value) {
    items = items.filter((asset) => asset.sourceModeLabel === sourceModeFilter.value)
  }

  if (partitionFilter.value === 'partitioned') {
    items = items.filter(hasPartitionKeys)
  } else if (partitionFilter.value === 'unpartitioned') {
    items = items.filter((asset) => !hasPartitionKeys(asset))
  }

  items.sort((left, right) => compareAssets(left, right, sortBy.value))
  return items
})

onMounted(() => {
  void loadAssets()
  void loadSources()
})

const clickHouseSourceOptions = computed(() => {
  const items = useLocalMock()
    ? [
        { id: 'source-growth-clickhouse', name: 'lakehouse-ck-ha（湖仓内部对外加速 CK）', databaseName: 'business_data_agg' },
        { id: 'src-1778675310838730877', name: 'lakehouse-ck', databaseName: 'business_data_agg' }
      ]
    : sources.value.filter((source) => source.type === 'clickhouse')
  return items.map((source) => ({
    label: source.name,
    value: source.id,
    keywords: [source.name, source.id, source.databaseName]
  }))
})

async function loadAssets(forceRefresh = false) {
  loading.value = true
  errorText.value = ''
  try {
    if (useLocalMock()) {
      assets.value = buildLocalMockLakehouseAssets()
      return
    }

    assets.value = normalizeLakehouseAssetSummaries(
      await api.listLakehouseAssets({
        refresh: forceRefresh
      })
    )
  } catch (error) {
    errorText.value = errorMessage(error, '湖仓资产加载失败')
    try {
      const [tables, jobs] = await Promise.all([api.listLakehouseCatalogTables(), api.listJobs()])
      assets.value = buildLakehouseAssetSummaries(tables, jobs)
    } catch {
      assets.value = useLocalMock() ? buildLocalMockLakehouseAssets() : []
    }
  } finally {
    loading.value = false
  }
}

async function loadSources() {
  if (useLocalMock()) {
    return
  }
  try {
    sources.value = await api.listUsableSources()
  } catch {
    sources.value = []
  }
}

async function openAsset(asset: LakehouseAssetSummary) {
  detailOpen.value = true
  detailLoading.value = true
  activeAsset.value = buildFallbackLakehouseAssetDetail(asset)
  try {
    if (useLocalMock()) {
      activeAsset.value = buildLocalMockLakehouseAssetDetail(asset.id) ?? buildFallbackLakehouseAssetDetail(asset)
      return
    }

    activeAsset.value = normalizeLakehouseAssetDetail(await api.getLakehouseAsset(asset.id), asset)
  } catch (error) {
    errorText.value = errorMessage(error, '资产详情加载失败')
    activeAsset.value = buildFallbackLakehouseAssetDetail(asset)
  } finally {
    detailLoading.value = false
  }
}

function closeAsset() {
  detailOpen.value = false
  detailLoading.value = false
}

async function openAcceleration(asset: LakehouseAssetSummary) {
  accelerationOpen.value = true
  accelerationLoading.value = true
  accelerationSubmitting.value = false
  accelerationConfig.value = null
  accelerationRecommendedConfig.value = null
  accelerationPreview.value = null
  accelerationStatus.value = null
  accelerationAsset.value = buildFallbackLakehouseAssetDetail(asset)
  accelerationJobId.value = ''

  try {
    const detail = useLocalMock()
      ? buildLocalMockLakehouseAssetDetail(asset.id) ?? buildFallbackLakehouseAssetDetail(asset)
      : normalizeLakehouseAssetDetail(await api.getLakehouseAsset(asset.id), asset)
    const jobId = resolveAccelerationJobId(detail, asset)
    accelerationAsset.value = detail
    accelerationJobId.value = jobId

    if (useLocalMock() || !jobId) {
      return
    }

    const acceleration = await api.getJobAcceleration(jobId)
    accelerationConfig.value = acceleration.config
    accelerationRecommendedConfig.value = acceleration.recommendedConfig
    accelerationPreview.value = acceleration.preview
    accelerationStatus.value = acceleration.status ?? acceleration.runtime ?? null
  } catch (error) {
    accelerationOpen.value = false
    pushToast('error', '加载加速配置失败', errorMessage(error, '加载加速配置失败'))
  } finally {
    accelerationLoading.value = false
  }
}

function closeAcceleration() {
  if (accelerationSubmitting.value) {
    return
  }
  accelerationOpen.value = false
  accelerationLoading.value = false
}

async function submitAcceleration(config: LakehouseAccelerationConfig) {
  if (accelerationSubmitting.value) {
    return
  }
  if (config.enabled && !config.targetSourceId?.trim()) {
    pushToast('error', '配置未完成', '请选择 ClickHouse 数据源。')
    return
  }
  if (!accelerationAsset.value) {
    pushToast('error', '配置未完成', '当前资产信息尚未加载完成。')
    return
  }

  accelerationSubmitting.value = true
  try {
    if (useLocalMock()) {
      pushToast('success', '加速配置已保存', 'mock 模式已模拟保存配置。')
      accelerationOpen.value = false
      return
    }
    const detail = await api.updateLakehouseAssetAcceleration(accelerationAsset.value.id, config)

    accelerationJobId.value = detail.jobId
    accelerationConfig.value = detail.config
    accelerationRecommendedConfig.value = detail.recommendedConfig
    accelerationPreview.value = detail.preview
    accelerationStatus.value = detail.status ?? detail.runtime ?? null
    pushToast('success', '加速配置已保存', '湖仓资产的加速配置已更新。')
    accelerationOpen.value = false
    await loadAssets(true)
  } catch (error) {
    pushToast('error', '保存加速配置失败', errorMessage(error, '保存加速配置失败'))
  } finally {
    accelerationSubmitting.value = false
  }
}

function useLocalMock() {
  return String(route.query.mock ?? '') === '1'
}

function resolveAccelerationJobId(detail: LakehouseAssetDetail, summary: LakehouseAssetSummary) {
  return detail.acceleration?.jobId ||
    summary.acceleration?.jobId ||
    ''
}

function pushToast(type: 'success' | 'error' | 'info', title: string, text: string) {
  const id = `${Date.now()}-${Math.random().toString(16).slice(2, 8)}`
  toasts.value = [...toasts.value, { id, type, title, text }]
  window.setTimeout(() => dismissToast(id), 3200)
}

function dismissToast(id: string) {
  toasts.value = toasts.value.filter((item) => item.id !== id)
}

function errorMessage(error: unknown, fallback: string) {
  if (error instanceof Error && error.message.trim()) {
    return error.message
  }
  return fallback
}

function hasPartitionKeys(asset: LakehouseAssetSummary) {
  if ((asset.partitionKeys?.length ?? 0) > 0) {
    return true
  }
  const value = asset.partitionDisplay.trim()
  return Boolean(value) && !['未配置', '未分区', '未知', 'unknown'].includes(value.toLowerCase())
}

function compareAssets(
  left: LakehouseAssetSummary,
  right: LakehouseAssetSummary,
  mode: 'latest_write_desc' | 'latest_write_asc' | 'table_asc' | 'table_desc'
) {
  if (mode === 'table_asc') {
    return left.path.localeCompare(right.path)
  }
  if (mode === 'table_desc') {
    return right.path.localeCompare(left.path)
  }

  const leftTime = parseAssetTime(left.latestWriteAt)
  const rightTime = parseAssetTime(right.latestWriteAt)
  if (mode === 'latest_write_asc') {
    return leftTime - rightTime || left.path.localeCompare(right.path)
  }
  return rightTime - leftTime || left.path.localeCompare(right.path)
}

function parseAssetTime(value?: string) {
  if (!value) {
    return 0
  }
  const timestamp = new Date(value).getTime()
  return Number.isNaN(timestamp) ? 0 : timestamp
}
</script>
