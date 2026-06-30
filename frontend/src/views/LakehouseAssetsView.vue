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
    />

    <LakehouseAssetDetailDrawer :open="detailOpen" :loading="detailLoading" :asset="activeAsset" @close="closeAsset" />
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRoute } from 'vue-router'
import { api } from '../api/client'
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
