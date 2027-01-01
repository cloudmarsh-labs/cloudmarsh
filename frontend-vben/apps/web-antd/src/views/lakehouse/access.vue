<script lang="ts" setup>
import { computed, onActivated, onMounted, reactive, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

import { SearchOutlined } from '@ant-design/icons-vue';
import { Page } from '@vben/common-ui';
import { Button, Drawer, Modal, message } from 'ant-design-vue';

import {
  api,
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

type MembershipRow = MembershipPayload & { key: string };
type ColumnMode = 'visible' | 'hidden' | 'mask';
type ActionPreset = 'read' | 'readWrite' | 'manage' | 'custom';
type RuleTab = 'columns' | 'permission' | 'row';
type ViewKey = 'members' | 'groups' | 'tenants';
type DrawerKind = 'user' | 'group' | 'tenant';
type DrawerMode = 'view' | 'edit' | 'create';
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
  activeTab: RuleTab;
  columns: PermissionColumnRow[];
  filter?: string;
  filterEnvironment: { user: string };
};
type MaskedColumnItem = {
  column: string;
  key: string;
  mask: string;
  rule: string;
  user: string;
};

const route = useRoute();
const router = useRouter();

const loading = ref(false);
const saving = ref(false);
const error = ref('');
const permissionGroupError = ref('');
const catalogError = ref('');
const tenants = ref<TenantSummary[]>([]);
const users = ref<ManagedUser[]>([]);
const permissionGroups = ref<PermissionGroup[]>([]);
const catalogDatabases = ref<Array<{ name: string; tables: string[] }>>([]);

const superAdmin = computed(() => isSuperAdmin());

function normalizeView(value: unknown): ViewKey {
  const raw = Array.isArray(value) ? value[0] : value;
  if (raw === 'groups') return 'groups';
  if (raw === 'tenants') return 'tenants';
  return 'members';
}

function routeView(): ViewKey {
  const view = normalizeView(route.query.tab);
  if (view === 'tenants' && !isSuperAdmin()) return 'members';
  return view;
}

const activeView = ref<ViewKey>(routeView());
const queries = reactive<Record<ViewKey, string>>({
  members: '',
  groups: '',
  tenants: '',
});
const roleFilter = ref<'all' | 'user' | 'super_admin'>('all');
const groupTenantFilter = ref('all');

const drawerOpen = ref(false);
const drawerKind = ref<DrawerKind>('user');
const drawerMode = ref<DrawerMode>('view');
const drawerId = ref<string | null>(null);

const tenantForm = reactive<CreateTenantPayload>({
  code: '',
  name: '',
  description: '',
});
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
const actionLabels: Record<DataPermissionAction, string> = {
  delete: '删除',
  drop: '删表',
  insert: '写入',
  select: '查询',
  update: '更新',
};
const actionOrder: DataPermissionAction[] = [
  'select',
  'insert',
  'update',
  'delete',
  'drop',
];

const tenantOptions = computed(() =>
  superAdmin.value
    ? tenants.value
    : [
        {
          id: authState.currentTenantId,
          name:
            authState.currentTenantName ||
            authState.currentTenantCode ||
            authState.currentTenantId,
        },
      ],
);
const availableUserGroups = computed(() => {
  const tenantIds = new Set(
    userForm.memberships.map((membership) => membership.tenantId),
  );
  return permissionGroups.value.filter((group) => tenantIds.has(group.tenantId));
});
const usedUserGroupIds = computed(() => new Set(userForm.permissionGroupIds));
const allTenantsUsed = computed(() => {
  const used = new Set(userForm.memberships.map((membership) => membership.tenantId));
  return tenantOptions.value.every((tenant) => used.has(tenant.id));
});

const visibleTabs = computed(() => {
  const tabs: Array<{ key: ViewKey; label: string; count: number }> = [
    { key: 'members', label: '成员', count: users.value.length },
    { key: 'groups', label: '权限组', count: permissionGroups.value.length },
  ];
  if (superAdmin.value) {
    tabs.push({ key: 'tenants', label: '租户', count: tenants.value.length });
  }
  return tabs;
});
const currentQuery = computed({
  get: () => queries[activeView.value],
  set: (value: string) => {
    queries[activeView.value] = value ?? '';
  },
});
const searchPlaceholder = computed(() => {
  if (activeView.value === 'groups') return '搜索权限组、库表或操作';
  if (activeView.value === 'tenants') return '搜索租户名称或编码';
  return '搜索账号、租户或权限组';
});
const primaryLabel = computed(() => {
  if (activeView.value === 'groups') return '新增权限组';
  if (activeView.value === 'tenants') return '新增租户';
  return '新增账号';
});

const selectedUser = computed(
  () => users.value.find((user) => user.id === drawerId.value) ?? null,
);
const selectedGroup = computed(
  () => permissionGroups.value.find((group) => group.id === drawerId.value) ?? null,
);
const selectedTenant = computed(
  () => tenants.value.find((tenant) => tenant.id === drawerId.value) ?? null,
);
const drawerTitle = computed(() => {
  if (drawerMode.value === 'create') {
    if (drawerKind.value === 'group') return '新建权限组';
    if (drawerKind.value === 'tenant') return '新建租户';
    return '新建账号';
  }
  if (drawerKind.value === 'group') return selectedGroup.value?.name || '权限组';
  if (drawerKind.value === 'tenant') return selectedTenant.value?.name || '租户';
  return selectedUser.value?.displayName || '账号';
});
const drawerSub = computed(() => {
  if (drawerMode.value === 'create') return '';
  if (drawerKind.value === 'group') {
    return selectedGroup.value ? tenantName(selectedGroup.value.tenantId) : '';
  }
  if (drawerKind.value === 'tenant') return selectedTenant.value?.code || '';
  return selectedUser.value?.username || '';
});
const drawerWidth = computed(() => {
  if (drawerKind.value === 'group') return 'min(880px, 100vw)';
  if (drawerKind.value === 'tenant') return 'min(540px, 100vw)';
  return 'min(660px, 100vw)';
});
const editButtonLabel = computed(() => {
  if (drawerKind.value === 'group') return '编辑权限组';
  if (drawerKind.value === 'tenant') return '编辑租户';
  return '编辑账号';
});
const submitButtonLabel = computed(() => {
  if (drawerMode.value === 'create') {
    if (drawerKind.value === 'group') return '创建权限组';
    if (drawerKind.value === 'tenant') return '创建租户';
    return '创建账号';
  }
  if (drawerKind.value === 'group') return '保存权限组';
  return '保存修改';
});
const deleteButtonLabel = computed(() => {
  if (drawerKind.value === 'group') return '删除权限组';
  if (drawerKind.value === 'tenant') return '删除租户';
  return superAdmin.value ? '删除账号' : '移出成员';
});

function canManageUser(user: ManagedUser) {
  return superAdmin.value || user.globalRole !== 'super_admin';
}

function canDeleteUser(user: ManagedUser) {
  return (
    user.globalRole !== 'super_admin' &&
    user.id !== authState.user?.id
  );
}

const currentUserEditable = computed(
  () =>
    drawerKind.value !== 'user' ||
    !selectedUser.value ||
    canManageUser(selectedUser.value),
);
const currentDeletable = computed(() => {
  if (drawerKind.value === 'tenant') {
    return Boolean(selectedTenant.value) && !selectedTenant.value?.builtIn;
  }
  if (drawerKind.value === 'user') {
    return !selectedUser.value || canDeleteUser(selectedUser.value);
  }
  return true;
});

const filteredUsers = computed(() => {
  const query = normalize(queries.members);
  return users.value.filter((user) => {
    if (roleFilter.value !== 'all' && user.globalRole !== roleFilter.value) {
      return false;
    }
    return !query || userHaystack(user).includes(query);
  });
});
const filteredGroups = computed(() => {
  const query = normalize(queries.groups);
  return permissionGroups.value.filter((group) => {
    if (groupTenantFilter.value !== 'all' && group.tenantId !== groupTenantFilter.value) {
      return false;
    }
    return !query || groupHaystack(group).includes(query);
  });
});
const filteredTenants = computed(() => {
  const query = normalize(queries.tenants);
  return tenants.value.filter(
    (tenant) => !query || tenantHaystack(tenant).includes(query),
  );
});
const hasActiveFilters = computed(() => {
  if (activeView.value === 'members') {
    return Boolean(queries.members.trim()) || roleFilter.value !== 'all';
  }
  if (activeView.value === 'groups') {
    return Boolean(queries.groups.trim()) || groupTenantFilter.value !== 'all';
  }
  return Boolean(queries.tenants.trim());
});
const emptyText = computed(() => {
  const noun =
    activeView.value === 'groups'
      ? '权限组'
      : activeView.value === 'tenants'
        ? '租户'
        : '账号';
  const total =
    activeView.value === 'groups'
      ? permissionGroups.value.length
      : activeView.value === 'tenants'
        ? tenants.value.length
        : users.value.length;
  return total ? `未找到匹配的${noun}` : `暂无${noun}`;
});

function normalize(value: string | undefined) {
  return String(value ?? '').trim().toLowerCase();
}

function initialOf(name: string | undefined) {
  const text = String(name || '').trim();
  return text ? Array.from(text)[0]?.toUpperCase() || '?' : '?';
}

function formatDate(value?: string) {
  if (!value) return '-';
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString('zh-CN', { hour12: false });
}

function tenantName(tenantId: string) {
  return (
    tenants.value.find((tenant) => tenant.id === tenantId)?.name ||
    (tenantId === authState.currentTenantId
      ? authState.currentTenantName
      : '') ||
    tenantId ||
    '未知租户'
  );
}

function tenantCode(tenantId: string) {
  return (
    tenants.value.find((tenant) => tenant.id === tenantId)?.code ||
    (tenantId === authState.currentTenantId ? authState.currentTenantCode : '') ||
    ''
  );
}

function tenantToneClass(tenantId: string) {
  const index = tenants.value.findIndex((tenant) => tenant.id === tenantId);
  const tones = ['tone-blue', 'tone-teal', 'tone-violet'];
  return tones[(index < 0 ? 0 : index) % tones.length];
}

function tenantRoleLabel(role: 'admin' | 'member') {
  return role === 'admin' ? '租户管理员' : '成员';
}

function globalRoleLabel(role: 'user' | 'super_admin') {
  return role === 'super_admin' ? '超级管理员' : '普通账号';
}

function orderedActions(actions: DataPermissionAction[] = []) {
  return actionOrder.filter((action) => actions.includes(action));
}

function actionsLabel(actions: DataPermissionAction[] = []) {
  return orderedActions(actions)
    .map((action) => actionLabels[action] || action)
    .join('、');
}

function unionActions(rules: PermissionGroup['rules'] = []) {
  const set = new Set<DataPermissionAction>();
  for (const rule of rules) {
    for (const action of rule.actions ?? []) set.add(action);
  }
  return orderedActions([...set]);
}

function groupRules(group: PermissionGroup | null | undefined) {
  return group?.rules ?? [];
}

function resourceLabel(rule: { database: string; table: string }) {
  if (rule.database === '*' && rule.table === '*') return '全部库表';
  return `${rule.database}.${rule.table}`;
}

function permissionRuleResources(group: PermissionGroup | null | undefined) {
  return groupRules(group).map((rule) => resourceLabel(rule));
}

function permissionGroupFilterCount(group: PermissionGroup | null | undefined) {
  return groupRules(group).filter((rule) => rule.filter?.trim()).length;
}

function permissionGroupMaskCount(group: PermissionGroup | null | undefined) {
  return maskedColumns(group).length;
}

function permissionGroupHiddenCount(group: PermissionGroup | null | undefined) {
  return groupRules(group).reduce(
    (count, rule) =>
      count + (rule.columns ?? []).filter((column) => column.allow === false).length,
    0,
  );
}

function maskedColumns(group: PermissionGroup | null | undefined): MaskedColumnItem[] {
  const result: MaskedColumnItem[] = [];
  for (const rule of groupRules(group)) {
    for (const column of rule.columns ?? []) {
      const mask = column.mask?.trim();
      if (!mask) continue;
      result.push({
        column: column.name,
        key: `${rule.id || 'rule'}-${rule.database}.${rule.table}-${column.name}-${result.length}`,
        mask,
        rule: resourceLabel(rule),
        user: column.maskEnvironment?.user?.trim() ?? '',
      });
    }
  }
  return result;
}

function ruleColumns(rule: { columns?: DataPermissionColumn[] }) {
  return (rule.columns ?? []).filter((column) => column.name?.trim());
}

function columnModeLabel(column: DataPermissionColumn) {
  if (column.allow === false) return '隐藏';
  if (column.mask?.trim()) return '脱敏';
  return '可见';
}

function columnModeTone(column: DataPermissionColumn) {
  if (column.allow === false) return 'is-hidden';
  if (column.mask?.trim()) return 'is-mask';
  return 'is-visible';
}

function groupMemberCount(group: PermissionGroup | null | undefined) {
  if (!group) return 0;
  return users.value.filter((user) =>
    (user.permissionGroupIds ?? []).includes(group.id),
  ).length;
}

function groupMembers(groupId: string | null | undefined) {
  if (!groupId) return [];
  return users.value.filter((user) =>
    (user.permissionGroupIds ?? []).includes(groupId),
  );
}

function tenantMembers(tenantId: string | null | undefined) {
  if (!tenantId) return [];
  return users.value.filter((user) =>
    (user.memberships ?? []).some((membership) => membership.tenantId === tenantId),
  );
}

function tenantGroups(tenantId: string | null | undefined) {
  if (!tenantId) return [];
  return permissionGroups.value.filter((group) => group.tenantId === tenantId);
}

function membershipRole(user: ManagedUser, tenantId: string) {
  return (user.memberships ?? []).find((membership) => membership.tenantId === tenantId)
    ?.role;
}

function userAssignedGroups(user: ManagedUser | null | undefined) {
  if (!user) return [];
  return (user.permissionGroupIds ?? [])
    .map((id) => permissionGroups.value.find((group) => group.id === id))
    .filter(Boolean) as PermissionGroup[];
}

function membershipPreview(user: ManagedUser) {
  const memberships = user.memberships ?? [];
  return { shown: memberships.slice(0, 2), hidden: Math.max(0, memberships.length - 2) };
}

function membershipTenantLabel(membership: ManagedUser['memberships'][number]) {
  return membership.tenantName || tenantName(membership.tenantId);
}

function membershipTenantCode(membership: ManagedUser['memberships'][number]) {
  return membership.tenantCode || tenantCode(membership.tenantId);
}

function groupPreview(user: ManagedUser) {
  const groups = userAssignedGroups(user);
  return { first: groups[0] ?? null, hidden: groups.slice(1) };
}

function userHaystack(user: ManagedUser) {
  const membershipText = (user.memberships ?? [])
    .map(
      (membership) =>
        `${membershipTenantLabel(membership)} ${membershipTenantCode(membership)} ${tenantRoleLabel(membership.role)}`,
    )
    .join(' ');
  const groupText = userAssignedGroups(user)
    .map((group) => group.name)
    .join(' ');
  return normalize(
    `${user.displayName} ${user.username} ${globalRoleLabel(user.globalRole)} ${membershipText} ${groupText}`,
  );
}

function groupHaystack(group: PermissionGroup) {
  const ruleText = groupRules(group)
    .map(
      (rule) =>
        `${resourceLabel(rule)} ${actionsLabel(rule.actions)} ${rule.filter || ''} ${(rule.columns ?? [])
          .map((column) => `${column.name ?? ''} ${column.mask || ''}`)
          .join(' ')}`,
    )
    .join(' ');
  return normalize(
    `${group.name} ${group.description || ''} ${tenantName(group.tenantId)} ${tenantCode(group.tenantId)} ${ruleText}`,
  );
}

function tenantHaystack(tenant: TenantSummary) {
  return normalize(
    `${tenant.name} ${tenant.code} ${tenant.description || ''} ${tenant.builtIn ? '内置空间' : '业务租户'}`,
  );
}

function buildCatalogDatabases(tables: Array<{ database: string; table: string }>) {
  const databases = new Map<string, string[]>();
  for (const table of tables) {
    if (!table.database || !table.table) continue;
    const names = databases.get(table.database) ?? [];
    if (!names.includes(table.table)) names.push(table.table);
    databases.set(table.database, names);
  }
  return [...databases.entries()].map(([name, tableNames]) => ({
    name,
    tables: tableNames,
  }));
}

async function load() {
  loading.value = true;
  error.value = '';
  permissionGroupError.value = '';
  catalogError.value = '';
  try {
    try {
      const [nextUsers, nextTenants] = await Promise.all([
        api.listUsers(),
        superAdmin.value ? api.listTenants() : Promise.resolve([] as TenantSummary[]),
      ]);
      users.value = nextUsers ?? [];
      tenants.value = nextTenants ?? [];
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : '权限数据加载失败';
      message.error(error.value);
    }

    const [groupsResult, catalogResult] = await Promise.allSettled([
      api.listPermissionGroups(
        superAdmin.value ? undefined : authState.currentTenantId,
      ),
      api.getLakehouseCatalogTables(),
    ]);
    if (groupsResult.status === 'fulfilled') {
      permissionGroups.value = groupsResult.value ?? [];
    } else {
      const cause = groupsResult.reason;
      permissionGroupError.value = `权限组加载失败，已保留当前权限组与用户绑定：${
        cause instanceof Error ? cause.message : '未知错误'
      }`;
      message.warning(permissionGroupError.value);
    }
    if (catalogResult.status === 'fulfilled') {
      catalogDatabases.value = buildCatalogDatabases(catalogResult.value ?? []);
    } else {
      const cause = catalogResult.reason;
      catalogError.value = `库表候选加载失败，已保留当前候选：${
        cause instanceof Error ? cause.message : '未知错误'
      }`;
      message.warning(catalogError.value);
    }
    if (
      groupTenantFilter.value !== 'all' &&
      !tenants.value.some((tenant) => tenant.id === groupTenantFilter.value)
    ) {
      groupTenantFilter.value = 'all';
    }
  } finally {
    loading.value = false;
  }
}

function createMembership(
  tenantId = authState.currentTenantId || tenantOptions.value[0]?.id || '',
  role: 'admin' | 'member' = 'member',
): MembershipRow {
  return { key: `${Date.now()}-${Math.random()}`, tenantId, role };
}

function createRule(): PermissionRuleRow {
  return {
    id: `${Date.now()}-${Math.random()}`,
    database: '',
    table: '',
    actions: ['select'],
    actionPreset: 'read',
    activeTab: 'permission',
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
  if (next === 'manage') {
    rule.actions = ['select', 'insert', 'update', 'delete', 'drop'];
  }
}

function columnMode(column: DataPermissionColumn): ColumnMode {
  if (column.allow === false) return 'hidden';
  if (column.mask?.trim()) return 'mask';
  return 'visible';
}

function normalizeColumn(
  column: DataPermissionColumn,
  index: number,
): PermissionColumnRow {
  return {
    ...column,
    key: `${Date.now()}-${index}-${Math.random()}`,
    mode: columnMode(column),
    maskEnvironment: { user: column.maskEnvironment?.user ?? '' },
  };
}

function addMembership() {
  if (!superAdmin.value) return;
  const used = new Set(userForm.memberships.map((membership) => membership.tenantId));
  const candidate = tenantOptions.value.find((tenant) => !used.has(tenant.id));
  if (!candidate) return;
  userForm.memberships.push(createMembership(candidate.id));
}

function removeMembership(index: number) {
  if (userForm.memberships.length <= 1) return;
  userForm.memberships.splice(index, 1);
  pruneUserGroups();
}

function isTenantUsedByOther(index: number, tenantId: string) {
  return userForm.memberships.some(
    (membership, membershipIndex) =>
      membershipIndex !== index && membership.tenantId === tenantId,
  );
}

function pruneUserGroups() {
  const tenantIds = new Set(
    userForm.memberships.map((membership) => membership.tenantId),
  );
  userForm.permissionGroupIds = userForm.permissionGroupIds.filter((id) => {
    const group = permissionGroups.value.find((item) => item.id === id);
    return !group || tenantIds.has(group.tenantId);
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
  const nextMode: ColumnMode =
    mode === 'hidden' || mode === 'mask' ? mode : 'visible';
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
  const tables = tablesForDatabase(database).filter((table) => table !== '*');
  if (rule.table && rule.table !== '*' && tables.includes(rule.table)) return;
  rule.table = tables[0] ?? '*';
}

function tablesForDatabase(database: string, currentTable = '') {
  if (!database) return [];
  if (database === '*') return ['*'];
  const tables = [
    '*',
    ...(catalogDatabases.value.find((item) => item.name === database)?.tables ?? []),
  ];
  if (currentTable && !tables.includes(currentTable)) tables.push(currentTable);
  return tables;
}

function databaseOptionsFor(rule: PermissionRuleRow) {
  const names = catalogDatabases.value.map((database) => database.name);
  if (rule.database && rule.database !== '*' && !names.includes(rule.database)) {
    names.push(rule.database);
  }
  return ['*', ...names];
}

function ruleFilterTabLabel(rule: PermissionRuleRow) {
  return rule.filter?.trim() ? '行过滤 · 1' : '行过滤';
}

function ruleColumnsTabLabel(rule: PermissionRuleRow) {
  return rule.columns.length ? `列配置 · ${rule.columns.length}` : '列配置';
}

function resetTenantForm() {
  Object.assign(tenantForm, { code: '', name: '', description: '' });
}

function openUserView(user: ManagedUser) {
  drawerKind.value = 'user';
  drawerMode.value = 'view';
  drawerId.value = user.id;
  drawerOpen.value = true;
}

function openUserEdit(user: ManagedUser) {
  if (!canManageUser(user)) {
    message.warning('租户管理员不能修改超级管理员账号');
    return;
  }
  drawerKind.value = 'user';
  drawerMode.value = 'edit';
  drawerId.value = user.id;
  Object.assign(userForm, {
    username: user.username,
    displayName: user.displayName,
    password: '',
    globalRole: user.globalRole,
    sessionNeverExpires: Boolean(user.sessionNeverExpires),
    memberships: user.memberships?.length
      ? user.memberships.map((membership) =>
          createMembership(membership.tenantId, membership.role),
        )
      : [createMembership()],
    permissionGroupIds: [...(user.permissionGroupIds ?? [])],
  });
  drawerOpen.value = true;
}

function openCreateUser() {
  drawerKind.value = 'user';
  drawerMode.value = 'create';
  drawerId.value = null;
  Object.assign(userForm, {
    username: '',
    displayName: '',
    password: '',
    globalRole: 'user',
    sessionNeverExpires: false,
    memberships: [createMembership()],
    permissionGroupIds: [],
  });
  drawerOpen.value = true;
}

function openGroupView(group: PermissionGroup) {
  drawerKind.value = 'group';
  drawerMode.value = 'view';
  drawerId.value = group.id;
  drawerOpen.value = true;
}

function openGroupEdit(group: PermissionGroup) {
  drawerKind.value = 'group';
  drawerMode.value = 'edit';
  drawerId.value = group.id;
  Object.assign(groupForm, {
    tenantId: group.tenantId,
    name: group.name,
    description: group.description,
    rules: groupRules(group).map((rule) => {
      const columns = (rule.columns ?? [])
        .filter((column) => column.name?.trim())
        .map(normalizeColumn);
      return {
        ...rule,
        actions: [...(rule.actions ?? [])],
        actionPreset: actionPreset(rule.actions ?? []),
        activeTab: columns.length ? 'columns' : rule.filter?.trim() ? 'row' : 'permission',
        columns,
        filterEnvironment: { user: rule.filterEnvironment?.user ?? '' },
      } as PermissionRuleRow;
    }),
  });
  drawerOpen.value = true;
}

function openCreateGroup() {
  drawerKind.value = 'group';
  drawerMode.value = 'create';
  drawerId.value = null;
  const defaultTenantId =
    groupTenantFilter.value !== 'all'
      ? groupTenantFilter.value
      : authState.currentTenantId && tenantOptions.value.some((tenant) => tenant.id === authState.currentTenantId)
        ? authState.currentTenantId
        : tenantOptions.value[0]?.id ?? '';
  Object.assign(groupForm, {
    tenantId: defaultTenantId,
    name: '',
    description: '',
    rules: [createRule()],
  });
  drawerOpen.value = true;
}

function openTenantView(tenant: TenantSummary) {
  if (!superAdmin.value) return;
  drawerKind.value = 'tenant';
  drawerMode.value = 'view';
  drawerId.value = tenant.id;
  drawerOpen.value = true;
}

function openTenantEdit(tenant: TenantSummary) {
  if (!superAdmin.value) return;
  drawerKind.value = 'tenant';
  drawerMode.value = 'edit';
  drawerId.value = tenant.id;
  Object.assign(tenantForm, {
    code: tenant.code,
    name: tenant.name,
    description: tenant.description,
  });
  drawerOpen.value = true;
}

function openCreateTenant() {
  if (!superAdmin.value) return;
  drawerKind.value = 'tenant';
  drawerMode.value = 'create';
  drawerId.value = null;
  resetTenantForm();
  drawerOpen.value = true;
}

function closeDrawer() {
  drawerOpen.value = false;
}

function switchDrawerToEdit() {
  if (drawerKind.value === 'user' && selectedUser.value) {
    openUserEdit(selectedUser.value);
    return;
  }
  if (drawerKind.value === 'group' && selectedGroup.value) {
    openGroupEdit(selectedGroup.value);
    return;
  }
  if (drawerKind.value === 'tenant' && selectedTenant.value) {
    openTenantEdit(selectedTenant.value);
  }
}

function onPrimaryAction() {
  if (activeView.value === 'groups') openCreateGroup();
  else if (activeView.value === 'tenants') openCreateTenant();
  else openCreateUser();
}

function setView(view: ViewKey) {
  if (view === 'tenants' && !superAdmin.value) return;
  if (activeView.value === view) return;
  activeView.value = view;
  const query = { ...route.query };
  if (view === 'members') {
    delete query.tab;
  } else {
    query.tab = view;
  }
  void router.replace({ path: route.path, query });
}

function syncViewFromRoute() {
  if (route.name !== 'LakehouseAccess') return;
  const next = routeView();
  if (activeView.value !== next) activeView.value = next;
}

function clearCurrentFilters() {
  queries[activeView.value] = '';
  if (activeView.value === 'members') roleFilter.value = 'all';
  if (activeView.value === 'groups') groupTenantFilter.value = 'all';
}

function resetFiltersForView(view: ViewKey) {
  queries[view] = '';
  if (view === 'members') roleFilter.value = 'all';
  if (view === 'groups') groupTenantFilter.value = 'all';
}

async function submitTenant() {
  if (!tenantForm.name.trim() || !tenantForm.code.trim()) {
    message.warning('请输入租户名称和编码');
    return;
  }
  const isEdit = drawerMode.value === 'edit' && Boolean(drawerId.value);
  saving.value = true;
  try {
    if (isEdit) {
      await api.updateTenant(drawerId.value as string, {
        name: tenantForm.name.trim(),
        description: tenantForm.description.trim(),
      });
      message.success('租户已更新');
    } else {
      await api.createTenant({
        code: tenantForm.code.trim(),
        name: tenantForm.name.trim(),
        description: tenantForm.description.trim(),
      });
      message.success('租户已创建');
    }
    closeDrawer();
    if (!isEdit) resetFiltersForView('tenants');
    await load();
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '租户保存失败');
  } finally {
    saving.value = false;
  }
}

async function submitUser() {
  const isEdit = drawerMode.value === 'edit' && Boolean(drawerId.value);
  if (
    !userForm.displayName.trim() ||
    (!isEdit && (!userForm.username.trim() || !userForm.password))
  ) {
    message.warning('请填写显示名称、账号和密码');
    return;
  }
  const memberships = userForm.memberships
    .filter((membership) => membership.tenantId)
    .map(({ tenantId, role }) => ({ tenantId, role }));
  if (!memberships.length) {
    message.warning('请至少分配一个租户');
    return;
  }
  const seenTenants = new Set<string>();
  for (const membership of memberships) {
    if (seenTenants.has(membership.tenantId)) {
      message.warning('同一账号不能重复加入同一租户');
      return;
    }
    seenTenants.add(membership.tenantId);
  }
  const permissionGroupIds = [...new Set(userForm.permissionGroupIds)];
  for (const groupId of permissionGroupIds) {
    const group = permissionGroups.value.find((item) => item.id === groupId);
    if (!group) {
      if (permissionGroupError.value) continue;
      message.warning('所选权限组不存在或已失效，请重新选择后再保存');
      return;
    }
    if (!seenTenants.has(group.tenantId)) {
      message.warning(`权限组“${group.name}”不属于所选成员租户，请调整后再保存`);
      return;
    }
  }
  saving.value = true;
  try {
    const globalRole = superAdmin.value
      ? userForm.globalRole
      : (isEdit ? selectedUser.value?.globalRole ?? 'user' : 'user');
    if (isEdit) {
      const payload: UpdateUserPayload = {
        displayName: userForm.displayName.trim(),
        password: userForm.password || undefined,
        globalRole,
        sessionNeverExpires: userForm.sessionNeverExpires,
        memberships,
        permissionGroupIds,
      };
      await api.updateUser(drawerId.value as string, payload);
      message.success('账号已更新');
    } else {
      const payload: CreateUserPayload = {
        username: userForm.username.trim(),
        displayName: userForm.displayName.trim(),
        password: userForm.password,
        globalRole,
        sessionNeverExpires: userForm.sessionNeverExpires,
        memberships,
        permissionGroupIds,
      };
      await api.createUser(payload);
      message.success('账号已创建');
    }
    closeDrawer();
    if (!isEdit) resetFiltersForView('members');
    await load();
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '账号保存失败');
  } finally {
    saving.value = false;
  }
}

async function submitGroup() {
  if (!groupForm.name.trim() || !groupForm.tenantId) {
    message.warning('请填写权限组名称并选择租户');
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
  const seenRuleResources = new Set<string>();
  for (const rule of groupForm.rules) {
    const resource = `${rule.database}\u0000${rule.table}`;
    if (seenRuleResources.has(resource)) {
      message.warning(`同一库表“${resourceLabel(rule)}”只能配置一条规则`);
      return;
    }
    seenRuleResources.add(resource);
    const seenColumnNames = new Set<string>();
    for (const column of rule.columns) {
      const name = column.name.trim();
      if (!name) {
        message.warning('列处理必须填写非空列名');
        return;
      }
      if (seenColumnNames.has(name)) {
        message.warning(
          `规则 ${resourceLabel(rule)} 中的列“${name}”不能重名`,
        );
        return;
      }
      seenColumnNames.add(name);
      if (column.mode === 'mask' && !column.mask?.trim()) {
        message.warning(`列“${name}”选择脱敏时必须填写脱敏表达式`);
        return;
      }
    }
  }
  const isEdit = drawerMode.value === 'edit' && Boolean(drawerId.value);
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
            column.mode === 'mask' ? column.mask?.trim() || undefined : undefined,
          maskEnvironment:
            column.mode === 'mask' && column.maskEnvironment.user.trim()
              ? { user: column.maskEnvironment.user.trim() }
              : undefined,
        })),
      })),
    };
    if (isEdit) {
      await api.updatePermissionGroup(drawerId.value as string, payload);
      message.success('权限组已更新');
    } else {
      await api.createPermissionGroup(payload);
      message.success('权限组已创建');
    }
    closeDrawer();
    if (!isEdit) resetFiltersForView('groups');
    await load();
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '权限组保存失败');
  } finally {
    saving.value = false;
  }
}

