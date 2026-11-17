<script lang="ts" setup>
import type { RuntimeLogAnalysis, SyncJob } from '#/lakehouse-api';

import { computed, onMounted, ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Button, Card, Empty, Input, Space, Tag, message } from 'ant-design-vue';

import { streamJobDiagnosis } from '#/api/lakehouse-stream';
import { api } from '#/lakehouse-api';

const jobs = ref<SyncJob[]>([]);
const loading = ref(false);
const keyword = ref('');
const page = ref(1);
const pageSize = ref(10);
const total = ref(0);
const selectedJobId = ref('');
const userPrompt = ref('');
const analyzing = ref(false);
const diagnosis = ref<RuntimeLogAnalysis | null>(null);
const error = ref('');

const selectedJob = computed(
  () => jobs.value.find((job) => job.id === selectedJobId.value) ?? null,
);
const pageCount = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)));

async function loadJobs(nextPage = page.value) {
  loading.value = true;
  error.value = '';
  try {
    const result = await api.getJobsPage(nextPage, pageSize.value, {
      lastRunStatus: 'failed',
      query: keyword.value.trim() || undefined,
    });
    jobs.value = result.items ?? [];
    total.value = Number(result.total ?? 0);
    page.value = Number(result.page ?? nextPage);
    pageSize.value = Number(result.pageSize ?? pageSize.value);
    if (!jobs.value.some((job) => job.id === selectedJobId.value)) {
      selectedJobId.value = jobs.value[0]?.id ?? '';
      diagnosis.value = null;
    }
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '失败任务加载失败';
  } finally {
    loading.value = false;
  }
}

function selectJob(job: SyncJob) {
  selectedJobId.value = job.id;
  diagnosis.value = null;
}

async function startDiagnosis() {
  if (!selectedJob.value) return;
  analyzing.value = true;
  diagnosis.value = { analyzedAt: new Date().toISOString(), summary: '' };
  error.value = '';
  try {
    const summary = await streamJobDiagnosis(
      selectedJob.value.id,
      { userPrompt: userPrompt.value.trim() },
      {
        onChunk: (chunk) => {
          if (!diagnosis.value) return;
          diagnosis.value = {
            ...diagnosis.value,
            summary: diagnosis.value.summary + chunk,
          };
        },
      },
    );
    diagnosis.value = {
      analyzedAt: new Date().toISOString(),
      summary,
    };
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'AI 诊断失败';
    message.error(error.value);
  } finally {
    analyzing.value = false;
  }
}

function jobTarget(job: SyncJob) {
  return `${job.targetCatalog || 'lakehouse'}.${job.targetDatabase || '-'}.${job.targetTable || '-'}`;
}

onMounted(() => loadJobs(1));
</script>

<template>
  <Page title="AI 诊断">
    <template #extra>
      <Button :loading="loading" @click="loadJobs(page)">刷新失败任务</Button>
    </template>

    <a-alert v-if="error" class="mb-4" :message="error" show-icon type="error" />

    <div class="grid grid-cols-1 gap-4 xl:grid-cols-[380px_minmax(0,1fr)]">
      <Card :bordered="false" title="失败任务">
        <template #extra><Tag color="red">{{ total }}</Tag></template>
        <Input
          v-model:value="keyword"
          allow-clear
          placeholder="搜索任务名 / Job ID / 目标表"
          @press-enter="loadJobs(1)"
        >
          <template #suffix>
            <Button size="small" type="text" @click="loadJobs(1)">搜索</Button>
          </template>
        </Input>

        <a-spin :spinning="loading">
          <div v-if="jobs.length" class="mt-3 space-y-2">
            <button
              v-for="job in jobs"
              :key="job.id"
              class="w-full rounded-lg border p-3 text-left transition"
              :class="selectedJobId === job.id ? 'border-primary bg-primary/5' : 'border-border hover:border-primary/50'"
              type="button"
              @click="selectJob(job)"
            >
              <div class="flex items-start justify-between gap-2">
                <div class="min-w-0">
                  <div class="truncate font-medium" :title="job.name">{{ job.name }}</div>
                  <div class="truncate font-mono text-xs text-muted-foreground">{{ job.id }}</div>
                </div>
                <Tag color="red">失败</Tag>
              </div>
              <div class="mt-2 truncate text-xs text-muted-foreground">{{ jobTarget(job) }}</div>
              <div class="mt-1 text-xs text-muted-foreground">
                最近运行：{{ job.lastRun?.finishedAt || job.lastRun?.triggeredAt || '暂无时间' }}
              </div>
            </button>
          </div>
          <Empty v-else-if="!loading" class="mt-8" description="没有失败任务" />
        </a-spin>

        <div class="mt-4 flex items-center justify-between">
          <span class="text-xs text-muted-foreground">{{ page }} / {{ pageCount }} 页</span>
          <Space>
            <Button :disabled="page <= 1 || loading" size="small" @click="loadJobs(page - 1)">上一页</Button>
            <Button :disabled="page >= pageCount || loading" size="small" @click="loadJobs(page + 1)">下一页</Button>
          </Space>
        </div>
      </Card>

      <Card :bordered="false" title="诊断结论">
        <template #extra>
          <Button
            :disabled="!selectedJob"
            :loading="analyzing"
            type="primary"
            @click="startDiagnosis"
          >
            {{ analyzing ? '诊断中…' : '开始诊断' }}
          </Button>
        </template>

        <div v-if="selectedJob" class="mb-4 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-border/70 p-3">
          <div class="min-w-0">
            <div class="text-xs text-muted-foreground">当前选择</div>
            <div class="truncate font-medium">{{ selectedJob.name }}</div>
            <div class="truncate text-xs text-muted-foreground">{{ jobTarget(selectedJob) }}</div>
          </div>
          <Tag color="red">失败</Tag>
        </div>
        <Empty v-else description="请选择失败任务" />

        <div v-if="selectedJob" class="mt-4">
          <div class="mb-1 text-sm font-medium">补充现象（可选）</div>
          <a-textarea
            v-model:value="userPrompt"
            :auto-size="{ minRows: 3, maxRows: 6 }"
            placeholder="例如：刚发布后失败、字段类型报错、怀疑窗口条件不对…"
          />
        </div>

        <a-spin :spinning="analyzing">
          <div v-if="diagnosis?.summary" class="mt-4">
            <div class="mb-2 flex items-center justify-between">
              <span class="text-sm font-medium">诊断报告</span>
              <span class="text-xs text-muted-foreground">{{ diagnosis.analyzedAt }}</span>
            </div>
            <pre class="max-h-[520px] overflow-auto whitespace-pre-wrap rounded-lg border border-border bg-muted/40 p-4 text-sm leading-6">{{ diagnosis.summary }}</pre>
          </div>
          <div v-else-if="analyzing" class="mt-4 rounded-lg border border-dashed border-border p-8 text-center text-sm text-muted-foreground">
            正在分析失败原因…
          </div>
          <Empty v-else-if="selectedJob" class="mt-8" description="点击“开始诊断”生成结论" />
        </a-spin>
      </Card>
    </div>
  </Page>
</template>
