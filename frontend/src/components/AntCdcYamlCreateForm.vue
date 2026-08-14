<template>
  <div class="cdc-yaml-create">
    <div class="cdc-yaml-create-head">
      <a-button v-if="showBack" type="link" class="cdc-yaml-back" @click="$emit('back')">重新选择任务类型</a-button>
      <span v-else />
      <a-tag color="blue">CDC YAML 入湖</a-tag>
    </div>

    <a-form class="cdc-yaml-form" :model="form" layout="vertical">
      <section class="cdc-yaml-section">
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
              :options="sourceOptions"
              :filter-option="filterSelectOption"
              placeholder="请选择 MySQL 数据源"
              show-search
              @change="handleSourceChange"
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
          <a-form-item label="源表">
            <a-select
              v-model:value="form.sourceTableIds"
              :disabled="!form.sourceDatabase"
              :loading="tableLoading"
              :options="tableOptions"
              :filter-option="filterSelectOption"
              mode="multiple"
              placeholder="请选择一个或多个源表"
              show-search
            />
          </a-form-item>
          <a-form-item label="同步目标">
            <a-input value="平台湖仓 lakehouse" disabled />
          </a-form-item>
        </div>
      </section>

      <section class="cdc-yaml-section">
        <div class="cdc-yaml-section-head">
          <h3>目标配置</h3>
        </div>
        <div class="cdc-yaml-grid">
          <a-form-item label="目标 Catalog">
            <a-input v-model:value="form.targetCatalog" placeholder="lakehouse" />
          </a-form-item>
          <a-form-item label="目标库">
            <a-input v-model:value="form.targetDatabase" placeholder="mysql_sync_sample" />
          </a-form-item>
          <a-form-item v-if="form.sourceTableIds.length <= 1" label="目标表">
            <a-input v-model:value="form.targetTable" placeholder="collector" />
          </a-form-item>
          <a-form-item label="表路由">
            <a-select v-model:value="form.routeMode" :options="routeOptions" :disabled="form.sourceTableIds.length > 1" />
          </a-form-item>
          <a-form-item label="同步模式">
            <a-input value="CDC YAML 入湖" disabled />
          </a-form-item>
          <a-form-item label="表结构变更处理">
            <a-select v-model:value="form.schemaEvolution" :options="schemaEvolutionOptions" />
          </a-form-item>
          <a-form-item label="Iceberg 版本">
            <a-select v-model:value="form.icebergFormatVersion" :options="icebergVersionOptions" />
          </a-form-item>
        </div>
      </section>

      <section class="cdc-yaml-section">
        <div class="cdc-yaml-section-head">
          <h3>按表入湖规则</h3>
        </div>
        <CdcYamlTableRules
          :tables="selectedTables"
          :rules="form.tableTransforms"
          :table-details="tableDetails"
          :loading-table-ids="tableRuleLoadingIds"
          @update:rules="form.tableTransforms = $event"
          @load-table="$emit('load-table-rule', $event)"
        />
      </section>

      <section class="cdc-yaml-section">
        <div class="cdc-yaml-section-head">
          <h3>运行参数</h3>
        </div>
        <div class="cdc-yaml-grid">
          <a-form-item label="启动模式">
            <a-select v-model:value="form.startupMode" :options="startupModeOptions" />
          </a-form-item>
          <a-form-item v-if="form.startupMode === 'timestamp'" label="开始消费时间">
            <a-date-picker
              v-model:value="form.startupTimestampMillis"
              class="cdc-yaml-date"
              show-time
              value-format="x"
              placeholder="选择从哪个时间点开始消费 binlog"
            />
          </a-form-item>
          <template v-if="form.startupMode === 'specific-offset'">
            <a-form-item label="binlog 文件">
              <a-input v-model:value="form.startupOffsetFile" placeholder="mysql-bin.000123" />
            </a-form-item>
            <a-form-item label="binlog pos">
              <a-input v-model:value="form.startupOffsetPos" placeholder="456789" />
            </a-form-item>
          </template>
          <a-form-item label="server-id">
            <a-input value="平台自动分配，全租户唯一" disabled />
          </a-form-item>
          <a-form-item label="时区">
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
import type { UsableSourceTable, UsableSourceTableDetail } from '../api/client'
import type { CdcYamlTableTransform } from '../types/domain'

type SelectValue = string | number

interface SelectOption {
  label: string
  value: SelectValue
  disabled?: boolean
  description?: string
  keywords?: string[]
}

interface CdcYamlCreateFormModel {
  name: string
  sourceId: string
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
  serverTimeZone: string
  checkpointInterval: '30s' | '60s' | '5min'
  parallelism: number
  taskManagerReplicas: number
  tableTransforms: CdcYamlTableTransform[]
}

const props = defineProps<{
  form: CdcYamlCreateFormModel
  sourceOptions: ReadonlyArray<SelectOption>
  sourceDatabaseOptions: ReadonlyArray<SelectOption>
  tableOptions: ReadonlyArray<SelectOption>
  tableLoading?: boolean
  selectedTables?: ReadonlyArray<UsableSourceTable>
  tableDetails?: Readonly<Record<string, UsableSourceTableDetail>>
  tableRuleLoadingIds?: ReadonlyArray<string>
  saving?: boolean
  showBack?: boolean
  submitLabel?: string
}>()

const showBack = props.showBack ?? true
const selectedTables = computed(() => props.selectedTables ?? [])
const tableDetails = computed(() => props.tableDetails ?? {})
const tableRuleLoadingIds = computed(() => props.tableRuleLoadingIds ?? [])
const submitLabel = props.submitLabel ?? '保存任务'

const emit = defineEmits<{
  (event: 'back'): void
  (event: 'cancel'): void
  (event: 'submit'): void
  (event: 'source-change'): void
  (event: 'source-database-change'): void
  (event: 'load-table-rule', tableId: string): void
}>()

const routeOptions = [
  { label: '源库源表同名入湖', value: 'same-name' },
  { label: '目标库加源库前缀', value: 'database-prefix' },
  { label: '自定义 YAML 路由', value: 'custom' }
]

const schemaEvolutionOptions = [
  { label: '宽松兼容', value: 'lenient', keywords: ['lenient'] },
  { label: '自动同步表结构', value: 'evolve', keywords: ['evolve'] },
  { label: '尽量同步，失败不中断', value: 'try_evolve', keywords: ['try_evolve'] },
  { label: '遇到变更时报错', value: 'exception', keywords: ['exception'] },
  { label: '忽略表结构变更', value: 'ignore', keywords: ['ignore'] }
]

const icebergVersionOptions = [{ label: 'Iceberg v2', value: '2' }]

const startupModeOptions = [
  { label: '全量快照后继续 CDC', value: 'initial' },
  { label: '从最早可用 binlog 开始', value: 'earliest-offset' },
  { label: '从最新位点开始', value: 'latest-offset' },
  { label: '从指定 binlog offset 开始', value: 'specific-offset' },
  { label: '从时间点开始', value: 'timestamp' }
]

const checkpointOptions = [
  { label: '30 秒', value: '30s' },
  { label: '60 秒', value: '60s' },
  { label: '5 分钟', value: '5min' }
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
