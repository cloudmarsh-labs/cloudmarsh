<template>
  <div class="cdc-yaml-create">
    <div v-if="showBack" class="cdc-yaml-create-head">
      <a-button type="link" class="cdc-yaml-back" @click="$emit('back')">{{ backLabel || '重新选择任务类型' }}</a-button>
      <a-tag color="blue">{{ sourceTypeLabel }} → {{ targetTypeLabel }}</a-tag>
    </div>

    <a-form class="cdc-yaml-form" :model="form" layout="vertical">
      <section id="job-config-cdc-basic" class="cdc-yaml-section">
        <div class="cdc-yaml-grid">
          <a-form-item
            class="cdc-yaml-wide"
            data-cdc-field="name"
            :help="errorFor('name')"
            label="任务名"
            required
            :validate-status="errorFor('name') ? 'error' : undefined"
          >
            <a-input v-model:value="form.name" placeholder="例如：orders-cdc" />
          </a-form-item>
          <a-form-item
            class="cdc-yaml-wide"
            data-cdc-field="executionEngine"
            label="执行引擎"
            required
          >
            <a-select
              v-model:value="form.executionEngine"
              :disabled="executionEngineDisabled"
              :options="executionEngineOptions"
              @change="$emit('execution-engine-change')"
            />
          </a-form-item>
        </div>
      </section>

      <section id="job-config-cdc-source" class="cdc-yaml-section cdc-yaml-section--source">
        <div class="cdc-yaml-section-head">
          <div class="cdc-yaml-section-title">
            <h3>同步源</h3>
            <span class="cdc-yaml-section-desc">{{ sourceSummary }}</span>
          </div>
        </div>
        <div class="cdc-yaml-grid">
          <a-form-item
            data-cdc-field="sourceId"
            :help="errorFor('sourceId')"
            label="同步源"
            required
            :validate-status="errorFor('sourceId') ? 'error' : undefined"
          >
            <a-select
              v-model:value="form.sourceId"
              :disabled="readOnlyMapping"
              :options="sourceOptions"
              :filter-option="filterSelectOption"
              placeholder="请选择 CDC 数据源"
              show-search
              @change="$emit('source-change')"
            />
          </a-form-item>
          <a-form-item
            data-cdc-field="sourceDatabase"
            :help="errorFor('sourceDatabase')"
            label="源库"
            required
            :validate-status="errorFor('sourceDatabase') ? 'error' : undefined"
          >
            <a-select
              v-model:value="form.sourceDatabase"
              :disabled="readOnlyMapping"
              :options="sourceDatabaseOptions"
              :filter-option="filterSelectOption"
              placeholder="请选择源库"
              show-search
              @change="$emit('source-database-change')"
            />
          </a-form-item>
          <a-form-item
            class="cdc-yaml-wide"
            data-cdc-field="captureScope"
            :help="errorFor('captureScope')"
            label="同步范围"
            required
            :validate-status="errorFor('captureScope') ? 'error' : undefined"
          >
            <a-segmented
              v-model:value="form.captureScope"
              block
              :disabled="readOnlyMapping"
              :options="captureScopeOptions"
              @change="$emit('scope-change')"
            />
          </a-form-item>
          <a-form-item
            v-if="form.captureScope === 'table'"
            data-cdc-field="sourceTableIds"
            :help="errorFor('sourceTableIds')"
            :label="`源${sourceEntityLabel}`"
            required
            :validate-status="errorFor('sourceTableIds') ? 'error' : undefined"
          >
            <a-select
              v-model:value="form.sourceTableIds"
              :disabled="!form.sourceDatabase || readOnlyMapping"
              :loading="tableLoading"
              :max-count="sourceMaxCount"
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
        <p v-if="isPostgres" class="cdc-yaml-hint">
          PostgreSQL CDC 仅支持单表同步，并从初始快照开始；不支持整库、多表、binlog 位点和 server-id 配置。
        </p>
      </section>

      <section id="job-config-cdc-target" class="cdc-yaml-section cdc-yaml-section--target">
        <div class="cdc-yaml-section-head">
          <div class="cdc-yaml-section-title">
            <h3>同步目标</h3>
            <span class="cdc-yaml-section-desc">{{ targetSummary }}</span>
          </div>
        </div>
        <p class="cdc-yaml-hint">
          同步模式固定为 CDC 常驻{{ isLakehouseTarget ? '' : '；文档结构跟随源端变更' }}。
        </p>
        <a-alert
          v-if="lakehouseUnavailable"
          class="cdc-yaml-inline-alert"
          message="当前没有可用的平台湖仓 Catalog，请先完成湖仓配置后再创建 CDC 任务。"
          show-icon
          type="warning"
        />
        <div class="cdc-yaml-grid">
          <a-form-item
            data-cdc-field="targetSourceId"
            :help="errorFor('targetSourceId')"
            label="同步目标"
            required
            :validate-status="errorFor('targetSourceId') ? 'error' : undefined"
          >
            <a-select
              v-model:value="form.targetSourceId"
              :disabled="readOnlyMapping"
              :options="targetOptions"
              :filter-option="filterSelectOption"
              placeholder="请选择同步目标"
              show-search
              @change="$emit('target-change')"
            />
          </a-form-item>
          <a-form-item
            v-if="isLakehouseTarget"
            data-cdc-field="targetCatalog"
            :help="errorFor('targetCatalog')"
            label="目标 Catalog"
            required
            :validate-status="errorFor('targetCatalog') ? 'error' : undefined"
          >
            <a-input v-model:value="form.targetCatalog" :disabled="readOnlyMapping" :placeholder="targetCatalogPlaceholder" />
          </a-form-item>
          <a-form-item
            data-cdc-field="targetDatabase"
            :help="errorFor('targetDatabase')"
            label="目标库"
            required
            :validate-status="errorFor('targetDatabase') ? 'error' : undefined"
          >
            <a-input
              v-if="isLakehouseTarget"
              v-model:value="form.targetDatabase"
              :disabled="readOnlyMapping"
              :placeholder="targetDatabasePlaceholder"
            />
            <a-select
              v-else
              v-model:value="form.targetDatabase"
              :disabled="readOnlyMapping"
              :options="targetDatabaseOptions"
              :filter-option="filterSelectOption"
              placeholder="请选择目标库"
              show-search
            />
          </a-form-item>
          <a-form-item
            data-cdc-field="routeMode"
            :help="errorFor('routeMode')"
            :label="`${targetEntityLabel}路由`"
            :validate-status="errorFor('routeMode') ? 'error' : undefined"
          >
            <a-select
              v-if="isLakehouseTarget"
              v-model:value="form.routeMode"
              :disabled="readOnlyMapping || form.captureScope === 'database' || form.sourceTableIds.length > 1"
              :options="routeOptions"
            />
            <a-input v-else :value="targetRouteLabel" disabled />
          </a-form-item>
          <a-form-item
            v-if="isSingleTable"
            data-cdc-field="targetTable"
            :help="errorFor('targetTable')"
            :label="`目标${targetEntityLabel}名`"
            :required="targetTableRequired"
            :validate-status="errorFor('targetTable') ? 'error' : undefined"
          >
            <a-input
              v-if="targetTableEditable"
              v-model:value="form.targetTable"
              :disabled="readOnlyMapping"
              placeholder="只填表名，例如 order_detail"
            />
            <a-input v-else :value="targetTableDisplay" disabled />
          </a-form-item>
        </div>

        <div
          v-if="mapping"
          class="cdc-mapping-preview"
          :class="{ 'is-invalid': !mapping.valid && !mapping.managed }"
        >
          <div class="cdc-mapping-preview-head">
            <span>最终湖仓写入位置</span>
            <code v-if="mapping.resolved">{{ mapping.fullName }}</code>
            <span v-else class="cdc-mapping-preview-muted">
              {{ mapping.managed ? '由自定义 YAML 管理' : '待填写目标库与表名' }}
            </span>
          </div>
          <p v-if="mapping.reason" class="cdc-mapping-preview-reason">{{ mapping.reason }}</p>
          <ul v-if="mapping.rows.length > 1" class="cdc-mapping-preview-list">
            <li v-for="row in mapping.rows" :key="row.sourceId || row.sourceLabel">
              <span>{{ row.sourceLabel }}</span>
              <strong>→</strong>
              <code>{{ row.fullName }}</code>
            </li>
          </ul>
        </div>
      </section>

      <section v-if="isPostgres" id="job-config-cdc-postgres" class="cdc-yaml-section">
        <div class="cdc-yaml-section-head">
          <div class="cdc-yaml-section-title">
            <h3>PostgreSQL 复制配置</h3>
            <span class="cdc-yaml-section-desc">{{ form.publicationName.trim() || '待填 Publication' }}</span>
          </div>
        </div>
        <div class="cdc-yaml-grid">
          <a-form-item
            data-cdc-field="slotName"
            :help="errorFor('slotName') || '留空由平台按任务稳定分配；最多 59 个字符，为自动追加的 _0 等后缀预留空间。'"
            label="复制槽"
            :validate-status="errorFor('slotName') ? 'error' : undefined"
          >
            <a-input v-model:value="form.slotName" :disabled="readOnlyMapping" placeholder="留空自动稳定分配" />
          </a-form-item>
          <a-form-item
            data-cdc-field="publicationName"
            :help="errorFor('publicationName')"
            label="Publication"
            required
            :validate-status="errorFor('publicationName') ? 'error' : undefined"
          >
            <a-input v-model:value="form.publicationName" :disabled="readOnlyMapping" placeholder="例如 orders_publication" />
          </a-form-item>
        </div>
      </section>

      <Collapse v-model:activeKey="advancedActiveKeys" class="cdc-yaml-collapse">
        <CollapsePanel v-if="isLakehouseTarget && !sqlEngine" key="target-advanced" :force-render="true">
          <template #header>
            <div class="cdc-yaml-collapse-head">
              <span class="cdc-yaml-collapse-title">表结构与版本</span>
              <span class="cdc-yaml-collapse-summary">{{ targetAdvancedSummary }}</span>
            </div>
          </template>
          <div class="cdc-yaml-grid">
            <a-form-item data-cdc-field="schemaEvolution" label="表结构变更处理">
              <a-select v-model:value="form.schemaEvolution" :options="schemaEvolutionOptions" />
            </a-form-item>
            <a-form-item data-cdc-field="icebergFormatVersion" label="Iceberg 版本">
              <a-select v-model:value="form.icebergFormatVersion" :options="icebergVersionOptions" />
            </a-form-item>
          </div>
        </CollapsePanel>

        <CollapsePanel
          v-if="isLakehouseTarget && !sqlEngine && form.captureScope !== 'database'"
          key="rules"
          :force-render="true"
        >
          <template #header>
            <div class="cdc-yaml-collapse-head">
              <span class="cdc-yaml-collapse-title">湖仓表规则</span>
              <span class="cdc-yaml-collapse-summary">{{ rulesSummary }}</span>
              <a-tag v-if="ruleErrorCount" color="error">{{ ruleErrorCount }} 项需修正</a-tag>
            </div>
          </template>
          <div id="job-config-cdc-rules">
            <CdcYamlTableRules
              :errors="errors"
              :loading-table-ids="tableRuleLoadingIds"
              :primary-key-policy="primaryKeyPolicy"
              :readonly="readOnlyMapping"
              :rules="form.tableTransforms"
              :source-entity-label="sourceEntityLabel"
              :table-details="tableDetails"
              :tables="selectedTables"
              @load-table="$emit('load-table-rule', $event)"
              @update:rules="form.tableTransforms = $event"
            />
          </div>
        </CollapsePanel>

        <CollapsePanel key="runtime" :force-render="true">
          <template #header>
            <div class="cdc-yaml-collapse-head">
              <span class="cdc-yaml-collapse-title">运行参数</span>
              <span class="cdc-yaml-collapse-summary">{{ runtimeSummary }}</span>
              <a-tag :color="runtimeTag.color">{{ runtimeTag.text }}</a-tag>
            </div>
          </template>
          <div id="job-config-cdc-runtime" class="cdc-yaml-runtime">
            <div class="cdc-yaml-grid">
              <a-form-item
                data-cdc-field="startupMode"
                :help="errorFor('startupMode')"
                label="启动模式"
                :validate-status="errorFor('startupMode') ? 'error' : undefined"
              >
                <a-select
                  v-model:value="form.startupMode"
                  :disabled="isPostgres"
                  :options="startupModeOptions"
                />
              </a-form-item>
              <a-form-item
                data-cdc-field="upgradeMode"
                help="影响升级或重启后的状态恢复；与启动模式相互独立。"
                label="升级恢复方式"
              >
                <a-select v-model:value="form.upgradeMode" :disabled="isPostgres" :options="upgradeModeOptions" />
              </a-form-item>
              <a-form-item
                v-if="form.startupMode === 'timestamp'"
                data-cdc-field="startupTimestampMillis"
                :help="errorFor('startupTimestampMillis')"
                label="开始消费时间"
                required
                :validate-status="errorFor('startupTimestampMillis') ? 'error' : undefined"
              >
                <a-date-picker
                  v-model:value="form.startupTimestampMillis"
                  class="cdc-yaml-date"
                  show-time
                  value-format="x"
                  :placeholder="sourceType === 'mongodb' ? '选择 Change Stream 开始时间' : '选择从哪个时间点开始消费 binlog'"
                />
              </a-form-item>
              <template v-if="sourceType === 'mysql' && form.startupMode === 'specific-offset'">
                <a-form-item
                  data-cdc-field="startupOffsetFile"
                  :help="errorFor('startupOffsetFile')"
                  label="binlog 文件"
                  required
                  :validate-status="errorFor('startupOffsetFile') ? 'error' : undefined"
                >
                  <a-input v-model:value="form.startupOffsetFile" placeholder="mysql-bin.000123" />
                </a-form-item>
                <a-form-item
                  data-cdc-field="startupOffsetPos"
                  :help="errorFor('startupOffsetPos')"
                  label="binlog pos"
                  required
                  :validate-status="errorFor('startupOffsetPos') ? 'error' : undefined"
                >
                  <a-input v-model:value="form.startupOffsetPos" placeholder="456789" />
                </a-form-item>
              </template>
              <a-form-item v-if="sourceType === 'mysql'" data-cdc-field="serverId" label="server-id">
                <a-input v-model:value="form.serverId" placeholder="留空则平台自动分配，例如 5400-5499" />
              </a-form-item>
              <a-form-item v-if="sourceType === 'mysql'" data-cdc-field="serverTimeZone" label="时区">
                <a-input v-model:value="form.serverTimeZone" placeholder="Asia/Shanghai" />
              </a-form-item>
              <a-form-item v-if="!sqlEngine" data-cdc-field="checkpointInterval" label="Checkpoint 间隔">
                <a-select v-model:value="form.checkpointInterval" :options="checkpointOptions" />
              </a-form-item>
              <a-form-item data-cdc-field="parallelism" label="并行度">
                <a-input-number v-model:value="form.parallelism" class="cdc-yaml-number" :min="1" />
              </a-form-item>
              <a-form-item data-cdc-field="taskManagerReplicas" label="TaskManager 副本">
                <a-input-number v-model:value="form.taskManagerReplicas" class="cdc-yaml-number" :min="1" />
              </a-form-item>
            </div>
            <p v-if="isPostgres" class="cdc-yaml-hint">
              PostgreSQL CDC 固定使用初始快照启动和 Last State 升级恢复。
            </p>
          </div>
        </CollapsePanel>
      </Collapse>

      <slot name="after-sections" />

      <div class="cdc-yaml-footer">
        <span class="cdc-yaml-footer-hint">带 * 为必填项</span>
        <div class="cdc-yaml-footer-actions">
          <a-button type="primary" :loading="saving" @click="$emit('submit')">{{ submitLabel }}</a-button>
          <a-button @click="$emit('cancel')">取消</a-button>
        </div>
      </div>
    </a-form>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { Collapse, CollapsePanel } from 'ant-design-vue'