function submitDrawer() {
  if (drawerKind.value === 'user') return submitUser();
  if (drawerKind.value === 'group') return submitGroup();
  return submitTenant();
}

function confirmDeleteTenant(tenant: TenantSummary) {
  if (tenant.builtIn) return;
  Modal.confirm({
    title: '删除租户',
    content: `确认删除“${tenant.name}”吗？当前租户必须没有成员和资源。`,
    okType: 'danger',
    okText: '确认删除',
    cancelText: '取消',
    async onOk() {
      try {
        await api.deleteTenant(tenant.id);
        message.success('租户已删除');
        closeDrawer();
        await load();
      } catch (cause) {
        message.error(cause instanceof Error ? cause.message : '租户删除失败');
        throw cause;
      }
    },
  });
}

function confirmDeleteUser(user: ManagedUser) {
  if (!canDeleteUser(user)) {
    message.warning(
      user.globalRole === 'super_admin'
        ? '超级管理员账号不允许直接删除'
        : '当前登录账号不允许删除自己',
    );
    return;
  }
  Modal.confirm({
    title: superAdmin.value ? '删除账号' : '移出成员',
    content: `确认处理账号“${user.displayName}（${user.username}）”吗？`,
    okType: 'danger',
    okText: '确认',
    cancelText: '取消',
    async onOk() {
      try {
        await api.deleteUser(user.id);
        message.success(superAdmin.value ? '账号已删除' : '成员已移出');
        closeDrawer();
        await load();
      } catch (cause) {
        message.error(cause instanceof Error ? cause.message : '账号处理失败');
        throw cause;
      }
    },
  });
}

