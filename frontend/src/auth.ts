import { reactive } from 'vue'

export interface AuthUser {
  id: string
  username: string
  displayName: string
}

interface AuthState {
  token: string
  user: AuthUser | null
}

const TOKEN_KEY = 'lakehouse-platform-token'
const USER_KEY = 'lakehouse-platform-user'
const COOKIE_KEY = 'lakehouse-platform-token'

function syncTokenCookie(token: string) {
  if (token) {
    document.cookie = `${COOKIE_KEY}=${encodeURIComponent(token)}; Path=/; SameSite=Lax`
    return
  }
  document.cookie = `${COOKIE_KEY}=; Path=/; Max-Age=0; SameSite=Lax`
}

function loadUser(): AuthUser | null {
  const raw = window.localStorage.getItem(USER_KEY)
  if (!raw) return null

  try {
    return JSON.parse(raw) as AuthUser
  } catch {
    window.localStorage.removeItem(USER_KEY)
    return null
  }
}

export const authState = reactive<AuthState>({
  token: window.localStorage.getItem(TOKEN_KEY) ?? '',
  user: loadUser()
})

syncTokenCookie(authState.token)

export function setSession(token: string, user: AuthUser) {
  authState.token = token
  authState.user = user
  window.localStorage.setItem(TOKEN_KEY, token)
  window.localStorage.setItem(USER_KEY, JSON.stringify(user))
  syncTokenCookie(token)
}

export function clearSession() {
  authState.token = ''
  authState.user = null
  window.localStorage.removeItem(TOKEN_KEY)
  window.localStorage.removeItem(USER_KEY)
  syncTokenCookie('')
}

export function isAuthenticated() {
  return Boolean(authState.token)
}
