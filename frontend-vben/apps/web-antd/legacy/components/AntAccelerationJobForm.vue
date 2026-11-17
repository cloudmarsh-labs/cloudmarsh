<template>
  <a-form
    ref="formRef"
    class="ant-acceleration-job-form"
    :model="form"
    layout="vertical"
    @finish="submitForm"
    @finishFailed="$emit('submit-failed')"
  >
    <div v-if="showBack" class="ant-acceleration-job-head">
      <a-button type="link" class="ant-acceleration-job-back" @click="$emit('back')">重新选择任务类型</a-button>
      <a-tag color="gold">数据加速任务</a-tag>
    </div>

    <section id="job-config-accel-basic" class="ant-acceleration-job-section">
      <div class="ant-acceleration-job-section-head">
        <h3>基础配置</h3>
      </div>

      <div class="ant-acceleration-job-grid">
        <a-form-item label="任务名" name="name" :rules="requiredRule('请输入任务名')">
          <a-input v-model:value="form.name" placeholder="orders-acceleration" />
        </a-form-item>

        <a-form-item label="湖仓 Catalog" name="sourceCatalog" :rules="requiredRule('请输入湖仓 Catalog')">
          <a-auto-complete
            v-model:value="form.sourceCatalog"
            :filter-option="filterAutoCompleteOption"
            :not-found-content="lakehouseNoOptionsText"
            :options="sourceLakehouseOptions.catalogs"
            placeholder="lakehouse"
          />
        </a-form-item>

        <a-form-item label="湖仓库" name="sourceDatabase" :rules="requiredRule('请选择湖仓库')">
          <a-auto-complete
            v-model:value="form.sourceDatabase"
            :disabled="!form.sourceCatalog.trim()"
            :filter-option="filterAutoCompleteOption"
            :not-found-content="lakehouseNoOptionsText"
            :options="sourceLakehouseOptions.databases"
            placeholder="选择或输入湖仓库"
          />
        </a-form-item>

        <a-form-item label="湖仓表" name="sourceTable" :rules="requiredRule('请选择湖仓表')">
          <a-auto-complete
            v-model:value="form.sourceTable"
            :disabled="!form.sourceCatalog.trim() || !form.sourceDatabase.trim()"
            :filter-option="filterAutoCompleteOption"
            :not-found-content="lakehouseNoOptionsText"
            :options="sourceLakehouseOptions.tables"
            placeholder="选择或输入湖仓表"
          />
        </a-form-item>

        <a-form-item label="ClickHouse 集群" name="targetSourceId" :rules="requiredRule('请选择 ClickHouse 集群')">
          <a-select
            v-model:value="form.targetSourceId"
            :filter-option="filterSelectOption"
            :options="targetOptions"
            placeholder="请选择 ClickHouse 数据源"
            show-search
          />
        </a-form-item>

        <a-form-item label="并行度" :name="['resources', 'parallelism']" :rules="requiredRule('请输入并行度')">
          <a-input-number v-model:value="form.resources.parallelism" class="ant-acceleration-job-number" :min="1" />
        </a-form-item>

        <a-form-item label="TaskManager 副本" :name="['resources', 'taskManagerReplicas']" :rules="requiredRule('请输入 TaskManager 副本数')">
          <a-input-number v-model:value="form.resources.taskManagerReplicas" class="ant-acceleration-job-number" :min="1" />
        </a-form-item>
      </div>
    </section>

    <section id="job-config-accel-mode" class="ant-acceleration-job-section">
      <div class="ant-acceleration-job-section-head">
        <h3>同步策略</h3>
      </div>

      <a-form-item label="同步方式">
        <a-segmented
          v-model:value="form.transferMode"
          block
          :options="transferModeOptions"
        />
      </a-form-item>

      <div v-if="form.transferMode === 'incremental'" class="ant-acceleration-job-grid">
        <a-form-item
          label="增量判断字段（有序）"
          name="cursorFields"
          :rules="requiredRule('请选择至少一个增量字段')"
        >
          <a-select
            v-model:value="form.cursorFields"
            mode="multiple"
            :filter-option="filterSelectOption"
            :loading="tableStructureLoading"
            :options="fieldOptions"
            placeholder="选择一个或一组字段"
            show-search
          />
        </a-form-item>
      </div>

      <div class="ant-acceleration-job-inherited">
        <div class="ant-acceleration-job-inherited-head">
          <strong>目标表结构</strong>
          <a-tag color="green">自动继承湖仓</a-tag>
        </div>
        <div class="ant-acceleration-job-inherited-grid">
          <div>
            <span>字段结构</span>
            <strong>字段名、类型与可空性保持一致</strong>
          </div>
          <div>
            <span>唯一键 / 主键</span>
            <strong>{{ inheritedKeySummary }}</strong>
          </div>
          <div>
            <span>分区规则</span>
            <strong>{{ inheritedPartitionSummary }}</strong>
          </div>
        </div>
      </div>

      <div class="ant-acceleration-job-strategy-summary">
        <div>
          <span>读取</span>
          <strong>{{ readStrategySummary }}</strong>
        </div>
        <div>
          <span>写入</span>
          <strong>{{ writeStrategySummary }}</strong>
        </div>
        <div>
          <span>分区</span>
          <strong>{{ partitionStrategySummary }}</strong>
        </div>
      </div>
    </section>

    <div class="ant-acceleration-job-footer">
      <a-space>
        <a-button type="primary" html-type="button" :loading="saving" @click="submitForm">{{ submitLabel }}</a-button>
        <a-button html-type="button" @click="$emit('cancel')">取消</a-button>
      </a-space>
    </div>
  </a-form>
