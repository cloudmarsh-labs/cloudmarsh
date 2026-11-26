<template>
  <div class="cdc-yaml-create">
    <div class="cdc-yaml-create-head">
      <a-button v-if="showBack" type="link" class="cdc-yaml-back" @click="$emit('back')">{{ backLabel }}</a-button>
      <span v-else />
      <a-tag color="blue">{{ sourceTypeLabel }} → {{ targetTypeLabel }}</a-tag>
    </div>

    <a-form class="cdc-yaml-form" :model="form" layout="vertical">
      <section id="job-config-cdc-basic" class="cdc-yaml-section">
        <div class="cdc-yaml-section-head">
          <h3>基础信息</h3>
        </div>
        <div class="cdc-yaml-grid">
          <a-form-item label="任务名">
            <a-input v-model:value="form.name" placeholder="mysql-collector-cdc-yaml" />
          </a-form-item>
          <a-form-item label="同步源">
            <a-select
              v-model:value="form.sourceId"
              :disabled="props.sourceLocked"
              :options="sourceOptions"
              :filter-option="filterSelectOption"
              placeholder="请选择 CDC 数据源"
              show-search
              @change="handleSourceChange"
            />
          </a-form-item>
          <a-form-item label="同步目标">
            <a-select
              v-model:value="form.targetSourceId"
              :options="targetOptions"
              :filter-option="filterSelectOption"
              placeholder="请选择同步目标"
              show-search
              @change="$emit('target-change')"
            />
          </a-form-item>
          <a-form-item class="cdc-yaml-wide" label="同步范围">
            <a-segmented
              v-model:value="form.captureScope"
              block
              :options="captureScopeOptions"
              @change="$emit('scope-change')"
            />
          </a-form-item>
          <a-form-item label="源库">
            <a-select
              v-model:value="form.sourceDatabase"
              :options="sourceDatabaseOptions"
              :filter-option="filterSelectOption"
              placeholder="请选择源库"
              show-search
              @change="$emit('source-database-change')"
            />
          </a-form-item>
          <a-form-item v-if="form.captureScope === 'table'" :label="`源${sourceEntityLabel}`">
            <a-select
              v-model:value="form.sourceTableIds"
              :disabled="!form.sourceDatabase"
              :loading="tableLoading"
              :options="tableOptions"
              :filter-option="filterSelectOption"
              mode="multiple"
              :placeholder="`请选择一个或多个源${sourceEntityLabel}`"
              show-search
            />
          </a-form-item>
          <a-form-item v-else label="同步对象">
            <div class="cdc-yaml-scope-summary">
              <strong>{{ form.sourceDatabase || '未选择源库' }}</strong>
              <span>{{ tableOptions.length }} 个{{ sourceEntityLabel }}</span>
            </div>
          </a-form-item>
        </div>
      </section>

      <section id="job-config-cdc-target" class="cdc-yaml-section">
        <div class="cdc-yaml-section-head">
          <h3>目标配置</h3>
        </div>
        <div class="cdc-yaml-grid">
          <a-form-item v-if="isLakehouseTarget" label="目标 Catalog">
            <a-input v-model:value="form.targetCatalog" placeholder="lakehouse" />
          </a-form-item>
          <a-form-item label="目标库">
            <a-input v-if="isLakehouseTarget" v-model:value="form.targetDatabase" :placeholder="targetDatabasePlaceholder" />
            <a-select
              v-else
              v-model:value="form.targetDatabase"
              :options="targetDatabaseOptions"
              :filter-option="filterSelectOption"
              placeholder="请选择目标库"
              show-search
            />
          </a-form-item>
          <a-form-item v-if="form.captureScope === 'table' && form.sourceTableIds.length === 1" :label="`目标${targetEntityLabel}`">
            <a-input v-model:value="form.targetTable" :placeholder="targetType === 'mongodb' ? 'app_events' : 'collector'" />
          </a-form-item>
          <a-form-item :label="`${targetEntityLabel}路由`">
            <a-select
              v-if="isLakehouseTarget"
              v-model:value="form.routeMode"
              :options="routeOptions"
              :disabled="form.captureScope === 'database' || form.sourceTableIds.length > 1"
            />
            <a-input v-else :value="targetRouteLabel" disabled />
          </a-form-item>
          <a-form-item label="同步模式">
            <a-input value="CDC YAML" disabled />
          </a-form-item>
          <a-form-item v-if="isLakehouseTarget" label="表结构变更处理">
            <a-select v-model:value="form.schemaEvolution" :options="schemaEvolutionOptions" />
          </a-form-item>
          <a-form-item v-else label="文档结构">
            <a-input value="跟随源端变更" disabled />
          </a-form-item>
          <a-form-item v-if="isLakehouseTarget" label="Iceberg 版本">
            <a-select v-model:value="form.icebergFormatVersion" :options="icebergVersionOptions" />
          </a-form-item>
        </div>
      </section>

      <section v-if="isLakehouseTarget && form.captureScope !== 'database'" id="job-config-cdc-rules" class="cdc-yaml-section">
        <div class="cdc-yaml-section-head">
          <h3>湖仓表规则</h3>
        </div>
        <CdcYamlTableRules
          :tables="selectedTables"
          :rules="form.tableTransforms"
          :table-details="tableDetails"
          :loading-table-ids="tableRuleLoadingIds"
          :source-entity-label="sourceEntityLabel"
          @update:rules="form.tableTransforms = $event"
          @load-table="$emit('load-table-rule', $event)"
        />
      </section>

      <section id="job-config-cdc-runtime" class="cdc-yaml-section">
        <div class="cdc-yaml-section-head">
          <h3>运行参数</h3>
        </div>
        <div class="cdc-yaml-grid">
          <a-form-item label="启动模式">
            <a-select v-model:value="form.startupMode" :options="startupModeOptions" />
          </a-form-item>
          <a-form-item label="运行模式">
            <a-select
              v-model:value="form.upgradeMode"
              :options="upgradeModeOptions"
            />
          </a-form-item>
          <a-form-item v-if="form.startupMode === 'timestamp'" label="开始消费时间">
            <a-date-picker
              v-model:value="form.startupTimestampMillis"
              class="cdc-yaml-date"
              show-time
              value-format="x"
              :placeholder="sourceType === 'mongodb' ? '选择 Change Stream 开始时间' : '选择从哪个时间点开始消费 binlog'"
            />
          </a-form-item>
          <template v-if="sourceType === 'mysql' && form.startupMode === 'specific-offset'">
            <a-form-item label="binlog 文件">
              <a-input v-model:value="form.startupOffsetFile" placeholder="mysql-bin.000123" />
            </a-form-item>
            <a-form-item label="binlog pos">
              <a-input v-model:value="form.startupOffsetPos" placeholder="456789" />
            </a-form-item>
          </template>
          <a-form-item v-if="sourceType === 'mysql'" label="server-id">
            <a-input v-model:value="form.serverId" placeholder="留空则平台自动分配，例如 5400-5499" />
          </a-form-item>
          <a-form-item v-if="sourceType === 'mysql'" label="时区">
            <a-input v-model:value="form.serverTimeZone" placeholder="Asia/Shanghai" />
          </a-form-item>
          <a-form-item label="Checkpoint 间隔">
            <a-select v-model:value="form.checkpointInterval" :options="checkpointOptions" />
          </a-form-item>
          <a-form-item label="并行度">
            <a-input-number v-model:value="form.parallelism" class="cdc-yaml-number" :min="1" />
          </a-form-item>
          <a-form-item label="TaskManager 副本">
            <a-input-number v-model:value="form.taskManagerReplicas" class="cdc-yaml-number" :min="1" />
          </a-form-item>
        </div>
      </section>

      <slot name="after-sections" />

      <div class="cdc-yaml-footer">
        <a-space>
          <a-button type="primary" :loading="saving" @click="$emit('submit')">{{ submitLabel }}</a-button>
          <a-button @click="$emit('cancel')">取消</a-button>
        </a-space>
      </div>
    </a-form>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import CdcYamlTableRules from './CdcYamlTableRules.vue'