import CdcYamlTableRules from './CdcYamlTableRules.vue'
import type { UsableSourceTable, UsableSourceTableDetail } from './legacy-form-types'
import type { CdcYamlTableTransform } from './legacy-form-types'
import type { CdcTargetMapping } from '../utils/cdcTargetMapping'

type SelectValue = string | number

interface SelectOption {
  label: string
  value: SelectValue
  disabled?: boolean
  description?: string
  keywords?: string[]
}

type CdcEndpointType = 'lakehouse' | 'mongodb' | 'mysql' | 'postgresql' | 'unknown'
type CdcCaptureScope = 'database' | 'table'
type CdcRouteMode = 'custom' | 'custom-table' | 'database-prefix' | 'same-name'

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
  routeMode: CdcRouteMode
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
  slotName: string
  publicationName: string
  executionEngine?: 'auto' | 'sql' | 'yaml'
}

const props = defineProps<{
  backLabel?: string
  errors?: Readonly<Record<string, string>>
  executionEngineDisabled?: boolean
  executionEngineOptions?: ReadonlyArray<SelectOption>
  form: CdcYamlCreateFormModel
  lakehouseAvailable?: boolean
  mapping?: CdcTargetMapping
  primaryKeyPolicy?: 'custom' | 'source-only'
  readOnlyMapping?: boolean
  saving?: boolean
  selectedTables?: ReadonlyArray<UsableSourceTable>
  showBack?: boolean
  sourceDatabaseOptions: ReadonlyArray<SelectOption>
  sourceMaxCount?: number
  sourceOptions: ReadonlyArray<SelectOption>
  sourceType?: CdcEndpointType
  sqlEngine?: boolean
  submitLabel?: string
  tableDetails?: Readonly<Record<string, UsableSourceTableDetail>>
  tableLoading?: boolean
  tableOptions: ReadonlyArray<SelectOption>
  tableRuleLoadingIds?: ReadonlyArray<string>
  targetDatabaseOptions?: ReadonlyArray<SelectOption>
  targetCatalogPlaceholder?: string
  targetOptions: ReadonlyArray<SelectOption>
  targetType?: CdcEndpointType
}>()

