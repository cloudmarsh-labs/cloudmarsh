<template>
  <section class="admin-page access-page">
    <div class="admin-toolbar access-toolbar">
      <div>
        <h3>租户与权限</h3>
        <p class="muted">
          {{ isSuperAdmin ? '统一管理租户空间、平台账号与成员分配。' : '管理当前租户成员与角色分配。' }}
        </p>
      </div>
      <a-space wrap>
        <a-button v-if="canCreateTenant" @click="openCreateTenantModal">
          新增租户
        </a-button>
        <a-button type="primary" @click="openCreateUserModal">新增账号</a-button>
      </a-space>
    </div>

    <AntAccessSummary
      :current-tenant-name="authState.currentTenantName"
      :current-tenant-code="authState.currentTenantCode"
      :role-label="roleLabel"
      :username="authState.user?.username"
      :user-count="users.length"
      :is-super-admin="isSuperAdmin"
    />

    <div class="access-layout" :class="{ compact: !canCreateTenant }">
      <AntTenantCards
        v-if="canCreateTenant"
        :tenants="tenants"
        :current-tenant-id="authState.currentTenantId"
        @refresh="loadTenants"
        @edit="openEditTenantModal"
        @delete="confirmDeleteTenant"
      />

      <AntAccessUsersTable
        :users="users"
        :is-super-admin="isSuperAdmin"
        :current-user-id="authState.user?.id"
        @refresh="loadUsers"
        @edit="openEditUserModal"
        @delete="confirmDeleteUser"
      />
    </div>

    <div v-if="message" class="notice-banner" :class="message.type">
      {{ message.text }}
    </div>

    <ToastStack :items="toasts" @dismiss="dismissToast" />

    <a-modal
      :open="tenantModalOpen"
      :title="editingTenantId ? '编辑租户' : '新增租户'"
      :footer="null"
      :mask-closable="false"
      @cancel="closeTenantModal"
    >
      <a-form layout="vertical" :model="tenantForm" @finish="submitTenant">
        <div class="ant-access-form-grid">
          <a-form-item label="租户名称" name="name" :rules="requiredRule('请输入租户名称')">
            <a-input v-model:value.trim="tenantForm.name" placeholder="增长业务部" />
          </a-form-item>
          <a-form-item label="租户编码" name="code" :rules="requiredRule('请输入租户编码')">
            <a-input
              v-model:value.trim="tenantForm.code"
              :disabled="Boolean(editingTenantId)"
              placeholder="growth-team"
            />
          </a-form-item>
          <a-form-item class="ant-access-form-full" label="描述" name="description">
            <a-textarea v-model:value.trim="tenantForm.description" :auto-size="{ minRows: 3, maxRows: 5 }" placeholder="说明该租户承载的业务范围" />
          </a-form-item>
        </div>
        <a-space class="ant-access-form-actions">
          <a-button html-type="button" @click="closeTenantModal">取消</a-button>
          <a-button type="primary" html-type="submit">{{ editingTenantId ? '保存租户' : '创建租户' }}</a-button>
        </a-space>
      </a-form>
    </a-modal>

    <a-modal
      :open="userModalOpen"
      :width="820"
      :title="editingUserId ? '编辑账号' : '新增账号'"
      :footer="null"
      :mask-closable="false"
      @cancel="closeUserModal"
    >
      <a-form layout="vertical" :model="userForm" @finish="submitUser">
        <div class="ant-access-form-grid">
          <a-form-item label="显示名称" name="displayName" :rules="requiredRule('请输入显示名称')">
            <a-input v-model:value.trim="userForm.displayName" placeholder="运营管理员" />
          </a-form-item>
          <a-form-item label="账号" name="username" :rules="requiredRule('请输入账号')">
            <a-input
              v-model:value.trim="userForm.username"
              :disabled="Boolean(editingUserId)"
              placeholder="operator_admin"
            />
          </a-form-item>
          <a-form-item
            :label="editingUserId ? '重置密码' : '登录密码'"
            name="password"
            :rules="editingUserId ? [] : requiredRule('请输入登录密码')"
          >
            <a-input-password
              v-model:value="userForm.password"
              :placeholder="editingUserId ? '留空则不修改密码' : '至少 12 位，需包含大小写、数字、特殊字符'"
            />
          </a-form-item>
          <a-form-item v-if="isSuperAdmin" label="全局角色" name="globalRole">
            <a-select v-model:value="userForm.globalRole" :options="globalRoleOptions" placeholder="选择全局角色" />
          </a-form-item>
          <a-form-item label="会话策略" name="sessionNeverExpires">
            <div class="session-policy-field">
              <a-switch v-model:checked="userForm.sessionNeverExpires" />
              <span>{{ userForm.sessionNeverExpires ? '该账号 JWT 永不过期' : '默认 8 小时过期' }}</span>
            </div>
          </a-form-item>
        </div>

        <section class="ant-membership-editor">
          <div class="ant-membership-head">
            <div>
              <strong>成员分配</strong>
              <p class="muted">{{ isSuperAdmin ? '可将账号加入多个租户，并设置每个租户角色。' : '当前租户内可设置成员或管理员角色。' }}</p>
            </div>
            <a-button v-if="isSuperAdmin" html-type="button" size="small" @click="addMembershipRow">添加一行</a-button>
          </div>

          <div class="ant-membership-list">
            <div v-for="(membership, index) in userForm.memberships" :key="membership.key" class="ant-membership-row">
              <a-form-item label="租户">
                <a-select
                  v-model:value="membership.tenantId"
                  :options="membershipTenantSelectOptions"
                  :disabled="!isSuperAdmin"
                  show-search
                  placeholder="请选择租户"
                />
              </a-form-item>
              <a-form-item label="角色">
                <a-select v-model:value="membership.role" :options="tenantRoleOptions" placeholder="选择角色" />
              </a-form-item>
              <a-button
                v-if="isSuperAdmin"
                class="ant-membership-remove"
                danger
                html-type="button"
                :disabled="userForm.memberships.length === 1"
                @click="removeMembershipRow(index)"
              >
                移除
              </a-button>
            </div>
          </div>
        </section>

        <a-space class="ant-access-form-actions">
          <a-button html-type="button" @click="closeUserModal">取消</a-button>
          <a-button type="primary" html-type="submit">{{ editingUserId ? '保存账号' : '创建账号' }}</a-button>
        </a-space>
      </a-form>
    </a-modal>

    <ConfirmDialog
      :open="confirmDialog.open"
      :title="confirmDialog.title"
      :message="confirmDialog.message"
      :confirm-label="confirmDialog.confirmLabel"
      @confirm="resolveConfirmation(true)"
      @cancel="resolveConfirmation(false)"
    />
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'

