<template>
  <a-form
    ref="formRef"
    class="ant-job-config-form"
    :model="form"
    layout="vertical"
    @finish="handleFinish"
    @finishFailed="handleFinishFailed"
  >
    <div v-if="showTaskKindBack" class="ant-job-config-create-head">
      <a-button type="link" class="ant-job-config-back" @click="$emit('back')">{{ backLabel || '重新选择任务类型' }}</a-button>
      <a-tag v-if="!kafkaSource" color="green">{{ taskKindLabel }}</a-tag>
    </div>

    <section id="job-config-basic" class="ant-job-config-section">
      <div class="ant-job-config-grid ant-job-config-grid--single">
        <a-form-item label="任务名" name="name" :rules="requiredRule('请输入任务名')">
          <a-input v-model:value="form.name" placeholder="users-sync" />
        </a-form-item>
      </div>
    </section>

    <!-- SQL 加工：正文优先，数据源/目标作为可选端点折叠在下方 -->
    <section
      v-if="showSqlSection && customSqlAlwaysVisible"
      id="job-config-sql"
      class="ant-job-config-section ant-job-config-section--sql"
    >
      <a-form-item label="SQL 正文" name="sqlOverride" :rules="requiredRule('请输入自定义 Flink SQL')">
        <a-textarea
          v-model:value="form.sqlOverride"
          :auto-size="{ minRows: 8, maxRows: 14 }"
          :placeholder="customSqlPlaceholder"
          @blur="$emit('sql-override-blur', form.sqlOverride ?? '')"
        />
      </a-form-item>
      <slot name="sql-tools" />
    </section>

    <section
      id="job-config-source"
      class="ant-job-config-section ant-job-config-section--source"
    >
      <div
        v-if="!sqlFirst"
        class="ant-job-config-section-head ant-job-config-section-head--split"
      >
        <div class="ant-job-config-section-title">
          <h3>{{ kafkaSource ? 'Kafka 源' : '同步源' }}</h3>
          <span v-if="!kafkaSource" class="ant-job-config-section-desc">{{ sourceSummary }}</span>
        </div>
      </div>
      <Collapse
        :active-key="optionalActiveKeys('source')"
        :bordered="sqlFirst"
        :class="['ant-job-config-collapse', { 'ant-job-config-collapse--static': !sqlFirst }]"
        :collapsible="sqlFirst ? undefined : 'disabled'"
        @update:activeKey="handleOptionalActiveKeys('source', $event)"
      >
        <CollapsePanel key="source" :force-render="true">
          <template v-if="sqlFirst" #header>
            <div class="ant-job-config-collapse-head">
              <span class="ant-job-config-collapse-title">源表</span>
              <a-tag class="ant-job-config-optional-tag">可选</a-tag>
            </div>
          </template>
          <div class="ant-job-config-section-body">
            <div class="ant-job-config-grid">
              <a-form-item v-if="isDraft" label="同步源" name="sourceId" :rules="fieldRule('请选择同步源')">
                <a-select
                  v-model:value="form.sourceId"
                  :filter-option="filterSelectOption"
                  :options="sourceOptions"
                  placeholder="请选择同步源"
                  show-search
                  @change="$emit('source-change')"
                />
              </a-form-item>
              <a-form-item v-else label="同步源">
                <a-input :value="readonlySourceLabel || form.sourceId" disabled />
              </a-form-item>

              <template v-if="sourceIsLakehouse && !kafkaSource">
                <a-form-item label="湖仓 Catalog" name="sourceCatalog" :rules="fieldRule('请输入源 Catalog')">
                  <a-auto-complete
                    v-model:value="form.sourceCatalog"
                    class="ant-lakehouse-autocomplete"
                    :filter-option="filterAutoCompleteOption"
                    :not-found-content="lakehouseNoOptionsText"
                    :options="sourceLakehouseOptions.catalogs"
                    placeholder="lakehouse"
                  />
                </a-form-item>
                <a-form-item label="源库" name="sourceDatabase" :rules="fieldRule('请输入源库')">
                  <a-auto-complete
                    v-model:value="form.sourceDatabase"
                    class="ant-lakehouse-autocomplete"
                    :disabled="!form.sourceCatalog.trim()"
                    :filter-option="filterAutoCompleteOption"
                    :not-found-content="lakehouseNoOptionsText"
                    :options="sourceLakehouseOptions.databases"
                    placeholder="选择或输入源库"
                  />
                </a-form-item>
                <a-form-item :label="sqlFirst ? '主表' : '源表'" name="sourceTable" :rules="fieldRule('请输入源表')">
                  <a-auto-complete
                    v-model:value="form.sourceTable"
                    class="ant-lakehouse-autocomplete"
                    :disabled="!form.sourceCatalog.trim() || !form.sourceDatabase.trim()"
                    :filter-option="filterAutoCompleteOption"
                    :not-found-content="lakehouseNoOptionsText"
                    :options="sourceLakehouseOptions.tables"
                    placeholder="选择或输入源表"
                  />
                </a-form-item>
              </template>

              <template v-else>
                <a-form-item
                  v-if="!kafkaSource"
                  label="源库"
                  name="sourceDatabase"
                  :rules="fieldRule('请选择源库')"
                >
                  <a-select
                    v-model:value="form.sourceDatabase"
                    :filter-option="filterSelectOption"
                    :options="sourceDatabaseOptions"
                    placeholder="请选择源库"
                    show-search
                    @change="$emit('source-database-change')"
                  />
                </a-form-item>

                <a-form-item
                  v-if="showSourceSchema && !kafkaSource"
                  label="Schema"
                  name="sourceSchema"
                  :rules="fieldRule('请选择 Schema')"
                >
                  <a-select
                    v-model:value="form.sourceSchema"
                    :options="sourceSchemaOptions"
                    placeholder="请选择 Schema"
                    show-search
                    @change="$emit('source-schema-change')"
                  />
                </a-form-item>

                <a-form-item
                  :label="kafkaSource ? 'Topic' : sqlFirst ? '主表' : '源表'"
                  name="sourceTableId"
                  :rules="fieldRule(kafkaSource ? '请选择 Topic' : '请选择源表')"
                >
                  <a-select
                    v-model:value="form.sourceTableId"
                    :disabled="kafkaSource ? !form.sourceId : (!form.sourceDatabase || (showSourceSchema && !form.sourceSchema))"
                    :filter-option="filterSelectOption"
                    :options="tableOptions"
                    :placeholder="kafkaSource ? '请选择 Kafka Topic' : '请选择源表'"
                    show-search
                    @change="$emit('source-table-change', $event)"
                  />
                </a-form-item>
              </template>
            </div>
            <slot name="sql-joins" />
          </div>
        </CollapsePanel>
      </Collapse>
    </section>

    <slot name="after-source" />

    <section
      id="job-config-target"
      class="ant-job-config-section ant-job-config-section--target"
    >
      <div
        v-if="!sqlFirst"
        class="ant-job-config-section-head ant-job-config-section-head--split"
      >
        <div class="ant-job-config-section-title">
          <h3>同步目标</h3>
          <span v-if="!kafkaSource" class="ant-job-config-section-desc">{{ targetSummary }}</span>
        </div>
      </div>
      <Collapse
        :active-key="optionalActiveKeys('target')"
        :bordered="sqlFirst"
        :class="['ant-job-config-collapse', { 'ant-job-config-collapse--static': !sqlFirst }]"
        :collapsible="sqlFirst ? undefined : 'disabled'"
        @update:activeKey="handleOptionalActiveKeys('target', $event)"
      >
        <CollapsePanel key="target" :force-render="true">
          <template v-if="sqlFirst" #header>
            <div class="ant-job-config-collapse-head">
              <span class="ant-job-config-collapse-title">目标表</span>
              <a-tag class="ant-job-config-optional-tag">可选</a-tag>
            </div>
          </template>
          <div class="ant-job-config-section-body">
            <div class="ant-job-config-grid">
              <a-form-item label="同步目标" name="targetSourceId" :rules="fieldRule('请选择同步目标')">
                <a-select
                  v-model:value="form.targetSourceId"
                  :filter-option="filterSelectOption"
                  :options="targetOptions"
                  placeholder="请选择同步目标"
                  show-search
                  @change="$emit('target-change')"
                />
              </a-form-item>

              <template v-if="targetIsLakehouse">
                <a-form-item label="目标 Catalog" name="targetCatalog" :rules="fieldRule('请输入目标 Catalog')">
                  <a-input v-model:value="form.targetCatalog" placeholder="lakehouse" />
                </a-form-item>
                <a-form-item label="目标库" name="targetDatabase" :rules="fieldRule('请输入目标库')">
                  <a-input v-model:value="form.targetDatabase" placeholder="请输入目标库" />
                </a-form-item>
                <a-form-item label="目标表" name="targetTable" :rules="fieldRule('请输入目标表')">
                  <a-input v-model:value="form.targetTable" placeholder="请输入目标表" />
                </a-form-item>
              </template>

              <template v-else>
                <a-form-item label="目标库" name="targetDatabase" :rules="fieldRule('请输入目标库')">
                  <a-input v-model:value="form.targetDatabase" />
                </a-form-item>
                <a-form-item label="目标表" name="targetTable" :rules="fieldRule('请输入目标表')">
                  <a-input v-model:value="form.targetTable" />
                </a-form-item>
              </template>

              <a-form-item
                v-if="showClickhouseSink"
                class="ant-clickhouse-sink-item ant-job-config-wide"
                label="ClickHouse 列定义"
                :name="['clickHouseSink', 'columnsSql']"
              >
                <a-textarea
                  v-model:value="form.clickHouseSink.columnsSql"
                  :auto-size="{ minRows: 3, maxRows: 7 }"
                  placeholder="例如：order_id UInt64, amount Decimal(18,2)"
                />
                <div class="ant-form-help">可填写 ClickHouse 目标表字段定义；留空时沿用平台生成的目标结构。</div>
              </a-form-item>
            </div>
          </div>
        </CollapsePanel>
      </Collapse>
    </section>

    <section
      v-if="showExecutionSection"
      id="job-config-mode"
      class="ant-job-config-section ant-job-config-section--mode"
    >
      <div
        v-if="!sqlFirst"
        class="ant-job-config-section-head ant-job-config-section-head--split"
      >
        <div class="ant-job-config-section-title">
          <h3>执行方式</h3>
          <span class="ant-job-config-section-desc">{{ modeSummary }}</span>
        </div>
      </div>
      <Collapse
        :active-key="optionalActiveKeys('execution')"
        :bordered="sqlFirst"
        :class="['ant-job-config-collapse', { 'ant-job-config-collapse--static': !sqlFirst }]"
        :collapsible="sqlFirst ? undefined : 'disabled'"
        @update:activeKey="handleOptionalActiveKeys('execution', $event)"
      >
        <CollapsePanel key="execution" :force-render="true">
          <template v-if="sqlFirst" #header>
            <div class="ant-job-config-collapse-head">
              <span class="ant-job-config-collapse-title">执行方式</span>
              <a-tag class="ant-job-config-optional-tag">可选</a-tag>
            </div>
          </template>
          <div class="ant-job-config-section-body">
            <div v-if="!kafkaSource || allowSqlMode" class="ant-job-config-grid">
              <a-form-item
                v-if="!kafkaSource"
                label="同步模式"
                name="syncMode"
                :rules="requiredRule('请选择同步模式')"
              >
                <a-select v-model:value="form.syncMode" :options="syncModeOptions" />
              </a-form-item>
              <a-form-item
                v-if="allowSqlMode"
                label="SQL 模式"
                name="sqlMode"
                :rules="requiredRule('请选择 SQL 模式')"
              >
                <a-select v-model:value="form.sqlMode" :options="sqlModeOptions" />
              </a-form-item>
            </div>

            <div v-if="showIncrementalSection" id="job-config-incremental" class="ant-job-config-incremental">
              <div class="ant-job-config-inline-head">
                <div>
                  <h4>增量字段</h4>
                  <p>{{ form.incremental.enabled ? `按 ${form.incremental.conditions.length} 个字段生成窗口过滤条件` : '不添加窗口过滤条件' }}</p>
                </div>
                <a-switch :checked="form.incremental.enabled" @change="$emit('toggle-incremental')" />
              </div>

              <div v-if="form.incremental.enabled" class="ant-incremental-list">
                <div
                  v-for="(condition, index) in form.incremental.conditions"
                  :key="`incremental-${index}`"
                  class="ant-incremental-row"
                >
                  <a-select
                    v-if="index > 0"
                    v-model:value="condition.logic"
                    class="ant-incremental-logic"
                    :options="incrementalLogicOptions"
                  />
                  <span v-else class="ant-incremental-where">WHERE</span>
                  <a-select
                    v-model:value="condition.field"
                    class="ant-incremental-field"
                    :filter-option="filterSelectOption"
                    :options="incrementalFieldOptions"
                    placeholder="选择增量字段"
                    show-search
                  />
                  <a-button
                    danger
                    :disabled="form.incremental.conditions.length <= 1"
                    html-type="button"
                    @click="$emit('remove-incremental', index)"
                  >
                    删除
                  </a-button>
                </div>
                <a-space>
                  <a-button html-type="button" @click="$emit('add-incremental')">增加字段</a-button>
                  <a-button html-type="button" @click="$emit('clear-incremental')">选择无</a-button>
                </a-space>
              </div>
            </div>
          </div>
        </CollapsePanel>
      </Collapse>
    </section>

    <section
      v-if="form.syncMode === 'cdc' && !kafkaSource"
      id="job-config-cdc"
      class="ant-job-config-section ant-job-config-section--cdc"
    >
      <div class="ant-job-config-section-head ant-job-config-section-head--split">
        <div class="ant-job-config-section-title">
          <h3>启动位点</h3>
          <span class="ant-job-config-section-desc">{{ cdcSummary }}</span>
        </div>
      </div>
      <p class="ant-job-config-section-hint">CDC 任务会以常驻 FlinkDeployment 运行，不使用 Kubernetes CronJob 调度。</p>

      <div class="ant-job-config-grid">
        <a-form-item label="启动模式" :name="['cdc', 'startupMode']" :rules="requiredRule('请选择启动模式')">
          <a-select v-model:value="form.cdc.startupMode" :options="cdcStartupModeOptions" />
        </a-form-item>

        <a-form-item
          v-if="form.cdc.startupMode === 'timestamp'"
          label="开始消费时间"
          :name="['cdc', 'startupTimestampMillis']"
          :rules="requiredRule('请选择开始消费时间')"
        >
          <a-date-picker
            v-model:value="form.cdc.startupTimestampMillis"
            class="ant-config-date"
            show-time
            value-format="x"
            :placeholder="isMongoCDC ? '选择从哪个时间点开始消费 MongoDB change stream' : '选择从哪个时间点开始消费 binlog'"
          />
        </a-form-item>

        <template v-if="!isMongoCDC && form.cdc.startupMode === 'specific-offset'">
          <a-form-item label="binlog 文件" :name="['cdc', 'startupOffsetFile']" :rules="requiredRule('请输入 binlog 文件')">
            <a-input v-model:value="form.cdc.startupOffsetFile" placeholder="mysql-bin.000123" />
          </a-form-item>
          <a-form-item label="binlog pos" :name="['cdc', 'startupOffsetPos']" :rules="requiredRule('请输入 binlog pos')">
            <a-input v-model:value="form.cdc.startupOffsetPos" placeholder="456789" />
          </a-form-item>
        </template>
      </div>

      <div v-if="!isMongoCDC" class="ant-job-config-advanced">
        <div class="ant-job-config-advanced-head">
          <a-button
            type="text"
            size="small"
            :aria-expanded="cdcAdvancedOpen"
            @click="cdcAdvancedOpen = !cdcAdvancedOpen"
          >
            {{ cdcAdvancedOpen ? '收起高级连接参数' : '展开高级连接参数' }}
          </a-button>
          <span class="ant-job-config-advanced-summary">
            server-id {{ form.cdc.serverId || '自动分配' }} · 时区 {{ form.cdc.serverTimeZone || 'Asia/Shanghai' }}
          </span>
        </div>
        <div v-show="cdcAdvancedOpen" class="ant-job-config-grid">
          <a-form-item label="server-id 范围" :name="['cdc', 'serverId']">
            <a-input v-model:value="form.cdc.serverId" placeholder="留空则平台自动生成，例如 5400-5499" />
          </a-form-item>
          <a-form-item label="时区" :name="['cdc', 'serverTimeZone']">
            <a-input v-model:value="form.cdc.serverTimeZone" placeholder="Asia/Shanghai" />
          </a-form-item>
        </div>
      </div>
    </section>

    <section
      v-if="showSqlSection && !customSqlAlwaysVisible"
      id="job-config-sql"
      class="ant-job-config-section ant-job-config-section--sql"
    >
      <a-form-item label="自定义 SQL" name="sqlOverride" :rules="requiredRule('请输入自定义 Flink SQL')">
        <a-textarea
          v-model:value="form.sqlOverride"
          :auto-size="{ minRows: 6, maxRows: 14 }"
          :placeholder="customSqlPlaceholder"
          @blur="$emit('sql-override-blur', form.sqlOverride ?? '')"
        />
      </a-form-item>
      <slot name="sql-tools" />
    </section>

    <template v-if="!showSqlSection">
      <slot name="sql-tools" />
    </template>

    <Collapse v-model:activeKey="runtimeActiveKeys" class="ant-job-config-collapse">
      <CollapsePanel key="runtime" :force-render="true">
        <template #header>
          <div class="ant-job-config-collapse-head">
            <span class="ant-job-config-collapse-title">资源与调度</span>
          </div>
        </template>

        <div class="ant-job-config-panel-body">
          <div v-if="showRuntimeResources" id="job-config-resources" class="ant-job-config-subgroup">
            <div class="ant-job-config-subgroup-title">资源</div>
            <div class="ant-job-config-grid">
              <a-form-item label="JobManager CPU" :name="['resources', 'jobManagerCpu']">
                <a-input v-model:value="form.resources.jobManagerCpu" placeholder="0.1" />
              </a-form-item>
              <a-form-item label="JobManager Memory" :name="['resources', 'jobManagerMemory']">
                <a-input v-model:value="form.resources.jobManagerMemory" placeholder="1024m" />
              </a-form-item>
              <a-form-item label="TaskManager CPU" :name="['resources', 'taskManagerCpu']">
                <a-input v-model:value="form.resources.taskManagerCpu" placeholder="0.1" />
              </a-form-item>
              <a-form-item label="TaskManager Memory" :name="['resources', 'taskManagerMemory']">
                <a-input v-model:value="form.resources.taskManagerMemory" placeholder="1024m" />
              </a-form-item>
              <a-form-item label="并行度" :name="['resources', 'parallelism']" :rules="requiredRule('请输入并行度')">
                <a-input-number v-model:value="form.resources.parallelism" class="ant-config-number" :min="1" />
              </a-form-item>
              <a-form-item label="TaskManager 副本" :name="['resources', 'taskManagerReplicas']" :rules="requiredRule('请输入 TaskManager 副本数')">
                <a-input-number v-model:value="form.resources.taskManagerReplicas" class="ant-config-number" :min="1" />
              </a-form-item>
              <a-form-item label="组件监控" name="componentMetricsEnabled">
                <a-switch v-model:checked="form.componentMetricsEnabled" />
              </a-form-item>
            </div>
          </div>

          <div id="job-config-schedule" class="ant-job-config-subgroup">
            <div class="ant-job-config-inline-head">
              <div>
                <h4>调度</h4>
              </div>
              <a-switch
                :checked="form.syncMode === 'cdc' ? false : form.schedule.enabled"
                :disabled="form.syncMode === 'cdc'"
                @change="handleScheduleEnabledChange"
              />
            </div>

            <a-form-item
              v-if="form.schedule.enabled && form.syncMode !== 'cdc'"
              class="ant-job-config-cron"
              label="K8s CronJob 表达式"
              :name="['schedule', 'cron']"
              :rules="requiredRule('请输入 CronJob 表达式')"
            >
              <a-input v-model:value="form.schedule.cron" placeholder="*/30 * * * *" />
            </a-form-item>
          </div>
        </div>
      </CollapsePanel>
    </Collapse>

    <slot name="after-sections" />

    <div class="ant-job-config-footer">
      <span class="ant-job-config-footer-hint">带 * 为必填项</span>
      <div class="ant-job-config-footer-actions">
        <slot name="footer-extra" />
        <a-button type="primary" html-type="button" :loading="saving" @click="submitForm">{{ submitLabel }}</a-button>
        <a-button html-type="button" @click="$emit('cancel')">{{ cancelLabel }}</a-button>
      </div>
    </div>
  </a-form>