defineEmits<{
  (event: 'back'): void
  (event: 'cancel'): void
  (event: 'execution-engine-change'): void
  (event: 'load-table-rule', tableId: string): void
  (event: 'scope-change'): void
  (event: 'source-change'): void
  (event: 'source-database-change'): void
  (event: 'submit'): void
  (event: 'switch-to-batch'): void
  (event: 'target-change'): void
}>()

const showBack = computed(() => props.showBack ?? true)
const selectedTables = computed(() => props.selectedTables ?? [])
const tableDetails = computed(() => props.tableDetails ?? {})
const tableRuleLoadingIds = computed(() => props.tableRuleLoadingIds ?? [])
const targetDatabaseOptions = computed(() => props.targetDatabaseOptions ?? [])
const targetCatalogPlaceholder = computed(() => props.targetCatalogPlaceholder || 'lakehouse')
const submitLabel = computed(() => props.submitLabel ?? '保存任务')
const sourceType = computed(() => props.sourceType ?? 'unknown')
const sqlEngine = computed(() => props.sqlEngine === true)
const executionEngineDisabled = computed(() => props.executionEngineDisabled === true)
const executionEngineOptions = computed<ReadonlyArray<SelectOption>>(() =>
  props.executionEngineOptions ?? [
    { label: '自动匹配', value: 'auto' },
    { label: 'CDC YAML', value: 'yaml' },
    { label: 'Flink SQL CDC', value: 'sql' },
  ],
)
const targetType = computed(() => props.targetType ?? 'lakehouse')
const isLakehouseTarget = computed(() => targetType.value === 'lakehouse')
const isPostgres = computed(() => sourceType.value === 'postgresql')
const sourceMaxCount = computed(() => props.sourceMaxCount ?? (isPostgres.value ? 1 : undefined))
const readOnlyMapping = computed(() => props.readOnlyMapping === true)
const lakehouseUnavailable = computed(() => props.lakehouseAvailable === false)
const isSingleTable = computed(
  () => props.form.captureScope === 'table' && props.form.sourceTableIds.length === 1,
)
const targetTableRequired = computed(
  () => !readOnlyMapping.value && isSingleTable.value && props.form.routeMode === 'custom-table',
)
const targetTableEditable = computed(
  () => !readOnlyMapping.value && isLakehouseTarget.value && isSingleTable.value && props.form.routeMode === 'custom-table',
)
const targetTableDisplay = computed(() => {
  if (props.mapping?.managed) {
    return props.mapping.resolved ? props.mapping.targetTable : '由自定义 YAML 管理'
  }
  if (isSingleTable.value && props.mapping?.targetTable) return props.mapping.targetTable
  if (props.form.captureScope !== 'table' || props.form.sourceTableIds.length > 1) {
    return '按源表同名，不支持自定义'
  }
  return props.form.targetTable
})
const sourceEntityLabel = computed(() => sourceType.value === 'mongodb' ? '集合' : '表')
const targetEntityLabel = computed(() => targetType.value === 'mongodb' ? '集合' : '表')
const sourceTypeLabel = computed(() => endpointTypeLabel(sourceType.value))
const targetTypeLabel = computed(() => endpointTypeLabel(targetType.value))
const targetDatabasePlaceholder = computed(() => {
  if (sourceType.value === 'mongodb') return '例如：mongodb_sync_events'
  return '例如：ods'
})
const targetRouteLabel = computed(() => {
  if (props.form.captureScope === 'database') return '整库同名同步'
  if (props.form.sourceTableIds.length > 1) return `源${sourceEntityLabel.value}同名同步`
  return `写入指定${targetEntityLabel.value}`
})
const mapping = computed(() => props.mapping)

