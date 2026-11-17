<template>
  <div class="mock-chart">
    <div class="mock-chart-legend">
      <span v-for="item in series" :key="item.name" class="mock-chart-legend-item">
        <i :style="{ background: item.color }"></i>
        <span>{{ item.name }}</span>
        <b>{{ formatValue(item.values[item.values.length - 1]) }}</b>
      </span>
    </div>

    <div class="mock-chart-plot" :style="{ height: `${height}px` }">
      <div class="mock-chart-y">
        <span v-for="tick in yTicks" :key="`y-${tick.value}`" :style="{ bottom: `${tick.percent}%` }">
          {{ tick.label }}
        </span>
      </div>

      <svg class="mock-chart-svg" viewBox="0 0 100 100" preserveAspectRatio="none" role="img" :aria-label="ariaLabel">
        <line
          v-for="tick in yTicks"
          :key="`grid-${tick.value}`"
          class="mock-chart-grid-line"
          x1="0"
          x2="100"
          :y1="tick.percent"
          :y2="tick.percent"
          vector-effect="non-scaling-stroke"
        />
        <path
          v-for="item in renderedSeries"
          :key="item.name"
          :d="item.path"
          :stroke="item.color"
          :stroke-dasharray="item.dashed ? '3 3' : undefined"
          fill="none"
          stroke-width="1.6"
          vector-effect="non-scaling-stroke"
          stroke-linejoin="round"
          stroke-linecap="round"
        />
      </svg>

      <div class="mock-chart-x">
        <span v-for="label in xLabels" :key="label">{{ label }}</span>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import { computed } from 'vue'

import {
  formatCount,
  formatMilliseconds,
  formatSeconds
} from '../../utils/jobObservability'

export interface MockChartSeries {
  name: string
  color: string
  values: number[]
  dashed?: boolean
}

const props = withDefaults(
  defineProps<{
    series: MockChartSeries[]
    height?: number
    unit?: 'seconds' | 'records' | 'milliseconds'
    xLabels?: string[]
    ariaLabel?: string
  }>(),
  {
    height: 190,
    unit: 'seconds',
    xLabels: () => ['-3h', '-2h', '-1h', '-30m', '现在'],
    ariaLabel: '指标趋势图'
  }
)

const chartMax = computed(() => {
  const values = props.series.flatMap((item) => item.values).filter((value) => Number.isFinite(value))
  const max = Math.max(...values, 0.001)
  return niceCeil(max * 1.08)
})

const yTicks = computed(() => {
  const max = chartMax.value
  return [0, 0.25, 0.5, 0.75, 1].map((ratio) => {
    const value = max * ratio
    return {
      value,
      percent: 100 - ratio * 100,
      label: formatValue(value)
    }
  })
})

const renderedSeries = computed(() =>
  props.series.map((item) => ({
    ...item,
    path: buildPath(item.values, chartMax.value)
  }))
)

function buildPath(values: number[], max: number) {
  if (values.length === 0) {
    return ''
  }
  if (values.length === 1) {
    const y = 100 - (values[0] / max) * 100
    return `M 0 ${y.toFixed(2)} L 100 ${y.toFixed(2)}`
  }
  return values
    .map((value, index) => {
      const x = (index / (values.length - 1)) * 100
      const y = 100 - (Math.min(value, max) / max) * 100
      return `${index === 0 ? 'M' : 'L'} ${x.toFixed(2)} ${y.toFixed(2)}`
    })
    .join(' ')
}

function niceCeil(value: number) {
  if (!Number.isFinite(value) || value <= 0) {
    return 1
  }
  const exponent = Math.floor(Math.log10(value))
  const base = 10 ** exponent
  const normalized = value / base
  const nice = normalized <= 1 ? 1 : normalized <= 2 ? 2 : normalized <= 5 ? 5 : 10
  return nice * base
}

function formatValue(value: number) {
  if (props.unit === 'records') {
    return formatCount(value)
  }
  if (props.unit === 'milliseconds') {
    return formatMilliseconds(value)
  }
  return formatSeconds(value)
}
</script>
