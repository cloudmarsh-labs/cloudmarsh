<template>
  <section class="admin-page">
    <div class="admin-toolbar">
      <div>
        <h3>同步任务管理</h3>
      </div>
      <button class="primary-button" type="button" @click="openCreateDrawer">创建同步任务</button>
    </div>

    <PanelCard title="任务列表">
      <div class="table-actions">
        <label class="job-search" aria-label="搜索同步任务">
          <span class="job-search-icon">⌕</span>
          <input
            v-model="jobSearchTerm"
            class="job-search-input"
            type="text"
            placeholder="搜索任务名 / Job ID / 目标表"
          />
          <button
            v-if="jobSearchTerm"
            class="job-search-clear"
            type="button"
            aria-label="清空搜索"
            @click="jobSearchTerm = ''"
          >
            清空
          </button>
        </label>
        <button class="ghost-button job-refresh-button" @click="loadJobs">刷新列表</button>
      </div>
      <p v-if="jobSearchTerm" class="muted search-hint">
        共匹配 {{ filteredJobs.length }} 个任务
      </p>
      <div class="admin-table-wrap">
        <table class="admin-table">
          <thead>
            <tr>
              <th>任务名</th>
              <th>目标表</th>
              <th>模式</th>
              <th>调度</th>
              <th>状态</th>
              <th>更新时间</th>
              <th>操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="job in filteredJobs" :key="job.id">
              <td><strong>{{ job.name }}</strong></td>
              <td>{{ job.targetDatabase }}.{{ job.targetTable }}</td>
              <td>{{ job.syncMode }}</td>
              <td>{{ job.schedule.enabled ? job.schedule.cron : '单次执行' }}</td>
              <td><span class="badge status-badge" :class="job.status">{{ job.status }}</span></td>
              <td>{{ formatDate(job.updatedAt) }}</td>
              <td>
                <div class="table-row-actions">
                  <button class="ghost-button small" @click="openDetailDrawer(job.id)">查看详情</button>
                  <button class="ghost-button small" :disabled="logLoading" @click="openRuntimeLogs(job)">
                    {{ logLoading && runtimeLogJob?.id === job.id ? '日志加载中...' : '运行日志' }}
                  </button>
                  <button
                    class="ghost-button small"
                    :disabled="deletingJobId === job.id"
                    title="删除任务并清理运行资源"
                    @click="deleteJob(job)"
                  >
                    {{ deletingJobId === job.id ? '删除中...' : '删除任务' }}
                  </button>
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-if="!jobs.length" class="muted">当前还没有同步任务，先创建一个任务。</p>
      <p v-else-if="!filteredJobs.length" class="muted">没有找到匹配的任务，试试输入任务名、`job-` 前缀或目标表。</p>
    </PanelCard>

    <div v-if="message" class="notice-banner" :class="message.type">
      {{ message.text }}
    </div>

    <ToastStack :items="toasts" @dismiss="dismissToast" />

    <SlideDrawer :open="createOpen" title="创建同步任务" @close="closeCreateDrawer">
      <form class="form-grid" @submit.prevent="submitJob">
        <label>
          <span>任务名</span>
          <input v-model="form.name" required placeholder="users-sync" />
        </label>
        <label>
          <span>数据源</span>
          <SearchSelect
            v-model="form.sourceId"
            :options="sourceOptions"
            placeholder="请选择数据源"
            searchable
            @change="handleSourceChange"
          />
        </label>
        <label>
          <span>源表</span>
          <SearchSelect
            v-model="form.sourceTableId"
            :options="tableOptions"
            placeholder="请选择源表"
            searchable
          />
        </label>
        <label>
          <span>目标 Catalog</span>
          <input v-model="form.targetCatalog" required />
        </label>
        <label>
          <span>目标库</span>
          <input v-model="form.targetDatabase" required />
        </label>
        <label>
          <span>目标表</span>
          <input v-model="form.targetTable" required />
        </label>
        <label>
          <span>同步模式</span>
          <SearchSelect v-model="form.syncMode" :options="syncModeOptions" placeholder="选择同步模式" />
        </label>
        <label>
          <span>SQL 模式</span>
          <SearchSelect v-model="form.sqlMode" :options="sqlModeOptions" placeholder="选择 SQL 模式" />
        </label>
        <label>
          <span>并行度</span>
          <input v-model.number="form.resources.parallelism" type="number" min="1" />
        </label>
        <label>
          <span>TaskManager 副本</span>
          <input v-model.number="form.resources.taskManagerReplicas" type="number" min="1" />
        </label>
        <section class="config-section full-row">
          <button class="section-toggle" type="button" @click="createScheduleOpen = !createScheduleOpen">
            <span>调度配置</span>
            <span>{{ createScheduleOpen ? '收起' : '展开' }}</span>
          </button>
          <div v-if="createScheduleOpen" class="schedule-panel">
            <label class="checkbox-row">
              <input v-model="form.schedule.enabled" type="checkbox" />
              <span>启用 Cron 调度</span>
            </label>
            <label v-if="form.schedule.enabled">
              <span>Cron 表达式</span>
              <input v-model="form.schedule.cron" placeholder="0 * * * *" />
            </label>
            <p class="muted">默认不启用。只有你打开调度并填写 Cron 后，发布时才会额外创建 CronJob。</p>
          </div>
        </section>
        <label class="full-row" v-if="form.sqlMode === 'custom'">
          <span>自定义 SQL</span>
          <textarea v-model="form.sqlOverride" rows="8" placeholder="输入自定义 Flink SQL" />
        </label>
        <div class="form-actions full-row">
          <button class="primary-button" type="submit">保存任务</button>
          <button class="ghost-button" type="button" @click="closeCreateDrawer">取消</button>
        </div>
      </form>
    </SlideDrawer>

    <SlideDrawer :open="detailOpen" title="任务详情与发布" @close="closeDetailDrawer">
      <div v-if="activeJob" class="stack">
        <section class="list-card stack">
          <div class="panel-head">
            <div>
              <h3>基础配置</h3>
              <p class="muted">任务先按单次执行维护，后续需要定时调度时再打开调度配置。</p>
            </div>
          </div>
          <form class="form-grid" @submit.prevent="saveJobConfig">
            <label>
              <span>任务名</span>
              <input v-model="detailForm.name" required />
            </label>
            <label>
              <span>目标 Catalog</span>
              <input v-model="detailForm.targetCatalog" required />
            </label>
            <label>
              <span>目标库</span>
              <input v-model="detailForm.targetDatabase" required />
            </label>
            <label>
              <span>目标表</span>
              <input v-model="detailForm.targetTable" required />
            </label>
            <label>
              <span>同步模式</span>
              <SearchSelect
                v-model="detailForm.syncMode"
                :options="syncModeOptions"
                placeholder="选择同步模式"
              />
            </label>
            <label>
              <span>并行度</span>
              <input v-model.number="detailForm.resources.parallelism" type="number" min="1" />
            </label>
            <label>
              <span>TaskManager 副本</span>
              <input v-model.number="detailForm.resources.taskManagerReplicas" type="number" min="1" />
            </label>
            <section class="config-section full-row">
              <button class="section-toggle" type="button" @click="detailScheduleOpen = !detailScheduleOpen">
                <span>调度配置</span>
                <span>{{ detailScheduleOpen ? '收起' : detailForm.schedule.enabled ? '已启用' : '未启用' }}</span>
              </button>
              <div v-if="detailScheduleOpen" class="schedule-panel">
                <label class="checkbox-row">
                  <input v-model="detailForm.schedule.enabled" type="checkbox" />
                  <span>启用 Cron 调度</span>
                </label>
                <label v-if="detailForm.schedule.enabled">
                  <span>Cron 表达式</span>
                  <input v-model="detailForm.schedule.cron" placeholder="0 * * * *" />
                </label>
                <p class="muted">保存任务配置时会直接创建、更新或删除 CronJob；完整发布仍然用于下发 FlinkDeployment 与版本记录。</p>
              </div>
            </section>
            <div class="form-actions full-row">
              <button class="primary-button" type="submit" :disabled="jobSaving">
                {{ jobSaving ? '保存中...' : '保存任务配置' }}
              </button>
            </div>
          </form>
        </section>

        <div class="detail-grid">
          <div>
            <span class="detail-label">任务名</span>
            <strong>{{ activeJob.name }}</strong>
          </div>
          <div>
            <span class="detail-label">目标表</span>
            <strong>{{ activeJob.targetDatabase }}.{{ activeJob.targetTable }}</strong>
          </div>
          <div>
            <span class="detail-label">同步模式</span>
            <strong>{{ activeJob.syncMode }}</strong>
          </div>
          <div>
            <span class="detail-label">调度</span>
            <strong>{{ activeJob.schedule.enabled ? activeJob.schedule.cron : '单次执行' }}</strong>
          </div>
        </div>

        <section v-if="artifact" class="list-card stack">
          <div class="panel-head">
            <div>
              <h3>Kubernetes 资源</h3>
              <p class="muted">发布后可按这些名字或前缀快速定位资源。</p>
            </div>
          </div>
          <div class="resource-grid">
            <div>
              <span class="detail-label">Namespace</span>
              <strong>{{ artifact.resources.namespace }}</strong>
            </div>
            <div>
              <span class="detail-label">资源前缀</span>
              <strong>{{ artifact.resources.baseName }}</strong>
            </div>
            <div>
              <span class="detail-label">FlinkDeployment</span>
              <strong>{{ artifact.resources.flinkDeploymentName }}</strong>
            </div>
            <div>
              <span class="detail-label">ConfigMap</span>
              <strong>{{ artifact.resources.configMapName }}</strong>
            </div>
            <div>
              <span class="detail-label">CronJob</span>
              <strong>{{ activeJob.schedule.enabled ? artifact.resources.cronJobName : '未启用' }}</strong>
            </div>
            <div>
              <span class="detail-label">Pod 前缀</span>
              <strong>{{ artifact.resources.jobManagerPodPrefix }} / {{ artifact.resources.taskManagerPodPrefix }}</strong>
            </div>
          </div>
        </section>

        <div class="button-row">
          <button class="ghost-button" :disabled="aiGenerating" @click="openAIPrompt">
            {{ aiGenerating ? 'AI 生成中...' : 'AI 生成 SQL' }}
          </button>
          <button class="ghost-button" @click="previewArtifacts">重新生成预览</button>
          <button class="primary-button" @click="releaseJob">发布到 K8s</button>
          <button class="danger-button" :disabled="runtimeDeleting" @click="deleteRuntime">
            {{ runtimeDeleting ? '下线中...' : '下线并清理资源' }}
          </button>
        </div>

        <div v-if="drawerMessage" class="notice-banner" :class="drawerMessage.type">
          {{ drawerMessage.text }}
        </div>

        <ArtifactViewer
          v-if="artifact"
          :artifact="artifact"
          :editable="true"
          :saving="artifactSaving"
          @save="saveArtifacts"
          @reset="resetArtifacts"
        />

        <div class="stack">
          <p class="muted">历史版本由平台数据库维护，默认最多保留最近 10 条。</p>
          <article v-for="release in releases" :key="release.id" class="list-card stack">
            <div class="list-row">
              <strong>v{{ release.version }}</strong>
              <span>{{ formatDate(release.createdAt) }}</span>
            </div>
            <div class="button-row">
              <button
                class="ghost-button small"
                :disabled="rollingBackReleaseId === release.id"
                @click="rollbackRelease(release.id)"
              >
                {{ rollingBackReleaseId === release.id ? '回滚中...' : '回滚到此版本并发布' }}
              </button>
              <button
                class="ghost-button small"
                :disabled="deletingReleaseId === release.id"
                @click="deleteRelease(release)"
              >
                {{ deletingReleaseId === release.id ? '删除中...' : '删除历史版本' }}
              </button>
            </div>
          </article>
          <p v-if="!releases.length" class="muted">当前还没有发布版本。</p>
        </div>
      </div>
    </SlideDrawer>

    <OverlayModal :open="aiPreviewOpen" title="AI SQL 草稿确认" @close="closeAIPreview">
      <div v-if="aiSuggestion" class="stack">
        <div class="detail-grid">
          <div>
            <span class="detail-label">新增行</span>
            <strong>{{ aiDiffSummary.added }}</strong>
          </div>
          <div>
            <span class="detail-label">删除行</span>
            <strong>{{ aiDiffSummary.removed }}</strong>
          </div>
        </div>
        <p class="muted">AI 草稿不会自动覆盖当前 SQL，确认后才会写入编辑器。</p>
        <section class="diff-card">
          <header class="diff-header">
            <strong>变更对比</strong>
          </header>
          <div class="diff-code">
            <div
              v-for="(line, index) in aiDiffLines"
              :key="`${index}-${line.type}`"
              class="diff-line"
              :class="`diff-line-${line.type}`"
            >
              <span class="diff-marker">{{ diffMarker(line.type) }}</span>
              <code>{{ line.text || ' ' }}</code>
            </div>
          </div>
        </section>
        <section class="diff-card">
          <header class="diff-header">
            <strong>AI 完整 SQL</strong>
          </header>
          <pre class="artifact-preview compact-preview">{{ aiSuggestion.generatedSql }}</pre>
        </section>
        <div class="form-actions">
          <button class="primary-button" :disabled="aiApplying" @click="applyAISQL">
            {{ aiApplying ? '应用中...' : '确认应用到编辑器' }}
          </button>
          <button class="ghost-button" type="button" @click="closeAIPreview">暂不应用</button>
        </div>
      </div>
    </OverlayModal>

    <OverlayModal :open="aiPromptOpen" title="AI 生成 SQL" @close="closeAIPrompt">
      <div class="stack">
        <p class="muted">输入你希望 AI 重点关注的生成要求，比如同步策略、字段处理方式、目标表结构约束等。</p>
        <label>
          <span>补充要求</span>
          <textarea
            v-model="aiUserPrompt"
            class="artifact-editor compact-editor"
            rows="8"
            placeholder="例如：按我当前业务表 business_group 的生产风格生成，时间字段兼容 0000-00-00 00:00:00，保留 overwrite 模式。"
          />
        </label>
        <div class="form-actions">
          <button class="primary-button" :disabled="aiGenerating" @click="generateAISQL">
            {{ aiGenerating ? 'AI 生成中...' : '开始生成' }}
          </button>
          <button class="ghost-button" type="button" @click="closeAIPrompt">取消</button>
        </div>
      </div>
    </OverlayModal>

    <OverlayModal :open="logOpen" title="运行日志" size="wide" @close="closeLogModal">
      <div class="stack">
        <div class="panel-head">
          <div>
            <h3>FlinkDeployment 日志</h3>
            <p class="muted">
              <template v-if="runtimeLogs">
                任务: {{ runtimeLogJob?.name ?? '-' }} · Pod: {{ runtimeLogs.podName }} · {{ formatDate(runtimeLogs.collectedAt) }}
              </template>
              <template v-else>选择任务后手动拉取最新日志。</template>
            </p>
          </div>
          <button class="ghost-button" :disabled="logLoading" @click="refreshRuntimeLogs">
            {{ logLoading ? '刷新中...' : '手动刷新' }}
          </button>
        </div>
        <div class="log-preview-shell">
          <pre class="artifact-preview log-preview">{{ runtimeLogs?.content || '暂无日志输出。' }}</pre>
          <button class="log-ai-button" :disabled="logAnalysisLoading || !runtimeLogJob" @click="analyzeRuntimeLogs">
            {{ logAnalysisLoading ? 'AI 分析中...' : 'AI 分析' }}
          </button>
          <section v-if="logAnalysisVisible" class="log-ai-panel">
            <div class="log-ai-panel-head">
              <strong>AI 分析</strong>
              <button class="log-ai-close" type="button" @click="dismissLogAnalysis">收起</button>
            </div>
            <pre class="log-ai-content">{{ logAnalysisStreamingText || (logAnalysisLoading ? 'AI 正在读取日志并生成分析...' : '') }}</pre>
          </section>
        </div>
      </div>
    </OverlayModal>

    <ConfirmDialog
      :open="confirmDialog.open"
      :title="confirmDialog.title"
      :message="confirmDialog.message"
      :confirm-label="confirmDialog.confirmLabel"
      @confirm="resolveConfirmation(true)"
      @cancel="resolveConfirmation(false)"
    />
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref } from 'vue'
import { api } from '../api/client'
import ArtifactViewer from '../components/ArtifactViewer.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import OverlayModal from '../components/OverlayModal.vue'
import PanelCard from '../components/PanelCard.vue'
import SearchSelect from '../components/SearchSelect.vue'
import SlideDrawer from '../components/SlideDrawer.vue'
import ToastStack from '../components/ToastStack.vue'
import type {
  AISQLSuggestion,
  ArtifactPreview,
  JobRelease,
  ResourceSpec,
  RuntimeLogSnapshot,
  ScheduleSpec,
  SQLMode,
  SyncJob,
  SyncMode
} from '../types/domain'
import type { UsableSource, UsableSourceTable } from '../api/client'