const routeOptions = computed(() => {
  const options: SelectOption[] = [
    { label: '源库与对象同名', value: 'same-name' },
    { label: '目标对象加源库前缀', value: 'database-prefix' },
    { disabled: !isSingleTable.value, label: '自定义目标表名（单表）', value: 'custom-table' },
  ]
  if (props.form.routeMode === 'custom') {
    options.push({ disabled: true, label: '自定义 YAML（只读）', value: 'custom' })
  }
  return options
})

const captureScopeOptions = computed(() => [
  { label: '表级别', value: 'table' },
  { disabled: isPostgres.value || sqlEngine.value, label: '库级别', value: 'database' },
])

const schemaEvolutionOptions = [
  { label: '宽松兼容', value: 'lenient', keywords: ['lenient'] },
  { label: '自动同步表结构', value: 'evolve', keywords: ['evolve'] },
  { label: '尽量同步，失败不中断', value: 'try_evolve', keywords: ['try_evolve'] },
  { label: '遇到变更时报错', value: 'exception', keywords: ['exception'] },
  { label: '忽略表结构变更', value: 'ignore', keywords: ['ignore'] },
]

const icebergVersionOptions = [{ label: 'Iceberg v2', value: '2' }]

const mysqlStartupModeOptions = [
  { label: '全量快照后继续 CDC', value: 'initial' },
  { label: '从最早可用 binlog 开始', value: 'earliest-offset' },
  { label: '从最新位点开始', value: 'latest-offset' },
  { label: '从指定 binlog offset 开始', value: 'specific-offset' },
  { label: '从时间点开始', value: 'timestamp' },
]