</template>

<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { Collapse, CollapsePanel } from 'ant-design-vue'
import type { CDCConfig, IncrementalConfig, LakehouseFieldOptions, ResourceSpec, ScheduleSpec, SQLMode, SyncMode } from './legacy-form-types'

type SelectValue = string | number

interface SelectOption {
  label: string
  value: SelectValue
  disabled?: boolean
  description?: string
  keywords?: string[]
}

interface JobConfigFormModel {
  name: string
  sourceId: string
  sourceTableId: string
  sourceCatalog: string
  sourceDatabase: string
  sourceSchema?: string
  sourceTable: string
  targetSourceId: string
  targetCatalog: string
  targetDatabase: string
  targetTable: string
  syncMode: SyncMode
  sqlMode?: SQLMode
  schedule: ScheduleSpec
  resources: ResourceSpec
  incremental: IncrementalConfig
  cdc: CDCConfig
  clickHouseSink: { columnsSql: string }
  componentMetricsEnabled?: boolean
  sqlOverride?: string
}

type FieldName = string | number | Array<string | number>
type OptionalSectionKey = 'execution' | 'source' | 'target'

interface FormExpose {
  validate: () => Promise<unknown>
  scrollToField?: (name: string | number | Array<string | number>) => void
}

interface FormValidationError {
  errorFields?: Array<{
    name?: string | number | Array<string | number>
  }>
}

