<template>
  <section class="ai-diagnosis-page">
    <PanelCard class="diagnosis-hero" title="AI 诊断" eyebrow="失败任务">
      <div class="diagnosis-hero-grid">
        <div class="diagnosis-hero-actions">
          <button class="ghost-button" type="button" :disabled="loading" @click="loadJobs">
            {{ loading ? '刷新中...' : '刷新失败任务' }}
          </button>
          <button class="primary-button" type="button" :disabled="!selectedJob || diagnosing" @click="diagnoseSelectedJob">
            {{ diagnosing ? '诊断中...' : '开始诊断' }}
          </button>
        </div>
      </div>
    </PanelCard>

    <div class="diagnosis-grid">
      <PanelCard class="diagnosis-picker-card" title="失败任务">
        <div class="diagnosis-search" aria-label="搜索失败任务">
          <span class="diagnosis-search-icon">⌕</span>
          <input
            v-model="searchTerm"
            type="text"
            placeholder="搜索任务名 / Job ID / 目标表"
          />
          <button v-if="searchTerm" type="button" @click="searchTerm = ''">清空</button>
        </div>

        <p v-if="errorMessage" class="notice-banner error">{{ errorMessage }}</p>
        <p v-else-if="!loading && failedJobs.length === 0" class="diagnosis-empty">
          暂无失败任务。
        </p>
        <p v-else-if="!loading && filteredJobs.length === 0" class="diagnosis-empty">
          没有匹配的失败任务。
        </p>

        <div class="diagnosis-job-list">
          <button
            v-for="job in filteredJobs"
            :key="job.id"
            class="diagnosis-job-card"
            :class="{ active: selectedJobId === job.id }"
            type="button"
            @click="selectJob(job.id)"
          >
            <span class="diagnosis-job-main">
              <strong>{{ job.name }}</strong>
              <span>{{ job.targetDatabase }}.{{ job.targetTable }}</span>
            </span>
            <span class="diagnosis-job-meta">
              <span class="diagnosis-status failed">失败</span>
              <span>{{ formatDate(job.lastRun?.finishedAt || job.lastRun?.updatedAt || job.updatedAt) }}</span>
            </span>
            <span v-if="job.lastRun?.errorSummary" class="diagnosis-error">
              {{ job.lastRun.errorSummary }}
            </span>
          </button>
        </div>
      </PanelCard>

      <PanelCard class="diagnosis-result-card" title="诊断结论">
        <div v-if="selectedJob" class="diagnosis-selected">
          <div>
            <p class="diagnosis-kicker">当前选择</p>
            <h3>{{ selectedJob.name }}</h3>
            <span>{{ selectedJob.targetCatalog }}.{{ selectedJob.targetDatabase }}.{{ selectedJob.targetTable }}</span>
          </div>
          <span class="diagnosis-status failed">失败</span>
        </div>
        <div v-else class="diagnosis-placeholder">
          请选择失败任务。
        </div>

        <label v-if="selectedJob" class="diagnosis-note">
          <span>补充现象，可选</span>
          <textarea
            v-model="userPrompt"
            rows="3"
            placeholder="例如：刚发布后失败、字段类型报错、怀疑窗口条件不对..."
          ></textarea>
        </label>

        <p v-if="diagnosisError" class="notice-banner error">{{ diagnosisError }}</p>

        <div v-if="diagnosis" class="diagnosis-report">
          <div class="diagnosis-report-head">
            <span>{{ diagnosing ? '实时输出中' : '诊断完成' }}</span>
          </div>
          <pre>{{ diagnosis.summary }}</pre>
        </div>
        <div v-else-if="diagnosing" class="diagnosis-loading">
          正在诊断...
        </div>
      </PanelCard>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

import { api } from '../api/client'
import PanelCard from '../components/PanelCard.vue'
import type { RuntimeLogAnalysis, SyncJob } from '../types/domain'

const jobs = ref<SyncJob[]>([])
const selectedJobId = ref('')
const loading = ref(false)
const diagnosing = ref(false)
const errorMessage = ref('')
const diagnosisError = ref('')
const diagnosis = ref<RuntimeLogAnalysis | null>(null)
const searchTerm = ref('')
const userPrompt = ref('')
let diagnosisController: AbortController | null = null

