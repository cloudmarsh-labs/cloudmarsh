<template>
  <section v-if="workspaceMode" class="job-detail-page">
    <div v-if="workspaceError" class="job-detail-error">
      <div>
        <strong>任务详情加载失败</strong>
        <p>{{ workspaceError }}</p>
      </div>
      <a-space>
        <a-button size="small" :loading="workspaceLoading" @click="reloadWorkspace">重新加载</a-button>
        <a-button size="small" @click="goWorkspaceBack">返回任务列表</a-button>
      </a-space>
    </div>

    <div v-else-if="workspaceLoading && !activeJob" class="job-detail-loading">
      <a-spin size="large" />
      <span>正在加载任务详情...</span>
    </div>

    <template v-else-if="activeJob">
      <header class="job-detail-header">
        <div class="job-detail-heading">
          <div class="job-detail-title-row">
            <h2>{{ activeJob.name }}</h2>
            <span class="job-meta-tag">{{ jobModeLabel(activeJob) }}</span>
            <span class="job-status" :class="`is-${workspaceStatusTone}`">
              <i></i>
              {{ workspaceStatusLabel }}
            </span>
            <span v-if="activeJob.cloneKind === 'manual_backfill'" class="job-meta-tag">补数</span>
          </div>
          <p class="job-detail-sub">
            <span class="job-mono">{{ workspaceSourcePath }}</span>
            <span class="job-detail-arrow">→</span>
            <span class="job-mono">{{ workspaceTargetPath }}</span>
            <span class="job-detail-sep"></span>
            <span>{{ syncModeLabel(activeJob.syncMode) }}</span>
          </p>
        </div>
        <div class="job-detail-actions">
          <a-button type="text" :loading="workspaceLoading" @click="reloadWorkspace">
            <template #icon><ReloadOutlined /></template>
            刷新
          </a-button>
          <a-button type="text" @click="goWorkspaceBack">
            <template #icon><ArrowLeftOutlined /></template>
            返回列表
          </a-button>
          <span class="job-detail-actions-sep"></span>
          <a-button :disabled="workspaceLoading" @click="openWorkspaceConfigDrawer">
            <template #icon><EditOutlined /></template>
            编辑任务
          </a-button>
          <a-button
            type="primary"
            :loading="releaseSubmitting"
            :disabled="workspaceLoading"
            @click="releaseWorkspaceJob"
          >
            <template #icon><CloudUploadOutlined /></template>
            发布任务
          </a-button>
        </div>
      </header>

      <dl class="job-detail-facts">
        <div>
          <dt>Flink Job ID</dt>
          <dd class="job-mono" :title="workspaceFlinkJobId">{{ formatShortId(workspaceFlinkJobId, 18) }}</dd>
        </div>
        <div>
          <dt>命名空间</dt>
          <dd>{{ artifact?.resources.namespace || 'lakehouse-platform' }}</dd>
        </div>
        <div>
          <dt>运行时长</dt>
          <dd>{{ workspaceUptime }}</dd>
        </div>
        <div>
          <dt>最近 Checkpoint</dt>
          <dd>{{ workspaceCheckpoint }}</dd>
        </div>
        <div>
          <dt>更新时间</dt>
          <dd>{{ formatDate(activeJob.updatedAt) }}</dd>
        </div>
      </dl>

      <nav class="job-detail-tabs" role="tablist" aria-label="任务详情分区">
        <button
          v-for="tab in workspaceTabs"
          :key="tab.key"
          class="job-detail-tab"
          :class="{ 'is-active': workspaceTab === tab.key }"
          type="button"
          role="tab"
          :aria-selected="workspaceTab === tab.key"
          @click="selectWorkspaceTab(tab.key)"
        >
          {{ tab.title }}
        </button>
      </nav>

      <div class="job-detail-body">
        <JobInfoPanel
          v-if="workspaceTab === 'info'"
          :job="activeJob"
          :artifact="artifact"
          :artifact-error="''"
          :runs="jobRunsOverview"
          :sources="sources"
        />

        <section v-else-if="workspaceTab === 'monitor'" class="job-monitor-panel">
          <div class="job-monitor-switch" role="tablist" aria-label="监控视图">
            <button
              class="job-monitor-option"
              :class="{ 'is-active': workspaceMonitorView === 'flink' }"
              type="button"
              role="tab"
              :aria-selected="workspaceMonitorView === 'flink'"
              @click="setWorkspaceMonitorView('flink')"
            >
              Flink 运行状态
            </button>
            <button
              class="job-monitor-option"
              :class="{ 'is-active': workspaceMonitorView === 'grafana' }"
              type="button"
              role="tab"
              :aria-selected="workspaceMonitorView === 'grafana'"
              :disabled="!workspaceGrafanaAvailable"
              :title="workspaceGrafanaDisabledReason"
              @click="setWorkspaceMonitorView('grafana')"
            >
              Grafana 业务监控
            </button>
          </div>

          <JobFlinkPanel
            v-if="workspaceMonitorView === 'flink'"
            :job="activeJob"
            :observability="workspaceObservability"
            :mock-mode="isMockApiEnabled"
          />
          <JobGrafanaPanel
            v-else
            :job="activeJob"
            :observability="workspaceObservability"
            :grafana="workspaceGrafana"
            :mock-mode="isMockApiEnabled"
          />
        </section>

        <JobLineagePanel v-else-if="workspaceTab === 'lineage'" :job="activeJob" />
        <JobLogsPanel v-else-if="workspaceTab === 'logs'" :job="activeJob" />


      </div>
    </template>

    <div v-else class="job-detail-loading">
      <span>任务不存在或无权访问。</span>
    </div>



    <ConfirmDialog
      :open="confirmDialog.open"
      :title="confirmDialog.title"
      :message="confirmDialog.message"
      :confirm-label="confirmDialog.confirmLabel"
      @confirm="resolveConfirmation(true)"
      @cancel="resolveConfirmation(false)"
    />
    <ToastStack :items="toasts" @dismiss="dismissToast" />
  </section>

  <section v-else class="admin-page">
    <div class="admin-toolbar">
      <div>
        <h3>同步任务管理</h3>
      </div>
      <a-button type="primary" @click="openCreateDrawer">创建任务</a-button>
    </div>

    <AntJobsTable
      v-model:search-term="jobSearchTerm"
      v-model:sync-mode-filter="jobSyncModeFilter"
      v-model:run-status-filter="jobRunStatusFilter"
      v-model:selected-job-ids="selectedJobIds"
      :jobs="filteredJobs"
      :batch-mode="batchMode"
      :batch-action="batchAction"
      :batch-action-loading="batchActionLoading"
      :loading="jobsLoading"
      :page="jobPage"
      :page-size="jobPageSize"
      :total="jobTotal"
      :page-count="jobPageCount"
      :log-loading="logLoading"
      :runtime-log-job-id="runtimeLogJob?.id ?? ''"
      :deleting-job-id="deletingJobId ?? ''"
      :metrics-toggling-job-id="metricsTogglingJobId ?? ''"
      @create="openCreateDrawer"
      @refresh="loadJobs()"
      @enter-batch="enterBatchMode"
      @exit-batch="exitBatchMode"
      @batch-release="batchReleaseJobs"
      @batch-offline="batchOfflineJobs"
      @configure="openConfigDrawer"
      @details="openJobRunsModal"
      @logs="openRuntimeLogs"
      @monitor="openJobDashboard"
      @component-metrics="toggleJobComponentMetrics"
      @clone="openCloneModal"
      @delete="deleteJob"
      @page="goJobPage"
    />

    <ToastStack :items="toasts" @dismiss="dismissToast" />

    <AntJobCloneModal
      :open="cloneOpen"
      :job="cloneSourceJob"
      :saving="cloneSaving"
      @submit="submitCloneJob"
      @cancel="closeCloneModal"
    />

    <a-drawer
      class="job-config-drawer"
      destroy-on-close
      keyboard
      :mask-closable="false"
      :open="createOpen"
      title="创建任务"
      :width="760"
      @close="closeCreateDrawer"
    >
      <div v-if="!createTaskKind" class="create-kind-picker">
        <div class="create-kind-head">
          <h3>选择任务类型</h3>
        </div>
        <div class="create-kind-stack">
          <div class="create-kind-grid">
            <button class="create-kind-card create-kind-card-sql" type="button" @click="selectCreateTaskKind('sql')">
              <strong>SQL 加工任务</strong>
              <span>适用于批入湖、跑批、建模</span>
            </button>
            <button class="create-kind-card create-kind-card-cdc" type="button" @click="selectCreateTaskKind('cdc-yaml')">
              <strong>CDC YAML 任务</strong>
              <span>数据库间实时同步与入湖</span>
            </button>
            <button class="create-kind-card create-kind-card-acceleration" type="button" @click="selectCreateTaskKind('acceleration')">
              <strong>数据加速任务</strong>
              <span>湖仓表同步到 ClickHouse 集群</span>
            </button>
          </div>
        </div>
      </div>

      <AntJobConfigForm
        v-else-if="createTaskKind === 'sql'"
        mode="create"
        :form="form"
        :source-options="syncSourceOptions"
        :source-database-options="sourceDatabaseOptions"
        :table-options="tableOptions"
        :target-options="syncTargetOptions"
        :sync-mode-options="createSyncModeOptions"
        :sql-mode-options="sqlModeOptions"
        :incremental-logic-options="incrementalLogicOptions"
        :incremental-field-options="incrementalFieldOptions"
        :cdc-startup-mode-options="createCDCStartupModeOptions"
        :cdc-source-type="cdcSourceTypeFor(form.sourceId)"
        :source-lakehouse-options="createSourceLakehouseOptions"
        :lakehouse-catalog-loading="lakehouseCatalogLoading"
        :lakehouse-catalog-error="lakehouseCatalogError"
        :source-is-lakehouse="isLakehouseId(form.sourceId)"
        :target-is-lakehouse="isLakehouseId(form.targetSourceId)"
        :show-incremental-config="showCreateIncrementalConfig"
        :custom-sql-placeholder="
          isClickHouseTarget(form.targetSourceId) ? clickHouseSQLPlaceholder : '输入自定义 Flink SQL'
        "
        :saving="createSaving"
        show-task-kind-back
        task-kind-label="SQL 加工任务"
        allow-sql-mode
        @back="resetCreateTaskKind"
        @submit="submitJob"
        @submit-failed="handleCreateSubmitFailed"
        @cancel="closeCreateDrawer"
        @source-change="handleSourceChange"
        @source-database-change="handleSourceDatabaseChange"
        @target-change="handleTargetChange"
        @toggle-incremental="toggleCreateIncremental"
        @add-incremental="addCreateIncrementalCondition"
        @remove-incremental="removeCreateIncrementalCondition"
        @clear-incremental="clearCreateIncremental"
      />

      <AntAccelerationJobForm
        v-else-if="createTaskKind === 'acceleration'"
        :form="accelerationForm"
        :target-options="accelerationTargetOptions"
        :source-lakehouse-options="createAccelerationLakehouseOptions"
        :field-options="createAccelerationFieldOptions"
        :inherited-partition-fields="createAccelerationTableStructure?.partitionFields ?? []"
        :lakehouse-catalog-loading="lakehouseCatalogLoading"
        :lakehouse-catalog-error="lakehouseCatalogError"
        :table-structure-loading="createAccelerationStructureLoading"
        :saving="createSaving"
        show-back
        @back="resetCreateTaskKind"
        @cancel="closeCreateDrawer"
        @submit="submitAccelerationJob"
        @submit-failed="handleCreateSubmitFailed"
      />

      <AntCdcYamlCreateForm
        v-else
        :form="cdcYamlForm"
        :source-options="cdcYamlSourceOptions"
        :target-options="cdcYamlTargetOptions"
        :source-database-options="cdcYamlDatabaseOptions"
        :target-database-options="cdcYamlTargetDatabaseOptions"
        :table-options="cdcYamlTableOptions"
        :source-type="cdcYamlSourceType"
        :target-type="cdcYamlTargetType"
        :table-loading="cdcYamlTablesLoading"
        :selected-tables="selectedCdcYamlTables"
        :table-details="cdcYamlTableRuleDetails"
        :table-rule-loading-ids="cdcYamlTableRuleLoadingIds"
        :saving="createSaving"
        :show-back="true"
        @back="resetCreateTaskKind"
        @cancel="closeCreateDrawer"
        @submit="submitCdcYamlJob"
        @source-change="handleCdcYamlSourceChange"
        @source-database-change="handleCdcYamlDatabaseChange"
        @target-change="handleCdcYamlTargetChange"
        @scope-change="handleCdcYamlScopeChange"
        @load-table-rule="loadCreateCdcYamlTableRuleDetail"
      />
    </a-drawer>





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
          <a-button :loading="logLoading" @click="refreshRuntimeLogs">
            {{ logLoading ? '刷新中...' : '手动刷新' }}
          </a-button>
        </div>
        <div class="log-preview-shell">
          <pre ref="logPreviewRef" class="artifact-preview log-preview" @scroll="handleRuntimeLogScroll">{{ runtimeLogs?.content || '暂无日志输出。' }}</pre>
          <a-button
            class="log-copy-button"
            :class="{ copied: runtimeLogsCopied }"
            :disabled="!runtimeLogs?.content"
            :title="runtimeLogsCopied ? '已复制' : '复制全部日志'"
            @click="copyRuntimeLogs"
          >
            <template #icon>
              <CheckOutlined v-if="runtimeLogsCopied" />
              <CopyOutlined v-else />
            </template>
          </a-button>
          <a-button
            class="log-ai-button"
            type="primary"
            :loading="logAnalysisLoading"
            :disabled="!runtimeLogJob"
            @click="analyzeRuntimeLogs"
          >
            {{ logAnalysisLoading ? 'AI 分析中...' : 'AI 分析' }}
          </a-button>
          <section v-if="logAnalysisVisible" class="log-ai-panel">
            <div class="log-ai-panel-head">
              <strong>AI 分析</strong>
              <a-button class="log-ai-close" type="link" size="small" html-type="button" @click="dismissLogAnalysis">
                收起
              </a-button>
            </div>
            <pre class="log-ai-content">{{ logAnalysisStreamingText || (logAnalysisLoading ? 'AI 正在读取日志并生成分析...' : '') }}</pre>
          </section>
        </div>
      </div>
    </OverlayModal>

    <AntJobRunsModal
      :open="jobRunsOpen"
      :job="jobRunsJob"
      :overview="jobRunsOverview"
      :loading="jobRunsLoading"
      :error="jobRunsError"
      @close="closeJobRunsModal"
      @refresh="refreshJobRunsModal"
    />

    <AntJobDashboardModal
      :open="jobDashboardOpen"
      :job="jobDashboardJob"
      @close="closeJobDashboard"
    />

    <ConfirmDialog
      :open="confirmDialog.open"
      :title="confirmDialog.title"
      :message="confirmDialog.message"
      :confirm-label="confirmDialog.confirmLabel"
      @confirm="resolveConfirmation(true)"
      @cancel="resolveConfirmation(false)"
    />
  </section>


    <a-drawer
      class="job-config-drawer job-config-drawer-wide"
      destroy-on-close
      keyboard
      :mask-closable="false"
      :open="detailOpen"
      title="配置任务与发布"
      :width="980"
      @close="closeDetailDrawer"
    >
      <div v-if="activeJob" class="stack">
        <AntJobConfigForm
          v-if="!isCdcYamlJob(activeJob) && !isAccelerationJob(activeJob)"
          mode="detail"
          :form="detailForm"
          :source-options="syncSourceOptions"
          :source-database-options="detailSourceDatabaseOptions"
          :table-options="detailTableOptions"
          :target-options="syncTargetOptions"
          :sync-mode-options="detailSyncModeOptions"
          :incremental-logic-options="incrementalLogicOptions"
          :incremental-field-options="detailIncrementalFieldOptions"
          :cdc-startup-mode-options="detailCDCStartupModeOptions"
          :cdc-source-type="cdcSourceTypeFor(detailForm.sourceId)"
          :source-lakehouse-options="detailSourceLakehouseOptions"
          :lakehouse-catalog-loading="lakehouseCatalogLoading"
          :lakehouse-catalog-error="lakehouseCatalogError"
          :source-is-lakehouse="isLakehouseId(detailForm.sourceId)"
          :target-is-lakehouse="isLakehouseId(detailForm.targetSourceId)"
          :show-incremental-config="showDetailIncrementalConfig"
          :is-draft="isDraftJob(activeJob)"
          :readonly-source-label="sourceEndpointLabel(activeJob)"
          :saving="jobSaving"
          @submit="saveJobConfig"
          @submit-failed="handleDetailSubmitFailed"
          @cancel="closeDetailDrawer"
          @source-change="handleDetailSourceChange"
          @source-database-change="handleDetailSourceDatabaseChange"
          @target-change="handleDetailTargetChange"
          @toggle-incremental="toggleDetailIncremental"
          @add-incremental="addDetailIncrementalCondition"
          @remove-incremental="removeDetailIncrementalCondition"
          @clear-incremental="clearDetailIncremental"
        >
        </AntJobConfigForm>
        <AntAccelerationJobForm
          v-else-if="isAccelerationJob(activeJob)"
          :form="detailAccelerationForm"
          :target-options="accelerationTargetOptions"
          :source-lakehouse-options="detailAccelerationLakehouseOptions"
          :field-options="detailAccelerationFieldOptions"
          :inherited-partition-fields="detailAccelerationTableStructure?.partitionFields ?? []"
          :lakehouse-catalog-loading="lakehouseCatalogLoading"
          :lakehouse-catalog-error="lakehouseCatalogError"
          :table-structure-loading="detailAccelerationStructureLoading"
          :saving="jobSaving"
          submit-label="保存任务"
          @cancel="closeDetailDrawer"
          @submit="saveJobConfig"
          @submit-failed="handleDetailSubmitFailed"
        />
        <AntCdcYamlCreateForm
          v-else
          :form="detailCdcYamlForm"
          :source-options="cdcYamlSourceOptions"
          :target-options="detailCdcYamlTargetOptions"
          :source-database-options="detailCdcYamlDatabaseOptions"
          :target-database-options="detailCdcYamlTargetDatabaseOptions"
          :table-options="detailCdcYamlTableOptions"
          :source-type="detailCdcYamlSourceType"
          :target-type="detailCdcYamlTargetType"
          :table-loading="detailCdcYamlTablesLoading"
          :selected-tables="selectedDetailCdcYamlTables"
          :table-details="detailCdcYamlTableRuleDetails"
          :table-rule-loading-ids="detailCdcYamlTableRuleLoadingIds"
          :saving="jobSaving"
          :show-back="false"
          submit-label="保存任务"
          @cancel="closeDetailDrawer"
          @submit="saveJobConfig"
          @source-change="handleDetailCdcYamlSourceChange"
          @source-database-change="handleDetailCdcYamlDatabaseChange"
          @target-change="handleDetailCdcYamlTargetChange"
          @scope-change="handleDetailCdcYamlScopeChange"
          @load-table-rule="loadDetailCdcYamlTableRuleDetail"
        >
        </AntCdcYamlCreateForm>

        <div class="job-release-panel stack">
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
              <strong>{{ jobModeLabel(activeJob) }}</strong>
            </div>
            <div>
              <span class="detail-label">调度</span>
              <strong>{{ isCdcYamlJob(activeJob) ? '常驻运行' : isAccelerationJob(activeJob) ? '单次执行' : activeJob.schedule.enabled ? activeJob.schedule.cron : '单次执行' }}</strong>
            </div>
          </div>

          <a-space wrap>
            <a-button v-if="!isCdcYamlJob(activeJob) && !isAccelerationJob(activeJob)" :loading="aiGenerating" @click="openAIPrompt">
              {{ aiGenerating ? 'AI 生成中...' : 'AI 生成 SQL' }}
            </a-button>
            <a-button @click="previewArtifacts">重新生成预览</a-button>
            <a-button v-if="canEditJobArtifacts(activeJob) && !artifactEditMode" @click="artifactEditMode = true">编辑</a-button>
            <a-button v-else-if="canEditJobArtifacts(activeJob)" @click="artifactEditMode = false">退出编辑</a-button>
            <a-button type="primary" :loading="releaseSubmitting" @click="releaseJob()">
              <template #icon><CloudUploadOutlined /></template>
              {{ releaseSubmitting ? '发布中...' : '发布任务' }}
            </a-button>
            <a-button danger :loading="runtimeDeleting" @click="deleteRuntime">
              {{ runtimeDeleting ? '下线中...' : '下线并清理资源' }}
            </a-button>
          </a-space>

          <ArtifactViewer
            v-if="artifact"
            :artifact="artifact"
            :editable="artifactEditMode && canEditJobArtifacts(activeJob)"
            :saving="artifactSaving"
            :primary-label="artifactPrimaryLabel"
            :show-cron="showArtifactCron"
            :sql-schema="sqlWorkbenchSchema"
            :sql-draft-key="activeJob.id"
            :sql-job-id="activeJob.id"
            :sql-job-name="activeJob.name"
            @save="saveArtifacts"
            @reset="resetArtifacts"
            @change="handleArtifactChange"
          />

          <div class="stack">
            <p class="muted">历史版本由平台数据库维护，默认最多保留最近 10 条。</p>
            <article v-for="release in releases" :key="release.id" class="list-card stack">
              <div class="list-row">
                <strong>v{{ release.version }}</strong>
                <span>{{ formatDate(release.createdAt) }}</span>
              </div>
              <a-space wrap>
                <a-button
                  size="small"
                  :disabled="rollingBackReleaseId === release.id"
                  :loading="rollingBackReleaseId === release.id"
                  @click="rollbackRelease(release.id)"
                >
                  {{ rollingBackReleaseId === release.id ? '回滚中...' : '回滚到此版本并发布' }}
                </a-button>
                <a-button
                  danger
                  size="small"
                  :disabled="deletingReleaseId === release.id"
                  :loading="deletingReleaseId === release.id"
                  @click="deleteRelease(release)"
                >
                  {{ deletingReleaseId === release.id ? '删除中...' : '删除历史版本' }}
                </a-button>
              </a-space>
            </article>
            <p v-if="!releases.length" class="muted">当前还没有发布版本。</p>
          </div>
        </div>
      </div>
    </a-drawer>

    <a-modal
      centered
      class="ai-sql-modal"
      destroy-on-close
      :footer="null"
      :mask-closable="false"
      :open="aiPreviewOpen"
      title="AI SQL 草稿确认"
      :width="860"
      @cancel="closeAIPreview"
    >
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
        <a-space>
          <a-button type="primary" :loading="aiApplying" @click="applyAISQL">
            {{ aiApplying ? '应用中...' : '确认应用到编辑器' }}
          </a-button>
          <a-button html-type="button" @click="closeAIPreview">暂不应用</a-button>
        </a-space>
      </div>
    </a-modal>

    <a-modal
      centered
      class="ai-sql-modal"
      destroy-on-close
      :footer="null"
      :mask-closable="false"
      :open="aiPromptOpen"
      title="AI 生成 SQL"
      :width="720"
      @cancel="closeAIPrompt"
    >
      <div class="stack">
        <p class="muted">输入你希望 AI 重点关注的生成要求，比如同步策略、字段处理方式、目标表结构约束等。</p>
        <a-textarea
          v-model:value="aiUserPrompt"
          class="ai-sql-prompt-input"
          :auto-size="{ minRows: 7, maxRows: 12 }"
          placeholder="例如：按我当前业务表 business_group 的生产风格生成，时间字段兼容 0000-00-00 00:00:00，保留 overwrite 模式。"
        />
        <a-space>
          <a-button type="primary" :loading="aiGenerating" @click="generateAISQL">
            {{ aiGenerating ? 'AI 生成中...' : '开始生成' }}
          </a-button>
          <a-button html-type="button" @click="closeAIPrompt">取消</a-button>
        </a-space>
      </div>
    </a-modal>
