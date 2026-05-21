import { reactive } from 'vue'

export type GlobalRole = 'user' | 'super_admin'
export type TenantRole = 'admin' | 'member'

export interface AuthUser {
  id: string
  username: string
  displayName: string
}

export interface AuthTenant {
  id: string
  code: string
  name: string
  role: TenantRole
}

export interface AuthContext {
  user: AuthUser
  globalRole: GlobalRole
  currentTenantId: string
  currentTenantCode: string
  currentTenantName: string
  currentTenantRole: TenantRole
  tenants: AuthTenant[]
}

interface AuthState {
  token: string
  user: AuthUser | null
  globalRole: GlobalRole | ''
  currentTenantId: string
  currentTenantCode: string
  currentTenantName: string
  currentTenantRole: TenantRole | ''
  tenants: AuthTenant[]
}

const TOKEN_KEY = 'lakehouse-platform-token'
const CONTEXT_KEY = 'lakehouse-platform-auth-context'
const COOKIE_KEY = 'lakehouse-platform-token'
const TENANT_COOKIE_KEY = 'lakehouse-platform-tenant'

function syncTokenCookie(token: string) {
  if (token) {
    document.cookie = `${COOKIE_KEY}=${encodeURIComponent(token)}; Path=/; SameSite=Lax`
    return
  }
  document.cookie = `${COOKIE_KEY}=; Path=/; Max-Age=0; SameSite=Lax`
}

function syncTenantCookie(tenantId: string) {
  if (tenantId) {
    document.cookie = `${TENANT_COOKIE_KEY}=${encodeURIComponent(tenantId)}; Path=/; SameSite=Lax`
    return
  }
  document.cookie = `${TENANT_COOKIE_KEY}=; Path=/; Max-Age=0; SameSite=Lax`
}

function loadContext(): AuthContext | null {
  const raw = window.localStorage.getItem(CONTEXT_KEY)
  if (!raw) return null

  try {
    return JSON.parse(raw) as AuthContext
  } catch {
    window.localStorage.removeItem(CONTEXT_KEY)
    return null
  }
}

const initialContext = loadContext()

export const authState = reactive<AuthState>({
  token: window.localStorage.getItem(TOKEN_KEY) ?? '',
  user: initialContext?.user ?? null,
  globalRole: initialContext?.globalRole ?? '',
  currentTenantId: initialContext?.currentTenantId ?? '',
  currentTenantCode: initialContext?.currentTenantCode ?? '',
  currentTenantName: initialContext?.currentTenantName ?? '',
  currentTenantRole: initialContext?.currentTenantRole ?? '',
  tenants: initialContext?.tenants ?? []
})

syncTokenCookie(authState.token)
syncTenantCookie(authState.currentTenantId)

export function setSession(token: string, context: AuthContext) {
  authState.token = token
  updateAuthContext(context)
  window.localStorage.setItem(TOKEN_KEY, token)
  syncTokenCookie(token)
}

export function updateAuthContext(context: AuthContext) {
  authState.user = context.user
  authState.globalRole = context.globalRole
  authState.currentTenantId = context.currentTenantId
  authState.currentTenantCode = context.currentTenantCode
  authState.currentTenantName = context.currentTenantName
  authState.currentTenantRole = context.currentTenantRole
  authState.tenants = context.tenants
  window.localStorage.setItem(CONTEXT_KEY, JSON.stringify(context))
  syncTenantCookie(context.currentTenantId)
}

export function setCurrentTenant(tenantId: string) {
  const nextTenant = authState.tenants.find((tenant) => tenant.id === tenantId)
  if (!nextTenant) return

  authState.currentTenantId = nextTenant.id
  authState.currentTenantCode = nextTenant.code
  authState.currentTenantName = nextTenant.name
  authState.currentTenantRole = nextTenant.role
  persistCurrentContext()
}

export function clearSession() {
  authState.token = ''
  authState.user = null
  authState.globalRole = ''
  authState.currentTenantId = ''
  authState.currentTenantCode = ''
  authState.currentTenantName = ''
  authState.currentTenantRole = ''
  authState.tenants = []
  window.localStorage.removeItem(TOKEN_KEY)
  window.localStorage.removeItem(CONTEXT_KEY)
  syncTokenCookie('')
  syncTenantCookie('')
}

export function isAuthenticated() {
  return Boolean(authState.token)
}

export function isSuperAdmin() {
  return authState.globalRole === 'super_admin'
}

export function isTenantAdmin() {
  return authState.currentTenantRole === 'admin'
}

export function canManageAccess() {
  return isSuperAdmin() || isTenantAdmin()
}

export function canManageSources() {
  return isSuperAdmin() || isTenantAdmin()
}

function persistCurrentContext() {
  if (!authState.user || !authState.currentTenantId) return

  updateAuthContext({
    user: authState.user,
    globalRole: authState.globalRole as GlobalRole,
    currentTenantId: authState.currentTenantId,
    currentTenantCode: authState.currentTenantCode,
    currentTenantName: authState.currentTenantName,
    currentTenantRole: authState.currentTenantRole as TenantRole,
    tenants: authState.tenants
  })
}
