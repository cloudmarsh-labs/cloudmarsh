import { defineConfig } from '@vben/vite-config';
import type { Plugin } from 'vite';

function createBuildVersion() {
  const value = new Date();
  const pad = (next: number) => String(next).padStart(2, '0');
  return [
    value.getFullYear(),
    pad(value.getMonth() + 1),
    pad(value.getDate()),
    pad(value.getHours()),
    pad(value.getMinutes()),
    pad(value.getSeconds()),
  ].join('');
}

function versionPayload(version: string) {
  return JSON.stringify({ version }, null, 2);
}

function buildVersionPlugin(version: string): Plugin {
  return {
    name: 'lakehouse-vben-build-version',
    configureServer(server) {
      server.middlewares.use('/version.json', (_request, response) => {
        response.setHeader('Content-Type', 'application/json; charset=utf-8');
        response.setHeader('Cache-Control', 'no-store');
        response.end(versionPayload(version));
      });
    },
    generateBundle() {
      this.emitFile({
        type: 'asset',
        fileName: 'version.json',
        source: versionPayload(version),
      });
    },
  };
}

export default defineConfig(async () => {
  const buildVersion = process.env.VITE_BUILD_VERSION || process.env.BUILD_VERSION || createBuildVersion();
  return {
    application: {},
    vite: {
      define: {
        __APP_BUILD_VERSION__: JSON.stringify(buildVersion),
      },
      plugins: [buildVersionPlugin(buildVersion)],
      server: {
        proxy: {
          '/api': {
            changeOrigin: true,
            target: process.env.VITE_API_PROXY_TARGET || 'http://localhost:8080',
            ws: true,
          },
        },
      },
      // Monaco registers its standalone services while its ESM modules are
      // evaluated. Keeping it out of Vite's dependency pre-bundle preserves
      // that registration order and avoids missing-service errors in the
      // language contribution layer.
      optimizeDeps: {
        exclude: ['monaco-editor', 'monaco-sql-languages'],
      },
    },
  };
});
