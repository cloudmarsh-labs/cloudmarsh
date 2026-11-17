<template>
  <div class="cdc-table-rules">
    <div v-if="tables.length === 0" class="cdc-table-rules-empty">
      选择源{{ sourceEntityLabel }}后可配置湖仓规则
    </div>

    <div v-else class="cdc-table-rules-list">
      <section v-for="table in tables" :key="table.id" class="cdc-table-rule">
        <button class="cdc-table-rule-head" type="button" @click="toggleTable(table.id)">
          <span class="cdc-table-rule-arrow" :class="{ expanded: expandedTableIds.includes(table.id) }">›</span>
          <span class="cdc-table-rule-title">
            <strong>{{ table.tableName }}</strong>
            <small>{{ table.databaseName }}.{{ table.tableName }}</small>
          </span>
          <span class="cdc-table-rule-summary">
            <a-tag :color="primaryKeyTagColor(table.id)">{{ primaryKeySummary(table) }}</a-tag>
            <a-tag v-if="partitionSummary(table.id)">{{ partitionSummary(table.id) }}</a-tag>
            <a-tag v-if="ruleFor(table.id).filter" color="orange">已过滤</a-tag>
          </span>
        </button>

        <div v-if="expandedTableIds.includes(table.id)" class="cdc-table-rule-body">
          <a-spin :spinning="isLoading(table.id)">
            <div class="cdc-table-rule-grid">
              <a-form-item label="唯一键策略">
                <a-segmented
                  :value="primaryKeyMode(table.id)"
                  :options="primaryKeyModeOptions"
                  @change="setPrimaryKeyMode(table.id, String($event))"
                />
              </a-form-item>
              <a-form-item v-if="primaryKeyMode(table.id) === 'custom'" label="唯一键字段">
                <a-select
                  :value="ruleFor(table.id).primaryKeys ?? []"
                  :options="partitionKeyOptions(table.id)"
                  :filter-option="filterSelectOption"
                  :loading="isLoading(table.id)"
                  mode="multiple"
                  placeholder="选择一个或多个字段"
                  show-search
                  @update:value="setPrimaryKeys(table.id, $event)"
                />
              </a-form-item>

              <a-form-item label="分区键">
                <div class="cdc-table-rule-switch">
                  <a-switch
                    :checked="partitionEnabled(table.id)"
                    @update:checked="setPartitionEnabled(table.id, $event)"
                  />
                  <span>{{ partitionEnabled(table.id) ? '已启用' : '不分区' }}</span>
                </div>
              </a-form-item>
              <a-form-item v-if="partitionEnabled(table.id)" label="分区字段">
                <a-select
                  :value="ruleFor(table.id).partitionKeys ?? []"
                  :options="partitionKeyOptions(table.id)"
                  :filter-option="filterSelectOption"
                  :loading="isLoading(table.id)"
                  mode="multiple"
                  placeholder="选择源字段或表达式输出字段"
                  show-search
                  @update:value="setPartitionKeys(table.id, $event)"
                />
              </a-form-item>

              <div v-if="partitionEnabled(table.id)" class="cdc-table-rule-expressions">
                <div class="cdc-table-rule-expressions-head">
                  <span>分区表达式</span>
                  <a-button size="small" @click="addPartitionExpression(table.id)">新增表达式</a-button>
                </div>
                <div
                  v-for="(expression, index) in ruleFor(table.id).partitionExpressions ?? []"
                  :key="`${table.id}-${index}`"
                  class="cdc-table-rule-expression"
                >
                  <a-input
                    :value="expression.field"
                    placeholder="输出字段，如 dt"
                    @update:value="updatePartitionExpression(table.id, index, 'field', $event)"
                  />
                  <a-textarea
                    :value="expression.expression"
                    :auto-size="{ minRows: 1, maxRows: 3 }"
                    placeholder="表达式，如 DATE_FORMAT(updated_at, 'yyyy-MM-dd')"
                    @update:value="updatePartitionExpression(table.id, index, 'expression', $event)"
                  />
                  <a-button danger @click="removePartitionExpression(table.id, index)">删除</a-button>
                </div>
              </div>

              <a-form-item class="cdc-table-rule-filter" label="过滤条件">
                <a-textarea
                  :value="ruleFor(table.id).filter ?? ''"
                  :auto-size="{ minRows: 2, maxRows: 4 }"
                  placeholder="留空表示不过滤，如 status <> 'DELETED'"
                  @update:value="setFilter(table.id, $event)"
                />
              </a-form-item>
            </div>
          </a-spin>
        </div>
      </section>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { UsableSourceTable, UsableSourceTableDetail } from './legacy-form-types'
import type { CdcYamlTableTransform } from './legacy-form-types'

interface SelectOption {
  label: string
  value: string
  description?: string
  keywords?: string[]
}