interface JobForm {
  name: string
  sourceId: string
  sourceTableId: string
  targetCatalog: string
  targetDatabase: string
  targetTable: string
  syncMode: SyncMode
  sqlMode: SQLMode
  schedule: ScheduleSpec
  resources: ResourceSpec
  sqlOverride: string
}

interface DiffLine {
  type: 'context' | 'add' | 'remove'
  text: string
}

const jobs = ref<SyncJob[]>([])
const sources = ref<UsableSource[]>([])
const tables = ref<UsableSourceTable[]>([])
const releases = ref<JobRelease[]>([])
const artifact = ref<ArtifactPreview | null>(null)
const activeJob = ref<SyncJob | null>(null)
const message = ref<{ type: 'success' | 'error'; text: string } | null>(null)
const drawerMessage = ref<{ type: 'success' | 'error'; text: string } | null>(null)
const createOpen = ref(false)
const detailOpen = ref(false)
const logOpen = ref(false)
const artifactSaving = ref(false)
const jobSaving = ref(false)
const aiGenerating = ref(false)
const aiApplying = ref(false)
const aiPromptOpen = ref(false)
const aiPreviewOpen = ref(false)
const runtimeDeleting = ref(false)
const rollingBackReleaseId = ref<string | null>(null)
const deletingReleaseId = ref<string | null>(null)
const deletingJobId = ref<string | null>(null)
const aiSuggestion = ref<AISQLSuggestion | null>(null)
const createScheduleOpen = ref(false)
const detailScheduleOpen = ref(false)
const logLoading = ref(false)
const runtimeLogs = ref<RuntimeLogSnapshot | null>(null)
const logAnalysisLoading = ref(false)
const logAnalysisStreamingText = ref('')
const runtimeLogJob = ref<SyncJob | null>(null)
const aiUserPrompt = ref('')
const jobSearchTerm = ref('')
const toasts = ref<Array<{ id: string; type: 'success' | 'error' | 'info'; title: string; text: string }>>([])
const confirmDialog = reactive({
  open: false,
  title: '确认操作',
  message: '',
  confirmLabel: '确认'
})

