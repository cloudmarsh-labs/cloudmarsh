<script lang="ts" setup>
import type { EchartsUIType } from '@vben/plugins/echarts';

import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  watch,
} from 'vue';
import { useRouter } from 'vue-router';

import { AnalysisChartCard, Page } from '@vben/common-ui';
import { useAntdDesignTokens } from '@vben/hooks';
import { EchartsUI, useEcharts } from '@vben/plugins/echarts';
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from '@vben-core/shadcn-ui';
import { Alert, Button, Skeleton, Space, Tag } from 'ant-design-vue';

import {
  api,
  type DashboardRunTrend,
  type DashboardSummary,
  type SyncJob,
} from '#/lakehouse-api';

import ArchitectureModel from './components/data-flow-3d/ArchitectureModel.vue';

type StatusKey = 'running' | 'failed' | 'success' | 'draft' | 'paused' | 'other';
type OverviewMetric = {
  title: string;
  totalTitle: string;
  totalValue: number;
  value: number;
};

const router = useRouter();
const isDarkTheme = ref(false);
const activeChartTab = ref<'status' | 'trend'>('trend');
const readoutTitle = (text: string) => text.replace(' (%)', '');
const { tokens } = useAntdDesignTokens();

const loading = ref(false);
const error = ref('');
let summaryPending = false;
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
    other: 0,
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

    // Only an actual running/failed/success last run belongs to those states.
    // Missing runs, deploying, canceled and offline jobs stay in the "other"
    // bucket.
    const runStatus = job.lastRun?.status;
    if (runStatus === 'running') {
      counts.running += 1;
    } else if (runStatus === 'failed') {
      counts.failed += 1;
    } else if (runStatus === 'success') {
      counts.success += 1;
    } else {
      counts.other += 1;
    }
  }

  return counts;
});