const props = defineProps<{
  tables: ReadonlyArray<UsableSourceTable>
  rules: ReadonlyArray<CdcYamlTableTransform>
  tableDetails: Readonly<Record<string, UsableSourceTableDetail>>
  loadingTableIds?: ReadonlyArray<string>
  sourceEntityLabel?: string
}>()

const sourceEntityLabel = computed(() => props.sourceEntityLabel ?? '表')

const emit = defineEmits<{
  (event: 'update:rules', value: CdcYamlTableTransform[]): void
  (event: 'load-table', tableId: string): void
}>()

const expandedTableIds = ref<string[]>([])
const primaryKeyModeOptions = [
  { label: '继承源主键', value: 'inherit' },
  { label: '自定义', value: 'custom' }
]

const rulesByTable = computed(() => new Map(props.rules.map((rule) => [rule.sourceTableId, rule])))

watch(
  () => props.tables.map((table) => table.id),
  (tableIds) => {
    const allowed = new Set(tableIds)
    expandedTableIds.value = expandedTableIds.value.filter((id) => allowed.has(id))
  }
)

function emptyRule(tableId: string): CdcYamlTableTransform {
  return { sourceTableId: tableId }
}

function ruleFor(tableId: string) {
  return rulesByTable.value.get(tableId) ?? emptyRule(tableId)
}

function updateRule(tableId: string, updater: (rule: CdcYamlTableTransform) => CdcYamlTableTransform) {
  const next = props.rules.filter((rule) => rule.sourceTableId !== tableId).map(cloneRule)
  const updated = updater(cloneRule(ruleFor(tableId)))
  if (hasConfiguredRule(updated)) {
    next.push(updated)
  }
  emit('update:rules', next)
}

function cloneRule(rule: CdcYamlTableTransform): CdcYamlTableTransform {
  return {
    ...rule,
    primaryKeys: rule.primaryKeys === undefined ? undefined : [...rule.primaryKeys],
    partitionKeys: rule.partitionKeys === undefined ? undefined : [...rule.partitionKeys],
    partitionExpressions: rule.partitionExpressions === undefined
      ? undefined
      : rule.partitionExpressions.map((item) => ({ ...item }))
  }
}

function hasConfiguredRule(rule: CdcYamlTableTransform) {
  return Boolean(
    rule.primaryKeys !== undefined ||
    rule.partitionKeys !== undefined ||
    rule.partitionExpressions !== undefined ||
    rule.filter
  )
}

function toggleTable(tableId: string) {
  if (expandedTableIds.value.includes(tableId)) {
    expandedTableIds.value = expandedTableIds.value.filter((id) => id !== tableId)
    return
  }
  expandedTableIds.value = [...expandedTableIds.value, tableId]
  if (!props.tableDetails[tableId]) {
    emit('load-table', tableId)
  }
}

function primaryKeyMode(tableId: string) {
  return ruleFor(tableId).primaryKeys !== undefined ? 'custom' : 'inherit'
}

function setPrimaryKeyMode(tableId: string, mode: string) {
  updateRule(tableId, (rule) => ({
    ...rule,
    primaryKeys: mode === 'custom' ? rule.primaryKeys ?? [] : undefined
  }))
}

function setPrimaryKeys(tableId: string, values: unknown) {
  const nextValues = Array.isArray(values) ? values.map(String) : []
  updateRule(tableId, (rule) => ({ ...rule, primaryKeys: nextValues }))
}

function partitionEnabled(tableId: string) {
  const rule = ruleFor(tableId)
  return rule.partitionKeys !== undefined || rule.partitionExpressions !== undefined
}

function setPartitionEnabled(tableId: string, enabled: boolean) {
  updateRule(tableId, (rule) => ({
    ...rule,
    partitionKeys: enabled ? rule.partitionKeys ?? [] : undefined,
    partitionExpressions: enabled ? rule.partitionExpressions ?? [] : undefined
  }))
}

function setPartitionKeys(tableId: string, values: unknown) {
  const nextValues = Array.isArray(values) ? values.map(String) : []
  updateRule(tableId, (rule) => ({ ...rule, partitionKeys: nextValues }))
}

function addPartitionExpression(tableId: string) {
  updateRule(tableId, (rule) => ({
    ...rule,
    partitionExpressions: [...(rule.partitionExpressions ?? []), { field: '', expression: '' }]
  }))
}

function updatePartitionExpression(
  tableId: string,
  index: number,
  key: 'field' | 'expression',
  value: string
) {
  updateRule(tableId, (rule) => {
    const expressions = (rule.partitionExpressions ?? []).map((item) => ({ ...item }))
    if (expressions[index]) {
      expressions[index][key] = value
    }
    return { ...rule, partitionExpressions: expressions }
  })
}

function removePartitionExpression(tableId: string, index: number) {
  updateRule(tableId, (rule) => ({
    ...rule,
    partitionExpressions: (rule.partitionExpressions ?? []).filter((_, itemIndex) => itemIndex !== index)
  }))
}

