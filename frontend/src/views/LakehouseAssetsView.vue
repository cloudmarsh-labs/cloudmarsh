<template>
  <section class="admin-page">
    <div class="admin-toolbar">
      <div>
        <h3>湖仓资产</h3>
        <p class="muted">统一查看湖仓表、来源任务和基础质量信息。</p>
      </div>
      <span class="muted">详情与字段信息按需加载</span>
    </div>

    <LakehouseAssetOverview :overview="overview" :loading="overviewLoading" />

    <div v-if="errorText" class="notice-banner error">{{ errorText }}</div>

    <LakehouseAssetTable
      v-model:keyword="keyword"
      v-model:quality-filter="qualityFilter"
      v-model:source-mode-filter="sourceModeFilter"
      v-model:partition-filter="partitionFilter"
      v-model:sort-by="sortBy"
      :assets="assets"
      :loading="loading"
      :error-text="errorText"
      :page="assetPage"
      :page-size="assetPageSize"
      :total="assetTotal"
      :page-count="assetPageCount"
      @refresh="refreshAssets"
      @page="goAssetPage"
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
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api, type UsableSource } from '../api/client'
import LakehouseAccelerationConfigModal from '../components/lakehouse-assets/LakehouseAccelerationConfigModal.vue'
import LakehouseAssetDetailDrawer from '../components/lakehouse-assets/LakehouseAssetDetailDrawer.vue'
import LakehouseAssetOverview from '../components/lakehouse-assets/LakehouseAssetOverview.vue'
import LakehouseAssetTable from '../components/lakehouse-assets/LakehouseAssetTable.vue'
import {
  buildFallbackLakehouseAssetDetail,
  buildLocalMockLakehouseAssetDetail,
  buildLakehouseAssetSummaries,
  normalizeLakehouseAssetDetail,
  normalizeLakehouseAssetSummaries,
  type LakehouseAssetDetail,
  type LakehouseAssetQuality,
  type LakehouseAssetSummary
} from '../components/lakehouse-assets/lakehouseAssetPresentation'
import type { LakehouseAccelerationConfig } from '../components/lakehouse-assets/lakehouseAssetAcceleration'
import type { LakehouseAssetOverview as LakehouseAssetOverviewData } from '../types/lakehouse-assets'
import ToastStack from '../components/ToastStack.vue'

const route = useRoute()

const loading = ref(false)
const overviewLoading = ref(false)
const detailLoading = ref(false)
const detailOpen = ref(false)
const keyword = ref('')
const qualityFilter = ref<LakehouseAssetQuality | ''>('')
const sourceModeFilter = ref('')
const partitionFilter = ref('')
const sortBy = ref<'latest_write_desc' | 'latest_write_asc' | 'table_asc' | 'table_desc'>('latest_write_desc')
const errorText = ref('')
const assets = ref<LakehouseAssetSummary[]>([])
const overview = ref<LakehouseAssetOverviewData | null>(null)
const assetPage = ref(1)
const assetPageSize = ref(20)
const assetTotal = ref(0)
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
const LAKEHOUSE_ASSET_REFRESH_INTERVAL_MS = 30000
let assetSearchTimer: number | null = null
let assetRefreshTimer: number | null = null
let assetsRequestId = 0
let overviewRequestId = 0

const assetPageCount = computed(() => Math.max(1, Math.ceil(assetTotal.value / assetPageSize.value)))

onMounted(() => {
  void loadAssets()
  void loadOverview()
  void loadSources()
  startAssetRefresh()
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

async function loadAssets(forceRefresh = false, page = assetPage.value, options: { silent?: boolean } = {}) {
  const requestId = ++assetsRequestId
  if (!options.silent) {
    loading.value = true
  }
  errorText.value = ''
  try {
    const result = await api.listLakehouseAssets({
      keyword: keyword.value.trim() || undefined,
      quality: qualityFilter.value || undefined,
      sourceMode: sourceModeFilter.value || undefined,
      partition: partitionFilter.value || undefined,
      page,
      pageSize: assetPageSize.value,
      refresh: forceRefresh
    })
    if (requestId !== assetsRequestId) {
      return
    }
    assets.value = normalizeLakehouseAssetSummaries(result.items)
    assetTotal.value = result.total
    assetPage.value = result.page
    assetPageSize.value = result.pageSize
  } catch (error) {
    errorText.value = errorMessage(error, '湖仓资产加载失败')
    try {
      const [tables, jobs] = await Promise.all([api.listLakehouseCatalogTables(), api.listJobs()])
      assets.value = buildLakehouseAssetSummaries(tables, jobs)
      assetTotal.value = assets.value.length
      assetPage.value = 1
    } catch {
      assets.value = []
      assetTotal.value = 0
    }
  } finally {
    if (requestId === assetsRequestId && !options.silent) {
      loading.value = false
    }
  }
}

async function loadOverview(forceRefresh = false, options: { silent?: boolean } = {}) {
  const requestId = ++overviewRequestId
  if (!options.silent) {
    overviewLoading.value = true
  }
  try {
    const result = await api.getLakehouseAssetOverview(forceRefresh)
    if (requestId === overviewRequestId) {
      overview.value = result
    }
  } catch {
    if (requestId === overviewRequestId && !overview.value) {
      overview.value = null
    }
  } finally {
    if (requestId === overviewRequestId && !options.silent) {
      overviewLoading.value = false
    }
  }
}

function refreshAssets() {
  void Promise.all([
    loadAssets(true, assetPage.value),
    loadOverview(true)
  ])
}

async function goAssetPage(page: number, pageSize = assetPageSize.value) {
  assetPageSize.value = pageSize
  const targetPage = Math.min(Math.max(1, page), Math.max(1, Math.ceil(assetTotal.value / pageSize)))
  await loadAssets(false, targetPage)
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
    await loadAssets(true, assetPage.value)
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

watch([keyword, qualityFilter, sourceModeFilter, partitionFilter], () => {
  if (assetSearchTimer !== null) {
    window.clearTimeout(assetSearchTimer)
  }
  assetSearchTimer = window.setTimeout(() => {
    void loadAssets(false, 1)
  }, 250)
})

onBeforeUnmount(() => {
  if (assetSearchTimer !== null) {
    window.clearTimeout(assetSearchTimer)
  }
  stopAssetRefresh()
})

function startAssetRefresh() {
  if (typeof window === 'undefined') return
  stopAssetRefresh()
  assetRefreshTimer = window.setInterval(() => {
    if (document.hidden || loading.value) {
      return
    }
    void loadAssets(false, assetPage.value, { silent: true })
    void loadOverview(false, { silent: true })
  }, LAKEHOUSE_ASSET_REFRESH_INTERVAL_MS)
  document.addEventListener('visibilitychange', handleAssetVisibilityChange)
}

function stopAssetRefresh() {
  if (typeof window === 'undefined') return
  if (assetRefreshTimer !== null) {
    window.clearInterval(assetRefreshTimer)
    assetRefreshTimer = null
  }
  document.removeEventListener('visibilitychange', handleAssetVisibilityChange)
}

function handleAssetVisibilityChange() {
  if (document.hidden || loading.value) {
    return
  }
  void loadAssets(false, assetPage.value, { silent: true })
  void loadOverview(false, { silent: true })
}

function errorMessage(error: unknown, fallback: string) {
  if (error instanceof Error && error.message.trim()) {
    return error.message
  }
  return fallback
}

</script>
