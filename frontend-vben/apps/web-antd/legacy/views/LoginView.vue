<template>
  <section class="login-page">
    <div class="login-panel">
      <div class="login-brand">
        <div class="brand-mark">
          <img class="brand-logo" src="../assets/brand/logo.svg" alt="云梦泽大数据管理平台" />
        </div>
        <div>
          <h1>云梦泽大数据管理平台</h1>
          <p class="muted">请输入账号密码登录管理台。</p>
          <p v-if="isMockApiEnabled" class="muted">本地演示账号：admin / admin</p>
        </div>
      </div>

      <form class="login-form" @submit.prevent="submitLogin">
        <label>
          <span>账号</span>
          <input v-model.trim="form.username" autocomplete="username" required placeholder="请输入账号" />
        </label>

        <label>
          <span>密码</span>
          <input
            v-model="form.password"
            type="password"
            autocomplete="current-password"
            required
            placeholder="请输入密码"
          />
        </label>

        <div v-if="errorMessage" class="notice-banner error">
          {{ errorMessage }}
        </div>

        <button class="primary-button login-button" type="submit" :disabled="submitting">
          {{ submitting ? '登录中...' : '登录' }}
        </button>
      </form>
    </div>
  </section>
</template>

<script setup lang="ts">
import { reactive, ref } from 'vue'
import { useRouter } from 'vue-router'

import { api } from '../api/client'
import { isMockApiEnabled } from '../api/mock'
import { setSession } from '../auth'

const router = useRouter()
const submitting = ref(false)
const errorMessage = ref('')

const form = reactive({
  username: isMockApiEnabled ? 'admin' : '',
  password: isMockApiEnabled ? 'admin' : ''
})

async function submitLogin() {
  errorMessage.value = ''
  submitting.value = true
  try {
    const result = await api.login(form)
    setSession(result.token, {
      user: result.user,
      globalRole: result.globalRole,
      currentTenantId: result.currentTenantId,
      currentTenantCode: result.currentTenantCode,
      currentTenantName: result.currentTenantName,
      currentTenantRole: result.currentTenantRole,
      tenants: result.tenants
    })
    await router.replace(isMockApiEnabled ? '/jobs' : '/')
  } catch (error) {
    errorMessage.value = error instanceof Error ? error.message : '登录失败'
  } finally {
    submitting.value = false
  }
}
</script>