function setFilter(tableId: string, value: string) {
  updateRule(tableId, (rule) => ({ ...rule, filter: value }))
}

function fieldOptions(tableId: string): SelectOption[] {
  return (props.tableDetails[tableId]?.columns ?? []).map((column) => ({
    label: column.comment ? `${column.name} · ${column.comment}` : column.name,
    value: column.name,
    description: column.dataType,
    keywords: [column.name, column.dataType, column.comment ?? '']
  }))
}

function partitionKeyOptions(tableId: string): SelectOption[] {
  const options = fieldOptions(tableId)
  const seen = new Set(options.map((option) => option.value.toLowerCase()))
  for (const expression of ruleFor(tableId).partitionExpressions ?? []) {
    const field = expression.field.trim()
    if (!field || seen.has(field.toLowerCase())) continue
    seen.add(field.toLowerCase())
    options.push({
      label: `${field} · 表达式`,
      value: field,
      description: expression.expression,
      keywords: [field, expression.expression, 'partition']
    })
  }
  return options
}

function primaryKeySummary(table: UsableSourceTable) {
  const keys = ruleFor(table.id).primaryKeys ?? []
  if (keys.length) return `唯一键 ${keys.join(' + ')}`
  return table.primaryKey ? `继承主键 ${table.primaryKey}` : '继承源主键'
}

function primaryKeyTagColor(tableId: string) {
  return primaryKeyMode(tableId) === 'custom' ? 'blue' : undefined
}

function partitionSummary(tableId: string) {
  const keys = ruleFor(tableId).partitionKeys ?? []
  return keys.length ? `分区 ${keys.join(' + ')}` : ''
}

function isLoading(tableId: string) {
  return props.loadingTableIds?.includes(tableId) ?? false
}

function normalizeText(value: unknown) {
  return String(value ?? '').toLocaleLowerCase()
}

function filterSelectOption(input: string, option?: SelectOption) {
  const keyword = normalizeText(input)
  return [option?.label, option?.description, ...(option?.keywords ?? [])]
    .some((value) => normalizeText(value).includes(keyword))
}
</script>

<style scoped>
.cdc-table-rules {
  min-width: 0;
}

.cdc-table-rules-empty {
  padding: 28px 16px;
  border: 1px dashed #cbd5e1;
  border-radius: 6px;
  color: #64748b;
  text-align: center;
}

.cdc-table-rules-list {
  display: grid;
  gap: 10px;
}

.cdc-table-rule {
  overflow: hidden;
  border: 1px solid #dbe3ed;
  border-radius: 6px;
  background: #fff;
}

.cdc-table-rule-head {
  width: 100%;
  min-height: 64px;
  display: grid;
  grid-template-columns: 18px minmax(180px, 1fr) auto;
  gap: 10px;
  align-items: center;
  padding: 10px 14px;
  border: 0;
  background: #fff;
  color: #0f172a;
  cursor: pointer;
  text-align: left;
}

.cdc-table-rule-head:hover {
  background: #f8fafc;
}

.cdc-table-rule-arrow {
  color: #64748b;
  font-size: 22px;
  line-height: 1;
  transform: rotate(0deg);
  transition: transform 0.16s ease;
}

.cdc-table-rule-arrow.expanded {
  transform: rotate(90deg);
}

.cdc-table-rule-title {
  min-width: 0;
  display: grid;
  gap: 2px;
}

.cdc-table-rule-title strong,
.cdc-table-rule-title small {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.cdc-table-rule-title small {
  color: #64748b;
  font-size: 12px;
}

.cdc-table-rule-summary {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 6px;
}

.cdc-table-rule-body {
  padding: 16px 14px 6px 42px;
  border-top: 1px solid #e2e8f0;
  background: #fbfdff;
}

.cdc-table-rule-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px 16px;
}

.cdc-table-rule-switch {
  min-height: 32px;
  display: flex;
  align-items: center;
  gap: 10px;
  color: #475569;
}

.cdc-table-rule-expressions,
.cdc-table-rule-filter {
  grid-column: 1 / -1;
}

.cdc-table-rule-expressions {
  display: grid;
  gap: 10px;
  margin-bottom: 12px;
}

.cdc-table-rule-expressions-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  color: #334155;
  font-size: 14px;
}

.cdc-table-rule-expression {
  display: grid;
  grid-template-columns: minmax(140px, 0.35fr) minmax(240px, 1fr) auto;
  gap: 10px;
  align-items: start;
}

@media (max-width: 820px) {
  .cdc-table-rule-head {
    grid-template-columns: 18px minmax(0, 1fr);
  }

  .cdc-table-rule-summary {
    grid-column: 2;
    justify-content: flex-start;
  }

  .cdc-table-rule-body {
    padding-left: 14px;
  }

  .cdc-table-rule-grid,
  .cdc-table-rule-expression {
    grid-template-columns: 1fr;
  }
}
</style>