import AntAccessSummary from '../components/AntAccessSummary.vue'
import AntAccessUsersTable from '../components/AntAccessUsersTable.vue'
import AntTenantCards from '../components/AntTenantCards.vue'
import ConfirmDialog from '../components/ConfirmDialog.vue'
import ToastStack from '../components/ToastStack.vue'
import {
  api,
  type CreateTenantPayload,
  type CreateUserPayload,
  type ManagedUser,
  type TenantSummary,
  type UpdateTenantPayload,
  type UpdateUserPayload
} from '../api/client'
import { authState, isSuperAdmin as authIsSuperAdmin } from '../auth'
import '../styles/access-view.css'

type MembershipRow = {
  key: string
  tenantId: string
  role: 'admin' | 'member'
}

const tenants = ref<TenantSummary[]>([])
const users = ref<ManagedUser[]>([])
const message = ref<{ type: 'success' | 'error'; text: string } | null>(null)
const toasts = ref<Array<{ id: string; type: 'success' | 'error' | 'info'; title: string; text: string }>>([])

const tenantModalOpen = ref(false)
const userModalOpen = ref(false)
const editingTenantId = ref<string | null>(null)
const editingUserId = ref<string | null>(null)

const confirmDialog = reactive({
  open: false,
  title: '确认操作',
  message: '',
  confirmLabel: '确认'
})

let confirmResolver: ((value: boolean) => void) | null = null

const tenantForm = reactive<CreateTenantPayload>({
  code: '',
  name: '',
  description: ''
})