import type { UsableSourceTable, UsableSourceTableDetail } from './legacy-form-types'
import type { CdcYamlTableTransform } from './legacy-form-types'

type SelectValue = string | number

interface SelectOption {
  label: string
  value: SelectValue
  disabled?: boolean
  description?: string
  keywords?: string[]
}

type CdcEndpointType = 'mysql' | 'mongodb' | 'lakehouse' | 'unknown'
type CdcCaptureScope = 'table' | 'database'

interface CdcYamlCreateFormModel {
  name: string
  sourceId: string
  targetSourceId: string
  captureScope: CdcCaptureScope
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
  upgradeMode: 'savepoint' | 'last-state' | 'stateless'
  checkpointInterval: '30s' | '60s' | '5min'
  parallelism: number
  taskManagerReplicas: number
  tableTransforms: CdcYamlTableTransform[]
}

const props = defineProps<{
  form: CdcYamlCreateFormModel
  sourceOptions: ReadonlyArray<SelectOption>
  targetOptions: ReadonlyArray<SelectOption>
  sourceDatabaseOptions: ReadonlyArray<SelectOption>
  targetDatabaseOptions?: ReadonlyArray<SelectOption>
  tableOptions: ReadonlyArray<SelectOption>
  sourceType?: CdcEndpointType
  targetType?: CdcEndpointType
  tableLoading?: boolean
  selectedTables?: ReadonlyArray<UsableSourceTable>
  tableDetails?: Readonly<Record<string, UsableSourceTableDetail>>
  tableRuleLoadingIds?: ReadonlyArray<string>
  saving?: boolean
  showBack?: boolean
  backLabel?: string
  sourceLocked?: boolean
  submitLabel?: string
}>()

