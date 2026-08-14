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
    />

    <LakehouseAssetDetailDrawer :open="detailOpen" :loading="detailLoading" :asset="activeAsset" @close="closeAsset" />
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '../api/client'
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
import type { LakehouseAssetOverview as LakehouseAssetOverviewData } from '../types/lakehouse-assets'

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
const LAKEHOUSE_ASSET_REFRESH_INTERVAL_MS = 30000
let assetSearchTimer: number | null = null
let assetRefreshTimer: number | null = null
let assetsRequestId = 0
let overviewRequestId = 0

const assetPageCount = computed(() => Math.max(1, Math.ceil(assetTotal.value / assetPageSize.value)))

onMounted(() => {
  void loadAssets()
  void loadOverview()
  startAssetRefresh()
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

function useLocalMock() {
  return String(route.query.mock ?? '') === '1'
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
