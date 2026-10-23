<template>
  <div class="mock-flink">
    <header class="mock-flink-topbar">
      <div class="mock-flink-brand">
        <span class="mock-flink-logo">F</span>
        <div>
          <strong>Apache Flink Dashboard</strong>
          <span>Flink 1.20 · Kubernetes Application Mode</span>
        </div>
      </div>
      <nav class="mock-flink-nav">
        <span class="is-active">概览</span>
        <span>作业</span>
        <span>检查点</span>
        <span>任务管理器</span>
      </nav>
      <span class="mock-flink-cluster">lakehouse-platform</span>
    </header>

    <div class="mock-flink-body">
      <div class="mock-flink-heading">
        <div>
          <p>JOB OVERVIEW</p>
          <h3>{{ flink.jobName }}</h3>
        </div>
        <span class="mock-flink-state" :class="`is-${stateTone}`">
          <i></i>
          {{ flinkStateLabel(flink.status) }}
        </span>
      </div>

      <dl class="mock-flink-facts">
        <div>
          <dt>Job ID</dt>
          <dd class="mock-flink-mono">{{ flink.flinkJobId }}</dd>
        </div>
        <div>
          <dt>启动时间</dt>
          <dd>{{ formatDateTime(flink.startedAt) }}</dd>
        </div>
        <div>
          <dt>运行时长</dt>
          <dd>{{ formatDurationSeconds(flink.uptimeSeconds) }}</dd>
        </div>
        <div>
          <dt>并行度</dt>
          <dd>{{ flink.parallelism }}</dd>
        </div>
        <div>
          <dt>TaskManager</dt>
          <dd>{{ flink.taskManagers }} 个 / Slot {{ flink.slotsTotal }}</dd>
        </div>
        <div>
          <dt>可用 Slot</dt>
          <dd>{{ flink.slotsAvailable }}</dd>
        </div>
      </dl>

      <div class="mock-flink-kpis">
        <article>
          <span>源吞吐</span>
          <strong>{{ formatCount(flink.throughputInPerSecond) }}<small> /s</small></strong>
          <em>records / second</em>
        </article>
        <article>
          <span>最近 Checkpoint</span>
          <strong>{{ formatMilliseconds(flink.checkpoints.lastDurationMs) }}</strong>
          <em>{{ formatBytes(flink.checkpoints.lastSizeBytes) }}</em>
        </article>
        <article>
          <span>源延迟</span>
          <strong>{{ formatSeconds(flink.sourceLagSeconds) }}</strong>
          <em>fetch event time lag</em>
        </article>
        <article>
          <span>重启次数</span>
          <strong>{{ formatCount(flink.restarts) }}</strong>
          <em>numRestarts</em>
        </article>
      </div>

      <div class="mock-flink-grid">
        <section class="mock-flink-panel">
          <header>
            <strong>Checkpoint 历史</strong>
            <span>{{ formatCount(flink.checkpoints.completed) }} 次已完成</span>
          </header>
          <div class="mock-flink-bars">
            <span
              v-for="point in flink.checkpoints.history"
              :key="point.at"
              :style="{ height: barHeight(point.durationMs) }"
              :title="`${formatMilliseconds(point.durationMs)} · ${formatBytes(point.sizeBytes)}`"
            ></span>
          </div>
          <div class="mock-flink-bar-axis">
            <span>-11m</span>
            <span>-6m</span>
            <span>-1m</span>
          </div>
        </section>

        <section class="mock-flink-panel">
          <header>
            <strong>源延迟</strong>
            <span>最近 30 分钟</span>
          </header>
          <div class="mock-flink-lag">
            <span
              v-for="(value, index) in flink.lagHistory"
              :key="index"
              :style="{ height: lagHeight(value) }"
              :title="formatSeconds(value)"
            ></span>
          </div>
          <div class="mock-flink-bar-axis">
            <span>-30m</span>
            <span>-15m</span>
            <span>现在</span>
          </div>
        </section>
      </div>

      <section class="mock-flink-panel mock-flink-operators">
        <header>
          <strong>算子</strong>
          <span>records in / out · busy · backpressure</span>
        </header>
        <table>
          <thead>
            <tr>
              <th>算子</th>
              <th>并行度</th>
              <th>输入</th>
              <th>输出</th>
              <th>忙碌</th>
              <th>反压</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="operator in flink.operators" :key="operator.name">
              <td class="mock-flink-operator-name">{{ operator.name }}</td>
              <td>{{ operator.parallelism }}</td>
              <td>{{ formatCount(operator.recordsIn) }}/s</td>
              <td>{{ formatCount(operator.recordsOut) }}/s</td>
              <td>
                <span class="mock-flink-meter"><i :style="{ width: `${Math.min(100, operator.busyPercent)}%` }"></i></span>
                {{ formatPercent(operator.busyPercent) }}
              </td>
              <td>
                <span class="mock-flink-meter is-warn">
                  <i :style="{ width: `${Math.min(100, operator.backpressurePercent)}%` }"></i>
                </span>
                {{ formatPercent(operator.backpressurePercent, 1) }}
              </td>
            </tr>
          </tbody>
        </table>
      </section>
    </div>

    <footer class="mock-flink-footer">
      <span>Mock Flink Web UI 预览</span>
      <span>真实环境由平台后端代理当前任务的 Flink REST Dashboard</span>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'

import type { FlinkJobSummary } from '../../types/job-observability'
import {
  flinkStateLabel,
  flinkStateTone,
  formatBytes,
  formatCount,
  formatDateTime,
  formatDurationSeconds,
  formatMilliseconds,
  formatPercent,
  formatSeconds
} from '../../utils/jobObservability'

const props = defineProps<{
  flink: FlinkJobSummary
}>()

const stateTone = computed(() => flinkStateTone(props.flink.status))

const maxCheckpointMs = computed(() =>
  Math.max(...props.flink.checkpoints.history.map((point) => point.durationMs), 1)
)

const maxLag = computed(() => Math.max(...props.flink.lagHistory, 0.001))

function barHeight(durationMs: number) {
  return `${Math.max(12, Math.round((durationMs / maxCheckpointMs.value) * 100))}%`
}

function lagHeight(value: number) {
  // 延迟偶发尖刺会把其它柱压得很低，用幂次缩放保留趋势，仅用于预览
  const ratio = Math.pow(Math.max(value, 0) / maxLag.value, 0.35)
  return `${Math.max(6, Math.round(ratio * 100))}%`
}
</script>