let confirmResolver: ((value: boolean) => void) | null = null
let logAnalysisAbortController: AbortController | null = null

const form = reactive<JobForm>({
  name: '',
  sourceId: '',
  sourceTableId: '',
  targetCatalog: 'lakehouse',
  targetDatabase: 'default_database',
  targetTable: '',
  syncMode: 'overwrite',
  sqlMode: 'template',
  schedule: {
    enabled: false,
    cron: ''
  },
  resources: {
    jobManagerCpu: '',
    jobManagerMemory: '1024m',
    taskManagerCpu: '',
    taskManagerMemory: '1024m',
    taskManagerReplicas: 1,
    parallelism: 1
  },
  sqlOverride: ''
})

const detailForm = reactive<Omit<JobForm, 'sourceId' | 'sourceTableId' | 'sqlMode' | 'sqlOverride'>>({
  name: '',
  targetCatalog: '',
  targetDatabase: '',
  targetTable: '',
  syncMode: 'overwrite',
  schedule: {
    enabled: false,
    cron: ''
  },
  resources: {
    jobManagerCpu: '',
    jobManagerMemory: '1024m',
    taskManagerCpu: '',
    taskManagerMemory: '1024m',
    taskManagerReplicas: 1,
    parallelism: 1
  }
})

const aiDiffLines = computed<DiffLine[]>(() => {
  if (!aiSuggestion.value) {
    return []
  }
  return buildDiff(aiSuggestion.value.currentSql, aiSuggestion.value.generatedSql)
})

