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
      <a-button type="link" class="ant-job-config-back" @click="$emit('back')">{{ taskBackLabel }}</a-button>
      <a-tag color="green">{{ taskKindLabel }}</a-tag>
    </div>

    <section id="job-config-basic" class="ant-job-config-section">
      <div class="ant-job-config-section-head">
        <h3>基础配置</h3>
      </div>

      <div class="ant-job-config-grid">
        <a-form-item label="任务名" name="name" :rules="requiredRule('请输入任务名')">
          <a-input v-model:value="form.name" placeholder="users-sync" />
        </a-form-item>

          <a-form-item v-if="isDraft" label="同步源" name="sourceId" :rules="requiredRule('请选择同步源')">
            <a-select
              v-model:value="form.sourceId"
              :disabled="sourceLocked"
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

          <template v-if="sourceIsLakehouse">
            <a-form-item label="湖仓 Catalog" name="sourceCatalog" :rules="requiredRule('请输入源 Catalog')">
              <a-auto-complete
                v-model:value="form.sourceCatalog"
                class="ant-lakehouse-autocomplete"
                :filter-option="filterAutoCompleteOption"
                :not-found-content="lakehouseNoOptionsText"
                :options="sourceLakehouseOptions.catalogs"
                placeholder="lakehouse"
              />
            </a-form-item>
            <a-form-item label="源库" name="sourceDatabase" :rules="requiredRule('请输入源库')">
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
            <a-form-item label="源表" name="sourceTable" :rules="requiredRule('请输入源表')">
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
            <a-form-item label="源库" name="sourceDatabase" :rules="requiredRule('请选择源库')">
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
              :label="isKafkaSource ? 'Topic' : '源表'"
              name="sourceTableId"
              :rules="requiredRule(isKafkaSource ? '请选择 Topic' : '请选择源表')"
            >
              <a-select
                v-model:value="form.sourceTableId"
                :disabled="!form.sourceDatabase"
                :filter-option="filterSelectOption"
                :options="tableOptions"
                :placeholder="isKafkaSource ? '请选择 Topic' : '请选择源表'"
                show-search
                @change="$emit('source-table-change', $event)"
              />
            </a-form-item>
          </template>

          <a-form-item
            v-if="showClickhouseSink"
            class="ant-clickhouse-sink-item"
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

          <a-form-item label="同步目标" name="targetSourceId" :rules="requiredRule('请选择同步目标')">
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
            <a-form-item label="目标 Catalog" name="targetCatalog" :rules="requiredRule('请输入目标 Catalog')">
              <a-input v-model:value="form.targetCatalog" placeholder="lakehouse" />
            </a-form-item>

            <a-form-item label="目标库" name="targetDatabase" :rules="requiredRule('请输入目标库')">
              <a-input v-model:value="form.targetDatabase" placeholder="请输入目标库" />
            </a-form-item>

            <a-form-item label="目标表" name="targetTable" :rules="requiredRule('请输入目标表')">
              <a-input v-model:value="form.targetTable" placeholder="请输入目标表" />
            </a-form-item>
          </template>

          <template v-else>
            <a-form-item label="目标库" name="targetDatabase" :rules="requiredRule('请输入目标库')">
              <a-input v-model:value="form.targetDatabase" />
            </a-form-item>

            <a-form-item label="目标表" name="targetTable" :rules="requiredRule('请输入目标表')">
              <a-input v-model:value="form.targetTable" />
            </a-form-item>
          </template>

          <a-form-item label="同步模式" name="syncMode" :rules="requiredRule('请选择同步模式')">
            <a-select v-model:value="form.syncMode" :options="syncModeOptions" />
          </a-form-item>

          <a-form-item v-if="allowSqlMode" label="SQL 模式" name="sqlMode" :rules="requiredRule('请选择 SQL 模式')">
            <a-select v-model:value="form.sqlMode" :options="sqlModeOptions" />
          </a-form-item>

        </div>
      </section>

      <section v-if="isKafkaSource && form.kafka" id="job-config-kafka" class="ant-job-config-section">
        <div class="ant-job-config-section-head">
          <h3>Kafka 消息配置</h3>
        </div>

        <div class="ant-job-config-grid">
          <a-form-item label="任务级 Consumer Group" :name="['kafka', 'consumerGroup']" :rules="requiredRule('请输入 Kafka Consumer Group')">
            <a-input v-model:value="form.kafka.consumerGroup" placeholder="lakehouse-sync" />
          </a-form-item>

          <a-form-item label="启动位点" :name="['kafka', 'startupMode']" :rules="requiredRule('请选择 Kafka 启动位点')">
            <a-select v-model:value="form.kafka.startupMode">
              <a-select-option value="earliest-offset">从最早位点开始</a-select-option>
              <a-select-option value="latest-offset">从最新位点开始</a-select-option>
              <a-select-option value="group-offsets">使用 Consumer Group 已提交位点</a-select-option>
            </a-select>
          </a-form-item>
        </div>

        <a-form-item label="JSON Schema" :name="['kafka', 'jsonSchema']">
          <a-textarea
            v-model:value="form.kafka.jsonSchema"
            :auto-size="{ minRows: 5, maxRows: 12 }"
            placeholder='{"type":"object","properties":{"id":{"type":"integer"},"payload":{"type":"string"}},"required":["id"]}'
          />
        </a-form-item>

        <div class="ant-kafka-fields-head">
          <div>
            <h4>消息字段</h4>
            <p>JSON Schema 与消息字段任选其一；填写 JSON Schema 后以 JSON Schema 为准。</p>
          </div>
          <a-button html-type="button" @click="form.kafka.fields.push({ name: '', dataType: 'STRING', nullable: true, isPrimaryKey: false, comment: '' })">
            添加字段
          </a-button>
        </div>

        <div v-if="form.kafka.fields.length" class="ant-kafka-fields-list">
          <div v-for="(field, index) in form.kafka.fields" :key="`kafka-field-${index}`" class="ant-kafka-field-row">
            <a-input v-model:value="field.name" placeholder="字段名" />
            <a-input v-model:value="field.dataType" placeholder="STRING / BIGINT" />
            <a-switch v-model:checked="field.nullable" checked-children="可空" un-checked-children="必填" />
            <a-switch v-model:checked="field.isPrimaryKey" checked-children="主键" un-checked-children="普通" />
            <a-input v-model:value="field.comment" placeholder="注释（可选）" />
            <a-button danger html-type="button" type="text" @click="form.kafka.fields.splice(index, 1)">移除</a-button>
          </div>
        </div>
        <div v-else class="ant-form-help">暂无消息字段</div>
      </section>

      <section v-if="showRuntimeResources" id="job-config-resources" class="ant-job-config-section">
        <div class="ant-job-config-section-head">
          <h3>资源与运行</h3>
        </div>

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
      </section>

      <section v-if="form.syncMode === 'cdc' && !isKafkaSource" class="ant-job-config-section">
        <div class="ant-job-config-section-head">
          <h3>CDC 启动位点</h3>
        </div>

        <a-alert
          class="ant-cdc-alert"
          message="CDC 任务会以常驻 FlinkDeployment 运行，不使用 Kubernetes CronJob 调度。"
          type="info"
          show-icon
        />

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

          <a-form-item v-if="!isMongoCDC" label="server-id 范围" :name="['cdc', 'serverId']">
            <a-input v-model:value="form.cdc.serverId" placeholder="留空则平台自动生成，例如 5400-5499" />
          </a-form-item>

          <a-form-item v-if="!isMongoCDC" label="时区" :name="['cdc', 'serverTimeZone']">
            <a-input v-model:value="form.cdc.serverTimeZone" placeholder="Asia/Shanghai" />
          </a-form-item>
        </div>
      </section>

      <section v-if="showIncrementalSection" id="job-config-incremental" class="ant-job-config-section">
        <div class="ant-job-config-inline-head">
          <div>
            <h3>增量字段配置</h3>
            <p>{{ form.incremental.enabled ? '按字段生成窗口过滤条件' : '不添加窗口过滤条件' }}</p>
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
      </section>

      <section id="job-config-schedule" class="ant-job-config-section">
        <div class="ant-job-config-inline-head">
          <div>
            <h3>调度配置</h3>
            <p>{{ form.syncMode === 'cdc' ? 'CDC 常驻运行，不启用 CronJob' : form.schedule.enabled ? '启用 Kubernetes CronJob' : '单次执行' }}</p>
          </div>
          <a-switch v-model:checked="form.schedule.enabled" :disabled="form.syncMode === 'cdc'" />
        </div>

        <a-form-item v-if="form.schedule.enabled && form.syncMode !== 'cdc'" class="ant-job-config-cron" label="K8s CronJob 表达式" :name="['schedule', 'cron']" :rules="requiredRule('请输入 CronJob 表达式')">
          <a-input v-model:value="form.schedule.cron" placeholder="*/30 * * * *" />
        </a-form-item>
      </section>

      <section v-if="allowSqlMode && form.sqlMode === 'custom'" class="ant-job-config-section">
        <a-form-item label="自定义 SQL" name="sqlOverride" :rules="requiredRule('请输入自定义 Flink SQL')">
          <a-textarea
            v-model:value="form.sqlOverride"
            :auto-size="{ minRows: 8, maxRows: 14 }"
            :placeholder="customSqlPlaceholder"
          />
        </a-form-item>
      </section>

      <slot name="after-sections" />

    <div class="ant-job-config-footer">
      <a-space>
        <a-button type="primary" html-type="button" :loading="saving" @click="submitForm">{{ submitLabel }}</a-button>
        <a-button html-type="button" @click="$emit('cancel')">{{ cancelLabel }}</a-button>
      </a-space>
    </div>
  </a-form>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import type { CDCConfig, IncrementalConfig, KafkaJobConfig, ResourceSpec, ScheduleSpec, SQLMode, SyncMode } from './legacy-form-types'
