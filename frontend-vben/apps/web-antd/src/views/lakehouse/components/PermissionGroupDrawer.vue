<script lang="ts" setup>
import { computed, reactive, ref, watch } from 'vue';

import { Button, Drawer, message } from 'ant-design-vue';

import {
  api,
  type CreatePermissionGroupPayload,
  type DataPermissionAction,
  type DataPermissionColumn,
  type PermissionGroup,
} from '#/lakehouse-api';
import { displayPermissionGroupError } from '#/views/lakehouse/utils/permissionGroupDisplay';

type ColumnMode = 'visible' | 'hidden' | 'mask';
type ActionPreset = 'read' | 'readWrite' | 'manage' | 'custom';
type PermissionColumnRow = DataPermissionColumn & {
  key: string;
  mode: ColumnMode;
  maskEnvironment: { user: string };
};
type PermissionRuleRow = {
  id: string;
  database: string;
  table: string;
  actions: DataPermissionAction[];
  actionPreset: ActionPreset;
  columns: PermissionColumnRow[];
  filter?: string;
  filterEnvironment: { user: string };
};

const props = defineProps<{
  open: boolean;
  group: PermissionGroup | null;
  tenantOptions: Array<{ id: string; name: string }>;
  defaultTenantId: string;
  catalogDatabases: Array<{ name: string; tables: string[] }>;
  catalogError: string;
  defaultTab?: 'permission' | 'columns';
}>();

const emit = defineEmits<{
  'update:open': [value: boolean];
  saved: [];
}>();

const saving = ref(false);
const editingGroupId = computed(() => props.group?.id ?? null);

const groupForm = reactive<{
  tenantId: string;
  name: string;
  description: string;
  rules: PermissionRuleRow[];
}>({
  tenantId: '',
  name: '',
  description: '',
  rules: [],
});

const permissionActionOptions = [
  { label: '查询', value: 'select' },
  { label: '写入', value: 'insert' },
  { label: '更新', value: 'update' },
  { label: '删除', value: 'delete' },
  { label: '删表', value: 'drop' },
];
const columnModeOptions = [
  { label: '可见', value: 'visible' },
  { label: '隐藏', value: 'hidden' },
  { label: '脱敏', value: 'mask' },
];
const databaseOptions = computed(() => [
  '*',
  ...props.catalogDatabases.map((database) => database.name),
]);

function createRule(): PermissionRuleRow {
  return {
    id: `${Date.now()}-${Math.random()}`,
    database: '',
    table: '',
    actions: ['select'],
    actionPreset: 'read',
    columns: [],
    filter: '',
    filterEnvironment: { user: '' },
  };
}

function actionPreset(actions: DataPermissionAction[]): ActionPreset {
  const values = new Set(actions);
  if (values.size === 1 && values.has('select')) return 'read';
  if (
    values.size === 4 &&
    ['select', 'insert', 'update', 'delete'].every((action) =>
      values.has(action as DataPermissionAction),
    )
  ) {
    return 'readWrite';
  }
  if (
    values.size === 5 &&
    ['select', 'insert', 'update', 'delete', 'drop'].every((action) =>
      values.has(action as DataPermissionAction),
    )
  ) {
    return 'manage';
  }
  return 'custom';
}

function applyActionPreset(rule: PermissionRuleRow, preset: string) {
  const next =
    preset === 'readWrite' || preset === 'manage' || preset === 'custom'
      ? preset
      : 'read';
  rule.actionPreset = next;
  if (next === 'read') rule.actions = ['select'];
  if (next === 'readWrite') rule.actions = ['select', 'insert', 'update', 'delete'];
  if (next === 'manage') rule.actions = ['select', 'insert', 'update', 'delete', 'drop'];
}

function columnMode(column: DataPermissionColumn): ColumnMode {
  if (column.allow === false) return 'hidden';
  if (column.mask?.trim()) return 'mask';
  return 'visible';
}

function normalizeColumn(column: DataPermissionColumn, index: number): PermissionColumnRow {
  return {
    ...column,
    key: `${Date.now()}-${index}-${Math.random()}`,
    mode: columnMode(column),
    maskEnvironment: { user: column.maskEnvironment?.user ?? '' },
  };
}