</template>

<script setup lang="ts">
// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import { computed, defineAsyncComponent, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch, type Ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ArrowLeftOutlined, CheckOutlined, CloudUploadOutlined, CopyOutlined, EditOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { api, isMockApiEnabled } from '../api/client'
import AntAccelerationJobForm from '../components/AntAccelerationJobForm.vue'
import AntCdcYamlCreateForm from '../components/AntCdcYamlCreateForm.vue'
import AntJobCloneModal from '../components/AntJobCloneModal.vue'
import AntJobConfigForm from '../components/AntJobConfigForm.vue'
import AntJobDashboardModal from '../components/AntJobDashboardModal.vue'
import AntJobRunsModal from '../components/AntJobRunsModal.vue'
import AntJobsTable from '../components/AntJobsTable.vue'
import JobFlinkPanel from '../components/job-detail/JobFlinkPanel.vue'
import JobGrafanaPanel from '../components/job-detail/JobGrafanaPanel.vue'
import JobInfoPanel from '../components/job-detail/JobInfoPanel.vue'
import ArtifactViewer from '../components/ArtifactViewer.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import OverlayModal from '../components/OverlayModal.vue'
import ToastStack from '../components/ToastStack.vue'
import { patchCdcYamlPreview, type CdcYamlUpgradeMode } from '../utils/cdcYamlPreview'
import { readCdcYamlFormFromArtifacts } from '../utils/cdcYamlFormParser'
import type {
  AISQLSuggestion,
  ArtifactPreview,
  CDCConfig,
  CdcYamlCaptureScope,
  CdcYamlTableTransform,
  IncrementalConfig,
  IncrementalLogic,
  JobRunOverview,
  JobRunStatus,
  JobRelease,
  ResourceSpec,
  RuntimeLogSnapshot,
  ScheduleSpec,
  SQLMode,
  SyncJob,
  SyncMode
} from '../types/domain'
import type { FlinkRuntimeSummary, JobObservability } from '../types/job-observability'
import type {
  CloneJobPayload,
  LakehouseCatalogTable,
  LakehouseTableStructureDetail,
  UsableSource,
  UsableSourceTable,
  UsableSourceTableDetail
} from '../api/client'
import { buildLakehouseFieldOptions } from '../utils/lakehouseCatalog'
import { syncModeLabel } from '../utils/syncMode'
import { patchFlinkDeploymentComponentMetrics } from '../utils/flinkComponentMetrics'
import {
  buildGrafanaDashboardRef,
  defaultGrafanaJobName,
  flinkStateLabel,
  flinkStateTone,
  formatDurationSeconds,
  formatMilliseconds,
  formatShortId,
  isStreamMonitoringJob
} from '../utils/jobObservability'
import '../styles/job-detail.css'

const JobLineagePanel = defineAsyncComponent(() => import('../components/job-detail/JobLineagePanel.vue'))
import JobLogsPanel from '../components/job-detail/JobLogsPanel.vue'

const props = defineProps<{
  workspaceJobId?: string
}>()

const route = useRoute()
const router = useRouter()
const workspaceMode = computed(() => Boolean(props.workspaceJobId))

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
  cdc: CDCConfig
  sqlOverride: string
}

type CreateTaskKind = '' | 'sql' | 'cdc-yaml' | 'acceleration'

interface AccelerationJobForm {
  name: string
  sourceCatalog: string
  sourceDatabase: string
  sourceTable: string
  targetSourceId: string
  resources: ResourceSpec
  transferMode: 'full' | 'incremental'
  cursorFields: string[]
}

interface AccelerationFieldOption {
  label: string
  value: string
  keywords: string[]
  disabled?: boolean
  isPrimaryKey?: boolean
  isPartitionKey?: boolean
}

interface CdcYamlCreateForm {
  name: string
  sourceId: string
  targetSourceId: string
  captureScope: CdcYamlCaptureScope
  sourceDatabase: string
  sourceTableId: string
  sourceTableIds: string[]
  targetCatalog: string
  targetDatabase: string
  targetTable: string
  routeMode: 'same-name' | 'database-prefix' | 'custom'
  schemaEvolution: 'lenient' | 'evolve' | 'try_evolve' | 'exception' | 'ignore'
  icebergFormatVersion: '2'
  startupMode: 'initial' | 'earliest-offset' | 'latest-offset' | 'specific-offset' | 'timestamp'
  startupTimestampMillis: string
  startupOffsetFile: string
  startupOffsetPos: string
  serverId: string
  serverTimeZone: string
  upgradeMode: CdcYamlUpgradeMode
  checkpointInterval: '30s' | '60s' | '5min'
  parallelism: number
  taskManagerReplicas: number
  tableTransforms: CdcYamlTableTransform[]
}

interface DiffLine {
  type: 'context' | 'add' | 'remove'
  text: string
}

const jobs = ref<SyncJob[]>([])
const sources = ref<UsableSource[]>([])
const tables = ref<UsableSourceTable[]>([])
const detailTables = ref<UsableSourceTable[]>([])
const selectedCreateTableDetail = ref<UsableSourceTableDetail | null>(null)
const selectedDetailTableDetail = ref<UsableSourceTableDetail | null>(null)
const lakehouseCatalogTables = ref<LakehouseCatalogTable[]>([])
const lakehouseCatalogLoading = ref(false)
const lakehouseCatalogError = ref('')
const createAccelerationTableStructure = ref<LakehouseTableStructureDetail | null>(null)
const detailAccelerationTableStructure = ref<LakehouseTableStructureDetail | null>(null)
const createAccelerationStructureLoading = ref(false)
const detailAccelerationStructureLoading = ref(false)
const releases = ref<JobRelease[]>([])
const artifact = ref<ArtifactPreview | null>(null)
const activeJob = ref<SyncJob | null>(null)
const cloneSourceJob = ref<SyncJob | null>(null)
const createOpen = ref(false)
const createTaskKind = ref<CreateTaskKind>('')
const detailOpen = ref(false)
const cloneOpen = ref(false)
const logOpen = ref(false)
const jobRunsOpen = ref(false)
const jobDashboardOpen = ref(false)
const artifactSaving = ref(false)
const artifactEditMode = ref(false)
const syncingCdcYamlFormFromArtifact = ref(false)
const createSaving = ref(false)
const jobSaving = ref(false)
const cloneSaving = ref(false)
const jobsLoading = ref(false)
const cdcYamlTables = ref<UsableSourceTable[]>([])
const detailCdcYamlTables = ref<UsableSourceTable[]>([])
const cdcYamlTableRuleDetails = ref<Record<string, UsableSourceTableDetail>>({})
const detailCdcYamlTableRuleDetails = ref<Record<string, UsableSourceTableDetail>>({})
const cdcYamlTableRuleLoadingIds = ref<string[]>([])
const detailCdcYamlTableRuleLoadingIds = ref<string[]>([])
const cdcYamlTablesLoading = ref(false)
const detailCdcYamlTablesLoading = ref(false)
const releaseSubmitting = ref(false)
const aiGenerating = ref(false)
const aiApplying = ref(false)
const aiPromptOpen = ref(false)
const aiPreviewOpen = ref(false)
const runtimeDeleting = ref(false)
const rollingBackReleaseId = ref<string | null>(null)
const deletingReleaseId = ref<string | null>(null)
const deletingJobId = ref<string | null>(null)
const metricsTogglingJobId = ref<string | null>(null)
const aiSuggestion = ref<AISQLSuggestion | null>(null)
const logLoading = ref(false)
const jobRunsLoading = ref(false)
const jobRunsOverview = ref<JobRunOverview | null>(null)
const jobRunsJob = ref<SyncJob | null>(null)
const jobDashboardJob = ref<SyncJob | null>(null)
const jobRunsError = ref('')
const runtimeLogs = ref<RuntimeLogSnapshot | null>(null)
const runtimeLogsCopied = ref(false)
const logAnalysisLoading = ref(false)
const logAnalysisStreamingText = ref('')
const runtimeLogJob = ref<SyncJob | null>(null)
const logPreviewRef = ref<HTMLElement | null>(null)
const aiUserPrompt = ref('')
const jobSearchTerm = ref('')
const jobSyncModeFilter = ref<SyncMode | ''>('')
const jobRunStatusFilter = ref<JobRunStatus | ''>('')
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
let jobSearchTimer: number | null = null
let jobsRefreshTimer: number | null = null
let runtimeLogRefreshTimer: number | null = null
let runtimeLogsCopiedTimer: number | null = null
let runtimeLogRefreshing = false
let runtimeLogFollowTail = true
let jobsRequestId = 0
const usableSourceTableDetailCache = new Map<string, UsableSourceTableDetail>()
const usableSourceTableDetailRequests = new Map<string, Promise<UsableSourceTableDetail | null>>()
const LAKEHOUSE_SOURCE_ID = '__lakehouse__'
const JOB_STATUS_REFRESH_INTERVAL_MS = 30000
const RUNTIME_LOG_REFRESH_INTERVAL_MS = 10000
const RUNTIME_LOG_TAIL_THRESHOLD_PX = 40
const clickHouseSQLPlaceholder = `INSERT INTO default_catalog.default_database.ck_<目标表>_sink
SELECT ...
FROM lakehouse.db.table;`

function defaultCDCConfig(): CDCConfig {
  return {
    enabled: false,
    startupMode: 'timestamp',
    startupTimestampMillis: '',
    startupOffsetFile: '',
    startupOffsetPos: '',
    serverId: '',
    serverTimeZone: 'Asia/Shanghai',
    upgradeMode: 'savepoint'
  }
}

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
  cdc: defaultCDCConfig(),
  sqlOverride: ''
})

const cdcYamlForm = reactive<CdcYamlCreateForm>({
  name: '',
  sourceId: '',
  targetSourceId: LAKEHOUSE_SOURCE_ID,
  captureScope: 'table',
  sourceDatabase: '',
  sourceTableId: '',
  sourceTableIds: [],
  targetCatalog: 'lakehouse',
  targetDatabase: 'default_database',
  targetTable: '',
  routeMode: 'same-name',
  schemaEvolution: 'lenient',
  icebergFormatVersion: '2',
  startupMode: 'initial',
  startupTimestampMillis: '',
  startupOffsetFile: '',
  startupOffsetPos: '',
  serverId: '',
  serverTimeZone: 'Asia/Shanghai',
  upgradeMode: 'savepoint',
  checkpointInterval: '60s',
  parallelism: 1,
  taskManagerReplicas: 1,
  tableTransforms: []
})

const detailCdcYamlForm = reactive<CdcYamlCreateForm>({
  name: '',
  sourceId: '',
  targetSourceId: LAKEHOUSE_SOURCE_ID,
  captureScope: 'table',
  sourceDatabase: '',
  sourceTableId: '',
  sourceTableIds: [],
  targetCatalog: 'lakehouse',
  targetDatabase: 'default_database',
  targetTable: '',
  routeMode: 'same-name',
  schemaEvolution: 'lenient',
  icebergFormatVersion: '2',
  startupMode: 'initial',
  startupTimestampMillis: '',
  startupOffsetFile: '',
  startupOffsetPos: '',
  serverId: '',
  serverTimeZone: 'Asia/Shanghai',
  upgradeMode: 'savepoint',
  checkpointInterval: '60s',
  parallelism: 1,
  taskManagerReplicas: 1,
  tableTransforms: []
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
  },
  cdc: defaultCDCConfig()
})

