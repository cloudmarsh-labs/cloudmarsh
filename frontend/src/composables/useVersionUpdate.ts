import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

const VERSION_STORAGE_KEY = 'lakehouse-platform:build-version'
const VERSION_CHECK_INTERVAL_MS = 30 * 1000

interface VersionPayload {
  version?: string
}

function readStoredVersion() {
  try {
    return window.localStorage.getItem(VERSION_STORAGE_KEY) ?? ''
  } catch {
    return ''
  }
}

function writeStoredVersion(version: string) {
  try {
    window.localStorage.setItem(VERSION_STORAGE_KEY, version)
  } catch {
    // localStorage can be unavailable in private or restricted browser modes.
  }
}

function isNewerVersion(nextVersion: string, storedVersion: string) {
  if (!storedVersion) return false
  if (/^\d+$/.test(nextVersion) && /^\d+$/.test(storedVersion)) {
    return nextVersion.length === storedVersion.length ? nextVersion > storedVersion : nextVersion !== storedVersion
  }
  return nextVersion !== storedVersion
}

function readMockVersion(currentVersion: string) {
  if (!import.meta.env.DEV) return ''

  const params = new URLSearchParams(window.location.search)
  const explicitVersion = String(params.get('mockVersion') ?? '').trim()
  if (explicitVersion) return explicitVersion

  if (params.get('mockVersionUpdate') === '1') {
    return currentVersion ? `${currentVersion}99` : '99999999999999'
  }

  return ''
}

async function fetchRemoteVersion(currentVersion: string) {
  const mockVersion = readMockVersion(currentVersion)
  if (mockVersion) return mockVersion

  const response = await fetch(`/version.json?t=${Date.now()}`, {
    cache: 'no-store'
  })
  if (!response.ok) {
    return ''
  }
  const payload = (await response.json()) as VersionPayload
  return String(payload.version ?? '').trim()
}

export function useVersionUpdate() {
  const latestVersion = ref('')
  const updateVisible = ref(false)
  const updateNudgeVisible = ref(false)
  const currentVersion = (typeof __APP_BUILD_VERSION__ === 'string' ? __APP_BUILD_VERSION__ : '').trim()
  const postponedVersion = ref('')
  let checkTimer: number | null = null
  let checking = false

  const displayVersion = computed(() => latestVersion.value || currentVersion)

  function markCurrentVersion() {
    if (!currentVersion) return
    const storedVersion = readStoredVersion()
    if (!storedVersion) {
      writeStoredVersion(currentVersion)
      return
    }
    if (isNewerVersion(currentVersion, storedVersion)) {
      writeStoredVersion(currentVersion)
    }
  }

  function compareRemoteVersion(nextVersion: string) {
    if (!nextVersion || !currentVersion) return
    if (isNewerVersion(nextVersion, currentVersion)) {
      latestVersion.value = nextVersion
      if (nextVersion === postponedVersion.value) {
        updateNudgeVisible.value = true
        return
      }
      updateNudgeVisible.value = false
      updateVisible.value = true
    }
  }

  async function checkVersion() {
    if (checking || updateVisible.value) return
    checking = true
    try {
      markCurrentVersion()
      const remoteVersion = await fetchRemoteVersion(currentVersion)
      compareRemoteVersion(remoteVersion)
    } catch {
      // Version checking should never block normal platform usage.
    } finally {
      checking = false
    }
  }

  function refreshForUpdate() {
    const nextVersion = latestVersion.value || currentVersion
    if (nextVersion) {
      writeStoredVersion(nextVersion)
    }
    window.location.reload()
  }

  function postponeUpdate() {
    postponedVersion.value = latestVersion.value
    updateVisible.value = false
    updateNudgeVisible.value = Boolean(latestVersion.value)
  }

  function startVersionCheck() {
    void checkVersion()
    checkTimer = window.setInterval(() => {
      void checkVersion()
    }, VERSION_CHECK_INTERVAL_MS)
  }

  function stopVersionCheck() {
    if (checkTimer !== null) {
      window.clearInterval(checkTimer)
      checkTimer = null
    }
  }

  onMounted(startVersionCheck)
  onBeforeUnmount(stopVersionCheck)

  return {
    currentVersion,
    displayVersion,
    postponeUpdate,
    updateNudgeVisible,
    updateVisible,
    refreshForUpdate
  }
}
