<script lang="ts" setup>
import { computed, onBeforeUnmount, reactive, ref, watch } from 'vue';

import { Button } from 'ant-design-vue';

import { api } from '#/lakehouse-api';

interface SqlTable {
  catalog: string;
  database: string;
  table: string;
}

interface SqlJoin {
  table: SqlTable;
  type: 'LEFT' | 'INNER';
  left: number;
  leftKey: string;
  rightKey: string;
}

interface SqlColumn {
  source: number;
  field: string;
  alias: string;
}

interface FieldState {
  fields: string[];
  loading: boolean;
  error: string;
  loaded: boolean;
  seq: number;
}

interface SelectOption {
  label: string;
  value: string;
}

const props = withDefaults(
  defineProps<{
    main: SqlTable;
    tables?: SqlTable[];
    joins?: SqlJoin[];
    columns?: SqlColumn[];
  }>(),
  {
    tables: () => [],
    joins: () => [],
    columns: () => [],
  },
);

const emit = defineEmits<{
  (event: 'update:joins', value: SqlJoin[]): void;
  (event: 'update:columns', value: SqlColumn[]): void;
}>();

const SEP = '\u0000';
const MAIN_DEBOUNCE_MS = 200;

const joinsModel = ref<SqlJoin[]>(cloneJoins(props.joins));
const columnsModel = ref<SqlColumn[]>(cloneColumns(props.columns));
const fieldStates = reactive<Record<string, FieldState>>({});
const pendingRequests = new Map<string, Promise<string[]>>();

let mainDebounceTimer: ReturnType<typeof setTimeout> | undefined;
let autoColumnsSignature = '';
const loadedJoinKeys = new Set<string>();

const joinTypeOptions = [
  { label: '左连接', value: 'LEFT' },
  { label: '内连接', value: 'INNER' },
];

function cloneTable(table?: Partial<SqlTable> | null): SqlTable {
  return {
    catalog: String(table?.catalog ?? ''),
    database: String(table?.database ?? ''),
    table: String(table?.table ?? ''),
  };
}

function cloneJoin(join: Partial<SqlJoin>): SqlJoin {
  return {
    table: cloneTable(join.table),
    type: join.type === 'INNER' ? 'INNER' : 'LEFT',
    left: Number.isInteger(join.left) ? Number(join.left) : 0,
    leftKey: String(join.leftKey ?? ''),
    rightKey: String(join.rightKey ?? ''),
  };
}

function cloneJoins(value?: SqlJoin[] | null): SqlJoin[] {
  return (value ?? []).map((join) => cloneJoin(join));
}

function cloneColumn(column: Partial<SqlColumn>): SqlColumn {
  return {
    source: Number.isInteger(column.source) ? Number(column.source) : 0,
    field: String(column.field ?? ''),
    alias: String(column.alias ?? ''),
  };
}

function cloneColumns(value?: SqlColumn[] | null): SqlColumn[] {
  return (value ?? []).map((column) => cloneColumn(column));
}

function tableKey(table?: Partial<SqlTable> | null): string {
  if (!table) return '';
  const catalog = String(table.catalog ?? '').trim();
  const database = String(table.database ?? '').trim();
  const tableName = String(table.table ?? '').trim();
  if (!catalog || !database || !tableName) return '';
  return `${catalog}${SEP}${database}${SEP}${tableName}`;
}

function isCompleteTable(table?: Partial<SqlTable> | null): boolean {
  return Boolean(tableKey(table));
}

function tableLabel(table?: Partial<SqlTable> | null): string {
  if (!table) return '';
  const database = String(table.database ?? '').trim();
  const tableName = String(table.table ?? '').trim();
  if (!database || !tableName) return tableName || database;
  return `${database}.${tableName}`;
}

function normalizeTable(table: Partial<SqlTable>): SqlTable {
  return {
    catalog: String(table.catalog ?? '').trim(),
    database: String(table.database ?? '').trim(),
    table: String(table.table ?? '').trim(),
  };
}

function columnValue(column: Partial<SqlColumn>): string {
  return `${column.source ?? 0}${SEP}${String(column.field ?? '')}`;
}

function parseColumnValue(value: string): { source: number; field: string } | null {
  const separator = value.indexOf(SEP);
  if (separator < 0) return null;
  const source = Number(value.slice(0, separator));
  const field = value.slice(separator + 1);
  if (!Number.isInteger(source) || source < 0 || !field) return null;
  return { source, field };
}