import type { LakehouseFieldOptions } from './legacy-form-types'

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
  kafka?: KafkaJobConfig
}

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
    cdcSourceType?: 'mysql' | 'mongodb' | 'kafka' | 'unknown'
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
    saving?: boolean
    showTaskKindBack?: boolean
    taskKindLabel?: string
    taskBackLabel?: string
    sourceLocked?: boolean
    readonlySourceLabel?: string
    customSqlPlaceholder?: string
    showKafkaConfig?: boolean
  }>(),
  {
    allowSqlMode: false,
    customSqlPlaceholder: '输入自定义 Flink SQL',
    isDraft: true,
    lakehouseCatalogError: '',
    lakehouseCatalogLoading: false,
    readonlySourceLabel: '',
    saving: false,
    showTaskKindBack: false,
    taskKindLabel: 'SQL 加工',
    taskBackLabel: '重新选择任务类型',
    cdcStartupModeOptions: () => [],
    cdcSourceType: 'unknown',
    sourceLakehouseOptions: () => ({ catalogs: [], databases: [], tables: [] }),
    sourceDatabaseOptions: () => [],
    showClickhouseSink: false,
    showRuntimeResources: false,
    sqlModeOptions: () => [],
    showKafkaConfig: false
  }
)

const emit = defineEmits<{
  (event: 'submit'): void
  (event: 'submit-failed'): void
  (event: 'back'): void
  (event: 'cancel'): void
  (event: 'source-change'): void
  (event: 'source-table-change', value: string | number): void
  (event: 'source-database-change'): void
  (event: 'target-change'): void
  (event: 'toggle-incremental'): void
  (event: 'add-incremental'): void
  (event: 'remove-incremental', index: number): void
  (event: 'clear-incremental'): void
}>()