const mongoStartupModeOptions = [
  { label: '全量快照后继续 CDC', value: 'initial' },
  { label: '从最新 Change Stream 开始', value: 'latest-offset' },
  { label: '从时间点开始', value: 'timestamp' },
]

const postgresStartupModeOptions = [
  { label: '初始快照后持续同步（PostgreSQL 固定）', value: 'initial' },
]

const startupModeOptions = computed(() => {
  if (isPostgres.value) return postgresStartupModeOptions
  return sourceType.value === 'mongodb' ? mongoStartupModeOptions : mysqlStartupModeOptions
})

const checkpointOptions = [
  { label: '30 秒', value: '30s' },
  { label: '60 秒', value: '60s' },
  { label: '5 分钟', value: '5min' },
]

const upgradeModeOptions = computed(() => isPostgres.value
  ? [{ label: 'Last State（PostgreSQL 固定）', value: 'last-state' }]
  : [
      { label: 'Savepoint', value: 'savepoint' },
      { label: 'Last State', value: 'last-state' },
      { label: 'Stateless', value: 'stateless' },
    ])

const advancedActiveKeys = ref<Array<string | number>>([])

function optionLabel(options: ReadonlyArray<SelectOption>, value: unknown, fallback = '') {
  const match = options.find((option) => String(option.value) === String(value))
  return match ? String(match.label) : fallback
}

