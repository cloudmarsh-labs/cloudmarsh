<script lang="ts" setup>
import { computed, onMounted, reactive, ref } from 'vue';

import { Page } from '@vben/common-ui';
import { Button, Card, Modal, Space, Tag, message } from 'ant-design-vue';

import {
  api,
  type CreateTenantPayload,
  type CreateUserPayload,
  type ManagedUser,
  type MembershipPayload,
  type TenantSummary,
  type UpdateTenantPayload,
  type UpdateUserPayload,
} from '#/lakehouse-api';
import { authState, isSuperAdmin } from '#/auth';

type MembershipRow = MembershipPayload & { key: string };

const loading = ref(false);
const tenants = ref<TenantSummary[]>([]);
const users = ref<ManagedUser[]>([]);
const tenantModalOpen = ref(false);
const userModalOpen = ref(false);
const editingTenantId = ref<string | null>(null);
const editingUserId = ref<string | null>(null);
const saving = ref(false);
const error = ref('');

const tenantForm = reactive<CreateTenantPayload>({ code: '', name: '', description: '' });
const userForm = reactive<{
  username: string;
  displayName: string;
  password: string;
  globalRole: 'user' | 'super_admin';
  sessionNeverExpires: boolean;
  memberships: MembershipRow[];
}>({
  username: '',
  displayName: '',
  password: '',
  globalRole: 'user',
  sessionNeverExpires: false,
  memberships: [],
});

const roleLabel = computed(() => {
  if (isSuperAdmin()) return '超级管理员';
  return authState.currentTenantRole === 'admin' ? '租户管理员' : '成员';
});
const tenantOptions = computed(() => {
  if (isSuperAdmin()) return tenants.value;
  return [{ id: authState.currentTenantId, name: authState.currentTenantName }];
});

async function load() {
  loading.value = true;
  error.value = '';
  try {
    const requests: [Promise<ManagedUser[]>, Promise<TenantSummary[]> | null] = [
      api.listUsers(),
      isSuperAdmin() ? api.listTenants() : null,
    ];
    const [nextUsers, nextTenants] = await Promise.all(requests);
    users.value = nextUsers ?? [];
    tenants.value = nextTenants ?? [];
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '权限数据加载失败';
    message.error(error.value);
  } finally {
    loading.value = false;
  }
}

function createMembership(tenantId = authState.currentTenantId, role: 'admin' | 'member' = 'member'): MembershipRow {
  return { key: `${Date.now()}-${Math.random()}`, tenantId, role };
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
  Object.assign(userForm, {
    username: '',
    displayName: '',
    password: '',
    globalRole: 'user',
    sessionNeverExpires: false,
    memberships: [createMembership()],
  });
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
    memberships: user.memberships?.length
      ? user.memberships.map((membership) => createMembership(membership.tenantId, membership.role))
      : [createMembership()],
  });
  userModalOpen.value = true;
}

function closeModals() {
  tenantModalOpen.value = false;
  userModalOpen.value = false;
  editingTenantId.value = null;
  editingUserId.value = null;
}

function addMembership() {
  userForm.memberships.push(createMembership(tenantOptions.value[0]?.id ?? authState.currentTenantId));
}

function removeMembership(index: number) {
  if (userForm.memberships.length > 1) userForm.memberships.splice(index, 1);
}

async function submitTenant() {
  if (!tenantForm.name.trim() || !tenantForm.code.trim()) {
    message.warning('请输入租户名称和编码');
    return;
  }
  saving.value = true;
  try {
    if (editingTenantId.value) {
      const payload: UpdateTenantPayload = { name: tenantForm.name.trim(), description: tenantForm.description.trim() };
      await api.updateTenant(editingTenantId.value, payload);
      message.success('租户已更新');
    } else {
      await api.createTenant({ ...tenantForm, code: tenantForm.code.trim(), name: tenantForm.name.trim() });
      message.success('租户已创建');
    }
    closeModals();
    await load();
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '租户保存失败');
  } finally {
    saving.value = false;
  }
}