const sourceOptions = computed(() =>
  sources.value.map((source) => ({
    label: formatSourceOption(source),
    value: source.id,
    keywords: [source.name]
  }))
)

const tableOptions = computed(() =>
  tables.value.map((table) => ({
    label: formatTableOption(table),
    value: table.id,
    keywords: [table.tableName]
  }))
)

const syncModeOptions = [
  { label: '全量覆盖', value: 'overwrite' },
  { label: '增量同步', value: 'incremental' }
] as const

const sqlModeOptions = [
  { label: '模板生成', value: 'template' },
  { label: '自定义 SQL', value: 'custom' }
] as const

const aiDiffSummary = computed(() => {
  let added = 0
  let removed = 0
  for (const line of aiDiffLines.value) {
    if (line.type === 'add') added += 1
    if (line.type === 'remove') removed += 1
  }
  return { added, removed }
})

const filteredJobs = computed(() => {
  const keyword = jobSearchTerm.value.trim().toLowerCase()
  if (!keyword) {
    return jobs.value
  }

  return jobs.value.filter((job) => {
    const haystacks = [
      job.id,
      job.name,
      job.targetCatalog,
      job.targetDatabase,
      job.targetTable,
      `${job.targetDatabase}.${job.targetTable}`
    ]
    return haystacks.some((item) => item?.toLowerCase().includes(keyword))
  })
})

const logAnalysisVisible = computed(
  () => logAnalysisLoading.value || logAnalysisStreamingText.value.trim().length > 0
)

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-'
}

function diffMarker(type: DiffLine['type']) {
  if (type === 'add') return '+'
  if (type === 'remove') return '-'
  return ' '
}