const ruleErrorCount = computed(
  () => Object.keys(props.errors ?? {}).filter((field) => field.startsWith('table:')).length
)

const sourceSummary = computed(() => {
  const database = props.form.sourceDatabase.trim() || '未选库'
  const scope = props.form.captureScope === 'database'
    ? '整库'
    : `${props.form.sourceTableIds.length || 0} 个${sourceEntityLabel.value}`
  return `${sourceTypeLabel.value} · ${database} · ${scope}`
})

const targetSummary = computed(() => {
  const database = props.form.targetDatabase.trim() || '未选库'
  const prefix = isLakehouseTarget.value
    ? `${props.form.targetCatalog.trim() || 'lakehouse'}.`
    : ''
  return `${targetTypeLabel.value} · ${prefix}${database}`
})

const runtimeSummary = computed(() => {
  const startup = optionLabel(startupModeOptions.value, props.form.startupMode, props.form.startupMode)
  const upgrade = optionLabel(upgradeModeOptions.value, props.form.upgradeMode, props.form.upgradeMode)
  return `启动 ${startup} · 恢复 ${upgrade} · 并行度 ${props.form.parallelism ?? '-'} · TM ${props.form.taskManagerReplicas ?? '-'}`
})

const runtimeTag = computed(() => {
  if (isPostgres.value) return { color: 'blue', text: '固定配置' }
  if (props.form.startupMode === 'timestamp' || props.form.startupMode === 'specific-offset') {
    return { color: 'warning', text: '指定起点' }
  }
  if (props.form.startupMode === 'initial') return { color: 'green', text: '初始快照' }
  return { color: 'blue', text: '位点启动' }
})

