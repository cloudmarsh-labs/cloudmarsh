<template>
  <section class="dashboard-page" v-if="summary">
    <div class="dashboard-hero panel-card">
      <div class="dashboard-hero-copy">
        <p class="eyebrow">Overview</p>
        <h3>平台运行概览</h3>
        <p class="muted">
          当前页面只保留核心信息，方便你快速判断资源规模、任务发布情况和调度覆盖率。
        </p>
      </div>
      <div class="dashboard-hero-metrics">
        <div class="hero-metric">
          <span>已发布任务</span>
          <strong>{{ summary.publishedJobs }}</strong>
        </div>
        <div class="hero-metric">
          <span>启用调度</span>
          <strong>{{ summary.scheduledJobs }}</strong>
        </div>
      </div>
    </div>

    <section class="stats-grid">
      <StatCard label="数据源" :value="summary.sourceCount" note="已登记的连接实例" />
      <StatCard label="已发现表" :value="summary.tableCount" note="来自最近一次探表结果" />
      <StatCard label="同步任务" :value="summary.jobCount" note="包含草稿与已发布任务" />
      <StatCard label="发布版本" :value="summary.releaseCount" note="每次发布都会沉淀版本快照" />
      <StatCard label="AI 使用次数" :value="summary.aiUsageCount" note="当前空间累计提问次数" />
    </section>

    <section class="page-grid">
      <article class="panel-card">
        <div class="panel-head">
          <div>
            <h3>任务态势</h3>
          </div>
        </div>
        <div class="stack">
          <div class="mini-stat-row">
            <span>草稿任务</span>
            <strong>{{ Math.max(summary.jobCount - summary.publishedJobs, 0) }}</strong>
          </div>
          <div class="mini-stat-row">
            <span>已发布任务</span>
            <strong>{{ summary.publishedJobs }}</strong>
          </div>
          <div class="mini-stat-row">
            <span>启用调度任务</span>
            <strong>{{ summary.scheduledJobs }}</strong>
          </div>
        </div>
      </article>

      <article class="panel-card">
        <div class="panel-head">
          <div>
            <h3>发布节奏</h3>
          </div>
        </div>
        <div class="stack">
          <div class="mini-stat-row">
            <span>累计发布版本</span>
            <strong>{{ summary.releaseCount }}</strong>
          </div>
          <div class="mini-stat-row">
            <span>任务平均版本数</span>
            <strong>{{ averageReleaseCount }}</strong>
          </div>
          <div class="mini-stat-row">
            <span>资源覆盖率</span>
            <strong>{{ deploymentCoverage }}</strong>
          </div>
        </div>
      </article>
    </section>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api } from '../api/client'
import StatCard from '../components/StatCard.vue'
import type { DashboardSummary } from '../types/domain'

const summary = ref<DashboardSummary | null>(null)

const averageReleaseCount = computed(() => {
  if (!summary.value || summary.value.jobCount === 0) {
    return '0.0'
  }
  return (summary.value.releaseCount / summary.value.jobCount).toFixed(1)
})

const deploymentCoverage = computed(() => {
  if (!summary.value || summary.value.jobCount === 0) {
    return '0%'
  }
  return `${Math.round((summary.value.publishedJobs / summary.value.jobCount) * 100)}%`
})

onMounted(async () => {
  summary.value = await api.getDashboard()
})
</script>
