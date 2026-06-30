<template>
  <a-drawer
    class="job-config-drawer lakehouse-asset-drawer"
    :open="open"
    :width="840"
    destroy-on-close
    @close="$emit('close')"
  >
    <template #title>
      <span>{{ asset?.path || '湖仓资产详情' }}</span>
    </template>

    <a-spin :spinning="loading">
      <div v-if="asset" class="stack lakehouse-asset-body">
        <section class="lakehouse-asset-section lakehouse-asset-section--hero">
          <div class="lakehouse-asset-hero">
            <h2>{{ asset.path }}</h2>
            <span class="lakehouse-asset-quality" :class="`is-${asset.quality}`">{{ asset.qualityLabel }}</span>
          </div>
          <span class="lakehouse-asset-catalog">{{ asset.catalog }}</span>
          <div class="lakehouse-asset-meta-tags">
            <span class="lakehouse-asset-meta-tag">
              唯一键
              <strong>{{ primaryKeySummary }}</strong>
            </span>
            <span class="lakehouse-asset-meta-tag">
              分区键
              <strong>{{ partitionKeySummary }}</strong>
            </span>
          </div>
        </section>

        <section class="lakehouse-asset-section">
          <div class="lakehouse-asset-section-head">
            <h3>资产状态</h3>
            <span>{{ asset.description }}</span>
          </div>

          <div class="lakehouse-asset-kv">
            <div class="lakehouse-asset-kv-row">
              <span>最新写入</span>
              <strong>{{ asset.latestWriteDisplay }}</strong>
            </div>
            <div class="lakehouse-asset-kv-row">
              <span>行数</span>
              <strong>{{ asset.rowCountDisplay }}</strong>
            </div>
            <div class="lakehouse-asset-kv-row">
              <span>大小</span>
              <strong>{{ asset.sizeDisplay }}</strong>
            </div>
            <div class="lakehouse-asset-kv-row">
              <span>唯一键</span>
              <strong>{{ primaryKeySummary }}</strong>
            </div>
            <div class="lakehouse-asset-kv-row">
              <span>分区键</span>
              <strong>{{ partitionKeySummary }}</strong>
            </div>
            <div class="lakehouse-asset-kv-row">
              <span>负责人</span>
              <strong>{{ asset.owner }}</strong>
            </div>
            <div class="lakehouse-asset-kv-row">
              <span>业务域</span>
              <strong>{{ asset.domain }}</strong>
            </div>
            <div class="lakehouse-asset-kv-row">
              <span>来源任务</span>
              <strong>{{ asset.sourceName }}</strong>
            </div>
            <div class="lakehouse-asset-kv-row">
              <span>同步模式</span>
              <strong>{{ asset.sourceModeLabel }}</strong>
            </div>
          </div>
        </section>

        <section class="lakehouse-asset-section">
          <div class="lakehouse-asset-section-head">
            <div>
              <h3>质量检查</h3>
              <p class="lakehouse-asset-section-copy">展示最近一次聚合到资产视图里的基础检查结果。</p>
            </div>
            <span>{{ asset.checks.length }} 项</span>
          </div>

          <div v-if="asset.checks.length" class="lakehouse-asset-list">
            <div v-for="check in asset.checks" :key="check.key" class="lakehouse-asset-row">
              <div class="lakehouse-asset-row-main">
                <span class="lakehouse-asset-dot" :class="`is-${check.level}`"></span>
                <span class="lakehouse-asset-row-label">{{ check.label }}</span>
                <strong>{{ check.value }}</strong>
              </div>
              <span class="lakehouse-asset-row-time">
                {{ formatQualityCheckTime(check.updatedAt, asset.latestWriteDisplay) }}
              </span>
            </div>
          </div>
          <a-empty v-else description="暂无质量检查" />
        </section>

        <section class="lakehouse-asset-section">
          <div class="lakehouse-asset-section-head">
            <div>
              <h3>关联任务</h3>
              <p class="lakehouse-asset-section-copy">当前资产的来源任务和最近同步状态。</p>
            </div>
            <span>{{ asset.relatedTasks.length }} 个任务产出此资产</span>
          </div>

          <div v-if="asset.relatedTasks.length" class="lakehouse-asset-list">
            <div v-for="task in asset.relatedTasks" :key="task.id" class="lakehouse-asset-row">
              <div class="lakehouse-asset-task">
                <strong>{{ task.name }}</strong>
                <span>{{ task.modeLabel }}</span>
              </div>
              <span class="lakehouse-asset-task-status" :class="`is-${task.statusTone}`">{{ task.statusLabel }}</span>
            </div>
          </div>
          <a-empty v-else description="暂无关联任务" />
        </section>

        <section class="lakehouse-asset-section">
          <div class="lakehouse-asset-section-head">
            <div>
              <h3>字段</h3>
              <p class="lakehouse-asset-section-copy">字段详情按资产元数据按需加载。</p>
            </div>
            <span>{{ asset.fields.length }} 个字段</span>
          </div>

          <a-table
            class="ant-admin-table lakehouse-asset-fields"
            size="small"
            :columns="fieldColumns"
            :data-source="asset.fields"
            :pagination="false"
            :row-key="rowKey"
            :locale="{ emptyText: '暂无字段信息' }"
            :scroll="{ x: 560 }"
          >
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'name'">
                <span class="ant-code-text">{{ record.name }}</span>
              </template>
              <template v-else-if="column.key === 'role'">
                <div v-if="record.isPrimaryKey || record.isPartitionKey" class="lakehouse-asset-field-tags">
                  <a-tag v-if="record.isPrimaryKey" color="blue">唯一键</a-tag>
                  <a-tag v-if="record.isPartitionKey" color="gold">分区键</a-tag>
                </div>
                <span v-else class="ant-admin-muted">-</span>
              </template>
            </template>
          </a-table>
        </section>
      </div>

      <a-empty v-else class="lakehouse-asset-empty" description="未选择资产" />
    </a-spin>
  </a-drawer>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { TableColumnsType } from 'ant-design-vue'