const formRef = ref<FormExpose | null>(null)

const submitLabel = props.mode === 'create' ? '保存任务' : '保存任务配置'
const cancelLabel = props.mode === 'create' ? '取消' : '关闭'
const isMongoCDC = computed(() => props.cdcSourceType === 'mongodb')
const isKafkaSource = computed(() => props.showKafkaConfig && Boolean(props.form.kafka))
// Mirror the legacy visibility rule against the actual child form model. The
// parent can briefly expose its pre-load sync mode while the existing job is
// being applied; deriving this locally keeps the section in sync with the
// fields and generated artifact that are already rendered below.
const showIncrementalSection = computed(
  () =>
    props.form.syncMode === 'incremental' &&
    !props.sourceIsLakehouse &&
    !isKafkaSource.value &&
    props.targetIsLakehouse,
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

function scrollToFirstError(error: unknown) {
  const firstName = (error as FormValidationError)?.errorFields?.[0]?.name
  if (firstName !== undefined) {
    formRef.value?.scrollToField?.(firstName)
  }
}

function handleFinish() {
  emit('submit')
}

function handleFinishFailed(error: unknown) {
  scrollToFirstError(error)
  emit('submit-failed')
}

async function submitForm() {
  try {
    await formRef.value?.validate()
    emit('submit')
  } catch (error) {
    scrollToFirstError(error)
    emit('submit-failed')
  }
}
</script>

<style scoped>
.ant-job-config-form {
  min-width: 0;
}

.ant-job-config-create-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 14px;
}