const failedJobs = computed(() => jobs.value.filter((job) => job.lastRun?.status === 'failed'))
const filteredJobs = computed(() => {
  const keyword = searchTerm.value.trim().toLowerCase()
  if (!keyword) {
    return failedJobs.value
  }

  return failedJobs.value.filter((job) => {
    const haystacks = [
      job.id,
      job.name,
      job.targetCatalog,
      job.targetDatabase,
      job.targetTable,
      `${job.targetDatabase}.${job.targetTable}`,
      job.lastRun?.errorSummary ?? ''
    ]
    return haystacks.some((item) => item.toLowerCase().includes(keyword))
  })
})
const selectedJob = computed(() => failedJobs.value.find((job) => job.id === selectedJobId.value) ?? null)

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-'
}

function selectJob(jobId: string) {
  selectedJobId.value = jobId
  diagnosis.value = null
  diagnosisError.value = ''
}

async function loadJobs() {
  loading.value = true
  errorMessage.value = ''
  try {
    jobs.value = await api.listJobs()
    if (!selectedJob.value) {
      selectedJobId.value = failedJobs.value[0]?.id ?? ''
    }
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '加载失败任务失败'
  } finally {
    loading.value = false
  }
}

async function diagnoseSelectedJob() {
  if (!selectedJob.value) return

  diagnosisController?.abort()
  diagnosisController = new AbortController()
  diagnosing.value = true
  diagnosis.value = {
    summary: '',
    analyzedAt: new Date().toISOString(),
    model: 'stream'
  }
  diagnosisError.value = ''
  try {
    const summary = await api.streamDiagnoseJob(
      selectedJob.value.id,
      {
        userPrompt: userPrompt.value
      },
      {
        signal: diagnosisController.signal,
        onChunk: (chunk) => {
          if (!diagnosis.value) return
          diagnosis.value = {
            ...diagnosis.value,
            summary: diagnosis.value.summary + chunk
          }
        }
      }
    )
    diagnosis.value = {
      summary,
      analyzedAt: new Date().toISOString(),
      model: 'stream'
    }
  } catch (error) {
    if (error instanceof DOMException && error.name === 'AbortError') {
      return
    }
    diagnosis.value = null
    diagnosisError.value = error instanceof Error ? error.message : 'AI 诊断失败'
  } finally {
    diagnosing.value = false
    diagnosisController = null
  }
}

onMounted(loadJobs)
onBeforeUnmount(() => diagnosisController?.abort())
</script>

<style scoped>
.ai-diagnosis-page {
  display: grid;
  gap: 18px;
}

.diagnosis-hero {
  overflow: hidden;
}

.diagnosis-hero-grid {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 20px;
  padding: 6px 2px 2px;
}

.diagnosis-hero-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 10px;
}

.diagnosis-grid {
  display: grid;
  grid-template-columns: minmax(320px, 0.85fr) minmax(0, 1.15fr);
  gap: 18px;
  align-items: start;
}

.diagnosis-search {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 44px;
  margin-bottom: 14px;
  padding: 0 12px;
  border: 1px solid rgba(14, 165, 233, 0.18);
  border-radius: 16px;
  background: linear-gradient(135deg, rgba(240, 249, 255, 0.95), rgba(255, 247, 237, 0.78));
}

.diagnosis-search-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  border-radius: 999px;
  background: #0f172a;
  color: #f8fafc;
  font-weight: 800;
}

.diagnosis-search input {
  width: 100%;
  border: 0;
  outline: 0;
  background: transparent;
  color: #0f172a;
  font: inherit;
  font-weight: 700;
}

.diagnosis-search button {
  border: 0;
  border-radius: 999px;
  padding: 6px 10px;
  background: rgba(15, 23, 42, 0.08);
  color: #334155;
  cursor: pointer;
  font-weight: 700;
}

.diagnosis-job-list {
  display: grid;
  gap: 10px;
  max-height: 620px;
  overflow: auto;
  padding-right: 4px;
}