</template>

<script setup lang="ts">
// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import { computed, ref, watch } from 'vue'
import type { ResourceSpec } from '../types/domain'
import type { LakehouseFieldOptions } from '../utils/lakehouseCatalog'

interface SelectOption {
  label: string
  value: string
  disabled?: boolean
  keywords?: string[]
  isPrimaryKey?: boolean
  isPartitionKey?: boolean
}

type AccelerationTransferMode = 'full' | 'incremental'

interface AccelerationJobFormModel {
  name: string
  sourceCatalog: string
  sourceDatabase: string
  sourceTable: string
  targetSourceId: string
  resources: ResourceSpec
  transferMode: AccelerationTransferMode
  cursorFields: string[]
}

interface FormExpose {
  validate: () => Promise<unknown>
}

const props = withDefaults(defineProps<{
  form: AccelerationJobFormModel
  targetOptions: ReadonlyArray<SelectOption>
  sourceLakehouseOptions?: LakehouseFieldOptions
  fieldOptions?: ReadonlyArray<SelectOption>
  inheritedPartitionFields?: ReadonlyArray<string>
  lakehouseCatalogLoading?: boolean
  lakehouseCatalogError?: string
  tableStructureLoading?: boolean
  showBack?: boolean
  saving?: boolean
  submitLabel?: string
}>(), {
  sourceLakehouseOptions: () => ({ catalogs: [], databases: [], tables: [] }),
  fieldOptions: () => [],
  inheritedPartitionFields: () => [],
  lakehouseCatalogLoading: false,
  lakehouseCatalogError: '',
  tableStructureLoading: false,
  showBack: false,
  saving: false,
  submitLabel: '保存任务'
})

const emit = defineEmits<{
  (event: 'submit'): void
  (event: 'submit-failed'): void
  (event: 'back'): void
  (event: 'cancel'): void
}>()

const formRef = ref<FormExpose | null>(null)

const transferModeOptions = [
  { label: '全量覆盖', value: 'full' },
  { label: '字段增量', value: 'incremental' }
]

const lakehouseNoOptionsText = computed(() => {
  if (props.lakehouseCatalogLoading) return '正在加载湖仓元数据...'
  if (props.lakehouseCatalogError) return props.lakehouseCatalogError
  return '暂无匹配项，可直接输入'
})

const readStrategySummary = computed(() => {
  if (props.form.transferMode === 'full') return '整表读取'
  return props.form.cursorFields.length > 0 ? props.form.cursorFields.join(' + ') : '待选择'
})

const writeStrategySummary = computed(() => {
  if (props.form.transferMode === 'full') return '覆盖写入'
  return inheritedKeys.value.length > 0 ? `按 ${inheritedKeys.value.join(' + ')} 合并` : '按湖仓表定义写入'
})

const partitionStrategySummary = computed(() => {
  return inheritedPartitions.value.length > 0 ? inheritedPartitions.value.join(' + ') : '跟随湖仓：不分区'
})

const inheritedKeys = computed(() =>
  props.fieldOptions.filter((option) => option.isPrimaryKey).map((option) => option.value)
)

const inheritedPartitions = computed(() =>
  props.inheritedPartitionFields.length > 0
    ? [...props.inheritedPartitionFields]
    : props.fieldOptions.filter((option) => option.isPartitionKey).map((option) => option.value)
)

const inheritedKeySummary = computed(() =>
  inheritedKeys.value.length > 0 ? inheritedKeys.value.join(' + ') : '湖仓未定义'
)

const inheritedPartitionSummary = computed(() =>
  inheritedPartitions.value.length > 0 ? inheritedPartitions.value.join(' + ') : '湖仓未分区'
)

watch(
  () => props.fieldOptions.map((option) => `${option.value}:${option.isPrimaryKey ? 1 : 0}:${option.isPartitionKey ? 1 : 0}`).join('|'),
  () => syncMockFieldDefaults(),
  { immediate: true }
)

