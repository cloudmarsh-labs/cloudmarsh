<template>
  <section class="admin-page">
    <div class="admin-toolbar">
      <div>
        <h3>同步任务管理</h3>
      </div>
      <UiButton variant="primary" label="创建同步任务" @click="openCreateDrawer" />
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
        <UiButton
          v-if="!batchMode"
          variant="ghost"
          label="批量操作"
          @click="enterBatchMode"
        />
        <UiButton class="job-refresh-button" variant="ghost" label="刷新列表" @click="loadJobs()" />
      </div>
      <div v-if="batchMode" class="job-batch-panel">
        <span class="job-batch-panel-text">
          批量模式 · 已选择 {{ selectedJobIds.length }} 个任务
        </span>
        <div class="job-batch-panel-actions">
          <UiButton
            variant="ghost"
            size="small"
            label="发布选中"
            :disabled="!selectedJobIds.length || batchActionLoading"
            :loading="batchAction === 'release'"
            loading-text="发布中..."
            @click="batchReleaseJobs"
          />
          <UiButton
            variant="ghost"
            size="small"
            label="下线选中"
            :disabled="!selectedJobIds.length || batchActionLoading"
            :loading="batchAction === 'offline'"
            loading-text="下线中..."
            @click="batchOfflineJobs"
          />
          <UiButton
            variant="ghost"
            size="small"
            label="退出批量"
            :disabled="batchActionLoading"
            @click="exitBatchMode"
          />
        </div>
      </div>
      <p v-if="jobSearchTerm" class="muted search-hint">
        当前页匹配 {{ filteredJobs.length }} 个任务
      </p>
      <p v-if="batchMode && selectedJobIds.length" class="muted search-hint">
        已选择 {{ selectedJobIds.length }} 个任务，可批量发布或下线运行资源。
      </p>
      <div class="admin-table-wrap job-table-wrap">
        <table class="admin-table job-admin-table">
          <thead>
            <tr>
              <th v-if="batchMode" class="job-col-select">
                <input
                  type="checkbox"
                  :checked="allFilteredJobsSelected"
                  :indeterminate="someFilteredJobsSelected"
                  aria-label="选择当前页任务"
                  @change="toggleSelectFilteredJobs"
                />
              </th>
              <th class="job-col-name">任务名</th>
              <th class="job-col-target">目标表</th>
              <th class="job-col-target-source">目标源</th>
              <th class="job-col-mode">模式</th>
              <th class="job-col-schedule">调度</th>
              <th class="job-col-status">状态</th>
              <th class="job-col-last-run">最近运行</th>
              <th class="job-col-updated">更新时间</th>
              <th class="job-col-actions">操作</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="job in filteredJobs" :key="job.id">
              <td v-if="batchMode" class="job-select-cell">
                <input
                  type="checkbox"
                  :checked="selectedJobIds.includes(job.id)"
                  :aria-label="`选择任务 ${job.name}`"
                  @change="toggleSelectJob(job.id)"
                />
              </td>
              <td class="job-name-cell">
                <strong class="job-name-text">{{ job.name }}</strong>
              </td>
              <td class="job-target-cell">
                <span class="job-code-text">{{ jobTargetPath(job) }}</span>
              </td>
              <td class="job-target-source-cell">
                <span class="target-source-tag" :class="targetEndpointClass(job)">
                  {{ targetEndpointLabel(job) }}
                </span>
              </td>
              <td>{{ job.syncMode }}</td>
              <td class="job-schedule-cell">
                <span class="job-schedule-text">{{ job.schedule.enabled ? job.schedule.cron : '单次执行' }}</span>
              </td>
              <td><span class="badge status-badge" :class="job.status">{{ job.status }}</span></td>
              <td class="job-last-run-cell">
                <div v-if="job.lastRun" class="run-status-inline">
                  <span class="run-pill" :class="runStatusClass(job.lastRun.status)">
                    <span class="run-pill-dot"></span>
                    {{ runStatusLabel(job.lastRun.status) }}
                  </span>
                </div>
                <span v-else class="muted">暂无记录</span>
              </td>
              <td class="job-updated-cell">{{ formatDate(job.updatedAt) }}</td>
              <td class="job-actions-cell">
                <div class="table-row-actions job-row-actions">
                  <UiButton variant="ghost" size="small" label="配置" @click="openConfigDrawer(job.id)" />
                  <UiButton variant="ghost" size="small" label="详情" @click="openJobRunsModal(job.id)" />
                  <UiButton
                    variant="ghost"
                    size="small"
                    label="日志"
                    :disabled="logLoading && runtimeLogJob?.id !== job.id"
                    :loading="logLoading && runtimeLogJob?.id === job.id"
                    loading-text="加载中..."
                    @click="openRuntimeLogs(job)"
                  />
                  <UiButton
                    variant="ghost"
                    size="small"
                    label="删除"
                    :disabled="deletingJobId === job.id"
                    :loading="deletingJobId === job.id"
                    loading-text="删除中..."
                    title="删除任务并清理运行资源"
                    @click="deleteJob(job)"
                  />
                </div>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <div v-if="jobTotal > jobPageSize" class="job-pagination">
        <span class="muted">
          第 {{ jobPage }} / {{ jobPageCount }} 页 · 共 {{ jobTotal }} 个任务 · 每页 {{ jobPageSize }} 条
        </span>
        <div class="button-row">
          <UiButton variant="ghost" size="small" label="上一页" :disabled="jobPage <= 1" @click="goJobPage(jobPage - 1)" />
          <UiButton
            variant="ghost"
            size="small"
            label="下一页"
            :disabled="jobPage >= jobPageCount"
            @click="goJobPage(jobPage + 1)"
          />
        </div>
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
          <span>同步源</span>
          <SearchSelect
            v-model="form.sourceId"
            :options="syncSourceOptions"
            placeholder="请选择同步源"
            searchable
            @change="handleSourceChange"
          />
        </label>
        <template v-if="isLakehouseId(form.sourceId)">
          <label>
            <span>湖仓 Catalog</span>
            <input v-model="form.sourceCatalog" required placeholder="lakehouse" />
          </label>
          <label>
            <span>源库</span>
            <input v-model="form.sourceDatabase" required placeholder="sync_sample_v2" />
          </label>
          <label>
            <span>源表</span>
            <input v-model="form.sourceTable" required placeholder="origin_host_traffic_data" />
          </label>
        </template>
        <label v-else>
          <span>源表</span>
          <SearchSelect
            v-model="form.sourceTableId"
            :options="tableOptions"
            placeholder="请选择源表"
            searchable
          />
        </label>
        <label>
          <span>同步目标</span>
          <SearchSelect
            v-model="form.targetSourceId"
            :options="syncTargetOptions"
            placeholder="请选择同步目标"
            searchable
            @change="handleTargetChange"
          />
        </label>
        <label v-if="isLakehouseId(form.targetSourceId)">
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
        <section v-if="showCreateIncrementalConfig" class="config-section full-row">
          <button class="section-toggle" type="button" @click="toggleCreateIncremental">
            <span>增量字段配置</span>
            <span>{{ form.incremental.enabled ? '按字段过滤' : '无' }}</span>
          </button>
          <div v-if="form.incremental.enabled" class="incremental-panel">
            <div
              v-for="(condition, index) in form.incremental.conditions"
              :key="`create-incremental-${index}`"
              class="incremental-row"
            >
              <SearchSelect
                v-if="index > 0"
                v-model="condition.logic"
                class="incremental-logic-select"
                :options="incrementalLogicOptions"
                placeholder="关系"
              />
              <span v-else class="incremental-first-label">WHERE</span>
              <SearchSelect
                v-model="condition.field"
                :options="incrementalFieldOptions"
                class="incremental-field-select"
                placeholder="选择增量字段"
                searchable
              />
              <button
                class="ghost-button small"
                type="button"
                :disabled="form.incremental.conditions.length <= 1"
                @click="removeCreateIncrementalCondition(index)"
              >
                删除
              </button>
            </div>
            <div class="button-row">
              <button class="ghost-button small" type="button" @click="addCreateIncrementalCondition">
                增加字段
              </button>
              <button class="ghost-button small" type="button" @click="clearCreateIncremental">
                选择无
              </button>
            </div>
            <p class="muted">展示源表全部字段。发布时会用 ${WINDOW_START} / ${WINDOW_END} 生成窗口条件。</p>
          </div>
          <p v-else class="muted">默认不添加 WHERE 条件，增量模式只切换为 INSERT INTO。需要窗口过滤时再打开字段配置。</p>
        </section>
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
          <textarea
            v-model="form.sqlOverride"
            rows="8"
            :placeholder="
              isClickHouseTarget(form.targetSourceId)
                ? clickHouseSQLPlaceholder
                : '输入自定义 Flink SQL'
            "
          />
        </label>
        <div class="form-actions full-row">
          <button class="primary-button" type="submit">保存任务</button>
          <button class="ghost-button" type="button" @click="closeCreateDrawer">取消</button>
        </div>
      </form>
    </SlideDrawer>

    <SlideDrawer :open="detailOpen" title="配置任务与发布" @close="closeDetailDrawer">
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
              <span>同步源</span>
              <SearchSelect
                v-if="isDraftJob(activeJob)"
                v-model="detailForm.sourceId"
                :options="syncSourceOptions"
                placeholder="请选择同步源"
                searchable
                @change="handleDetailSourceChange"
              />
              <input v-else :value="sourceEndpointLabel(activeJob)" disabled />
            </label>
            <template v-if="isLakehouseId(detailForm.sourceId)">
              <label>
                <span>湖仓 Catalog</span>
                <input v-model="detailForm.sourceCatalog" required />
              </label>
              <label>
                <span>源库</span>
                <input v-model="detailForm.sourceDatabase" required />
              </label>
              <label>
                <span>源表</span>
                <input v-model="detailForm.sourceTable" required />
              </label>
            </template>
            <label v-else>
              <span>源表</span>
              <SearchSelect
                v-model="detailForm.sourceTableId"
                :options="detailTableOptions"
                placeholder="请选择源表"
                searchable
              />
            </label>
            <label>
              <span>同步目标</span>
              <SearchSelect
                v-model="detailForm.targetSourceId"
                :options="syncTargetOptions"
                placeholder="请选择同步目标"
                searchable
                @change="handleDetailTargetChange"
              />
            </label>
            <label v-if="isLakehouseId(detailForm.targetSourceId)">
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
            <section v-if="showDetailIncrementalConfig" class="config-section full-row">
              <button class="section-toggle" type="button" @click="toggleDetailIncremental">
                <span>增量字段配置</span>
                <span>{{ detailForm.incremental.enabled ? '按字段过滤' : '无' }}</span>
              </button>
              <div v-if="detailForm.incremental.enabled" class="incremental-panel">
                <div
                  v-for="(condition, index) in detailForm.incremental.conditions"
                  :key="`detail-incremental-${index}`"
                  class="incremental-row"
                >
                  <SearchSelect
                    v-if="index > 0"
                    v-model="condition.logic"
                    class="incremental-logic-select"
                    :options="incrementalLogicOptions"
                    placeholder="关系"
                  />
                  <span v-else class="incremental-first-label">WHERE</span>
                  <SearchSelect
                    v-model="condition.field"
                    :options="detailIncrementalFieldOptions"
                    class="incremental-field-select"
                    placeholder="选择增量字段"
                    searchable
                  />
                  <button
                    class="ghost-button small"
                    type="button"
                    :disabled="detailForm.incremental.conditions.length <= 1"
                    @click="removeDetailIncrementalCondition(index)"
                  >
                    删除
                  </button>
                </div>
                <div class="button-row">
                  <button class="ghost-button small" type="button" @click="addDetailIncrementalCondition">
                    增加字段
                  </button>
                  <button class="ghost-button small" type="button" @click="clearDetailIncremental">
                    选择无
                  </button>
                </div>
                <p class="muted">
                  多个字段按从上到下渲染，字段之间可单独选择 AND 或 OR。
                </p>
              </div>
              <p v-else class="muted">当前不使用字段窗口过滤。打开后可以添加多个字段并选择 AND / OR 关系。</p>
            </section>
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
            <strong>{{ jobTargetPath(activeJob) }}</strong>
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

    <OverlayModal :open="jobRunsOpen" title="任务详情" size="wide" @close="closeJobRunsModal">
      <div class="stack job-runs-modal-body">
        <div class="job-runs-modal-head">
          <div>
            <h3>{{ jobRunsJob?.name ?? '任务详情' }}</h3>
            <p class="muted">
              <template v-if="jobRunsJob">
                {{ jobTargetPath(jobRunsJob) }} ·
                {{ jobRunsJob.schedule.enabled ? jobRunsJob.schedule.cron : '未启用调度' }}
              </template>
              <template v-else>查看最近 20 次同步执行记录。</template>
            </p>
          </div>
          <button class="primary-button" type="button" :disabled="jobRunsLoading || !jobRunsJob" @click="refreshJobRunsModal">
            {{ jobRunsLoading ? '刷新中...' : '刷新详情' }}
          </button>
        </div>

        <p v-if="jobRunsOverview" class="run-refresh-note">更新于 {{ formatDate(jobRunsOverview.refreshedAt) }}</p>
        <p v-if="jobRunsError" class="notice-banner error">{{ jobRunsError }}</p>

        <div v-if="jobRunsOverview?.recentRuns.length" class="admin-table-wrap job-runs-modal-table-wrap">
          <table class="admin-table job-runs-table">
            <thead>
              <tr>
                <th>结果</th>
                <th>触发时间</th>
                <th>开始时间</th>
                <th>结束时间</th>
                <th>Flink Job ID</th>
                <th>K8s Job</th>
                <th>错误摘要</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="run in jobRunsOverview.recentRuns" :key="run.id">
                <td>
                  <span class="run-pill" :class="runStatusClass(run.status)">
                    <span class="run-pill-dot"></span>
                    {{ runStatusLabel(run.status) }}
                  </span>
                </td>
                <td>{{ formatDate(run.triggeredAt) }}</td>
                <td>{{ formatDate(run.startedAt) }}</td>
                <td>{{ formatDate(run.finishedAt) }}</td>
                <td class="job-runs-mono">{{ run.flinkJobId || '-' }}</td>
                <td class="job-runs-mono">{{ run.kubernetesJobName || '-' }}</td>
                <td class="job-runs-error">{{ run.errorSummary || '-' }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-else-if="!jobRunsLoading" class="muted">当前还没有采集到执行记录。</p>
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
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { api } from '../api/client'
import ArtifactViewer from '../components/ArtifactViewer.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import OverlayModal from '../components/OverlayModal.vue'
import PanelCard from '../components/PanelCard.vue'
import SearchSelect from '../components/SearchSelect.vue'
import SlideDrawer from '../components/SlideDrawer.vue'
import ToastStack from '../components/ToastStack.vue'
import UiButton from '../components/UiButton.vue'
import type {
  AISQLSuggestion,
  ArtifactPreview,
  IncrementalConfig,
  IncrementalLogic,
  JobRun,
  JobRunOverview,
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
  sourceCatalog: string
  sourceDatabase: string
  sourceTable: string
  targetSourceId: string
  targetCatalog: string
  targetDatabase: string
  targetTable: string
  syncMode: SyncMode
  sqlMode: SQLMode
  schedule: ScheduleSpec
  resources: ResourceSpec
  incremental: IncrementalConfig
  sqlOverride: string
}

interface DiffLine {
  type: 'context' | 'add' | 'remove'
  text: string
}

const jobs = ref<SyncJob[]>([])
const sources = ref<UsableSource[]>([])
const tables = ref<UsableSourceTable[]>([])
const detailTables = ref<UsableSourceTable[]>([])
const releases = ref<JobRelease[]>([])
const artifact = ref<ArtifactPreview | null>(null)
const activeJob = ref<SyncJob | null>(null)
const message = ref<{ type: 'success' | 'error'; text: string } | null>(null)
const drawerMessage = ref<{ type: 'success' | 'error'; text: string } | null>(null)
const createOpen = ref(false)
const detailOpen = ref(false)
const logOpen = ref(false)
const jobRunsOpen = ref(false)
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
const jobRunsLoading = ref(false)
const jobRunsOverview = ref<JobRunOverview | null>(null)
const jobRunsJob = ref<SyncJob | null>(null)
const jobRunsError = ref('')
const runtimeLogs = ref<RuntimeLogSnapshot | null>(null)
const logAnalysisLoading = ref(false)
const logAnalysisStreamingText = ref('')
const runtimeLogJob = ref<SyncJob | null>(null)
const aiUserPrompt = ref('')
const jobSearchTerm = ref('')
const jobPage = ref(1)
const jobPageSize = ref(20)
const jobTotal = ref(0)
const selectedJobIds = ref<string[]>([])
const batchAction = ref<'release' | 'offline' | ''>('')
const batchMode = ref(false)
const toasts = ref<Array<{ id: string; type: 'success' | 'error' | 'info'; title: string; text: string }>>([])
const confirmDialog = reactive({
  open: false,
  title: '确认操作',
  message: '',
  confirmLabel: '确认'
})

let confirmResolver: ((value: boolean) => void) | null = null
let logAnalysisAbortController: AbortController | null = null
const LAKEHOUSE_SOURCE_ID = '__lakehouse__'
const clickHouseSQLPlaceholder = `INSERT INTO default_catalog.default_database.ck_<目标表>_sink
SELECT ...
FROM lakehouse.db.table;`

const form = reactive<JobForm>({
  name: '',
  sourceId: '',
  sourceTableId: '',
  sourceCatalog: 'lakehouse',
  sourceDatabase: '',
  sourceTable: '',
  targetSourceId: LAKEHOUSE_SOURCE_ID,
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
  incremental: {
    enabled: false,
    conditions: []
  },
  sqlOverride: ''
})

const detailForm = reactive<Omit<JobForm, 'sqlMode' | 'sqlOverride'>>({
  name: '',
  sourceId: '',
  sourceTableId: '',
  sourceCatalog: '',
  sourceDatabase: '',
  sourceTable: '',
  targetSourceId: LAKEHOUSE_SOURCE_ID,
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
  },
  incremental: {
    enabled: false,
    conditions: []
  }
})