const props = withDefaults(
  defineProps<{
    form: JobConfigFormModel
    mode: 'create' | 'detail'
    sourceOptions: ReadonlyArray<SelectOption>
    sourceDatabaseOptions?: ReadonlyArray<SelectOption>
    tableOptions: ReadonlyArray<SelectOption>
    targetOptions: ReadonlyArray<SelectOption>
    syncModeOptions: ReadonlyArray<SelectOption>
    sqlModeOptions?: ReadonlyArray<SelectOption>
    incrementalLogicOptions: ReadonlyArray<SelectOption>
    incrementalFieldOptions: ReadonlyArray<SelectOption>
    cdcStartupModeOptions?: ReadonlyArray<SelectOption>
    cdcSourceType?: 'mysql' | 'mongodb' | 'unknown'
    sourceLakehouseOptions?: LakehouseFieldOptions
    lakehouseCatalogLoading?: boolean
    lakehouseCatalogError?: string
    sourceIsLakehouse: boolean
    targetIsLakehouse: boolean
    showClickhouseSink?: boolean
    showRuntimeResources?: boolean
    showIncrementalConfig: boolean
    isDraft?: boolean
    allowSqlMode?: boolean
    customSqlAlwaysVisible?: boolean
    optionalEndpoints?: boolean
    kafkaSource?: boolean
    showSourceSchema?: boolean
    sourceSchemaOptions?: ReadonlyArray<SelectOption>
    saving?: boolean
    showTaskKindBack?: boolean
    backLabel?: string
    taskKindLabel?: string
    readonlySourceLabel?: string
    customSqlPlaceholder?: string
  }>(),
  {
    allowSqlMode: false,
    customSqlAlwaysVisible: false,
    optionalEndpoints: false,
    kafkaSource: false,
    showSourceSchema: false,
    sourceSchemaOptions: () => [],
    customSqlPlaceholder: '输入自定义 Flink SQL',
    isDraft: true,
    lakehouseCatalogError: '',
    lakehouseCatalogLoading: false,
    readonlySourceLabel: '',
    saving: false,
    showTaskKindBack: false,
    backLabel: '重新选择任务类型',
    taskKindLabel: 'SQL 加工',
    cdcStartupModeOptions: () => [],
    cdcSourceType: 'unknown',
    sourceLakehouseOptions: () => ({ catalogs: [], databases: [], tables: [] }),
    sourceDatabaseOptions: () => [],
    showClickhouseSink: false,
    showRuntimeResources: false,
    sqlModeOptions: () => []
  }
)