function initializeForm() {
  const group = props.group;
  const tenantId =
    group?.tenantId || props.defaultTenantId || props.tenantOptions[0]?.id || '';
  if (group) {
    Object.assign(groupForm, {
      tenantId,
      name: group.name,
      description: group.description,
      rules: (group.rules ?? []).map((rule) => ({
        ...rule,
        actions: [...rule.actions],
        actionPreset: actionPreset(rule.actions),
        columns: (rule.columns ?? [])
          .filter((column) => column.name?.trim())
          .map(normalizeColumn),
        filterEnvironment: { user: rule.filterEnvironment?.user ?? '' },
      })),
    });
    return;
  }
  Object.assign(groupForm, {
    tenantId,
    name: '',
    description: '',
    rules: [createRule()],
  });
}

function addRule() {
  groupForm.rules.push(createRule());
}

function removeRule(index: number) {
  groupForm.rules.splice(index, 1);
}

function addColumn(rule: PermissionRuleRow, mode: ColumnMode = 'visible') {
  rule.columns.push({
    key: `${Date.now()}-${Math.random()}`,
    name: '',
    allow: mode !== 'hidden',
    mode,
    mask: '',
    maskEnvironment: { user: '' },
  });
}

function setColumnMode(column: PermissionColumnRow, mode: string) {
  const nextMode: ColumnMode = mode === 'hidden' || mode === 'mask' ? mode : 'visible';
  column.mode = nextMode;
  column.allow = nextMode !== 'hidden';
  if (nextMode !== 'mask') {
    column.mask = '';
    column.maskEnvironment = { user: '' };
  }
}

function removeColumn(rule: PermissionRuleRow, index: number) {
  rule.columns.splice(index, 1);
}

function onRuleDatabaseChange(rule: PermissionRuleRow, database: string) {
  rule.database = database;
  if (!database) {
    rule.table = '';
    return;
  }
  if (database === '*') {
    rule.table = '*';
    return;
  }
  rule.table = '';
}

function tablesForDatabase(database: string) {
  if (!database) return [];
  if (database === '*') return ['*'];
  return [
    '*',
    ...(props.catalogDatabases.find((item) => item.name === database)?.tables ?? []),
  ];
}

function ruleFilterLabel(rule: PermissionRuleRow) {
  return rule.filter?.trim() ? '可见行范围：1' : '可见行范围';
}

function ruleColumnsLabel(rule: PermissionRuleRow) {
  return rule.columns.length ? `列权限与脱敏：${rule.columns.length}` : '列权限与脱敏';
}

function close() {
  emit('update:open', false);
}

async function submitGroup() {
  if (!groupForm.name.trim() || !groupForm.tenantId) {
    message.warning('请填写数据角色名称并选择租户');
    return;
  }
  if (
    !groupForm.rules.length ||
    groupForm.rules.some(
      (rule) => !rule.database || !rule.table || !rule.actions.length,
    )
  ) {
    message.warning('请补齐权限规则');
    return;
  }
  for (const rule of groupForm.rules) {
    const seenColumnNames = new Set<string>();
    for (const column of rule.columns) {
      const name = column.name.trim();
      if (!name) {
        message.warning('列处理必须填写非空列名');
        return;
      }
      if (seenColumnNames.has(name)) {
        message.warning(`规则 ${rule.database}.${rule.table} 中的列“${name}”不能重名`);
        return;
      }
      seenColumnNames.add(name);
      if (column.mode === 'mask' && !column.mask?.trim()) {
        message.warning(`列“${name}”选择脱敏时必须填写脱敏表达式`);
        return;
      }
    }
  }
  saving.value = true;
  try {
    const payload: CreatePermissionGroupPayload = {
      tenantId: groupForm.tenantId,
      name: groupForm.name.trim(),
      description: groupForm.description.trim(),
      rules: groupForm.rules.map((rule) => ({
        id: rule.id,
        database: rule.database,
        table: rule.table,
        actions: [...new Set(rule.actions)],
        filter: rule.filter?.trim() || undefined,
        filterEnvironment:
          rule.filter?.trim() && rule.filterEnvironment.user.trim()
            ? { user: rule.filterEnvironment.user.trim() }
            : undefined,
        columns: rule.columns.map((column) => ({
          name: column.name.trim(),
          allow: column.mode !== 'hidden',
          mask:
            column.mode === 'mask'
              ? column.mask?.trim() || undefined
              : undefined,
          maskEnvironment:
            column.mode === 'mask' && column.maskEnvironment.user.trim()
              ? { user: column.maskEnvironment.user.trim() }
              : undefined,
        })),
      })),
    };
    if (editingGroupId.value) {
      await api.updatePermissionGroup(editingGroupId.value, payload);
    } else {
      await api.createPermissionGroup(payload);
    }
    message.success('数据角色已保存');
    close();
    emit('saved');
  } catch (cause) {
    message.error(displayPermissionGroupError(cause, '数据角色保存失败'));
  } finally {
    saving.value = false;
  }
}

