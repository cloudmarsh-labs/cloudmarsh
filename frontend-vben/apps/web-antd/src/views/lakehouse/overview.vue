<script lang="ts" setup>
import type { AnalysisOverviewItem } from '@vben/common-ui';
import type { EchartsUIType } from '@vben/plugins/echarts';

import { computed, markRaw, nextTick, onMounted, ref, watch } from 'vue';
import { useRouter } from 'vue-router';

import {
  AnalysisChartCard,
  AnalysisChartsTabs,
  AnalysisOverview,
  Page,
} from '@vben/common-ui';
import { useAntdDesignTokens } from '@vben/hooks';
import {
  SvgBellIcon,
  SvgCakeIcon,
  SvgCardIcon,
  SvgDownloadIcon,
} from '@vben/icons';
import { EchartsUI, useEcharts } from '@vben/plugins/echarts';
import { Card, CardContent, CardHeader, CardTitle } from '@vben-core/shadcn-ui';
import { Alert, Button, Skeleton, Space, Tag } from 'ant-design-vue';

import {
  api,
  type DashboardRunTrend,
  type DashboardSummary,
  type SyncJob,
} from '#/lakehouse-api';

type StatusKey = 'running' | 'failed' | 'success' | 'draft' | 'paused';

const router = useRouter();
const { tokens } = useAntdDesignTokens();

const loading = ref(true);
const error = ref('');
const jobs = ref<SyncJob[]>([]);
const runTrend = ref<DashboardRunTrend>({ points: [] });
const summary = ref<DashboardSummary>({
  aiUsageCount: 0,
  jobCount: 0,
  publishedJobs: 0,
  releaseCount: 0,
  scheduledJobs: 0,
  sourceCount: 0,
  tableCount: 0,
});

const trendChartRef = ref<EchartsUIType>();
const statusChartRef = ref<EchartsUIType>();
const modeChartRef = ref<EchartsUIType>();
const assetsChartRef = ref<EchartsUIType>();
const { renderEcharts: renderTrendChart } = useEcharts(trendChartRef);
const { renderEcharts: renderStatusChart } = useEcharts(statusChartRef);
const { renderEcharts: renderModeChart } = useEcharts(modeChartRef);
const { renderEcharts: renderAssetsChart } = useEcharts(assetsChartRef);

const statusCounts = computed<Record<StatusKey, number>>(() => {
  const counts: Record<StatusKey, number> = {
    draft: 0,
    failed: 0,
    paused: 0,
    running: 0,
    success: 0,
  };

  for (const job of jobs.value) {
    if (job.status === 'draft') {
      counts.draft += 1;
      continue;
    }
    if (job.status === 'paused') {
      counts.paused += 1;
      continue;
    }

    const runStatus = job.lastRun?.status;
    if (runStatus === 'running' || runStatus === 'deploying') {
      counts.running += 1;
    } else if (runStatus === 'failed') {
      counts.failed += 1;
    } else {
      counts.success += 1;
    }
  }

  return counts;
});

const publishedCount = computed(() =>
  Math.max(
    summary.value.publishedJobs,
    statusCounts.value.running +
      statusCounts.value.failed +
      statusCounts.value.success,
  ),
);

const healthPercent = computed(() => {
  if (!publishedCount.value) return 0;
  return Math.round((statusCounts.value.success / publishedCount.value) * 100);
});

const healthLabel = computed(() => {
  if (statusCounts.value.failed > 0) return '需要关注';
  if (statusCounts.value.running > 0) return '运行中';
  return '运行稳定';
});

const healthColor = computed(() => {
  if (statusCounts.value.failed > 0) return 'orange';
  return healthPercent.value >= 90 ? 'green' : 'blue';
});

const overviewItems = computed<AnalysisOverviewItem[]>(() => [
  {
    icon: markRaw(SvgCardIcon),
    title: '同步任务',
    totalTitle: '已发布任务',
    totalValue: summary.value.publishedJobs,
    value: summary.value.jobCount,
  },
  {
    icon: markRaw(SvgCakeIcon),
    title: '运行中',
    totalTitle: '最近成功',
    totalValue: statusCounts.value.success,
    value: statusCounts.value.running,
  },
  {
    icon: markRaw(SvgBellIcon),
    title: '成功率 (%)',
    totalTitle: '最近失败',
    totalValue: statusCounts.value.failed,
    value: healthPercent.value,
  },
  {
    icon: markRaw(SvgDownloadIcon),
    title: '发布版本',
    totalTitle: '启用调度',
    totalValue: summary.value.scheduledJobs,
    value: summary.value.releaseCount,
  },
]);