import type { LakehouseAssetDetail } from './lakehouseAssetPresentation'

const fieldColumns: TableColumnsType<LakehouseAssetDetail['fields'][number]> = [
  { title: '字段名', key: 'name', dataIndex: 'name', width: 220 },
  { title: '类型', key: 'type', dataIndex: 'type', width: 220 },
  { title: '标记', key: 'role', width: 128 }
]

const props = defineProps<{
  open: boolean
  loading: boolean
  asset: LakehouseAssetDetail | null
}>()

defineEmits<{
  (event: 'close'): void
}>()

const primaryKeyNames = computed(() =>
  (props.asset?.fields ?? []).filter((field) => field.isPrimaryKey).map((field) => field.name)
)

const partitionKeyNames = computed(() => {
  const fieldKeys = (props.asset?.fields ?? []).filter((field) => field.isPartitionKey).map((field) => field.name)
  if (fieldKeys.length) {
    return fieldKeys
  }
  return props.asset?.partitionKeys?.length ? props.asset.partitionKeys : []
})

const primaryKeySummary = computed(() => primaryKeyNames.value.join(', ') || '未配置')
const partitionKeySummary = computed(() => partitionKeyNames.value.join(', ') || '未配置')
const shanghaiDateTimeFormatter = new Intl.DateTimeFormat('zh-CN', {
  timeZone: 'Asia/Shanghai',
  year: 'numeric',
  month: '2-digit',
  day: '2-digit',
  hour: '2-digit',
  minute: '2-digit',
  second: '2-digit',
  hour12: false
})

function rowKey(record: LakehouseAssetDetail['fields'][number]) {
  return record.name
}

function formatQualityCheckTime(value?: string, fallback?: string) {
  if (!value) {
    return fallback ?? '未知'
  }
  const timestamp = new Date(value).getTime()
  if (Number.isNaN(timestamp)) {
    return value
  }
  return shanghaiDateTimeFormatter.format(new Date(timestamp))
}
</script>

<style scoped>
:global(.lakehouse-asset-drawer .ant-drawer-header) {
  padding: 14px 20px;
}

:global(.lakehouse-asset-drawer .ant-drawer-title) {
  font-size: 14px;
  font-weight: 600;
}

:global(.lakehouse-asset-drawer .ant-drawer-body) {
  padding: 14px 20px 18px;
}

.lakehouse-asset-body {
  gap: 0;
}

.lakehouse-asset-section {
  min-width: 0;
  padding: 14px 0;
  border-top: 1px solid #e2e8f0;
}

.lakehouse-asset-section--hero {
  padding-top: 0;
  border-top: 0;
}

.lakehouse-asset-hero {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-bottom: 4px;
}

.lakehouse-asset-hero h2,
.lakehouse-asset-section-head h3 {
  margin: 0;
  color: #0f172a;
  font-weight: 700;
}

.lakehouse-asset-hero h2 {
  font-size: 14px;
  line-height: 1.45;
}