function openCreateDrawer() {
  createScheduleOpen.value = false
  createOpen.value = true
}

function pushToast(type: 'success' | 'error' | 'info', title: string, text: string) {
  const id = `${Date.now()}-${Math.random().toString(16).slice(2, 8)}`
  toasts.value = [...toasts.value, { id, type, title, text }]
  window.setTimeout(() => dismissToast(id), 3200)
}

function dismissToast(id: string) {
  toasts.value = toasts.value.filter((item) => item.id !== id)
}

function closeCreateDrawer() {
  createOpen.value = false
  createScheduleOpen.value = false
}

async function openDetailDrawer(id: string) {
  detailOpen.value = true
  drawerMessage.value = null
  artifact.value = null
  try {
    const [job, jobReleases] = await Promise.all([api.getJob(id), api.listJobReleases(id)])
    activeJob.value = job
    syncDetailForm(job)
    detailScheduleOpen.value = job.schedule.enabled
    releases.value = jobReleases
    await previewArtifacts()
  } catch (error) {
    drawerMessage.value = {
      type: 'error',
      text: error instanceof Error ? error.message : '加载任务失败'
    }
  }
}

function closeDetailDrawer() {
  detailOpen.value = false
  aiPreviewOpen.value = false
  aiSuggestion.value = null
}

function closeLogModal() {
  dismissLogAnalysis()
  logOpen.value = false
}

function closeAIPreview() {
  aiPreviewOpen.value = false
  aiSuggestion.value = null
}

function openAIPrompt() {
  aiUserPrompt.value = ''
  aiPromptOpen.value = true
}

function closeAIPrompt() {
  aiPromptOpen.value = false
}

async function loadSources() {
  sources.value = await api.listUsableSources()
  if (!form.sourceId && sources.value.length > 0) {
    form.sourceId = sources.value[0].id
    await loadTables()
  }
}

async function loadTables() {
  if (!form.sourceId) {
    tables.value = []
    return
  }
  tables.value = await api.listUsableSourceTables(form.sourceId)
  if (!form.sourceTableId && tables.value.length > 0) {
    form.sourceTableId = tables.value[0].id
    if (!form.targetTable) {
      form.targetTable = tables.value[0].tableName
    }
  }
}

function formatSourceOption(source: UsableSource) {
  return source.name
}

function formatTableOption(table: UsableSourceTable) {
  return table.tableName
}

async function handleSourceChange() {
  form.sourceTableId = ''
  form.targetTable = ''
  await loadTables()
}

async function loadJobs() {
  jobs.value = await api.listJobs()
}

function requestConfirmation(options: { title: string; message: string; confirmLabel: string }) {
  confirmDialog.title = options.title
  confirmDialog.message = options.message
  confirmDialog.confirmLabel = options.confirmLabel
  confirmDialog.open = true

  return new Promise<boolean>((resolve) => {
    confirmResolver = resolve
  })
}

function resolveConfirmation(result: boolean) {
  confirmDialog.open = false
  if (confirmResolver) {
    confirmResolver(result)
    confirmResolver = null
  }
}

async function deleteJob(job: SyncJob) {
  const confirmed = await requestConfirmation({
    title: '删除同步任务',
    message: `确认删除任务“${job.name}”吗？这会自动清理对应的 FlinkDeployment、CronJob、ConfigMap 以及历史版本记录，但不会删除 namespace。`,
    confirmLabel: '确认删除'
  })
  if (!confirmed) {
    return
  }

  deletingJobId.value = job.id
  try {
    await api.deleteJob(job.id)
    if (activeJob.value?.id === job.id) {
      closeDetailDrawer()
      activeJob.value = null
      artifact.value = null
      releases.value = []
    }
    message.value = { type: 'success', text: `任务已删除：${job.name}` }
    pushToast('success', '任务已删除', `已删除 ${job.name}，并自动清理对应运行资源。`)
    await loadJobs()
  } catch (error) {
    message.value = {
      type: 'error',
      text: error instanceof Error ? error.message : '删除任务失败'
    }
    pushToast('error', '删除任务失败', error instanceof Error ? error.message : '删除任务失败')
  } finally {
    deletingJobId.value = null
  }
}

async function submitJob() {
  try {
    const job = await api.createJob(form)
    message.value = { type: 'success', text: '同步任务已创建。' }
    pushToast('success', '任务已创建', `已创建任务 ${job.name}。`)
    closeCreateDrawer()
    await loadJobs()
    await openDetailDrawer(job.id)
  } catch (error) {
    message.value = {
      type: 'error',
      text: error instanceof Error ? error.message : '创建失败'
    }
    pushToast('error', '创建任务失败', error instanceof Error ? error.message : '创建任务失败')
  }
}

function syncDetailForm(job: SyncJob) {
  detailForm.name = job.name
  detailForm.targetCatalog = job.targetCatalog
  detailForm.targetDatabase = job.targetDatabase
  detailForm.targetTable = job.targetTable
  detailForm.syncMode = job.syncMode
  detailForm.schedule.enabled = job.schedule.enabled
  detailForm.schedule.cron = job.schedule.cron ?? ''
  detailForm.resources.jobManagerCpu = job.resources.jobManagerCpu
  detailForm.resources.jobManagerMemory = job.resources.jobManagerMemory
  detailForm.resources.taskManagerCpu = job.resources.taskManagerCpu
  detailForm.resources.taskManagerMemory = job.resources.taskManagerMemory
  detailForm.resources.taskManagerReplicas = job.resources.taskManagerReplicas
  detailForm.resources.parallelism = job.resources.parallelism
}

