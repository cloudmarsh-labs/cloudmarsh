<template>
  <section class="admin-page access-page">
    <div class="admin-toolbar access-toolbar">
      <div>
        <h3>租户与权限</h3>
        <p class="muted">
          {{ isSuperAdmin ? '统一管理租户空间、平台账号与成员分配。' : '管理当前租户成员与角色分配。' }}
        </p>
      </div>
      <div class="button-row">
        <button v-if="canCreateTenant" class="ghost-button" type="button" @click="openCreateTenantModal">
          新增租户
        </button>
        <button class="primary-button" type="button" @click="openCreateUserModal">新增账号</button>
      </div>
    </div>

    <div class="access-summary">
      <div class="summary-chip current">
        <span class="summary-dot"></span>
        <div>
          <strong>{{ authState.currentTenantName }}</strong>
          <span>{{ authState.currentTenantCode || 'current-space' }}</span>
        </div>
      </div>
      <div class="summary-chip">
        <strong>{{ roleLabel }}</strong>
        <span>{{ authState.user?.username }}</span>
      </div>
      <div class="summary-chip">
        <strong>{{ users.length }}</strong>
        <span>{{ isSuperAdmin ? '账号总数' : '当前租户成员' }}</span>
      </div>
    </div>

    <div class="access-layout" :class="{ compact: !canCreateTenant }">
      <PanelCard v-if="canCreateTenant" title="租户空间">
        <template #actions>
          <button class="ghost-button small" type="button" @click="loadTenants">刷新</button>
        </template>

        <div class="tenant-list">
          <article
            v-for="tenant in tenants"
            :key="tenant.id"
            class="tenant-card"
            :class="{ active: tenant.id === authState.currentTenantId }"
          >
            <div class="tenant-card-head">
              <div>
                <strong>{{ tenant.name }}</strong>
                <p>{{ tenant.code }}</p>
              </div>
              <span v-if="tenant.builtIn" class="badge">内置</span>
            </div>
            <p class="tenant-card-desc">{{ tenant.description || '暂无描述' }}</p>
            <div class="tenant-stats">
              <span>成员 {{ tenant.memberCount }}</span>
              <span>数据源 {{ tenant.sourceCount }}</span>
              <span>任务 {{ tenant.jobCount }}</span>
            </div>
            <div class="table-row-actions">
              <button class="ghost-button small" type="button" @click="openEditTenantModal(tenant)">编辑</button>
              <button
                class="ghost-button small danger-button"
                type="button"
                :disabled="tenant.builtIn"
                @click="confirmDeleteTenant(tenant)"
              >
                删除
              </button>
            </div>
          </article>
        </div>
        <p v-if="!tenants.length" class="muted">当前还没有业务租户，可先新增一个租户空间。</p>
      </PanelCard>

      <PanelCard :title="isSuperAdmin ? '账号与成员分配' : '当前租户成员'">
        <template #actions>
          <button class="ghost-button small" type="button" @click="loadUsers">刷新</button>
        </template>

        <div class="admin-table-wrap">
          <table class="admin-table">
            <thead>
              <tr>
                <th>显示名称</th>
                <th>账号</th>
                <th v-if="isSuperAdmin">全局角色</th>
                <th>成员关系</th>
                <th>创建时间</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="user in users" :key="user.id">
                <td><strong>{{ user.displayName }}</strong></td>
                <td>{{ user.username }}</td>
                <td v-if="isSuperAdmin">
                  <span class="badge">{{ user.globalRole === 'super_admin' ? '超级管理员' : '普通账号' }}</span>
                </td>
                <td class="table-ellipsis" :title="formatMemberships(user)">
                  {{ formatMemberships(user) }}
                </td>
                <td>{{ formatDate(user.createdAt) }}</td>
                <td>
                  <div class="table-row-actions">
                    <button
                      class="ghost-button small"
                      type="button"
                      :disabled="!canEditUser(user)"
                      @click="openEditUserModal(user)"
                    >
                      编辑
                    </button>
                    <button
                      class="ghost-button small danger-button"
                      type="button"
                      :disabled="!canDeleteUser(user)"
                      @click="confirmDeleteUser(user)"
                    >
                      {{ isSuperAdmin ? '删除' : '移出' }}
                    </button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <p v-if="!users.length" class="muted">当前范围内还没有可管理的账号。</p>
      </PanelCard>
    </div>

    <div v-if="message" class="notice-banner" :class="message.type">
      {{ message.text }}
    </div>

    <ToastStack :items="toasts" @dismiss="dismissToast" />

    <OverlayModal :open="tenantModalOpen" :title="editingTenantId ? '编辑租户' : '新增租户'" @close="closeTenantModal">
      <form class="form-grid" @submit.prevent="submitTenant">
        <label>
          <span>租户名称</span>
          <input v-model.trim="tenantForm.name" required placeholder="增长业务部" />
        </label>
        <label>
          <span>租户编码</span>
          <input
            v-model.trim="tenantForm.code"
            :disabled="Boolean(editingTenantId)"
            required
            placeholder="growth-team"
          />
        </label>
        <label class="full-row">
          <span>描述</span>
          <textarea v-model.trim="tenantForm.description" rows="4" placeholder="说明该租户承载的业务范围"></textarea>
        </label>
        <div class="form-actions full-row">
          <button class="primary-button" type="submit">{{ editingTenantId ? '保存租户' : '创建租户' }}</button>
          <button class="ghost-button" type="button" @click="closeTenantModal">取消</button>
        </div>
      </form>
    </OverlayModal>

    <OverlayModal :open="userModalOpen" size="wide" :title="editingUserId ? '编辑账号' : '新增账号'" @close="closeUserModal">
      <form class="form-grid" @submit.prevent="submitUser">
        <label>
          <span>显示名称</span>
          <input v-model.trim="userForm.displayName" required placeholder="运营管理员" />
        </label>
        <label>
          <span>账号</span>
          <input
            v-model.trim="userForm.username"
            :disabled="Boolean(editingUserId)"
            required
            placeholder="operator_admin"
          />
        </label>
        <label>
          <span>{{ editingUserId ? '重置密码' : '登录密码' }}</span>
          <input
            v-model="userForm.password"
            type="password"
            :required="!editingUserId"
            :placeholder="editingUserId ? '留空则不修改密码' : '至少 12 位，需包含大小写、数字、特殊字符'"
          />
        </label>
        <label v-if="isSuperAdmin">
          <span>全局角色</span>
          <SearchSelect
            v-model="userForm.globalRole"
            :options="globalRoleOptions"
            placeholder="选择全局角色"
          />
        </label>

        <div class="full-row membership-editor">
          <div class="panel-head">
            <div>
              <h3>成员分配</h3>
              <p class="muted">{{ isSuperAdmin ? '可将账号加入多个租户，并设置每个租户角色。' : '当前租户内可设置成员或管理员角色。' }}</p>
            </div>
            <button
              v-if="isSuperAdmin"
              class="ghost-button small"
              type="button"
              @click="addMembershipRow"
            >
              添加一行
            </button>
          </div>

          <div class="membership-list">
            <div v-for="(membership, index) in userForm.memberships" :key="membership.key" class="membership-row">
              <label>
                <span>租户</span>
                <SearchSelect
                  v-model="membership.tenantId"
                  :options="membershipTenantSelectOptions"
                  :disabled="!isSuperAdmin"
                  placeholder="请选择租户"
                  searchable
                />
              </label>
              <label>
                <span>角色</span>
                <SearchSelect
                  v-model="membership.role"
                  :options="tenantRoleOptions"
                  placeholder="选择角色"
                />
              </label>
              <button
                v-if="isSuperAdmin"
                class="ghost-button small danger-button"
                type="button"
                :disabled="userForm.memberships.length === 1"
                @click="removeMembershipRow(index)"
              >
                移除
              </button>
            </div>
          </div>
        </div>

        <div class="form-actions full-row">
          <button class="primary-button" type="submit">{{ editingUserId ? '保存账号' : '创建账号' }}</button>
          <button class="ghost-button" type="button" @click="closeUserModal">取消</button>
        </div>
      </form>
    </OverlayModal>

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

import ConfirmDialog from '../components/ConfirmDialog.vue'
import OverlayModal from '../components/OverlayModal.vue'
import PanelCard from '../components/PanelCard.vue'
import SearchSelect from '../components/SearchSelect.vue'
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
  memberships: MembershipRow[]
}>({
  username: '',
  displayName: '',
  password: '',
  globalRole: 'user',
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

function canEditUser(user: ManagedUser) {
  return isSuperAdmin.value || user.globalRole !== 'super_admin'
}

function canDeleteUser(user: ManagedUser) {
  if (user.id === authState.user?.id) return false
  if (user.globalRole === 'super_admin') return false
  return true
}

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

function formatDate(value: string) {
  return new Date(value).toLocaleString('zh-CN')
}

function formatMemberships(user: ManagedUser) {
  const memberships = user.memberships ?? []
  if (!memberships.length) return '-'
  return memberships
    .map((membership) => `${membership.tenantName} · ${membership.role === 'admin' ? '管理员' : '成员'}`)
    .join(' ; ')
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
</script>