const emit = defineEmits<{
  (event: 'submit'): void
  (event: 'submit-failed'): void
  (event: 'back'): void
  (event: 'cancel'): void
  (event: 'source-change'): void
  (event: 'source-schema-change'): void
  (event: 'source-table-change', value: string | number): void
  (event: 'source-database-change'): void
  (event: 'target-change'): void
  (event: 'toggle-incremental'): void
  (event: 'add-incremental'): void
  (event: 'remove-incremental', index: number): void
  (event: 'clear-incremental'): void
  (event: 'sql-override-blur', value: string): void
}>()

const formRef = ref<FormExpose | null>(null)
const runtimeActiveKeys = ref<Array<string | number>>([])
const cdcAdvancedOpen = ref(false)
const optionalOpen = ref<Record<OptionalSectionKey, boolean>>({
  source: false,
  target: false,
  execution: false
})

const submitLabel = props.mode === 'create' ? '保存任务' : '保存任务配置'
const cancelLabel = props.mode === 'create' ? '取消' : '关闭'
const isMongoCDC = computed(() => props.cdcSourceType === 'mongodb')
const sqlFirst = computed(() => props.customSqlAlwaysVisible || props.optionalEndpoints)
const showSqlSection = computed(
  () =>
    props.mode === 'create' &&
    !props.kafkaSource &&
    Boolean(props.allowSqlMode || props.customSqlAlwaysVisible) &&
    props.form.sqlMode === 'custom'
)
// Mirror the legacy visibility rule against the actual child form model. The
// parent can briefly expose its pre-load sync mode while the existing job is
// being applied; deriving this locally keeps the section in sync with the
// fields and generated artifact that are already rendered below.
const showIncrementalSection = computed(
  () =>
    props.form.syncMode === 'incremental' &&
    !props.sourceIsLakehouse &&
    props.targetIsLakehouse
)
const showExecutionSection = computed(
  () => !props.kafkaSource
)
const lakehouseNoOptionsText = computed(() => {
  if (props.lakehouseCatalogLoading) {
    return '正在加载湖仓元数据...'
  }
  if (props.lakehouseCatalogError) {
    return props.lakehouseCatalogError
  }
  return '暂无湖仓库表，可直接输入'
})