async function submitUser() {
  if (!userForm.displayName.trim() || (!editingUserId.value && !userForm.username.trim()) || (!editingUserId.value && !userForm.password)) {
    message.warning('请填写显示名称、账号和密码');
    return;
  }
  const memberships = userForm.memberships.filter((membership) => membership.tenantId).map(({ tenantId, role }) => ({ tenantId, role }));
  if (!memberships.length) {
    message.warning('请至少分配一个租户');
    return;
  }
  saving.value = true;
  try {
    if (editingUserId.value) {
      const payload: UpdateUserPayload = {
        displayName: userForm.displayName.trim(),
        password: userForm.password || undefined,
        globalRole: userForm.globalRole,
        sessionNeverExpires: userForm.sessionNeverExpires,
        memberships,
      };
      await api.updateUser(editingUserId.value, payload);
      message.success('账号已更新');
    } else {
      const payload: CreateUserPayload = {
        username: userForm.username.trim(),
        displayName: userForm.displayName.trim(),
        password: userForm.password,
        globalRole: userForm.globalRole,
        sessionNeverExpires: userForm.sessionNeverExpires,
        memberships,
      };
      await api.createUser(payload);
      message.success('账号已创建');
    }
    closeModals();
    await load();
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '账号保存失败');
  } finally {
    saving.value = false;
  }
}

function confirmDeleteTenant(tenant: TenantSummary) {
  Modal.confirm({
    title: '删除租户',
    content: `确认删除“${tenant.name}”吗？当前租户必须没有成员和资源。`,
    okType: 'danger',
    okText: '确认删除',
    cancelText: '取消',
    async onOk() {
      await api.deleteTenant(tenant.id);
      message.success('租户已删除');
      await load();
    },
  });
}

function confirmDeleteUser(user: ManagedUser) {
  Modal.confirm({
    title: isSuperAdmin() ? '删除账号' : '移出成员',
    content: `确认处理账号“${user.displayName}（${user.username}）”吗？`,
    okType: 'danger',
    okText: '确认',
    cancelText: '取消',
    async onOk() {
      await api.deleteUser(user.id);
      message.success(isSuperAdmin() ? '账号已删除' : '成员已移出');
      await load();
    },
  });
}

function formatDate(value?: string) {
  return value ? new Date(value).toLocaleString('zh-CN') : '-';
}

onMounted(load);
</script>