const publishedCount = computed(() =>
  Math.max(
    summary.value.publishedJobs,
    jobs.value.filter((job) => job.status === 'published').length,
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

const overviewItems = computed<OverviewMetric[]>(() => [
  {
    title: '同步任务',
    totalTitle: '已发布任务',
    totalValue: summary.value.publishedJobs,
    value: summary.value.jobCount,
  },
  {
    title: '运行中',
    totalTitle: '最近成功',
    totalValue: statusCounts.value.success,
    value: statusCounts.value.running,
  },
  {
    title: '成功率 (%)',
    totalTitle: '最近失败',
    totalValue: statusCounts.value.failed,
    value: healthPercent.value,
  },
  {
    title: '发布版本',
    totalTitle: '启用调度',
    totalValue: summary.value.scheduledJobs,
    value: summary.value.releaseCount,
  },
]);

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

function chartColors() {
  const styles = getComputedStyle(document.documentElement);
  const color = (name: string) => `hsl(${styles.getPropertyValue(name).trim()})`;
  return {
    border: color('--border'),
    elevated: color('--popover'),
    error: color('--destructive'),
    primary: color('--primary'),
    success: color('--success'),
    text: color('--foreground'),
    warning: color('--warning'),
  };
}

function chartTooltip(colors: {
  elevated: string;
  border: string;
  text: string;
}) {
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

function pieTooltip(colors: {
  elevated: string;
  border: string;
  text: string;
}) {
  return {
    ...chartTooltip(colors),
    confine: true,
    position: ['58%', '5%'],
    trigger: 'item' as const,
  };
}

function trendTooltip(colors: {
  elevated: string;
  border: string;
  text: string;
}) {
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

function syncModeColor(
  name: string,
  colors: { primary: string; success: string; warning: string },
) {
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
  // Only render mounted charts; the active tab mounts lazily after loading.
  if (loading.value) return;
  const colors = chartColors();

  if (activeChartTab.value === 'trend' && trendChartRef.value) renderTrendChart({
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
          itemStyle: {
            borderColor: colors.elevated,
            borderWidth: 2,
            color: colors.success,
          },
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
          itemStyle: {
            borderColor: colors.elevated,
            borderWidth: 2,
            color: colors.primary,
          },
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
          itemStyle: {
            borderColor: colors.elevated,
            borderWidth: 2,
            color: colors.error,
          },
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

  if (activeChartTab.value === 'status' && statusChartRef.value) renderStatusChart({
    legend: {
      bottom: 0,
      left: 'center',
      textStyle: { color: colors.text },
    },
    series: [
      {
        color: [colors.success, colors.primary, colors.error, colors.warning],
        data: [
          {
            emphasis: { itemStyle: { color: colors.success } },
            itemStyle: { color: colors.success },
            name: '成功',
            value: statusCounts.value.success,
          },
          {
            emphasis: { itemStyle: { color: colors.primary } },
            itemStyle: { color: colors.primary },
            name: '运行中',
            value: statusCounts.value.running,
          },
          {
            emphasis: { itemStyle: { color: colors.error } },
            itemStyle: { color: colors.error },
            name: '失败',
            value: statusCounts.value.failed,
          },
          {
            emphasis: { itemStyle: { color: colors.warning } },
            itemStyle: { color: colors.warning },
            name: '草稿',
            value: statusCounts.value.draft,
          },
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

  if (modeChartRef.value) renderModeChart({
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

  if (assetsChartRef.value) renderAssetsChart({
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
  if (summaryPending) return;
  summaryPending = true;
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
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '概览数据加载失败';
  } finally {
    loading.value = false;
    summaryPending = false;
    await nextTick();
    if (!loading.value) renderCharts();
  }
}

watch(
  activeChartTab,
  async () => {
    await nextTick();
    if (!loading.value) renderCharts();
  },
  { flush: 'post' },
);

// Tabs mount their EchartsUI lazily, so draw once the refs exist after the
// post-flush DOM update instead of rendering while the tab is still detached.
watch(
  [trendChartRef, statusChartRef],
  () => {
    if (loading.value) return;
    nextTick(() => {
      if (!loading.value) renderCharts();
    });
  },
  { flush: 'post' },
);

watch(
  () => [
    tokens.colorBorder,
    tokens.colorBgElevated,
    tokens.colorTextBase,
    tokens.colorPrimary,
    tokens.colorSuccess,
    tokens.colorError,
    tokens.colorWarning,
  ],
  () => {
    if (!loading.value) renderCharts();
  },
);

// Watch the actual class used by Vben's theme manager. The page can be mounted
// before a refreshed tenant preference is applied to the root document.
const darkModeObserver = new MutationObserver(() => {
  isDarkTheme.value = document.documentElement.classList.contains('dark');
});
watch(isDarkTheme, () => {
  if (!loading.value) renderCharts();
});
onBeforeUnmount(() => darkModeObserver.disconnect());

onMounted(() => {
  darkModeObserver.observe(document.documentElement, {
    attributeFilter: ['class'],
    attributes: true,
  });
  isDarkTheme.value = document.documentElement.classList.contains('dark');
  void loadSummary();
});
</script>

<template>
  <Page title="运行概览">
    <template #extra>
      <Space wrap>
        <Tag :color="healthColor">{{ healthLabel }}</Tag>
        <Button @click="router.push('/lakehouse/dags')">DAG 编排</Button>
        <Button :loading="loading" @click="loadSummary">刷新数据</Button>
      </Space>
    </template>

    <div class="overview-shell" :class="{ 'is-dark': isDarkTheme }">
      <div class="overview-hero">
      <div class="overview-arch" aria-label="云梦泽大数据管理平台架构模型">
        <ArchitectureModel :dark="isDarkTheme" />
      </div>
      <div class="overview-metrics" aria-label="运行指标">
        <div v-if="loading" class="overview-readouts">
          <div v-for="index in 4" :key="index" class="overview-readout">
            <Skeleton active :paragraph="{ rows: 2 }" />
          </div>
        </div>
        <dl v-else class="overview-readouts">
          <div
            v-for="(item, index) in overviewItems"
            :key="item.title"
            class="overview-readout"
          >
            <dt>
              <span class="overview-readout-icon" aria-hidden="true">
                <svg
                  v-if="index === 0"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                >
                  <path d="M4 7h13m0 0-3-3m3 3-3 3M20 17H7m0 0 3-3m-3 3 3 3" />
                </svg>
                <svg
                  v-else-if="index === 1"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                >
                  <path d="M3 12h4l2.5-6 4 12 2.5-6H21" />
                </svg>
                <svg
                  v-else-if="index === 2"
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                >
                  <circle cx="12" cy="12" r="8.5" />
                  <path d="m8.5 12.2 2.4 2.4 4.6-5" />
                </svg>
                <svg
                  v-else
                  viewBox="0 0 24 24"
                  fill="none"
                  stroke="currentColor"
                  stroke-linecap="round"
                  stroke-linejoin="round"
                >
                  <path d="m12 3 8 4.5v9L12 21l-8-4.5v-9L12 3Z" />
                  <path d="M4 7.5 12 12l8-4.5M12 12v9" />
                </svg>
              </span>
              <span>{{ readoutTitle(item.title) }}</span>
            </dt>
            <dd>
              <span class="overview-readout-main">
                <strong>{{ item.value }}</strong>
                <em v-if="item.title === '成功率 (%)'">%</em>
              </span>
              <small>
                <span>{{ item.totalTitle }}</span>
                <b>{{ item.totalValue }}</b>
              </small>
            </dd>
          </div>
        </dl>
      </div>
    </div>

    <Alert v-if="error" class="mt-4" :message="error" show-icon type="error" />

    <template v-if="loading">
      <Card class="mt-4">
        <CardContent class="pt-6">
          <Skeleton active :paragraph="{ rows: 8 }" />
        </CardContent>
      </Card>
    </template>

    <template v-else>
      <Card class="mt-4">
        <CardContent class="pt-4">
          <Tabs v-model="activeChartTab">
            <TabsList class="overview-tabs-list">
              <TabsTrigger class="overview-tab" value="trend"
                >运行趋势</TabsTrigger
              >
              <TabsTrigger class="overview-tab" value="status"
                >任务状态</TabsTrigger
              >
            </TabsList>
            <TabsContent value="trend" class="overview-tab-panel pt-4">
              <EchartsUI ref="trendChartRef" height="320px" />
            </TabsContent>
            <TabsContent value="status" class="overview-tab-panel pt-4">
              <EchartsUI ref="statusChartRef" height="320px" />
            </TabsContent>
          </Tabs>
        </CardContent>
      </Card>

      <div class="mt-4 grid w-full grid-cols-1 gap-4 xl:grid-cols-2">
        <AnalysisChartCard title="同步模式">
          <EchartsUI ref="modeChartRef" height="300px" />
        </AnalysisChartCard>
        <AnalysisChartCard title="平台资源">
          <EchartsUI ref="assetsChartRef" height="300px" />
        </AnalysisChartCard>
      </div>

      <Card class="mt-4">
        <CardHeader
          class="flex flex-row items-center justify-between space-y-0"
        >
          <CardTitle class="text-xl">任务清单</CardTitle>
          <Button type="link" @click="router.push('/lakehouse/jobs')"
            >查看全部</Button
          >
        </CardHeader>
        <CardContent>
          <div class="overflow-x-auto">
            <table class="w-full min-w-[760px] text-sm">
              <thead>
                <tr
                  class="border-b border-border text-left text-xs text-muted-foreground"
                >
                  <th class="px-3 py-3 font-medium">任务</th>
                  <th class="px-3 py-3 font-medium">同步模式</th>
                  <th class="px-3 py-3 font-medium">最近运行</th>
                  <th class="px-3 py-3 font-medium">调度</th>
                  <th class="px-3 py-3 font-medium">更新时间</th>
                  <th class="px-3 py-3 text-right font-medium">操作</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="job in recentJobs"
                  :key="job.id"
                  class="border-b border-border/60 last:border-0"
                >
                  <td class="px-3 py-3">
                    <div
                      class="max-w-[260px] truncate font-medium"
                      :title="job.name"
                    >
                      {{ job.name }}
                    </div>
                  </td>
                  <td class="px-3 py-3">
                    <Tag>{{ syncModeLabel(job.syncMode) }}</Tag>
                  </td>
                  <td class="px-3 py-3">
                    <Tag :color="runStatusColor(job.lastRun?.status)">{{
                      job.lastRun
                        ? runStatusLabel(job.lastRun.status)
                        : jobStatusLabel(job.status)
                    }}</Tag>
                  </td>
                  <td class="px-3 py-3 text-xs">
                    {{ job.schedule?.enabled ? job.schedule.cron : '未启用' }}
                  </td>
                  <td class="text-muted-foreground px-3 py-3 text-xs">
                    {{ formatDate(job.updatedAt || job.lastRun?.triggeredAt) }}
                  </td>
                  <td class="px-3 py-3 text-right">
                    <Button size="small" type="link" @click="pushJob(job)"
                      >详情</Button
                    >
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </CardContent>
      </Card>
    </template>
    </div>
  </Page>
</template>

<style scoped>
.overview-shell {
  position: relative;
  padding: 16px;
  overflow: hidden;
  background-color: #f3f7fc;
  background-image:
    radial-gradient(circle at 8% 4%, rgb(37 99 235 / 14%), transparent 40%),
    radial-gradient(circle at 88% 2%, rgb(13 148 136 / 13%), transparent 38%),
    radial-gradient(circle at 50% 100%, rgb(217 119 6 / 10%), transparent 44%),
    radial-gradient(hsl(215 35% 45% / 15%) 0.8px, transparent 0.8px),
    linear-gradient(180deg, #fbfdff 0%, #edf3fb 100%);
  background-size: auto, auto, auto, 22px 22px, auto;
  border: 1px solid hsl(var(--border) / 72%);
  border-radius: calc(var(--radius) + 4px);
}
.overview-shell.is-dark {
  background-color: #0b1220;
  background-image:
    radial-gradient(circle at 8% 4%, rgb(37 99 235 / 22%), transparent 40%),
    radial-gradient(circle at 88% 2%, rgb(13 148 136 / 18%), transparent 38%),
    radial-gradient(circle at 50% 100%, rgb(217 119 6 / 10%), transparent 44%),
    radial-gradient(hsl(215 35% 70% / 12%) 0.8px, transparent 0.8px),
    linear-gradient(180deg, #0b1220 0%, #111b2e 100%);
  background-size: auto, auto, auto, 22px 22px, auto;
  border-color: hsl(var(--border) / 80%);
}
.overview-shell :deep(.bg-card) {
  background-color: transparent;
  border-color: hsl(var(--border) / 55%);
  box-shadow: none;
}
.overview-shell.is-dark :deep(.bg-card) {
  border-color: hsl(var(--border) / 72%);
}
.overview-hero {
  overflow: hidden;
  background: transparent;
  border: 0;
  border-radius: 0;
}
.overview-arch {
  min-width: 0;
}
.overview-metrics {
  position: relative;
  min-width: 0;
  background: transparent;
  padding: 0 0 4px;
}
.overview-readouts {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: clamp(12px, 2vw, 36px);
  width: 100%;
  margin: 0;
  padding: 18px 24px 10px;
}
.overview-readout {
  min-width: 0;
  padding: 0;
}
.overview-readout dt {
  display: flex;
  align-items: center;
  gap: 7px;
  color: hsl(var(--muted-foreground));
  font-size: 12.5px;
  font-weight: 550;
  letter-spacing: 0.01em;
  line-height: 1.35;
}
.overview-readout-icon {
  display: inline-flex;
  flex: 0 0 auto;
  align-items: center;
  justify-content: center;
  width: 15px;
  height: 15px;
  color: hsl(var(--muted-foreground) / 82%);
}
.overview-readout-icon svg {
  width: 100%;
  height: 100%;
  stroke-width: 1.5;
}
.overview-readout dd {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 5px;
  margin: 7px 0 0;
}
.overview-readout-main {
  display: inline-flex;
  align-items: baseline;
  gap: 2px;
  font-size: clamp(26px, 2.1vw, 34px);
  white-space: nowrap;
}
.overview-readout strong {
  color: hsl(var(--foreground));
  font-size: 1em;
  font-weight: 650;
  letter-spacing: -0.02em;
  line-height: 1.05;
  font-variant-numeric: tabular-nums;
}
.overview-readout em {
  color: hsl(var(--foreground) / 68%);
  font-size: 0.55em;
  font-style: normal;
  font-weight: 650;
  line-height: 1;
}
.overview-readout small {
  display: inline-flex;
  align-items: baseline;
  gap: 5px;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  line-height: 1.35;
}
.overview-readout small b {
  color: hsl(var(--foreground) / 78%);
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}
.overview-tabs-list,
.overview-shell :deep(.overview-tabs-list) {
  display: flex;
  justify-content: flex-start;
  gap: 26px;
  width: 100%;
  height: auto;
  padding: 0;
  background: transparent;
  border-radius: 0;
}
.overview-shell :deep(.overview-tab) {
  position: relative;
  padding: 3px 1px 11px;
  color: hsl(var(--muted-foreground));
  font-size: 14px;
  font-weight: 550;
  letter-spacing: 0.01em;
  background: transparent;
  border-radius: 0;
  box-shadow: none;
  transition: color 0.18s ease;
}
.overview-shell :deep(.overview-tab:hover) {
  color: hsl(var(--foreground));
}
.overview-shell :deep(.overview-tab[data-state='active']) {
  color: hsl(var(--foreground));
  background: transparent;
  box-shadow: none;
}
.overview-shell :deep(.overview-tab[data-state='active'])::after {
  position: absolute;
  right: 1px;
  bottom: 0;
  left: 1px;
  height: 2px;
  content: '';
  background: linear-gradient(
    90deg,
    hsl(var(--primary)),
    hsl(var(--primary) / 42%)
  );
  border-radius: 999px;
}
.overview-shell :deep(.overview-tab:focus-visible) {
  outline: 2px solid hsl(var(--primary));
  outline-offset: 3px;
  border-radius: 6px;
}
.overview-shell :deep(.overview-tab-panel) {
  margin-top: 0;
}
@media (max-width: 720px) {
  .overview-readouts {
    gap: 14px 16px;
    padding: 15px 20px 8px;
  }
}
@media (max-width: 520px) {
  .overview-readouts {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    padding: 14px 16px 8px;
  }
  .overview-readout-main {
    font-size: 26px;
  }
  .overview-readout small {
    font-size: 11.5px;
  }
}
@media (max-width: 360px) {
  .overview-readouts {
    gap: 12px;
    padding: 12px;
  }
}
</style>