function requiredRule(message: string) {
  return [{ required: true, message, trigger: ['blur', 'change'] }]
}

function filterSelectOption(input: string, option?: SelectOption) {
  const keyword = input.trim().toLowerCase()
  if (!keyword) return true
  return [option?.label, option?.value, ...(option?.keywords ?? [])]
    .filter(Boolean)
    .some((value) => String(value).toLowerCase().includes(keyword))
}

function filterAutoCompleteOption(input: string, option?: SelectOption) {
  return filterSelectOption(input, option)
}

function syncMockFieldDefaults() {
  if (props.tableStructureLoading || props.fieldOptions.length === 0) return

  const available = new Set(props.fieldOptions.filter((option) => !option.disabled).map((option) => option.value))
  props.form.cursorFields = props.form.cursorFields.filter((field) => available.has(field))

  const selectable = props.fieldOptions.filter((option) => !option.disabled)
  const partitionKeys = selectable.filter((option) => option.isPartitionKey).map((option) => option.value)
  const primaryKeys = selectable.filter((option) => option.isPrimaryKey).map((option) => option.value)
  const preferredCursor = selectable.find((option) => ['updated_at', 'update_at', 'timestmp'].includes(option.value.toLowerCase()))

  if (props.form.cursorFields.length === 0 && selectable.length > 0) {
    props.form.cursorFields = [preferredCursor?.value ?? partitionKeys[0] ?? primaryKeys[0] ?? selectable[0].value]
  }
}

async function submitForm() {
  try {
    await formRef.value?.validate()
    emit('submit')
  } catch {
    emit('submit-failed')
  }
}
</script>

<style scoped>
.ant-acceleration-job-form {
  display: grid;
  gap: 16px;
}

.ant-acceleration-job-head,
.ant-acceleration-job-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.ant-acceleration-job-back {
  padding-left: 0;
}

.ant-acceleration-job-section {
  padding-top: 14px;
  border-top: 1px solid #e2e8f0;
}

.ant-acceleration-job-section:first-of-type {
  padding-top: 0;
  border-top: 0;
}

.ant-acceleration-job-section-head h3 {
  margin: 0 0 12px;
  color: #0f172a;
  font-size: 14px;
}

.ant-acceleration-job-section-head-inline {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.ant-acceleration-job-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 16px;
}

.ant-acceleration-job-number {
  width: 100%;
}

.ant-acceleration-job-inherited {
  margin-top: 2px;
  border: 1px solid #dbe7df;
  border-radius: 6px;
  background: #f7fbf8;
}

.ant-acceleration-job-inherited-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 12px;
  border-bottom: 1px solid #dbe7df;
}

.ant-acceleration-job-inherited-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
}

.ant-acceleration-job-inherited-grid > div {
  min-width: 0;
  padding: 10px 12px;
}

.ant-acceleration-job-inherited-grid > div + div {
  border-left: 1px solid #dbe7df;
}

.ant-acceleration-job-inherited-grid span,
.ant-acceleration-job-inherited-grid strong {
  display: block;
  overflow-wrap: anywhere;
}

.ant-acceleration-job-inherited-grid span {
  margin-bottom: 3px;
  color: #64748b;
  font-size: 12px;
}

.ant-acceleration-job-inherited-grid strong {
  color: #0f172a;
  font-size: 13px;
}

.ant-acceleration-job-strategy-summary {
  margin-top: 12px;
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  background: #f8fafc;
}

.ant-acceleration-job-strategy-summary > div {
  min-width: 0;
  padding: 10px 12px;
}

.ant-acceleration-job-strategy-summary > div + div {
  border-left: 1px solid #e2e8f0;
}

.ant-acceleration-job-strategy-summary span,
.ant-acceleration-job-strategy-summary strong {
  display: block;
  overflow-wrap: anywhere;
}

.ant-acceleration-job-strategy-summary span {
  margin-bottom: 3px;
  color: #64748b;
  font-size: 12px;
}

.ant-acceleration-job-strategy-summary strong {
  color: #0f172a;
  font-size: 13px;
}

.ant-acceleration-job-footer {
  justify-content: flex-start;
  padding-top: 4px;
}

@media (max-width: 720px) {
  .ant-acceleration-job-grid {
    grid-template-columns: 1fr;
  }

  .ant-acceleration-job-strategy-summary {
    grid-template-columns: 1fr;
  }

  .ant-acceleration-job-inherited-grid {
    grid-template-columns: 1fr;
  }

  .ant-acceleration-job-strategy-summary > div + div,
  .ant-acceleration-job-inherited-grid > div + div {
    border-top: 1px solid #e2e8f0;
    border-left: 0;
  }
}
</style>
