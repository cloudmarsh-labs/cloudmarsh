<script lang="ts" setup>
import { computed, onMounted, ref, watch } from 'vue';

import { Page } from '@vben/common-ui';
import { Button, Card, Space, Tag, message } from 'ant-design-vue';

import { authState, isSuperAdmin } from '#/auth';
import {
  api,
  type ManagedUser,
  type PermissionGroup,
  type TenantSummary,
} from '#/lakehouse-api';
import { displayPermissionGroupError } from '#/views/lakehouse/utils/permissionGroupDisplay';

import PermissionGroupDrawer from './PermissionGroupDrawer.vue';

type MaskedColumnItem = {
  column: string;
  mask: string;
  rule: string;
  user: string;
};

const loading = ref(false);
const error = ref('');
const permissionGroupError = ref('');
const catalogError = ref('');
const tenants = ref<TenantSummary[]>([]);
const users = ref<ManagedUser[]>([]);
const permissionGroups = ref<PermissionGroup[]>([]);
const catalogDatabases = ref<Array<{ name: string; tables: string[] }>>([]);
const groupModalOpen = ref(false);
const editingGroup = ref<PermissionGroup | null>(null);
let loadSequence = 0;

const tenantOptions = computed(() => {
  if (isSuperAdmin()) return tenants.value;
  return [{ id: authState.currentTenantId, name: authState.currentTenantName }];
});

const totalMaskedColumns = computed(() =>
  permissionGroups.value.reduce(
    (count, group) => count + maskedColumns(group).length,
    0,
  ),
);

const totalMaskedTables = computed(() => {
  const tables = new Set<string>();
  for (const group of permissionGroups.value) {
    for (const rule of group.rules ?? []) {
      if ((rule.columns ?? []).some((column) => column.mask?.trim())) {
        tables.add(`${rule.database}.${rule.table}`);
      }
    }
  }
  return tables.size;
});

const groupColumns = [
  { title: '数据角色', key: 'group' },
  { title: '租户', key: 'tenant', width: 140 },
  { title: '库表规则', key: 'rules', width: 260 },
  { title: '脱敏列', key: 'masks', width: 360 },
  { title: '绑定用户', key: 'members', width: 180 },
  { title: '操作', key: 'actions', width: 120 },
];

