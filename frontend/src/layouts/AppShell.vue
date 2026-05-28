<template>
  <div class="shell">
    <aside class="sidebar">
      <div class="brand">
        <div class="brand-mark">LH</div>
        <div class="brand-copy">
          <h1>Lakehouse</h1>
          <p>管理台</p>
        </div>
      </div>

      <nav class="nav">
        <p class="nav-section">工作台</p>
        <RouterLink v-for="item in navItems" :key="item.to" :to="item.to" class="nav-link">
          <span class="nav-link-title">{{ item.title }}</span>
          <span class="nav-link-note">{{ item.note }}</span>
        </RouterLink>
      </nav>
    </aside>

    <main class="content">
      <header class="page-header panel-shell">
        <div class="page-heading">
          <p class="page-breadcrumb">平台 / {{ pageTitle }}</p>
          <h2>{{ pageTitle }}</h2>
          <p class="page-subtitle">{{ pageSubtitle }}</p>
        </div>
        <div class="header-actions">
          <div class="header-context">
            <div class="header-chip subtle-chip">
              <span class="status-dot"></span>
              <span>{{ authState.currentTenantName || '当前空间' }}</span>
            </div>

            <label v-if="authState.tenants.length > 0" class="tenant-switcher">
              <span>切换空间</span>
              <SearchSelect
                :model-value="authState.currentTenantId"
                :options="tenantOptions"
                placeholder="选择空间"
                searchable
                @change="handleTenantChange"
              />
            </label>
          </div>

          <div class="user-menu" @mouseenter="menuOpen = true" @mouseleave="menuOpen = false">
            <button class="user-trigger" type="button" @click="menuOpen = !menuOpen">
              <span class="user-avatar">{{ userInitial }}</span>
              <span class="user-trigger-copy">
                <strong>{{ authState.user?.displayName ?? '未登录' }}</strong>
                <span>{{ authState.user?.username ?? '' }}</span>
              </span>
              <span class="user-trigger-arrow">▾</span>
            </button>

            <Transition name="menu-pop">
              <div v-if="menuOpen" class="user-dropdown">
                <div class="user-dropdown-head">
                  <strong>{{ authState.user?.displayName ?? '未登录' }}</strong>
                  <span>{{ authState.user?.username ?? '' }}</span>
                </div>
                <button class="dropdown-item danger-text" type="button" @click="logout">
                  退出登录
                </button>
              </div>
            </Transition>
          </div>
        </div>
      </header>

      <section class="content-surface">
        <slot />
      </section>
    </main>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'

import { api } from '../api/client'
import { authState, canManageAccess, canManageSources, clearSession, setCurrentTenant, updateAuthContext } from '../auth'
import SearchSelect from '../components/SearchSelect.vue'

const router = useRouter()
const route = useRoute()
const menuOpen = ref(false)

const navItems = computed(() => {
  const items = [
    { to: '/', title: '概览', note: '平台总览' },
    { to: '/ai-task-console', title: 'AI任务控制台', note: '诊断与操作' }
  ]

  if (canManageSources()) {
    items.push({ to: '/sources', title: '数据源', note: '连接与探表' })
  }

  items.push(
    { to: '/jobs', title: '同步任务', note: '发布与回滚' },
    { to: '/dags', title: 'DAG 编排', note: '上下游调度' },
    { to: '/monitoring', title: '任务监控', note: 'Flink Dashboard' }
  )

  if (canManageAccess()) {
    items.push({ to: '/access', title: '租户与权限', note: '空间与成员管理' })
  }

  return items
})

const pageTitle = computed(() => String(route.meta.title ?? '湖仓平台'))
const pageSubtitle = computed(() => String(route.meta.subtitle ?? ''))
const userInitial = computed(() => (authState.user?.displayName?.slice(0, 1) ?? 'U').toUpperCase())
const tenantOptions = computed(() =>
  authState.tenants.map((tenant) => ({
    label: tenant.name,
    value: tenant.id,
    keywords: [tenant.code]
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

async function logout() {
  menuOpen.value = false
  clearSession()
  await router.replace('/login')
}
</script>