function optionLabel(options: ReadonlyArray<SelectOption>, value: unknown, fallback = '') {
  const match = options.find((option) => String(option.value) === String(value))
  return match ? String(match.label) : fallback
}

const selectedSourceLabel = computed(
  () => props.sourceOptions.find((option) => option.value === props.form.sourceId)?.label ?? ''
)

const sourceSummary = computed(() => {
  if (!props.form.sourceId) return '未选择'
  if (props.kafkaSource) {
    return `${selectedSourceLabel.value || 'Kafka'} · Topic ${props.form.sourceTable || '未选'}`
  }
  if (props.sourceIsLakehouse) {
    const parts = [
      props.form.sourceCatalog || 'lakehouse',
      props.form.sourceDatabase,
      props.form.sourceTable
    ].filter(Boolean)
    return `湖仓 ${parts.join('.')}`
  }
  const database = [props.form.sourceDatabase, props.showSourceSchema ? props.form.sourceSchema : '']
    .filter(Boolean)
    .join('/')
  const table = props.form.sourceTable || (props.form.sourceTableId ? '已选表' : '')
  return [selectedSourceLabel.value || '外部源', database || '未选库', table || '未选表'].join(' · ')
})

const targetSourceLabel = computed(() => {
  if (props.targetIsLakehouse) return '平台湖仓'
  return (
    props.targetOptions.find((option) => option.value === props.form.targetSourceId)?.label ??
    (props.form.targetSourceId || '')
  )
})

