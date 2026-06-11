import { defineConfig, loadEnv, type Plugin } from 'vite'
import vue from '@vitejs/plugin-vue'

function createBuildVersion() {
  const value = new Date()
  const pad = (next: number) => String(next).padStart(2, '0')
  return [
    value.getFullYear(),
    pad(value.getMonth() + 1),
    pad(value.getDate()),
    pad(value.getHours()),
    pad(value.getMinutes()),
    pad(value.getSeconds())
  ].join('')
}

function versionPayload(version: string) {
  return JSON.stringify(
    {
      version
    },
    null,
    2
  )
}

function buildVersionPlugin(version: string): Plugin {
  return {
    name: 'lakehouse-build-version',
    configureServer(server) {
      server.middlewares.use('/version.json', (_request, response) => {
        response.setHeader('Content-Type', 'application/json; charset=utf-8')
        response.setHeader('Cache-Control', 'no-store')
        response.end(versionPayload(version))
      })
    },
    generateBundle() {
      this.emitFile({
        type: 'asset',
        fileName: 'version.json',
        source: versionPayload(version)
      })
    }
  }
}

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const proxyTarget = env.VITE_API_PROXY_TARGET || 'http://localhost:8080'
  const buildVersion = env.VITE_BUILD_VERSION || env.BUILD_VERSION || createBuildVersion()

  return {
    plugins: [vue(), buildVersionPlugin(buildVersion)],
    define: {
      __APP_BUILD_VERSION__: JSON.stringify(buildVersion)
    },
    build: {
      cssCodeSplit: false
    },
    server: {
      port: 5173,
      proxy: {
        '/api': {
          target: proxyTarget,
          changeOrigin: true
        }
      }
    }
  }
})