const chartTabs = [
  { label: '运行趋势', value: 'trend' },
  { label: '任务状态', value: 'status' },
];

const recentJobs = computed(() =>
  [...jobs.value]
    .sort((left, right) => {
      const leftTime = new Date(
        left.updatedAt ?? left.lastRun?.triggeredAt ?? 0,
      ).getTime();
      const rightTime = new Date(
        right.updatedAt ?? right.lastRun?.triggeredAt ?? 0,
      ).getTime();
      return rightTime - leftTime;
    })
    .slice(0, 6),
);

const chartColors = computed(() => ({
  border: tokens.colorBorder || 'hsl(var(--border))',
  elevated: tokens.colorBgElevated || 'hsl(var(--popover))',
  error: tokens.colorError || 'hsl(var(--destructive))',
  primary: tokens.colorPrimary || 'hsl(var(--primary))',
  success: tokens.colorSuccess || 'hsl(var(--success))',
  text: tokens.colorTextBase || 'hsl(var(--foreground))',
  warning: tokens.colorWarning || 'hsl(var(--warning))',
}));

function chartTooltip(colors: { elevated: string; border: string; text: string }) {
  return {
    appendToBody: true,
    backgroundColor: colors.elevated,
    borderColor: colors.border,
    borderWidth: 1,
    confine: false,
    enterable: true,
    extraCssText: 'box-shadow: 0 8px 24px rgb(0 0 0 / 18%);',
    hideDelay: 500,
    textStyle: { color: colors.text },
    transitionDuration: 0,
  };
}

function pieTooltip(colors: { elevated: string; border: string; text: string }) {
  return {
    ...chartTooltip(colors),
    confine: true,
    position: ['58%', '5%'],
    trigger: 'item' as const,
  };
}

function trendTooltip(colors: { elevated: string; border: string; text: string }) {
  return {
    axisPointer: { lineStyle: { color: colors.border, width: 1 } },
    backgroundColor: colors.elevated,
    borderColor: colors.border,
    borderWidth: 1,
    textStyle: { color: colors.text },
    trigger: 'axis' as const,
  };
}

const trendData = computed(() => {
  const points = runTrend.value.points;
  return {
    failed: points.map((point) => point.failed),
    labels: points.map((point) => point.date.slice(5)),
    running: points.map((point) => point.running),
    success: points.map((point) => point.success),
  };
});

const modeData = computed(() => {
  const counts = { cdc: 0, incremental: 0, overwrite: 0 };
  for (const job of jobs.value) counts[job.syncMode] += 1;
  return [
    { name: '全量覆盖', value: counts.overwrite },
    { name: '增量同步', value: counts.incremental },
    { name: 'CDC 实时', value: counts.cdc },
  ].filter((item) => item.value > 0);
});

function formatDate(value?: string) {
  return value
    ? new Date(value).toLocaleString('zh-CN', {
        day: '2-digit',
        hour: '2-digit',
        minute: '2-digit',
        month: '2-digit',
      })
    : '-';
}

function jobStatusLabel(status?: SyncJob['status']) {
  const labels: Record<string, string> = {
    draft: '草稿',
    paused: '已暂停',
    published: '已发布',
  };
  return labels[status ?? ''] ?? '-';
}

function runStatusLabel(status?: NonNullable<SyncJob['lastRun']>['status']) {
  const labels: Record<string, string> = {
    canceled: '已取消',
    deploying: '发布中',
    failed: '失败',
    offline: '已下线',
    running: '运行中',
    success: '成功',
  };
  return labels[status ?? ''] ?? '暂无运行';
}

function runStatusColor(status?: NonNullable<SyncJob['lastRun']>['status']) {
  const colors: Record<string, string> = {
    canceled: 'default',
    deploying: 'blue',
    failed: 'red',
    offline: 'default',
    running: 'processing',
    success: 'green',
  };
  return colors[status ?? ''] ?? 'default';
}