function sourceTable(source: number): SqlTable | null {
  if (source === 0) {
    return isCompleteTable(props.main) ? props.main : null;
  }
  const join = joinsModel.value[source - 1];
  return join && isCompleteTable(join.table) ? join.table : null;
}

function sourceTableLabel(source: number): string {
  const table = sourceTable(source);
  return table ? tableLabel(table) : '';
}

function ensureFieldState(key: string): FieldState {
  if (!fieldStates[key]) {
    fieldStates[key] = {
      fields: [],
      loading: false,
      error: '',
      loaded: false,
      seq: 0,
    };
  }
  return fieldStates[key]!;
}

function fieldsFor(table?: Partial<SqlTable> | null): string[] {
  const key = tableKey(table);
  if (!key) return [];
  return fieldStates[key]?.fields ?? [];
}

function isLoadingFields(table?: Partial<SqlTable> | null): boolean {
  const key = tableKey(table);
  if (!key) return false;
  return Boolean(fieldStates[key]?.loading);
}

async function fetchFields(table: SqlTable, force = false): Promise<string[]> {
  const normalized = normalizeTable(table);
  const key = tableKey(normalized);
  if (!key) return [];
  const state = ensureFieldState(key);
  if (!force && state.loaded) return state.fields;
  const pending = pendingRequests.get(key);
  if (pending) return pending;

  state.loading = true;
  state.error = '';
  const seq = ++state.seq;
  let request!: Promise<string[]>;
  request = (async () => {
    try {
      const result = await api.getLakehouseTableStructure(
        normalized.catalog,
        normalized.database,
        normalized.table,
      );
      const fields = Array.isArray(result?.fields)
        ? result.fields
            .map((field) => String(field?.name ?? '').trim())
            .filter(Boolean)
        : [];
      if (state.seq === seq) {
        state.fields = fields;
        state.loaded = true;
        state.error = '';
      }
      return fields;
    } catch (cause) {
      const message = cause instanceof Error ? cause.message : String(cause ?? '');
      if (state.seq === seq) {
        state.error = message;
      }
      throw cause instanceof Error ? cause : new Error(message || '获取表字段失败');
    } finally {
      if (pendingRequests.get(key) === request) pendingRequests.delete(key);
      if (state.seq === seq) state.loading = false;
    }
  })();
  pendingRequests.set(key, request);
  return request;
}

function filterOption(input: string, option?: unknown): boolean {
  const keyword = String(input ?? '').trim().toLowerCase();
  if (!keyword) return true;
  if (Array.isArray(option)) {
    return option.some((item) => filterOption(input, item));
  }
  const label = String((option as { label?: unknown } | null)?.label ?? '').toLowerCase();
  return label.includes(keyword);
}

function emitJoins(next: SqlJoin[]) {
  joinsModel.value = next;
  emit('update:joins', cloneJoins(next));
}

function emitColumns(next: SqlColumn[]) {
  columnsModel.value = next;
  emit('update:columns', cloneColumns(next));
}

function emitBoth(nextJoins: SqlJoin[], nextColumns: SqlColumn[]) {
  joinsModel.value = nextJoins;
  columnsModel.value = nextColumns;
  emit('update:joins', cloneJoins(nextJoins));
  emit('update:columns', cloneColumns(nextColumns));
}

const joinTableOptions = computed<SelectOption[]>(() => {
  const catalog = String(props.main?.catalog ?? '').trim();
  const seen = new Set<string>();
  const options: SelectOption[] = [];
  for (const raw of props.tables ?? []) {
    const table = normalizeTable(raw);
    if (!table.catalog || !table.database || !table.table) continue;
    if (catalog && table.catalog !== catalog) continue;
    const value = tableKey(table);
    if (!value || seen.has(value)) continue;
    seen.add(value);
    options.push({ label: tableLabel(table), value });
  }
  for (const join of joinsModel.value) {
    const value = tableKey(join.table);
    if (!value || seen.has(value)) continue;
    seen.add(value);
    options.push({ label: tableLabel(join.table), value });
  }
  return options;
});

