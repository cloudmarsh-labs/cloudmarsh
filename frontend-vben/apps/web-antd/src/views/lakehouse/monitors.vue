<script lang="ts" setup>
import type { JobMonitor } from '#/lakehouse-api';

import { onMounted, ref } from 'vue';
import { useRouter } from 'vue-router';

import { Page } from '@vben/common-ui';
import { Button, Card, Tag, message } from 'ant-design-vue';

import { api } from '#/lakehouse-api';

const router = useRouter();
const loading = ref(false);
const monitors = ref<JobMonitor[]>([]);
const error = ref('');

async function load() {
  loading.value = true;
  error.value = '';
  try {
    monitors.value = await api.getJobMonitors();
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '运行监控加载失败';
    message.error(error.value);
  } finally {
    loading.value = false;
  }
}

onMounted(load);
</script>

<template>
  <Page title="运行监控">
    <template #extra>
      <Button :loading="loading" @click="load">刷新</Button>
    </template>
    <a-alert v-if="error" class="mb-4" :message="error" show-icon type="error" />
    <Card :bordered="false">
      <a-table
        :columns="[
          { title: '任务', key: 'job', width: 260 },
          { title: '状态', key: 'status', width: 110 },
          { title: '命名空间', dataIndex: 'namespace', key: 'namespace', width: 160 },
          { title: 'Flink REST 服务', key: 'service', width: 260 },
          { title: '可用性', key: 'available', width: 120 },
          { title: '调度', key: 'schedule', width: 160 },
          { title: '更新时间', dataIndex: 'updatedAt', key: 'updatedAt', width: 180 },
          { title: '操作', key: 'actions', width: 120, fixed: 'right' },
        ]"
        :data-source="monitors"
        :loading="loading"
        :pagination="false"
        :scroll="{ x: 1250 }"
        row-key="jobId"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'job'">
            <div class="font-medium">{{ record.jobName }}</div>
            <div class="text-xs text-muted-foreground">{{ record.jobId }}</div>
          </template>
          <template v-else-if="column.key === 'status'">
            <Tag>{{ record.status }}</Tag>
          </template>
          <template v-else-if="column.key === 'service'">
            <div class="truncate text-xs" :title="record.serviceUrl">{{ record.serviceName }}</div>
            <div class="truncate text-xs text-muted-foreground">{{ record.serviceUrl }}</div>
          </template>
          <template v-else-if="column.key === 'available'">
            <Tag :color="record.available ? 'green' : 'default'">{{ record.available ? '可用' : '不可用' }}</Tag>
          </template>
          <template v-else-if="column.key === 'schedule'">
            <span class="text-xs">{{ record.schedule?.enabled ? record.schedule.cron : '未启用' }}</span>
          </template>
          <template v-else-if="column.key === 'actions'">
            <Button type="link" @click="router.push(`/lakehouse/jobs/${record.jobId}`)">任务详情</Button>
          </template>
        </template>
      </a-table>
    </Card>
  </Page>
</template>