<template>
  <Page title="租户与权限">
    <template #extra><Space><Button :loading="loading" @click="load">刷新</Button><Button v-if="isSuperAdmin()" @click="openCreateTenant">新增租户</Button><Button type="primary" @click="openCreateUser">新增账号</Button></Space></template>
    <a-alert v-if="error" :message="error" class="mb-4" show-icon type="error" />
    <div class="mb-5 grid grid-cols-1 gap-4 md:grid-cols-3"><Card><div class="text-muted-foreground text-sm">当前空间</div><div class="mt-2 text-xl font-semibold">{{ authState.currentTenantName || '-' }}</div><div class="mt-1 text-xs text-muted-foreground">{{ authState.currentTenantCode || '-' }}</div></Card><Card><div class="text-muted-foreground text-sm">全局角色</div><div class="mt-2 text-xl font-semibold">{{ roleLabel }}</div><div class="mt-1 text-xs text-muted-foreground">{{ authState.user?.username || '-' }}</div></Card><Card><div class="text-muted-foreground text-sm">账号总数</div><div class="mt-2 text-xl font-semibold">{{ users.length }}</div></Card></div>
    <div class="grid grid-cols-1 gap-5" :class="isSuperAdmin() ? 'xl:grid-cols-[340px_minmax(0,1fr)]' : ''">
      <Card v-if="isSuperAdmin()" :bordered="false" title="租户空间">
        <div class="space-y-3">
          <div
            v-for="tenant in tenants"
            :key="tenant.id"
            class="rounded-lg border border-border/70 p-4 transition-colors"
            :class="tenant.id === authState.currentTenantId ? 'border-primary/50 bg-primary/5' : ''"
          >
            <div class="flex items-start justify-between gap-2">
              <div class="min-w-0">
                <div class="truncate font-medium">{{ tenant.name }}</div>
                <div class="text-xs text-muted-foreground">{{ tenant.code }}</div>
              </div>
              <Tag :color="tenant.builtIn ? 'default' : 'blue'">
                {{ tenant.builtIn ? '内置' : '自定义' }}
              </Tag>
            </div>
            <p class="mt-2 text-xs text-muted-foreground">
              {{ tenant.description || '暂无描述' }}
            </p>
            <div class="mt-3 flex flex-wrap gap-1.5">
              <Tag>成员 {{ tenant.memberCount }}</Tag>
              <Tag>数据源 {{ tenant.sourceCount }}</Tag>
              <Tag>任务 {{ tenant.jobCount }}</Tag>
            </div>
            <Space class="mt-3" :size="0">
              <Button size="small" @click="openEditTenant(tenant)">编辑</Button>
              <Button
                danger
                size="small"
                :disabled="tenant.builtIn"
                @click="confirmDeleteTenant(tenant)"
              >
                删除
              </Button>
            </Space>
          </div>
        </div>
      </Card>
      <Card :bordered="false" title="账号与成员"><a-table :columns="[{ title: '账号', key: 'user' }, { title: '全局角色', key: 'globalRole', width: 120 }, { title: '成员关系', key: 'memberships', width: 320 }, { title: '最近登录', key: 'lastLoginAt', width: 170 }, { title: '操作', key: 'actions', width: 150 } ]" :data-source="users" :loading="loading" :pagination="false" row-key="id" :scroll="{ x: 900 }"><template #bodyCell="{ column, record }"><template v-if="column.key === 'user'"><div class="font-medium">{{ record.displayName }}</div><div class="text-xs text-muted-foreground">{{ record.username }}</div></template><template v-else-if="column.key === 'globalRole'"><Tag :color="record.globalRole === 'super_admin' ? 'red' : 'blue'">{{ record.globalRole === 'super_admin' ? '超级管理员' : '普通账号' }}</Tag></template><template v-else-if="column.key === 'memberships'"><Space wrap><Tag v-for="membership in record.memberships" :key="`${record.id}-${membership.tenantId}`" :color="membership.role === 'admin' ? 'purple' : 'default'">{{ membership.tenantName }} · {{ membership.role === 'admin' ? '管理员' : '成员' }}</Tag></Space></template><template v-else-if="column.key === 'lastLoginAt'"><span class="text-xs">{{ formatDate(record.lastLoginAt) }}</span></template><template v-else-if="column.key === 'actions'"><Space :size="0"><a-button type="link" @click="openEditUser(record)">编辑</a-button><a-button danger type="link" @click="confirmDeleteUser(record)">删除</a-button></Space></template></template></a-table></Card>
    </div>

    <a-modal :confirm-loading="saving" :open="tenantModalOpen" :title="editingTenantId ? '编辑租户' : '新增租户'" @cancel="closeModals" @ok="submitTenant"><a-form layout="vertical"><a-form-item label="租户名称" required><a-input v-model:value="tenantForm.name" placeholder="增长业务部" /></a-form-item><a-form-item label="租户编码" required><a-input v-model:value="tenantForm.code" :disabled="Boolean(editingTenantId)" placeholder="growth-team" /></a-form-item><a-form-item label="描述"><a-textarea v-model:value="tenantForm.description" :auto-size="{ minRows: 3, maxRows: 5 }" /></a-form-item></a-form></a-modal>
    <a-modal :confirm-loading="saving" :open="userModalOpen" :title="editingUserId ? '编辑账号' : '新增账号'" width="820px" @cancel="closeModals" @ok="submitUser"><a-form layout="vertical"><div class="grid grid-cols-1 gap-4 md:grid-cols-2"><a-form-item label="显示名称" required><a-input v-model:value="userForm.displayName" /></a-form-item><a-form-item label="账号" required><a-input v-model:value="userForm.username" :disabled="Boolean(editingUserId)" /></a-form-item><a-form-item :label="editingUserId ? '重置密码' : '登录密码'" :required="!editingUserId"><a-input-password v-model:value="userForm.password" /></a-form-item><a-form-item v-if="isSuperAdmin()" label="全局角色"><a-select v-model:value="userForm.globalRole" class="w-full"><a-select-option value="user">普通账号</a-select-option><a-select-option value="super_admin">超级管理员</a-select-option></a-select></a-form-item><a-form-item label="会话永不过期"><a-switch v-model:checked="userForm.sessionNeverExpires" /></a-form-item></div><div class="mb-2 flex items-center justify-between"><span class="font-medium">成员分配</span><Button v-if="isSuperAdmin()" size="small" @click="addMembership">添加一行</Button></div><div v-for="(membership, index) in userForm.memberships" :key="membership.key" class="mb-3 grid grid-cols-[1fr_140px_auto] items-end gap-3"><a-form-item label="租户"><a-select v-model:value="membership.tenantId" :disabled="!isSuperAdmin()" class="w-full"><a-select-option v-for="tenant in tenantOptions" :key="tenant.id" :value="tenant.id">{{ tenant.name }}</a-select-option></a-select></a-form-item><a-form-item label="角色"><a-select v-model:value="membership.role" class="w-full"><a-select-option value="member">成员</a-select-option><a-select-option value="admin">管理员</a-select-option></a-select></a-form-item><Button danger :disabled="userForm.memberships.length === 1" @click="removeMembership(index)">移除</Button></div></a-form></a-modal>
  </Page>
</template>