const targetSummary = computed(() => {
  if (!props.form.targetSourceId) return '未选择'
  const database = props.form.targetDatabase.trim()
  const table = props.form.targetTable.trim()
  return `${targetSourceLabel.value} · ${database || '未选库'}.${table || '未选表'}`
})

const modeSummary = computed(() => {
  if (props.kafkaSource) {
    return 'Kafka 流式 · 常驻'
  }
  const labels: Record<string, string> = {
    overwrite: '全量覆盖',
    incremental: '增量同步',
    cdc: 'CDC 任务'
  }
  const mode = labels[props.form.syncMode] ?? props.form.syncMode
  if (props.customSqlAlwaysVisible) return `${mode} · SQL 加工`
  if (props.allowSqlMode && props.form.sqlMode === 'custom') return `${mode} · 自定义 SQL`
  return mode
})

const cdcSummary = computed(() => {
  const mode = optionLabel(
    props.cdcStartupModeOptions ?? [],
    props.form.cdc.startupMode,
    '未选择启动模式'
  )
  if (props.form.cdc.startupMode === 'timestamp') {
    return `${mode} · ${props.form.cdc.startupTimestampMillis ? '已选时间' : '待选时间'}`
  }
  if (props.form.cdc.startupMode === 'specific-offset') {
    return `${mode} · ${props.form.cdc.startupOffsetFile || '待填位点'}`
  }
  return mode
})