const userForm = reactive<{
  username: string
  displayName: string
  password: string
  globalRole: 'user' | 'super_admin'
  sessionNeverExpires: boolean
  memberships: MembershipRow[]
}>({
  username: '',
  displayName: '',
  password: '',
  globalRole: 'user',
  sessionNeverExpires: false,
  memberships: []
})

const isSuperAdmin = computed(() => authIsSuperAdmin())
const canCreateTenant = computed(() => isSuperAdmin.value)
const roleLabel = computed(() => {
  if (isSuperAdmin.value) return '超级管理员'
  return authState.currentTenantRole === 'admin' ? '租户管理员' : '成员'
})
const membershipTenantOptions = computed(() => {
  if (isSuperAdmin.value) {
    return tenants.value.map((tenant) => ({ id: tenant.id, name: tenant.name }))
  }
  return [{ id: authState.currentTenantId, name: authState.currentTenantName }]
})
const membershipTenantSelectOptions = computed(() =>
  membershipTenantOptions.value.map((tenant) => ({
    label: tenant.name,
    value: tenant.id
  }))
)
const globalRoleOptions = [
  { label: '普通账号', value: 'user' },
  { label: '超级管理员', value: 'super_admin' }
] as const
const tenantRoleOptions = [
  { label: '成员', value: 'member' },
  { label: '管理员', value: 'admin' }
] as const
onMounted(async () => {
  await Promise.all([loadUsers(), loadTenants()])
})

async function loadTenants() {
  if (!isSuperAdmin.value) {
    tenants.value = []
    return
  }
  try {
    tenants.value = await api.listTenants()
  } catch (error) {
    showMessage('error', error)
  }
}

async function loadUsers() {
  try {
    users.value = await api.listUsers()
  } catch (error) {
    showMessage('error', error)
  }
}

function openCreateTenantModal() {
  editingTenantId.value = null
  Object.assign(tenantForm, { code: '', name: '', description: '' })
  tenantModalOpen.value = true
}

function openEditTenantModal(tenant: TenantSummary) {
  editingTenantId.value = tenant.id
  Object.assign(tenantForm, {
    code: tenant.code,
    name: tenant.name,
    description: tenant.description
  })
  tenantModalOpen.value = true
}

function closeTenantModal() {
  tenantModalOpen.value = false
  editingTenantId.value = null
}

async function submitTenant() {
  try {
    if (editingTenantId.value) {
      const payload: UpdateTenantPayload = {
        name: tenantForm.name,
        description: tenantForm.description
      }
      await api.updateTenant(editingTenantId.value, payload)
      pushToast('success', '租户已更新', `已保存 ${tenantForm.name} 的最新配置。`)
    } else {
      await api.createTenant(tenantForm)
      pushToast('success', '租户已创建', `已新增租户空间 ${tenantForm.name}。`)
    }
    closeTenantModal()
    await loadTenants()
  } catch (error) {
    showMessage('error', error)
  }
}

function openCreateUserModal() {
  editingUserId.value = null
  Object.assign(userForm, {
    username: '',
    displayName: '',
    password: '',
    globalRole: 'user',
    memberships: [createMembershipRow(defaultTenantId(), defaultTenantRole())]
  })
  userModalOpen.value = true
}

function openEditUserModal(user: ManagedUser) {
  editingUserId.value = user.id
  const userMemberships = user.memberships ?? []
  const memberships = userMemberships.length
    ? userMemberships.map((membership) => createMembershipRow(membership.tenantId, membership.role))
    : [createMembershipRow(authState.currentTenantId, 'member')]
  Object.assign(userForm, {
    username: user.username,
    displayName: user.displayName,
    password: '',
    globalRole: user.globalRole,
    sessionNeverExpires: user.sessionNeverExpires,
    memberships
  })
  userModalOpen.value = true
}

function closeUserModal() {
  userModalOpen.value = false
  editingUserId.value = null
}

function addMembershipRow() {
  userForm.memberships.push(createMembershipRow(defaultTenantId(), 'member'))
}

function removeMembershipRow(index: number) {
  if (userForm.memberships.length === 1) return
  userForm.memberships.splice(index, 1)
}

