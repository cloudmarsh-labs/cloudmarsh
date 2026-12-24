<template>
  <a-layout
    class="ant-shell"
    :class="{
      'is-sider-collapsed': sidebarCollapsed,
      'is-ai-console-route': isAiConsoleRoute
    }"
  >
    <a-layout-sider
      class="ant-shell-sider"
      :class="{ 'is-collapsed': sidebarCollapsed }"
      :collapsed="sidebarCollapsed"
      :collapsed-width="72"
      :trigger="null"
      :width="272"
      collapsible
    >
      <div class="ant-shell-brand">
        <div class="brand-mark">
          <img class="brand-logo" src="../assets/brand/logo.svg" alt="云梦泽大数据管理平台" />
        </div>
        <div class="brand-copy">
          <h1>云梦泽大数据管理平台</h1>
          <p>湖仓管理台</p>
        </div>
        <a-button class="ant-sider-collapse" type="text" @click="sidebarCollapsed = !sidebarCollapsed">
          <template #icon>
            <MenuUnfoldOutlined v-if="sidebarCollapsed" />
            <MenuFoldOutlined v-else />
          </template>
        </a-button>
      </div>

      <p class="ant-shell-section">工作台</p>
      <a-menu
        class="ant-shell-menu"
        mode="inline"
        theme="dark"
        :selected-keys="[activeMenuKey]"
        @click="handleMenuClick"
      >
        <a-menu-item v-for="item in navItems" :key="item.to">
          <template #icon>
            <component :is="item.icon" />
          </template>
          <span class="ant-shell-menu-title">
            <span>{{ item.title }}</span>
            <span v-if="item.badge" class="ant-shell-menu-badge">{{ item.badge }}</span>
          </span>
          <span class="ant-shell-menu-note">
            <span>{{ item.note }}</span>
          </span>
        </a-menu-item>
      </a-menu>
    </a-layout-sider>

    <a-layout class="ant-shell-main">
      <a-layout-header class="ant-shell-header">
        <div class="page-heading">
          <p class="page-breadcrumb">平台 / {{ pageTitle }}</p>
          <h2>{{ pageTitle }}</h2>
          <p v-if="pageSubtitle" class="page-subtitle">{{ pageSubtitle }}</p>
        </div>

        <div class="ant-shell-actions">
          <div v-if="authState.tenants.length > 0" class="ant-tenant-control">
            <span class="ant-tenant-label">空间</span>
            <a-select
              class="ant-tenant-select-control"
              :value="authState.currentTenantId"
              :options="tenantOptions"
              placeholder="选择空间"
              show-search
              option-filter-prop="label"
              @change="handleTenantChange"
            />
          </div>

          <a-dropdown :trigger="['click']">
            <a-button class="ant-user-trigger" type="default">
              <a-avatar class="ant-user-avatar" :size="36">{{ userInitial }}</a-avatar>
              <span class="ant-user-copy">
                <strong>{{ authState.user?.displayName ?? '未登录' }}</strong>
                <span>{{ authState.user?.username ?? '' }}</span>
              </span>
              <DownOutlined />
            </a-button>
            <template #overlay>
              <a-menu @click="handleUserMenuClick">
                <a-menu-item key="logout">
                  <LogoutOutlined />
                  退出登录
                </a-menu-item>
              </a-menu>
            </template>
          </a-dropdown>
        </div>
      </a-layout-header>

      <a-layout-content class="ant-shell-content">
        <section class="content-surface">
          <slot />
        </section>
      </a-layout-content>
    </a-layout>
  </a-layout>
</template>

<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  ApartmentOutlined,
  BranchesOutlined,
  DatabaseOutlined,
  DownOutlined,
  FieldTimeOutlined,
  FileSearchOutlined,
  HomeOutlined,
  LogoutOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  RobotOutlined,
  SyncOutlined,
  TableOutlined,
  TeamOutlined
} from '@ant-design/icons-vue'

import { api } from '../api/client'
import { authState, canManageAccess, canManageSources, clearSession, isSuperAdmin, setCurrentTenant, updateAuthContext } from '../auth'

