<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Button, Card, Drawer, Modal, Space, Tag, message } from 'ant-design-vue';

import {
  api,
  type AmoroCatalog,
  type CreatePermissionGroupPayload,
  type CreateTenantPayload,
  type CreateUserPayload,
  type DataPermissionAction,
  type DataPermissionColumn,
  type ManagedUser,
  type MembershipPayload,
  type PermissionGroup,
  type TenantSummary,
  type UpdateUserPayload,
} from '#/lakehouse-api';
import { authState, isSuperAdmin } from '#/auth';
import { isLakehouseMockEnabled } from '#/mock-api';

type MembershipRow = MembershipPayload & { key: string };
type ColumnMode = 'visible' | 'hidden' | 'mask';
type ActionPreset = 'read' | 'readWrite' | 'manage' | 'custom';
type PermissionColumnRow = DataPermissionColumn & { key: string; mode: ColumnMode; maskEnvironment: { user: string } };
type PermissionRuleRow = { id: string; database: string; table: string; actions: DataPermissionAction[]; actionPreset: ActionPreset; columns: PermissionColumnRow[]; filter?: string; filterEnvironment: { user: string } };

const loading = ref(false);
const saving = ref(false);
const error = ref('');
const tenants = ref<TenantSummary[]>([]);
const users = ref<ManagedUser[]>([]);
const permissionGroups = ref<PermissionGroup[]>([]);
const amoroCatalog = ref<AmoroCatalog>({ catalog: 'lakehouse', databases: [] });
const tenantModalOpen = ref(false);
const userModalOpen = ref(false);
const groupModalOpen = ref(false);
const activeSection = ref('users');
const editingTenantId = ref<string | null>(null);
const editingUserId = ref<string | null>(null);
const editingGroupId = ref<string | null>(null);

const tenantForm = reactive<CreateTenantPayload>({ code: '', name: '', description: '' });
const userForm = reactive<{
  username: string;
  displayName: string;
  password: string;
  globalRole: 'user' | 'super_admin';
  sessionNeverExpires: boolean;
  memberships: MembershipRow[];
  permissionGroupIds: string[];
}>({
  username: '',
  displayName: '',
  password: '',
  globalRole: 'user',
  sessionNeverExpires: false,
  memberships: [],
  permissionGroupIds: [],
});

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
const actionLabels: Record<DataPermissionAction, string> = { delete: '删除', drop: '删表', insert: '写入', select: '查询', update: '更新' };

const roleLabel = computed(() => {
  if (isSuperAdmin()) return '超级管理员';
  return authState.currentTenantRole === 'admin' ? '租户管理员' : '成员';
});
const tenantOptions = computed(() => isSuperAdmin() ? tenants.value : [{ id: authState.currentTenantId, name: authState.currentTenantName }]);
const databaseOptions = computed(() => ['*', ...amoroCatalog.value.databases.map((database) => database.name)]);
const userTenantIds = computed(() => new Set(userForm.memberships.map((membership) => membership.tenantId)));
const userGroupOptions = computed(() => permissionGroups.value.filter((group) => userTenantIds.value.has(group.tenantId)));

const userColumns = [
  { title: '账号', key: 'user' },
  { title: '全局角色', key: 'globalRole', width: 120 },
  { title: '成员关系', key: 'memberships', width: 300 },
  { title: '权限组', key: 'permissionGroups', width: 260 },
  { title: '最近登录', key: 'lastLoginAt', width: 170 },
  { title: '操作', key: 'actions', width: 150 },
];
const groupColumns = [
  { title: '权限组', key: 'group' },
  { title: '租户', key: 'tenant', width: 150 },
  { title: '权限范围', key: 'rules', width: 360 },
  { title: '成员', key: 'members', width: 90 },
  { title: '更新时间', key: 'updatedAt', width: 170 },
  { title: '操作', key: 'actions', width: 150 },
];

function createMembership(tenantId = authState.currentTenantId, role: 'admin' | 'member' = 'member'): MembershipRow {
  return { key: `${Date.now()}-${Math.random()}`, tenantId, role };
}

