# CloudMarsh Vben Frontend

This workspace is based on the official Vben Admin Ant Design application (`v5.7.0`) and is the new frontend boundary for CloudMarsh.

The former Vue + Ant Design application remains in `../frontend` during the staged migration. The migrated workspace keeps the existing control-plane API contract under `/api/v1`, while Vben owns the application shell, route generation, login flow, access store, preferences, tabs and component adapters.

This is a frontend replacement project. The backend API, business rules and data model stay unchanged; new pages should call the existing `/api/v1` endpoints instead of adding a parallel service layer.

The Vben lakehouse routes currently include the real dashboard, source list, paginated sync job list (`/lakehouse/jobs`) with the existing task creation flow and lifecycle actions, sync job configuration and detail pages (`/lakehouse/jobs/:id/config`, `/lakehouse/jobs/:id`), lakehouse assets (`/lakehouse/assets`), lineage (`/lakehouse/lineage`), DAG list/detail with local graph editing (`/lakehouse/dags`), backfill workspace (`/lakehouse/backfill`), tenant/access administration (`/lakehouse/access`), audit logs (`/lakehouse/audits`) and local mock operation data. The legacy implementation is retained under `apps/web-antd/legacy` while each module is migrated. The SQL workbench route remains an explicit placeholder until a separate Trino/API integration phase is approved.

## Development

```bash
pnpm install
pnpm --filter @lakehouse-platform/web run dev
```

For a local UI-only demo, enable the built-in Axios mock adapter. It covers the migrated lakehouse pages without contacting a backend; use `admin / admin` to sign in:

```bash
VITE_LAKEHOUSE_MOCK=true pnpm --filter @lakehouse-platform/web run dev -- --host 127.0.0.1 --port 5173
```

Leave `VITE_LAKEHOUSE_MOCK` unset in normal development or production to keep using the existing control-plane API.

The Vite dev server proxies `/api` to `http://localhost:8080`. Set `VITE_API_PROXY_TARGET` or update `apps/web-antd/vite.config.ts` when the backend runs elsewhere.

## Validation

```bash
pnpm --filter @lakehouse-platform/web run typecheck
pnpm --filter @lakehouse-platform/web run build
```

Kubernetes 和 Compose 的镜像构建入口都是 `apps/web-antd/Dockerfile.k8s`，Docker build context 为仓库根目录，镜像只包含平台 Web；`/docs/` 仍为 Swagger，`/guide` 与 `/guide/` 会跳转到独立文档站 https://cloudmarsh-labs.github.io/ 。项目根目录的 `docker-compose.yml` 已默认使用 Vben 前端；旧版 `../frontend` 仅作为迁移期间的回退实现保留。

## Migration order

1. Vben shell, login and existing tenant context (current milestone)
2. Move sources, jobs, lakehouse assets and DAG workflows into Vben page modules
3. Continue with source CRUD, backfill rule configuration and the remaining existing job configuration surfaces
4. Migrate the existing SQL workbench and result views when the Trino/API phase starts
5. Migrate Grafana/Flink operations views and refine resource/table-level permission surfaces