.diagnosis-job-card {
  display: grid;
  gap: 8px;
  width: 100%;
  padding: 14px;
  border: 1px solid rgba(148, 163, 184, 0.22);
  border-radius: 18px;
  background: rgba(255, 255, 255, 0.78);
  box-shadow: 0 12px 28px rgba(15, 23, 42, 0.05);
  color: inherit;
  cursor: pointer;
  text-align: left;
  transition: transform 180ms ease, border-color 180ms ease, box-shadow 180ms ease;
}

.diagnosis-job-card:hover,
.diagnosis-job-card.active {
  transform: translateY(-1px);
  border-color: rgba(234, 88, 12, 0.36);
  box-shadow: 0 18px 36px rgba(234, 88, 12, 0.11);
}

.diagnosis-job-main,
.diagnosis-job-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.diagnosis-job-main strong {
  color: #0f172a;
}

.diagnosis-job-main span,
.diagnosis-job-meta {
  color: #64748b;
  font-size: 0.85rem;
}

.diagnosis-error {
  display: -webkit-box;
  overflow: hidden;
  color: #b91c1c;
  font-size: 0.82rem;
  line-height: 1.45;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.diagnosis-status {
  display: inline-flex;
  align-items: center;
  width: fit-content;
  padding: 6px 10px;
  border-radius: 999px;
  font-size: 0.78rem;
  font-weight: 800;
}

.diagnosis-status.failed {
  background: rgba(239, 68, 68, 0.12);
  color: #b91c1c;
}

.diagnosis-empty,
.diagnosis-placeholder,
.diagnosis-loading {
  display: grid;
  min-height: 180px;
  place-items: center;
  border: 1px dashed rgba(148, 163, 184, 0.35);
  border-radius: 20px;
  color: #64748b;
  text-align: center;
}

.diagnosis-selected {
  display: flex;
  justify-content: space-between;
  gap: 14px;
  margin-bottom: 16px;
  padding: 16px;
  border: 1px solid rgba(14, 165, 233, 0.14);
  border-radius: 20px;
  background: rgba(240, 249, 255, 0.72);
}

.diagnosis-selected h3 {
  margin: 0 0 6px;
}

.diagnosis-selected span {
  color: #64748b;
  font-size: 0.9rem;
}

.diagnosis-kicker {
  margin: 0 0 4px;
  color: #0284c7;
  font-size: 0.76rem;
  font-weight: 800;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

.diagnosis-note {
  display: grid;
  gap: 8px;
  margin-bottom: 14px;
  color: #334155;
  font-weight: 700;
}

.diagnosis-note textarea {
  width: 100%;
  min-height: 84px;
  resize: vertical;
  border: 1px solid rgba(148, 163, 184, 0.28);
  border-radius: 16px;
  padding: 12px 14px;
  background: rgba(255, 255, 255, 0.82);
  color: #0f172a;
  font: inherit;
  outline: none;
}

.diagnosis-note textarea:focus {
  border-color: rgba(14, 165, 233, 0.45);
  box-shadow: 0 0 0 4px rgba(14, 165, 233, 0.1);
}

.diagnosis-report {
  overflow: hidden;
  border: 1px solid rgba(15, 23, 42, 0.08);
  border-radius: 20px;
  background: #0f172a;
  color: #e2e8f0;
}

.diagnosis-report-head {
  display: flex;
  flex-wrap: wrap;
  justify-content: space-between;
  gap: 10px;
  padding: 12px 14px;
  border-bottom: 1px solid rgba(226, 232, 240, 0.12);
  color: #93c5fd;
  font-size: 0.82rem;
  font-weight: 700;
}

.diagnosis-report pre {
  overflow: auto;
  max-height: 560px;
  margin: 0;
  padding: 18px;
  white-space: pre-wrap;
  word-break: break-word;
  line-height: 1.75;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 0.9rem;
}

@media (max-width: 1100px) {
  .diagnosis-grid {
    grid-template-columns: 1fr;
  }

  .diagnosis-hero-grid {
    justify-content: flex-start;
  }

  .diagnosis-hero-actions {
    justify-content: flex-start;
  }
}
</style>