function createRule(): PermissionRuleRow {
  return { id: `${Date.now()}-${Math.random()}`, database: '', table: '', actions: ['select'], actionPreset: 'read', columns: [], filter: '', filterEnvironment: { user: '' } };
}

function actionPreset(actions: DataPermissionAction[]): ActionPreset {
  const values = new Set(actions);
  if (values.size === 1 && values.has('select')) return 'read';
  if (values.size === 4 && ['select', 'insert', 'update', 'delete'].every((action) => values.has(action as DataPermissionAction))) return 'readWrite';
  if (values.size === 5 && ['select', 'insert', 'update', 'delete', 'drop'].every((action) => values.has(action as DataPermissionAction))) return 'manage';
  return 'custom';
}

function applyActionPreset(rule: PermissionRuleRow, preset: string) {
  const next = preset === 'readWrite' || preset === 'manage' || preset === 'custom' ? preset : 'read';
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

async function load() {
  loading.value = true;
  error.value = '';
  try {
    const [nextUsers, nextTenants] = await Promise.all([
      api.listUsers(),
      isSuperAdmin() ? api.listTenants() : Promise.resolve([] as TenantSummary[]),
    ]);
    users.value = nextUsers ?? [];
    tenants.value = nextTenants ?? [];

    // Permission groups are persisted by the backend; the catalog continues
    // to come from the existing Amoro-backed lakehouse table endpoint.
    const [groupsResult, catalogResult, tableResult] = await Promise.allSettled([
      api.listPermissionGroups(isSuperAdmin() ? undefined : authState.currentTenantId),
      isLakehouseMockEnabled()
        ? api.getAmoroCatalog()
        : Promise.resolve(null),
      api.getLakehouseCatalogTables(),
    ]);
    permissionGroups.value = groupsResult.status === 'fulfilled' ? groupsResult.value ?? [] : [];
    if (catalogResult.status === 'fulfilled' && catalogResult.value) {
      amoroCatalog.value = catalogResult.value;
    } else if (tableResult.status === 'fulfilled') {
      const databases = new Map<string, string[]>();
      for (const table of tableResult.value ?? []) {
        const tables = databases.get(table.database) ?? [];
        if (!tables.includes(table.table)) tables.push(table.table);
        databases.set(table.database, tables);
      }
      amoroCatalog.value = {
        catalog: 'lakehouse',
        databases: [...databases.entries()].map(([name, tables]) => ({ name, tables })),
      };
    } else {
      amoroCatalog.value = { catalog: 'lakehouse', databases: [] };
    }
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '权限数据加载失败';
    message.error(error.value);
  } finally {
    loading.value = false;
  }
}

function resetTenantForm() {
  Object.assign(tenantForm, { code: '', name: '', description: '' });
}

function openCreateTenant() {
  editingTenantId.value = null;
  resetTenantForm();
  tenantModalOpen.value = true;
}

function openEditTenant(tenant: TenantSummary) {
  editingTenantId.value = tenant.id;
  Object.assign(tenantForm, { code: tenant.code, name: tenant.name, description: tenant.description });
  tenantModalOpen.value = true;
}

function openCreateUser() {
  editingUserId.value = null;
  Object.assign(userForm, { username: '', displayName: '', password: '', globalRole: 'user', sessionNeverExpires: false, memberships: [createMembership()], permissionGroupIds: [] });
  userModalOpen.value = true;
}

function openEditUser(user: ManagedUser) {
  editingUserId.value = user.id;
  Object.assign(userForm, {
    username: user.username,
    displayName: user.displayName,
    password: '',
    globalRole: user.globalRole,
    sessionNeverExpires: user.sessionNeverExpires,
    memberships: user.memberships?.length ? user.memberships.map((membership) => createMembership(membership.tenantId, membership.role)) : [createMembership()],
    permissionGroupIds: [...(user.permissionGroupIds ?? [])],
  });
  userModalOpen.value = true;
}

function openCreateGroup() {
  editingGroupId.value = null;
  Object.assign(groupForm, { tenantId: tenantOptions.value[0]?.id ?? authState.currentTenantId, name: '', description: '', rules: [createRule()] });
  groupModalOpen.value = true;
}

function openEditGroup(group: PermissionGroup) {
  editingGroupId.value = group.id;
  Object.assign(groupForm, { tenantId: group.tenantId, name: group.name, description: group.description, rules: group.rules.map((rule) => ({ ...rule, actions: [...rule.actions], actionPreset: actionPreset(rule.actions), columns: (rule.columns ?? []).filter((column) => column.name?.trim()).map(normalizeColumn), filterEnvironment: rule.filterEnvironment ? { ...rule.filterEnvironment } : { user: '' } })) });
  groupModalOpen.value = true;
}

function closeModals() {
  tenantModalOpen.value = false;
  userModalOpen.value = false;
  groupModalOpen.value = false;
  editingTenantId.value = null;
  editingUserId.value = null;
  editingGroupId.value = null;
}

function addMembership() {
  userForm.memberships.push(createMembership(tenantOptions.value[0]?.id ?? authState.currentTenantId));
}

function removeMembership(index: number) {
  if (userForm.memberships.length > 1) userForm.memberships.splice(index, 1);
}

function addRule() {
  groupForm.rules.push(createRule());
}

function removeRule(index: number) {
  groupForm.rules.splice(index, 1);
}

function addColumn(rule: PermissionRuleRow, mode: ColumnMode = 'visible') {
  rule.columns.push({ key: `${Date.now()}-${Math.random()}`, name: '', allow: mode !== 'hidden', mode, mask: '', maskEnvironment: { user: '' } });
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
  const tables = tablesForDatabase(database);
  if (rule.table !== '*' && !tables.includes(rule.table)) rule.table = tables[0] ?? '*';
}

function tablesForDatabase(database: string) {
  if (!database) return [];
  if (database === '*') return ['*'];
  return ['*', ...(amoroCatalog.value.databases.find((item) => item.name === database)?.tables ?? [])];
}

function permissionGroupNames(user: ManagedUser) {
  const names = (user.permissionGroupIds ?? []).map((id) => permissionGroups.value.find((group) => group.id === id)?.name).filter(Boolean) as string[];
  return names.length ? names : ['未配置'];
}

function permissionRuleSummary(group: PermissionGroup) {
  return group.rules.map((rule) => {
    const extras = [rule.filter ? '行过滤' : '', rule.columns?.length ? `列策略 ${rule.columns.length}` : ''].filter(Boolean).join('、');
    return `${rule.database}.${rule.table} · ${rule.actions.map((action) => actionLabels[action]).join('、')}${extras ? ` · ${extras}` : ''}`;
  }).join('；') || '无权限规则';
}

function permissionRuleResources(group: PermissionGroup) {
  return group.rules.map((rule) => `${rule.database}.${rule.table}`);
}

function permissionGroupMaskCount(group: PermissionGroup) {
  return group.rules.reduce((count, rule) => count + (rule.columns ?? []).filter((column) => column.mask?.trim()).length, 0);
}

function permissionGroupHiddenCount(group: PermissionGroup) {
  return group.rules.reduce((count, rule) => count + (rule.columns ?? []).filter((column) => column.allow === false).length, 0);
}

function permissionGroupFilterCount(group: PermissionGroup) {
  return group.rules.filter((rule) => rule.filter?.trim()).length;
}

function ruleFilterLabel(rule: PermissionRuleRow) {
  return rule.filter?.trim() ? '行过滤 · 1' : '行过滤';
}

function ruleColumnsLabel(rule: PermissionRuleRow) {
  return rule.columns.length ? `列处理 · ${rule.columns.length}` : '列处理';
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-';
}

async function submitTenant() {
  if (!tenantForm.name.trim() || !tenantForm.code.trim()) return message.warning('请输入租户名称和编码');
  saving.value = true;
  try {
    if (editingTenantId.value) await api.updateTenant(editingTenantId.value, { name: tenantForm.name.trim(), description: tenantForm.description.trim() });
    else await api.createTenant({ ...tenantForm, code: tenantForm.code.trim(), name: tenantForm.name.trim() });
    message.success('租户已保存');
    closeModals();
    await load();
  } catch (cause) { message.error(cause instanceof Error ? cause.message : '租户保存失败'); }
  finally { saving.value = false; }
}

async function submitUser() {
  if (!userForm.displayName.trim() || (!editingUserId.value && !userForm.username.trim()) || (!editingUserId.value && !userForm.password)) return message.warning('请填写显示名称、账号和密码');
  const memberships = userForm.memberships.filter((membership) => membership.tenantId).map(({ tenantId, role }) => ({ tenantId, role }));
  if (!memberships.length) return message.warning('请至少分配一个租户');
  saving.value = true;
  try {
    const common = { displayName: userForm.displayName.trim(), password: userForm.password || undefined, globalRole: userForm.globalRole, sessionNeverExpires: userForm.sessionNeverExpires, memberships, permissionGroupIds: [...new Set(userForm.permissionGroupIds)] };
    if (editingUserId.value) await api.updateUser(editingUserId.value, common as UpdateUserPayload);
    else await api.createUser({ ...common, username: userForm.username.trim(), password: userForm.password } as CreateUserPayload);
    message.success('账号已保存');
    closeModals();
    await load();
  } catch (cause) { message.error(cause instanceof Error ? cause.message : '账号保存失败'); }
  finally { saving.value = false; }
}

async function submitGroup() {
  if (!groupForm.name.trim() || !groupForm.tenantId) return message.warning('请填写权限组名称并选择租户');
  if (!groupForm.rules.length || groupForm.rules.some((rule) => !rule.database || !rule.table || !rule.actions.length)) return message.warning('请补齐权限规则');
  saving.value = true;
  try {
    const payload: CreatePermissionGroupPayload = { tenantId: groupForm.tenantId, name: groupForm.name.trim(), description: groupForm.description.trim(), rules: groupForm.rules.map((rule) => ({
      id: rule.id,
      database: rule.database,
      table: rule.table,
      actions: [...new Set(rule.actions)],
      filter: rule.filter?.trim() || undefined,
      filterEnvironment: rule.filter?.trim() && rule.filterEnvironment.user.trim() ? { user: rule.filterEnvironment.user.trim() } : undefined,
      columns: rule.columns.filter((column) => column.name.trim()).map((column) => ({
        name: column.name.trim(),
        allow: column.mode !== 'hidden',
        mask: column.mode === 'mask' ? column.mask?.trim() || undefined : undefined,
        maskEnvironment: column.mode === 'mask' && column.maskEnvironment.user.trim() ? { user: column.maskEnvironment.user.trim() } : undefined,
      })),
    })) };
    if (editingGroupId.value) await api.updatePermissionGroup(editingGroupId.value, payload);
    else await api.createPermissionGroup(payload);
    message.success('权限组已保存');
    closeModals();
    await load();
  } catch (cause) { message.error(cause instanceof Error ? cause.message : '权限组保存失败'); }
  finally { saving.value = false; }
}

function confirmDeleteTenant(tenant: TenantSummary) {
  Modal.confirm({ title: '删除租户', content: `确认删除“${tenant.name}”吗？当前租户必须没有成员和资源。`, okType: 'danger', okText: '确认删除', cancelText: '取消', async onOk() { await api.deleteTenant(tenant.id); message.success('租户已删除'); await load(); } });
}

function confirmDeleteUser(user: ManagedUser) {
  Modal.confirm({ title: isSuperAdmin() ? '删除账号' : '移出成员', content: `确认处理账号“${user.displayName}（${user.username}）”吗？`, okType: 'danger', okText: '确认', cancelText: '取消', async onOk() { await api.deleteUser(user.id); message.success(isSuperAdmin() ? '账号已删除' : '成员已移出'); await load(); } });
}

function confirmDeleteGroup(group: PermissionGroup) {
  Modal.confirm({ title: '删除权限组', content: `删除“${group.name}”后，组内用户将失去这组库表权限。确认继续吗？`, okType: 'danger', okText: '确认删除', cancelText: '取消', async onOk() { await api.deletePermissionGroup(group.id); message.success('权限组已删除'); await load(); } });
}

onMounted(load);
</script>

<template>
  <Page title="租户与权限">
    <template #extra>
      <Space>
        <Button :loading="loading" @click="load">刷新</Button>
        <Button @click="openCreateGroup">新增权限组</Button>
        <Button v-if="isSuperAdmin()" @click="openCreateTenant">新增租户</Button>
        <Button type="primary" @click="openCreateUser">新增账号</Button>
      </Space>
    </template>

    <a-alert v-if="error" :message="error" class="mb-4" show-icon type="error" />
    <div class="mb-5 grid grid-cols-1 gap-4 md:grid-cols-3">
      <Card><div class="text-muted-foreground text-sm">当前空间</div><div class="mt-2 text-xl font-semibold">{{ authState.currentTenantName || '-' }}</div></Card>
      <Card><div class="text-muted-foreground text-sm">全局角色</div><div class="mt-2 text-xl font-semibold">{{ roleLabel }}</div></Card>
      <Card><div class="text-muted-foreground text-sm">权限组</div><div class="mt-2 text-xl font-semibold">{{ permissionGroups.length }}</div></Card>
    </div>

    <a-tabs v-model:active-key="activeSection">
      <a-tab-pane key="users" tab="账号成员">
        <div class="grid grid-cols-1 gap-5" :class="isSuperAdmin() ? 'xl:grid-cols-[340px_minmax(0,1fr)]' : ''">
          <Card v-if="isSuperAdmin()" :bordered="false" title="租户空间">
            <div class="space-y-3">
              <div v-for="tenant in tenants" :key="tenant.id" class="rounded-lg border border-border/70 p-4" :class="tenant.id === authState.currentTenantId ? 'border-primary/50 bg-primary/5' : ''">
                <div class="flex items-start justify-between gap-2"><div class="min-w-0"><div class="truncate font-medium">{{ tenant.name }}</div><div class="text-xs text-muted-foreground">{{ tenant.code }}</div></div><Tag :color="tenant.builtIn ? 'default' : 'blue'">{{ tenant.builtIn ? '内置' : '自定义' }}</Tag></div>
                <div class="mt-3 grid grid-cols-3 divide-x divide-border/70 rounded-md bg-muted/30 py-2 text-center">
                  <div><div class="text-base font-semibold leading-5">{{ tenant.memberCount }}</div><div class="mt-1 text-xs text-muted-foreground">成员</div></div>
                  <div><div class="text-base font-semibold leading-5">{{ tenant.sourceCount }}</div><div class="mt-1 text-xs text-muted-foreground">数据源</div></div>
                  <div><div class="text-base font-semibold leading-5">{{ tenant.jobCount }}</div><div class="mt-1 text-xs text-muted-foreground">任务</div></div>
                </div>
                <Space class="mt-3" :size="0"><Button size="small" @click="openEditTenant(tenant)">编辑</Button><Button danger size="small" :disabled="tenant.builtIn" @click="confirmDeleteTenant(tenant)">删除</Button></Space>
              </div>
            </div>
          </Card>

          <Card :bordered="false" title="账号与成员">
            <a-table :columns="userColumns" :data-source="users" :loading="loading" :pagination="false" row-key="id" :scroll="{ x: 1120 }">
              <template #bodyCell="{ column, record }">
                <template v-if="column.key === 'user'"><div class="font-medium">{{ record.displayName }}</div><div class="text-xs text-muted-foreground">{{ record.username }}</div></template>
                <template v-else-if="column.key === 'globalRole'"><Tag :color="record.globalRole === 'super_admin' ? 'red' : 'blue'">{{ record.globalRole === 'super_admin' ? '超级管理员' : '普通账号' }}</Tag></template>
                <template v-else-if="column.key === 'memberships'"><Space wrap><Tag v-for="membership in record.memberships" :key="`${record.id}-${membership.tenantId}`" :color="membership.role === 'admin' ? 'purple' : 'default'">{{ membership.tenantName }} · {{ membership.role === 'admin' ? '管理员' : '成员' }}</Tag></Space></template>
                <template v-else-if="column.key === 'permissionGroups'"><Space wrap><Tag v-for="name in permissionGroupNames(record)" :key="`${record.id}-${name}`" :color="name === '未配置' ? 'default' : 'blue'">{{ name }}</Tag></Space></template>
                <template v-else-if="column.key === 'lastLoginAt'"><span class="text-xs">{{ formatDate(record.lastLoginAt) }}</span></template>
                <template v-else-if="column.key === 'actions'"><Space :size="0"><a-button type="link" @click="openEditUser(record)">编辑</a-button><a-button danger type="link" @click="confirmDeleteUser(record)">删除</a-button></Space></template>
              </template>
            </a-table>
          </Card>
        </div>
      </a-tab-pane>
      <a-tab-pane key="groups" tab="权限组">
        <Card :bordered="false">
          <template #title>权限组</template>
          <a-table :columns="groupColumns" :data-source="permissionGroups" :loading="loading" :pagination="false" row-key="id" :scroll="{ x: 1060 }">
            <template #bodyCell="{ column, record }">
              <template v-if="column.key === 'group'"><div class="font-medium">{{ record.name }}</div></template>
              <template v-else-if="column.key === 'tenant'"><Tag>{{ tenants.find((tenant) => tenant.id === record.tenantId)?.name || record.tenantId }}</Tag></template>
              <template v-else-if="column.key === 'rules'">
                <div class="flex max-w-[360px] flex-wrap items-center gap-1" :title="permissionRuleSummary(record)">
                  <Tag color="blue">{{ record.rules.length }} 条规则</Tag>
                  <Tag v-for="resource in permissionRuleResources(record).slice(0, 2)" :key="resource" class="max-w-[150px] truncate">{{ resource }}</Tag>
                  <Tag v-if="record.rules.length > 2">+{{ record.rules.length - 2 }}</Tag>
                  <Tag v-if="permissionGroupFilterCount(record)" color="purple">行过滤 {{ permissionGroupFilterCount(record) }}</Tag>
                  <Tag v-if="permissionGroupMaskCount(record)" color="gold">脱敏 {{ permissionGroupMaskCount(record) }}</Tag>
                  <Tag v-if="permissionGroupHiddenCount(record)" color="orange">隐藏 {{ permissionGroupHiddenCount(record) }}</Tag>
                </div>
              </template>
              <template v-else-if="column.key === 'members'">{{ users.filter((user) => user.permissionGroupIds?.includes(record.id)).length }}</template>
              <template v-else-if="column.key === 'updatedAt'"><span class="text-xs">{{ formatDate(record.updatedAt || record.createdAt) }}</span></template>
              <template v-else-if="column.key === 'actions'"><Space :size="0"><a-button type="link" @click="openEditGroup(record)">编辑</a-button><a-button danger type="link" @click="confirmDeleteGroup(record)">删除</a-button></Space></template>
            </template>
          </a-table>
        </Card>
      </a-tab-pane>
    </a-tabs>

    <a-modal :confirm-loading="saving" :open="tenantModalOpen" :title="editingTenantId ? '编辑租户' : '新增租户'" @cancel="closeModals" @ok="submitTenant"><a-form layout="vertical"><a-form-item label="租户名称" required><a-input v-model:value="tenantForm.name" /></a-form-item><a-form-item label="租户编码" required><a-input v-model:value="tenantForm.code" :disabled="Boolean(editingTenantId)" /></a-form-item><a-form-item label="描述"><a-textarea v-model:value="tenantForm.description" :auto-size="{ minRows: 3, maxRows: 5 }" /></a-form-item></a-form></a-modal>

    <a-modal :confirm-loading="saving" :open="userModalOpen" :title="editingUserId ? '编辑账号' : '新增账号'" width="820px" @cancel="closeModals" @ok="submitUser">
      <a-form layout="vertical">
        <div class="grid grid-cols-1 gap-4 md:grid-cols-2"><a-form-item label="显示名称" required><a-input v-model:value="userForm.displayName" /></a-form-item><a-form-item label="账号" required><a-input v-model:value="userForm.username" :disabled="Boolean(editingUserId)" /></a-form-item><a-form-item :label="editingUserId ? '重置密码' : '登录密码'" :required="!editingUserId"><a-input-password v-model:value="userForm.password" /></a-form-item><a-form-item v-if="isSuperAdmin()" label="全局角色"><a-select v-model:value="userForm.globalRole" class="w-full"><a-select-option value="user">普通账号</a-select-option><a-select-option value="super_admin">超级管理员</a-select-option></a-select></a-form-item><a-form-item label="会话永不过期"><a-switch v-model:checked="userForm.sessionNeverExpires" /></a-form-item></div>
        <div class="mb-2 flex items-center justify-between"><span class="font-medium">成员分配</span><Button v-if="isSuperAdmin()" size="small" @click="addMembership">添加一行</Button></div>
        <div v-for="(membership, index) in userForm.memberships" :key="membership.key" class="mb-3 grid grid-cols-[1fr_140px_auto] items-end gap-3"><a-form-item label="租户"><a-select v-model:value="membership.tenantId" :disabled="!isSuperAdmin()" class="w-full"><a-select-option v-for="tenant in tenantOptions" :key="tenant.id" :value="tenant.id">{{ tenant.name }}</a-select-option></a-select></a-form-item><a-form-item label="角色"><a-select v-model:value="membership.role" class="w-full"><a-select-option value="member">成员</a-select-option><a-select-option value="admin">管理员</a-select-option></a-select></a-form-item><Button danger :disabled="userForm.memberships.length === 1" @click="removeMembership(index)">移除</Button></div>
        <a-form-item label="权限组"><a-select v-model:value="userForm.permissionGroupIds" class="w-full" mode="multiple" placeholder="选择用户所属的权限组"><a-select-option v-for="group in userGroupOptions" :key="group.id" :value="group.id">{{ group.name }}</a-select-option></a-select></a-form-item>
        <a-alert v-if="!userGroupOptions.length" message="当前租户还没有可分配的权限组" show-icon type="warning" />
      </a-form>
    </a-modal>

    <Drawer :destroy-on-close="false" :open="groupModalOpen" :title="editingGroupId ? '编辑权限组' : '新增权限组'" :width="960" @close="closeModals">
      <a-form layout="vertical">
        <div class="grid grid-cols-1 gap-4 md:grid-cols-2"><a-form-item label="权限组名称" required><a-input v-model:value="groupForm.name" placeholder="增长分析只读" /></a-form-item><a-form-item label="所属租户" required><a-select v-model:value="groupForm.tenantId" class="w-full"><a-select-option v-for="tenant in tenantOptions" :key="tenant.id" :value="tenant.id">{{ tenant.name }}</a-select-option></a-select></a-form-item></div>
        <a-form-item label="描述"><a-textarea v-model:value="groupForm.description" :auto-size="{ minRows: 2, maxRows: 4 }" /></a-form-item>
        <div class="mb-3 flex items-center justify-between"><span class="font-medium">库表规则</span><Button size="small" @click="addRule">添加规则</Button></div>
        <div v-for="(rule, index) in groupForm.rules" :key="rule.id" class="mb-3 rounded-lg border border-border/70 p-3">
          <div class="mb-2 flex items-center justify-between gap-3">
            <div class="grid min-w-0 flex-1 grid-cols-1 gap-3 md:grid-cols-2">
              <a-form-item class="mb-0" label="库"><a-select :value="rule.database" class="w-full" placeholder="选择库" show-search @change="(value: string) => onRuleDatabaseChange(rule, value)"><a-select-option v-for="database in databaseOptions" :key="database" :value="database">{{ database === '*' ? '全部库' : database }}</a-select-option></a-select></a-form-item>
              <a-form-item class="mb-0" label="表"><a-select v-model:value="rule.table" class="w-full" :disabled="!rule.database" placeholder="选择表" show-search><a-select-option v-for="table in tablesForDatabase(rule.database)" :key="table" :value="table">{{ table === '*' ? '全部表' : table }}</a-select-option></a-select></a-form-item>
            </div>
            <Button class="mt-7 shrink-0" danger type="text" @click="removeRule(index)">移除</Button>
          </div>
          <a-tabs default-active-key="permission" size="small">
            <a-tab-pane key="permission" tab="权限">
              <a-form-item class="mb-0" label="权限"><div class="flex flex-wrap items-center gap-2"><a-radio-group v-model:value="rule.actionPreset" button-style="solid" @change="(event: { target: { value: string } }) => applyActionPreset(rule, event.target.value)"><a-radio-button value="read">只读</a-radio-button><a-radio-button value="readWrite">读写</a-radio-button><a-radio-button value="manage">管理</a-radio-button><a-radio-button value="custom">自定义</a-radio-button></a-radio-group><a-checkbox-group v-if="rule.actionPreset === 'custom'" v-model:value="rule.actions" :options="permissionActionOptions" @change="rule.actionPreset = 'custom'" /></div></a-form-item>
            </a-tab-pane>
            <a-tab-pane key="row" :tab="ruleFilterLabel(rule)">
              <div class="grid grid-cols-1 gap-3 md:grid-cols-2"><a-form-item class="mb-0" label="过滤条件"><a-input v-model:value="rule.filter" placeholder="例如 tenant_id = 'growth'" /></a-form-item><a-form-item v-if="rule.filter?.trim()" class="mb-0" label="执行身份"><a-input v-model:value="rule.filterEnvironment.user" placeholder="可选" /></a-form-item></div>
            </a-tab-pane>
            <a-tab-pane key="columns" :tab="ruleColumnsLabel(rule)">
              <div class="mb-2 flex flex-wrap justify-end gap-2"><Button size="small" @click="addColumn(rule)">添加列处理</Button><Button size="small" type="dashed" @click="addColumn(rule, 'mask')">添加脱敏列</Button></div>
              <div v-for="(column, columnIndex) in rule.columns" :key="column.key" class="mb-2 grid grid-cols-1 items-end gap-2 md:grid-cols-[1fr_160px_1fr_1fr_auto]"><a-form-item class="mb-0" label="列名"><a-input v-model:value="column.name" placeholder="例如 email" /></a-form-item><a-form-item class="mb-0" label="处理方式"><a-select :value="column.mode" class="w-full" @change="(value: string) => setColumnMode(column, value)"><a-select-option v-for="option in columnModeOptions" :key="option.value" :value="option.value">{{ option.label }}</a-select-option></a-select></a-form-item><a-form-item v-if="column.mode === 'mask'" class="mb-0" label="脱敏表达式"><a-input v-model:value="column.mask" placeholder="例如 substr(email, 1, 2) || '***'" /></a-form-item><a-form-item v-if="column.mode === 'mask' && column.mask?.trim()" class="mb-0" label="执行身份"><a-input v-model:value="column.maskEnvironment.user" placeholder="可选" /></a-form-item><Button danger type="text" @click="removeColumn(rule, columnIndex)">移除</Button></div><a-empty v-if="!rule.columns.length" class="my-2" description="暂无列处理"><template #extra><Button size="small" type="dashed" @click="addColumn(rule, 'mask')">添加脱敏列</Button></template></a-empty>
            </a-tab-pane>
          </a-tabs>
        </div>
        <a-empty v-if="!groupForm.rules.length" description="暂无规则，请添加一条库表权限规则" />
      </a-form>
      <template #footer>
        <div class="flex justify-end gap-2"><Button @click="closeModals">取消</Button><Button type="primary" :loading="saving" @click="submitGroup">保存权限组</Button></div>
      </template>
    </Drawer>
  </Page>
</template>