function confirmDeleteGroup(group: PermissionGroup) {
  Modal.confirm({
    title: '删除权限组',
    content: `删除“${group.name}”后，组内用户将失去这组库表权限。确认继续吗？`,
    okType: 'danger',
    okText: '确认删除',
    cancelText: '取消',
    async onOk() {
      try {
        await api.deletePermissionGroup(group.id);
        message.success('权限组已删除');
        closeDrawer();
        await load();
      } catch (cause) {
        message.error(cause instanceof Error ? cause.message : '权限组删除失败');
        throw cause;
      }
    },
  });
}

function deleteCurrent() {
  if (drawerKind.value === 'user' && selectedUser.value) {
    confirmDeleteUser(selectedUser.value);
  } else if (drawerKind.value === 'group' && selectedGroup.value) {
    confirmDeleteGroup(selectedGroup.value);
  } else if (drawerKind.value === 'tenant' && selectedTenant.value) {
    confirmDeleteTenant(selectedTenant.value);
  }
}

watch(() => route.query.tab, syncViewFromRoute);
onActivated(syncViewFromRoute);
watch(
  () => authState.currentTenantId,
  () => {
    drawerOpen.value = false;
    drawerId.value = null;
    users.value = [];
    permissionGroups.value = [];
    tenants.value = [];
    catalogDatabases.value = [];
    error.value = '';
    permissionGroupError.value = '';
    catalogError.value = '';
    void load();
  },
);
onMounted(load);
</script>