const configuredRuleCount = computed(() =>
  props.form.tableTransforms.filter((rule) => {
    const hasPrimary = rule.primaryKeys !== undefined
    const hasPartition =
      Boolean(rule.partitionKeys?.some((field) => String(field ?? '').trim())) ||
      Boolean(rule.partitionExpressions?.some((item) => String(item.expression ?? '').trim()))
    const hasFilter = Boolean(String(rule.filter ?? '').trim())
    return hasPrimary || hasPartition || hasFilter
  }).length
)

const rulesSummary = computed(() => {
  if (!selectedTables.value.length) return `选择源${sourceEntityLabel.value}后可配置`
  const base = `${selectedTables.value.length} 个${sourceEntityLabel.value}`
  return configuredRuleCount.value
    ? `${base} · ${configuredRuleCount.value} 个已自定义`
    : `${base} · 默认规则`
})

const targetAdvancedSummary = computed(() => {
  const evolution = optionLabel(schemaEvolutionOptions, props.form.schemaEvolution, props.form.schemaEvolution)
  return `${evolution} · Iceberg v${props.form.icebergFormatVersion ?? '2'}`
})

const runtimeErrorFields = new Set([
  'startupMode',
  'upgradeMode',
  'startupTimestampMillis',
  'startupOffsetFile',
  'startupOffsetPos',
  'serverId',
  'serverTimeZone',
  'checkpointInterval',
  'parallelism',
  'taskManagerReplicas',
])

function sectionForErrorField(field: string) {
  if (field.startsWith('table:')) return 'rules'
  if (field === 'publicationName' || field === 'slotName') return 'postgres'
  if (runtimeErrorFields.has(field)) return 'runtime'
  if (
    field === 'targetSourceId' ||
    field === 'targetCatalog' ||
    field === 'targetDatabase' ||
    field === 'routeMode' ||
    field === 'targetTable'
  ) {
    return 'target'
  }
  if (field === 'schemaEvolution' || field === 'icebergFormatVersion') return 'targetAdvanced'
  return 'basic'
}

