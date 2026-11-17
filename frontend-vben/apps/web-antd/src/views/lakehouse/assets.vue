<script lang="ts" setup>
import { computed, markRaw, onBeforeUnmount, onMounted, ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Button, Card, Descriptions, Space, Tag, message } from 'ant-design-vue';
import {
  DatabaseOutlined,
  RiseOutlined,
  TableOutlined,
  WarningOutlined,
} from '@ant-design/icons-vue';

import {
  api,
  encodeLakehouseAssetId,
  type LakehouseAssetDetail,
  type LakehouseAssetOverview,
  type LakehouseAssetQuality,
  type LakehouseAssetSummary,
} from '#/lakehouse-api';

const loading = ref(false);
const overviewLoading = ref(false);
const detailLoading = ref(false);
const error = ref('');
const keyword = ref('');
const quality = ref<LakehouseAssetQuality | undefined>();
const sourceMode = ref<string | undefined>();
const partition = ref<string | undefined>();
const assets = ref<LakehouseAssetSummary[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const overview = ref<LakehouseAssetOverview | null>(null);
const detailOpen = ref(false);
const detail = ref<LakehouseAssetDetail | null>(null);
const detailError = ref('');
let loadSeq = 0;
let refreshTimer: number | null = null;

const pageCount = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)));

function formatCount(value?: number) {
  const count = Number(value ?? 0);
  if (count >= 100_000_000) return `${(count / 100_000_000).toFixed(2)}亿`;
  if (count >= 10_000) return `${(count / 10_000).toFixed(2)}万`;
  return count.toLocaleString('zh-CN');
}

const overviewCards = computed(() => {
  const increment = Number(overview.value?.todayIncrement ?? 0);
  return [
    {
      icon: markRaw(DatabaseOutlined),
      label: '总记录数',
      note: '所有湖仓表累计行数',
      tone: 'bg-sky-500/10 text-sky-500',
      value: formatCount(overview.value?.totalRows),
    },
    {
      icon: markRaw(TableOutlined),
      label: '表数量',
      note: '已纳入资产目录的表',
      tone: 'bg-emerald-500/10 text-emerald-500',
      value: formatCount(overview.value?.tableCount),
    },
    {
      icon: markRaw(RiseOutlined),
      label: '今日增量',
      note: '今日新增记录数',
      tone: 'bg-amber-500/10 text-amber-500',
      value: `${increment > 0 ? '+' : ''}${formatCount(increment)}`,
    },
    {
      icon: markRaw(WarningOutlined),
      label: '异常表数量',
      note: '需要关注的质量异常',
      tone: 'bg-rose-500/10 text-rose-500',
      value: formatCount(overview.value?.errorTableCount),
    },
  ];
});

const columns = [
  { title: '表', key: 'table', width: 260 },
  { title: '来源', key: 'source', width: 280 },
  { title: '最新写入', key: 'latestWrite', width: 150 },
  { title: '行数', key: 'rows', width: 120 },
  { title: '大小', key: 'size', width: 120 },
  { title: '分区', key: 'partition', width: 120 },
  { title: '质量', key: 'quality', width: 100 },
  { title: '操作', key: 'actions', width: 90, fixed: 'right' as const },
];

async function loadOverview(refresh = false) {
  overviewLoading.value = true;
  try {
    overview.value = await api.getLakehouseAssetOverview(refresh);
  } catch (cause) {
    if (!overview.value) {
      message.error(cause instanceof Error ? cause.message : '资产概览加载失败');
    }
  } finally {
    overviewLoading.value = false;
  }
}

