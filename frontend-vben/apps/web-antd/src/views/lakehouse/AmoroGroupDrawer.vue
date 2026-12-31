<script lang="ts" setup>
import { computed } from 'vue';

import { Tag } from 'ant-design-vue';

import type {
  AmoroNativeOptimizerGroup,
  AmoroNativeTable,
} from '#/lakehouse-api';

const props = defineProps<{
  open: boolean;
  group: AmoroNativeOptimizerGroup | null;
  tables?: AmoroNativeTable[];
}>();

const emit = defineEmits<{
  (event: 'update:open', value: boolean): void;
}>();

const statusLabels: Record<string, string> = {
  pending: '等待中',
  idle: '空闲',
  planning: '规划中',
  major: 'Major 合并',
  minor: 'Minor 合并',
  full: 'Full 合并',
  committing: '提交中',
  running: '运行中',
  success: '成功',
  failed: '失败',
  inactive: '无执行器',
  paused: '已暂停',
  error: '异常',
  unknown: '未知',
};

const propertyEntries = computed(() =>
  Object.entries(props.group?.properties ?? {}).sort(([left], [right]) => left.localeCompare(right)),
);

const groupTables = computed(() => {
  if (!props.group) return [];
  return (props.tables ?? [])
    .filter((table) => table.optimizerGroup === props.group?.name)
    .sort((left, right) =>
      `${left.catalog}.${left.database}.${left.table}`.localeCompare(
        `${right.catalog}.${right.database}.${right.table}`,
      ),
    );
});

function normalizeStatus(status?: string) {
  return status?.trim().toLowerCase() || 'unknown';
}

function statusLabel(status?: string) {
  const normalized = normalizeStatus(status);
  return statusLabels[normalized] || status || '未知';
}

function statusColor(status?: string) {
  const normalized = normalizeStatus(status);
  if (normalized === 'success' || normalized === 'running') return 'green';
  if (normalized === 'failed' || normalized === 'error') return 'red';
  if (normalized === 'pending' || normalized === 'planning' || normalized === 'paused') return 'orange';
  if (normalized === 'committing' || normalized === 'major' || normalized === 'minor' || normalized === 'full' || normalized === 'idle') return 'blue';
  return 'default';
}

function formatCount(value?: number) {
  if (value === undefined || value === null || !Number.isFinite(value)) return '-';
  return value.toLocaleString('zh-CN');
}

function closeDrawer() {
  emit('update:open', false);
}
</script>

<template>
  <a-drawer
    :open="open"
    :title="group ? group.name : '优化组详情'"
    :width="520"
    destroy-on-close
    @close="closeDrawer"
  >
    <div v-if="group" class="amoro-group-drawer">
      <a-descriptions :column="1" bordered size="small">
        <a-descriptions-item label="状态">
          <Tag :color="statusColor(group.status)">{{ statusLabel(group.status) }}</Tag>
        </a-descriptions-item>
        <a-descriptions-item label="容器">{{ group.container || '-' }}</a-descriptions-item>
        <a-descriptions-item label="执行器数">{{ formatCount(group.optimizerCount) }}</a-descriptions-item>
        <a-descriptions-item label="数据表数">{{ formatCount(group.tableCount) }}</a-descriptions-item>
        <a-descriptions-item label="优化组 ID">
          <code class="id-text">{{ group.id || group.name }}</code>
        </a-descriptions-item>
      </a-descriptions>

      <div class="drawer-section">
        <h3>属性</h3>
        <a-descriptions v-if="propertyEntries.length" :column="1" bordered size="small">
          <a-descriptions-item v-for="[key, value] in propertyEntries" :key="key" :label="key">
            {{ value }}
          </a-descriptions-item>
        </a-descriptions>
        <div v-else class="empty-hint">暂无属性</div>
      </div>

      <div class="drawer-section">
        <h3>数据表</h3>
        <div v-if="groupTables.length" class="group-table-list">
          <div v-for="item in groupTables" :key="`${item.catalog}.${item.database}.${item.table}`" class="group-table-item">
            <code class="id-text">{{ item.catalog }}.{{ item.database }}.{{ item.table }}</code>
            <Tag>{{ statusLabel(item.status) }}</Tag>
          </div>
        </div>
        <div v-else class="empty-hint">该优化组暂无数据表</div>
      </div>
    </div>
  </a-drawer>
</template>

<style scoped>
.amoro-group-drawer {
  display: flex;
  flex-direction: column;
  gap: 20px;
}
.drawer-section h3 {
  font-size: 14px;
  font-weight: 600;
  margin: 0 0 10px;
}
.empty-hint {
  border: 1px dashed hsl(var(--border));
  color: hsl(var(--muted-foreground));
  font-size: 13px;
  padding: 14px;
  text-align: center;
}
.group-table-list {
  border: 1px solid hsl(var(--border));
  display: flex;
  flex-direction: column;
}
.group-table-item {
  align-items: center;
  display: flex;
  gap: 12px;
  justify-content: space-between;
  padding: 8px 12px;
}
.group-table-item + .group-table-item {
  border-top: 1px solid hsl(var(--border));
}
.id-text {
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
}
</style>