async function submitUser() {
  try {
    const memberships = userForm.memberships.map((membership) => ({
      tenantId: membership.tenantId,
      role: membership.role
    }))
    if (editingUserId.value) {
      const payload: UpdateUserPayload = {
        displayName: userForm.displayName,
        password: userForm.password || undefined,
        globalRole: userForm.globalRole,
        sessionNeverExpires: userForm.sessionNeverExpires,
        memberships
      }
      await api.updateUser(editingUserId.value, payload)
      pushToast('success', '账号已更新', `已保存 ${userForm.displayName} 的权限配置。`)
    } else {
      const payload: CreateUserPayload = {
        username: userForm.username,
        displayName: userForm.displayName,
        password: userForm.password,
        globalRole: userForm.globalRole,
        sessionNeverExpires: userForm.sessionNeverExpires,
        memberships
      }
      await api.createUser(payload)
      pushToast('success', '账号已创建', `已新增账号 ${userForm.username}。`)
    }
    closeUserModal()
    await loadUsers()
  } catch (error) {
    showMessage('error', error)
  }
}

async function confirmDeleteTenant(tenant: TenantSummary) {
  const confirmed = await requestConfirmation({
    title: '删除租户',
    message: `确认删除租户“${tenant.name}”吗？当前租户必须没有成员和资源才能删除。`,
    confirmLabel: '删除租户'
  })
  if (!confirmed) return

  try {
    await api.deleteTenant(tenant.id)
    pushToast('success', '租户已删除', `已移除租户 ${tenant.name}。`)
    await loadTenants()
  } catch (error) {
    showMessage('error', error)
  }
}

async function confirmDeleteUser(user: ManagedUser) {
  const title = isSuperAdmin.value ? '删除账号' : '移出成员'
  const confirmLabel = isSuperAdmin.value ? '删除账号' : '移出当前租户'
  const messageText = isSuperAdmin.value
    ? `确认删除账号“${user.displayName}（${user.username}）”吗？删除后会移除该账号及其成员关系。`
    : `确认将“${user.displayName}（${user.username}）”移出当前租户吗？账号本身和其他租户成员关系会保留。`

  const confirmed = await requestConfirmation({
    title,
    message: messageText,
    confirmLabel
  })
  if (!confirmed) return
  try {
    await api.deleteUser(user.id)
    if (editingUserId.value === user.id) {
      closeUserModal()
    }
    pushToast(
      'success',
      isSuperAdmin.value ? '账号已删除' : '成员已移出',
      isSuperAdmin.value ? `已删除账号 ${user.username}。` : `已将 ${user.username} 移出当前租户。`
    )
    await loadUsers()
  } catch (error) {
    showMessage('error', error)
  }
}

function showMessage(type: 'success' | 'error', error: unknown) {
  const text = error instanceof Error ? error.message : '操作失败'
  message.value = { type, text }
}

function pushToast(type: 'success' | 'error' | 'info', title: string, text: string) {
  const id = `${Date.now()}-${Math.random().toString(16).slice(2)}`
  toasts.value = [...toasts.value, { id, type, title, text }]
}

function dismissToast(id: string) {
  toasts.value = toasts.value.filter((item) => item.id !== id)
}

function requestConfirmation(options: { title: string; message: string; confirmLabel: string }) {
  confirmDialog.title = options.title
  confirmDialog.message = options.message
  confirmDialog.confirmLabel = options.confirmLabel
  confirmDialog.open = true

  return new Promise<boolean>((resolve) => {
    confirmResolver = resolve
  })
}

function resolveConfirmation(value: boolean) {
  confirmDialog.open = false
  confirmResolver?.(value)
  confirmResolver = null
}

function createMembershipRow(tenantId: string, role: 'admin' | 'member'): MembershipRow {
  return {
    key: `${Date.now()}-${Math.random().toString(16).slice(2)}`,
    tenantId,
    role
  }
}

function defaultTenantId() {
  return membershipTenantOptions.value[0]?.id ?? authState.currentTenantId
}

function defaultTenantRole(): 'admin' | 'member' {
  return 'member'
}

function requiredRule(message: string) {
  return [{ required: true, message }]
}
</script>