async function loadAssets(nextPage = page.value, refresh = false) {
  const seq = ++loadSeq;
  loading.value = true;
  error.value = '';
  try {
    const result = await api.getLakehouseAssets({
      keyword: keyword.value,
      quality: quality.value,
      sourceMode: sourceMode.value,
      partition: partition.value,
      page: nextPage,
      pageSize: pageSize.value,
      refresh,
    });
    if (seq !== loadSeq) return;
    assets.value = (result.items ?? []).map(normalizeAssetSummary);
    total.value = Number(result.total ?? 0);
    page.value = Number(result.page ?? nextPage);
    pageSize.value = Number(result.pageSize ?? pageSize.value);
  } catch (cause) {
    if (seq !== loadSeq) return;
    error.value = cause instanceof Error ? cause.message : '湖仓资产加载失败';
    // 保留上一份成功结果，避免单个资产接口抖动把整张资产表渲染成空白。
    if (!assets.value.length) message.error(error.value);
  } finally {
    loading.value = false;
  }
}

function normalizeAssetSummary(asset: LakehouseAssetSummary): LakehouseAssetSummary {
  const catalog = String(asset.catalog ?? 'lakehouse');
  const database = String(asset.database ?? 'unknown');
  const table = String(asset.table ?? 'unknown');
  const path = String(asset.path ?? `${database}.${table}`);
  return {
    ...asset,
    id: String(asset.id ?? `${catalog}.${database}.${table}`),
    catalog,
    database,
    table,
    path,
    sourceName: String(asset.sourceName ?? '未关联任务'),
    sourceModeLabel: String(asset.sourceModeLabel ?? '待补充'),
    latestWriteDisplay: String(asset.latestWriteDisplay ?? '未知'),
    rowCountDisplay: String(asset.rowCountDisplay ?? '未知'),
    sizeDisplay: String(asset.sizeDisplay ?? '未知'),
    partitionKeys: Array.isArray(asset.partitionKeys) ? asset.partitionKeys : [],
    partitionDisplay: String(asset.partitionDisplay ?? '未配置'),
    quality: asset.quality ?? 'unknown',
    qualityLabel: String(asset.qualityLabel ?? qualityLabel(asset.quality)),
    relatedTasks: Array.isArray(asset.relatedTasks) ? asset.relatedTasks : [],
  };
}

function applyFilters() {
  page.value = 1;
  void loadAssets(1);
}

function handlePageChange(nextPage: number, nextPageSize: number) {
  pageSize.value = nextPageSize;
  void loadAssets(nextPage);
}

async function openDetail(asset: LakehouseAssetSummary) {
  detailOpen.value = true;
  detailLoading.value = true;
  detailError.value = '';
  detail.value = buildFallbackDetail(asset);
  const assetIds = Array.from(
    new Set(
      [asset.id, encodeLakehouseAssetId(asset.catalog, asset.database, asset.table)]
        .map((value) => value.trim())
        .filter(Boolean),
    ),
  );
  let lastCause: unknown;
  try {
    for (const assetId of assetIds) {
      try {
        const loaded = await api.getLakehouseAsset(assetId);
        if (loaded) {
          detail.value = loaded;
          return;
        }
      } catch (cause) {
        lastCause = cause;
      }
    }
    detailError.value = lastCause instanceof Error ? lastCause.message : '资产实时详情加载失败';
    message.warning('资产实时详情暂不可用，已展示列表摘要');
  } finally {
    detailLoading.value = false;
  }
}

function closeDetail() {
  detailOpen.value = false;
  detail.value = null;
  detailError.value = '';
}

function buildFallbackDetail(asset: LakehouseAssetSummary): LakehouseAssetDetail {
  return {
    ...asset,
    owner: '数据平台',
    domain: asset.database,
    description: '围绕湖仓表的生产状态、来源任务和基础质量信息。',
    checks: [
      {
        key: 'task-status',
        label: '任务状态',
        value: asset.qualityLabel,
        level: asset.quality,
        updatedAt: asset.latestWriteAt,
      },
      {
        key: 'latest-write',
        label: '写入新鲜度',
        value: asset.latestWriteDisplay,
        level: asset.quality === 'error' ? 'observing' : 'healthy',
        updatedAt: asset.latestWriteAt,
      },
      {
        key: 'partition',
        label: '分区配置',
        value: asset.partitionDisplay,
        level: asset.partitionDisplay === '未配置' ? 'observing' : 'healthy',
        updatedAt: asset.latestWriteAt,
      },
    ],
    fields: [],
  };
}

