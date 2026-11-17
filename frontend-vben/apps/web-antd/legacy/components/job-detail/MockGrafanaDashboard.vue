<template>
  <div class="mock-gf">
    <header class="mock-gf-topbar">
      <div class="mock-gf-brand">
        <span class="mock-gf-logo">G</span>
        <div class="mock-gf-brand-copy">
          <strong>Flink CDC</strong>
          <span>/ {{ grafana.title }}</span>
        </div>
      </div>
      <div class="mock-gf-controls">
        <span class="mock-gf-variable">
          <span class="mock-gf-variable-label">任务</span>
          <b>{{ grafana.jobName }}</b>
        </span>
        <span class="mock-gf-control">
          <ClockCircleOutlined />
          Last 3 hours
          <em>CST</em>
        </span>
        <span class="mock-gf-control">
          <ReloadOutlined />
          Refresh
          <em>{{ grafana.refresh }}</em>
        </span>
      </div>
    </header>

    <div class="mock-gf-body">
      <div class="mock-gf-row-title">
        <DownOutlined />
        <span>数据流通</span>
      </div>

      <div class="mock-gf-stats">
        <article v-for="stat in stats" :key="stat.label" class="mock-gf-stat" :class="`is-${stat.tone}`">
          <span class="mock-gf-stat-label">{{ stat.label }}</span>
          <strong>{{ stat.value }}</strong>
        </article>
      </div>

      <section class="mock-gf-panel">
        <header class="mock-gf-panel-head">
          <span>数据通路</span>
          <i>Source → Flink → Iceberg</i>
        </header>
        <div class="mock-gf-flow">
          <div class="mock-gf-flow-node is-source">
            <span class="mock-gf-flow-tag">源</span>
            <strong>MySQL</strong>
            <b>{{ formatCount(flink.throughputInPerSecond) }} 行/s</b>
            <small>吐出行</small>
          </div>
          <div class="mock-gf-flow-link">
            <span>拉取延迟</span>
            <b>{{ formatSeconds(flink.sourceLagSeconds) }}</b>
            <i :style="{ width: flowWidth(flink.sourceLagSeconds) }"></i>
          </div>
          <div class="mock-gf-flow-node is-flink">
            <span class="mock-gf-flow-tag">计算</span>
            <strong>Flink</strong>
            <b>{{ formatPercent(flink.operators[0]?.busyPercent) }}</b>
            <small>忙碌</small>
          </div>
          <div class="mock-gf-flow-link is-sink">
            <span>写出延迟</span>
            <b>{{ formatSeconds(flink.emitLagSeconds) }}</b>
            <i :style="{ width: flowWidth(flink.emitLagSeconds) }"></i>
          </div>
          <div class="mock-gf-flow-node is-sink">
            <span class="mock-gf-flow-tag">湖仓</span>
            <strong>Iceberg</strong>
            <b>{{ formatCount(flink.commits.pending) }}</b>
            <small>待提交</small>
          </div>
        </div>
      </section>

      <div class="mock-gf-grid">
        <section class="mock-gf-panel">
          <header class="mock-gf-panel-head">
            <span>源延迟</span>
            <i>{{ grafana.jobName }}</i>
          </header>
          <MockTimeSeriesChart :series="lagSeries" :height="210" unit="seconds" />
        </section>

        <section class="mock-gf-panel">
          <header class="mock-gf-panel-head">
            <span>写入吞吐</span>
            <i>records / second</i>
          </header>
          <MockTimeSeriesChart :series="throughputSeries" :height="210" unit="records" />
        </section>
      </div>

      <div class="mock-gf-grid">
        <section class="mock-gf-panel">
          <header class="mock-gf-panel-head">
            <span>Checkpoint</span>
            <i>最近 12 次</i>
          </header>
          <div class="mock-gf-checkpoints">
            <span
              v-for="point in flink.checkpoints.history"
              :key="point.at"
              class="mock-gf-checkpoint-bar"
              :style="{ height: checkpointHeight(point.durationMs) }"
              :title="`${formatMilliseconds(point.durationMs)} · ${formatBytes(point.sizeBytes)}`"
            ></span>
          </div>
          <div class="mock-gf-checkpoint-meta">
            <span>最近耗时 <b>{{ formatMilliseconds(flink.checkpoints.lastDurationMs) }}</b></span>
            <span>最近大小 <b>{{ formatBytes(flink.checkpoints.lastSizeBytes) }}</b></span>
            <span>已完成 <b>{{ formatCount(flink.checkpoints.completed) }}</b></span>
          </div>
        </section>

        <section class="mock-gf-panel">
          <header class="mock-gf-panel-head">
            <span>当前任务</span>
            <i>Prometheus job_name</i>
          </header>
          <table class="mock-gf-table">
            <thead>
              <tr>
                <th>任务</th>
                <th>拉取延迟</th>
                <th>待提交</th>
                <th>提交失败</th>
                <th>错误</th>
              </tr>
            </thead>
            <tbody>
              <tr>
                <td class="mock-gf-table-job">{{ flink.jobName }}</td>
                <td>{{ formatSeconds(flink.sourceLagSeconds) }}</td>
                <td>{{ formatCount(flink.commits.pending) }}</td>
                <td>{{ formatCount(flink.commits.failed) }}</td>
                <td>{{ formatCount(totalErrors) }}</td>
              </tr>
            </tbody>
          </table>
          <div class="mock-gf-legend">
            <span><i class="is-green"></i>正常</span>
            <span><i class="is-yellow"></i>关注</span>
            <span><i class="is-red"></i>异常</span>
          </div>
        </section>
      </div>

      <footer class="mock-gf-footer">
        <span>数据源 Prometheus</span>
        <span>看板 {{ grafana.dashboardUid }}</span>
        <span>变量 job_name = {{ grafana.jobName }}</span>
      </footer>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { ClockCircleOutlined, DownOutlined, ReloadOutlined } from '@ant-design/icons-vue'