function optionalActiveKeys(section: OptionalSectionKey) {
  if (!sqlFirst.value) return [section]
  return optionalOpen.value[section] ? [section] : []
}

function handleOptionalActiveKeys(
  section: OptionalSectionKey,
  keys: string | number | Array<string | number>
) {
  if (!sqlFirst.value) return
  const activeKeys = Array.isArray(keys) ? keys : [keys]
  optionalOpen.value[section] = activeKeys.includes(section)
}

function handleScheduleEnabledChange(checked: boolean) {
  if (props.form.syncMode === 'cdc') return
  props.form.schedule.enabled = Boolean(checked)
}

function normalizeText(value: unknown) {
  return String(value ?? '').toLocaleLowerCase()
}

function filterSelectOption(input: string, option?: SelectOption) {
  const keyword = normalizeText(input)
  const texts = [option?.label, option?.description, ...(option?.keywords ?? [])]
  return texts.some((text) => normalizeText(text).includes(keyword))
}

function filterAutoCompleteOption(input: string, option?: { value?: string }) {
  return normalizeText(option?.value).includes(normalizeText(input))
}

function requiredRule(message: string) {
  return [{ required: true, message }]
}

function fieldRule(message: string) {
  return props.optionalEndpoints ? [] : requiredRule(message)
}

function fieldRootName(name: FieldName) {
  if (Array.isArray(name)) return String(name[0] ?? '')
  return String(name ?? '')
}

function sectionForField(name: FieldName) {
  const root = fieldRootName(name)
  if (root === 'resources' || root === 'schedule') return 'runtime'
  if (root === 'cdc') return 'cdc'
  if (
    root === 'sourceId' ||
    root === 'sourceCatalog' ||
    root === 'sourceDatabase' ||
    root === 'sourceTable' ||
    root === 'sourceTableId' ||
    root === 'sourceSchema'
  ) {
    return 'source'
  }
  if (
    root === 'targetSourceId' ||
    root === 'targetCatalog' ||
    root === 'targetDatabase' ||
    root === 'targetTable' ||
    root === 'clickHouseSink'
  ) {
    return 'target'
  }
  if (root === 'syncMode' || root === 'sqlMode' || root === 'incremental') return 'execution'
  if (root === 'sqlOverride') return 'sql'
  return ''
}

function expandForField(name: FieldName) {
  const section = sectionForField(name)
  if (section === 'runtime') {
    if (!runtimeActiveKeys.value.includes('runtime')) {
      runtimeActiveKeys.value = [...runtimeActiveKeys.value, 'runtime']
    }
    return
  }
  if (section === 'source' || section === 'target' || section === 'execution') {
    if (sqlFirst.value) optionalOpen.value[section] = true
    return
  }
  if (section === 'cdc') {
    const root = fieldRootName(name)
    const sub = Array.isArray(name) ? String(name[1] ?? '') : ''
    if (
      root === 'cdc' &&
      (sub === 'serverId' || sub === 'serverTimeZone') &&
      !isMongoCDC.value
    ) {
      cdcAdvancedOpen.value = true
    }
  }
}

async function revealField(name: FieldName) {
  expandForField(name)
  await nextTick()
  await nextTick()
  formRef.value?.scrollToField?.(name)
}

async function revealError(error: unknown) {
  const firstName = (error as FormValidationError)?.errorFields?.[0]?.name
  if (firstName !== undefined) await revealField(firstName)
}

function handleFinish() {
  emit('submit')
}

async function handleFinishFailed(error: unknown) {
  await revealError(error)
  emit('submit-failed')
}

async function submitForm() {
  try {
    await formRef.value?.validate()
    emit('submit')
  } catch (error) {
    await revealError(error)
    emit('submit-failed')
  }
}