<template>
  <Page title="租户与权限">
    <div class="access-workspace">
      <div class="access-toolbar">
        <div class="access-tabs" role="tablist" aria-label="管理视图">
          <button
            v-for="tab in visibleTabs"
            :key="tab.key"
            :aria-selected="activeView === tab.key"
            :class="['access-tab', activeView === tab.key ? 'is-active' : '']"
            role="tab"
            type="button"
            @click="setView(tab.key)"
          >
            {{ tab.label }}
            <span class="access-tab-count">{{ tab.count }}</span>
          </button>
        </div>
        <div class="access-tools">
          <a-input
            v-model:value="currentQuery"
            allow-clear
            class="access-search"
            :placeholder="searchPlaceholder"
          >
            <template #prefix>
              <SearchOutlined />
            </template>
          </a-input>
          <a-select
            v-if="activeView === 'members'"
            v-model:value="roleFilter"
            class="access-filter"
            aria-label="按全局角色筛选"
          >
            <a-select-option value="all">全部角色</a-select-option>
            <a-select-option value="super_admin">超级管理员</a-select-option>
            <a-select-option value="user">普通账号</a-select-option>
          </a-select>
          <a-select
            v-if="activeView === 'groups' && superAdmin"
            v-model:value="groupTenantFilter"
            class="access-filter"
            aria-label="按所属租户筛选"
          >
            <a-select-option value="all">全部租户</a-select-option>
            <a-select-option
              v-for="tenant in tenants"
              :key="tenant.id"
              :value="tenant.id"
            >
              {{ tenant.name }}
            </a-select-option>
          </a-select>
          <Button :loading="loading" @click="load">刷新</Button>
          <Button type="primary" @click="onPrimaryAction">{{ primaryLabel }}</Button>
        </div>
      </div>

      <a-alert v-if="error" :message="error" class="access-alert" show-icon type="error" />
      <a-alert
        v-if="permissionGroupError && activeView === 'groups'"
        :message="permissionGroupError"
        class="access-alert"
        show-icon
        type="warning"
      />

      <div class="access-table-wrap">
        <a-spin :spinning="loading">
          <template v-if="activeView === 'members'">
            <div v-if="filteredUsers.length" class="table-scroll">
              <table aria-label="账号列表" class="access-table members">
                <colgroup>
                  <col style="width: 22%" />
                  <col style="width: 11%" />
                  <col style="width: 23%" />
                  <col style="width: 17%" />
                  <col style="width: 12%" />
                  <col style="width: 15%" />
                </colgroup>
                <thead>
                  <tr>
                    <th scope="col">账号</th>
                    <th scope="col">全局角色</th>
                    <th scope="col">租户关系</th>
                    <th scope="col">权限组</th>
                    <th scope="col">最近登录</th>
                    <th scope="col"><span class="sr-only">操作</span></th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="user in filteredUsers"
                    :key="user.id"
                    @click="openUserView(user)"
                  >
                    <td>
                      <div class="account-cell">
                        <span aria-hidden="true" class="avatar">{{ initialOf(user.displayName) }}</span>
                        <div class="account-meta">
                          <div class="account-name" :title="user.displayName">{{ user.displayName }}</div>
                          <div class="account-username" :title="user.username">{{ user.username }}</div>
                        </div>
                      </div>
                    </td>
                    <td>
                      <span :class="['badge', user.globalRole === 'super_admin' ? 'badge-super' : 'badge-user']">
                        {{ globalRoleLabel(user.globalRole) }}
                      </span>
                    </td>
                    <td>
                      <div v-if="user.memberships?.length" class="rel-cell">
                        <div
                          v-for="(membership, index) in membershipPreview(user).shown"
                          :key="`${user.id}-${membership.tenantId}`"
                          class="rel-line"
                        >
                          <span class="rel-tenant" :title="membershipTenantLabel(membership)">
                            {{ membershipTenantLabel(membership) }}
                          </span>
                          <span :class="['role-pill', membership.role === 'admin' ? 'is-admin' : 'is-member']">
                            {{ membership.role === 'admin' ? '管理员' : '成员' }}
                          </span>
                          <span
                            v-if="index === membershipPreview(user).shown.length - 1 && membershipPreview(user).hidden"
                            class="more-ref"
                            :title="`另有 ${membershipPreview(user).hidden} 个租户`"
                          >
                            +{{ membershipPreview(user).hidden }}
                          </span>
                        </div>
                      </div>
                      <span v-else class="unassigned">未加入</span>
                    </td>
                    <td>
                      <div v-if="userAssignedGroups(user).length" class="grp-cell">
                        <span class="tag-group" :title="groupPreview(user).first?.name">
                          {{ groupPreview(user).first?.name }}
                        </span>
                        <span
                          v-if="groupPreview(user).hidden.length"
                          class="more-ref"
                          :title="`另有 ${groupPreview(user).hidden.length} 个权限组：${groupPreview(user).hidden.map((group) => group.name).join('、')}`"
                        >
                          +{{ groupPreview(user).hidden.length }}
                        </span>
                      </div>
                      <span v-else class="unassigned">未分配</span>
                    </td>
                    <td>
                      <span :class="['cell-time', user.lastLoginAt ? '' : 'is-empty']">
                        {{ user.lastLoginAt ? formatDate(user.lastLoginAt) : '从未登录' }}
                      </span>
                    </td>
                    <td>
                      <div class="row-actions">
                        <button
                          :disabled="!canManageUser(user)"
                          :title="canManageUser(user) ? undefined : '租户管理员不能编辑超级管理员账号'"
                          class="row-action is-primary"
                          type="button"
                          @click.stop="openUserEdit(user)"
                        >
                          编辑
                        </button>
                        <button
                          aria-label="查看账号"
                          class="row-action"
                          type="button"
                          @click.stop="openUserView(user)"
                        >
                          查看
                        </button>
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div v-else class="empty-state">
              <span>{{ emptyText }}</span>
              <Button v-if="hasActiveFilters" size="small" @click="clearCurrentFilters">清除筛选</Button>
            </div>
          </template>

          <template v-else-if="activeView === 'groups'">
            <div v-if="filteredGroups.length" class="table-scroll">
              <table aria-label="权限组列表" class="access-table groups">
                <colgroup>
                  <col style="width: 22%" />
                  <col style="width: 12%" />
                  <col style="width: 40%" />
                  <col style="width: 10%" />
                  <col style="width: 16%" />
                </colgroup>
                <thead>
                  <tr>
                    <th scope="col">权限组</th>
                    <th scope="col">所属租户</th>
                    <th scope="col">库表权限</th>
                    <th scope="col">成员</th>
                    <th scope="col"><span class="sr-only">操作</span></th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="group in filteredGroups"
                    :key="group.id"
                    @click="openGroupView(group)"
                  >
                    <td>
                      <div class="cell-primary" :title="group.name">{{ group.name }}</div>
                      <div v-if="group.description" class="cell-sub" :title="group.description">
                        {{ group.description }}
                      </div>
                    </td>
                    <td>
                      <div class="tenant-cell">
                        <span :class="['tenant-dot', tenantToneClass(group.tenantId)]" aria-hidden="true"></span>
                        <span class="tenant-cell-name" :title="tenantName(group.tenantId)">
                          {{ tenantName(group.tenantId) }}
                        </span>
                      </div>
                    </td>
                    <td>
                      <div class="scope-resources">
                        <template v-if="groupRules(group).length">
                          <span
                            v-for="resource in permissionRuleResources(group).slice(0, 2)"
                            :key="resource"
                            class="res-chip"
                            :title="resource"
                          >
                            {{ resource }}
                          </span>
                          <span
                            v-if="permissionRuleResources(group).length > 2"
                            class="more-ref"
                            :title="`另有 ${permissionRuleResources(group).length - 2} 条规则`"
                          >
                            +{{ permissionRuleResources(group).length - 2 }}
                          </span>
                        </template>
                        <span v-else class="muted">未配置规则</span>
                      </div>
                      <div v-if="groupRules(group).length" class="scope-meta">
                        <span class="scope-actions">{{ actionsLabel(unionActions(groupRules(group))) || '未配置操作' }}</span>
                        <span v-if="permissionGroupFilterCount(group)" class="ctl ctl-filter">
                          行过滤 {{ permissionGroupFilterCount(group) }}
                        </span>
                        <span v-if="permissionGroupMaskCount(group)" class="ctl ctl-mask">
                          脱敏 {{ permissionGroupMaskCount(group) }}
                        </span>
                        <span v-if="permissionGroupHiddenCount(group)" class="ctl ctl-hidden">
                          隐藏 {{ permissionGroupHiddenCount(group) }}
                        </span>
                      </div>
                    </td>
                    <td>
                      <span class="cell-count">{{ groupMemberCount(group) }} 人</span>
                    </td>
                    <td>
                      <div class="row-actions">
                        <button
                          aria-label="编辑权限组"
                          class="row-action is-primary"
                          type="button"
                          @click.stop="openGroupEdit(group)"
                        >
                          编辑
                        </button>
                        <button
                          aria-label="查看权限组"
                          class="row-action"
                          type="button"
                          @click.stop="openGroupView(group)"
                        >
                          查看
                        </button>
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div v-else class="empty-state">
              <span>{{ emptyText }}</span>
              <Button v-if="hasActiveFilters" size="small" @click="clearCurrentFilters">清除筛选</Button>
            </div>
          </template>

          <template v-else>
            <div v-if="filteredTenants.length" class="table-scroll">
              <table aria-label="租户列表" class="access-table tenants">
                <colgroup>
                  <col style="width: 21%" />
                  <col style="width: 10%" />
                  <col style="width: 9%" />
                  <col style="width: 9%" />
                  <col style="width: 17%" />
                  <col style="width: 18%" />
                  <col style="width: 16%" />
                </colgroup>
                <thead>
                  <tr>
                    <th scope="col">租户</th>
                    <th scope="col">类型</th>
                    <th scope="col">账号成员</th>
                    <th scope="col">权限组</th>
                    <th scope="col">数据资源</th>
                    <th scope="col">说明</th>
                    <th scope="col"><span class="sr-only">操作</span></th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="tenant in filteredTenants"
                    :key="tenant.id"
                    @click="openTenantView(tenant)"
                  >
                    <td>
                      <div class="cell-primary" :title="tenant.name">{{ tenant.name }}</div>
                      <div class="cell-sub mono" :title="tenant.code">{{ tenant.code }}</div>
                    </td>
                    <td>
                      <span :class="['badge', tenant.builtIn ? 'badge-builtin' : 'badge-custom']">
                        {{ tenant.builtIn ? '内置空间' : '业务租户' }}
                      </span>
                    </td>
                    <td>
                      <span class="cell-count">{{ tenantMembers(tenant.id).length }} 人</span>
                    </td>
                    <td>
                      <span class="cell-count">{{ tenantGroups(tenant.id).length }} 个</span>
                    </td>
                    <td>
                      <span class="res-summary">
                        <span><b>{{ tenant.sourceCount }}</b> 个数据源</span>
                        <span><b>{{ tenant.jobCount }}</b> 个任务</span>
                      </span>
                    </td>
                    <td class="col-desc">
                      <span v-if="tenant.description" class="desc-text" :title="tenant.description">
                        {{ tenant.description }}
                      </span>
                      <span v-else class="muted">—</span>
                    </td>
                    <td>
                      <div class="row-actions">
                        <button
                          aria-label="编辑租户"
                          class="row-action is-primary"
                          type="button"
                          @click.stop="openTenantEdit(tenant)"
                        >
                          编辑
                        </button>
                        <button
                          aria-label="查看租户"
                          class="row-action"
                          type="button"
                          @click.stop="openTenantView(tenant)"
                        >
                          查看
                        </button>
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div v-else class="empty-state">
              <span>{{ emptyText }}</span>
              <Button v-if="hasActiveFilters" size="small" @click="clearCurrentFilters">清除筛选</Button>
            </div>
          </template>
        </a-spin>
      </div>
    </div>

    <Drawer
      :open="drawerOpen"
      :title="drawerTitle"
      :width="drawerWidth"
      :destroy-on-close="false"
      @close="closeDrawer"
    >
      <template #title>
        <div class="drawer-heading">
          <h2>{{ drawerTitle }}</h2>
          <div v-if="drawerSub" class="drawer-sub">{{ drawerSub }}</div>
        </div>
      </template>

      <div v-if="drawerKind === 'user' && drawerMode === 'view' && selectedUser" class="drawer-content">
        <section class="drawer-section">
          <div class="section-head"><span class="section-title">账号</span></div>
          <div class="kv-grid">
            <div class="kv">
              <span class="kv-label">登录账号</span>
              <span class="kv-value mono">{{ selectedUser.username }}</span>
            </div>
            <div class="kv">
              <span class="kv-label">全局角色</span>
              <span class="kv-value">
                <span :class="['badge', selectedUser.globalRole === 'super_admin' ? 'badge-super' : 'badge-user']">
                  {{ globalRoleLabel(selectedUser.globalRole) }}
                </span>
              </span>
            </div>
            <div class="kv">
              <span class="kv-label">会话期限</span>
              <span class="kv-value">{{ selectedUser.sessionNeverExpires ? '永不过期' : '跟随系统默认期限' }}</span>
            </div>
            <div class="kv">
              <span class="kv-label">最近登录</span>
              <span class="kv-value">{{ selectedUser.lastLoginAt ? formatDate(selectedUser.lastLoginAt) : '从未登录' }}</span>
            </div>
            <div class="kv">
              <span class="kv-label">创建时间</span>
              <span class="kv-value">{{ formatDate(selectedUser.createdAt) }}</span>
            </div>
          </div>
        </section>

        <section class="drawer-section">
          <div class="section-head">
            <span class="section-title">
              租户关系<span class="section-count">{{ selectedUser.memberships?.length ?? 0 }}</span>
            </span>
          </div>
          <div v-if="selectedUser.memberships?.length" class="relation-list">
            <div
              v-for="membership in selectedUser.memberships"
              :key="membership.tenantId"
              class="relation-item"
            >
              <div class="relation-left">
                <span :class="['tenant-mark', tenantToneClass(membership.tenantId)]">
                  {{ initialOf(membershipTenantLabel(membership)) }}
                </span>
                <div class="relation-text">
                  <div class="tenant-name">{{ membershipTenantLabel(membership) }}</div>
                  <div class="tenant-code">{{ membershipTenantCode(membership) }}</div>
                </div>
              </div>
              <span :class="['tenant-role', membership.role === 'admin' ? 'is-admin' : 'is-member']">
                {{ tenantRoleLabel(membership.role) }}
              </span>
            </div>
          </div>
          <div v-else class="inline-empty">未加入租户</div>
        </section>

        <section class="drawer-section">
          <div class="section-head">
            <span class="section-title">
              权限组<span class="section-count">{{ userAssignedGroups(selectedUser).length }}</span>
            </span>
          </div>
          <div v-if="userAssignedGroups(selectedUser).length" class="assignment-list">
            <button
              v-for="group in userAssignedGroups(selectedUser)"
              :key="group.id"
              class="assignment-row"
              type="button"
              @click="openGroupView(group)"
            >
              <span class="assignment-main">
                <span class="tag-group">{{ group.name }}</span>
                <span class="assignment-meta">{{ tenantName(group.tenantId) }}</span>
              </span>
              <span aria-hidden="true" class="chev">›</span>
            </button>
          </div>
          <div v-else class="inline-empty">未分配权限组</div>
        </section>
      </div>

      <div v-else-if="drawerKind === 'user'" class="drawer-content">
        <a-form autocomplete="off" class="access-form" layout="vertical" @submit.prevent>
          <section class="drawer-section">
            <div class="section-head"><span class="section-title">账号信息</span></div>
            <div class="form-grid">
              <a-form-item label="显示名称" required>
                <a-input v-model:value="userForm.displayName" placeholder="例如 林书言" />
              </a-form-item>
              <a-form-item label="登录账号" required>
                <a-input
                  v-model:value="userForm.username"
                  :disabled="drawerMode === 'edit'"
                  placeholder="例如 lin.shuyan"
                />
              </a-form-item>
              <a-form-item class="full" :label="drawerMode === 'edit' ? '重置密码' : '初始密码'" :required="drawerMode !== 'edit'">
                <a-input-password
                  v-model:value="userForm.password"
                  :placeholder="drawerMode === 'edit' ? '留空则不修改' : '至少 8 位'"
                />
              </a-form-item>
              <a-form-item v-if="superAdmin" label="全局角色">
                <a-radio-group v-model:value="userForm.globalRole" button-style="solid">
                  <a-radio-button value="user">普通账号</a-radio-button>
                  <a-radio-button value="super_admin">超级管理员</a-radio-button>
                </a-radio-group>
              </a-form-item>
              <a-form-item label="会话永不过期">
                <div class="switch-row">
                  <a-switch v-model:checked="userForm.sessionNeverExpires" />
                </div>
              </a-form-item>
            </div>
          </section>

          <section class="drawer-section">
            <div class="section-head">
              <span class="section-title">
                租户关系<span class="section-count">{{ userForm.memberships.length }}</span>
              </span>
              <button
                v-if="superAdmin"
                :disabled="allTenantsUsed"
                class="link-btn"
                type="button"
                @click="addMembership"
              >
                + 添加租户
              </button>
            </div>
            <div class="membership-head" aria-hidden="true">
              <span>租户</span>
              <span>租户角色</span>
              <span></span>
            </div>
            <div class="membership-list">
              <div
                v-for="(membership, index) in userForm.memberships"
                :key="membership.key"
                class="membership-edit-row"
              >
                <a-select
                  v-model:value="membership.tenantId"
                  :disabled="!superAdmin"
                  placeholder="选择租户"
                  @change="pruneUserGroups"
                >
                  <a-select-option
                    v-for="tenant in tenantOptions"
                    :key="tenant.id"
                    :disabled="isTenantUsedByOther(index, tenant.id)"
                    :value="tenant.id"
                  >
                    {{ tenant.name }}
                  </a-select-option>
                </a-select>
                <a-select v-model:value="membership.role">
                  <a-select-option value="member">成员</a-select-option>
                  <a-select-option value="admin">租户管理员</a-select-option>
                </a-select>
                <Button
                  danger
                  :disabled="userForm.memberships.length <= 1"
                  type="text"
                  @click="removeMembership(index)"
                >
                  移除
                </Button>
              </div>
            </div>
          </section>

          <section class="drawer-section">
            <div class="section-head">
              <span class="section-title">
                权限组<span class="section-count">{{ availableUserGroups.length }}</span>
              </span>
            </div>
            <a-alert
              v-if="permissionGroupError"
              :message="permissionGroupError"
              class="form-alert"
              show-icon
              type="warning"
            />
            <div v-if="availableUserGroups.length" class="group-pick-list">
              <label
                v-for="group in availableUserGroups"
                :key="group.id"
                :class="['group-pick', usedUserGroupIds.has(group.id) ? 'is-picked' : '']"
              >
                <input
                  v-model="userForm.permissionGroupIds"
                  :value="group.id"
                  type="checkbox"
                />
                <span aria-hidden="true" class="pick-check">✓</span>
                <span>{{ group.name }}</span>
                <span class="pick-tenant">{{ tenantName(group.tenantId) }}</span>
              </label>
            </div>
            <div v-else class="inline-empty">暂无可分配权限组</div>
          </section>
        </a-form>
      </div>

      <div v-else-if="drawerKind === 'group' && drawerMode === 'view' && selectedGroup" class="drawer-content">
        <p v-if="selectedGroup.description" class="drawer-lead">{{ selectedGroup.description }}</p>
        <section class="drawer-section">
          <div class="meta-grid">
            <div class="meta-item">
              <span class="kv-label">所属租户</span>
              <span class="kv-value">{{ tenantName(selectedGroup.tenantId) }}</span>
            </div>
            <div class="meta-item">
              <span class="kv-label">已绑定成员</span>
              <span class="kv-value">{{ groupMemberCount(selectedGroup) }} 人</span>
            </div>
            <div class="meta-item">
              <span class="kv-label">最近更新</span>
              <span class="kv-value">{{ formatDate(selectedGroup.updatedAt || selectedGroup.createdAt) }}</span>
            </div>
          </div>
        </section>

        <section class="drawer-section">
          <div class="section-head">
            <span class="section-title">
              权限规则<span class="section-count">{{ groupRules(selectedGroup).length }}</span>
            </span>
          </div>
          <div v-if="groupRules(selectedGroup).length" class="rule-list">
            <article
              v-for="(rule, index) in groupRules(selectedGroup)"
              :key="rule.id || index"
              class="rule-card"
            >
              <div class="rule-head">
                <code class="rule-resource">{{ resourceLabel(rule) }}</code>
                <div class="action-tags">
                  <span
                    v-for="action in orderedActions(rule.actions)"
                    :key="action"
                    class="act-tag"
                  >
                    {{ actionLabels[action] }}
                  </span>
                </div>
              </div>
              <div v-if="rule.filter?.trim()" class="rule-block">
                <span class="rule-block-label">行过滤</span>
                <div class="rule-block-body">
                  <code>{{ rule.filter }}</code>
                  <span v-if="rule.filterEnvironment?.user" class="rule-identity">
                    执行身份 <code>{{ rule.filterEnvironment.user }}</code>
                  </span>
                </div>
              </div>
              <div v-if="ruleColumns(rule).length" class="rule-block">
                <span class="rule-block-label">列配置</span>
                <div class="rule-block-body column-lines">
                  <div
                    v-for="column in ruleColumns(rule)"
                    :key="column.name"
                    class="rule-column-line"
                  >
                    <div class="rule-column-main">
                      <code class="rule-column-name">{{ column.name }}</code>
                      <span :class="['mode-tag', columnModeTone(column)]">
                        {{ columnModeLabel(column) }}
                      </span>
                    </div>
                    <div v-if="column.mask?.trim()" class="rule-column-extra">
                      <code>{{ column.mask }}</code>
                      <span v-if="column.maskEnvironment?.user" class="rule-identity">
                        执行身份 <code>{{ column.maskEnvironment.user }}</code>
                      </span>
                    </div>
                  </div>
                </div>
              </div>
            </article>
          </div>
          <div v-else class="inline-empty">暂无规则</div>
        </section>

        <section class="drawer-section">
          <div class="section-head">
            <span class="section-title">
              脱敏配置<span class="section-count">{{ maskedColumns(selectedGroup).length }}</span>
            </span>
          </div>
          <div v-if="maskedColumns(selectedGroup).length" class="mask-list">
            <div
              v-for="item in maskedColumns(selectedGroup)"
              :key="item.key"
              class="mask-item"
            >
              <div class="mask-item-main">
                <code class="mask-item-column">{{ item.column }}</code>
                <span class="mask-item-rule">{{ item.rule }}</span>
              </div>
              <div class="mask-item-detail">
                <code>{{ item.mask }}</code>
                <span v-if="item.user" class="rule-identity">
                  执行身份 <code>{{ item.user }}</code>
                </span>
              </div>
            </div>
          </div>
          <div v-else class="inline-empty">暂无脱敏列</div>
        </section>

        <section class="drawer-section">
          <div class="section-head">
            <span class="section-title">
              成员授权<span class="section-count">{{ groupMembers(selectedGroup.id).length }}</span>
            </span>
          </div>
          <div v-if="groupMembers(selectedGroup.id).length" class="member-list">
            <button
              v-for="user in groupMembers(selectedGroup.id)"
              :key="user.id"
              class="member-row"
              type="button"
              @click="openUserView(user)"
            >
              <span class="member-left">
                <span aria-hidden="true" class="avatar sm">{{ initialOf(user.displayName) }}</span>
                <span class="member-text">
                  <span class="member-name">{{ user.displayName }}</span>
                  <span class="member-username">{{ user.username }}</span>
                </span>
              </span>
              <span aria-hidden="true" class="chev">›</span>
            </button>
          </div>
          <div v-else class="inline-empty">暂无成员</div>
        </section>
      </div>

      <div v-else-if="drawerKind === 'group'" class="drawer-content">
        <a-form autocomplete="off" class="access-form" layout="vertical" @submit.prevent>
          <section class="drawer-section">
            <div class="section-head"><span class="section-title">基本信息</span></div>
            <div class="form-grid">
              <a-form-item label="权限组名称" required>
                <a-input v-model:value="groupForm.name" placeholder="例如 增长分析只读" />
              </a-form-item>
              <a-form-item label="所属租户" required>
                <a-select
                  v-model:value="groupForm.tenantId"
                  :disabled="!superAdmin || drawerMode === 'edit'"
                  placeholder="选择租户"
                >
                  <a-select-option
                    v-for="tenant in tenantOptions"
                    :key="tenant.id"
                    :value="tenant.id"
                  >
                    {{ tenant.name }}
                  </a-select-option>
                </a-select>
              </a-form-item>
              <a-form-item class="full" label="描述">
                <a-textarea
                  v-model:value="groupForm.description"
                  :auto-size="{ minRows: 2, maxRows: 4 }"
                  placeholder="简要说明使用场景"
                />
              </a-form-item>
            </div>
          </section>

          <section class="drawer-section">
            <div class="section-head">
              <span class="section-title">
                库表规则<span class="section-count">{{ groupForm.rules.length }}</span>
              </span>
              <button class="link-btn" type="button" @click="addRule">+ 添加规则</button>
            </div>
            <a-alert
              v-if="catalogError"
              :message="catalogError"
              class="form-alert"
              show-icon
              type="warning"
            />
            <div v-if="groupForm.rules.length" class="rule-edit-list">
              <div
                v-for="(rule, index) in groupForm.rules"
                :key="rule.id"
                class="rule-edit-card"
              >
                <div class="rule-edit-head">
                  <a-form-item class="mb-0" label="库">
                    <a-select
                      :value="rule.database"
                      placeholder="选择库"
                      show-search
                      @change="(value: string) => onRuleDatabaseChange(rule, value)"
                    >
                      <a-select-option
                        v-for="database in databaseOptionsFor(rule)"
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
                      :disabled="!rule.database"
                      placeholder="选择表"
                      show-search
                    >
                      <a-select-option
                        v-for="table in tablesForDatabase(rule.database, rule.table)"
                        :key="table"
                        :value="table"
                      >
                        {{ table === '*' ? '全部表' : table }}
                      </a-select-option>
                    </a-select>
                  </a-form-item>
                  <Button class="rule-remove" danger type="text" @click="removeRule(index)">移除</Button>
                </div>

                <a-tabs v-model:activeKey="rule.activeTab" class="rule-tabs" size="small">
                  <a-tab-pane key="permission" tab="操作权限">
                    <div class="rule-action-row">
                      <a-radio-group
                        v-model:value="rule.actionPreset"
                        button-style="solid"
                        @change="(event: { target: { value: string } }) => applyActionPreset(rule, event.target.value)"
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
                  </a-tab-pane>

                  <a-tab-pane key="row" :tab="ruleFilterTabLabel(rule)">
                    <div class="rule-field-grid">
                      <a-form-item class="mb-0" label="过滤条件">
                        <a-input
                          v-model:value="rule.filter"
                          placeholder="例如 tenant_id = 'growth'"
                        />
                      </a-form-item>
                      <a-form-item
                        v-if="rule.filter?.trim()"
                        class="mb-0"
                        label="执行身份"
                      >
                        <a-input
                          v-model:value="rule.filterEnvironment.user"
                          placeholder="可选"
                        />
                      </a-form-item>
                    </div>
                  </a-tab-pane>

                  <a-tab-pane key="columns" :tab="ruleColumnsTabLabel(rule)">
                    <div class="rule-column-actions">
                      <Button size="small" @click="addColumn(rule)">添加列</Button>
                      <Button size="small" type="dashed" @click="addColumn(rule, 'mask')">
                        添加脱敏列
                      </Button>
                    </div>
                    <div v-if="rule.columns.length" class="column-list">
                      <div
                        v-for="(column, columnIndex) in rule.columns"
                        :key="column.key"
                        :class="['column-row', `is-${column.mode}`]"
                      >
                        <a-form-item class="column-name mb-0" label="列名">
                          <a-input v-model:value="column.name" placeholder="例如 email" />
                        </a-form-item>
                        <a-form-item class="column-mode mb-0" label="处理方式">
                          <a-select
                            :value="column.mode"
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
                          class="column-mask mb-0"
                          label="脱敏表达式"
                        >
                          <a-input
                            v-model:value="column.mask"
                            placeholder="例如 substr(email, 1, 2) || '***'"
                          />
                        </a-form-item>
                        <a-form-item
                          v-if="column.mode === 'mask' && column.mask?.trim()"
                          class="column-identity mb-0"
                          label="执行身份"
                        >
                          <a-input
                            v-model:value="column.maskEnvironment.user"
                            placeholder="可选"
                          />
                        </a-form-item>
                        <Button
                          class="column-remove"
                          danger
                          type="text"
                          @click="removeColumn(rule, columnIndex)"
                        >
                          移除
                        </Button>
                      </div>
                    </div>
                    <div v-else class="inline-empty">暂无列处理</div>
                  </a-tab-pane>
                </a-tabs>
              </div>
            </div>
            <div v-else class="inline-empty">暂无规则</div>
          </section>
        </a-form>
      </div>

      <div v-else-if="drawerKind === 'tenant' && drawerMode === 'view' && selectedTenant" class="drawer-content">
        <p v-if="selectedTenant.description" class="drawer-lead">{{ selectedTenant.description }}</p>
        <section class="drawer-section">
          <div class="meta-grid cols-2">
            <div class="meta-item">
              <span class="kv-label">空间类型</span>
              <span class="kv-value">{{ selectedTenant.builtIn ? '内置空间' : '业务租户' }}</span>
            </div>
            <div class="meta-item">
              <span class="kv-label">租户编码</span>
              <span class="kv-value mono">{{ selectedTenant.code }}</span>
            </div>
            <div class="meta-item">
              <span class="kv-label">账号成员</span>
              <span class="kv-value">{{ tenantMembers(selectedTenant.id).length }} 人</span>
            </div>
            <div class="meta-item">
              <span class="kv-label">数据资源</span>
              <span class="kv-value">{{ selectedTenant.sourceCount }} 个数据源，{{ selectedTenant.jobCount }} 个任务</span>
            </div>
          </div>
        </section>

        <section class="drawer-section">
          <div class="section-head">
            <span class="section-title">
              账号成员<span class="section-count">{{ tenantMembers(selectedTenant.id).length }}</span>
            </span>
          </div>
          <div v-if="tenantMembers(selectedTenant.id).length" class="member-list">
            <button
              v-for="user in tenantMembers(selectedTenant.id)"
              :key="user.id"
              class="member-row"
              type="button"
              @click="openUserView(user)"
            >
              <span class="member-left">
                <span aria-hidden="true" class="avatar sm">{{ initialOf(user.displayName) }}</span>
                <span class="member-text">
                  <span class="member-name">{{ user.displayName }}</span>
                  <span class="member-username">{{ user.username }}</span>
                </span>
              </span>
              <span :class="['tenant-role', membershipRole(user, selectedTenant.id) === 'admin' ? 'is-admin' : 'is-member']">
                {{ membershipRole(user, selectedTenant.id) === 'admin' ? '租户管理员' : '成员' }}
              </span>
            </button>
          </div>
          <div v-else class="inline-empty">暂无成员</div>
        </section>

        <section class="drawer-section">
          <div class="section-head">
            <span class="section-title">
              权限组<span class="section-count">{{ tenantGroups(selectedTenant.id).length }}</span>
            </span>
          </div>
          <div v-if="tenantGroups(selectedTenant.id).length" class="assignment-list">
            <button
              v-for="group in tenantGroups(selectedTenant.id)"
              :key="group.id"
              class="assignment-row"
              type="button"
              @click="openGroupView(group)"
            >
              <span class="assignment-main">
                <span class="tag-group">{{ group.name }}</span>
                <span class="assignment-meta">{{ groupMemberCount(group) }} 人</span>
              </span>
              <span aria-hidden="true" class="chev">›</span>
            </button>
          </div>
          <div v-else class="inline-empty">暂无权限组</div>
        </section>
      </div>

      <div v-else class="drawer-content">
        <a-form autocomplete="off" class="access-form" layout="vertical" @submit.prevent>
          <section class="drawer-section">
            <div class="section-head"><span class="section-title">空间信息</span></div>
            <div class="form-grid">
              <a-form-item label="租户名称" required>
                <a-input v-model:value="tenantForm.name" placeholder="例如 华南业务组" />
              </a-form-item>
              <a-form-item label="租户编码" required>
                <a-input
                  v-model:value="tenantForm.code"
                  :disabled="drawerMode === 'edit'"
                  placeholder="例如 south-team"
                />
              </a-form-item>
              <a-form-item class="full" label="空间说明">
                <a-textarea
                  v-model:value="tenantForm.description"
                  :auto-size="{ minRows: 3, maxRows: 5 }"
                  placeholder="简要描述该租户的使用范围"
                />
              </a-form-item>
            </div>
          </section>
        </a-form>
      </div>

      <template #footer>
        <div class="drawer-footer">
          <div>
            <template v-if="drawerMode === 'view'">
              <Button
                danger
                :disabled="!currentDeletable"
                @click="deleteCurrent"
              >
                {{ deleteButtonLabel }}
              </Button>
            </template>
          </div>
          <div class="drawer-footer-actions">
            <template v-if="drawerMode === 'view'">
              <Button
                :disabled="!currentUserEditable"
                type="primary"
                @click="switchDrawerToEdit"
              >
                {{ editButtonLabel }}
              </Button>
            </template>
            <template v-else>
              <Button @click="closeDrawer">取消</Button>
              <Button :loading="saving" type="primary" @click="submitDrawer">{{ submitButtonLabel }}</Button>
            </template>
          </div>
        </div>
      </template>
    </Drawer>
  </Page>