const aiDiffLines = computed<DiffLine[]>(() => {
  if (!aiSuggestion.value) {
    return []
  }
  return buildDiff(aiSuggestion.value.currentSql, aiSuggestion.value.generatedSql)
})

const lakehouseOption = {
  label: '平台湖仓 lakehouse',
  value: LAKEHOUSE_SOURCE_ID,
  keywords: ['lakehouse', 'iceberg', 'amoro']
}

const syncSourceOptions = computed(() => [
  lakehouseOption,
  ...sources.value.map((source) => ({
    label: formatSourceOption(source),
    value: source.id,
    keywords: [source.name, source.databaseName]
  }))
])

const syncTargetOptions = computed(() =>
  [
    lakehouseOption,
    ...sources.value.map((source) => ({
      label: formatSourceOption(source),
      value: source.id,
      keywords: [source.name, source.databaseName],
      disabled: source.type !== 'clickhouse'
    }))
  ]
)

const tableOptions = computed(() =>
  tables.value.map((table) => ({
    label: formatTableOption(table),
    value: table.id,
    keywords: [table.tableName]
  }))
)

const detailTableOptions = computed(() =>
  detailTables.value.map((table) => ({
    label: formatTableOption(table),
    value: table.id,
    keywords: [table.tableName]
  }))
)