watch(
  () => props.open,
  (open) => {
    if (open) initializeForm();
  },
  { immediate: true },
);
</script>

<template>
  <Drawer
    :destroy-on-close="false"
    :open="open"
    :title="editingGroupId ? '编辑数据角色' : '新增数据角色'"
    :width="'min(960px, 100vw)'"
    @close="close"
  >
    <a-form layout="vertical">
      <div class="grid grid-cols-1 gap-4 md:grid-cols-2">
        <a-form-item label="数据角色名称" required>
          <a-input v-model:value="groupForm.name" placeholder="增长分析只读" />
        </a-form-item>
        <a-form-item label="所属租户" required>
          <a-select v-model:value="groupForm.tenantId" class="w-full">
            <a-select-option
              v-for="tenant in tenantOptions"
              :key="tenant.id"
              :value="tenant.id"
            >
              {{ tenant.name }}
            </a-select-option>
          </a-select>
        </a-form-item>
      </div>
      <a-form-item label="描述">
        <a-textarea
          v-model:value="groupForm.description"
          :auto-size="{ minRows: 2, maxRows: 4 }"
        />
      </a-form-item>
      <a-alert v-if="catalogError" :message="catalogError" class="mb-3" show-icon type="warning" />
      <div class="mb-3 flex items-center justify-between">
        <span class="font-medium">库表规则</span>
        <Button size="small" @click="addRule">添加规则</Button>
      </div>
      <div
        v-for="(rule, index) in groupForm.rules"
        :key="rule.id"
        class="mb-3 rounded-lg border border-border/70 p-3"
      >
        <div class="mb-2 flex items-center justify-between gap-3">
          <div class="grid min-w-0 flex-1 grid-cols-1 gap-3 md:grid-cols-2">
            <a-form-item class="mb-0" label="库">
              <a-select
                :value="rule.database"
                class="w-full"
                placeholder="选择库"
                show-search
                @change="(value: string) => onRuleDatabaseChange(rule, value)"
              >
                <a-select-option
                  v-for="database in databaseOptions"
                  :key="database"
                  :value="database"
                >
                  {{ database === '*' ? '全部库' : database }}
                </a-select-option>
              </a-select>
            </a-form-item>
            <a-form-item class="mb-0" label="表">
              <a-select
                v-model:value="rule.table"
                class="w-full"
                :disabled="!rule.database"
                placeholder="选择表"
                show-search
              >
                <a-select-option
                  v-for="table in tablesForDatabase(rule.database)"
                  :key="table"
                  :value="table"
                >
                  {{ table === '*' ? '全部表' : table }}
                </a-select-option>
              </a-select>
            </a-form-item>
          </div>
          <Button class="mt-7 shrink-0" danger type="text" @click="removeRule(index)">
            移除
          </Button>
        </div>
        <a-tabs
          :key="`${open ? 'open' : 'closed'}-${editingGroupId ?? 'new'}-${defaultTab ?? 'permission'}`"
          :default-active-key="defaultTab ?? 'permission'"
          size="small"
        >
          <a-tab-pane key="permission" tab="操作权限">
            <a-form-item class="mb-0" label="操作权限">
              <div class="flex flex-wrap items-center gap-2">
                <a-radio-group
                  v-model:value="rule.actionPreset"
                  button-style="solid"
                  @change="
                    (event: { target: { value: string } }) =>
                      applyActionPreset(rule, event.target.value)
                  "
                >
                  <a-radio-button value="read">只读</a-radio-button>
                  <a-radio-button value="readWrite">读写</a-radio-button>
                  <a-radio-button value="manage">管理</a-radio-button>
                  <a-radio-button value="custom">自定义</a-radio-button>
                </a-radio-group>
                <a-checkbox-group
                  v-if="rule.actionPreset === 'custom'"
                  v-model:value="rule.actions"
                  :options="permissionActionOptions"
                  @change="rule.actionPreset = 'custom'"
                />
              </div>
            </a-form-item>
          </a-tab-pane>
          <a-tab-pane key="row" :tab="ruleFilterLabel(rule)">
            <div class="grid grid-cols-1 gap-3 md:grid-cols-2">
              <a-form-item
                class="mb-0"
                label="仅显示满足以下条件的行"
                tooltip="只填条件，不写 WHERE。相同表的多条授权取并集。"
              >
                <a-input
                  v-model:value="rule.filter"
                  placeholder="留空不限制，例如 region = '华南'"
                />
              </a-form-item>
              <a-form-item v-if="rule.filter?.trim()" class="mb-0" label="执行身份">
                <a-input
                  v-model:value="rule.filterEnvironment.user"
                  placeholder="可选"
                />
              </a-form-item>
            </div>
          </a-tab-pane>
          <a-tab-pane key="columns" :tab="ruleColumnsLabel(rule)">
            <div class="mb-2 flex flex-wrap justify-end gap-2">
              <Button size="small" @click="addColumn(rule)">添加列处理</Button>
              <Button size="small" type="dashed" @click="addColumn(rule, 'mask')">
                添加脱敏列
              </Button>
            </div>
            <div
              v-for="(column, columnIndex) in rule.columns"
              :key="column.key"
              class="permission-column-row mb-2"
              :class="
                column.mode === 'mask'
                  ? column.mask?.trim()
                    ? 'is-mask-identity'
                    : 'is-mask'
                  : 'is-basic'
              "
            >
              <a-form-item class="mb-0" label="列名">
                <a-input v-model:value="column.name" placeholder="例如 email" />
              </a-form-item>
              <a-form-item class="mb-0" label="处理方式">
                <a-select
                  :value="column.mode"
                  class="w-full"
                  @change="(value: string) => setColumnMode(column, value)"
                >
                  <a-select-option
                    v-for="option in columnModeOptions"
                    :key="option.value"
                    :value="option.value"
                  >
                    {{ option.label }}
                  </a-select-option>
                </a-select>
              </a-form-item>
              <a-form-item
                v-if="column.mode === 'mask'"
                class="mb-0"
                label="脱敏表达式"
              >
                <a-input
                  v-model:value="column.mask"
                  placeholder="例如 substr(email, 1, 2) || '***'"
                />
              </a-form-item>
              <a-form-item
                v-if="column.mode === 'mask' && column.mask?.trim()"
                class="mb-0"
                label="执行身份"
              >
                <a-input
                  v-model:value="column.maskEnvironment.user"
                  placeholder="可选"
                />
              </a-form-item>
              <div class="permission-column-actions">
                <Button
                  class="permission-column-remove"
                  danger
                  type="text"
                  @click="removeColumn(rule, columnIndex)"
                >
                  移除
                </Button>
              </div>
            </div>
            <a-empty v-if="!rule.columns.length" class="my-2" description="暂无列处理">
              <template #extra>
                <Button size="small" type="dashed" @click="addColumn(rule, 'mask')">
                  添加脱敏列
                </Button>
              </template>
            </a-empty>
          </a-tab-pane>
        </a-tabs>
      </div>
      <a-empty
        v-if="!groupForm.rules.length"
        description="暂无规则，请添加一条库表权限规则"
      />
    </a-form>
    <template #footer>
      <div class="flex justify-end gap-2">
        <Button @click="close">取消</Button>
        <Button type="primary" :loading="saving" @click="submitGroup">
          保存数据角色
        </Button>
      </div>
    </template>
  </Drawer>
</template>

<style scoped>
.permission-column-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 8px;
  align-items: end;
}

.permission-column-row :deep(.ant-form-item) {
  margin-bottom: 0 !important;
}

.permission-column-row :deep(.ant-form-item-control-input) {
  min-height: 32px;
}

.permission-column-actions {
  display: flex;
  min-width: max-content;
  align-items: center;
  justify-content: flex-end;
}

.permission-column-remove {
  height: 32px;
  margin: 0;
  padding-inline: 4px;
}

@media (min-width: 768px) {
  .permission-column-row.is-basic {
    grid-template-columns: minmax(0, 1fr) 160px max-content;
  }

  .permission-column-row.is-mask {
    grid-template-columns: minmax(0, 1fr) 160px minmax(0, 1fr) max-content;
  }

  .permission-column-row.is-mask-identity {
    grid-template-columns: minmax(0, 1fr) 160px minmax(0, 1fr) minmax(0, 1fr) max-content;
  }
}
</style>
