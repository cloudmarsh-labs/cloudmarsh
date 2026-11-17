<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';
import { useRouter } from 'vue-router';

import { Page } from '@vben/common-ui';
import { Button, Card, Modal, Space, Tag, message } from 'ant-design-vue';

import {
  api,
  type CreateDAGPayload,
  type DAGRunStatus,
  type DAGStatus,
  type DAGWorkflow,
  type UpdateDAGPayload,
} from '#/lakehouse-api';

const router = useRouter();
const loading = ref(false);
const error = ref('');
const search = ref('');
const dags = ref<DAGWorkflow[]>([]);
const total = ref(0);
const page = ref(1);
const pageSize = ref(20);
const modalOpen = ref(false);
const submitting = ref(false);
const editingId = ref<string | null>(null);
const form = reactive<UpdateDAGPayload>({
  name: '',
  description: '',
  status: 'draft',
  schedule: { enabled: false, cron: '' },
});

const columns = [
  { title: '名称', key: 'name', width: 260 },
  { title: '状态', key: 'status', width: 100 },
  { title: '调度', key: 'schedule', width: 150 },
  { title: '最近运行', key: 'lastRun', width: 120 },
  { title: '更新时间', key: 'updatedAt', width: 170 },
  { title: '操作', key: 'actions', width: 180, fixed: 'right' as const },
];

const pageCount = computed(() => Math.max(1, Math.ceil(total.value / pageSize.value)));

async function loadDags(nextPage = page.value) {
  loading.value = true;
  error.value = '';
  try {
    const result = await api.getDAGsPage(nextPage, pageSize.value, search.value);
    dags.value = result.items ?? [];
    total.value = Number(result.total ?? 0);
    page.value = Number(result.page ?? nextPage);
    pageSize.value = Number(result.pageSize ?? pageSize.value);
  } catch (cause) {
    dags.value = [];
    total.value = 0;
    error.value = cause instanceof Error ? cause.message : 'DAG 列表加载失败';
    message.error(error.value);
  } finally {
    loading.value = false;
  }
}

function applySearch() {
  page.value = 1;
  void loadDags(1);
}

function handlePageChange(nextPage: number, nextPageSize: number) {
  pageSize.value = nextPageSize;
  void loadDags(nextPage);
}

function resetForm() {
  form.name = '';
  form.description = '';
  form.status = 'draft';
  form.schedule.enabled = false;
  form.schedule.cron = '';
}

function openCreate() {
  editingId.value = null;
  resetForm();
  modalOpen.value = true;
}

function openEdit(dag: DAGWorkflow) {
  editingId.value = dag.id;
  form.name = dag.name;
  form.description = dag.description ?? '';
  form.status = dag.status;
  form.schedule.enabled = Boolean(dag.schedule?.enabled);
  form.schedule.cron = dag.schedule?.cron ?? '';
  modalOpen.value = true;
}

function closeModal() {
  modalOpen.value = false;
  editingId.value = null;
}

async function submitForm() {
  if (!form.name.trim()) {
    message.warning('请输入 DAG 名称');
    return;
  }
  if (form.schedule.enabled && !form.schedule.cron.trim()) {
    message.warning('启用调度时请输入 Cron 表达式');
    return;
  }
  submitting.value = true;
  try {
    const isEditing = Boolean(editingId.value);
    const payload: UpdateDAGPayload = {
      name: form.name.trim(),
      description: form.description.trim(),
      status: form.status,
      schedule: {
        enabled: form.schedule.enabled,
        cron: form.schedule.enabled ? form.schedule.cron.trim() : '',
      },
    };
    const dag = editingId.value
      ? await api.updateDAG(editingId.value, payload)
      : await api.createDAG({
          name: payload.name,
          description: payload.description,
          schedule: payload.schedule,
        } satisfies CreateDAGPayload);
    message.success(isEditing ? 'DAG 配置已保存' : 'DAG 已创建');
    closeModal();
    await loadDags(page.value);
    if (!isEditing && dag.id) {
      // create 后仍停留列表，避免把用户带离当前筛选上下文。
      message.info('DAG 已创建，可从列表进入详情');
    }
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : 'DAG 保存失败');
  } finally {
    submitting.value = false;
  }
}

function confirmDelete(dag: DAGWorkflow) {
  Modal.confirm({
    title: '删除 DAG',
    content: `确认删除“${dag.name}”吗？这只会删除编排定义。`,
    okText: '确认删除',
    okType: 'danger',
    cancelText: '取消',
    async onOk() {
      await api.deleteDAG(dag.id);
      message.success('DAG 已删除');
      await loadDags(page.value);
    },
  });
}