</template>

<style scoped>
.access-workspace {
  min-width: 0;
  overflow: hidden;
  border: 1px solid hsl(var(--border));
  border-radius: 10px;
  background: hsl(var(--card));
  color: hsl(var(--foreground));
}

.access-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px 12px;
  padding: 8px 12px;
  border-bottom: 1px solid hsl(var(--border) / 0.65);
  background: hsl(var(--muted) / 0.28);
}

.access-tabs {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 3px;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
  background: hsl(var(--muted) / 0.55);
}

.access-tab {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 29px;
  padding: 0 11px;
  border: 0;
  border-radius: 6px;
  background: transparent;
  color: hsl(var(--muted-foreground));
  font-size: 12.5px;
  font-weight: 500;
  line-height: 1;
  white-space: nowrap;
  cursor: pointer;
  transition: background 0.14s ease, color 0.14s ease;
}

.access-tab:hover {
  background: hsl(var(--foreground) / 0.05);
  color: hsl(var(--foreground));
}

.access-tab.is-active {
  background: hsl(var(--card));
  color: hsl(var(--foreground));
  font-weight: 600;
  box-shadow: 0 1px 2px rgb(0 0 0 / 0.16);
}

.access-tab-count {
  display: inline-grid;
  place-items: center;
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: 999px;
  background: hsl(var(--muted));
  color: hsl(var(--muted-foreground));
  font-size: 10.5px;
  font-weight: 600;
  line-height: 1;
  font-variant-numeric: tabular-nums;
}