function syncModeLabel(mode: SyncJob['syncMode']) {
  return { cdc: 'CDC 实时', incremental: '增量同步', overwrite: '全量覆盖' }[
    mode
  ];
}

function syncModeColor(name: string, colors: { primary: string; success: string; warning: string }) {
  return name === '全量覆盖'
    ? colors.primary
    : name === '增量同步'
      ? colors.success
      : colors.warning;
}

function pushJob(job: SyncJob) {
  router.push(`/lakehouse/jobs/${job.id}`);
}

function renderCharts() {
  const colors = chartColors.value;

  renderTrendChart({
    grid: { bottom: 20, containLabel: true, left: 18, right: 18, top: 38 },
    legend: {
      data: ['成功', '运行中', '失败'],
      right: 0,
      textStyle: { color: colors.text },
      top: 0,
    },
    series: [
      {
        areaStyle: { opacity: 0.12 },
        data: trendData.value.success,
        emphasis: {
          areaStyle: { color: colors.success, opacity: 0.12 },
          focus: 'none' as const,
          itemStyle: { borderColor: colors.elevated, borderWidth: 2, color: colors.success },
          lineStyle: { color: colors.success, width: 3 },
        },
        itemStyle: { color: colors.success },
        lineStyle: { color: colors.success, width: 2 },
        name: '成功',
        smooth: true,
        showSymbol: true,
        symbol: 'circle',
        symbolSize: 5,
        type: 'line',
      },
      {
        data: trendData.value.running,
        emphasis: {
          focus: 'none' as const,
          itemStyle: { borderColor: colors.elevated, borderWidth: 2, color: colors.primary },
          lineStyle: { color: colors.primary, width: 3 },
        },
        itemStyle: { color: colors.primary },
        lineStyle: { color: colors.primary, width: 2 },
        name: '运行中',
        smooth: true,
        showSymbol: true,
        symbol: 'circle',
        symbolSize: 5,
        type: 'line',
      },
      {
        data: trendData.value.failed,
        emphasis: {
          focus: 'none' as const,
          itemStyle: { borderColor: colors.elevated, borderWidth: 2, color: colors.error },
          lineStyle: { color: colors.error, width: 3 },
        },
        itemStyle: { color: colors.error },
        lineStyle: { color: colors.error, width: 2 },
        name: '失败',
        smooth: true,
        showSymbol: true,
        symbol: 'circle',
        symbolSize: 5,
        type: 'line',
      },
    ],
    tooltip: trendTooltip(colors),
    xAxis: {
      axisLabel: { color: colors.text },
      axisLine: { lineStyle: { color: colors.border } },
      axisTick: { show: false },
      boundaryGap: false,
      data: trendData.value.labels,
      type: 'category',
    },
    yAxis: {
      axisLabel: { color: colors.text },
      axisLine: { show: false },
      axisTick: { show: false },
      minInterval: 1,
      splitLine: { lineStyle: { color: colors.border, type: 'dashed' } },
      type: 'value',
    },
  });

  renderStatusChart({
    legend: {
      bottom: 0,
      left: 'center',
      textStyle: { color: colors.text },
    },
    series: [
      {
        color: [colors.success, colors.primary, colors.error, colors.warning],
        data: [
          { emphasis: { itemStyle: { color: colors.success } }, itemStyle: { color: colors.success }, name: '成功', value: statusCounts.value.success },
          { emphasis: { itemStyle: { color: colors.primary } }, itemStyle: { color: colors.primary }, name: '运行中', value: statusCounts.value.running },
          { emphasis: { itemStyle: { color: colors.error } }, itemStyle: { color: colors.error }, name: '失败', value: statusCounts.value.failed },
          { emphasis: { itemStyle: { color: colors.warning } }, itemStyle: { color: colors.warning }, name: '草稿', value: statusCounts.value.draft },
        ].filter((item) => item.value > 0),
        blur: { itemStyle: { opacity: 1 } },
        emphasis: {
          focus: 'none' as const,
          itemStyle: {
            opacity: 1,
            shadowBlur: 10,
            shadowColor: 'rgb(0 0 0 / 20%)',
          },
          scale: true,
          scaleSize: 6,
        },
        label: { show: false },
        name: '任务状态',
        radius: ['42%', '68%'],
        type: 'pie',
      },
    ],
    tooltip: pieTooltip(colors),
  });

  renderModeChart({
    legend: {
      bottom: 0,
      left: 'center',
      textStyle: { color: colors.text },
    },
    series: [
      {
        color: [colors.primary, colors.success, colors.warning],
        data: modeData.value.map((item) => {
          const color = syncModeColor(item.name, colors);
          return {
            ...item,
            emphasis: { itemStyle: { color } },
            itemStyle: { color },
          };
        }),
        blur: { itemStyle: { opacity: 1 } },
        emphasis: {
          focus: 'none' as const,
          itemStyle: {
            opacity: 1,
            shadowBlur: 10,
            shadowColor: 'rgb(0 0 0 / 20%)',
          },
          scale: true,
          scaleSize: 6,
        },
        label: { show: false },
        name: '同步模式',
        radius: ['42%', '68%'],
        type: 'pie',
      },
    ],
    tooltip: pieTooltip(colors),
  });

  renderAssetsChart({
    grid: { bottom: 20, containLabel: true, left: 12, right: 18, top: 12 },
    series: [
      {
        barMaxWidth: 28,
        data: [
          summary.value.sourceCount,
          summary.value.tableCount,
          summary.value.releaseCount,
        ],
        emphasis: {
          focus: 'none' as const,
          itemStyle: {
            color: colors.primary,
            opacity: 1,
            shadowBlur: 8,
            shadowColor: 'rgb(0 0 0 / 20%)',
          },
        },
        itemStyle: { color: colors.primary, borderRadius: [4, 4, 0, 0] },
        type: 'bar',
      },
    ],
    tooltip: {
      ...chartTooltip(colors),
      axisPointer: { lineStyle: { color: colors.border, width: 1 } },
      trigger: 'axis',
    },
    xAxis: {
      axisLabel: { color: colors.text },
      axisLine: { lineStyle: { color: colors.border } },
      axisTick: { show: false },
      data: ['数据源', '已发现表', '发布版本'],
      type: 'category',
    },
    yAxis: {
      axisLabel: { color: colors.text },
      axisLine: { show: false },
      axisTick: { show: false },
      minInterval: 1,
      splitLine: { lineStyle: { color: colors.border, type: 'dashed' } },
      type: 'value',
    },
  });
}