function leftOptions(index: number): SelectOption[] {
  const options: SelectOption[] = [];
  const seen = new Set<string>();
  for (let source = 0; source <= index; source += 1) {
    const table = sourceTable(source);
    if (!table) continue;
    for (const field of fieldsFor(table)) {
      const value = `${source}${SEP}${field}`;
      if (seen.has(value)) continue;
      seen.add(value);
      options.push({ label: `${tableLabel(table)}.${field}`, value });
    }
  }
  const current = joinsModel.value[index];
  if (current?.leftKey) {
    const value = `${current.left}${SEP}${current.leftKey}`;
    if (!seen.has(value)) {
      const label = sourceTableLabel(current.left);
      options.unshift({
        label: label ? `${label}.${current.leftKey}` : current.leftKey,
        value,
      });
    }
  }
  return options;
}

function rightOptions(index: number): SelectOption[] {
  const join = joinsModel.value[index];
  const options = fieldsFor(join?.table).map((field) => ({ label: field, value: field }));
  const current = join?.rightKey;
  if (current && !options.some((option) => option.value === current)) {
    options.push({ label: current, value: current });
  }
  return options;
}

const columnOptions = computed<SelectOption[]>(() => {
  const options: SelectOption[] = [];
  const seen = new Set<string>();
  const sourceCount = joinsModel.value.length + 1;
  for (let source = 0; source < sourceCount; source += 1) {
    const table = sourceTable(source);
    if (!table) continue;
    for (const field of fieldsFor(table)) {
      const value = `${source}${SEP}${field}`;
      if (seen.has(value)) continue;
      seen.add(value);
      options.push({ label: `${tableLabel(table)}.${field}`, value });
    }
  }
  return options;
});

const selectedColumnValues = computed(() =>
  columnsModel.value.map((column) => columnValue(column)),
);

function effectiveAlias(column: Pick<SqlColumn, 'alias' | 'field'>): string {
  return String(column.alias ?? '').trim() || String(column.field ?? '').trim();
}

const aliasCounts = computed(() => {
  const counts = new Map<string, number>();
  for (const column of columnsModel.value) {
    const alias = effectiveAlias(column);
    if (!alias) continue;
    counts.set(alias, (counts.get(alias) ?? 0) + 1);
  }
  return counts;
});

function aliasConflict(column: Pick<SqlColumn, 'alias' | 'field'>): boolean {
  const alias = effectiveAlias(column);
  return Boolean(alias) && (aliasCounts.value.get(alias) ?? 0) > 1;
}

function columnLabel(column: Pick<SqlColumn, 'source' | 'field'>): string {
  const label = sourceTableLabel(column.source);
  return label ? `${label}.${column.field}` : column.field;
}

function addJoin() {
  const next = [
    ...joinsModel.value,
    {
      table: { catalog: String(props.main?.catalog ?? ''), database: '', table: '' },
      type: 'LEFT' as const,
      left: 0,
      leftKey: '',
      rightKey: '',
    },
  ];
  emitJoins(next);
}

function handleJoinTableChange(index: number, value: unknown) {
  const tableKeyValue = String(value ?? '');
  const selected = (props.tables ?? []).find(
    (item) => tableKey(normalizeTable(item)) === tableKeyValue,
  );
  if (!selected) return;
  const join = joinsModel.value[index];
  if (!join) return;
  const previousKey = tableKey(join.table);
  const nextTable = normalizeTable(selected);
  if (previousKey === tableKey(nextTable)) return;
  const next = joinsModel.value.map((item, itemIndex) =>
    itemIndex === index ? { ...cloneJoin(item), table: nextTable, rightKey: '' } : cloneJoin(item),
  );
  if (previousKey) {
    const removedSource = index + 1;
    const nextColumns = columnsModel.value
      .filter((column) => column.source !== removedSource)
      .map((column) => cloneColumn(column));
    if (nextColumns.length !== columnsModel.value.length) {
      emitBoth(next, nextColumns);
      return;
    }
  }
  emitJoins(next);
}

function handleJoinTypeChange(index: number, value: unknown) {
  const type: 'LEFT' | 'INNER' = value === 'INNER' ? 'INNER' : 'LEFT';
  const next = joinsModel.value.map((item, itemIndex) =>
    itemIndex === index ? { ...cloneJoin(item), type } : cloneJoin(item),
  );
  emitJoins(next);
}

function handleLeftChange(index: number, value: unknown) {
  const encoded = String(value ?? '');
  const separator = encoded.indexOf(SEP);
  if (separator < 0) return;
  const left = Number(encoded.slice(0, separator));
  const leftKey = encoded.slice(separator + 1);
  if (!Number.isInteger(left) || left < 0 || left > index || !leftKey) return;
  const next = joinsModel.value.map((item, itemIndex) =>
    itemIndex === index ? { ...cloneJoin(item), left, leftKey } : cloneJoin(item),
  );
  emitJoins(next);
}