defineExpose({
  revealField
})
</script>

<style scoped>
.ant-job-config-form {
  min-width: 0;
}

.ant-job-config-form :deep(.ant-form-item) {
  margin-bottom: 12px;
}

.ant-job-config-create-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  margin-bottom: 12px;
}

.ant-job-config-back {
  padding: 0;
}

.ant-job-config-section {
  padding: 0 0 10px;
  margin-bottom: 10px;
  border-bottom: 1px solid hsl(var(--border));
}

.ant-job-config-section-head {
  margin-bottom: 8px;
}

.ant-job-config-section-head--split {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 8px 12px;
}

.ant-job-config-section-title {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 8px;
  min-width: 0;
}

.ant-job-config-section-title h3 {
  margin: 0;
  color: hsl(var(--foreground));
  font-size: 15px;
  font-weight: 600;
}

.ant-job-config-optional-tag {
  margin-inline-end: 0;
  color: hsl(var(--muted-foreground));
}

.ant-job-config-section-desc {
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  overflow-wrap: anywhere;
}

.ant-job-config-section-hint {
  margin: 0 0 8px;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
}

.ant-job-config-inline-head {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: center;
  margin-bottom: 10px;
}

.ant-job-config-inline-head h4,
.ant-job-config-security h4 {
  margin: 0;
  color: hsl(var(--foreground));
  font-size: 14px;
  font-weight: 600;
}

.ant-job-config-inline-head p {
  margin: 4px 0 0;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
}

.ant-job-config-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 2px 16px;
}

.ant-job-config-grid--single {
  grid-template-columns: minmax(0, 1fr);
}

.ant-job-config-wide {
  grid-column: 1 / -1;
}

.ant-config-number,
.ant-config-date {
  width: 100%;
}

.ant-lakehouse-autocomplete {
  width: 100%;
}

.ant-form-help {
  margin-top: 2px;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  line-height: 1.5;
}

.ant-job-config-incremental {
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px dashed hsl(var(--border));
}

.ant-incremental-list {
  display: grid;
  gap: 8px;
}

.ant-incremental-row {
  display: grid;
  grid-template-columns: 86px minmax(0, 1fr) auto;
  gap: 10px;
  align-items: center;
}

.ant-incremental-where {
  color: hsl(var(--muted-foreground));
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 12px;
}

.ant-incremental-logic,
.ant-incremental-field {
  width: 100%;
}

.ant-job-config-advanced {
  margin-top: 4px;
}

.ant-job-config-advanced-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
}

.ant-job-config-advanced-summary {
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  overflow-wrap: anywhere;
}

.ant-job-config-collapse {
  margin-bottom: 10px;
}

.ant-job-config-section > .ant-job-config-collapse {
  margin-bottom: 0;
}

.ant-job-config-collapse :deep(.ant-collapse-header) {
  padding: 8px 12px !important;
  align-items: center !important;
}

.ant-job-config-collapse :deep(.ant-collapse-content-box) {
  padding: 10px 12px !important;
}

.ant-job-config-collapse--static :deep(.ant-collapse-header) {
  display: none !important;
}

.ant-job-config-collapse--static :deep(.ant-collapse-item) {
  border: 0 !important;
}

.ant-job-config-collapse--static :deep(.ant-collapse-content) {
  border: 0 !important;
  background: transparent !important;
}

.ant-job-config-collapse--static :deep(.ant-collapse-content-box) {
  padding: 0 !important;
}

.ant-job-config-collapse-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
  min-width: 0;
}

.ant-job-config-collapse-title {
  color: hsl(var(--foreground));
  font-size: 14px;
  font-weight: 600;
}

.ant-job-config-collapse-summary {
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  overflow-wrap: anywhere;
}

.ant-job-config-panel-body {
  display: grid;
  gap: 10px;
}

.ant-job-config-subgroup-title {
  margin-bottom: 6px;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  font-weight: 600;
}

.ant-job-config-cron {
  margin-bottom: 0;
}

.ant-job-config-form.ant-job-config-form > .ant-job-config-footer.ant-job-config-footer {
  position: static !important;
  inset: auto !important;
  z-index: auto !important;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 8px 16px;
  margin-top: 2px;
  padding-top: 10px;
  border-top: 1px solid hsl(var(--border)) !important;
  background: transparent !important;
  box-shadow: none !important;
}

.ant-job-config-footer-hint {
  color: hsl(var(--muted-foreground));
  font-size: 12px;
}

.ant-job-config-footer-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

@media (max-width: 720px) {
  .ant-job-config-grid,
  .ant-incremental-row {
    grid-template-columns: 1fr;
  }

  .ant-job-config-footer-actions {
    width: 100%;
  }

  .ant-job-config-footer-actions > :deep(*) {
    flex: 1 1 auto;
  }
}
</style>