function defaultAccelerationForm(): AccelerationJobForm {
  return {
    name: '',
    sourceCatalog: 'lakehouse',
    sourceDatabase: '',
    sourceTable: '',
    targetSourceId: '',
    transferMode: 'incremental',
    cursorFields: [],
    resources: {
      jobManagerCpu: '',
      jobManagerMemory: '1024m',
      taskManagerCpu: '',
      taskManagerMemory: '1024m',
      taskManagerReplicas: 1,
      parallelism: 1
    }
  }
}

const accelerationForm = reactive<AccelerationJobForm>(defaultAccelerationForm())
const detailAccelerationForm = reactive<AccelerationJobForm>(defaultAccelerationForm())

const createAccelerationFieldOptions = computed(() =>
  buildAccelerationFieldOptions(createAccelerationTableStructure.value)
)

const detailAccelerationFieldOptions = computed(() =>
  buildAccelerationFieldOptions(detailAccelerationTableStructure.value)
)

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
    keywords: [source.name, source.databaseName, ...(source.databases ?? [])]
  }))
])

const syncTargetOptions = computed(() =>
  [
    lakehouseOption,
    ...sources.value.map((source) => ({
      label: formatSourceOption(source),
      value: source.id,
      keywords: [source.name, source.databaseName, ...(source.databases ?? [])],
      disabled: source.type !== 'clickhouse'
    }))
  ]
)

const cdcYamlSourceOptions = computed(() =>
  sources.value
    .filter((source) => source.type === 'mysql' || source.type === 'mongodb')
    .map((source) => ({
      label: `${formatSourceOption(source)} · ${cdcEndpointTypeLabel(source.type)}`,
      value: source.id,
      keywords: [source.name, source.databaseName, ...(source.databases ?? [])]
    }))
)

const cdcYamlTargetOptions = computed(() => buildCdcYamlTargetOptions())
const detailCdcYamlTargetOptions = computed(() => buildCdcYamlTargetOptions())
const cdcYamlSourceType = computed(() => cdcYamlEndpointType(cdcYamlForm.sourceId))
const cdcYamlTargetType = computed(() => cdcYamlEndpointType(cdcYamlForm.targetSourceId))
const detailCdcYamlSourceType = computed(() => cdcYamlEndpointType(detailCdcYamlForm.sourceId))
const detailCdcYamlTargetType = computed(() => cdcYamlEndpointType(detailCdcYamlForm.targetSourceId))
const cdcYamlTargetDatabaseOptions = computed(() => buildCdcYamlTargetDatabaseOptions(cdcYamlForm.targetSourceId))
const detailCdcYamlTargetDatabaseOptions = computed(() =>
  buildCdcYamlTargetDatabaseOptions(detailCdcYamlForm.targetSourceId)
)

const sourceDatabaseOptions = computed(() => buildSourceDatabaseOptions(tables.value))

const tableOptions = computed(() =>
  filterTablesByDatabase(tables.value, form.sourceDatabase).map((table) => ({
    label: formatTableOption(table),
    value: table.id,
    keywords: [table.tableName, table.databaseName]
  }))
)

const cdcYamlDatabaseOptions = computed(() => buildSourceDatabaseOptions(cdcYamlTables.value))

const cdcYamlTableOptions = computed(() =>
  filterTablesByDatabase(cdcYamlTables.value, cdcYamlForm.sourceDatabase).map((table) => ({
    label: formatTableOption(table),
    value: table.id,
    keywords: [table.tableName, table.databaseName]
  }))
)

const detailCdcYamlDatabaseOptions = computed(() => buildSourceDatabaseOptions(detailCdcYamlTables.value))

const detailCdcYamlTableOptions = computed(() =>
  filterTablesByDatabase(detailCdcYamlTables.value, detailCdcYamlForm.sourceDatabase).map((table) => ({
    label: formatTableOption(table),
    value: table.id,
    keywords: [table.tableName, table.databaseName]
  }))
)

const selectedCdcYamlTables = computed(() => selectCdcYamlTables(cdcYamlTables.value, cdcYamlForm.sourceTableIds))

const selectedDetailCdcYamlTables = computed(() =>
  selectCdcYamlTables(detailCdcYamlTables.value, detailCdcYamlForm.sourceTableIds)
)

const detailSourceDatabaseOptions = computed(() => buildSourceDatabaseOptions(detailTables.value))

const detailTableOptions = computed(() =>
  filterTablesByDatabase(detailTables.value, detailForm.sourceDatabase).map((table) => ({
    label: formatTableOption(table),
    value: table.id,
    keywords: [table.tableName, table.databaseName]
  }))
)

const createSourceLakehouseOptions = computed(() =>
  buildLakehouseFieldOptions(lakehouseCatalogTables.value, form.sourceCatalog, form.sourceDatabase)
)

const detailSourceLakehouseOptions = computed(() =>
  buildLakehouseFieldOptions(lakehouseCatalogTables.value, detailForm.sourceCatalog, detailForm.sourceDatabase)
)

const createAccelerationLakehouseOptions = computed(() =>
  buildLakehouseFieldOptions(
    lakehouseCatalogTables.value,
    accelerationForm.sourceCatalog,
    accelerationForm.sourceDatabase
  )
)

const detailAccelerationLakehouseOptions = computed(() =>
  buildLakehouseFieldOptions(
    lakehouseCatalogTables.value,
    detailAccelerationForm.sourceCatalog,
    detailAccelerationForm.sourceDatabase
  )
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

const createSyncModeOptions = computed(() =>
  syncModeOptionsFor(form.sourceId, form.targetSourceId, form.syncMode)
)

const detailSyncModeOptions = computed(() =>
  syncModeOptionsFor(detailForm.sourceId, detailForm.targetSourceId, detailForm.syncMode)
)

const createCDCStartupModeOptions = computed(() => cdcStartupModeOptionsFor(form.sourceId))

const detailCDCStartupModeOptions = computed(() => cdcStartupModeOptionsFor(detailForm.sourceId))

const incrementalFieldOptions = computed(() => buildIncrementalFieldOptions(selectedCreateTableDetail.value))

const detailIncrementalFieldOptions = computed(() => buildIncrementalFieldOptions(selectedDetailTableDetail.value))

const baseSyncModeOptions: Array<{ label: string; value: SyncMode }> = [
  { label: '全量覆盖', value: 'overwrite' },
  { label: '增量同步', value: 'incremental' }
]

const cdcSyncModeOption: { label: string; value: SyncMode } = { label: 'CDC 实时', value: 'cdc' }

const incrementalLogicOptions = [
  { label: 'AND', value: 'AND' },
  { label: 'OR', value: 'OR' }
] as const

const sqlModeOptions = [
  { label: '模板生成', value: 'template' },
  { label: '自定义 SQL', value: 'custom' }
] as const

const mysqlCDCStartupModeOptions = [
  { label: '从时间点开始', value: 'timestamp' },
  { label: '从最新位点开始', value: 'latest-offset' },
  { label: '从指定 binlog offset 开始', value: 'specific-offset' },
  { label: '全量快照后继续 CDC', value: 'initial' },
  { label: '从最早可用 binlog 开始', value: 'earliest-offset' }
] as const

const mongoCDCStartupModeOptions = [
  { label: '从时间点开始', value: 'timestamp' },
  { label: '从最新位点开始', value: 'latest-offset' },
  { label: '全量快照后继续 CDC', value: 'initial' }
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
  const syncMode = jobSyncModeFilter.value
  const runStatus = jobRunStatusFilter.value
  if (!keyword && !syncMode && !runStatus) {
    return jobs.value
  }

  return jobs.value.filter((job) => {
    if (syncMode && job.syncMode !== syncMode) {
      return false
    }
    if (runStatus && job.lastRun?.status !== runStatus) {
      return false
    }
    if (!keyword) {
      return true
    }
    const haystacks = [
      job.id,
      job.name,
      job.targetCatalog,
      job.targetDatabase,
      job.targetTable,
      `${job.targetDatabase}.${job.targetTable}`,
      jobTargetPath(job),
      jobModeLabel(job),
      sourceEndpointLabel(job),
      targetEndpointLabel(job)
    ]
    return haystacks.some((item) => item?.toLowerCase().includes(keyword))
  })
})

const accelerationTargetOptions = computed(() =>
  sources.value
    .filter((source) => source.type === 'clickhouse')
    .map((source) => ({
      label: source.name,
      value: source.id,
      keywords: [source.name, source.id, source.databaseName]
    }))
)

const logAnalysisVisible = computed(
  () => logAnalysisLoading.value || logAnalysisStreamingText.value.trim().length > 0
)

const artifactPrimaryLabel = computed(() => {
  if (isCdcYamlJob(activeJob.value)) return 'pipeline.yaml'
  return 'Flink SQL'
})

const sqlWorkbenchSchema = computed(() => {
  const tables = []
  const source = selectedDetailTableDetail.value
  if (source) {
    tables.push({
      name: [detailForm.sourceCatalog, source.databaseName, source.tableName].filter(Boolean).join('.'),
      detail: '源表',
      columns: source.columns.map((column) => column.name)
    })
  }
  if (detailForm.targetDatabase && detailForm.targetTable) {
    tables.push({
      name: [detailForm.targetCatalog || 'lakehouse', detailForm.targetDatabase, detailForm.targetTable].filter(Boolean).join('.'),
      detail: '目标表',
      columns: source?.columns.map((column) => column.name) ?? []
    })
  }
  for (const table of detailTables.value) {
    tables.push({
      name: [table.databaseName, table.tableName].filter(Boolean).join('.'),
      detail: '源库表',
      columns: []
    })
  }
  for (const table of lakehouseCatalogTables.value) {
    tables.push({
      name: [table.catalog, table.database, table.table].filter(Boolean).join('.'),
      detail: '湖仓表',
      columns: []
    })
  }
  return tables
})

const showArtifactCron = computed(() => !isCdcYamlJob(activeJob.value) && !isAccelerationJob(activeJob.value))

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

function isLakehouseId(value?: string | null) {
  return !value || value === LAKEHOUSE_SOURCE_ID
}

function isDraftJob(job?: SyncJob | null) {
  return job?.status === 'draft'
}

function isCdcYamlJob(job?: SyncJob | null) {
  return job?.jobType === 'cdc_yaml'
}

function isAccelerationJob(job?: SyncJob | null) {
  return job?.jobType === 'acceleration'
}

function canEditJobArtifacts(job?: SyncJob | null) {
  return Boolean(job && (!isAccelerationJob(job) || job.syncMode !== 'incremental'))
}

function jobModeLabel(job: SyncJob) {
  if (job.cloneKind === 'manual_backfill') {
    return '补数'
  }
  if (isAccelerationJob(job)) {
    return '数据加速'
  }
  if (isCdcYamlJob(job)) {
    return 'CDC YAML'
  }
  return syncModeLabel(job.syncMode)
}

function sourceById(id?: string) {
  return sources.value.find((source) => source.id === id)
}

type CdcYamlEndpointType = 'mysql' | 'mongodb' | 'lakehouse' | 'unknown'

function cdcYamlEndpointType(id?: string | null): CdcYamlEndpointType {
  if (isLakehouseId(id)) return 'lakehouse'
  const type = sourceById(id ?? '')?.type
  if (type === 'mysql' || type === 'mongodb') return type
  return 'unknown'
}

function cdcEndpointTypeLabel(type?: string) {
  if (type === 'mysql') return 'MySQL'
  if (type === 'mongodb') return 'MongoDB'
  if (type === 'lakehouse') return 'Iceberg'
  return '数据库'
}

function buildCdcYamlTargetOptions() {
  return [
    { ...lakehouseOption, label: '平台湖仓 lakehouse · Iceberg' },
    ...sources.value
      .filter((source) => source.type === 'mongodb')
      .map((source) => ({
        label: `${formatSourceOption(source)} · MongoDB`,
        value: source.id,
        keywords: [source.name, source.databaseName, ...(source.databases ?? [])]
      }))
  ]
}

function buildCdcYamlTargetDatabaseOptions(targetSourceId: string) {
  if (isLakehouseId(targetSourceId)) return []
  const source = sourceById(targetSourceId)
  const databases = Array.from(new Set(
    [source?.databaseName, ...(source?.databases ?? [])].filter((database): database is string => Boolean(database))
  ))
  return databases.map((database) => ({
    label: database,
    value: database,
    keywords: [database]
  }))
}

function isClickHouseTarget(id?: string | null) {
  return sourceById(id ?? '')?.type === 'clickhouse'
}

function isMySQLSource(id?: string | null) {
  return sourceById(id ?? '')?.type === 'mysql'
}

function isMongoDBSource(id?: string | null) {
  return sourceById(id ?? '')?.type === 'mongodb'
}

function supportsCDCMode(sourceId: string, targetSourceId: string) {
  return (isMySQLSource(sourceId) || isMongoDBSource(sourceId)) && isLakehouseId(targetSourceId)
}

function requiresCDCMode(sourceId: string, targetSourceId: string) {
  return isMongoDBSource(sourceId) && isLakehouseId(targetSourceId)
}

function syncModeOptionsFor(sourceId: string, targetSourceId: string, currentMode: SyncMode) {
  if (requiresCDCMode(sourceId, targetSourceId)) {
    return [cdcSyncModeOption]
  }
  const options = [...baseSyncModeOptions]
  if (supportsCDCMode(sourceId, targetSourceId) || currentMode === 'cdc') {
    options.push(cdcSyncModeOption)
  }
  return options
}

function cdcSourceTypeFor(sourceId: string) {
  if (isMongoDBSource(sourceId)) return 'mongodb'
  if (isMySQLSource(sourceId)) return 'mysql'
  return 'unknown'
}

function cdcStartupModeOptionsFor(sourceId: string) {
  return isMongoDBSource(sourceId) ? mongoCDCStartupModeOptions : mysqlCDCStartupModeOptions
}