interface NavItem {
  to: string
  title: string
  note: string
  badge?: string
  icon: unknown
}

const router = useRouter()
const route = useRoute()
const sidebarCollapsed = ref(false)
const isAiConsoleRoute = computed(() => route.path.startsWith('/ai-task-console') || route.path.startsWith('/ai-diagnosis'))

const navItems = computed(() => {
  const items: NavItem[] = [
    { to: '/', title: '概览', note: '平台总览', icon: HomeOutlined },
    { to: '/ai-task-console', title: 'AI任务控制台', note: '诊断与操作', icon: RobotOutlined }
  ]

  if (canManageSources()) {
    items.push({ to: '/sources', title: '数据源', note: '连接与探表', icon: DatabaseOutlined })
  }

  items.push(
    { to: '/lineage', title: '血缘地图', note: '依赖影响面', icon: BranchesOutlined },
    { to: '/lakehouse-assets', title: '湖仓资产', note: '表资产状态', icon: TableOutlined },
    { to: '/jobs', title: '同步任务', note: '发布与回滚', icon: SyncOutlined },
    { to: '/dags', title: 'DAG编排', note: '上下游调度', icon: ApartmentOutlined },
    {
      to: '/backfill-sensors',
      title: '回溯与补数',
      note: '手动补数与自动感知',
      icon: FieldTimeOutlined
    }
  )

  if (canManageAccess()) {
    items.push({ to: '/access', title: '租户与权限', note: '空间与成员管理', icon: TeamOutlined })
  }

  if (isSuperAdmin()) {
    items.push({ to: '/audits', title: '审计日志', note: '操作追踪', icon: FileSearchOutlined })
  }

  return items
})

const pageTitle = computed(() => {
  if (route.path.startsWith('/backfill-sensors')) return '回溯与补数'
  return String(route.meta.title ?? '云梦泽大数据管理平台')
})
const pageSubtitle = computed(() => {
  if (route.path.startsWith('/backfill-sensors')) return '统一发起历史补数并管理自动感知规则'
  return String(route.meta.subtitle ?? '')
})
const userInitial = computed(() => (authState.user?.displayName?.slice(0, 1) ?? 'U').toUpperCase())
const activeMenuKey = computed(() => {
  if (route.path.startsWith('/ai-task-console') || route.path.startsWith('/ai-diagnosis')) return '/ai-task-console'
  if (route.path.startsWith('/lineage')) return '/lineage'
  if (route.path.startsWith('/lakehouse-assets') || route.path.startsWith('/assets')) return '/lakehouse-assets'
  if (route.path.startsWith('/backfill-sensors')) return '/backfill-sensors'
  if (route.path.startsWith('/sources')) return '/sources'
  if (route.path.startsWith('/jobs')) return '/jobs'
  if (route.path.startsWith('/dags')) return '/dags'
  if (route.path.startsWith('/access')) return '/access'
  if (route.path.startsWith('/audits')) return '/audits'
  return '/'
})
const tenantOptions = computed(() =>
  authState.tenants.map((tenant) => ({
    label: tenant.name,
    value: tenant.id
  }))
)

onMounted(async () => {
  if (!authState.token) return

  try {
    const context = await api.currentUser()
    updateAuthContext(context)
  } catch {
    // request helper already handles invalid session
  }
})

async function handleTenantChange(value: string | number | null) {
  const tenantId = value == null ? '' : String(value)
  if (!tenantId || tenantId === authState.currentTenantId) return

  setCurrentTenant(tenantId)
  try {
    const context = await api.currentUser()
    updateAuthContext(context)
  } finally {
    window.location.reload()
  }
}

function handleMenuClick(event: { key: string | number }) {
  const target = String(event.key)
  if (target !== route.path) {
    void router.push(target)
  }
}

function handleUserMenuClick(event: { key: string | number }) {
  if (event.key === 'logout') {
    void logout()
  }
}

async function logout() {
  clearSession()
  await router.replace('/login')
}
</script>