async function loadSummary() {
  loading.value = true;
  error.value = '';
  try {
    const [dashboard, jobList, trend] = await Promise.all([
      api.getDashboard(),
      api.getJobs(),
      api.getDashboardRunTrend(7),
    ]);
    summary.value = dashboard;
    jobs.value = jobList;
    runTrend.value = trend;
    await nextTick();
    renderCharts();
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '概览数据加载失败';
  } finally {
    loading.value = false;
  }
}

watch(
  () => [
    tokens.colorPrimary,
    tokens.colorSuccess,
    tokens.colorError,
    tokens.colorWarning,
  ],
  () => {
    if (!loading.value) renderCharts();
  },
);

onMounted(loadSummary);
</script>

<template>
  <Page title="运行概览">
    <template #extra>
      <Space>
        <Tag :color="healthColor">{{ healthLabel }}</Tag>
        <Button :loading="loading" @click="loadSummary">刷新数据</Button>
      </Space>
    </template>

    <Alert v-if="error" class="mb-5" :message="error" show-icon type="error" />

    <template v-if="loading">
      <div class="grid grid-cols-1 gap-4 md:grid-cols-2 lg:grid-cols-4">
        <Card v-for="index in 4" :key="index">
          <CardContent class="pt-6"><Skeleton active :paragraph="{ rows: 2 }" /></CardContent>
        </Card>
      </div>
      <Card class="mt-5"><CardContent class="pt-6"><Skeleton active :paragraph="{ rows: 8 }" /></CardContent></Card>
    </template>

    <template v-else>
      <AnalysisOverview :items="overviewItems" />

      <AnalysisChartsTabs :tabs="chartTabs" class="mt-5">
        <template #trend>
          <EchartsUI ref="trendChartRef" height="320px" />
        </template>
        <template #status>
          <EchartsUI ref="statusChartRef" height="320px" />
        </template>
      </AnalysisChartsTabs>

      <div class="mt-5 grid w-full grid-cols-1 gap-5 xl:grid-cols-3">
        <AnalysisChartCard title="同步模式">
          <EchartsUI ref="modeChartRef" height="300px" />
        </AnalysisChartCard>
        <AnalysisChartCard title="平台资源">
          <EchartsUI ref="assetsChartRef" height="300px" />
        </AnalysisChartCard>
        <Card>
          <CardHeader>
            <CardTitle class="text-xl">最近任务活动</CardTitle>
          </CardHeader>
          <CardContent>
            <div v-if="recentJobs.length" class="space-y-1">
              <button
                v-for="job in recentJobs.slice(0, 5)"
                :key="job.id"
                class="flex w-full items-center gap-3 rounded-lg px-2 py-2.5 text-left transition-colors hover:bg-muted/60"
                type="button"
                @click="pushJob(job)"
              >
                <span class="h-2 w-2 shrink-0 rounded-full" :class="{
                  'bg-blue-500': job.lastRun?.status === 'running',
                  'bg-emerald-500': job.lastRun?.status === 'success',
                  'bg-red-500': job.lastRun?.status === 'failed',
                  'bg-muted-foreground': !job.lastRun,
                }" />
                <span class="min-w-0 flex-1">
                  <span class="block truncate text-sm font-medium">{{ job.name }}</span>
                  <span class="text-muted-foreground mt-0.5 block text-xs">{{ formatDate(job.updatedAt || job.lastRun?.triggeredAt) }}</span>
                </span>
                <Tag :color="runStatusColor(job.lastRun?.status)">{{ job.lastRun ? runStatusLabel(job.lastRun.status) : jobStatusLabel(job.status) }}</Tag>
              </button>
            </div>
            <div v-else class="py-8 text-center text-muted-foreground">暂无任务活动</div>
          </CardContent>
        </Card>
      </div>

      <Card class="mt-5">
        <CardHeader class="flex flex-row items-center justify-between space-y-0">
          <CardTitle class="text-xl">任务清单</CardTitle>
          <Button type="link" @click="router.push('/lakehouse/jobs')">查看全部</Button>
        </CardHeader>
        <CardContent>
          <div class="overflow-x-auto">
            <table class="w-full min-w-[760px] text-sm">
              <thead>
                <tr class="border-b border-border text-left text-xs text-muted-foreground">
                  <th class="px-3 py-3 font-medium">任务</th>
                  <th class="px-3 py-3 font-medium">同步模式</th>
                  <th class="px-3 py-3 font-medium">最近运行</th>
                  <th class="px-3 py-3 font-medium">调度</th>
                  <th class="px-3 py-3 font-medium">更新时间</th>
                  <th class="px-3 py-3 text-right font-medium">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="job in recentJobs" :key="job.id" class="border-b border-border/60 last:border-0">
                  <td class="px-3 py-3">
                    <div class="max-w-[260px] truncate font-medium" :title="job.name">{{ job.name }}</div>
                    <div class="text-muted-foreground mt-0.5 truncate font-mono text-xs">{{ job.id }}</div>
                  </td>
                  <td class="px-3 py-3"><Tag>{{ syncModeLabel(job.syncMode) }}</Tag></td>
                  <td class="px-3 py-3"><Tag :color="runStatusColor(job.lastRun?.status)">{{ job.lastRun ? runStatusLabel(job.lastRun.status) : jobStatusLabel(job.status) }}</Tag></td>
                  <td class="px-3 py-3 text-xs">{{ job.schedule?.enabled ? job.schedule.cron : '未启用' }}</td>
                  <td class="text-muted-foreground px-3 py-3 text-xs">{{ formatDate(job.updatedAt || job.lastRun?.triggeredAt) }}</td>
                  <td class="px-3 py-3 text-right"><Button size="small" type="link" @click="pushJob(job)">详情</Button></td>
                </tr>
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>
    </template>
  </Page>
</template>