function statusLabel(status: DAGStatus) {
  return { active: '启用', paused: '暂停', draft: '草稿' }[status] ?? status;
}

function statusColor(status: DAGStatus) {
  return { active: 'green', paused: 'orange', draft: 'default' }[status] ?? 'default';
}

function runLabel(status?: DAGRunStatus) {
  return status ? { pending: '等待中', running: '运行中', success: '成功', failed: '失败', canceled: '已取消' }[status] ?? status : '暂无记录';
}

function runColor(status?: DAGRunStatus) {
  const colors: Record<string, string> = { pending: 'blue', running: 'processing', success: 'green', failed: 'red', canceled: 'default' };
  return colors[status ?? ''] ?? 'default';
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-';
}

onMounted(() => loadDags());
</script>

<template>
  <Page title="DAG 编排">
    <Card :bordered="false">
      <div class="mb-3 flex items-center justify-between">
        <div class="flex items-center gap-2">
          <span class="text-base font-medium">DAG 列表</span>
          <Tag color="blue">{{ total }} 个 DAG</Tag>
        </div>
      </div>
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
        <a-input-search v-model:value="search" allow-clear placeholder="搜索 DAG 名称 / Job ID / 调度" style="width: 320px" @search="applySearch" />
        <Space>
          <Button :loading="loading" @click="loadDags()">刷新</Button>
          <Button type="primary" @click="openCreate">新建 DAG</Button>
        </Space>
      </div>
      <a-alert v-if="error" :message="error" class="mb-4" show-icon type="error" />
      <a-table
        :columns="columns"
        :data-source="dags"
        :loading="loading"
        :pagination="false"
        :scroll="{ x: 930 }"
        row-key="id"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'name'">
            <div class="min-w-0">
              <div class="truncate font-medium" :title="record.name">{{ record.name }}</div>
              <div class="truncate text-xs text-muted-foreground">{{ record.description || record.id }}</div>
            </div>
          </template>
          <template v-else-if="column.key === 'status'">
            <Tag :color="statusColor(record.status)">{{ statusLabel(record.status) }}</Tag>
          </template>
          <template v-else-if="column.key === 'schedule'">
            <span class="font-mono text-xs">{{ record.schedule?.enabled ? record.schedule.cron : '未启用' }}</span>
          </template>
          <template v-else-if="column.key === 'lastRun'">
            <Tag :color="runColor(record.lastRun?.status)">{{ runLabel(record.lastRun?.status) }}</Tag>
          </template>
          <template v-else-if="column.key === 'updatedAt'">
            <span class="text-xs">{{ formatDate(record.updatedAt) }}</span>
          </template>
          <template v-else-if="column.key === 'actions'">
            <Space :size="0">
              <a-button type="link" @click="router.push(`/lakehouse/dags/${record.id}`)">设计</a-button>
              <a-button type="link" @click="openEdit(record)">配置</a-button>
              <Button danger type="link" @click="confirmDelete(record)">删除</Button>
            </Space>
          </template>
        </template>
      </a-table>
      <div class="mt-4 flex flex-wrap items-center justify-between gap-3"><span class="text-sm text-muted-foreground">第 {{ page }} / {{ pageCount }} 页 · 共 {{ total }} 个 DAG</span><a-pagination :current="page" :page-size="pageSize" :page-size-options="['20', '50', '100']" :show-size-changer="true" :total="total" size="small" @change="handlePageChange" @show-size-change="handlePageChange" /></div>
    </Card>

    <a-modal :confirm-loading="submitting" :open="modalOpen" :title="editingId ? '编辑 DAG' : '新建 DAG'" @cancel="closeModal" @ok="submitForm">
      <a-form layout="vertical">
        <a-form-item label="名称" required><a-input v-model:value="form.name" autofocus placeholder="例如：订单同步编排" /></a-form-item>
        <a-form-item label="描述"><a-textarea v-model:value="form.description" :auto-size="{ minRows: 3, maxRows: 6 }" placeholder="描述这个 DAG 的业务用途" /></a-form-item>
        <a-form-item label="状态"><a-select v-model:value="form.status" class="w-full"><a-select-option value="draft">草稿</a-select-option><a-select-option value="active">启用</a-select-option><a-select-option value="paused">暂停</a-select-option></a-select></a-form-item>
        <a-form-item label="启用调度"><a-switch v-model:checked="form.schedule.enabled" /></a-form-item>
        <a-form-item v-if="form.schedule.enabled" label="Cron 表达式" required><a-input v-model:value="form.schedule.cron" placeholder="0 0 * * * ?" /></a-form-item>
      </a-form>
    </a-modal>
  </Page>
</template>