function buildCatalogDatabases(
  tables: Array<{ database: string; table: string }>,
) {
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

function clearData() {
  permissionGroups.value = [];
  users.value = [];
  tenants.value = [];
  catalogDatabases.value = [];
  error.value = '';
  permissionGroupError.value = '';
  catalogError.value = '';
}

async function load() {
  const sequence = ++loadSequence;
  loading.value = true;
  error.value = '';
  permissionGroupError.value = '';
  catalogError.value = '';
  try {
    try {
      const [nextUsers, nextTenants] = await Promise.all([
        api.listUsers(),
        isSuperAdmin() ? api.listTenants() : Promise.resolve([]),
      ]);
      if (sequence !== loadSequence) return;
      users.value = nextUsers ?? [];
      tenants.value = nextTenants ?? [];
    } catch (cause) {
      if (sequence !== loadSequence) return;
      error.value = displayPermissionGroupError(cause, '权限数据加载失败');
      message.error(error.value);
    }

    const [groupsResult, catalogResult] = await Promise.allSettled([
      api.listPermissionGroups(
        isSuperAdmin() ? undefined : authState.currentTenantId,
      ),
      api.getLakehouseCatalogTables(),
    ]);
    if (sequence !== loadSequence) return;
    if (groupsResult.status === 'fulfilled') {
      permissionGroups.value = groupsResult.value ?? [];
    } else {
      const cause = groupsResult.reason;
      permissionGroupError.value = `数据角色加载失败，已保留当前数据角色：${displayPermissionGroupError(cause, '未知错误')}`;
      message.warning(permissionGroupError.value);
    }
    if (catalogResult.status === 'fulfilled') {
      catalogDatabases.value = buildCatalogDatabases(catalogResult.value ?? []);
    } else {
      const cause = catalogResult.reason;
      catalogError.value = `库表候选加载失败，已保留当前候选：${cause instanceof Error ? cause.message : '未知错误'}`;
      message.warning(catalogError.value);
    }
  } finally {
    if (sequence === loadSequence) loading.value = false;
  }
}

function tenantName(tenantId: string) {
  return (
    tenants.value.find((tenant) => tenant.id === tenantId)?.name ||
    (tenantId === authState.currentTenantId
      ? authState.currentTenantName
      : tenantId)
  );
}

function permissionRuleResources(group: PermissionGroup) {
  return (group.rules ?? []).map((rule) => `${rule.database}.${rule.table}`);
}

function maskedColumns(group: PermissionGroup): MaskedColumnItem[] {
  const result: MaskedColumnItem[] = [];
  for (const rule of group.rules ?? []) {
    for (const column of rule.columns ?? []) {
      const mask = column.mask?.trim();
      if (!mask) continue;
      result.push({
        column: column.name,
        mask,
        rule: `${rule.database}.${rule.table}`,
        user: column.maskEnvironment?.user?.trim() ?? '',
      });
    }
  }
  return result;
}

function groupMembers(group: PermissionGroup) {
  return users.value.filter((user) =>
    user.permissionGroupIds?.includes(group.id),
  );
}

function openCreateGroup() {
  editingGroup.value = null;
  groupModalOpen.value = true;
}

function openEditGroup(group: PermissionGroup) {
  editingGroup.value = group;
  groupModalOpen.value = true;
}

function onGroupDrawerOpenChange(open: boolean) {
  groupModalOpen.value = open;
  if (!open) editingGroup.value = null;
}

watch(
  () => authState.currentTenantId,
  async () => {
    loadSequence += 1;
    groupModalOpen.value = false;
    editingGroup.value = null;
    clearData();
    await load();
  },
);

onMounted(load);
</script>

<template>
  <Page title="脱敏权限">
    <template #extra>
      <Space>
        <Button :loading="loading" @click="load">刷新</Button>
        <Button @click="openCreateGroup">新增数据角色</Button>
      </Space>
    </template>

    <a-alert v-if="error" :message="error" class="mb-4" show-icon type="error" />

    <div class="mb-5 grid grid-cols-1 gap-4 md:grid-cols-3">
      <Card>
        <div class="text-muted-foreground text-sm">数据角色</div>
        <div class="mt-2 text-xl font-semibold">{{ permissionGroups.length }}</div>
      </Card>
      <Card>
        <div class="text-muted-foreground text-sm">已配置脱敏列</div>
        <div class="mt-2 text-xl font-semibold">{{ totalMaskedColumns }}</div>
      </Card>
      <Card>
        <div class="text-muted-foreground text-sm">涉及库表</div>
        <div class="mt-2 text-xl font-semibold">{{ totalMaskedTables }}</div>
      </Card>
    </div>

    <Card :bordered="false" title="数据角色与脱敏规则">
      <a-alert
        v-if="permissionGroupError"
        :message="permissionGroupError"
        class="mb-4"
        show-icon
        type="warning"
      />
      <a-table
        :columns="groupColumns"
        :data-source="permissionGroups"
        :loading="loading"
        :pagination="false"
        :scroll="{ x: 1280 }"
        row-key="id"
      >
        <template #bodyCell="{ column, record }">
          <template v-if="column.key === 'group'">
            <div class="font-medium">{{ record.name }}</div>
            <div class="text-xs text-muted-foreground">
              {{ record.description || '暂无描述' }}
            </div>
          </template>
          <template v-else-if="column.key === 'tenant'">
            <Tag>{{ tenantName(record.tenantId) }}</Tag>
          </template>
          <template v-else-if="column.key === 'rules'">
            <div v-if="permissionRuleResources(record).length" class="flex flex-wrap gap-1">
              <Tag
                v-for="resource in permissionRuleResources(record)"
                :key="resource"
                class="max-w-[180px] truncate"
              >
                {{ resource }}
              </Tag>
            </div>
            <span v-else class="text-xs text-muted-foreground">暂无库表规则</span>
          </template>
          <template v-else-if="column.key === 'masks'">
            <div v-if="maskedColumns(record).length" class="space-y-1">
              <div
                v-for="item in maskedColumns(record)"
                :key="`${record.id}-${item.rule}-${item.column}`"
                class="text-xs leading-5"
              >
                <span class="font-mono font-medium">{{ item.column }}</span>
                <code class="ml-1 rounded bg-muted px-1">{{ item.mask }}</code>
                <span class="ml-1 text-muted-foreground">({{ item.rule }})</span>
                <span v-if="item.user" class="ml-1 text-muted-foreground">
                  身份 {{ item.user }}
                </span>
              </div>
            </div>
            <span v-else class="text-xs text-muted-foreground">暂无脱敏列</span>
          </template>
          <template v-else-if="column.key === 'members'">
            <Space v-if="groupMembers(record).length" wrap :size="2">
              <Tag
                v-for="user in groupMembers(record).slice(0, 3)"
                :key="user.id"
              >
                {{ user.displayName }}
              </Tag>
              <Tag v-if="groupMembers(record).length > 3">
                +{{ groupMembers(record).length - 3 }}
              </Tag>
            </Space>
            <span v-else class="text-xs text-muted-foreground">未绑定</span>
          </template>
          <template v-else-if="column.key === 'actions'">
            <a-button type="link" @click="openEditGroup(record)">
              设置脱敏
            </a-button>
          </template>
        </template>
      </a-table>
    </Card>

    <PermissionGroupDrawer
      :open="groupModalOpen"
      :group="editingGroup"
      :tenant-options="tenantOptions"
      :default-tenant-id="tenantOptions[0]?.id ?? authState.currentTenantId"
      :catalog-databases="catalogDatabases"
      :catalog-error="catalogError"
      default-tab="columns"
      @update:open="onGroupDrawerOpenChange"
      @saved="load"
    />
  </Page>
</template>