function handleRightKeyChange(index: number, value: unknown) {
  const rightKey = String(value ?? '');
  const next = joinsModel.value.map((item, itemIndex) =>
    itemIndex === index ? { ...cloneJoin(item), rightKey } : cloneJoin(item),
  );
  emitJoins(next);
}

function removeJoin(index: number) {
  const current = joinsModel.value[index];
  if (!current) return;
  const removedSource = index + 1;
  const nextJoins = joinsModel.value
    .filter((_, itemIndex) => itemIndex !== index)
    .map((item) => {
      const join = cloneJoin(item);
      if (join.left === removedSource) {
        join.left = 0;
        join.leftKey = '';
      } else if (join.left > removedSource) {
        join.left -= 1;
      }
      return join;
    });
  const nextColumns = columnsModel.value
    .filter((column) => column.source !== removedSource)
    .map((column) => {
      const next = cloneColumn(column);
      if (next.source > removedSource) next.source -= 1;
      return next;
    });
  autoColumnsSignature = '';
  emitBoth(nextJoins, nextColumns);
}

function setColumns(next: SqlColumn[]) {
  emitColumns(next);
}

function handleColumnsSelection(value: unknown) {
  const selectedValues = Array.isArray(value)
    ? value.map((item) => String(item ?? ''))
    : [];
  const selectedSet = new Set(selectedValues);
  const kept = columnsModel.value
    .filter((column) => selectedSet.has(columnValue(column)))
    .map((column) => cloneColumn(column));
  const existing = new Set(kept.map((column) => columnValue(column)));
  const added: SqlColumn[] = [];
  for (const raw of selectedValues) {
    if (existing.has(raw)) continue;
    const parsed = parseColumnValue(raw);
    if (!parsed) continue;
    existing.add(raw);
    added.push({ source: parsed.source, field: parsed.field, alias: parsed.field });
  }
  setColumns([...kept, ...added]);
}

function handleAliasChange(index: number, value: unknown) {
  const alias = String(value ?? '');
  const next = columnsModel.value.map((column, columnIndex) =>
    columnIndex === index ? { ...cloneColumn(column), alias } : cloneColumn(column),
  );
  autoColumnsSignature = '';
  setColumns(next);
}

function moveColumn(index: number, offset: number) {
  const target = index + offset;
  if (target < 0 || target >= columnsModel.value.length) return;
  const next = columnsModel.value.map((column) => cloneColumn(column));
  const current = next[index]!;
  next[index] = next[target]!;
  next[target] = current;
  autoColumnsSignature = '';
  setColumns(next);
}

function removeColumn(index: number) {
  if (index < 0 || index >= columnsModel.value.length) return;
  const next = columnsModel.value
    .filter((_, columnIndex) => columnIndex !== index)
    .map((column) => cloneColumn(column));
  autoColumnsSignature = '';
  setColumns(next);
}

function applyDefaultMainColumns(fields: string[]) {
  const isAutoColumns =
    columnsModel.value.length === 0 ||
    (Boolean(autoColumnsSignature) &&
      JSON.stringify(columnsModel.value) === autoColumnsSignature);
  if (!isAutoColumns) return;
  const next = fields.map((field) => ({ source: 0, field, alias: field }));
  autoColumnsSignature = JSON.stringify(next);
  emitColumns(next);
}

function syncJoinsFromProps(value?: SqlJoin[] | null) {
  const incoming = cloneJoins(value);
  if (JSON.stringify(incoming) === JSON.stringify(joinsModel.value)) return;
  joinsModel.value = incoming;
}

function syncColumnsFromProps(value?: SqlColumn[] | null) {
  const incoming = cloneColumns(value);
  if (JSON.stringify(incoming) === JSON.stringify(columnsModel.value)) return;
  autoColumnsSignature = '';
  columnsModel.value = incoming;
}

watch(
  () => props.joins,
  (value) => syncJoinsFromProps(value),
  { deep: true },
);

watch(
  () => props.columns,
  (value) => syncColumnsFromProps(value),
  { deep: true },
);

const mainKey = computed(() => tableKey(props.main));