const showBack = props.showBack ?? true
const selectedTables = computed(() => props.selectedTables ?? [])
const tableDetails = computed(() => props.tableDetails ?? {})
const tableRuleLoadingIds = computed(() => props.tableRuleLoadingIds ?? [])
const targetDatabaseOptions = computed(() => props.targetDatabaseOptions ?? [])
const backLabel = props.backLabel ?? '重新选择任务类型'
const submitLabel = props.submitLabel ?? '保存任务'
const sourceType = computed(() => props.sourceType ?? 'unknown')
const targetType = computed(() => props.targetType ?? 'lakehouse')
const isLakehouseTarget = computed(() => targetType.value === 'lakehouse')
const sourceEntityLabel = computed(() => sourceType.value === 'mongodb' ? '集合' : '表')
const targetEntityLabel = computed(() => targetType.value === 'mongodb' ? '集合' : '表')
const sourceTypeLabel = computed(() => endpointTypeLabel(sourceType.value))
const targetTypeLabel = computed(() => endpointTypeLabel(targetType.value))
const targetDatabasePlaceholder = computed(() => sourceType.value === 'mongodb' ? 'mongodb_sync_events' : 'mysql_sync_sample')
const targetRouteLabel = computed(() => {
  if (props.form.captureScope === 'database') return '整库同名同步'
  if (props.form.sourceTableIds.length > 1) return `源${sourceEntityLabel.value}同名同步`
  return `写入指定${targetEntityLabel.value}`
})

const emit = defineEmits<{
  (event: 'back'): void
  (event: 'cancel'): void
  (event: 'submit'): void
  (event: 'source-change'): void
  (event: 'source-database-change'): void
  (event: 'target-change'): void
  (event: 'scope-change'): void
  (event: 'load-table-rule', tableId: string): void
}>()

const routeOptions = [
  { label: '源库与对象同名', value: 'same-name' },
  { label: '目标对象加源库前缀', value: 'database-prefix' },
  { label: '自定义 YAML 路由', value: 'custom' }
]

const captureScopeOptions = [
  { label: '表级别', value: 'table' },
  { label: '库级别', value: 'database' }
]

const schemaEvolutionOptions = [
  { label: '宽松兼容', value: 'lenient', keywords: ['lenient'] },
  { label: '自动同步表结构', value: 'evolve', keywords: ['evolve'] },
  { label: '尽量同步，失败不中断', value: 'try_evolve', keywords: ['try_evolve'] },
  { label: '遇到变更时报错', value: 'exception', keywords: ['exception'] },
  { label: '忽略表结构变更', value: 'ignore', keywords: ['ignore'] }
]