function normalizeArtifactForDisplay(
  job: SyncJob,
  preview: ArtifactPreview,
  preferredSQL?: string
) {
  const runtimePreviewSQL = stripManagedBootstrapSQL(preview.sql)
  if (job.sqlMode !== 'custom') {
    return {
      ...preview,
      sql: runtimePreviewSQL
    }
  }

  const displaySQL = stripManagedBootstrapSQL(preferredSQL ?? job.sqlOverride ?? runtimePreviewSQL)
  return {
    ...preview,
    sql: displaySQL
  }
}

function stripManagedBootstrapSQL(sql: string) {
  return sql
    .replace(/-- lakehouse-platform bootstrap:start[\s\S]*?-- lakehouse-platform bootstrap:end\s*/gi, '')
    .trim()
}

async function previewArtifacts() {
  if (!activeJob.value) return
  try {
    const preview = await api.previewJob(activeJob.value.id)
    artifact.value = normalizeArtifactForDisplay(activeJob.value, preview)
  } catch (error) {
    drawerMessage.value = {
      type: 'error',
      text: error instanceof Error ? error.message : '生成预览失败'
    }
    pushToast('error', '预览生成失败', error instanceof Error ? error.message : '生成预览失败')
  }
}

async function saveArtifacts(nextArtifact: ArtifactPreview) {
  if (!activeJob.value) return
  artifactSaving.value = true
  try {
    const preview = await api.updateJobArtifacts(activeJob.value.id, {
      sql: nextArtifact.sql,
      flinkDeploymentYaml: nextArtifact.flinkDeploymentYaml,
      cronJobYaml: nextArtifact.cronJobYaml
    })
    activeJob.value = {
      ...activeJob.value,
      sqlMode: 'custom',
      sqlOverride: nextArtifact.sql
    }
    artifact.value = normalizeArtifactForDisplay(activeJob.value, preview, nextArtifact.sql)
    drawerMessage.value = { type: 'success', text: '产物修改已保存。' }
    pushToast('success', '产物已保存', 'SQL 和 YAML 修改已经保存。')
    await loadJobs()
  } catch (error) {
    drawerMessage.value = {
      type: 'error',
      text: error instanceof Error ? error.message : '保存失败'
    }
    pushToast('error', '保存产物失败', error instanceof Error ? error.message : '保存失败')
  } finally {
    artifactSaving.value = false
  }
}

async function resetArtifacts() {
  if (!activeJob.value) return
  artifactSaving.value = true
  try {
    const preview = await api.resetJobArtifacts(activeJob.value.id)
    activeJob.value = {
      ...activeJob.value,
      sqlMode: 'template',
      sqlOverride: ''
    }
    artifact.value = preview
    drawerMessage.value = { type: 'success', text: '已恢复生成产物。' }
    pushToast('success', '已恢复产物', '已切回平台生成的默认产物。')
    await loadJobs()
  } catch (error) {
    drawerMessage.value = {
      type: 'error',
      text: error instanceof Error ? error.message : '恢复失败'
    }
    pushToast('error', '恢复产物失败', error instanceof Error ? error.message : '恢复失败')
  } finally {
    artifactSaving.value = false
  }
}

async function releaseJob() {
  if (!activeJob.value) return
  try {
    await api.releaseJob(activeJob.value.id)
    drawerMessage.value = { type: 'success', text: '发布成功，版本记录已更新并已下发到 Kubernetes。' }
    pushToast('success', '发布成功', '任务资源已经成功下发到 Kubernetes。')
    await openDetailDrawer(activeJob.value.id)
    await loadJobs()
  } catch (error) {
    drawerMessage.value = {
      type: 'error',
      text: error instanceof Error ? error.message : '发布失败'
    }
    pushToast('error', '发布失败', error instanceof Error ? error.message : '发布失败')
  }
}

async function saveJobConfig() {
  if (!activeJob.value) return
  jobSaving.value = true
  const previousSchedule = {
    enabled: activeJob.value.schedule.enabled,
    cron: activeJob.value.schedule.cron ?? ''
  }
  try {
    const job = await api.updateJob(activeJob.value.id, {
      name: detailForm.name,
      targetCatalog: detailForm.targetCatalog,
      targetDatabase: detailForm.targetDatabase,
      targetTable: detailForm.targetTable,
      syncMode: detailForm.syncMode,
      schedule: {
        enabled: detailForm.schedule.enabled,
        cron: detailForm.schedule.enabled ? detailForm.schedule.cron : ''
      },
      resources: { ...detailForm.resources }
    })
    activeJob.value = job
    syncDetailForm(job)

    const scheduleChanged =
      previousSchedule.enabled !== job.schedule.enabled ||
      (job.schedule.enabled && previousSchedule.cron !== (job.schedule.cron ?? ''))

    if (scheduleChanged) {
      try {
        const preview = await api.syncJobSchedule(job.id)
        artifact.value = normalizeArtifactForDisplay(job, preview)
        if (job.schedule.enabled) {
          drawerMessage.value = { type: 'success', text: '任务配置已保存，CronJob 资源已同步到 Kubernetes。' }
          pushToast('success', '调度已启用', 'CronJob 资源已创建或更新，同时预览已刷新。')
        } else {
          drawerMessage.value = { type: 'success', text: '任务配置已保存，CronJob 资源已从 Kubernetes 删除。' }
          pushToast('success', '调度已关闭', 'CronJob 资源已删除，同时预览已切换为 disabled。')
        }
      } catch (error) {
        await previewArtifacts()
        const text = error instanceof Error ? error.message : '调度资源同步失败'
        drawerMessage.value = { type: 'error', text: `任务配置已保存，但调度资源同步失败：${text}` }
        pushToast('error', '调度同步失败', text)
        await loadJobs()
        return
      }
    } else {
      drawerMessage.value = { type: 'success', text: '任务基础配置已保存。' }
      pushToast('success', '配置已保存', '任务基础信息和调度配置已更新。')
      await previewArtifacts()
    }

    await loadJobs()
  } catch (error) {
    drawerMessage.value = {
      type: 'error',
      text: error instanceof Error ? error.message : '保存任务失败'
    }
    pushToast('error', '保存配置失败', error instanceof Error ? error.message : '保存任务失败')
  } finally {
    jobSaving.value = false
  }
}