.access-tab.is-active .access-tab-count {
  background: hsl(var(--primary) / 0.16);
  color: hsl(var(--primary));
}

.access-tools {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  min-width: 0;
}

.access-search {
  width: 220px;
  max-width: 100%;
}

.access-filter {
  width: 116px;
}

.access-alert {
  margin: 12px 12px 0;
}

.access-table-wrap {
  min-width: 0;
  background: hsl(var(--card));
}

.table-scroll {
  overflow-x: auto;
}

.access-table {
  width: 100%;
  min-width: 880px;
  border-collapse: separate;
  border-spacing: 0;
  table-layout: fixed;
}

.access-table.members {
  min-width: 920px;
}

.access-table.groups {
  min-width: 860px;
}

.access-table.tenants {
  min-width: 920px;
}

.access-table thead th {
  height: 38px;
  padding: 0 12px;
  border-bottom: 1px solid hsl(var(--border));
  background: hsl(var(--card));
  color: hsl(var(--muted-foreground));
  font-size: 11.5px;
  font-weight: 600;
  letter-spacing: 0.03em;
  text-align: left;
  white-space: nowrap;
}

.access-table thead th:first-child,
.access-table tbody td:first-child {
  padding-left: 14px;
}

.access-table thead th:last-child,
.access-table tbody td:last-child {
  padding-right: 12px;
  text-align: right;
}

