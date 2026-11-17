/// <reference types="vite/client" />

declare const __APP_BUILD_VERSION__: string

interface ImportMetaEnv {
  readonly VITE_USE_MOCK?: string
  readonly VITE_GRAFANA_BASE_URL?: string
  readonly VITE_GRAFANA_DASHBOARD_UID?: string
  readonly VITE_GRAFANA_DASHBOARD_SLUG?: string
  readonly VITE_GRAFANA_DASHBOARD_TITLE?: string
  readonly VITE_GRAFANA_EMBED_MODE?: 'mock' | 'proxy' | 'direct'
  readonly VITE_GRAFANA_PROXY_PORT?: string
}

interface ImportMeta {
  readonly env: ImportMetaEnv
}
