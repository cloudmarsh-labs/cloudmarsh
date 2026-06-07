<template>
  <section class="ai-diagnosis-page">
    <PanelCard class="diagnosis-hero" title="AI 诊断" eyebrow="失败任务">
      <div class="diagnosis-hero-grid">
        <div class="diagnosis-hero-actions">
          <button class="ghost-button" type="button" :disabled="loading" @click="loadJobs(1)">
            {{ loading ? '刷新中...' : '刷新失败任务' }}
          </button>
          <button class="primary-button" type="button" :disabled="!selectedJob || diagnosing" @click="diagnoseSelectedJob">
            {{ diagnosing ? '诊断中...' : '开始诊断' }}
          </button>
        </div>
      </div>
    </PanelCard>

    <div class="diagnosis-grid">
      <AIFailedJobPicker
        v-model:query="searchTerm"
        :jobs="jobs"
        :selected-job-id="selectedJobId"
        :loading="loading"
        :error-message="errorMessage"
        :page="jobPage"
        :page-size="jobPageSize"
        :total="jobTotal"
        @select="selectJob"
        @page="loadJobs"
      />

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
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'

import { api } from '../api/client'
import AIFailedJobPicker from '../components/AIFailedJobPicker.vue'
import PanelCard from '../components/PanelCard.vue'
import type { RuntimeLogAnalysis, SyncJob } from '../types/domain'

const jobs = ref<SyncJob[]>([])
const selectedJobId = ref('')
const jobPage = ref(1)
const jobPageSize = ref(20)
const jobTotal = ref(0)
const loading = ref(false)
const diagnosing = ref(false)
const errorMessage = ref('')
const diagnosisError = ref('')
const diagnosis = ref<RuntimeLogAnalysis | null>(null)
const searchTerm = ref('')
const userPrompt = ref('')
let diagnosisController: AbortController | null = null
let searchTimer: ReturnType<typeof setTimeout> | null = null

const selectedJob = computed(() => jobs.value.find((job) => job.id === selectedJobId.value) ?? null)

function selectJob(jobId: string) {
  selectedJobId.value = jobId
  diagnosis.value = null
  diagnosisError.value = ''
}

async function loadJobs(page = jobPage.value) {
  loading.value = true
  errorMessage.value = ''
  try {
    const result = await api.listJobsPage(page, jobPageSize.value, {
      query: searchTerm.value,
      lastRunStatus: 'failed'
    })
    jobs.value = result.items
    jobTotal.value = result.total
    jobPage.value = result.page
    jobPageSize.value = result.pageSize
    if (!selectedJob.value) {
      selectedJobId.value = jobs.value[0]?.id ?? ''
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

watch(searchTerm, () => {
  if (searchTimer) {
    clearTimeout(searchTimer)
  }
  searchTimer = setTimeout(() => {
    selectedJobId.value = ''
    void loadJobs(1)
  }, 300)
})

onMounted(() => loadJobs(1))
onBeforeUnmount(() => {
  diagnosisController?.abort()
  if (searchTimer) {
    clearTimeout(searchTimer)
  }
})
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