watch(
  mainKey,
  (key) => {
    if (mainDebounceTimer) {
      clearTimeout(mainDebounceTimer);
      mainDebounceTimer = undefined;
    }
    if (!key) return;
    const table = normalizeTable(props.main);
    mainDebounceTimer = setTimeout(() => {
      mainDebounceTimer = undefined;
      if (mainKey.value !== key) return;
      void fetchFields(table, true)
        .then((fields) => {
          if (mainKey.value !== key) return;
          applyDefaultMainColumns(fields);
        })
        .catch(() => {});
    }, MAIN_DEBOUNCE_MS);
  },
  { immediate: true },
);

watch(
  () => joinsModel.value.map((join) => tableKey(join.table)),
  (keys) => {
    const keySet = new Set(keys.filter(Boolean));
    for (const key of [...loadedJoinKeys]) {
      if (!keySet.has(key)) loadedJoinKeys.delete(key);
    }
    joinsModel.value.forEach((join) => {
      const key = tableKey(join.table);
      if (!key || loadedJoinKeys.has(key)) return;
      loadedJoinKeys.add(key);
      void fetchFields(normalizeTable(join.table), true).catch(() => {});
    });
  },
  { immediate: true },
);

onBeforeUnmount(() => {
  if (mainDebounceTimer) {
    clearTimeout(mainDebounceTimer);
    mainDebounceTimer = undefined;
  }
});

async function validate(): Promise<void> {
  if (!isCompleteTable(props.main)) {
    throw new Error('请先选择完整的主表');
  }
  const mainTable = normalizeTable(props.main);
  const freshFields = new Map<string, Promise<string[]>>();

  const requestFreshFields = (table: SqlTable, label: string): Promise<string[]> => {
    const normalized = normalizeTable(table);
    const key = tableKey(normalized);
    let pending = freshFields.get(key);
    if (!pending) {
      pending = fetchFields(normalized, true);
      freshFields.set(key, pending);
    }
    return pending.catch((cause) => {
      const message = cause instanceof Error ? cause.message : String(cause ?? '');
      throw new Error(`获取${label}字段失败${message ? `：${message}` : ''}`);
    });
  };

  const mainFields = await requestFreshFields(mainTable, '主表');

  for (let index = 0; index < joinsModel.value.length; index += 1) {
    const join = joinsModel.value[index]!;
    const label = `第 ${index + 1} 个关联表`;
    if (!isCompleteTable(join.table)) {
      throw new Error(`${label}未选择数据表`);
    }
    if (normalizeTable(join.table).catalog !== mainTable.catalog) {
      throw new Error(`${label}必须与主表属于同一个 Catalog`);
    }
    if (join.type !== 'LEFT' && join.type !== 'INNER') {
      throw new Error(`${label}的连接类型无效`);
    }
    if (!join.rightKey) {
      throw new Error(`${label}未选择右表关联字段`);
    }
    const rightFields = await requestFreshFields(join.table, `${label}右表`);
    if (!rightFields.includes(join.rightKey)) {
      throw new Error(`${label}右表字段 "${join.rightKey}" 不存在`);
    }
    if (!Number.isInteger(join.left) || join.left < 0 || join.left > index) {
      throw new Error(`${label}左侧关联表索引无效`);
    }
    if (!join.leftKey) {
      throw new Error(`${label}未选择左侧关联字段`);
    }
    const leftTable = join.left === 0
      ? mainTable
      : normalizeTable(joinsModel.value[join.left - 1]!.table);
    const leftFields = join.left === 0
      ? mainFields
      : await requestFreshFields(leftTable, `${label}左侧表`);
    if (!leftFields.includes(join.leftKey)) {
      throw new Error(`${label}左侧字段 "${join.leftKey}" 不存在`);
    }
  }

  for (let index = 0; index < columnsModel.value.length; index += 1) {
    const column = columnsModel.value[index]!;
    const label = `第 ${index + 1} 个输出列`;
    if (
      !Number.isInteger(column.source) ||
      column.source < 0 ||
      column.source > joinsModel.value.length
    ) {
      throw new Error(`${label}引用的表索引无效`);
    }
    const field = String(column.field ?? '').trim();
    if (!field) {
      throw new Error(`${label}未选择字段`);
    }
    const table = column.source === 0
      ? mainTable
      : normalizeTable(joinsModel.value[column.source - 1]!.table);
    const fields = column.source === 0
      ? mainFields
      : await requestFreshFields(table, `第 ${column.source} 个关联表`);
    if (!fields.includes(field)) {
      throw new Error(`${label}字段 "${field}" 不存在`);
    }
  }

  for (const [alias, count] of aliasCounts.value) {
    if (count > 1) {
      throw new Error(`输出列别名冲突："${alias}"`);
    }
  }
}

