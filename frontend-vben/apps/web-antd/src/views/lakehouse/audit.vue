<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Button, Card, Space, Tag, message } from 'ant-design-vue';

import { api, type OperationAudit, type OperationAuditQuery } from '#/lakehouse-api';

const loading = ref(false);
const error = ref('');
const audits = ref<OperationAudit[]>([]);
const selectedAudit = ref<OperationAudit | null>(null);
const filters = reactive({ q: '', method: '', success: undefined as boolean | undefined, resourceType: '' });
const page = ref(1);
const pageSize = ref(20);
const total = ref(0);
const pageCount = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)));

const columns = [
  { title: '发生时间', key: 'createdAt', width: 170 },
  { title: '操作账号', key: 'user', width: 180 },
  { title: '租户', key: 'tenant', width: 140 },
  { title: '请求动作', key: 'action', width: 230 },
  { title: '资源', key: 'resource', width: 170 },
  { title: '结果', key: 'result', width: 100 },
  { title: '耗时', key: 'latencyMs', width: 80 },
  { title: '路径', key: 'path', width: 220 },
  { title: '操作', key: 'actions', width: 80, fixed: 'right' as const },
];

function buildQuery(): OperationAuditQuery {
  return {
    q: filters.q.trim() || undefined,
    method: filters.method || undefined,
    success: filters.success,
    resourceType: filters.resourceType.trim() || undefined,
  };
}

async function loadAudits(nextPage = page.value) {
  loading.value = true;
  error.value = '';
  try {
    const result = await api.listOperationAudits(nextPage, pageSize.value, buildQuery());
    audits.value = result.items ?? [];
    total.value = Number(result.total ?? 0);
    page.value = Number(result.page ?? nextPage);
    pageSize.value = Number(result.pageSize ?? pageSize.value);
  } catch (cause) {
    audits.value = [];
    total.value = 0;
    error.value = cause instanceof Error ? cause.message : '审计日志加载失败';
    message.error(error.value);
  } finally {
    loading.value = false;
  }
}

function resetFilters() {
  Object.assign(filters, { q: '', method: '', success: undefined, resourceType: '' });
  page.value = 1;
  void loadAudits(1);
}

async function openDetail(item: OperationAudit) {
  selectedAudit.value = item;
  try {
    selectedAudit.value = await api.getOperationAudit(item.id);
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '审计详情加载失败');
  }
}

function prettyJson(value?: string) {
  if (!value) return '{}';
  try {
    return JSON.stringify(JSON.parse(value), null, 2);
  } catch {
    return value;
  }
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-';
}

onMounted(() => loadAudits());
</script>