async function deleteRuntime() {
  if (!activeJob.value) return

  const confirmed = await requestConfirmation({
    title: '下线并清理资源',
    message: `确认下线并清理任务“${activeJob.value.name}”的 K8s 运行资源吗？任务配置和历史版本会保留。`,
    confirmLabel: '确认清理'
  })
  if (!confirmed) {
    return
  }

  runtimeDeleting.value = true
  try {
    await api.deleteJobRuntime(activeJob.value.id)
    drawerMessage.value = { type: 'success', text: 'Kubernetes 运行资源已清理，任务保留在平台中。' }
    pushToast('success', '资源已清理', '当前任务对应的 Kubernetes 运行资源已删除。')
    await openDetailDrawer(activeJob.value.id)
    await loadJobs()
  } catch (error) {
    drawerMessage.value = {
      type: 'error',
      text: error instanceof Error ? error.message : '清理失败'
    }
    pushToast('error', '清理资源失败', error instanceof Error ? error.message : '清理失败')
  } finally {
    runtimeDeleting.value = false
  }
}

async function rollbackRelease(releaseId: string) {
  if (!activeJob.value) return
  rollingBackReleaseId.value = releaseId
  try {
    await api.rollbackJobRelease(activeJob.value.id, releaseId)
    drawerMessage.value = { type: 'success', text: '历史版本已回滚并重新发布到 Kubernetes。' }
    pushToast('success', '回滚成功', '历史版本已经重新发布到 Kubernetes。')
    await openDetailDrawer(activeJob.value.id)
    await loadJobs()
  } catch (error) {
    drawerMessage.value = {
      type: 'error',
      text: error instanceof Error ? error.message : '回滚失败'
    }
    pushToast('error', '回滚失败', error instanceof Error ? error.message : '回滚失败')
  } finally {
    rollingBackReleaseId.value = null
  }
}

async function deleteRelease(release: JobRelease) {
  if (!activeJob.value) return

  const confirmed = await requestConfirmation({
    title: '删除历史版本',
    message: `确认删除历史版本 v${release.version} 吗？删除后将无法再回滚到这个版本。`,
    confirmLabel: '确认删除'
  })
  if (!confirmed) {
    return
  }

  deletingReleaseId.value = release.id
  try {
    await api.deleteJobRelease(activeJob.value.id, release.id)
    drawerMessage.value = { type: 'success', text: '历史版本已删除。' }
    pushToast('success', '历史版本已删除', '该版本记录已经移除。')
    releases.value = await api.listJobReleases(activeJob.value.id)
    await loadJobs()
  } catch (error) {
    drawerMessage.value = {
      type: 'error',
      text: error instanceof Error ? error.message : '删除历史版本失败'
    }
    pushToast('error', '删除历史版本失败', error instanceof Error ? error.message : '删除历史版本失败')
  } finally {
    deletingReleaseId.value = null
  }
}

async function generateAISQL() {
  if (!activeJob.value) return
  aiGenerating.value = true
  try {
    aiSuggestion.value = await api.generateJobAISQL(activeJob.value.id, {
      userPrompt: aiUserPrompt.value,
      currentSql: artifact.value?.sql ?? ''
    })
    aiPromptOpen.value = false
    aiPreviewOpen.value = true
    pushToast('info', 'AI 草稿已生成', '请先确认差异，再决定是否应用。')
  } catch (error) {
    drawerMessage.value = {
      type: 'error',
      text: error instanceof Error ? error.message : 'AI 生成失败'
    }
    pushToast('error', 'AI 生成失败', error instanceof Error ? error.message : 'AI 生成失败')
  } finally {
    aiGenerating.value = false
  }
}

async function applyAISQL() {
  if (!activeJob.value || !aiSuggestion.value) return
  aiApplying.value = true
  try {
    const appliedSQL = aiSuggestion.value.generatedSql
    const preview = await api.applyJobAISQL(activeJob.value.id, {
      sql: appliedSQL
    })
    activeJob.value = {
      ...activeJob.value,
      sqlMode: 'custom',
      sqlOverride: appliedSQL
    }
    artifact.value = normalizeArtifactForDisplay(activeJob.value, preview, appliedSQL)
    drawerMessage.value = { type: 'success', text: 'AI SQL 已写入当前编辑器，你可以继续人工调整后再发布。' }
    pushToast('success', 'AI SQL 已应用', '已经写入编辑器，可继续人工调整。')
    closeAIPreview()
    await loadJobs()
  } catch (error) {
    drawerMessage.value = {
      type: 'error',
      text: error instanceof Error ? error.message : '应用 AI SQL 失败'
    }
    pushToast('error', '应用 AI SQL 失败', error instanceof Error ? error.message : '应用 AI SQL 失败')
  } finally {
    aiApplying.value = false
  }
}

async function openRuntimeLogs(job?: SyncJob) {
  runtimeLogJob.value = job ?? activeJob.value
  dismissLogAnalysis()
  logOpen.value = true
  await refreshRuntimeLogs()
}