.access-table tbody tr {
  cursor: pointer;
  transition: background 0.12s ease;
}

.access-table tbody td {
  height: 58px;
  padding: 7px 10px;
  border-bottom: 1px solid hsl(var(--border) / 0.65);
  color: hsl(var(--foreground));
  font-size: 13px;
  vertical-align: middle;
}

.access-table tbody tr:hover {
  background: hsl(var(--muted) / 0.45);
}

.access-table tbody tr:last-child td {
  border-bottom: 0;
}

.access-table tbody td.col-desc {
  overflow: hidden;
}

.sr-only {
  position: absolute;
  width: 1px;
  height: 1px;
  padding: 0;
  margin: -1px;
  overflow: hidden;
  clip: rect(0, 0, 0, 0);
  white-space: nowrap;
  border: 0;
}

.row-actions {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  white-space: nowrap;
}

.row-action {
  display: inline-flex;
  align-items: center;
  height: 26px;
  padding: 0 6px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: hsl(var(--muted-foreground));
  font-size: 12.5px;
  font-weight: 550;
  line-height: 1;
  white-space: nowrap;
  cursor: pointer;
  transition: background 0.14s ease, color 0.14s ease;
}

.row-action.is-primary {
  color: hsl(var(--primary));
}

.row-action:hover:not(:disabled) {
  background: hsl(var(--primary) / 0.1);
  color: hsl(var(--primary));
}

.row-action:disabled {
  opacity: 0.4;
  cursor: not-allowed;
}

.avatar {
  display: inline-grid;
  place-items: center;
  width: 30px;
  height: 30px;
  flex: none;
  border: 1px solid hsl(var(--primary) / 0.24);
  border-radius: 8px;
  background: hsl(var(--primary) / 0.12);
  color: hsl(var(--primary));
  font-size: 12.5px;
  font-weight: 650;
  line-height: 1;
  user-select: none;
}

.avatar.sm {
  width: 24px;
  height: 24px;
  border-radius: 6px;
  font-size: 11px;
}

