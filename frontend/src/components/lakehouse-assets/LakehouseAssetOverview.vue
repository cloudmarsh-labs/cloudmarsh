<template>
  <section class="asset-overview" aria-label="湖仓资产概览">
    <div v-for="metric in metrics" :key="metric.key" class="asset-overview-metric" :class="`is-${metric.tone}`">
      <span class="asset-overview-icon" aria-hidden="true">
        <component :is="metric.icon" />
      </span>
      <div class="asset-overview-copy">
        <span>{{ metric.label }}</span>
        <a-skeleton-input v-if="loading && !overview" active size="small" />
        <strong v-else>{{ metric.value }}</strong>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import {
  DatabaseOutlined,
  RiseOutlined,
  TableOutlined,
  WarningOutlined
} from '@ant-design/icons-vue'
import type { LakehouseAssetOverview } from '../../types/lakehouse-assets'

const props = defineProps<{
  overview: LakehouseAssetOverview | null
  loading: boolean
}>()

const metrics = computed(() => {
  const value = props.overview
  return [
    {
      key: 'totalRows',
      label: '总记录数',
      value: value ? formatMetricNumber(value.totalRows) : '--',
      icon: DatabaseOutlined,
      tone: 'primary'
    },
    {
      key: 'tableCount',
      label: '表数量',
      value: value ? formatInteger(value.tableCount) : '--',
      icon: TableOutlined,
      tone: 'neutral'
    },
    {
      key: 'todayIncrement',
      label: '今日增量',
      value: value ? formatSignedMetricNumber(value.todayIncrement) : '--',
      icon: RiseOutlined,
      tone: 'success'
    },
    {
      key: 'errorTableCount',
      label: '异常表数量',
      value: value ? formatInteger(value.errorTableCount) : '--',
      icon: WarningOutlined,
      tone: value?.errorTableCount ? 'warning' : 'neutral'
    }
  ]
})

function formatSignedMetricNumber(value: number) {
  if (value === 0) return '0'
  return `${value > 0 ? '+' : '-'}${formatMetricNumber(Math.abs(value))}`
}

function formatMetricNumber(value: number) {
  const absolute = Math.abs(value)
  if (absolute >= 100_000_000) return `${formatUnit(value / 100_000_000)}亿`
  if (absolute >= 10_000) return `${formatUnit(value / 10_000)}万`
  return formatInteger(value)
}

function formatUnit(value: number) {
  return new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 2, useGrouping: false }).format(value)
}

function formatInteger(value: number) {
  return new Intl.NumberFormat('zh-CN', { maximumFractionDigits: 0 }).format(value)
}
</script>

<style scoped>
.asset-overview {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  min-width: 0;
  overflow: hidden;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  background: #ffffff;
  box-shadow: 0 8px 24px rgba(15, 23, 42, 0.05);
}

.asset-overview-metric {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
  min-height: 92px;
  padding: 18px 20px;
  border-right: 1px solid #e2e8f0;
}

.asset-overview-metric:last-child {
  border-right: 0;
}

.asset-overview-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex: 0 0 38px;
  width: 38px;
  height: 38px;
  border-radius: 8px;
  color: #475569;
  background: #f1f5f9;
  font-size: 18px;
}

.asset-overview-copy {
  display: grid;
  gap: 4px;
  min-width: 0;
}

.asset-overview-copy > span {
  color: #64748b;
  font-size: 13px;
}

.asset-overview-copy strong {
  overflow-wrap: anywhere;
  color: #0f172a;
  font-size: 24px;
  line-height: 1.2;
}

.asset-overview-copy :deep(.ant-skeleton-input) {
  width: 88px;
  min-width: 88px;
  height: 28px;
}

.asset-overview-metric.is-primary .asset-overview-icon {
  color: #2563eb;
  background: #eff6ff;
}

.asset-overview-metric.is-success .asset-overview-icon {
  color: #059669;
  background: #ecfdf5;
}

.asset-overview-metric.is-warning .asset-overview-icon {
  color: #d97706;
  background: #fffbeb;
}

.asset-overview-metric.is-danger .asset-overview-icon {
  color: #dc2626;
  background: #fef2f2;
}

@media (max-width: 1100px) {
  .asset-overview {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .asset-overview-metric:nth-child(2n) {
    border-right: 0;
  }

  .asset-overview-metric:nth-child(-n + 2) {
    border-bottom: 1px solid #e2e8f0;
  }
}

@media (max-width: 680px) {
  .asset-overview {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .asset-overview-metric {
    min-height: 82px;
    padding: 14px;
  }

  .asset-overview-copy strong {
    font-size: 20px;
  }
}
</style>