.ant-job-config-back {
  padding: 0;
}

.ant-job-config-section {
  border-bottom: 1px solid #e2e8f0;
  padding: 0 0 18px;
  margin-bottom: 18px;
}

.ant-job-config-section:last-of-type {
  border-bottom: 0;
}

.ant-job-config-section-head,
.ant-job-config-inline-head {
  margin-bottom: 14px;
}

.ant-job-config-section-head h3,
.ant-job-config-inline-head h3 {
  margin: 0;
  color: #0f172a;
  font-size: 16px;
}

.ant-job-config-inline-head {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: center;
}

.ant-job-config-inline-head p {
  margin: 4px 0 0;
  color: #64748b;
  font-size: 13px;
}

.ant-job-config-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 2px 16px;
}

.ant-kafka-fields-head {
  display: flex;
  justify-content: space-between;
  gap: 16px;
  align-items: center;
  margin: 16px 0 12px;
}

.ant-kafka-fields-head h4 {
  margin: 0;
  color: #0f172a;
  font-size: 14px;
}

.ant-kafka-fields-head p {
  margin: 4px 0 0;
  color: #64748b;
  font-size: 12px;
}

.ant-kafka-fields-list {
  display: grid;
  gap: 10px;
}

.ant-kafka-field-row {
  display: grid;
  grid-template-columns: minmax(120px, 1fr) minmax(110px, 0.8fr) auto auto minmax(140px, 1fr) auto;
  gap: 8px;
  align-items: center;
}

.ant-config-number {
  width: 100%;
}

.ant-config-date {
  width: 100%;
}

.ant-cdc-alert {
  margin-bottom: 14px;
}

.ant-lakehouse-autocomplete {
  width: 100%;
}

.ant-incremental-list {
  display: grid;
  gap: 12px;
}

.ant-incremental-row {
  display: grid;
  grid-template-columns: 86px minmax(0, 1fr) auto;
  gap: 10px;
  align-items: center;
}

.ant-incremental-where {
  color: #64748b;
  font-family: "SFMono-Regular", Consolas, "Liberation Mono", monospace;
  font-size: 12px;
}

.ant-incremental-logic,
.ant-incremental-field {
  width: 100%;
}

.ant-job-config-footer {
  position: sticky;
  bottom: 0;
  margin: 0 -4px -4px;
  padding: 14px 4px 4px;
  background: linear-gradient(180deg, rgba(255, 255, 255, 0.82), #fff 42%);
}

@media (max-width: 720px) {
  .ant-job-config-grid,
  .ant-incremental-row,
  .ant-kafka-field-row {
    grid-template-columns: 1fr;
  }
}
</style>