function sourceEndpointLabel(job: SyncJob) {
  if (isAccelerationJob(job)) return '湖仓'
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

function resetCreateForm() {
  form.name = ''
  form.sourceId = sources.value[0]?.id ?? ''
  form.sourceTableId = ''
  form.sourceCatalog = 'lakehouse'
  form.sourceDatabase = ''
  form.sourceTable = ''
  form.targetSourceId = LAKEHOUSE_SOURCE_ID
  form.targetCatalog = 'lakehouse'
  form.targetDatabase = 'default_database'
  form.targetTable = ''
  form.syncMode = 'overwrite'
  form.sqlMode = 'template'
  form.schedule.enabled = false
  form.schedule.cron = ''
  form.resources.jobManagerCpu = ''
  form.resources.jobManagerMemory = '1024m'
  form.resources.taskManagerCpu = ''
  form.resources.taskManagerMemory = '1024m'
  form.resources.taskManagerReplicas = 1
  form.resources.parallelism = 1
  form.incremental.enabled = false
  form.incremental.conditions = []
  Object.assign(form.cdc, defaultCDCConfig())
  form.sqlOverride = ''
}

function resetAccelerationForm(target: AccelerationJobForm) {
  Object.assign(target, defaultAccelerationForm())
  target.targetSourceId = sources.value.find((source) => source.type === 'clickhouse')?.id ?? ''
  if (target === accelerationForm) {
    createAccelerationTableStructure.value = null
  } else {
    detailAccelerationTableStructure.value = null
  }
}

function buildAccelerationFieldOptions(structure: LakehouseTableStructureDetail | null): AccelerationFieldOption[] {
  return (structure?.fields ?? []).map((field) => {
    const roles = [field.isPrimaryKey ? '主键' : '', field.isPartitionKey ? '源分区' : ''].filter(Boolean)
    const suffix = roles.length > 0 ? ` · ${roles.join(' / ')}` : ''
    return {
      label: `${field.name} · ${field.dataType}${field.nullable ? ' · 可空' : ''}${suffix}`,
      value: field.name,
      keywords: [field.name, field.dataType, ...roles],
      disabled: field.nullable || !isAccelerationCursorType(field.dataType),
      isPrimaryKey: field.isPrimaryKey,
      isPartitionKey: field.isPartitionKey
    }
  })
}

function isAccelerationCursorType(dataType: string) {
  const type = dataType.trim().toLowerCase().replace(/\s+/g, '')
  return ['int', 'integer', 'int32', 'long', 'bigint', 'int64', 'date', 'time', 'string', 'uuid', 'datetime'].includes(type) ||
    type.startsWith('decimal(') || type.startsWith('numeric(') || type.startsWith('time(') || type.startsWith('timestamp') ||
    type.startsWith('timestamptz') || type.startsWith('varchar') || type.startsWith('char')
}

function resetCdcYamlForm() {
  const defaultSource = sources.value.find((source) => source.type === 'mysql' || source.type === 'mongodb')
  cdcYamlForm.name = ''
  cdcYamlForm.sourceId = defaultSource?.id ?? ''
  cdcYamlForm.targetSourceId = LAKEHOUSE_SOURCE_ID
  cdcYamlForm.captureScope = 'table'
  cdcYamlForm.sourceDatabase = ''
  cdcYamlForm.sourceTableId = ''
  cdcYamlForm.sourceTableIds = []
  cdcYamlForm.targetCatalog = 'lakehouse'
  cdcYamlForm.targetDatabase = 'default_database'
  cdcYamlForm.targetTable = ''
  cdcYamlForm.routeMode = 'same-name'
  cdcYamlForm.schemaEvolution = 'lenient'
  cdcYamlForm.icebergFormatVersion = '2'
  cdcYamlForm.startupMode = 'initial'
  cdcYamlForm.startupTimestampMillis = ''
  cdcYamlForm.startupOffsetFile = ''
  cdcYamlForm.startupOffsetPos = ''
  cdcYamlForm.serverId = ''
  cdcYamlForm.serverTimeZone = 'Asia/Shanghai'
  cdcYamlForm.upgradeMode = 'savepoint'
  cdcYamlForm.checkpointInterval = '60s'
  cdcYamlForm.parallelism = 1
  cdcYamlForm.taskManagerReplicas = 1
  resetCdcYamlTransform(cdcYamlForm)
  cdcYamlTables.value = []
  cdcYamlTableRuleDetails.value = {}
  cdcYamlTableRuleLoadingIds.value = []
}

function resetCdcYamlTransform(target: CdcYamlCreateForm) {
  target.tableTransforms = []
}

function openCreateDrawer() {
  resetCreateForm()
  resetCdcYamlForm()
  resetAccelerationForm(accelerationForm)
  createTaskKind.value = ''
  createOpen.value = true
}

function resetCreateTaskKind() {
  createTaskKind.value = ''
}

function selectCreateTaskKind(kind: Exclude<CreateTaskKind, ''>) {
  createTaskKind.value = kind
  if (kind === 'sql') {
    form.targetSourceId = LAKEHOUSE_SOURCE_ID
    form.targetCatalog = 'lakehouse'
    alignCDCMode(form)
    void loadTables()
    return
  }
  if (kind === 'acceleration') {
    resetAccelerationForm(accelerationForm)
    void ensureLakehouseCatalogTables()
    return
  }
  void loadCdcYamlTables()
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
  createTaskKind.value = ''
}

async function openDetailDrawer(id: string, openDrawer = true) {
  detailOpen.value = openDrawer
  artifact.value = null
  artifactEditMode.value = false
  try {
    const [job, jobReleases] = await Promise.all([api.getJob(id), api.listJobReleases(id)])
    activeJob.value = job
    if (isAccelerationJob(job)) {
      syncDetailAccelerationForm(job)
      void ensureLakehouseCatalogTables()
      await loadAccelerationTableStructure(
        'detail',
        detailAccelerationForm.sourceCatalog,
        detailAccelerationForm.sourceDatabase,
        detailAccelerationForm.sourceTable
      )
    } else {
      syncDetailForm(job)
      syncDetailCdcYamlForm(job)
      if (!isCdcYamlJob(job)) {
        void ensureLakehouseCatalogTables()
      }
      if (isCdcYamlJob(job)) {
        await loadDetailCdcYamlTables()
      } else {
        await loadDetailTables()
      }
    }
    releases.value = jobReleases
    await previewArtifacts()
  } catch (error) {
    pushToast('error', '加载任务失败', error instanceof Error ? error.message : '加载任务失败')
  }
}

function closeDetailDrawer() {
  detailOpen.value = false
  artifactEditMode.value = false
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

function openJobDashboard(job: SyncJob) {
  jobDashboardJob.value = job
  jobDashboardOpen.value = true
}

function closeJobDashboard() {
  jobDashboardOpen.value = false
}

async function refreshJobRunsModal() {
  if (!jobRunsJob.value) return
  await loadJobRunsModal(jobRunsJob.value.id)
}

function closeLogModal() {
  dismissLogAnalysis()
  stopRuntimeLogRefresh()
  resetRuntimeLogCopyState()
  runtimeLogFollowTail = true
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

async function loadLakehouseCatalogTables(options: { notify?: boolean } = {}) {
  if (lakehouseCatalogLoading.value) {
    return lakehouseCatalogTables.value.length > 0
  }
  lakehouseCatalogLoading.value = true
  lakehouseCatalogError.value = ''
  try {
    const tables = await api.listLakehouseCatalogTables()
    lakehouseCatalogTables.value = tables
    if (options.notify && tables.length === 0) {
      pushToast('info', '湖仓元数据为空', '没有从 Amoro Catalog 读取到库表；可以先手动输入库表。')
    }
    return tables.length > 0
  } catch (error) {
    const text = error instanceof Error ? error.message : '湖仓元数据加载失败'
    lakehouseCatalogError.value = text
    lakehouseCatalogTables.value = []
    if (options.notify) {
      pushToast('error', '湖仓元数据加载失败', text)
    }
    return false
  } finally {
    lakehouseCatalogLoading.value = false
  }
}

async function ensureLakehouseCatalogTables() {
  if (lakehouseCatalogTables.value.length > 0) {
    return true
  }
  return loadLakehouseCatalogTables({ notify: true })
}

let createAccelerationStructureRequest = 0
let detailAccelerationStructureRequest = 0

async function loadAccelerationTableStructure(
  target: 'create' | 'detail',
  catalog: string,
  database: string,
  table: string
) {
  const normalizedCatalog = catalog.trim() || 'lakehouse'
  const normalizedDatabase = database.trim()
  const normalizedTable = table.trim()
  const requestID = target === 'create'
    ? ++createAccelerationStructureRequest
    : ++detailAccelerationStructureRequest
  const structureRef = target === 'create' ? createAccelerationTableStructure : detailAccelerationTableStructure
  const loadingRef = target === 'create' ? createAccelerationStructureLoading : detailAccelerationStructureLoading

  if (!normalizedDatabase || !normalizedTable) {
    structureRef.value = null
    loadingRef.value = false
    return
  }
  structureRef.value = null
  loadingRef.value = true
  try {
    const structure = await api.getLakehouseTableStructure(normalizedCatalog, normalizedDatabase, normalizedTable)
    const latestRequest = target === 'create' ? createAccelerationStructureRequest : detailAccelerationStructureRequest
    if (requestID === latestRequest) {
      structureRef.value = structure
    }
  } catch (error) {
    const latestRequest = target === 'create' ? createAccelerationStructureRequest : detailAccelerationStructureRequest
    if (requestID === latestRequest) {
      structureRef.value = null
      pushToast('error', '湖仓表结构加载失败', error instanceof Error ? error.message : '读取湖仓表结构失败')
    }
  } finally {
    const latestRequest = target === 'create' ? createAccelerationStructureRequest : detailAccelerationStructureRequest
    if (requestID === latestRequest) {
      loadingRef.value = false
    }
  }
}

function usableSourceTableDetailCacheKey(sourceId: string, tableId: string) {
  return `${sourceId}:${tableId}`
}

async function loadUsableSourceTableDetail(sourceId: string, tableId: string) {
  if (!sourceId || !tableId || isLakehouseId(sourceId)) {
    return null
  }
  const cacheKey = usableSourceTableDetailCacheKey(sourceId, tableId)
  const cached = usableSourceTableDetailCache.get(cacheKey)
  if (cached) {
    return cached
  }
  const pending = usableSourceTableDetailRequests.get(cacheKey)
  if (pending) {
    return pending
  }
  const request = api.getUsableSourceTable(sourceId, tableId)
    .then((detail) => {
      usableSourceTableDetailCache.set(cacheKey, detail)
      return detail
    })
    .finally(() => {
      usableSourceTableDetailRequests.delete(cacheKey)
    })
  usableSourceTableDetailRequests.set(cacheKey, request)
  return request
}

async function syncUsableSourceTableDetail(
  sourceId: string,
  tableId: string,
  target: Ref<UsableSourceTableDetail | null>,
  isCurrent: () => boolean,
  options: { notify?: boolean } = {}
) {
  if (!sourceId || !tableId || isLakehouseId(sourceId)) {
    target.value = null
    return null
  }
  try {
    const detail = await loadUsableSourceTableDetail(sourceId, tableId)
    if (!detail || !isCurrent()) {
      return null
    }
    target.value = detail
    return detail
  } catch (error) {
    if (isCurrent()) {
      target.value = null
      if (options.notify) {
        const text = error instanceof Error ? error.message : '源表字段加载失败'
        pushToast('error', '源表字段加载失败', text)
      }
    }
    return null
  }
}

async function loadTables() {
  if (!form.sourceId || isLakehouseId(form.sourceId)) {
    tables.value = []
    selectedCreateTableDetail.value = null
    return
  }
  tables.value = await api.listUsableSourceTables(form.sourceId)
  if (!form.sourceDatabase || !tables.value.some((table) => table.databaseName === form.sourceDatabase)) {
    form.sourceDatabase = tables.value[0]?.databaseName ?? ''
  }
  selectFirstTableInDatabase(form, tables.value)
  void ensureCreateTableDetail()
}

async function loadCdcYamlTables() {
  if (!cdcYamlForm.sourceId) {
    cdcYamlTables.value = []
    cdcYamlForm.sourceDatabase = ''
    cdcYamlForm.sourceTableId = ''
    cdcYamlForm.sourceTableIds = []
    cdcYamlTableRuleDetails.value = {}
    cdcYamlTableRuleLoadingIds.value = []
    return
  }
  cdcYamlTablesLoading.value = true
  try {
    const nextTables = await api.listUsableSourceTables(cdcYamlForm.sourceId)
    cdcYamlTables.value = nextTables
    const firstTable = syncCdcYamlTableSelection(cdcYamlForm, nextTables)
    applyCdcYamlSelectionDefaults(cdcYamlForm, firstTable)
  } finally {
    cdcYamlTablesLoading.value = false
  }
}

async function loadDetailCdcYamlTables() {
  if (!detailCdcYamlForm.sourceId) {
    detailCdcYamlTables.value = []
    detailCdcYamlForm.sourceDatabase = ''
    detailCdcYamlForm.sourceTableId = ''
    detailCdcYamlForm.sourceTableIds = []
    detailCdcYamlTableRuleDetails.value = {}
    detailCdcYamlTableRuleLoadingIds.value = []
    return
  }
  detailCdcYamlTablesLoading.value = true
  try {
    const nextTables = await api.listUsableSourceTables(detailCdcYamlForm.sourceId)
    detailCdcYamlTables.value = nextTables
    const firstTable = syncCdcYamlTableSelection(detailCdcYamlForm, nextTables)
    applyCdcYamlSelectionDefaults(detailCdcYamlForm, firstTable)
  } finally {
    detailCdcYamlTablesLoading.value = false
  }
}

async function loadDetailTables() {
  if (!detailForm.sourceId || isLakehouseId(detailForm.sourceId)) {
    detailTables.value = []
    selectedDetailTableDetail.value = null
    return
  }
  detailTables.value = await api.listUsableSourceTables(detailForm.sourceId)
  if (!detailForm.sourceDatabase || !detailTables.value.some((table) => table.databaseName === detailForm.sourceDatabase)) {
    detailForm.sourceDatabase = detailTables.value[0]?.databaseName ?? ''
  }
  selectFirstTableInDatabase(detailForm, detailTables.value)
  void ensureDetailTableDetail()
}

async function ensureCreateTableDetail(options: { notify?: boolean } = {}) {
  const sourceId = form.sourceId
  const tableId = form.sourceTableId
  return syncUsableSourceTableDetail(
    sourceId,
    tableId,
    selectedCreateTableDetail,
    () => form.sourceId === sourceId && form.sourceTableId === tableId,
    options
  )
}

async function ensureDetailTableDetail(options: { notify?: boolean } = {}) {
  const sourceId = detailForm.sourceId
  const tableId = detailForm.sourceTableId
  return syncUsableSourceTableDetail(
    sourceId,
    tableId,
    selectedDetailTableDetail,
    () => detailForm.sourceId === sourceId && detailForm.sourceTableId === tableId,
    options
  )
}

async function loadCreateCdcYamlTableRuleDetail(tableId: string) {
  await loadCdcYamlTableRuleDetail(
    cdcYamlForm.sourceId,
    tableId,
    cdcYamlTableRuleDetails,
    cdcYamlTableRuleLoadingIds
  )
}

async function loadDetailCdcYamlTableRuleDetail(tableId: string) {
  await loadCdcYamlTableRuleDetail(
    detailCdcYamlForm.sourceId,
    tableId,
    detailCdcYamlTableRuleDetails,
    detailCdcYamlTableRuleLoadingIds
  )
}

async function loadCdcYamlTableRuleDetail(
  sourceId: string,
  tableId: string,
  details: Ref<Record<string, UsableSourceTableDetail>>,
  loadingIds: Ref<string[]>
) {
  if (!sourceId || !tableId || details.value[tableId] || loadingIds.value.includes(tableId)) {
    return
  }
  loadingIds.value = [...loadingIds.value, tableId]
  try {
    const detail = await loadUsableSourceTableDetail(sourceId, tableId)
    if (detail) {
      details.value = { ...details.value, [tableId]: detail }
    }
  } catch (error) {
    pushToast('error', '源表字段加载失败', error instanceof Error ? error.message : '源表字段加载失败')
  } finally {
    loadingIds.value = loadingIds.value.filter((id) => id !== tableId)
  }
}

function buildSourceDatabaseOptions(sourceTables: UsableSourceTable[]) {
  const databases = Array.from(new Set(sourceTables.map((table) => table.databaseName).filter(Boolean)))
  return databases.sort((left, right) => left.localeCompare(right)).map((database) => ({
    label: database,
    value: database,
    keywords: [database]
  }))
}

function filterTablesByDatabase(sourceTables: UsableSourceTable[], database: string) {
  if (!database) {
    return sourceTables
  }
  return sourceTables.filter((table) => table.databaseName === database)
}

function selectCdcYamlTables(sourceTables: UsableSourceTable[], tableIds: string[]) {
  const tableById = new Map(sourceTables.map((table) => [table.id, table]))
  return tableIds
    .map((tableId) => tableById.get(tableId))
    .filter((table): table is UsableSourceTable => Boolean(table))
}

function getCdcYamlAnchorTableId(targetForm: Pick<CdcYamlCreateForm, 'sourceTableId' | 'sourceTableIds'>) {
  return targetForm.sourceTableIds[0] ?? targetForm.sourceTableId ?? ''
}

function normalizeCdcYamlSelectedTableIds(
  sourceTables: UsableSourceTable[],
  selectedTableIds: string[],
  sourceDatabase: string
) {
  const candidates = sourceDatabase ? filterTablesByDatabase(sourceTables, sourceDatabase) : sourceTables
  const allowed = new Set(candidates.map((table) => table.id))
  const seen = new Set<string>()
  const result: string[] = []
  for (const tableId of selectedTableIds) {
    if (!allowed.has(tableId) || seen.has(tableId)) {
      continue
    }
    seen.add(tableId)
    result.push(tableId)
  }
  return result
}

function syncCdcYamlTableSelection(
  targetForm: Pick<CdcYamlCreateForm, 'captureScope' | 'sourceDatabase' | 'sourceTableId' | 'sourceTableIds'>,
  sourceTables: UsableSourceTable[],
  options: { fallbackToFirstTable?: boolean } = {}
) {
  if (!sourceTables.length) {
    targetForm.sourceDatabase = ''
    targetForm.sourceTableId = ''
    targetForm.sourceTableIds = []
    return null
  }

  let sourceDatabase = targetForm.sourceDatabase
  const anchorTableId = getCdcYamlAnchorTableId(targetForm)
  const anchorTable = sourceTables.find((table) => table.id === anchorTableId) ?? null

  if (!sourceDatabase || !sourceTables.some((table) => table.databaseName === sourceDatabase)) {
    sourceDatabase = anchorTable?.databaseName ?? sourceTables[0].databaseName
  }

  if (targetForm.captureScope === 'database') {
    targetForm.sourceDatabase = sourceDatabase
    targetForm.sourceTableIds = []
    targetForm.sourceTableId = ''
    return filterTablesByDatabase(sourceTables, sourceDatabase)[0] ?? null
  }

  let selectedTableIds = normalizeCdcYamlSelectedTableIds(sourceTables, targetForm.sourceTableIds, sourceDatabase)
  if (!selectedTableIds.length && anchorTable && anchorTable.databaseName === sourceDatabase) {
    selectedTableIds = [anchorTable.id]
  }

  if (!selectedTableIds.length && options.fallbackToFirstTable !== false) {
    const firstTable = filterTablesByDatabase(sourceTables, sourceDatabase)[0] ?? sourceTables[0]
    sourceDatabase = firstTable.databaseName
    selectedTableIds = [firstTable.id]
  }

  targetForm.sourceDatabase = sourceDatabase
  targetForm.sourceTableIds = selectedTableIds
  targetForm.sourceTableId = selectedTableIds[0] ?? ''

  return sourceTables.find((table) => table.id === targetForm.sourceTableId) ?? null
}

function applyCdcYamlSelectionDefaults(targetForm: CdcYamlCreateForm, table: UsableSourceTable | null) {
  const sourceObject = targetForm.captureScope === 'database' ? targetForm.sourceDatabase : table?.tableName ?? ''
  if (!targetForm.name && sourceObject) {
    targetForm.name = `${sourceObject}-cdc-yaml`
  }
  const defaultTargetDatabase = defaultCdcYamlTargetDatabase(targetForm)
  if (!targetForm.targetDatabase || targetForm.targetDatabase === 'default_database') {
    targetForm.targetDatabase = defaultTargetDatabase
  }
  if (targetForm.captureScope === 'table' && targetForm.sourceTableIds.length === 1) {
    if (!targetForm.targetTable && table) {
      targetForm.targetTable = table.tableName
    }
    return
  }
  targetForm.targetTable = ''
  targetForm.routeMode = 'same-name'
}

function defaultCdcYamlTargetDatabase(targetForm: Pick<CdcYamlCreateForm, 'sourceId' | 'sourceDatabase' | 'targetSourceId'>) {
  if (!isLakehouseId(targetForm.targetSourceId)) {
    return sourceById(targetForm.targetSourceId)?.databaseName ?? ''
  }
  const prefix = isMongoDBSource(targetForm.sourceId) ? 'mongodb_sync' : 'mysql_sync'
  return targetForm.sourceDatabase ? `${prefix}_${targetForm.sourceDatabase}` : 'default_database'
}

function selectFirstTableInDatabase(
  targetForm: { sourceDatabase: string; sourceTableId: string; sourceTable: string; targetTable: string },
  sourceTables: UsableSourceTable[]
) {
  if (!sourceTables.length) {
    targetForm.sourceTableId = ''
    targetForm.sourceTable = ''
    return
  }
  const currentTable = sourceTables.find((table) => table.id === targetForm.sourceTableId)
  if (currentTable && (!targetForm.sourceDatabase || currentTable.databaseName === targetForm.sourceDatabase)) {
    targetForm.sourceDatabase = currentTable.databaseName
    targetForm.sourceTable = currentTable.tableName
    return
  }
  const firstTable = filterTablesByDatabase(sourceTables, targetForm.sourceDatabase)[0] ?? sourceTables[0]
  targetForm.sourceDatabase = firstTable.databaseName
  targetForm.sourceTableId = firstTable.id
  targetForm.sourceTable = firstTable.tableName
  if (!targetForm.targetTable) {
    targetForm.targetTable = firstTable.tableName
  }
}

function formatSourceOption(source: UsableSource) {
  return source.name
}

function formatTableOption(table: UsableSourceTable) {
  return table.tableName
}

function buildIncrementalFieldOptions(table?: UsableSourceTableDetail | null) {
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

function normalizeGeneratedFieldName(value: string) {
  const field = value.trim()
  return /^[A-Za-z_][A-Za-z0-9_]*$/.test(field) ? field : ''
}

function normalizeCdcYamlPartitionExpressions(values: Array<{ field: string; expression: string }>) {
  const seen = new Set<string>()
  const result: Array<{ field: string; expression: string }> = []
  for (const value of values) {
    const field = normalizeGeneratedFieldName(value.field)
    const expression = value.expression.trim()
    const key = field.toLowerCase()
    if (!field || !expression || seen.has(key)) {
      continue
    }
    seen.add(key)
    result.push({ field, expression })
  }
  return result
}

function normalizeCdcYamlConfigForSubmit(targetForm: CdcYamlCreateForm, fallbackTableId: string): NonNullable<SyncJob['cdcYaml']> {
  const sourceTableIds = targetForm.captureScope === 'database'
    ? []
    : targetForm.sourceTableIds.length > 0
      ? [...targetForm.sourceTableIds]
      : fallbackTableId
        ? [fallbackTableId]
        : []
  const tableTransforms = isLakehouseId(targetForm.targetSourceId)
    ? normalizeCdcYamlTableTransforms(targetForm.tableTransforms, sourceTableIds)
    : []

  return {
    sourceTableIds,
    captureScope: targetForm.captureScope,
    routeMode: targetForm.captureScope === 'table' && sourceTableIds.length === 1 ? targetForm.routeMode : 'same-name',
    schemaEvolution: targetForm.schemaEvolution,
    icebergFormatVersion: targetForm.icebergFormatVersion,
    checkpointInterval: targetForm.checkpointInterval,
    serverId: targetForm.serverId.trim(),
    startupTimestampMillis: targetForm.startupTimestampMillis,
    tableTransforms
  }
}

function normalizeCdcYamlTableTransforms(values: CdcYamlTableTransform[], sourceTableIds: string[]) {
  const selected = new Set(sourceTableIds)
  const result: CdcYamlTableTransform[] = []
  for (const value of values) {
    if (!selected.has(value.sourceTableId)) continue
    const primaryKeys = normalizeCdcYamlRuleFields(value.primaryKeys)
    const partitionExpressions = normalizeCdcYamlPartitionExpressions(value.partitionExpressions ?? [])
    const partitionKeys = normalizeCdcYamlRuleFields(value.partitionKeys)
    const filter = value.filter?.trim() ?? ''
    const next: CdcYamlTableTransform = { sourceTableId: value.sourceTableId }
    if (value.primaryKeys !== undefined) next.primaryKeys = primaryKeys
    if (value.partitionKeys !== undefined) next.partitionKeys = partitionKeys
    if (partitionExpressions.length > 0) next.partitionExpressions = partitionExpressions
    if (filter) next.filter = filter
    if (
      next.primaryKeys !== undefined ||
      next.partitionKeys !== undefined ||
      next.partitionExpressions !== undefined ||
      next.filter !== undefined
    ) {
      result.push(next)
    }
  }
  return result
}

function normalizeCdcYamlRuleFields(values: string[] | undefined) {
  const seen = new Set<string>()
  const result: string[] = []
  for (const value of values ?? []) {
    const field = normalizeGeneratedFieldName(value)
    const key = field.toLowerCase()
    if (!field || seen.has(key)) continue
    seen.add(key)
    result.push(field)
  }
  return result
}

function validateCdcYamlTableRules(targetForm: CdcYamlCreateForm, sourceTables: UsableSourceTable[]) {
  const tableNames = new Map(sourceTables.map((table) => [table.id, table.tableName]))
  for (const rule of targetForm.tableTransforms) {
    const tableName = tableNames.get(rule.sourceTableId) ?? rule.sourceTableId
    if (rule.primaryKeys !== undefined && normalizeCdcYamlRuleFields(rule.primaryKeys).length === 0) {
      return `源表 ${tableName} 已选择自定义唯一键，请至少选择一个字段。`
    }
    if (rule.partitionKeys !== undefined && normalizeCdcYamlRuleFields(rule.partitionKeys).length === 0) {
      return `源表 ${tableName} 已启用分区，请至少选择一个分区字段。`
    }
    for (const expression of rule.partitionExpressions ?? []) {
      const field = normalizeGeneratedFieldName(expression.field)
      const value = expression.expression.trim()
      if (!field || !value) {
        return `源表 ${tableName} 的分区表达式需要同时填写输出字段和表达式。`
      }
    }
  }
  return ''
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

function normalizeCDCForSubmit(cdc: CDCConfig, syncMode: SyncMode): CDCConfig {
  if (syncMode !== 'cdc') {
    return { ...defaultCDCConfig(), enabled: false }
  }
  const next: CDCConfig = {
    ...defaultCDCConfig(),
    ...cdc,
    enabled: true,
    serverTimeZone: cdc.serverTimeZone?.trim() || 'Asia/Shanghai',
    serverId: cdc.serverId?.trim() || '',
    upgradeMode: normalizeCdcYamlUpgradeMode(cdc.upgradeMode),
    startupTimestampMillis: cdc.startupTimestampMillis?.trim() || '',
    startupOffsetFile: cdc.startupOffsetFile?.trim() || '',
    startupOffsetPos: cdc.startupOffsetPos?.trim() || ''
  }
  if (next.startupMode !== 'timestamp') {
    next.startupTimestampMillis = ''
  }
  if (next.startupMode !== 'specific-offset') {
    next.startupOffsetFile = ''
    next.startupOffsetPos = ''
  }
  return next
}

function normalizeCdcYamlUpgradeMode(value?: string): CdcYamlUpgradeMode {
  return value === 'last-state' || value === 'stateless' || value === 'savepoint'
    ? value
    : 'savepoint'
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

function resetCDCConfig(cdc: CDCConfig) {
  Object.assign(cdc, defaultCDCConfig())
}

function alignCDCMode(formModel: Pick<JobForm, 'sourceId' | 'targetSourceId' | 'syncMode' | 'schedule' | 'cdc'>) {
  if (requiresCDCMode(formModel.sourceId, formModel.targetSourceId)) {
    formModel.syncMode = 'cdc'
  }
  if (formModel.syncMode === 'cdc' && !supportsCDCMode(formModel.sourceId, formModel.targetSourceId)) {
    formModel.syncMode = 'overwrite'
  }
  if (formModel.syncMode === 'cdc') {
    if (isMongoDBSource(formModel.sourceId) && (formModel.cdc.startupMode === 'specific-offset' || formModel.cdc.startupMode === 'earliest-offset')) {
      formModel.cdc.startupMode = 'timestamp'
    }
    formModel.schedule.enabled = false
    formModel.schedule.cron = ''
    formModel.cdc.enabled = true
    return
  }
  resetCDCConfig(formModel.cdc)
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
  form.sourceDatabase = ''
  form.sourceTable = ''
  clearCreateIncremental()
  alignCDCMode(form)
  if (!isLakehouseId(form.sourceId)) {
    form.targetSourceId = LAKEHOUSE_SOURCE_ID
    form.targetCatalog = 'lakehouse'
    form.targetTable = ''
  } else {
    form.sourceCatalog = 'lakehouse'
    form.sourceDatabase = ''
    form.sourceTable = ''
    if (isLakehouseId(form.targetSourceId)) {
      form.targetCatalog = 'lakehouse'
      form.targetTable = ''
    }
    await ensureLakehouseCatalogTables()
  }
  await loadTables()
  alignCDCMode(form)
}

function handleSourceDatabaseChange() {
  form.sourceTableId = ''
  form.sourceTable = ''
  selectFirstTableInDatabase(form, tables.value)
  clearCreateIncremental()
}

async function handleCdcYamlSourceChange() {
  cdcYamlForm.name = ''
  cdcYamlForm.sourceDatabase = ''
  cdcYamlForm.sourceTableId = ''
  cdcYamlForm.sourceTableIds = []
  cdcYamlForm.targetTable = ''
  cdcYamlForm.targetDatabase = defaultCdcYamlTargetDatabase(cdcYamlForm)
  normalizeCdcYamlStartupModeForSource(cdcYamlForm)
  resetCdcYamlTransform(cdcYamlForm)
  cdcYamlTableRuleDetails.value = {}
  cdcYamlTableRuleLoadingIds.value = []
  await loadCdcYamlTables()
}

function handleCdcYamlDatabaseChange() {
  cdcYamlForm.sourceTableId = ''
  cdcYamlForm.sourceTableIds = []
  const table = syncCdcYamlTableSelection(cdcYamlForm, cdcYamlTables.value)
  applyCdcYamlSelectionDefaults(cdcYamlForm, table)
  resetCdcYamlTransform(cdcYamlForm)
  cdcYamlTableRuleDetails.value = {}
  cdcYamlTableRuleLoadingIds.value = []
}

function handleCdcYamlTargetChange() {
  alignCdcYamlTarget(cdcYamlForm, cdcYamlTables.value)
}

function handleCdcYamlScopeChange() {
  const generatedNames = new Set([
    `${cdcYamlForm.sourceDatabase}-cdc-yaml`,
    ...cdcYamlTables.value.map((table) => `${table.tableName}-cdc-yaml`)
  ])
  if (generatedNames.has(cdcYamlForm.name)) {
    cdcYamlForm.name = ''
  }
  const table = syncCdcYamlTableSelection(cdcYamlForm, cdcYamlTables.value)
  applyCdcYamlSelectionDefaults(cdcYamlForm, table)
  resetCdcYamlTransform(cdcYamlForm)
  cdcYamlTableRuleDetails.value = {}
  cdcYamlTableRuleLoadingIds.value = []
}

async function handleDetailCdcYamlSourceChange() {
  detailCdcYamlForm.sourceDatabase = ''
  detailCdcYamlForm.sourceTableId = ''
  detailCdcYamlForm.sourceTableIds = []
  detailCdcYamlForm.targetTable = ''
  detailCdcYamlForm.targetDatabase = defaultCdcYamlTargetDatabase(detailCdcYamlForm)
  normalizeCdcYamlStartupModeForSource(detailCdcYamlForm)
  resetCdcYamlTransform(detailCdcYamlForm)
  detailCdcYamlTableRuleDetails.value = {}
  detailCdcYamlTableRuleLoadingIds.value = []
  await loadDetailCdcYamlTables()
}

function handleDetailCdcYamlDatabaseChange() {
  detailCdcYamlForm.sourceTableId = ''
  detailCdcYamlForm.sourceTableIds = []
  const table = syncCdcYamlTableSelection(detailCdcYamlForm, detailCdcYamlTables.value)
  applyCdcYamlSelectionDefaults(detailCdcYamlForm, table)
  resetCdcYamlTransform(detailCdcYamlForm)
  detailCdcYamlTableRuleDetails.value = {}
  detailCdcYamlTableRuleLoadingIds.value = []
}

function handleDetailCdcYamlTargetChange() {
  alignCdcYamlTarget(detailCdcYamlForm, detailCdcYamlTables.value)
}

function handleDetailCdcYamlScopeChange() {
  const table = syncCdcYamlTableSelection(detailCdcYamlForm, detailCdcYamlTables.value)
  applyCdcYamlSelectionDefaults(detailCdcYamlForm, table)
  resetCdcYamlTransform(detailCdcYamlForm)
  detailCdcYamlTableRuleDetails.value = {}
  detailCdcYamlTableRuleLoadingIds.value = []
}

function alignCdcYamlTarget(targetForm: CdcYamlCreateForm, sourceTables: UsableSourceTable[]) {
  targetForm.targetCatalog = isLakehouseId(targetForm.targetSourceId) ? 'lakehouse' : ''
  targetForm.targetDatabase = defaultCdcYamlTargetDatabase(targetForm)
  const table = sourceTables.find((item) => item.id === getCdcYamlAnchorTableId(targetForm)) ?? null
  targetForm.targetTable = targetForm.captureScope === 'table' && targetForm.sourceTableIds.length === 1
    ? table?.tableName ?? ''
    : ''
  if (!isLakehouseId(targetForm.targetSourceId)) {
    targetForm.routeMode = 'same-name'
  }
}

function normalizeCdcYamlStartupModeForSource(targetForm: CdcYamlCreateForm) {
  if (!isMongoDBSource(targetForm.sourceId)) return
  targetForm.serverId = ''
  if (!['initial', 'latest-offset', 'timestamp'].includes(targetForm.startupMode)) {
    targetForm.startupMode = 'initial'
  }
  targetForm.startupOffsetFile = ''
  targetForm.startupOffsetPos = ''
}

async function submitCdcYamlJob() {
  if (createSaving.value) {
    return
  }
  const table = cdcYamlTables.value.find((item) => item.id === getCdcYamlAnchorTableId(cdcYamlForm))
  if (!cdcYamlForm.sourceId || !cdcYamlForm.targetSourceId || !cdcYamlForm.sourceDatabase) {
    pushToast('error', '任务配置未完成', '请选择同步源、同步目标和源库。')
    return
  }
  if (cdcYamlForm.captureScope !== 'database' && !table) {
    pushToast('error', '任务配置未完成', '请选择需要同步的源对象。')
    return
  }
  if (!cdcYamlForm.targetDatabase || (cdcYamlForm.captureScope === 'table' && cdcYamlForm.sourceTableIds.length === 1 && !cdcYamlForm.targetTable.trim())) {
    pushToast('error', '任务配置未完成', '请填写目标库和目标对象。')
    return
  }
  if (cdcYamlForm.startupMode === 'timestamp' && !cdcYamlForm.startupTimestampMillis) {
    pushToast('error', '任务配置未完成', '请选择开始消费时间。')
    return
  }
  if (isMySQLSource(cdcYamlForm.sourceId) && cdcYamlForm.startupMode === 'specific-offset' && (!cdcYamlForm.startupOffsetFile.trim() || !cdcYamlForm.startupOffsetPos.trim())) {
    pushToast('error', '任务配置未完成', '请填写 binlog 文件和 pos。')
    return
  }
  const tableRuleError = isLakehouseId(cdcYamlForm.targetSourceId) && cdcYamlForm.captureScope !== 'database'
    ? validateCdcYamlTableRules(cdcYamlForm, selectedCdcYamlTables.value)
    : ''
  if (tableRuleError) {
    pushToast('error', '按表入湖规则未完成', tableRuleError)
    return
  }
  createSaving.value = true
  try {
    const cdc = normalizeCDCForSubmit(
      {
        enabled: true,
        startupMode: cdcYamlForm.startupMode,
        startupTimestampMillis: cdcYamlForm.startupTimestampMillis,
        startupOffsetFile: cdcYamlForm.startupOffsetFile,
        startupOffsetPos: cdcYamlForm.startupOffsetPos,
        serverId: cdcYamlForm.serverId,
        serverTimeZone: cdcYamlForm.serverTimeZone,
        upgradeMode: cdcYamlForm.upgradeMode
      },
      'cdc'
    )
    const sourceObject = cdcYamlForm.captureScope === 'database'
      ? cdcYamlForm.sourceDatabase
      : table?.tableName ?? cdcYamlForm.sourceDatabase
    const job = await api.createJob({
      jobType: 'cdc_yaml',
      name: cdcYamlForm.name.trim() || `${sourceObject}-cdc-yaml`,
      sourceId: cdcYamlForm.sourceId,
      sourceTableId: table?.id ?? '',
      sourceCatalog: '',
      sourceDatabase: cdcYamlForm.sourceDatabase || table?.databaseName || '',
      sourceTable: cdcYamlForm.captureScope === 'database' ? '*' : table?.tableName ?? '',
      targetSourceId: cdcYamlForm.targetSourceId,
      targetCatalog: isLakehouseId(cdcYamlForm.targetSourceId) ? cdcYamlForm.targetCatalog || 'lakehouse' : '',
      targetDatabase: cdcYamlForm.targetDatabase || defaultCdcYamlTargetDatabase(cdcYamlForm),
      targetTable: cdcYamlForm.captureScope === 'table' && cdcYamlForm.sourceTableIds.length === 1
        ? cdcYamlForm.targetTable
        : '*',
      syncMode: 'cdc',
      sqlMode: 'template',
      schedule: { enabled: false, cron: '' },
      resources: {
        jobManagerCpu: '',
        jobManagerMemory: '1024m',
        taskManagerCpu: '',
        taskManagerMemory: '1024m',
        taskManagerReplicas: cdcYamlForm.taskManagerReplicas,
        parallelism: cdcYamlForm.parallelism
      },
      incremental: { enabled: false, conditions: [] },
      cdc,
      cdcYaml: normalizeCdcYamlConfigForSubmit(cdcYamlForm, table?.id ?? '')
    })
    pushToast('success', '任务已创建', `已创建 CDC YAML 任务 ${job.name}。`)
    closeCreateDrawer()
    await loadJobs()
    await openDetailDrawer(job.id)
  } catch (error) {
    pushToast('error', '创建任务失败', error instanceof Error ? error.message : '创建任务失败')
  } finally {
    createSaving.value = false
  }
}

async function handleTargetChange() {
  clearCreateIncremental()
  alignCDCMode(form)
  if (!isLakehouseId(form.targetSourceId)) {
    form.sourceId = LAKEHOUSE_SOURCE_ID
    form.sourceCatalog = 'lakehouse'
    form.sourceTableId = ''
    tables.value = []
    return
  }
  form.targetCatalog = 'lakehouse'
  form.targetTable = ''
  alignCDCMode(form)
}

async function handleDetailSourceChange() {
  detailForm.sourceTableId = ''
  detailForm.sourceDatabase = ''
  detailForm.sourceTable = ''
  clearDetailIncremental()
  alignCDCMode(detailForm)
  if (!isLakehouseId(detailForm.sourceId)) {
    detailForm.targetSourceId = LAKEHOUSE_SOURCE_ID
    detailForm.targetCatalog = 'lakehouse'
    detailForm.targetTable = ''
  } else {
    detailForm.sourceCatalog = 'lakehouse'
    detailForm.sourceDatabase = ''
    detailForm.sourceTable = ''
    if (isLakehouseId(detailForm.targetSourceId)) {
      detailForm.targetCatalog = 'lakehouse'
      detailForm.targetTable = ''
    }
    await ensureLakehouseCatalogTables()
  }
  await loadDetailTables()
  alignCDCMode(detailForm)
}

function handleDetailSourceDatabaseChange() {
  detailForm.sourceTableId = ''
  detailForm.sourceTable = ''
  selectFirstTableInDatabase(detailForm, detailTables.value)
  clearDetailIncremental()
}

async function handleDetailTargetChange() {
  clearDetailIncremental()
  alignCDCMode(detailForm)
  if (!isLakehouseId(detailForm.targetSourceId)) {
    detailForm.sourceId = LAKEHOUSE_SOURCE_ID
    detailForm.sourceCatalog = 'lakehouse'
    detailForm.sourceTableId = ''
    detailTables.value = []
    return
  }
  detailForm.targetCatalog = 'lakehouse'
  detailForm.targetTable = ''
  alignCDCMode(detailForm)
}

async function loadJobs(page = jobPage.value, options: { silent?: boolean } = {}) {
  const requestId = ++jobsRequestId
  if (!options.silent) {
    jobsLoading.value = true
  }
  try {
    const keyword = jobSearchTerm.value.trim()
    const result = await api.listJobsPage(page, jobPageSize.value, {
      query: keyword || undefined,
      syncMode: jobSyncModeFilter.value || undefined,
      lastRunStatus: jobRunStatusFilter.value || undefined,
      includeBackfillClones: true
    })
    if (requestId !== jobsRequestId) {
      return
    }
    jobs.value = result.items
    jobTotal.value = result.total
    jobPage.value = result.page
    jobPageSize.value = result.pageSize
    const currentIDs = new Set(jobs.value.map((job) => job.id))
    selectedJobIds.value = selectedJobIds.value.filter((id) => currentIDs.has(id))
  } finally {
    if (requestId === jobsRequestId && !options.silent) {
      jobsLoading.value = false
    }
  }
}

async function goJobPage(page: number, pageSize = jobPageSize.value) {
  jobPageSize.value = pageSize
  const targetPage = Math.min(Math.max(1, page), Math.max(1, Math.ceil(jobTotal.value / pageSize)))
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

async function openCloneModal(job: SyncJob) {
  cloneOpen.value = true
  cloneSourceJob.value = job
  try {
    cloneSourceJob.value = await api.getJob(job.id)
  } catch (error) {
    pushToast('error', '加载克隆配置失败', error instanceof Error ? error.message : '加载任务详情失败')
  }
}

function closeCloneModal() {
  if (cloneSaving.value) return
  cloneOpen.value = false
  cloneSourceJob.value = null
}

async function submitCloneJob(payload: CloneJobPayload) {
  if (!cloneSourceJob.value || cloneSaving.value) return
  const sourceJob = cloneSourceJob.value
  cloneSaving.value = true
  try {
    const cloned = await api.cloneJob(sourceJob.id, payload)
    cloneOpen.value = false
    cloneSourceJob.value = null
    pushToast('success', '任务副本已创建', `${cloned.name} 已保存为草稿。`)
    await loadJobs()
    await openDetailDrawer(cloned.id)
  } catch (error) {
    const text = error instanceof Error ? error.message : '克隆任务失败'
    pushToast('error', '克隆任务失败', text)
  } finally {
    cloneSaving.value = false
  }
}

async function toggleJobComponentMetrics(job: SyncJob) {
  const enabled = !job.componentMetricsEnabled
  const confirmed = await requestConfirmation({
    title: enabled ? '启用组件监控' : '关闭组件监控',
    message: enabled
      ? `确认给任务“${job.name}”启用组件监控吗？会把 Prometheus 指标上报写入 FlinkDeployment（端口 9249），然后保存产物并发布任务。`
      : `确认关闭任务“${job.name}”的组件监控吗？会移除 FlinkDeployment 里的 Prometheus 指标配置，然后保存产物并发布任务。`,
    confirmLabel: enabled ? '确认启用' : '确认关闭'
  })
  if (!confirmed) {
    return
  }
  metricsTogglingJobId.value = job.id
  try {
    const preview = await api.previewJob(job.id)
    await api.updateJobArtifacts(job.id, {
      sql: preview.sql,
      flinkDeploymentYaml: patchFlinkDeploymentComponentMetrics(preview.flinkDeploymentYaml, enabled),
      cronJobYaml: preview.cronJobYaml
    })
    await api.releaseJob(job.id)
    if (activeJob.value?.id === job.id) {
      activeJob.value = { ...activeJob.value, sqlMode: 'custom', componentMetricsEnabled: enabled }
      await previewArtifacts()
    }
    pushToast(
      'success',
      enabled ? '组件监控已启用' : '组件监控已关闭',
      enabled ? '已写入 Prometheus 指标配置并发布任务。' : '已移除 Prometheus 指标配置并发布任务。'
    )
  } catch (error) {
    pushToast('error', '组件监控更新失败', error instanceof Error ? error.message : '组件监控更新失败')
  } finally {
    metricsTogglingJobId.value = null
    await loadJobs()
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
    pushToast('success', '任务已删除', `已删除 ${job.name}，并自动清理对应运行资源。`)
    await loadJobs()
  } catch (error) {
    pushToast('error', '删除任务失败', error instanceof Error ? error.message : '删除任务失败')
  } finally {
    deletingJobId.value = null
  }
}

function handleCreateSubmitFailed() {
  pushToast('error', '任务配置未完成', '请补全必填项后再保存任务。')
}

function handleDetailSubmitFailed() {
  pushToast('error', '任务配置未完成', '请补全必填项后再保存配置。')
}

async function submitJob() {
  if (createSaving.value) {
    return
  }
  const createTableDetail = showCreateIncrementalConfig.value && form.incremental.enabled
    ? await ensureCreateTableDetail({ notify: true })
    : selectedCreateTableDetail.value
  if (showCreateIncrementalConfig.value && form.incremental.enabled && !createTableDetail) {
    return
  }
  createSaving.value = true
  try {
    const payload = buildCreateJobPayload(createTableDetail)
    const job = await api.createJob(payload)
    pushToast('success', '任务已创建', `已创建任务 ${job.name}。`)
    closeCreateDrawer()
    await loadJobs()
    await openDetailDrawer(job.id)
  } catch (error) {
    pushToast('error', '创建任务失败', error instanceof Error ? error.message : '创建任务失败')
  } finally {
    createSaving.value = false
  }
}

async function submitAccelerationJob() {
  if (createSaving.value) return
  if (!createAccelerationTableStructure.value) {
    pushToast('error', '湖仓表结构未就绪', '请先选择有效的湖仓表并等待字段加载完成。')
    return
  }
  if (accelerationForm.transferMode === 'incremental' && accelerationForm.cursorFields.length === 0) {
    pushToast('error', '增量字段未选择', '字段增量模式至少需要一个增量判断字段。')
    return
  }
  createSaving.value = true
  try {
    const sourceCatalog = accelerationForm.sourceCatalog.trim() || 'lakehouse'
    const sourceDatabase = accelerationForm.sourceDatabase.trim()
    const sourceTable = accelerationForm.sourceTable.trim()
    const job = await api.createJob({
      jobType: 'acceleration',
      name: accelerationForm.name.trim() || `${sourceTable}-acceleration`,
      sourceId: LAKEHOUSE_SOURCE_ID,
      sourceTableId: '',
      sourceCatalog,
      sourceDatabase,
      sourceTable,
      targetSourceId: accelerationForm.targetSourceId,
      targetCatalog: '',
      targetDatabase: sourceDatabase,
      targetTable: sourceTable,
      syncMode: accelerationForm.transferMode === 'incremental' ? 'incremental' : 'overwrite',
      sqlMode: 'template',
      schedule: { enabled: false, cron: '' },
      resources: { ...accelerationForm.resources },
      incremental: accelerationForm.transferMode === 'incremental'
        ? { enabled: true, conditions: accelerationForm.cursorFields.map((field) => ({ field })) }
        : { enabled: false, conditions: [] },
      cdc: defaultCDCConfig()
    })
    pushToast('success', '任务已创建', `已创建数据加速任务 ${job.name}。`)
    closeCreateDrawer()
    await loadJobs()
    await openDetailDrawer(job.id)
  } catch (error) {
    pushToast('error', '创建任务失败', error instanceof Error ? error.message : '创建任务失败')
  } finally {
    createSaving.value = false
  }
}

function buildCreateJobPayload(createTableDetail: UsableSourceTableDetail | null) {
  return {
    ...form,
    schedule: form.syncMode === 'cdc'
      ? { enabled: false, cron: '' }
      : { enabled: form.schedule.enabled, cron: form.schedule.enabled ? form.schedule.cron : '' },
    incremental: normalizeIncrementalForSubmit(
      form.incremental,
      buildIncrementalFieldOptions(createTableDetail),
      form.syncMode,
      showCreateIncrementalConfig.value
    ),
    cdc: normalizeCDCForSubmit(form.cdc, form.syncMode)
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
  Object.assign(detailForm.cdc, {
    ...defaultCDCConfig(),
    ...(job.cdc ?? {})
  })
}

function syncDetailAccelerationForm(job: SyncJob) {
  detailAccelerationForm.name = job.name
  detailAccelerationForm.sourceCatalog = job.sourceCatalog || 'lakehouse'
  detailAccelerationForm.sourceDatabase = job.sourceDatabase || ''
  detailAccelerationForm.sourceTable = job.sourceTable || ''
  detailAccelerationForm.targetSourceId = job.targetSourceId || ''
  Object.assign(detailAccelerationForm.resources, job.resources)
  detailAccelerationForm.transferMode = job.syncMode === 'incremental' ? 'incremental' : 'full'
  detailAccelerationForm.cursorFields = (job.incremental?.conditions ?? []).map((condition) => condition.field)
}

function syncDetailCdcYamlForm(job: SyncJob) {
  const config = job.cdcYaml
  const sourceTableIds = config?.sourceTableIds?.length
    ? [...config.sourceTableIds]
    : job.sourceTableId
      ? [job.sourceTableId]
      : []
  detailCdcYamlForm.name = job.name
  detailCdcYamlForm.sourceId = job.sourceId || ''
  detailCdcYamlForm.targetSourceId = job.targetSourceId || LAKEHOUSE_SOURCE_ID
  detailCdcYamlForm.captureScope = config?.captureScope === 'database' || job.sourceTable === '*'
    ? 'database'
    : 'table'
  detailCdcYamlForm.sourceDatabase = job.sourceDatabase || ''
  detailCdcYamlForm.sourceTableIds = sourceTableIds
  detailCdcYamlForm.sourceTableId = sourceTableIds[0] ?? job.sourceTableId ?? ''
  detailCdcYamlForm.targetCatalog = job.targetCatalog || 'lakehouse'
  detailCdcYamlForm.targetDatabase = job.targetDatabase || 'default_database'
  detailCdcYamlForm.targetTable = job.targetTable || ''
  detailCdcYamlForm.routeMode = config?.routeMode ?? 'same-name'
  detailCdcYamlForm.schemaEvolution = config?.schemaEvolution ?? 'lenient'
  detailCdcYamlForm.icebergFormatVersion = config?.icebergFormatVersion ?? '2'
  detailCdcYamlForm.startupMode = job.cdc?.startupMode ?? 'initial'
  detailCdcYamlForm.startupTimestampMillis = job.cdc?.startupTimestampMillis ?? config?.startupTimestampMillis ?? ''
  detailCdcYamlForm.startupOffsetFile = job.cdc?.startupOffsetFile ?? ''
  detailCdcYamlForm.startupOffsetPos = job.cdc?.startupOffsetPos ?? ''
  detailCdcYamlForm.serverId = job.cdc?.serverId ?? config?.serverId ?? ''
  detailCdcYamlForm.serverTimeZone = job.cdc?.serverTimeZone ?? 'Asia/Shanghai'
  detailCdcYamlForm.upgradeMode = normalizeCdcYamlUpgradeMode(job.cdc?.upgradeMode)
  detailCdcYamlForm.checkpointInterval = config?.checkpointInterval ?? '60s'
  detailCdcYamlForm.parallelism = job.resources.parallelism || 1
  detailCdcYamlForm.taskManagerReplicas = job.resources.taskManagerReplicas || 1
  detailCdcYamlForm.tableTransforms = (config?.tableTransforms ?? []).map((rule) => ({
    ...rule,
    primaryKeys: rule.primaryKeys ? [...rule.primaryKeys] : undefined,
    partitionKeys: rule.partitionKeys ? [...rule.partitionKeys] : undefined,
    partitionExpressions: rule.partitionExpressions?.map((expression) => ({ ...expression }))
  }))
  detailCdcYamlTableRuleDetails.value = {}
  detailCdcYamlTableRuleLoadingIds.value = []
}

function normalizeArtifactForDisplay(
  job: SyncJob,
  preview: ArtifactPreview,
  preferredSQL?: string
) {
  const selectedSQL = preferredSQL?.trim()
    ? preferredSQL
    : job.sqlOverride?.trim()
      ? job.sqlOverride
      : preview.sql
  if (isAccelerationJob(job)) {
    return {
      ...preview,
      sql: selectedSQL
    }
  }
  if (isCdcYamlJob(job)) {
    return {
      ...preview,
      sql: selectedSQL
    }
  }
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

function syncActiveCdcYamlArtifactFromForm() {
  if (
    syncingCdcYamlFormFromArtifact.value ||
    !activeJob.value ||
    !isCdcYamlJob(activeJob.value) ||
    !artifact.value
  ) return
  const next = patchCdcYamlPreview(
    {
      sql: artifact.value.sql ?? '',
      flinkDeploymentYaml: artifact.value.flinkDeploymentYaml ?? ''
    },
    {
      form: detailCdcYamlForm,
      sourceType: detailCdcYamlSourceType.value,
      targetType: detailCdcYamlTargetType.value,
      sourceTables: detailCdcYamlTables.value
    }
  )

  if (next.sql === artifact.value.sql && next.flinkDeploymentYaml === artifact.value.flinkDeploymentYaml) {
    return
  }
  artifact.value = {
    ...artifact.value,
    sql: next.sql,
    flinkDeploymentYaml: next.flinkDeploymentYaml
  }
}

function syncDetailCdcYamlFormFromArtifact(nextArtifact: ArtifactPreview) {
  if (!activeJob.value || !isCdcYamlJob(activeJob.value)) return
  const parsed = readCdcYamlFormFromArtifacts(
    {
      sql: nextArtifact.sql ?? '',
      flinkDeploymentYaml: nextArtifact.flinkDeploymentYaml ?? ''
    },
    {
      sourceTables: detailCdcYamlTables.value,
      sourceType: detailCdcYamlSourceType.value,
      targetType: detailCdcYamlTargetType.value,
      current: detailCdcYamlForm
    }
  )
  syncingCdcYamlFormFromArtifact.value = true
  Object.assign(detailCdcYamlForm, parsed)
  if (parsed.sourceTableIds) {
    detailCdcYamlForm.sourceTableId = parsed.sourceTableIds[0] ?? ''
  }
  void nextTick(() => {
    syncingCdcYamlFormFromArtifact.value = false
  })
}

async function previewArtifacts() {
  if (!activeJob.value) return
  try {
    const preview = await api.previewJob(activeJob.value.id)
    artifact.value = normalizeArtifactForDisplay(activeJob.value, preview)
    if (isCdcYamlJob(activeJob.value)) {
      syncDetailCdcYamlFormFromArtifact(artifact.value)
    } else {
      syncActiveCdcYamlArtifactFromForm()
    }
  } catch (error) {
    pushToast('error', '预览生成失败', error instanceof Error ? error.message : '生成预览失败')
  }
}

function handleArtifactChange(nextArtifact: ArtifactPreview) {
  artifact.value = nextArtifact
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
    if (isCdcYamlJob(activeJob.value)) {
      syncDetailCdcYamlFormFromArtifact(artifact.value)
    }
    pushToast('success', '产物已保存', isCdcYamlJob(activeJob.value) ? 'pipeline.yaml 和 YAML 修改已经保存。' : 'SQL 和 YAML 修改已经保存。')
    await loadJobs()
  } catch (error) {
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
    artifact.value = normalizeArtifactForDisplay(activeJob.value, preview)
    if (isCdcYamlJob(activeJob.value)) {
      syncDetailCdcYamlFormFromArtifact(artifact.value)
    }
    pushToast('success', '已恢复产物', '已切回平台生成的默认产物。')
    await loadJobs()
  } catch (error) {
    pushToast('error', '恢复产物失败', error instanceof Error ? error.message : '恢复失败')
  } finally {
    artifactSaving.value = false
  }
}

async function releaseJob(toastTitle = '任务已提交', toastText = '任务已提交。') {
  if (!activeJob.value) return
  if (releaseSubmitting.value) return
  const jobId = activeJob.value.id
  releaseSubmitting.value = true
  try {
    await api.releaseJob(jobId)
    await refreshAfterDetailChange(jobId)
    pushToast('success', toastTitle, toastText)
  } catch (error) {
    pushToast('error', '发布失败', error instanceof Error ? error.message : '发布失败')
  } finally {
    releaseSubmitting.value = false
  }
}

async function saveCdcYamlJobConfig() {
  if (!activeJob.value) return
  const table = detailCdcYamlTables.value.find((item) => item.id === getCdcYamlAnchorTableId(detailCdcYamlForm))
  if (!detailCdcYamlForm.sourceId || !detailCdcYamlForm.targetSourceId || !detailCdcYamlForm.sourceDatabase) {
    pushToast('error', '任务配置未完成', '请选择同步源、同步目标和源库。')
    return
  }
  if (detailCdcYamlForm.captureScope !== 'database' && !table) {
    pushToast('error', '任务配置未完成', '请选择需要同步的源对象。')
    return
  }
  if (!detailCdcYamlForm.targetDatabase || (detailCdcYamlForm.captureScope === 'table' && detailCdcYamlForm.sourceTableIds.length === 1 && !detailCdcYamlForm.targetTable.trim())) {
    pushToast('error', '任务配置未完成', '请填写目标库和目标对象。')
    return
  }
  if (detailCdcYamlForm.startupMode === 'timestamp' && !detailCdcYamlForm.startupTimestampMillis) {
    pushToast('error', '任务配置未完成', '请选择开始消费时间。')
    return
  }
  if (isMySQLSource(detailCdcYamlForm.sourceId) && detailCdcYamlForm.startupMode === 'specific-offset' && (!detailCdcYamlForm.startupOffsetFile.trim() || !detailCdcYamlForm.startupOffsetPos.trim())) {
    pushToast('error', '任务配置未完成', '请填写 binlog 文件和 pos。')
    return
  }
  const tableRuleError = isLakehouseId(detailCdcYamlForm.targetSourceId) && detailCdcYamlForm.captureScope !== 'database'
    ? validateCdcYamlTableRules(detailCdcYamlForm, selectedDetailCdcYamlTables.value)
    : ''
  if (tableRuleError) {
    pushToast('error', '按表入湖规则未完成', tableRuleError)
    return
  }
  jobSaving.value = true
  try {
    syncActiveCdcYamlArtifactFromForm()
    const cdc = normalizeCDCForSubmit(
      {
        enabled: true,
        startupMode: detailCdcYamlForm.startupMode,
        startupTimestampMillis: detailCdcYamlForm.startupTimestampMillis,
        startupOffsetFile: detailCdcYamlForm.startupOffsetFile,
        startupOffsetPos: detailCdcYamlForm.startupOffsetPos,
        serverId: detailCdcYamlForm.serverId,
        serverTimeZone: detailCdcYamlForm.serverTimeZone,
        upgradeMode: detailCdcYamlForm.upgradeMode
      },
      'cdc'
    )
    const sourceObject = detailCdcYamlForm.captureScope === 'database'
      ? detailCdcYamlForm.sourceDatabase
      : table?.tableName ?? detailCdcYamlForm.sourceDatabase
    const job = await api.updateJob(activeJob.value.id, {
      name: detailCdcYamlForm.name.trim() || `${sourceObject}-cdc-yaml`,
      sourceId: isDraftJob(activeJob.value) ? detailCdcYamlForm.sourceId : undefined,
      sourceTableId: isDraftJob(activeJob.value) ? table?.id ?? '' : undefined,
      sourceCatalog: '',
      sourceDatabase: detailCdcYamlForm.sourceDatabase || table?.databaseName || '',
      sourceTable: detailCdcYamlForm.captureScope === 'database' ? '*' : table?.tableName ?? '',
      targetSourceId: detailCdcYamlForm.targetSourceId,
      targetCatalog: isLakehouseId(detailCdcYamlForm.targetSourceId) ? detailCdcYamlForm.targetCatalog || 'lakehouse' : '',
      targetDatabase: detailCdcYamlForm.targetDatabase || defaultCdcYamlTargetDatabase(detailCdcYamlForm),
      targetTable: detailCdcYamlForm.captureScope === 'table' && detailCdcYamlForm.sourceTableIds.length === 1
        ? detailCdcYamlForm.targetTable
        : '*',
      syncMode: 'cdc',
      schedule: { enabled: false, cron: '' },
      resources: {
        ...activeJob.value.resources,
        taskManagerReplicas: detailCdcYamlForm.taskManagerReplicas,
        parallelism: detailCdcYamlForm.parallelism
      },
      incremental: { enabled: false, conditions: [] },
      cdc,
      cdcYaml: normalizeCdcYamlConfigForSubmit(detailCdcYamlForm, table?.id ?? '')
    })
    activeJob.value = job
    syncDetailForm(job)
    syncDetailCdcYamlForm(job)
    if (job.sqlMode === 'custom' && artifact.value) {
      const savedArtifact = await api.updateJobArtifacts(job.id, {
        sql: artifact.value.sql,
        flinkDeploymentYaml: artifact.value.flinkDeploymentYaml,
        cronJobYaml: artifact.value.cronJobYaml
      })
      artifact.value = normalizeArtifactForDisplay(job, savedArtifact, artifact.value.sql)
      syncDetailCdcYamlFormFromArtifact(artifact.value)
    }
    pushToast('success', '配置已保存', 'CDC YAML 配置已更新。')
    await previewArtifacts()
    await loadJobs()
  } catch (error) {
    pushToast('error', '保存任务失败', error instanceof Error ? error.message : '保存任务失败')
  } finally {
    jobSaving.value = false
  }
}

async function saveJobConfig() {
  if (!activeJob.value) return
  if (isCdcYamlJob(activeJob.value)) {
    await saveCdcYamlJobConfig()
    return
  }
  if (isAccelerationJob(activeJob.value)) {
    await saveAccelerationJobConfig()
    return
  }
  const detailTable = showDetailIncrementalConfig.value && detailForm.incremental.enabled
    ? await ensureDetailTableDetail({ notify: true })
    : selectedDetailTableDetail.value
  if (showDetailIncrementalConfig.value && detailForm.incremental.enabled && !detailTable) {
    return
  }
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
      schedule: detailForm.syncMode === 'cdc'
        ? { enabled: false, cron: '' }
        : {
            enabled: detailForm.schedule.enabled,
            cron: detailForm.schedule.enabled ? detailForm.schedule.cron : ''
          },
      resources: { ...detailForm.resources },
      incremental: normalizeIncrementalForSubmit(
        detailForm.incremental,
        buildIncrementalFieldOptions(detailTable),
        detailForm.syncMode,
        showDetailIncrementalConfig.value
      ),
      cdc: normalizeCDCForSubmit(detailForm.cdc, detailForm.syncMode),
      cdcYaml: activeJob.value.cdcYaml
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
          pushToast('success', '调度已启用', 'CronJob 资源已创建或更新，同时预览已刷新。')
        } else {
          pushToast('success', '调度已关闭', 'CronJob 资源已删除，同时预览已切换为 disabled。')
        }
      } catch (error) {
        await previewArtifacts()
        const text = error instanceof Error ? error.message : '调度资源同步失败'
        pushToast('error', '调度同步失败', text)
        await loadJobs()
        return
      }
    } else {
      pushToast('success', '配置已保存', '任务基础信息和调度配置已更新。')
      await previewArtifacts()
    }

    await loadJobs()
  } catch (error) {
    pushToast('error', '保存配置失败', error instanceof Error ? error.message : '保存任务失败')
  } finally {
    jobSaving.value = false
  }
}

async function saveAccelerationJobConfig() {
  if (!activeJob.value || !isAccelerationJob(activeJob.value)) return
  if (!detailAccelerationTableStructure.value) {
    pushToast('error', '湖仓表结构未就绪', '请先选择有效的湖仓表并等待字段加载完成。')
    return
  }
  if (detailAccelerationForm.transferMode === 'incremental' && detailAccelerationForm.cursorFields.length === 0) {
    pushToast('error', '增量字段未选择', '字段增量模式至少需要一个增量判断字段。')
    return
  }
  jobSaving.value = true
  try {
    const sourceDatabase = detailAccelerationForm.sourceDatabase.trim()
    const sourceTable = detailAccelerationForm.sourceTable.trim()
    const job = await api.updateJob(activeJob.value.id, {
      name: detailAccelerationForm.name.trim(),
      sourceId: isDraftJob(activeJob.value) ? LAKEHOUSE_SOURCE_ID : undefined,
      sourceTableId: isDraftJob(activeJob.value) ? '' : undefined,
      sourceCatalog: detailAccelerationForm.sourceCatalog.trim() || 'lakehouse',
      sourceDatabase,
      sourceTable,
      targetSourceId: detailAccelerationForm.targetSourceId,
      targetCatalog: '',
      targetDatabase: sourceDatabase,
      targetTable: sourceTable,
      syncMode: detailAccelerationForm.transferMode === 'incremental' ? 'incremental' : 'overwrite',
      schedule: { enabled: false, cron: '' },
      resources: { ...detailAccelerationForm.resources },
      incremental: detailAccelerationForm.transferMode === 'incremental'
        ? { enabled: true, conditions: detailAccelerationForm.cursorFields.map((field) => ({ field })) }
        : { enabled: false, conditions: [] },
      cdc: defaultCDCConfig()
    })
    activeJob.value = job
    syncDetailAccelerationForm(job)
    await previewArtifacts()
    pushToast('success', '配置已保存', '数据加速任务配置已更新。')
    await loadJobs()
  } catch (error) {
    pushToast('error', '保存配置失败', error instanceof Error ? error.message : '保存任务失败')
  } finally {
    jobSaving.value = false
  }
}

async function deleteRuntime() {
  if (!activeJob.value) return
  const jobId = activeJob.value.id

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
    await api.deleteJobRuntime(jobId)
    await refreshAfterDetailChange(jobId)
    pushToast('success', '任务已下线', '当前任务对应的 Kubernetes 运行资源已删除。')
  } catch (error) {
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
    pushToast('success', '回滚成功', '历史版本已经重新发布到 Kubernetes。')
    await refreshAfterDetailChange(activeJob.value.id)
  } catch (error) {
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
    pushToast('success', '历史版本已删除', '该版本记录已经移除。')
    releases.value = await api.listJobReleases(activeJob.value.id)
    await loadJobs()
  } catch (error) {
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
    pushToast('success', 'AI SQL 已应用', '已经写入编辑器，可继续人工调整。')
    closeAIPreview()
    await loadJobs()
  } catch (error) {
    pushToast('error', '应用 AI SQL 失败', error instanceof Error ? error.message : '应用 AI SQL 失败')
  } finally {
    aiApplying.value = false
  }
}

async function openRuntimeLogs(job?: SyncJob) {
  runtimeLogJob.value = job ?? activeJob.value
  dismissLogAnalysis()
  runtimeLogFollowTail = true
  logOpen.value = true
  await refreshRuntimeLogs({ forceTail: true })
  startRuntimeLogRefresh()
}

async function refreshRuntimeLogs(options: { silent?: boolean; forceTail?: boolean } = {}) {
  if (!runtimeLogJob.value) return
  if (runtimeLogRefreshing) return
  runtimeLogRefreshing = true
  if (!options.silent) {
    logLoading.value = true
  }
  try {
    const snapshot = await api.jobRuntimeLogs(runtimeLogJob.value.id)
    const preview = logPreviewRef.value
    const followTail = Boolean(options.forceTail) || runtimeLogFollowTail
    const preservedScrollTop = preview?.scrollTop ?? 0
    runtimeLogs.value = snapshot
    await restoreRuntimeLogScroll(followTail, preservedScrollTop)
  } catch (error) {
    pushToast('error', '获取日志失败', error instanceof Error ? error.message : '获取日志失败')
  } finally {
    runtimeLogRefreshing = false
    if (!options.silent) {
      logLoading.value = false
    }
  }
}

async function copyRuntimeLogs() {
  const content = runtimeLogs.value?.content ?? ''
  if (!content) {
    return
  }
  try {
    await writeClipboardText(content)
    runtimeLogsCopied.value = true
    if (runtimeLogsCopiedTimer) {
      window.clearTimeout(runtimeLogsCopiedTimer)
    }
    runtimeLogsCopiedTimer = window.setTimeout(() => {
      runtimeLogsCopied.value = false
      runtimeLogsCopiedTimer = null
    }, 1400)
  } catch {
    pushToast('error', '复制失败', '请检查浏览器剪贴板权限。')
  }
}

async function writeClipboardText(value: string) {
  if (navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(value)
    return
  }

  const textarea = document.createElement('textarea')
  textarea.value = value
  textarea.setAttribute('readonly', 'true')
  textarea.style.position = 'fixed'
  textarea.style.left = '-9999px'
  textarea.style.top = '0'
  document.body.appendChild(textarea)
  textarea.select()
  try {
    if (!document.execCommand('copy')) {
      throw new Error('copy rejected')
    }
  } finally {
    document.body.removeChild(textarea)
  }
}

function startRuntimeLogRefresh() {
  if (typeof window === 'undefined') return
  stopRuntimeLogRefresh()
  runtimeLogRefreshTimer = window.setInterval(() => {
    if (!logOpen.value || document.hidden) {
      return
    }
    void refreshRuntimeLogs({ silent: true })
  }, RUNTIME_LOG_REFRESH_INTERVAL_MS)
}

function stopRuntimeLogRefresh() {
  if (typeof window === 'undefined' || runtimeLogRefreshTimer === null) return
  window.clearInterval(runtimeLogRefreshTimer)
  runtimeLogRefreshTimer = null
}

function resetRuntimeLogCopyState() {
  runtimeLogsCopied.value = false
  if (typeof window === 'undefined' || runtimeLogsCopiedTimer === null) {
    runtimeLogsCopiedTimer = null
    return
  }
  window.clearTimeout(runtimeLogsCopiedTimer)
  runtimeLogsCopiedTimer = null
}

function handleRuntimeLogScroll() {
  const preview = logPreviewRef.value
  if (!preview) return
  const distanceToBottom = preview.scrollHeight - preview.scrollTop - preview.clientHeight
  runtimeLogFollowTail = distanceToBottom <= RUNTIME_LOG_TAIL_THRESHOLD_PX
}

async function restoreRuntimeLogScroll(followTail: boolean, preservedScrollTop: number) {
  await nextTick()
  const preview = logPreviewRef.value
  if (!preview) return
  preview.scrollTop = followTail ? preview.scrollHeight : preservedScrollTop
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
    if (dp[i + 1][j] < dp[i][j + 1]) {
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

type WorkspaceTab = 'info' | 'monitor' | 'lineage' | 'logs'
type WorkspaceMonitorView = 'flink' | 'grafana'

const workspaceLoading = ref(Boolean(props.workspaceJobId))
const workspaceError = ref('')
const workspaceObservability = ref<JobObservability | null>(null)
const workspaceFlinkSummary = ref<FlinkRuntimeSummary | null>(null)
const workspaceTab = ref<WorkspaceTab>(normalizeWorkspaceTab(route.query.tab))
const workspaceMonitorView = ref<WorkspaceMonitorView>(route.query.view === 'grafana' ? 'grafana' : 'flink')
const workspaceTabs = [
  { key: 'info' as const, title: '任务信息' },
  { key: 'monitor' as const, title: '监控' },
  { key: 'lineage' as const, title: '血缘' },
  { key: 'logs' as const, title: '日志' }
]

const workspaceStreamCapable = computed(() =>
  activeJob.value ? isStreamMonitoringJob(activeJob.value) : false
)
const workspaceGrafanaAvailable = computed(() => workspaceStreamCapable.value)
const workspaceGrafanaDisabledReason = computed(() =>
  workspaceStreamCapable.value ? 'Grafana 业务监控' : '批任务暂未接入 Grafana 监控'
)
const workspaceFlink = computed(() => workspaceObservability.value?.flink ?? null)
const workspaceGrafana = computed(() => {
  if (!activeJob.value || !workspaceGrafanaAvailable.value) {
    return null
  }
  return workspaceObservability.value?.grafana ?? buildGrafanaDashboardRef(defaultGrafanaJobName(activeJob.value))
})

const workspaceStatusLabel = computed(() => {
  if (workspaceFlink.value) return flinkStateLabel(workspaceFlink.value.status)
  if (!activeJob.value) return '-'
  if (activeJob.value.status === 'published') return '已发布'
  if (activeJob.value.status === 'paused') return '已暂停'
  return '草稿'
})

const workspaceStatusTone = computed(() => {
  if (workspaceFlink.value) return flinkStateTone(workspaceFlink.value.status)
  if (!activeJob.value) return 'neutral'
  if (activeJob.value.status === 'published') return 'success'
  if (activeJob.value.status === 'paused') return 'muted'
  return 'neutral'
})

const workspaceSourcePath = computed(() =>
  activeJob.value
    ? [activeJob.value.sourceCatalog, activeJob.value.sourceDatabase, activeJob.value.sourceTable]
        .filter(Boolean)
        .join('.')
    : '-'
)

const workspaceTargetPath = computed(() =>
  activeJob.value
    ? [activeJob.value.targetCatalog, activeJob.value.targetDatabase, activeJob.value.targetTable]
        .filter(Boolean)
        .join('.')
    : '-'
)

const workspaceFlinkJobId = computed(
  () => workspaceFlink.value?.flinkJobId || activeJob.value?.lastRun?.flinkJobId || '-'
)
const workspaceUptime = computed(() => {
  if (workspaceFlink.value) return formatDurationSeconds(workspaceFlink.value.uptimeSeconds)
  if (workspaceFlinkSummary.value) return formatDurationSeconds(workspaceFlinkSummary.value.uptimeSeconds)
  return '-'
})
const workspaceCheckpoint = computed(() => {
  const duration = workspaceFlink.value?.checkpoints.lastDurationMs ?? workspaceFlinkSummary.value?.checkpoint.lastDurationMs
  return duration == null ? '-' : formatMilliseconds(duration)
})

function normalizeWorkspaceTab(value: unknown): WorkspaceTab {
  if (value === 'sync' || value === 'monitor') return 'monitor'
  if (value === 'lineage') return 'lineage'
  if (value === 'logs') return 'logs'
  return 'info'
}

function workspaceQuery(tab: WorkspaceTab, view: WorkspaceMonitorView = workspaceMonitorView.value) {
  const query = { ...route.query }
  if (tab === 'info') {
    delete query.tab
  } else {
    query.tab = tab
  }
  if (tab === 'monitor' && view === 'grafana') {
    query.view = 'grafana'
  } else {
    delete query.view
  }
  return query
}

async function loadWorkspaceJob(id: string) {
  if (!id) {
    workspaceError.value = '缺少任务 ID'
    return
  }
  workspaceLoading.value = true
  workspaceError.value = ''
  const keepDrawerOpen = detailOpen.value
  if (!keepDrawerOpen) {
    activeJob.value = null
    artifact.value = null
    releases.value = []
    jobRunsOverview.value = null
    workspaceObservability.value = null
    workspaceFlinkSummary.value = null
  }
  try {
    await openDetailDrawer(id, keepDrawerOpen)
    if (!activeJob.value) {
      workspaceError.value = '任务不存在或无权访问'
      return
    }
    const [runs, observability] = await Promise.all([
      api.getJobRuns(id).catch(() => null),
      isMockApiEnabled ? api.getJobObservability(id).catch(() => null) : Promise.resolve(null)
    ])
    jobRunsOverview.value = runs
    workspaceObservability.value = observability
    workspaceFlinkSummary.value = null
    if (!isMockApiEnabled) {
      void api.getJobFlinkSummary(id).then((summary) => {
        if (activeJob.value?.id === id) {
          workspaceFlinkSummary.value = summary
        }
      }).catch(() => {})
    }
    workspaceTab.value = normalizeWorkspaceTab(route.query.tab)
    applyWorkspaceMonitorCapability()
  } catch (error) {
    workspaceError.value = error instanceof Error ? error.message : '任务详情加载失败'
  } finally {
    workspaceLoading.value = false
  }
}

async function refreshAfterDetailChange(id: string) {
  if (workspaceMode.value) {
    await loadWorkspaceJob(id)
    return
  }
  await openDetailDrawer(id)
  await loadJobs()
}

function applyWorkspaceMonitorCapability() {
  if (!activeJob.value) return
  if (workspaceMonitorView.value === 'grafana' && !workspaceGrafanaAvailable.value) {
    workspaceMonitorView.value = 'flink'
    if (workspaceTab.value === 'monitor') {
      void router.replace({ query: workspaceQuery('monitor', 'flink') })
    }
  }
}

function selectWorkspaceTab(tab: WorkspaceTab) {
  if (tab === 'monitor' && !workspaceGrafanaAvailable.value) {
    workspaceMonitorView.value = 'flink'
  }
  workspaceTab.value = tab
  void router.replace({ query: workspaceQuery(tab, workspaceMonitorView.value) })
}

function setWorkspaceMonitorView(view: WorkspaceMonitorView) {
  if (view === 'grafana' && !workspaceGrafanaAvailable.value) {
    return
  }
  workspaceMonitorView.value = view
  workspaceTab.value = 'monitor'
  void router.replace({ query: workspaceQuery('monitor', view) })
}

async function releaseWorkspaceJob() {
  if (!activeJob.value) return
  const job = activeJob.value
  const confirmed = await requestConfirmation({
    title: '发布到 Kubernetes',
    message: `确认将任务“${job.name}”发布到 Kubernetes？目标：${workspaceTargetPath.value}。平台会基于当前已保存的产物异步提交 FlinkDeployment / CronJob，发布后资源需要一段时间拉起。`,
    confirmLabel: '确认发布'
  })
  if (!confirmed) return
  await releaseJob('发布已提交', '发布已提交，资源正在拉起。')
}

function reloadWorkspace() {
  const jobId = activeJob.value?.id ?? props.workspaceJobId
  if (jobId) {
    void loadWorkspaceJob(jobId)
  }
}

function openWorkspaceConfigDrawer() {
  if (!activeJob.value) return
  detailOpen.value = true
}

function goWorkspaceBack() {
  void router.push('/jobs')
}

watch(
  () => props.workspaceJobId,
  (id) => {
    if (id) {
      void loadWorkspaceJob(id)
    }
  }
)

watch(
  () => [route.query.tab, route.query.view] as const,
  ([tabValue, viewValue]) => {
    if (!workspaceMode.value) return
    const tab = normalizeWorkspaceTab(tabValue)
    workspaceTab.value = tab
    if (tab !== 'monitor') return
    const nextView: WorkspaceMonitorView = viewValue === 'grafana' ? 'grafana' : 'flink'
    if (nextView === 'grafana' && activeJob.value && !isStreamMonitoringJob(activeJob.value)) {
      workspaceMonitorView.value = 'flink'
      void router.replace({ query: workspaceQuery('monitor', 'flink') })
      return
    }
    workspaceMonitorView.value = nextView
  }
)

onMounted(async () => {
  if (props.workspaceJobId) {
    await loadSources()
    await loadWorkspaceJob(props.workspaceJobId)
    return
  }
  await Promise.all([loadSources(), loadJobs()])
  startJobsStatusRefresh()
  void openEditFromQuery()
})

watch(
  () => route.query.edit,
  (value) => {
    if (!workspaceMode.value && value) {
      void openEditFromQuery()
    }
  }
)

async function openEditFromQuery() {
  const editJobId = String(route.query.edit ?? '').trim()
  if (!editJobId) {
    return
  }
  clearEditQuery()
  await openDetailDrawer(editJobId)
}

function clearEditQuery() {
  if (!('edit' in route.query)) {
    return
  }
  const query = { ...route.query }
  delete query.edit
  void router.replace({ query })
}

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

watch(
  () => form.syncMode,
  () => alignCDCMode(form)
)

watch(
  () => form.sourceTableId,
  (tableID) => {
    const table = tables.value.find((item) => item.id === tableID)
    if (!table) {
      selectedCreateTableDetail.value = null
      return
    }
    form.sourceDatabase = table.databaseName
    form.sourceTable = table.tableName
    void ensureCreateTableDetail()
  }
)

watch(
  () => detailForm.syncMode,
  () => alignCDCMode(detailForm)
)

watch(
  () => detailForm.sourceTableId,
  (tableID) => {
    const table = detailTables.value.find((item) => item.id === tableID)
    if (!table) {
      selectedDetailTableDetail.value = null
      return
    }
    detailForm.sourceDatabase = table.databaseName
    detailForm.sourceTable = table.tableName
    void ensureDetailTableDetail()
  }
)

watch(
  () => [...cdcYamlForm.sourceTableIds],
  (tableIDs, previousTableIDs) => {
    const tableID = tableIDs[0] ?? ''
    const previousTableID = previousTableIDs[0] ?? cdcYamlForm.sourceTableId
    cdcYamlForm.sourceTableId = tableID
    if (cdcYamlForm.captureScope === 'database' || tableIDs.length > 1) {
      cdcYamlForm.routeMode = 'same-name'
      cdcYamlForm.targetTable = ''
    }
    const table = cdcYamlTables.value.find((item) => item.id === tableID)
    if (!table) {
      cdcYamlForm.tableTransforms = cdcYamlForm.tableTransforms.filter((rule) => tableIDs.includes(rule.sourceTableId))
      return
    }
    cdcYamlForm.tableTransforms = cdcYamlForm.tableTransforms.filter((rule) => tableIDs.includes(rule.sourceTableId))
    const previousTable = cdcYamlTables.value.find((item) => item.id === previousTableID)
    cdcYamlForm.sourceDatabase = table.databaseName
    if (!cdcYamlForm.name || (previousTable && cdcYamlForm.name === `${previousTable.tableName}-cdc-yaml`)) {
      cdcYamlForm.name = `${table.tableName}-cdc-yaml`
    }
    if (cdcYamlForm.captureScope === 'table' && tableIDs.length === 1 && (!cdcYamlForm.targetTable || (previousTable && cdcYamlForm.targetTable === previousTable.tableName))) {
      cdcYamlForm.targetTable = table.tableName
    }
    const previousDefaultTargetDatabase = previousTable
      ? defaultCdcYamlTargetDatabase({ ...cdcYamlForm, sourceDatabase: previousTable.databaseName })
      : ''
    if (!cdcYamlForm.targetDatabase || cdcYamlForm.targetDatabase === 'default_database' || cdcYamlForm.targetDatabase === previousDefaultTargetDatabase) {
      cdcYamlForm.targetDatabase = defaultCdcYamlTargetDatabase(cdcYamlForm)
    }
  }
)

watch(
  () => [...detailCdcYamlForm.sourceTableIds],
  (tableIDs, previousTableIDs) => {
    const tableID = tableIDs[0] ?? ''
    const previousTableID = previousTableIDs[0] ?? detailCdcYamlForm.sourceTableId
    detailCdcYamlForm.sourceTableId = tableID
    if (detailCdcYamlForm.captureScope === 'database' || tableIDs.length > 1) {
      detailCdcYamlForm.routeMode = 'same-name'
      detailCdcYamlForm.targetTable = ''
    }
    const table = detailCdcYamlTables.value.find((item) => item.id === tableID)
    if (!table) {
      detailCdcYamlForm.tableTransforms = detailCdcYamlForm.tableTransforms.filter((rule) => tableIDs.includes(rule.sourceTableId))
      return
    }
    detailCdcYamlForm.tableTransforms = detailCdcYamlForm.tableTransforms.filter((rule) => tableIDs.includes(rule.sourceTableId))
    const previousTable = detailCdcYamlTables.value.find((item) => item.id === previousTableID)
    detailCdcYamlForm.sourceDatabase = table.databaseName
    if (!detailCdcYamlForm.name || (previousTable && detailCdcYamlForm.name === `${previousTable.tableName}-cdc-yaml`)) {
      detailCdcYamlForm.name = `${table.tableName}-cdc-yaml`
    }
    if (detailCdcYamlForm.captureScope === 'table' && tableIDs.length === 1 && (!detailCdcYamlForm.targetTable || (previousTable && detailCdcYamlForm.targetTable === previousTable.tableName))) {
      detailCdcYamlForm.targetTable = table.tableName
    }
    const previousDefaultTargetDatabase = previousTable
      ? defaultCdcYamlTargetDatabase({ ...detailCdcYamlForm, sourceDatabase: previousTable.databaseName })
      : ''
    if (!detailCdcYamlForm.targetDatabase || detailCdcYamlForm.targetDatabase === 'default_database' || detailCdcYamlForm.targetDatabase === previousDefaultTargetDatabase) {
      detailCdcYamlForm.targetDatabase = defaultCdcYamlTargetDatabase(detailCdcYamlForm)
    }
  }
)

watch(detailCdcYamlForm, () => syncActiveCdcYamlArtifactFromForm(), { deep: true })
watch(selectedDetailCdcYamlTables, () => syncActiveCdcYamlArtifactFromForm(), { deep: true })

watch(incrementalFieldOptions, (options) => {
  alignIncrementalConditions(form.incremental, options)
})

watch(detailIncrementalFieldOptions, (options) => {
  alignIncrementalConditions(detailForm.incremental, options)
})

watch(
  () => [accelerationForm.sourceCatalog, accelerationForm.sourceDatabase, accelerationForm.sourceTable],
  ([catalog, database, table]) => {
    if (!createOpen.value || createTaskKind.value !== 'acceleration') return
    void loadAccelerationTableStructure('create', catalog, database, table)
  }
)

watch(
  () => [detailAccelerationForm.sourceCatalog, detailAccelerationForm.sourceDatabase, detailAccelerationForm.sourceTable],
  ([catalog, database, table]) => {
    if (!detailOpen.value || !isAccelerationJob(activeJob.value)) return
    void loadAccelerationTableStructure('detail', catalog, database, table)
  }
)

watch(jobSearchTerm, () => {
  if (typeof window === 'undefined') return
  if (jobSearchTimer !== null) {
    window.clearTimeout(jobSearchTimer)
  }
  jobSearchTimer = window.setTimeout(() => {
    void loadJobs(1)
  }, 250)
})

watch(jobRunStatusFilter, () => {
  void loadJobs(1)
})

watch(jobSyncModeFilter, () => {
  void loadJobs(1)
})

onBeforeUnmount(() => {
  dismissLogAnalysis()
  resetRuntimeLogCopyState()
  if (typeof window !== 'undefined') {
    if (jobSearchTimer !== null) {
      window.clearTimeout(jobSearchTimer)
    }
    stopJobsStatusRefresh()
    stopRuntimeLogRefresh()
    document.removeEventListener('visibilitychange', handleJobsVisibilityChange)
    window.removeEventListener('keydown', handleJobRunsKeydown)
  }
})

function startJobsStatusRefresh() {
  if (typeof window === 'undefined') return
  stopJobsStatusRefresh()
  jobsRefreshTimer = window.setInterval(() => {
    if (document.hidden || jobsLoading.value) {
      return
    }
    void loadJobs(jobPage.value, { silent: true })
  }, JOB_STATUS_REFRESH_INTERVAL_MS)
  document.addEventListener('visibilitychange', handleJobsVisibilityChange)
}

function stopJobsStatusRefresh() {
  if (typeof window === 'undefined' || jobsRefreshTimer === null) return
  window.clearInterval(jobsRefreshTimer)
  jobsRefreshTimer = null
}

function handleJobsVisibilityChange() {
  if (document.hidden || jobsLoading.value) {
    return
  }
  void loadJobs(jobPage.value, { silent: true })
}

function handleJobRunsKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && jobRunsOpen.value) {
    closeJobRunsModal()
  }
}
</script>

<style scoped>
.create-kind-picker {
  display: grid;
  gap: 14px;
}

.create-kind-head h3 {
  margin: 0;
  color: #0f172a;
  font-size: 16px;
}

.create-kind-head p {
  margin: 6px 0 0;
  color: #64748b;
  font-size: 13px;
  line-height: 1.6;
}

.create-kind-stack {
  display: grid;
  gap: 12px;
}

.create-kind-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.create-kind-card {
  --create-kind-accent: #94a3b8;
  --create-kind-bg: #f8fafc;
  position: relative;
  display: flex;
  min-height: 92px;
  flex-direction: column;
  justify-content: center;
  gap: 4px;
  border: 1px solid #e2e8f0;
  border-radius: 8px;
  padding: 14px 16px 14px 24px;
  background: var(--create-kind-bg);
  color: inherit;
  cursor: pointer;
  text-align: left;
  transition:
    border-color 0.2s ease,
    box-shadow 0.2s ease,
    transform 0.2s ease;
}

.create-kind-card::before {
  position: absolute;
  top: 14px;
  bottom: 14px;
  left: 12px;
  width: 3px;
  border-radius: 999px;
  background: var(--create-kind-accent);
  content: "";
}

.create-kind-card:hover {
  border-color: var(--create-kind-accent);
  background: #ffffff;
  box-shadow: 0 8px 18px rgba(15, 23, 42, 0.06);
}

.create-kind-card-sql {
  --create-kind-accent: #0f766e;
  --create-kind-bg: #f7fdfb;
  border-color: #ccfbf1;
}

.create-kind-card-cdc {
  --create-kind-accent: #2563eb;
  --create-kind-bg: #f8fbff;
  border-color: #dbeafe;
}

.create-kind-card-acceleration {
  --create-kind-accent: #b45309;
  --create-kind-bg: #fffdf7;
  border-color: #fde68a;
}

.create-kind-card-kicker {
  color: #0284c7;
  font-size: 12px;
  font-weight: 700;
}

.create-kind-card strong {
  color: #0f172a;
  font-size: 15px;
  line-height: 1.45;
}

.create-kind-card span:not(.create-kind-card-kicker) {
  color: #64748b;
  font-size: 12px;
  line-height: 1.5;
}

@media (max-width: 760px) {
  .create-kind-grid {
    grid-template-columns: 1fr;
  }
}

.ai-sql-modal :deep(.ant-modal-body) {
  max-height: min(72vh, 760px);
  overflow: auto;
}

.ai-sql-prompt-input :deep(textarea) {
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  line-height: 1.6;
}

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

  .job-row-actions {
    min-width: 0;
  }

  .incremental-row {
    grid-template-columns: 1fr;
  }
}
</style>