<template>
  <Page title="审计日志">
    <Card :bordered="false">
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
        <Space wrap><a-input-search v-model:value="filters.q" allow-clear placeholder="搜索账号、路径、动作或资源" style="width: 300px" @search="() => { page = 1; loadAudits(1); }" /><a-select v-model:value="filters.method" allow-clear placeholder="HTTP 方法" style="width: 130px" @change="() => { page = 1; loadAudits(1); }"><a-select-option value="GET">GET</a-select-option><a-select-option value="POST">POST</a-select-option><a-select-option value="PUT">PUT</a-select-option><a-select-option value="DELETE">DELETE</a-select-option></a-select><a-select v-model:value="filters.success" allow-clear placeholder="执行结果" style="width: 130px" @change="() => { page = 1; loadAudits(1); }"><a-select-option :value="true">成功</a-select-option><a-select-option :value="false">失败</a-select-option></a-select><a-input v-model:value="filters.resourceType" allow-clear placeholder="资源类型" style="width: 150px" @press-enter="() => { page = 1; loadAudits(1); }" /></Space>
        <Space><Button @click="resetFilters">重置</Button><Button :loading="loading" @click="loadAudits()">刷新</Button></Space>
      </div>
      <a-alert v-if="error" :message="error" class="mb-4" show-icon type="error" />
      <a-table :columns="columns" :data-source="audits" :loading="loading" :pagination="false" :scroll="{ x: 1400 }" row-key="id">
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'createdAt'"><span class="text-xs">{{ formatDate(record.createdAt) }}</span></template>
          <template v-else-if="column.key === 'user'"><div class="font-medium">{{ record.displayName || record.username }}</div><div class="text-xs text-muted-foreground">{{ record.username }}</div></template>
          <template v-else-if="column.key === 'tenant'"><div class="text-xs">{{ record.tenantName || '-' }}</div><div class="text-xs text-muted-foreground">{{ record.tenantCode || record.tenantId || '-' }}</div></template>
          <template v-else-if="column.key === 'action'"><div class="font-mono text-xs">{{ record.method }} {{ record.action }}</div><div class="truncate text-xs text-muted-foreground" :title="record.route || record.path">{{ record.route || record.path }}</div></template>
          <template v-else-if="column.key === 'resource'"><div>{{ record.resourceType || '-' }}</div><div class="truncate text-xs text-muted-foreground">{{ record.resourceId || '-' }}</div></template>
          <template v-else-if="column.key === 'result'"><Tag :color="record.success ? 'green' : 'red'">{{ record.success ? '成功' : '失败' }}</Tag><div class="mt-1 text-xs text-muted-foreground">{{ record.statusCode }}</div></template>
          <template v-else-if="column.key === 'latencyMs'"><span class="text-xs">{{ record.latencyMs }} ms</span></template>
          <template v-else-if="column.key === 'path'"><span class="block max-w-[220px] truncate font-mono text-xs" :title="record.path || record.route">{{ record.path || record.route || '-' }}</span></template>
          <template v-else-if="column.key === 'actions'"><a-button type="link" @click="openDetail(record)">详情</a-button></template>
        </template>
      </a-table>
      <div class="mt-4 flex flex-wrap items-center justify-between gap-3"><span class="text-sm text-muted-foreground">第 {{ page }} / {{ pageCount }} 页 · 共 {{ total }} 条记录</span><a-pagination :current="page" :page-size="pageSize" :page-size-options="['20', '50', '100']" :show-size-changer="true" :total="total" size="small" @change="(nextPage: number, nextSize: number) => { pageSize = nextSize; loadAudits(nextPage); }" /></div>
    </Card>

    <a-modal
      :footer="null"
      :open="Boolean(selectedAudit)"
      title="审计详情"
      :width="820"
      wrap-class-name="audit-detail-modal"
      @cancel="selectedAudit = null"
    >
      <template v-if="selectedAudit">
        <div class="audit-detail min-w-0">
          <div class="audit-detail-grid min-w-0">
            <Card class="audit-detail-card min-w-0" size="small">
              <div class="text-muted-foreground text-xs">操作账号</div>
              <div class="audit-detail-text mt-1 font-medium">{{ selectedAudit.displayName || selectedAudit.username }}</div>
              <div class="audit-detail-text text-xs text-muted-foreground">{{ selectedAudit.username }} / {{ selectedAudit.userId }}</div>
            </Card>
            <Card class="audit-detail-card min-w-0" size="small">
              <div class="text-muted-foreground text-xs">租户空间</div>
              <div class="audit-detail-text mt-1 font-medium">{{ selectedAudit.tenantName || selectedAudit.tenantId }}</div>
              <div class="audit-detail-text text-xs text-muted-foreground">{{ selectedAudit.tenantCode || selectedAudit.tenantId }}</div>
            </Card>
            <Card class="audit-detail-card min-w-0" size="small">
              <div class="text-muted-foreground text-xs">请求动作</div>
              <div class="audit-detail-text mt-1 font-mono text-xs">{{ selectedAudit.method }} {{ selectedAudit.action }}</div>
              <div class="audit-detail-text text-xs text-muted-foreground">{{ selectedAudit.route || selectedAudit.path }}</div>
            </Card>
            <Card class="audit-detail-card min-w-0" size="small">
              <div class="text-muted-foreground text-xs">执行结果</div>
              <div class="audit-detail-text mt-1">
                <Tag :color="selectedAudit.success ? 'green' : 'red'">{{ selectedAudit.success ? '成功' : '失败' }}</Tag>
                {{ selectedAudit.statusCode }} · {{ selectedAudit.latencyMs }}ms
              </div>
            </Card>
          </div>
          <a-alert v-if="selectedAudit.error" :message="selectedAudit.error" class="mt-4" type="error" />
          <div class="audit-detail-section mt-4">
            <div class="mb-1 font-medium">请求参数</div>
            <pre class="audit-detail-pre">{{ prettyJson(selectedAudit.requestJson) }}</pre>
          </div>
          <div class="audit-detail-section mt-4">
            <div class="mb-1 font-medium">查询参数</div>
            <pre class="audit-detail-pre">{{ prettyJson(selectedAudit.queryJson) }}</pre>
          </div>
          <div class="audit-detail-section mt-4">
            <div class="mb-1 font-medium">请求环境</div>
            <pre class="audit-detail-pre">{{ selectedAudit.userAgent || '-' }}</pre>
          </div>
        </div>
      </template>
    </a-modal>
  </Page>
</template>

<style scoped>
.audit-detail,
.audit-detail-grid,
.audit-detail-section,
.audit-detail-card {
  min-width: 0;
  max-width: 100%;
}

.audit-detail {
  overflow-x: hidden;
}

.audit-detail-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 1rem;
}

.audit-detail-card {
  overflow: hidden;
}

.audit-detail-card :deep(.ant-card-body) {
  min-width: 0;
}

.audit-detail-text {
  min-width: 0;
  overflow-wrap: anywhere;
  word-break: break-word;
}

.audit-detail-pre {
  box-sizing: border-box;
  width: 100%;
  max-width: 100%;
  min-width: 0;
  max-height: 14rem;
  margin: 0;
  overflow: auto;
  border-radius: 0.375rem;
  padding: 0.75rem;
  background: hsl(var(--muted));
  font-size: 0.75rem;
  line-height: 1.5;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  word-break: break-word;
}

:deep(.audit-detail-modal .ant-modal) {
  max-width: calc(100vw - 2rem);
}

:deep(.audit-detail-modal .ant-modal-content),
:deep(.audit-detail-modal .ant-modal-body) {
  min-width: 0;
  max-width: 100%;
  overflow-x: hidden;
}

@media (max-width: 640px) {
  :deep(.audit-detail-modal .ant-modal) {
    width: calc(100vw - 2rem) !important;
    margin: 1rem auto;
  }

  .audit-detail-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