defineExpose({ validate });
</script>

<template>
  <div class="sql-join-fields">
    <div class="sql-join-toolbar">
      <Button size="small" @click="addJoin">添加关联表</Button>
    </div>

    <div v-if="joinsModel.length" class="sql-join-list">
      <div
        v-for="(join, index) in joinsModel"
        :key="index"
        class="sql-join-row"
      >
        <a-select
          class="sql-join-table"
          :filter-option="filterOption"
          :loading="isLoadingFields(join.table)"
          :options="joinTableOptions"
          :value="tableKey(join.table) || undefined"
          aria-label="关联表"
          placeholder="库.表"
          show-search
          @update:value="handleJoinTableChange(index, $event)"
        />
        <a-select
          class="sql-join-type"
          :options="joinTypeOptions"
          :value="join.type"
          aria-label="连接类型"
          @update:value="handleJoinTypeChange(index, $event)"
        />
        <a-select
          class="sql-join-left"
          :filter-option="filterOption"
          :options="leftOptions(index)"
          :value="join.leftKey ? `${join.left}${SEP}${join.leftKey}` : undefined"
          aria-label="左侧表字段"
          placeholder="左侧表.字段"
          show-search
          @update:value="handleLeftChange(index, $event)"
        />
        <span class="sql-join-eq">=</span>
        <a-select
          class="sql-join-right"
          :filter-option="filterOption"
          :loading="isLoadingFields(join.table)"
          :options="rightOptions(index)"
          :value="join.rightKey || undefined"
          aria-label="右表字段"
          placeholder="右表字段"
          show-search
          @update:value="handleRightKeyChange(index, $event)"
        />
        <Button
          danger
          size="small"
          type="text"
          @click="removeJoin(index)"
        >
          移除
        </Button>
      </div>
    </div>

    <div class="sql-join-columns">
      <a-select
        class="sql-join-column-select"
        :filter-option="filterOption"
        mode="multiple"
        :options="columnOptions"
        :value="selectedColumnValues"
        aria-label="输出列"
        placeholder="选择输出列"
        show-search
        @update:value="handleColumnsSelection"
      />
      <div v-if="columnsModel.length" class="sql-join-column-list">
        <div
          v-for="(column, index) in columnsModel"
          :key="`${columnValue(column)}-${index}`"
          class="sql-join-column-row"
        >
          <span class="sql-join-column-field" :title="columnLabel(column)">
            {{ columnLabel(column) }}
          </span>
          <a-input
            class="sql-join-column-alias"
            :status="aliasConflict(column) ? 'error' : undefined"
            :value="column.alias"
            aria-label="输出列别名"
            placeholder="别名"
            @update:value="handleAliasChange(index, $event)"
          />
          <Button
            :disabled="index === 0"
            size="small"
            type="text"
            @click="moveColumn(index, -1)"
          >
            上移
          </Button>
          <Button
            :disabled="index === columnsModel.length - 1"
            size="small"
            type="text"
            @click="moveColumn(index, 1)"
          >
            下移
          </Button>
          <Button
            danger
            size="small"
            type="text"
            @click="removeColumn(index)"
          >
            移除
          </Button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.sql-join-fields {
  display: grid;
  gap: 10px;
  margin-bottom: 16px;
}

.sql-join-toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
}

.sql-join-list {
  display: grid;
  gap: 8px;
}

.sql-join-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.sql-join-table {
  width: 210px;
  max-width: 100%;
}

.sql-join-type {
  width: 96px;
}

.sql-join-left,
.sql-join-right {
  width: 190px;
  max-width: 100%;
}

.sql-join-eq {
  color: hsl(var(--muted-foreground));
  font-size: 13px;
}

.sql-join-columns {
  display: grid;
  gap: 8px;
}

.sql-join-column-select {
  width: 100%;
}

.sql-join-column-list {
  display: grid;
  gap: 6px;
}

.sql-join-column-row {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px;
}

.sql-join-column-field {
  flex: 1 1 180px;
  min-width: 0;
  overflow: hidden;
  color: hsl(var(--foreground));
  font-size: 13px;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.sql-join-column-alias {
  width: 160px;
  max-width: 100%;
}

@media (max-width: 720px) {
  .sql-join-table,
  .sql-join-type,
  .sql-join-left,
  .sql-join-right,
  .sql-join-column-alias {
    width: 100%;
  }
}
</style>