const selectedCreateTable = computed(() =>
  tables.value.find((table) => table.id === form.sourceTableId) ?? null
)

const selectedDetailTable = computed(() =>
  detailTables.value.find((table) => table.id === detailForm.sourceTableId) ?? null
)

const showCreateIncrementalConfig = computed(
  () =>
    form.syncMode === 'incremental' &&
    !isLakehouseId(form.sourceId) &&
    isLakehouseId(form.targetSourceId)
)

const showDetailIncrementalConfig = computed(
  () =>
    detailForm.syncMode === 'incremental' &&
    !isLakehouseId(detailForm.sourceId) &&
    isLakehouseId(detailForm.targetSourceId)
)

const incrementalFieldOptions = computed(() => buildIncrementalFieldOptions(selectedCreateTable.value))

const detailIncrementalFieldOptions = computed(() => buildIncrementalFieldOptions(selectedDetailTable.value))

const syncModeOptions = [
  { label: '全量覆盖', value: 'overwrite' },
  { label: '增量同步', value: 'incremental' }
] as const

const incrementalLogicOptions = [
  { label: 'AND', value: 'AND' },
  { label: 'OR', value: 'OR' }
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
      `${job.targetDatabase}.${job.targetTable}`,
      jobTargetPath(job),
      sourceEndpointLabel(job),
      targetEndpointLabel(job)
    ]
    return haystacks.some((item) => item?.toLowerCase().includes(keyword))
  })
})