function refreshAll() {
  void Promise.all([loadOverview(true), loadAssets(page.value, true)]);
}

function qualityColor(value?: LakehouseAssetQuality) {
  return { healthy: 'green', observing: 'orange', error: 'red', unknown: 'default' }[value ?? 'unknown'];
}

function qualityLabel(value?: LakehouseAssetQuality) {
  return { healthy: '正常', observing: '观察中', error: '异常', unknown: '未知' }[value ?? 'unknown'];
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '暂无记录';
}

onMounted(() => {
  void loadOverview();
  void loadAssets();
  refreshTimer = window.setInterval(() => {
    if (!document.hidden) void Promise.all([loadOverview(true), loadAssets(page.value, true)]);
  }, 30_000);
  document.addEventListener('visibilitychange', handleVisibilityChange);
});

function handleVisibilityChange() {
  if (!document.hidden) void Promise.all([loadOverview(true), loadAssets(page.value, true)]);
}

onBeforeUnmount(() => {
  if (refreshTimer !== null) window.clearInterval(refreshTimer);
  document.removeEventListener('visibilitychange', handleVisibilityChange);
});
</script>

<template>
  <Page title="湖仓资产">
    <template #extra>
      <Space>
        <Button :loading="loading || overviewLoading" @click="refreshAll">刷新</Button>
      </Space>
    </template>

    <div class="mb-5 grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-4">
      <Card v-for="item in overviewCards" :key="item.label">
        <a-spin :spinning="overviewLoading">
          <div class="flex items-start justify-between gap-3">
            <div>
              <div class="text-muted-foreground text-sm">{{ item.label }}</div>
              <div class="mt-2 text-2xl font-semibold">{{ item.value }}</div>
              <div class="text-muted-foreground mt-1 text-xs">{{ item.note }}</div>
            </div>
            <span
              class="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg text-base"
              :class="item.tone"
            >
              <component :is="item.icon" />
            </span>
          </div>
        </a-spin>
      </Card>
    </div>

    <Card :bordered="false">
      <div class="mb-3 flex items-center justify-between">
        <div class="flex items-center gap-2">
          <span class="text-base font-medium">资产列表</span>
          <Tag color="blue">{{ total }} 张表</Tag>
        </div>
      </div>
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
        <Space wrap>
          <a-input-search
            v-model:value="keyword"
            allow-clear
            placeholder="搜索表名 / 库名 / 来源任务"
            style="width: 280px"
            @search="applyFilters"
          />
          <a-select v-model:value="quality" allow-clear placeholder="质量" style="width: 120px" @change="applyFilters">
            <a-select-option value="healthy">正常</a-select-option>
            <a-select-option value="observing">观察中</a-select-option>
            <a-select-option value="error">异常</a-select-option>
            <a-select-option value="unknown">未知</a-select-option>
          </a-select>
          <a-select v-model:value="sourceMode" allow-clear placeholder="来源模式" style="width: 150px" @change="applyFilters">
            <a-select-option value="CDC YAML 入湖">CDC YAML 入湖</a-select-option>
            <a-select-option value="批量入湖">批量入湖</a-select-option>
          </a-select>
          <a-select v-model:value="partition" allow-clear placeholder="分区状态" style="width: 130px" @change="applyFilters">
            <a-select-option value="partitioned">已分区</a-select-option>
            <a-select-option value="unpartitioned">未分区</a-select-option>
          </a-select>
        </Space>
      </div>

      <a-alert v-if="error" :message="error" class="mb-4" show-icon type="error" />

      <a-table :columns="columns" :data-source="assets" :loading="loading" :pagination="false" :scroll="{ x: 1250 }" row-key="id">
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'table'">
            <div class="min-w-0"><div class="truncate font-medium" :title="record.path">{{ record.path }}</div><div class="text-xs text-muted-foreground">{{ record.catalog }}</div></div>
          </template>
          <template v-else-if="column.key === 'source'"><div class="min-w-0"><div class="truncate" :title="record.sourceName">{{ record.sourceName }}</div><div class="text-xs text-muted-foreground">{{ record.sourceModeLabel }}</div></div></template>
          <template v-else-if="column.key === 'latestWrite'"><div class="text-xs"><div>{{ record.latestWriteDisplay }}</div><div class="text-muted-foreground">{{ formatDate(record.latestWriteAt) }}</div></div></template>
          <template v-else-if="column.key === 'rows'"><span class="text-xs">{{ record.rowCountDisplay }}</span></template>
          <template v-else-if="column.key === 'size'"><span class="text-xs">{{ record.sizeDisplay }}</span></template>
          <template v-else-if="column.key === 'partition'"><span class="text-xs">{{ record.partitionDisplay }}</span></template>
          <template v-else-if="column.key === 'quality'"><Tag :color="qualityColor(record.quality)">{{ record.qualityLabel || qualityLabel(record.quality) }}</Tag></template>
          <template v-else-if="column.key === 'actions'"><a-button type="link" @click="openDetail(record)">查看</a-button></template>
        </template>
      </a-table>

      <div class="mt-4 flex flex-wrap items-center justify-between gap-3">
        <span class="text-sm text-muted-foreground">第 {{ page }} / {{ pageCount }} 页 · 共 {{ total }} 张表</span>
        <a-pagination :current="page" :page-size="pageSize" :page-size-options="['20', '50', '100']" :show-size-changer="true" :total="total" size="small" @change="handlePageChange" @show-size-change="handlePageChange" />
      </div>
    </Card>

    <a-drawer :open="detailOpen" :title="detail?.path || '资产详情'" :width="720" @close="closeDetail">
      <a-spin :spinning="detailLoading">
        <template v-if="detail">
          <a-alert
            v-if="detailError"
            :message="detailError"
            class="mb-4"
            show-icon
            type="warning"
          />
          <Descriptions :column="2" bordered size="small">
            <Descriptions.Item label="目录">{{ detail.catalog }}</Descriptions.Item>
            <Descriptions.Item label="质量"><Tag :color="qualityColor(detail.quality)">{{ detail.qualityLabel }}</Tag></Descriptions.Item>
            <Descriptions.Item label="负责人">{{ detail.owner }}</Descriptions.Item>
            <Descriptions.Item label="域">{{ detail.domain }}</Descriptions.Item>
            <Descriptions.Item label="分区">{{ detail.partitionDisplay }}</Descriptions.Item>
            <Descriptions.Item label="来源任务">{{ detail.sourceName }}</Descriptions.Item>
            <Descriptions.Item label="描述" :span="2">{{ detail.description }}</Descriptions.Item>
          </Descriptions>
          <Card class="mt-4" size="small" title="字段">
            <a-table :columns="[{ title: '字段名', dataIndex: 'name', key: 'name' }, { title: '类型', dataIndex: 'type', key: 'type' }, { title: '标记', key: 'role' }]" :data-source="detail.fields" :pagination="false" row-key="name" size="small">
              <template #bodyCell="{ column, record }"><template v-if="column.key === 'role'"><Tag v-if="record.isPrimaryKey" color="blue">主键</Tag><Tag v-if="record.isPartitionKey" color="purple">分区</Tag><span v-if="!record.isPrimaryKey && !record.isPartitionKey" class="text-muted-foreground">-</span></template></template>
            </a-table>
          </Card>
        </template>
        <div v-else-if="!detailLoading" class="py-12 text-center text-muted-foreground">暂无详情。</div>
      </a-spin>
    </a-drawer>
  </Page>
</template>