async function refreshRuntimeLogs() {
  if (!runtimeLogJob.value) return
  logLoading.value = true
  try {
    runtimeLogs.value = await api.jobRuntimeLogs(runtimeLogJob.value.id)
  } catch (error) {
    pushToast('error', '获取日志失败', error instanceof Error ? error.message : '获取日志失败')
  } finally {
    logLoading.value = false
  }
}

async function analyzeRuntimeLogs() {
  if (!runtimeLogJob.value) return
  if (logAnalysisAbortController) {
    logAnalysisAbortController.abort()
  }
  const controller = new AbortController()
  logAnalysisAbortController = controller
  logAnalysisLoading.value = true
  logAnalysisStreamingText.value = ''
  try {
    const content = await api.streamJobRuntimeLogAnalysis(
      runtimeLogJob.value.id,
      {
        userPrompt: ''
      },
      {
        signal: controller.signal,
        onChunk(chunk) {
          logAnalysisStreamingText.value += chunk
        }
      }
    )
    if (logAnalysisAbortController === controller && !logAnalysisStreamingText.value.trim()) {
      logAnalysisStreamingText.value = content.trim()
    }
  } catch (error) {
    if (controller.signal.aborted) {
      return
    }
    pushToast('error', 'AI 分析失败', error instanceof Error ? error.message : 'AI 分析失败')
  } finally {
    if (logAnalysisAbortController === controller) {
      logAnalysisAbortController = null
      logAnalysisLoading.value = false
    }
    if (controller.signal.aborted && logAnalysisAbortController === null) {
      logAnalysisLoading.value = false
    }
  }
}

function dismissLogAnalysis() {
  if (logAnalysisAbortController) {
    logAnalysisAbortController.abort()
    logAnalysisAbortController = null
  }
  logAnalysisLoading.value = false
  logAnalysisStreamingText.value = ''
}

function buildDiff(currentSQL: string, generatedSQL: string): DiffLine[] {
  const currentLines = currentSQL.split('\n')
  const generatedLines = generatedSQL.split('\n')
  const dp: number[][] = Array.from({ length: currentLines.length + 1 }, () =>
    Array.from({ length: generatedLines.length + 1 }, () => 0)
  )

  for (let i = currentLines.length - 1; i >= 0; i -= 1) {
    for (let j = generatedLines.length - 1; j >= 0; j -= 1) {
      if (currentLines[i] === generatedLines[j]) {
        dp[i][j] = dp[i + 1][j + 1] + 1
      } else {
        dp[i][j] = Math.max(dp[i + 1][j], dp[i][j + 1])
      }
    }
  }

  const diff: DiffLine[] = []
  let i = 0
  let j = 0
  while (i < currentLines.length && j < generatedLines.length) {
    if (currentLines[i] === generatedLines[j]) {
      diff.push({ type: 'context', text: currentLines[i] })
      i += 1
      j += 1
      continue
    }
    if (dp[i + 1][j] >= dp[i][j + 1]) {
      diff.push({ type: 'remove', text: currentLines[i] })
      i += 1
      continue
    }
    diff.push({ type: 'add', text: generatedLines[j] })
    j += 1
  }

  while (i < currentLines.length) {
    diff.push({ type: 'remove', text: currentLines[i] })
    i += 1
  }
  while (j < generatedLines.length) {
    diff.push({ type: 'add', text: generatedLines[j] })
    j += 1
  }

  return diff
}

onMounted(async () => {
  await Promise.all([loadSources(), loadJobs()])
})

onBeforeUnmount(() => {
  dismissLogAnalysis()
})
</script>

<style scoped>
.table-actions {
  justify-content: flex-start;
  align-items: center;
  gap: 0.9rem;
}

.job-search {
  display: flex;
  align-items: center;
  gap: 0.55rem;
  min-width: min(100%, 15rem);
  max-width: 18rem;
  flex: 0 1 18rem;
  box-sizing: border-box;
  padding: 12px 16px;
  border: 1px solid rgba(15, 23, 42, 0.08);
  border-radius: 16px;
  background:
    linear-gradient(180deg, rgba(255, 255, 255, 0.96), rgba(248, 250, 252, 0.94));
  box-shadow:
    0 8px 18px rgba(15, 23, 42, 0.06),
    inset 0 1px 0 rgba(255, 255, 255, 0.9);
}

.job-search:focus-within {
  border-color: rgba(14, 116, 144, 0.28);
  box-shadow:
    0 14px 34px rgba(14, 116, 144, 0.12),
    0 0 0 4px rgba(34, 211, 238, 0.12);
}

.job-search-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.35rem;
  color: rgba(14, 116, 144, 0.86);
  font-size: 0.98rem;
  line-height: 1;
}

.job-search-input {
  flex: 1;
  min-width: 0;
  border: none;
  outline: none;
  background: transparent;
  color: #0f172a;
  font-size: 0.95rem;
  line-height: 1.2;
}

.job-search-input::placeholder {
  color: #94a3b8;
}

.job-search-clear {
  border: none;
  border-radius: 999px;
  background: rgba(14, 116, 144, 0.08);
  color: #0f766e;
  padding: 0.28rem 0.62rem;
  font-size: 0.76rem;
  cursor: pointer;
  transition: background 0.2s ease, transform 0.2s ease;
}

.job-refresh-button {
  margin-left: auto;
}

.job-search-clear:hover {
  background: rgba(14, 116, 144, 0.14);
  transform: translateY(-1px);
}

.search-hint {
  margin-top: -0.15rem;
}

@media (max-width: 720px) {
  .table-actions {
    flex-wrap: wrap;
  }

  .job-search {
    min-width: 100%;
    flex-basis: 100%;
  }

  .job-refresh-button {
    margin-left: 0;
  }
}
</style>