import type { FlinkJobSummary, GrafanaDashboardRef } from '../../types/job-observability'
import {
  formatBytes,
  formatCount,
  formatMilliseconds,
  formatPercent,
  formatSeconds
} from '../../utils/jobObservability'
import MockTimeSeriesChart from './MockTimeSeriesChart.vue'

const props = defineProps<{
  flink: FlinkJobSummary
  grafana: GrafanaDashboardRef
}>()

const totalErrors = computed(
  () =>
    props.flink.errors.source +
    props.flink.errors.sinkWrite +
    props.flink.errors.send +
    props.flink.errors.schemaFailed
)

const stats = computed(() => {
  const flink = props.flink
  return [
    { label: '拉取延迟', value: formatSeconds(flink.sourceLagSeconds), tone: 'green' },
    { label: '写出延迟', value: formatSeconds(flink.emitLagSeconds), tone: 'green' },
    { label: '源空闲', value: formatSeconds(flink.sourceIdleSeconds), tone: 'green' },
    { label: '待提交', value: formatCount(flink.commits.pending), tone: flink.commits.pending > 0 ? 'yellow' : 'green' },
    { label: '提交失败', value: formatCount(flink.commits.failed), tone: flink.commits.failed > 0 ? 'red' : 'green' },
    { label: '提交成功', value: formatCount(flink.commits.successful), tone: 'blue' },
    { label: '提交重试', value: formatCount(flink.commits.retried), tone: flink.commits.retried > 0 ? 'yellow' : 'green' },
    { label: '进行中CP', value: formatCount(flink.checkpoints.inProgress), tone: 'green' },
    { label: '源错误', value: formatCount(flink.errors.source), tone: flink.errors.source > 0 ? 'red' : 'green' },
    { label: '写入错误', value: formatCount(flink.errors.sinkWrite), tone: flink.errors.sinkWrite > 0 ? 'red' : 'green' },
    { label: '发送错误', value: formatCount(flink.errors.send), tone: flink.errors.send > 0 ? 'red' : 'green' },
    {
      label: 'DDL失败',
      value: formatCount(flink.errors.schemaFailed + flink.errors.schemaIgnored),
      tone: flink.errors.schemaFailed + flink.errors.schemaIgnored > 0 ? 'red' : 'green'
    },
    { label: 'CP耗时', value: formatMilliseconds(flink.checkpoints.lastDurationMs), tone: 'green' },
    { label: 'CP失败', value: formatCount(flink.checkpoints.failed), tone: flink.checkpoints.failed > 0 ? 'red' : 'green' },
    { label: '已完成CP', value: formatCount(flink.checkpoints.completed), tone: 'blue' },
    { label: '重启次数', value: formatCount(flink.restarts), tone: flink.restarts > 0 ? 'yellow' : 'green' }
  ]
})

const lagSeries = computed(() => {
  const flink = props.flink
  const emitRatio = flink.sourceLagSeconds && flink.emitLagSeconds ? flink.emitLagSeconds / flink.sourceLagSeconds : 1.02
  return [
    { name: '拉取延迟', color: '#73bf69', values: flink.lagHistory },
    { name: '写出延迟', color: '#5794f2', values: flink.lagHistory.map((value) => value * emitRatio) },
    {
      name: '源空闲',
      color: '#b877d9',
      values: flink.lagHistory.map(() => flink.sourceIdleSeconds ?? 0)
    }
  ]
})

const throughputSeries = computed(() => {
  const flink = props.flink
  return [
    { name: 'Source 吞吐', color: '#f2cc0c', values: flink.throughputHistory },
    {
      name: 'Sink 吞吐',
      color: '#73bf69',
      values: flink.throughputHistory.map((value) => Math.round(value * 0.997))
    }
  ]
})

const maxCheckpointMs = computed(() =>
  Math.max(...props.flink.checkpoints.history.map((point) => point.durationMs), 1)
)

function checkpointHeight(durationMs: number) {
  return `${Math.max(10, Math.round((durationMs / maxCheckpointMs.value) * 100))}%`
}

function flowWidth(value: number | null) {
  if (value == null) return '18%'
  const ratio = Math.min(1, Math.max(0.15, value / 2))
  return `${Math.round(35 + ratio * 55)}%`
}
</script>