function escapeSelectorValue(value: string) {
  if (typeof CSS !== 'undefined' && typeof CSS.escape === 'function') {
    return CSS.escape(value)
  }
  return value.replace(/["\\]/g, '\\$&')
}

watch(
  () => props.errors,
  async (errors) => {
    const fields = Object.keys(errors ?? {})
    if (!fields.length) return
    const sections = new Set(fields.map(sectionForErrorField))
    if (
      sections.has('targetAdvanced') ||
      sections.has('rules') ||
      sections.has('runtime')
    ) {
      const next = new Set(advancedActiveKeys.value)
      if (sections.has('targetAdvanced')) next.add('target-advanced')
      if (sections.has('rules')) next.add('rules')
      if (sections.has('runtime')) next.add('runtime')
      advancedActiveKeys.value = [...next]
    }
    await nextTick()
    await nextTick()
    if (typeof document === 'undefined') return
    const first = fields[0] ?? ''
    let element: Element | null = null
    if (first.startsWith('table:')) {
      const tableId = first.split(':')[1] ?? ''
      element = document.querySelector(
        `[data-cdc-table-id="${escapeSelectorValue(tableId)}"]`
      )
    } else {
      element = document.querySelector(
        `[data-cdc-field="${escapeSelectorValue(first)}"]`
      )
    }
    if (!element) return
    element.scrollIntoView({ behavior: 'smooth', block: 'center' })
    const fieldElement = element.matches('input, textarea, .ant-select-selector')
      ? element
      : element.querySelector('input:not([disabled]), textarea:not([disabled]), .ant-select-selector')
    if (fieldElement instanceof HTMLElement) {
      fieldElement.focus({ preventScroll: true })
    }
  },
  { flush: 'pre' }
)

function endpointTypeLabel(type: CdcEndpointType) {
  if (type === 'mysql') return 'MySQL'
  if (type === 'mongodb') return 'MongoDB'
  if (type === 'postgresql') return 'PostgreSQL'
  if (type === 'lakehouse') return 'Iceberg'
  return 'CDC'
}

function errorFor(field: string) {
  return props.errors?.[field] ?? ''
}

function normalizeText(value: unknown) {
  return String(value ?? '').toLocaleLowerCase()
}

function filterSelectOption(input: string, option?: SelectOption) {
  const keyword = normalizeText(input)
  const texts = [option?.label, option?.description, ...(option?.keywords ?? [])]
  return texts.some((text) => normalizeText(text).includes(keyword))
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
  gap: 12px;
  margin-bottom: 12px;
}

.cdc-yaml-back {
  padding: 0;
}

.cdc-yaml-inline-alert {
  margin-bottom: 12px;
}

.cdc-yaml-form {
  min-width: 0;
}

.cdc-yaml-form :deep(.ant-form-item) {
  margin-bottom: 12px;
}

.cdc-yaml-section {
  border-bottom: 1px solid hsl(var(--border));
  margin-bottom: 10px;
  padding-bottom: 10px;
}

.cdc-yaml-section-head {
  margin-bottom: 8px;
}

.cdc-yaml-section-title {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 8px;
  min-width: 0;
}

.cdc-yaml-section-title h3 {
  margin: 0;
  color: hsl(var(--foreground));
  font-size: 15px;
  font-weight: 600;
}

.cdc-yaml-section-desc {
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  overflow-wrap: anywhere;
}

.cdc-yaml-hint {
  margin: 0 0 8px;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  line-height: 1.5;
}

.cdc-yaml-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 6px 16px;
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
  border: 1px solid hsl(var(--border));
  border-radius: 6px;
  color: hsl(var(--muted-foreground));
  background: hsl(var(--muted) / 0.4);
}

.cdc-yaml-scope-summary strong {
  overflow: hidden;
  color: hsl(var(--foreground));
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cdc-yaml-number,
.cdc-yaml-date {
  width: 100%;
}

.cdc-mapping-preview {
  margin-top: 12px;
  padding: 10px 12px;
  border: 1px solid hsl(var(--primary) / 0.35);
  border-radius: 6px;
  background: hsl(var(--primary) / 0.06);
}

.cdc-mapping-preview.is-invalid {
  border-color: hsl(var(--destructive) / 0.4);
  background: hsl(var(--destructive) / 0.08);
}

.cdc-mapping-preview-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 10px;
  color: hsl(var(--foreground));
  font-size: 13px;
}

.cdc-mapping-preview-head code {
  padding: 2px 8px;
  border: 1px solid hsl(var(--border));
  border-radius: 4px;
  background: hsl(var(--card));
  color: hsl(var(--foreground));
  font-size: 12px;
  overflow-wrap: anywhere;
}

.cdc-mapping-preview-muted {
  color: hsl(var(--muted-foreground));
}

.cdc-mapping-preview-reason {
  margin: 8px 0 0;
  color: hsl(var(--warning));
  font-size: 12px;
}

.cdc-mapping-preview.is-invalid .cdc-mapping-preview-reason {
  color: hsl(var(--destructive));
}

.cdc-mapping-preview-list {
  display: grid;
  gap: 6px;
  margin: 8px 0 0;
  padding: 0;
  list-style: none;
  color: hsl(var(--muted-foreground));
  font-size: 12px;
}

.cdc-mapping-preview-list li {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  align-items: center;
}

.cdc-mapping-preview-list code {
  color: hsl(var(--foreground));
}

.cdc-yaml-collapse {
  margin-bottom: 10px;
}

.cdc-yaml-collapse :deep(.ant-collapse-header) {
  padding: 8px 12px !important;
  align-items: center !important;
}

.cdc-yaml-collapse :deep(.ant-collapse-content-box) {
  padding: 10px 12px !important;
}

.cdc-yaml-collapse-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
  min-width: 0;
}

.cdc-yaml-collapse-title {
  color: hsl(var(--foreground));
  font-size: 14px;
  font-weight: 600;
}

.cdc-yaml-collapse-summary {
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  overflow-wrap: anywhere;
}

.cdc-yaml-runtime > .cdc-yaml-hint {
  margin-top: 8px;
  margin-bottom: 0;
}

.cdc-yaml-create .cdc-yaml-form > .cdc-yaml-footer.cdc-yaml-footer {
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

.cdc-yaml-footer-hint {
  color: hsl(var(--muted-foreground));
  font-size: 12px;
}

.cdc-yaml-footer-actions {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

@media (max-width: 900px) {
  .cdc-yaml-grid {
    grid-template-columns: 1fr;
  }

  .cdc-yaml-footer-actions {
    width: 100%;
  }

  .cdc-yaml-footer-actions > :deep(*) {
    flex: 1 1 auto;
  }
}
</style>