.account-cell {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.account-meta {
  min-width: 0;
}

.account-name,
.cell-primary {
  overflow: hidden;
  color: hsl(var(--foreground));
  font-size: 13.5px;
  font-weight: 600;
  line-height: 1.35;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.account-username {
  margin-top: 2px;
  overflow: hidden;
  color: hsl(var(--muted-foreground));
  font-family: 'SFMono-Regular', Menlo, Consolas, monospace;
  font-size: 11px;
  line-height: 1.2;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.cell-sub {
  margin-top: 3px;
  overflow: hidden;
  color: hsl(var(--muted-foreground));
  font-size: 11.5px;
  font-weight: 400;
  line-height: 1.3;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.cell-sub.mono,
.mono {
  font-family: 'SFMono-Regular', Menlo, Consolas, monospace;
}

.badge {
  display: inline-flex;
  align-items: center;
  height: 22px;
  padding: 0 7px;
  border: 1px solid transparent;
  border-radius: 5px;
  font-size: 11.5px;
  font-weight: 600;
  line-height: 1;
  white-space: nowrap;
}

.badge-super {
  border-color: hsl(var(--warning) / 0.35);
  background: hsl(var(--warning) / 0.14);
  color: hsl(var(--warning));
}

.badge-user,
.badge-builtin {
  border-color: hsl(var(--border));
  background: hsl(var(--muted) / 0.6);
  color: hsl(var(--muted-foreground));
  font-weight: 550;
}

.badge-custom {
  border-color: hsl(var(--primary) / 0.25);
  background: hsl(var(--primary) / 0.12);
  color: hsl(var(--primary));
  font-weight: 550;
}

.rel-cell {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 4px;
  min-width: 0;
}

.rel-line {
  display: flex;
  align-items: center;
  gap: 6px;
  max-width: 100%;
  min-width: 0;
  line-height: 1.2;
}

.rel-tenant {
  max-width: 118px;
  overflow: hidden;
  color: hsl(var(--foreground));
  font-size: 12.5px;
  font-weight: 500;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.role-pill,
.tenant-role {
  display: inline-flex;
  align-items: center;
  flex: none;
  height: 19px;
  padding: 0 5px;
  border: 1px solid transparent;
  border-radius: 4px;
  font-size: 10.5px;
  font-weight: 550;
  line-height: 1;
  white-space: nowrap;
}

.tenant-role {
  height: 24px;
  padding: 0 8px;
  border-radius: 5px;
  font-size: 11.5px;
}

.role-pill.is-admin,
.tenant-role.is-admin {
  border-color: hsl(var(--primary) / 0.25);
  background: hsl(var(--primary) / 0.13);
  color: hsl(var(--primary));
}

.role-pill.is-member,
.tenant-role.is-member {
  border-color: hsl(var(--border));
  background: hsl(var(--muted) / 0.6);
  color: hsl(var(--muted-foreground));
}

.more-ref {
  display: inline-flex;
  align-items: center;
  flex: none;
  height: 18px;
  padding: 0 5px;
  border: 1px solid hsl(var(--border));
  border-radius: 4px;
  background: hsl(var(--muted) / 0.45);
  color: hsl(var(--muted-foreground));
  font-size: 10.5px;
  font-weight: 600;
  line-height: 1;
  white-space: nowrap;
}

.grp-cell {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  overflow: hidden;
}

.tag-group {
  display: inline-block;
  max-width: 100%;
  height: 22px;
  padding: 0 7px;
  overflow: hidden;
  border: 1px solid hsl(var(--success) / 0.35);
  border-radius: 5px;
  background: hsl(var(--success) / 0.12);
  color: hsl(var(--success));
  font-size: 11.5px;
  font-weight: 500;
  line-height: 20px;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.grp-cell .tag-group {
  min-width: 0;
  flex: 0 1 auto;
}

.unassigned {
  display: inline-flex;
  align-items: center;
  height: 22px;
  padding: 0 7px;
  border: 1px dashed hsl(var(--border));
  border-radius: 5px;
  color: hsl(var(--muted-foreground));
  font-size: 11.5px;
  line-height: 1;
  white-space: nowrap;
}

.cell-time {
  color: hsl(var(--muted-foreground));
  font-size: 11.5px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.cell-time.is-empty {
  opacity: 0.72;
}

.cell-count {
  color: hsl(var(--foreground));
  font-size: 12.5px;
  font-variant-numeric: tabular-nums;
  white-space: nowrap;
}

.tenant-cell {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}

.tenant-cell-name {
  min-width: 0;
  overflow: hidden;
  color: hsl(var(--foreground));
  font-size: 12.5px;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.tenant-dot {
  width: 6px;
  height: 6px;
  flex: none;
  border-radius: 50%;
  background: hsl(var(--primary));
}

.tenant-dot.tone-teal {
  background: hsl(var(--success));
}

.tenant-dot.tone-violet {
  background: #9b7be0;
}

.scope-resources {
  display: flex;
  align-items: center;
  gap: 5px;
  min-width: 0;
  overflow: hidden;
}

.res-chip {
  display: inline-block;
  max-width: 154px;
  height: 21px;
  padding: 0 6px;
  overflow: hidden;
  border: 1px solid hsl(var(--border));
  border-radius: 5px;
  background: hsl(var(--muted) / 0.45);
  color: hsl(var(--foreground));
  font-family: 'SFMono-Regular', Menlo, Consolas, monospace;
  font-size: 11px;
  line-height: 19px;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.scope-meta {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 7px;
  min-width: 0;
  margin-top: 4px;
  line-height: 1.2;
}

.scope-actions {
  color: hsl(var(--muted-foreground));
  font-size: 11px;
  white-space: nowrap;
}

.ctl {
  display: inline-flex;
  align-items: center;
  height: 18px;
  padding: 0 5px;
  border: 1px solid transparent;
  border-radius: 4px;
  font-size: 10.5px;
  font-weight: 550;
  line-height: 1;
  white-space: nowrap;
}

.ctl-filter {
  border-color: hsl(var(--warning) / 0.3);
  background: hsl(var(--warning) / 0.12);
  color: hsl(var(--warning));
}

.ctl-mask {
  border-color: rgb(155 123 224 / 0.35);
  background: rgb(155 123 224 / 0.12);
  color: #9b7be0;
}

.ctl-hidden {
  border-color: hsl(var(--border));
  background: hsl(var(--muted) / 0.5);
  color: hsl(var(--muted-foreground));
}

.muted {
  color: hsl(var(--muted-foreground));
  font-size: 12px;
}

.res-summary {
  display: inline-flex;
  align-items: center;
  gap: 9px;
  color: hsl(var(--muted-foreground));
  font-size: 11.5px;
  white-space: nowrap;
}

.res-summary b {
  color: hsl(var(--foreground));
  font-weight: 600;
}

.desc-text {
  display: block;
  overflow: hidden;
  color: hsl(var(--muted-foreground));
  font-size: 12.5px;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 10px;
  min-height: 180px;
  padding: 28px 20px;
  color: hsl(var(--muted-foreground));
  font-size: 12.5px;
  text-align: center;
}

.drawer-heading {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.drawer-heading h2 {
  margin: 0;
  color: hsl(var(--foreground));
  font-size: 17px;
  font-weight: 650;
  line-height: 1.35;
  overflow-wrap: anywhere;
}

.drawer-sub {
  color: hsl(var(--muted-foreground));
  font-size: 11.5px;
  line-height: 1.4;
  overflow-wrap: anywhere;
}

.drawer-content {
  min-width: 0;
}

.drawer-section + .drawer-section {
  margin-top: 18px;
  padding-top: 18px;
  border-top: 1px solid hsl(var(--border) / 0.7);
}

.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 5px 10px;
  min-height: 22px;
  margin-bottom: 10px;
}

.section-title {
  color: hsl(var(--foreground));
  font-size: 13px;
  font-weight: 600;
  line-height: 1.4;
}

.section-count {
  margin-left: 5px;
  color: hsl(var(--muted-foreground));
  font-size: 11.5px;
  font-weight: 500;
}

.link-btn {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 3px 4px;
  border: 0;
  border-radius: 5px;
  background: transparent;
  color: hsl(var(--primary));
  font-size: 12px;
  font-weight: 550;
  line-height: 1.3;
  cursor: pointer;
}

.link-btn:hover {
  background: hsl(var(--primary) / 0.08);
}

.link-btn:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.inline-empty {
  color: hsl(var(--muted-foreground));
  font-size: 12px;
  line-height: 1.6;
}

.drawer-lead {
  margin: 0 0 12px;
  color: hsl(var(--foreground) / 0.82);
  font-size: 12.5px;
  line-height: 1.65;
  overflow-wrap: anywhere;
}

.kv-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px 18px;
}

.kv {
  min-width: 0;
}

.kv-label {
  display: block;
  margin-bottom: 3px;
  color: hsl(var(--muted-foreground));
  font-size: 11.5px;
  line-height: 1.35;
}

.kv-value {
  display: block;
  color: hsl(var(--foreground));
  font-size: 13px;
  font-weight: 500;
  line-height: 1.45;
  overflow-wrap: anywhere;
}

.kv-value.mono {
  font-size: 12px;
}

.relation-list,
.assignment-list,
.rule-list,
.member-list,
.mask-list {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.relation-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 9px 11px;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
  background: hsl(var(--muted) / 0.28);
}

.relation-left,
.member-left {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.relation-text {
  min-width: 0;
}

.tenant-mark {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  flex: none;
  border: 1px solid hsl(var(--primary) / 0.25);
  border-radius: 7px;
  background: hsl(var(--primary) / 0.12);
  color: hsl(var(--primary));
  font-size: 12px;
  font-weight: 650;
  line-height: 1;
  user-select: none;
}

.tenant-mark.tone-teal {
  border-color: hsl(var(--success) / 0.3);
  background: hsl(var(--success) / 0.12);
  color: hsl(var(--success));
}

.tenant-mark.tone-violet {
  border-color: rgb(155 123 224 / 0.3);
  background: rgb(155 123 224 / 0.12);
  color: #9b7be0;
}

.tenant-name {
  color: hsl(var(--foreground));
  font-size: 13px;
  font-weight: 600;
  line-height: 1.35;
  overflow-wrap: anywhere;
}

.tenant-code {
  margin-top: 2px;
  color: hsl(var(--muted-foreground));
  font-family: 'SFMono-Regular', Menlo, Consolas, monospace;
  font-size: 10.5px;
  line-height: 1.25;
  overflow-wrap: anywhere;
}

.assignment-row,
.member-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  width: 100%;
  padding: 8px 10px;
  border: 1px solid hsl(var(--border));
  border-radius: 7px;
  background: hsl(var(--muted) / 0.28);
  color: hsl(var(--foreground));
  text-align: left;
  cursor: pointer;
  transition: background 0.14s ease, border-color 0.14s ease;
}

.member-row {
  padding: 7px 9px;
}

.assignment-row:hover,
.member-row:hover {
  border-color: hsl(var(--primary) / 0.4);
  background: hsl(var(--muted) / 0.5);
}

.assignment-main {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.assignment-main .tag-group {
  flex: none;
  max-width: 230px;
}

.assignment-meta {
  overflow: hidden;
  color: hsl(var(--muted-foreground));
  font-size: 11.5px;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.chev {
  flex: none;
  margin-left: 2px;
  color: hsl(var(--muted-foreground));
  font-size: 16px;
  line-height: 1;
}

.member-text {
  min-width: 0;
}

.member-name {
  display: block;
  overflow: hidden;
  color: hsl(var(--foreground));
  font-size: 12.5px;
  font-weight: 550;
  line-height: 1.35;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.member-username {
  display: block;
  margin-top: 1px;
  overflow: hidden;
  color: hsl(var(--muted-foreground));
  font-family: 'SFMono-Regular', Menlo, Consolas, monospace;
  font-size: 10.5px;
  line-height: 1.25;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.meta-grid {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 9px;
}

.meta-grid.cols-2 {
  grid-template-columns: repeat(2, minmax(0, 1fr));
}

.meta-item {
  min-width: 0;
  padding: 9px 10px;
  border: 1px solid hsl(var(--border));
  border-radius: 7px;
  background: hsl(var(--muted) / 0.28);
}

.meta-item .kv-label {
  margin-bottom: 4px;
}

.meta-item .kv-value {
  font-size: 12.5px;
}

.rule-card {
  padding: 10px 11px;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
  background: hsl(var(--muted) / 0.28);
}

.rule-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 7px 10px;
}

.rule-resource {
  padding: 2px 6px;
  border: 1px solid hsl(var(--border));
  border-radius: 4px;
  background: hsl(var(--muted) / 0.5);
  color: hsl(var(--foreground));
  font-family: 'SFMono-Regular', Menlo, Consolas, monospace;
  font-size: 11.5px;
  line-height: 1.45;
  overflow-wrap: anywhere;
}

.action-tags {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px;
}

.act-tag {
  display: inline-flex;
  align-items: center;
  height: 19px;
  padding: 0 5px;
  border: 1px solid hsl(var(--primary) / 0.2);
  border-radius: 4px;
  background: hsl(var(--primary) / 0.1);
  color: hsl(var(--primary));
  font-size: 10.5px;
  line-height: 1;
  white-space: nowrap;
}

.rule-block {
  display: grid;
  grid-template-columns: 58px minmax(0, 1fr);
  gap: 8px;
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px dashed hsl(var(--border));
}

.rule-block-label {
  color: hsl(var(--muted-foreground));
  font-size: 11.5px;
  line-height: 1.55;
}

.rule-block-body {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 8px;
  min-width: 0;
  color: hsl(var(--muted-foreground));
  font-size: 11.5px;
  line-height: 1.55;
}

.rule-block-body.column-lines {
  align-items: stretch;
  flex-direction: column;
  flex-wrap: nowrap;
  gap: 6px;
}

.rule-block-body code,
.rule-identity code,
.rule-column-name,
.mask-item code {
  color: hsl(var(--foreground) / 0.88);
  font-family: 'SFMono-Regular', Menlo, Consolas, monospace;
  font-size: 11px;
  line-height: 1.55;
  overflow-wrap: anywhere;
}

.rule-identity {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: hsl(var(--muted-foreground));
  font-size: 11px;
}

.rule-column-line {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.rule-column-main {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  min-width: 0;
}

.rule-column-extra {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 8px;
  padding-left: 2px;
}

.rule-column-name {
  color: hsl(var(--foreground));
  font-weight: 550;
}

.mode-tag {
  display: inline-flex;
  align-items: center;
  height: 18px;
  padding: 0 5px;
  border: 1px solid hsl(var(--border));
  border-radius: 4px;
  background: hsl(var(--muted) / 0.45);
  color: hsl(var(--muted-foreground));
  font-size: 10.5px;
  line-height: 1;
  white-space: nowrap;
}

.mode-tag.is-visible {
  border-color: hsl(var(--success) / 0.3);
  background: hsl(var(--success) / 0.1);
  color: hsl(var(--success));
}

.mode-tag.is-mask {
  border-color: rgb(155 123 224 / 0.35);
  background: rgb(155 123 224 / 0.12);
  color: #9b7be0;
}

.mode-tag.is-hidden {
  border-color: hsl(var(--border));
  background: hsl(var(--muted) / 0.5);
  color: hsl(var(--muted-foreground));
}

.mask-item {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 8px 10px;
  border: 1px solid hsl(var(--border));
  border-radius: 7px;
  background: hsl(var(--muted) / 0.28);
}

.mask-item-main {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-width: 0;
}

.mask-item-column {
  color: hsl(var(--foreground));
  font-weight: 600;
}

.mask-item-rule {
  overflow: hidden;
  color: hsl(var(--muted-foreground));
  font-family: 'SFMono-Regular', Menlo, Consolas, monospace;
  font-size: 11px;
  white-space: nowrap;
  text-overflow: ellipsis;
}

.mask-item-detail {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 4px 8px;
  min-width: 0;
}

.form-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 0 12px;
}

.form-grid .full {
  grid-column: 1 / -1;
}

.access-form :deep(.ant-form-item) {
  margin-bottom: 14px;
}

.access-form :deep(.ant-form-item-label) {
  padding-bottom: 4px;
}

.form-alert {
  margin-bottom: 12px;
}

.switch-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-height: 32px;
}

.membership-head,
.membership-edit-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 128px auto;
  align-items: center;
  gap: 8px;
}

.membership-head {
  margin-bottom: 5px;
  color: hsl(var(--muted-foreground));
  font-size: 11px;
  line-height: 1.3;
}

.membership-list {
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.membership-edit-row :deep(.ant-select) {
  width: 100%;
}

.group-pick-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.group-pick {
  position: relative;
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 28px;
  padding: 0 8px;
  border: 1px solid hsl(var(--border));
  border-radius: 6px;
  background: hsl(var(--muted) / 0.28);
  color: hsl(var(--muted-foreground));
  font-size: 11.5px;
  line-height: 1;
  cursor: pointer;
  user-select: none;
  transition: border-color 0.14s ease, background 0.14s ease, color 0.14s ease;
}

.group-pick:hover {
  border-color: hsl(var(--primary) / 0.4);
  color: hsl(var(--foreground));
}

.group-pick.is-picked {
  border-color: hsl(var(--primary) / 0.55);
  background: hsl(var(--primary) / 0.12);
  color: hsl(var(--foreground));
}

.group-pick input {
  position: absolute;
  width: 1px;
  height: 1px;
  opacity: 0;
  pointer-events: none;
}

.pick-check {
  display: grid;
  place-items: center;
  width: 12px;
  height: 12px;
  flex: none;
  border: 1px solid hsl(var(--muted-foreground) / 0.55);
  border-radius: 3px;
  color: transparent;
  font-size: 9px;
  font-weight: 700;
  line-height: 1;
}

.group-pick.is-picked .pick-check {
  border-color: hsl(var(--primary));
  background: hsl(var(--primary));
  color: hsl(var(--primary-foreground));
}

.pick-tenant {
  margin-left: 1px;
  color: hsl(var(--muted-foreground));
  font-size: 10.5px;
}

.rule-edit-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.rule-edit-card {
  padding: 10px 11px 4px;
  border: 1px solid hsl(var(--border));
  border-radius: 8px;
  background: hsl(var(--muted) / 0.28);
}

.rule-edit-head {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr) auto;
  align-items: end;
  gap: 8px;
}

.rule-edit-head :deep(.ant-select),
.rule-field-grid :deep(.ant-select) {
  width: 100%;
}

.rule-remove {
  height: 32px;
  margin-bottom: 1px;
  padding-inline: 4px;
}

.rule-tabs {
  margin-top: 10px;
}

.rule-tabs :deep(.ant-tabs-nav) {
  margin-bottom: 10px;
}

.rule-tabs :deep(.ant-tabs-tab) {
  padding: 4px 0;
}

.rule-action-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.rule-field-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
}

.rule-column-actions {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 6px;
  margin-bottom: 8px;
}

.column-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.column-row {
  display: flex;
  align-items: flex-end;
  flex-wrap: wrap;
  gap: 6px;
  padding: 8px;
  border: 1px solid hsl(var(--border) / 0.75);
  border-radius: 7px;
  background: hsl(var(--card) / 0.5);
}

.column-name {
  flex: 1 1 150px;
  min-width: 120px;
}

.column-mode {
  flex: 0 1 118px;
  min-width: 100px;
}

.column-mask,
.column-identity {
  flex: 1 1 180px;
  min-width: 150px;
}

.column-row :deep(.ant-form-item) {
  margin-bottom: 0;
}

.column-row :deep(.ant-select) {
  width: 100%;
}

.column-remove {
  height: 32px;
  margin: 0;
  padding-inline: 4px;
}

.drawer-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.drawer-footer-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

@media (max-width: 680px) {
  .access-toolbar {
    padding: 8px 10px;
  }

  .access-tools {
    width: 100%;
  }

  .access-search {
    flex: 1;
    width: auto;
    min-width: 150px;
  }

  .form-grid,
  .rule-field-grid {
    grid-template-columns: 1fr;
  }

  .meta-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .rule-edit-head {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  }

  .rule-remove {
    grid-column: 1 / -1;
    justify-self: end;
  }
}

@media (max-width: 520px) {
  .membership-head,
  .membership-edit-row {
    grid-template-columns: minmax(0, 1fr) 104px auto;
    gap: 6px;
  }

  .kv-grid {
    gap: 10px 12px;
  }
}
</style>