const logAnalysisVisible = computed(
  () => logAnalysisLoading.value || logAnalysisStreamingText.value.trim().length > 0
)

const jobPageCount = computed(() => Math.max(1, Math.ceil(jobTotal.value / jobPageSize.value)))

const batchActionLoading = computed(() => batchAction.value !== '')

const allFilteredJobsSelected = computed(() => {
  if (!filteredJobs.value.length) return false
  return filteredJobs.value.every((job) => selectedJobIds.value.includes(job.id))
})

const someFilteredJobsSelected = computed(() => {
  if (!filteredJobs.value.length || allFilteredJobsSelected.value) return false
  return filteredJobs.value.some((job) => selectedJobIds.value.includes(job.id))
})

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-'
}

function runStatusLabel(status: JobRun['status']) {
  if (status === 'deploying') return '发布中'
  if (status === 'success') return '成功'
  if (status === 'failed') return '失败'
  if (status === 'canceled') return '已取消'
  if (status === 'offline') return '已下线'
  return '运行中'
}

function runStatusClass(status: JobRun['status']) {
  return `run-status-${status}`
}

function isLakehouseId(value?: string | null) {
  return !value || value === LAKEHOUSE_SOURCE_ID
}

function isDraftJob(job?: SyncJob | null) {
  return job?.status === 'draft'
}

function sourceById(id?: string) {
  return sources.value.find((source) => source.id === id)
}

function isClickHouseTarget(id?: string | null) {
  return sourceById(id ?? '')?.type === 'clickhouse'
}

