<template>
  <div class="shell">
    <aside class="sidebar">
      <div class="brand">
        <div class="brand-mark">LH</div>
        <div class="brand-copy">
          <h1>Lakehouse</h1>
          <p>Platform Console</p>
        </div>
      </div>

      <nav class="nav">
        <p class="nav-section">工作台</p>
        <RouterLink to="/" class="nav-link">
          <span class="nav-link-title">概览</span>
          <span class="nav-link-note">平台总览</span>
        </RouterLink>
        <RouterLink to="/sources" class="nav-link">
          <span class="nav-link-title">数据源</span>
          <span class="nav-link-note">连接与探表</span>
        </RouterLink>
        <RouterLink to="/jobs" class="nav-link">
          <span class="nav-link-title">同步任务</span>
          <span class="nav-link-note">发布与回滚</span>
        </RouterLink>
        <RouterLink to="/monitoring" class="nav-link">
          <span class="nav-link-title">任务监控</span>
          <span class="nav-link-note">Flink Dashboard</span>
        </RouterLink>
      </nav>
    </aside>

    <main class="content">
      <header class="page-header panel-shell">
        <div class="page-heading">
          <p class="page-breadcrumb">Lakehouse Platform / {{ pageTitle }}</p>
          <h2>{{ pageTitle }}</h2>
          <p class="page-subtitle">{{ pageSubtitle }}</p>
        </div>
        <div class="header-actions">
          <div class="header-chip subtle-chip">
            <span class="status-dot"></span>
            <span>Control Plane</span>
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
import { computed, ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'

import { authState, clearSession } from '../auth'

const router = useRouter()
const route = useRoute()
const menuOpen = ref(false)

const pageTitle = computed(() => String(route.meta.title ?? '湖仓平台'))
const pageSubtitle = computed(() => String(route.meta.subtitle ?? ''))
const userInitial = computed(() => (authState.user?.displayName?.slice(0, 1) ?? 'U').toUpperCase())

async function logout() {
  menuOpen.value = false
  clearSession()
  await router.replace('/login')
}
</script>