const icebergVersionOptions = [{ label: 'Iceberg v2', value: '2' }]

const mysqlStartupModeOptions = [
  { label: '全量快照后继续 CDC', value: 'initial' },
  { label: '从最早可用 binlog 开始', value: 'earliest-offset' },
  { label: '从最新位点开始', value: 'latest-offset' },
  { label: '从指定 binlog offset 开始', value: 'specific-offset' },
  { label: '从时间点开始', value: 'timestamp' }
]

const mongoStartupModeOptions = [
  { label: '全量快照后继续 CDC', value: 'initial' },
  { label: '从最新 Change Stream 开始', value: 'latest-offset' },
  { label: '从时间点开始', value: 'timestamp' }
]

const startupModeOptions = computed(() =>
  sourceType.value === 'mongodb' ? mongoStartupModeOptions : mysqlStartupModeOptions
)

const checkpointOptions = [
  { label: '30 秒', value: '30s' },
  { label: '60 秒', value: '60s' },
  { label: '5 分钟', value: '5min' }
]

const upgradeModeOptions = [
  { label: 'Savepoint', value: 'savepoint' },
  { label: 'Last State', value: 'last-state' },
  { label: 'Stateless', value: 'stateless' }
]

function normalizeText(value: unknown) {
  return String(value ?? '').toLocaleLowerCase()
}

function filterSelectOption(input: string, option?: SelectOption) {
  const keyword = normalizeText(input)
  const texts = [option?.label, option?.description, ...(option?.keywords ?? [])]
  return texts.some((text) => normalizeText(text).includes(keyword))
}

function handleSourceChange() {
  props.form.sourceDatabase = ''
  props.form.sourceTableId = ''
  props.form.sourceTableIds = []
  emit('source-change')
}

function endpointTypeLabel(type: CdcEndpointType) {
  if (type === 'mysql') return 'MySQL'
  if (type === 'mongodb') return 'MongoDB'
  if (type === 'lakehouse') return 'Iceberg'
  return 'CDC'
}

</script>

<style scoped>
.cdc-yaml-create {
  min-width: 0;
}

.cdc-yaml-create-head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 14px;
}

.cdc-yaml-back {
  padding: 0;
}

.cdc-yaml-form {
  min-width: 0;
}

.cdc-yaml-section {
  border-bottom: 1px solid #e2e8f0;
  margin-bottom: 18px;
  padding-bottom: 18px;
}

.cdc-yaml-section-head {
  margin-bottom: 14px;
}

.cdc-yaml-section-head h3 {
  margin: 0;
  color: #0f172a;
  font-size: 16px;
}

.cdc-yaml-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px 16px;
}

.cdc-yaml-wide {
  grid-column: 1 / -1;
}

.cdc-yaml-scope-summary {
  min-height: 32px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 4px 11px;
  border: 1px solid #d9d9d9;
  border-radius: 6px;
  color: #475569;
  background: #fafafa;
}

.cdc-yaml-scope-summary strong {
  overflow: hidden;
  color: #0f172a;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cdc-yaml-number {
  width: 100%;
}

.cdc-yaml-date {
  width: 100%;
}

.cdc-yaml-switch-row {
  min-height: 32px;
  display: inline-flex;
  align-items: center;
  gap: 10px;
  color: #475569;
}

.cdc-yaml-expression-list {
  grid-column: 1 / -1;
  display: grid;
  gap: 10px;
}

.cdc-yaml-expression-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  color: #334155;
  font-size: 14px;
}

.cdc-yaml-expression-row {
  display: grid;
  grid-template-columns: minmax(140px, 0.35fr) minmax(260px, 1fr) auto;
  gap: 10px;
  align-items: start;
}

.cdc-yaml-footer {
  display: flex;
  justify-content: flex-start;
}

@media (max-width: 1100px) {
  .cdc-yaml-grid {
    grid-template-columns: 1fr;
  }

  .cdc-yaml-expression-row {
    grid-template-columns: 1fr;
  }
}
</style>
