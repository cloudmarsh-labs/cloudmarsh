<template>
  <section class="admin-page audit-page">
    <AntAuditFilters
      :filters="filters"
      :loading="loading"
      @update="updateFilters"
      @search="handleSearch"
      @reset="resetFilters"
    />

    <p v-if="errorMessage" class="notice-banner error">{{ errorMessage }}</p>

    <AntAuditTable
      :items="audits"
      :total="total"
      :page="page"
      :page-size="pageSize"
      :loading="loading"
      @detail="openDetail"
      @page-change="handlePageChange"
    />

    <a-modal
      :open="Boolean(selectedAudit)"
      :width="820"
      title="审计详情"
      :footer="null"
      @cancel="selectedAudit = null"
    >
      <div v-if="selectedAudit" class="audit-detail">
        <div class="audit-detail-grid">
          <div>
            <span>操作账号</span>
            <strong>{{ selectedAudit.displayName || selectedAudit.username }}</strong>
            <p>{{ selectedAudit.username }} / {{ selectedAudit.userId }}</p>
          </div>
          <div>
            <span>租户空间</span>
            <strong>{{ selectedAudit.tenantName || selectedAudit.tenantId }}</strong>
            <p>{{ selectedAudit.tenantCode || selectedAudit.tenantId }}</p>
          </div>
          <div>
            <span>请求动作</span>
            <strong>{{ selectedAudit.method }} {{ selectedAudit.action }}</strong>
            <p>{{ selectedAudit.route || selectedAudit.path }}</p>
          </div>
          <div>
            <span>执行结果</span>
            <strong>{{ selectedAudit.success ? '成功' : '失败' }}</strong>
            <p>{{ selectedAudit.statusCode }} · {{ selectedAudit.latencyMs }}ms</p>
          </div>
        </div>

        <div v-if="selectedAudit.error" class="audit-error-block">
          {{ selectedAudit.error }}
        </div>

        <div class="audit-json-section">
          <strong>请求参数</strong>
          <pre>{{ prettyJson(selectedAudit.requestJson) }}</pre>
        </div>
        <div class="audit-json-section">
          <strong>查询参数</strong>
          <pre>{{ prettyJson(selectedAudit.queryJson) }}</pre>
        </div>
        <div class="audit-json-section">
          <strong>请求环境</strong>
          <pre>{{ selectedAudit.userAgent || '-' }}</pre>
        </div>
      </div>
    </a-modal>
  </section>
</template>

<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'

import AntAuditFilters from '../components/AntAuditFilters.vue'
import AntAuditTable from '../components/AntAuditTable.vue'
import { api } from '../api/client'
import type { AuditFilterState, OperationAudit, OperationAuditQuery } from '../types/audit'
import '../styles/audit-view.css'

const audits = ref<OperationAudit[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const loading = ref(false)
const errorMessage = ref('')
const selectedAudit = ref<OperationAudit | null>(null)

const filters = reactive<AuditFilterState>({
  q: '',
  method: '',
  success: '',
  resourceType: ''
})

onMounted(() => {
  void loadAudits()
})

async function loadAudits() {
  loading.value = true
  errorMessage.value = ''
  try {
    const result = await api.listOperationAudits(page.value, pageSize.value, buildQuery())
    audits.value = result.items
    total.value = result.total
    page.value = result.page
    pageSize.value = result.pageSize
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '审计日志加载失败'
  } finally {
    loading.value = false
  }
}

function buildQuery(): OperationAuditQuery {
  return {
    q: filters.q.trim() || undefined,
    method: filters.method || undefined,
    success: filters.success === '' ? undefined : filters.success === 'true',
    resourceType: filters.resourceType || undefined
  }
}

function updateFilters(next: Partial<AuditFilterState>) {
  Object.assign(filters, next)
}

function handleSearch() {
  page.value = 1
  void loadAudits()
}

function resetFilters() {
  Object.assign(filters, {
    q: '',
    method: '',
    success: '',
    resourceType: ''
  })
  page.value = 1
  void loadAudits()
}

function handlePageChange(nextPage: number, nextPageSize: number) {
  page.value = nextPage
  pageSize.value = nextPageSize
  void loadAudits()
}

async function openDetail(audit: OperationAudit) {
  selectedAudit.value = audit
  try {
    selectedAudit.value = await api.getOperationAudit(audit.id)
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '审计详情加载失败'
  }
}

function prettyJson(value: string) {
  if (!value) return '{}'
  try {
    return JSON.stringify(JSON.parse(value), null, 2)
  } catch {
    return value
  }
}
</script>