function sourceEndpointLabel(job: SyncJob) {
  if (isLakehouseId(job.sourceId)) return '湖仓'
  return sourceById(job.sourceId)?.name ?? '外部源'
}

function targetEndpointLabel(job: SyncJob) {
  if (isLakehouseId(job.targetSourceId)) return '湖仓'
  const source = sourceById(job.targetSourceId)
  return source?.name ?? source?.type ?? '外部目标'
}

function targetEndpointClass(job: SyncJob) {
  if (isLakehouseId(job.targetSourceId)) return 'lakehouse'
  const source = sourceById(job.targetSourceId)
  if (source?.type === 'clickhouse') return 'clickhouse'
  return 'external'
}

function jobTargetPath(job: SyncJob) {
  return `${job.targetDatabase}.${job.targetTable}`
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
    await loadDetailTables()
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

function openConfigDrawer(id: string) {
  void openDetailDrawer(id)
}

async function loadJobRunsModal(id: string) {
  jobRunsLoading.value = true
  jobRunsError.value = ''
  try {
    const [job, overview] = await Promise.all([api.getJob(id), api.getJobRuns(id)])
    jobRunsJob.value = job
    jobRunsOverview.value = overview
  } catch (error) {
    jobRunsError.value = error instanceof Error ? error.message : '加载任务详情失败'
  } finally {
    jobRunsLoading.value = false
  }
}

async function openJobRunsModal(id: string) {
  jobRunsOpen.value = true
  jobRunsOverview.value = null
  await loadJobRunsModal(id)
}

function closeJobRunsModal() {
  jobRunsOpen.value = false
}

async function refreshJobRunsModal() {
  if (!jobRunsJob.value) return
  await loadJobRunsModal(jobRunsJob.value.id)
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
  if (!form.sourceId || isLakehouseId(form.sourceId)) {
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

async function loadDetailTables() {
  if (!detailForm.sourceId || isLakehouseId(detailForm.sourceId)) {
    detailTables.value = []
    return
  }
  detailTables.value = await api.listUsableSourceTables(detailForm.sourceId)
  if (!detailForm.sourceTableId && detailTables.value.length > 0) {
    detailForm.sourceTableId = detailTables.value[0].id
    if (!detailForm.targetTable) {
      detailForm.targetTable = detailTables.value[0].tableName
    }
  }
}

function formatSourceOption(source: UsableSource) {
  return source.name
}

function formatTableOption(table: UsableSourceTable) {
  return table.tableName
}

function buildIncrementalFieldOptions(table?: UsableSourceTable | null) {
  return (table?.columns ?? [])
    .map((column) => ({
      label: column.comment ? `${column.name} · ${column.comment}` : column.name,
      value: column.name,
      description: column.dataType,
      keywords: [column.name, column.dataType, column.comment ?? '']
    }))
}

function defaultIncrementalField(options: ReturnType<typeof buildIncrementalFieldOptions>) {
  return String(options[0]?.value ?? '')
}

function normalizeIncrementalForSubmit(
  incremental: IncrementalConfig,
  options: ReturnType<typeof buildIncrementalFieldOptions>,
  syncMode: SyncMode,
  visible: boolean
): IncrementalConfig {
  if (syncMode !== 'incremental' || !visible || !incremental.enabled) {
    return { enabled: false, conditions: [] }
  }
  const allowed = new Set(options.map((option) => String(option.value)))
  const conditions = incremental.conditions
    .filter((condition) => allowed.has(condition.field))
    .map((condition, index) => {
      const logic: IncrementalLogic | undefined = index === 0 ? undefined : condition.logic === 'OR' ? 'OR' : 'AND'
      return {
        field: condition.field,
        logic
      }
    })
  if (!conditions.length) {
    return { enabled: false, conditions: [] }
  }
  return { enabled: true, conditions }
}

function ensureCreateIncrementalCondition() {
  if (!form.incremental.conditions.length) {
    form.incremental.conditions = [
      {
        field: defaultIncrementalField(incrementalFieldOptions.value),
        logic: undefined
      }
    ]
  }
}

function ensureDetailIncrementalCondition() {
  if (!detailForm.incremental.conditions.length) {
    detailForm.incremental.conditions = [
      {
        field: defaultIncrementalField(detailIncrementalFieldOptions.value),
        logic: undefined
      }
    ]
  }
}

function toggleCreateIncremental() {
  form.incremental.enabled = !form.incremental.enabled
  if (form.incremental.enabled) {
    ensureCreateIncrementalCondition()
  } else {
    form.incremental.conditions = []
  }
}

function toggleDetailIncremental() {
  detailForm.incremental.enabled = !detailForm.incremental.enabled
  if (detailForm.incremental.enabled) {
    ensureDetailIncrementalCondition()
  } else {
    detailForm.incremental.conditions = []
  }
}

function addCreateIncrementalCondition() {
  form.incremental.enabled = true
  form.incremental.conditions.push({
    field: defaultIncrementalField(incrementalFieldOptions.value),
    logic: 'AND'
  })
}

function addDetailIncrementalCondition() {
  detailForm.incremental.enabled = true
  detailForm.incremental.conditions.push({
    field: defaultIncrementalField(detailIncrementalFieldOptions.value),
    logic: 'AND'
  })
}

function removeCreateIncrementalCondition(index: number) {
  form.incremental.conditions.splice(index, 1)
  if (!form.incremental.conditions.length) {
    form.incremental.enabled = false
    return
  }
  form.incremental.conditions[0].logic = undefined
}

function removeDetailIncrementalCondition(index: number) {
  detailForm.incremental.conditions.splice(index, 1)
  if (!detailForm.incremental.conditions.length) {
    detailForm.incremental.enabled = false
    return
  }
  detailForm.incremental.conditions[0].logic = undefined
}

function clearCreateIncremental() {
  form.incremental.enabled = false
  form.incremental.conditions = []
}

function clearDetailIncremental() {
  detailForm.incremental.enabled = false
  detailForm.incremental.conditions = []
}

function alignIncrementalConditions(
  incremental: IncrementalConfig,
  options: ReturnType<typeof buildIncrementalFieldOptions>
) {
  if (!incremental.enabled) {
    incremental.conditions = []
    return
  }
  const fallback = defaultIncrementalField(options)
  if (!fallback) {
    incremental.enabled = false
    incremental.conditions = []
    return
  }
  const allowed = new Set(options.map((option) => String(option.value)))
  incremental.conditions = incremental.conditions.map((condition, index) => ({
    field: allowed.has(condition.field) ? condition.field : fallback,
    logic: index === 0 ? undefined : condition.logic === 'OR' ? 'OR' : 'AND'
  }))
  if (!incremental.conditions.length) {
    incremental.conditions = [{ field: fallback, logic: undefined }]
  }
}

async function handleSourceChange() {
  form.sourceTableId = ''
  clearCreateIncremental()
  if (!isLakehouseId(form.sourceId)) {
    form.targetSourceId = LAKEHOUSE_SOURCE_ID
    form.targetTable = ''
  } else {
    const firstClickHouse = sources.value.find((source) => source.type === 'clickhouse')
    if (firstClickHouse && isLakehouseId(form.targetSourceId)) {
      form.targetSourceId = firstClickHouse.id
    }
  }
  await loadTables()
}

function handleTargetChange() {
  clearCreateIncremental()
  if (!isLakehouseId(form.targetSourceId)) {
    form.sourceId = LAKEHOUSE_SOURCE_ID
    form.sourceTableId = ''
    tables.value = []
    return
  }
}

async function handleDetailSourceChange() {
  detailForm.sourceTableId = ''
  clearDetailIncremental()
  if (!isLakehouseId(detailForm.sourceId)) {
    detailForm.targetSourceId = LAKEHOUSE_SOURCE_ID
    detailForm.targetTable = ''
  } else {
    const firstClickHouse = sources.value.find((source) => source.type === 'clickhouse')
    if (firstClickHouse && isLakehouseId(detailForm.targetSourceId)) {
      detailForm.targetSourceId = firstClickHouse.id
    }
  }
  await loadDetailTables()
}

function handleDetailTargetChange() {
  clearDetailIncremental()
  if (!isLakehouseId(detailForm.targetSourceId)) {
    detailForm.sourceId = LAKEHOUSE_SOURCE_ID
    detailForm.sourceTableId = ''
    detailTables.value = []
  }
}

async function loadJobs(page = jobPage.value) {
  const result = await api.listJobsPage(page, jobPageSize.value)
  jobs.value = result.items
  jobTotal.value = result.total
  jobPage.value = result.page
  jobPageSize.value = result.pageSize
  const currentIDs = new Set(jobs.value.map((job) => job.id))
  selectedJobIds.value = selectedJobIds.value.filter((id) => currentIDs.has(id))
}

async function goJobPage(page: number) {
  const targetPage = Math.min(Math.max(1, page), jobPageCount.value)
  await loadJobs(targetPage)
}

function enterBatchMode() {
  batchMode.value = true
  selectedJobIds.value = []
}

function exitBatchMode() {
  batchMode.value = false
  selectedJobIds.value = []
}

function toggleSelectJob(id: string) {
  if (!batchMode.value) return
  if (selectedJobIds.value.includes(id)) {
    selectedJobIds.value = selectedJobIds.value.filter((item) => item !== id)
    return
  }
  selectedJobIds.value = [...selectedJobIds.value, id]
}

function toggleSelectFilteredJobs(event: Event) {
  if (!batchMode.value) return
  const checked = (event.target as HTMLInputElement).checked
  const visibleIDs = filteredJobs.value.map((job) => job.id)
  if (!checked) {
    selectedJobIds.value = selectedJobIds.value.filter((id) => !visibleIDs.includes(id))
    return
  }
  selectedJobIds.value = Array.from(new Set([...selectedJobIds.value, ...visibleIDs]))
}

async function runBatchJobAction(
  action: 'release' | 'offline',
  actionLabel: string,
  handler: (id: string) => Promise<unknown>
) {
  const ids = [...selectedJobIds.value]
  if (!ids.length) return
  batchAction.value = action
  let success = 0
  let failed = 0
  try {
    for (const id of ids) {
      try {
        await handler(id)
        success += 1
      } catch {
        failed += 1
      }
    }
    const text = failed > 0 ? `${actionLabel}完成：成功 ${success} 个，失败 ${failed} 个。` : `${actionLabel}已提交：${success} 个任务。`
    message.value = { type: failed > 0 ? 'error' : 'success', text }
    pushToast(failed > 0 ? 'error' : 'success', actionLabel, text)
    exitBatchMode()
    await loadJobs()
  } finally {
    batchAction.value = ''
  }
}

async function batchReleaseJobs() {
  const confirmed = await requestConfirmation({
    title: '批量发布同步任务',
    message: `确认发布选中的 ${selectedJobIds.value.length} 个同步任务吗？平台会异步提交 Kubernetes 资源。`,
    confirmLabel: '确认发布'
  })
  if (!confirmed) return
  await runBatchJobAction('release', '批量发布', (id) => api.releaseJob(id))
}

async function batchOfflineJobs() {
  const confirmed = await requestConfirmation({
    title: '批量下线同步任务',
    message: `确认下线选中的 ${selectedJobIds.value.length} 个同步任务并清理运行资源吗？任务配置会保留。`,
    confirmLabel: '确认下线'
  })
  if (!confirmed) return
  await runBatchJobAction('offline', '批量下线', (id) => api.deleteJobRuntime(id))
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
    if (jobRunsJob.value?.id === job.id) {
      closeJobRunsModal()
      jobRunsJob.value = null
      jobRunsOverview.value = null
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
    const payload = {
      ...form,
      incremental: normalizeIncrementalForSubmit(
        form.incremental,
        incrementalFieldOptions.value,
        form.syncMode,
        showCreateIncrementalConfig.value
      )
    }
    const job = await api.createJob(payload)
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
  detailForm.sourceId = job.sourceId || LAKEHOUSE_SOURCE_ID
  detailForm.sourceTableId = job.sourceTableId || ''
  detailForm.sourceCatalog = job.sourceCatalog || 'lakehouse'
  detailForm.sourceDatabase = job.sourceDatabase || ''
  detailForm.sourceTable = job.sourceTable || ''
  detailForm.targetSourceId = job.targetSourceId || LAKEHOUSE_SOURCE_ID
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
  detailForm.incremental.enabled = job.incremental?.enabled ?? false
  detailForm.incremental.conditions = (job.incremental?.conditions ?? []).map((condition, index) => ({
    field: condition.field,
    logic: index === 0 ? undefined : condition.logic === 'OR' ? 'OR' : 'AND'
  }))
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
    .replace(/-- lakehouse-platform metadata:start[\s\S]*?-- lakehouse-platform metadata:end\s*/gi, '')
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
    drawerMessage.value = { type: 'success', text: '发布已提交，旧资源已清理，新资源正在拉起。' }
    pushToast('success', '发布已提交', '旧资源已清理，新资源正在 Kubernetes 中拉起。')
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
      sourceId: isDraftJob(activeJob.value) ? detailForm.sourceId : undefined,
      sourceTableId: isDraftJob(activeJob.value) ? detailForm.sourceTableId : undefined,
      sourceCatalog: detailForm.sourceCatalog,
      sourceDatabase: detailForm.sourceDatabase,
      sourceTable: detailForm.sourceTable,
      targetSourceId: detailForm.targetSourceId,
      targetCatalog: detailForm.targetCatalog,
      targetDatabase: detailForm.targetDatabase,
      targetTable: detailForm.targetTable,
      syncMode: detailForm.syncMode,
      schedule: {
        enabled: detailForm.schedule.enabled,
        cron: detailForm.schedule.enabled ? detailForm.schedule.cron : ''
      },
      resources: { ...detailForm.resources },
      incremental: normalizeIncrementalForSubmit(
        detailForm.incremental,
        detailIncrementalFieldOptions.value,
        detailForm.syncMode,
        showDetailIncrementalConfig.value
      )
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
    drawerMessage.value = { type: 'success', text: '任务已下线，Kubernetes 运行资源已清理。' }
    pushToast('success', '任务已下线', '当前任务对应的 Kubernetes 运行资源已删除。')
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

watch(jobRunsOpen, (open) => {
  if (typeof window === 'undefined') return
  if (open) {
    window.addEventListener('keydown', handleJobRunsKeydown)
    return
  }
  window.removeEventListener('keydown', handleJobRunsKeydown)
})

watch(showCreateIncrementalConfig, (visible) => {
  if (!visible) {
    clearCreateIncremental()
  }
})

watch(showDetailIncrementalConfig, (visible) => {
  if (!visible) {
    clearDetailIncremental()
  }
})

watch(incrementalFieldOptions, (options) => {
  alignIncrementalConditions(form.incremental, options)
})

watch(detailIncrementalFieldOptions, (options) => {
  alignIncrementalConditions(detailForm.incremental, options)
})

onBeforeUnmount(() => {
  dismissLogAnalysis()
  if (typeof window !== 'undefined') {
    window.removeEventListener('keydown', handleJobRunsKeydown)
  }
})

function handleJobRunsKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && jobRunsOpen.value) {
    closeJobRunsModal()
  }
}
</script>

<style scoped>
.job-table-wrap {
  overflow-x: auto;
}

.job-admin-table {
  min-width: 1280px;
}

.job-col-select {
  width: 3rem;
  min-width: 3rem;
  text-align: center;
}

.job-col-name {
  min-width: 180px;
}

.job-col-target {
  min-width: 210px;
}

.job-col-target-source {
  min-width: 108px;
}

.job-col-schedule {
  min-width: 170px;
}

.job-col-last-run,
.job-col-updated {
  min-width: 132px;
}

.job-col-actions {
  width: 1%;
  min-width: 240px;
  position: sticky;
  right: 0;
  z-index: 3;
  background:
    linear-gradient(90deg, rgba(255, 255, 255, 0.92), rgba(255, 255, 255, 1) 18%);
  box-shadow: -18px 0 24px rgba(15, 23, 42, 0.08);
  text-align: center;
}

.job-name-text,
.job-code-text,
.job-schedule-text {
  display: inline-block;
  word-break: break-word;
}

.job-code-text {
  font-family: "IBM Plex Mono", "SFMono-Regular", monospace;
  font-size: 0.82rem;
  color: #334155;
}

.job-actions-cell {
  width: 1%;
  white-space: nowrap;
  container-type: inline-size;
  position: sticky;
  right: 0;
  z-index: 2;
  background:
    linear-gradient(90deg, rgba(248, 250, 252, 0.94), rgba(255, 255, 255, 1) 20%);
  box-shadow: -18px 0 24px rgba(15, 23, 42, 0.08);
}

.job-select-cell {
  text-align: center;
}

.job-col-select input,
.job-select-cell input {
  width: 1rem;
  height: 1rem;
  accent-color: #0e7490;
  cursor: pointer;
}

.job-row-actions {
  flex-wrap: nowrap;
  align-items: stretch;
  justify-content: flex-end;
}

.job-row-actions :deep(button) {
  flex: 0 0 auto;
  white-space: nowrap;
}

.target-source-tag {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  max-width: 8.5rem;
  min-height: 2.2rem;
  padding: 0.45rem 0.75rem;
  border-radius: 999px;
  border: 1px solid rgba(15, 23, 42, 0.08);
  background: #f8fafc;
  color: #334155;
  font-size: 0.85rem;
  font-weight: 700;
  line-height: 1.1;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.target-source-tag.lakehouse {
  border-color: rgba(14, 116, 144, 0.18);
  background: #ecfeff;
  color: #0e7490;
}

.target-source-tag.clickhouse {
  border-color: rgba(217, 119, 6, 0.2);
  background: #fffbeb;
  color: #b45309;
}

.target-source-tag.external {
  border-color: rgba(71, 85, 105, 0.16);
  background: #f1f5f9;
  color: #475569;
}

.table-actions {
  display: flex;
  justify-content: flex-start;
  align-items: center;
  gap: 0.9rem;
  flex-wrap: wrap;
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

.job-batch-panel {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 0.9rem;
  margin: 0.85rem 0 0.35rem;
  padding: 0.72rem 0.85rem;
  border: 1px solid rgba(14, 116, 144, 0.16);
  border-radius: 18px;
  background:
    linear-gradient(135deg, rgba(236, 254, 255, 0.82), rgba(255, 247, 237, 0.74));
  box-shadow: 0 10px 24px rgba(15, 23, 42, 0.06);
  flex-wrap: wrap;
}

.job-batch-panel-text {
  color: #0f766e;
  font-weight: 800;
}

.job-batch-panel-actions {
  display: inline-flex;
  align-items: center;
  gap: 0.55rem;
  flex-wrap: wrap;
}

.incremental-panel {
  display: grid;
  gap: 0.75rem;
}

.incremental-row {
  display: grid;
  grid-template-columns: minmax(4.5rem, 6rem) minmax(0, 1fr) auto;
  gap: 0.65rem;
  align-items: center;
}

.incremental-first-label {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 2.75rem;
  border-radius: 14px;
  background: rgba(14, 116, 144, 0.08);
  color: #0f766e;
  font-size: 0.78rem;
  font-weight: 800;
  letter-spacing: 0.04em;
}

.incremental-logic-select,
.incremental-field-select {
  min-width: 0;
}

.job-pagination {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 1rem;
  margin-top: 0.95rem;
  flex-wrap: wrap;
}

.job-search-clear:hover {
  background: rgba(14, 116, 144, 0.14);
  transform: translateY(-1px);
}

.search-hint {
  margin-top: -0.15rem;
}

.job-runs-modal-body {
  gap: 1rem;
}

.job-runs-modal-head {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 1rem;
}

.run-refresh-note {
  margin: -0.2rem 0 0;
  color: #64748b;
  font-size: 0.82rem;
}

.run-status-inline {
  display: grid;
  gap: 0.38rem;
}

.run-pill {
  display: inline-flex;
  align-items: center;
  gap: 0.45rem;
  width: fit-content;
  padding: 0.42rem 0.72rem;
  border-radius: 999px;
  border: 1px solid transparent;
  font-size: 0.8rem;
  font-weight: 700;
}

.run-pill-dot {
  width: 0.45rem;
  height: 0.45rem;
  border-radius: 999px;
  background: currentColor;
  box-shadow: 0 0 0 0.18rem rgba(255, 255, 255, 0.42);
}

.run-status-running {
  background: rgba(14, 165, 233, 0.12);
  border-color: rgba(14, 165, 233, 0.2);
  color: #0369a1;
}

.run-status-deploying {
  background: rgba(245, 158, 11, 0.14);
  border-color: rgba(245, 158, 11, 0.24);
  color: #b45309;
}

.run-status-success {
  background: rgba(16, 185, 129, 0.14);
  border-color: rgba(16, 185, 129, 0.22);
  color: #047857;
}

.run-status-failed {
  background: rgba(239, 68, 68, 0.12);
  border-color: rgba(239, 68, 68, 0.2);
  color: #b91c1c;
}

.run-status-canceled {
  background: rgba(148, 163, 184, 0.18);
  border-color: rgba(148, 163, 184, 0.24);
  color: #475569;
}

.run-status-offline {
  background: rgba(100, 116, 139, 0.14);
  border-color: rgba(100, 116, 139, 0.24);
  color: #475569;
}

.job-runs-modal-table-wrap {
  max-height: min(60vh, 680px);
}

.job-runs-table {
  min-width: 1080px;
}

.job-runs-mono {
  font-family: "IBM Plex Mono", "SFMono-Regular", monospace;
  font-size: 0.8rem;
  color: #334155;
}

.job-runs-error {
  min-width: 280px;
  white-space: normal;
  line-height: 1.5;
  color: #475569;
}

.job-admin-table tbody tr:hover .job-actions-cell {
  background:
    linear-gradient(90deg, rgba(239, 249, 255, 0.96), rgba(255, 255, 255, 1) 24%);
}

@container (max-width: 26rem) {
  .job-row-actions {
    min-width: 0;
    flex-direction: column;
    align-items: stretch;
  }

  .job-row-actions :deep(button) {
    width: 100%;
    justify-content: center;
  }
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

  .job-runs-modal-head {
    flex-direction: column;
    align-items: stretch;
  }

  .job-row-actions {
    min-width: 0;
  }

  .incremental-row {
    grid-template-columns: 1fr;
  }
}
</style>