.lakehouse-asset-catalog,
.lakehouse-asset-section-head span,
.lakehouse-asset-section-copy,
.lakehouse-asset-kv-row span,
.lakehouse-asset-row-label,
.lakehouse-asset-row-time,
.lakehouse-asset-task span {
  color: #64748b;
  font-size: 11px;
}

.lakehouse-asset-meta-tags {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  margin-top: 8px;
}

.lakehouse-asset-meta-tag {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  border-radius: 999px;
  padding: 3px 10px;
  background: #f8fafc;
  color: #64748b;
  font-size: 11px;
}

.lakehouse-asset-meta-tag strong {
  color: #0f172a;
  font-size: 11px;
  font-weight: 600;
}

.lakehouse-asset-quality,
.lakehouse-asset-task-status {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: fit-content;
  max-width: 100%;
  border-radius: 999px;
  padding: 1px 8px;
  font-size: 11px;
  font-weight: 600;
  white-space: nowrap;
}

.lakehouse-asset-quality.is-healthy,
.lakehouse-asset-task-status.is-healthy {
  background: rgba(34, 197, 94, 0.12);
  color: #15803d;
}

.lakehouse-asset-quality.is-observing,
.lakehouse-asset-task-status.is-observing {
  background: rgba(245, 158, 11, 0.12);
  color: #b45309;
}

.lakehouse-asset-quality.is-error,
.lakehouse-asset-task-status.is-error {
  background: rgba(239, 68, 68, 0.12);
  color: #b91c1c;
}

.lakehouse-asset-quality.is-unknown,
.lakehouse-asset-task-status.is-unknown {
  background: rgba(148, 163, 184, 0.14);
  color: #475569;
}

.lakehouse-asset-section-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 8px;
}

.lakehouse-asset-section-head h3 {
  font-size: 14px;
  line-height: 1.45;
}

.lakehouse-asset-section-copy {
  margin: 0;
}

.lakehouse-asset-kv {
  display: grid;
}

.lakehouse-asset-kv-row {
  display: grid;
  grid-template-columns: 136px minmax(0, 1fr);
  gap: 12px;
  align-items: center;
  padding: 9px 0;
  border-bottom: 1px solid #eef2f7;
}

.lakehouse-asset-kv-row strong,
.lakehouse-asset-row-main strong,
.lakehouse-asset-task strong {
  color: #0f172a;
  font-size: 12px;
  line-height: 1.45;
}

.lakehouse-asset-list,
.lakehouse-asset-row,
.lakehouse-asset-row-main,
.lakehouse-asset-task {
  display: flex;
  align-items: center;
  gap: 8px;
}

.lakehouse-asset-list {
  flex-direction: column;
  align-items: stretch;
  gap: 0;
}

.lakehouse-asset-row {
  justify-content: space-between;
  padding: 9px 0;
  border-bottom: 1px solid #eef2f7;
}

.lakehouse-asset-row-main {
  min-width: 0;
  flex: 1;
}

.lakehouse-asset-task {
  display: grid;
  gap: 2px;
  min-width: 0;
}

.lakehouse-asset-task strong {
  overflow-wrap: anywhere;
  white-space: normal;
  word-break: break-word;
}

.lakehouse-asset-dot {
  width: 8px;
  height: 8px;
  border-radius: 999px;
  flex: none;
}

.lakehouse-asset-dot.is-healthy {
  background: #22c55e;
}

.lakehouse-asset-dot.is-observing {
  background: #f59e0b;
}

.lakehouse-asset-dot.is-error {
  background: #ef4444;
}

.lakehouse-asset-dot.is-unknown {
  background: #94a3b8;
}

.lakehouse-asset-row-time {
  white-space: nowrap;
}

.lakehouse-asset-fields :deep(.ant-table) {
  background: transparent;
}

.lakehouse-asset-field-tags {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}

.lakehouse-asset-fields :deep(.ant-table-thead > tr > th) {
  font-size: 11px;
  padding-top: 10px;
  padding-bottom: 10px;
}

.lakehouse-asset-fields :deep(.ant-table-tbody > tr > td) {
  font-size: 12px;
  padding-top: 9px;
  padding-bottom: 9px;
}

.lakehouse-asset-empty {
  padding: 24px 0;
}

@media (max-width: 900px) {
  .lakehouse-asset-section-head,
  .lakehouse-asset-row {
    align-items: flex-start;
    flex-direction: column;
  }

  .lakehouse-asset-kv-row {
    grid-template-columns: 1fr;
    gap: 4px;
  }

  .lakehouse-asset-row-time,
  .lakehouse-asset-task-status {
    white-space: normal;
  }
}
</style>
