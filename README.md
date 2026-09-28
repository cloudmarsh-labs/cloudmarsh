# Lakehouse Platform

基于现有 `Kubernetes + Flink Operator + Amoro + MinIO + Trino` 的湖仓接入中台项目骨架。

当前目录结构：

- `docs/`
  - [租户使用手册](docs/tenant-user-manual.md)
- `skills/`
  - 平台架构、运行时与 AI 板块 skill
  - `lakehouse-ui-regression`：只在本地 mock 上做前端点击回归
- `backend/`
  - Go 控制面 API，技术栈为 `cobra + gin + gorm + PostgreSQL`
- `frontend/`
  - Vue.js 企业后台控制台骨架，采用列表页 + 内部弹框/抽屉模式

## 当前已实现

- Cobra 命令入口
- Gin API 路由骨架
- GORM + PostgreSQL 连接与自动建表
- JWT 登录鉴权与管理员初始化
- 数据源管理 API
- MySQL / ClickHouse 真实连接测试
- MySQL / ClickHouse 真实表发现
- 同步任务 API 骨架
- Flink SQL / FlinkDeployment / CronJob 模板预览
- 发布版本记录的数据库实现
- 控制台页面：
  - 总览
  - 数据源管理
  - 同步任务列表与创建
  - 任务详情与产物预览

## 后端接口

默认地址：`http://localhost:8080`

启动命令：

- `go run ./cmd/server serve`

环境变量示例见 [backend/.env.example](/Users/Example/Downloads/flink-sync/lakehouse-platform/backend/.env.example)。

支持两种数据库注入方式：

- 直接传 `DATABASE_URL` 或 `DB_DSN`
- 分别传 `DB_HOST`、`DB_PORT`、`DB_USER`、`DB_PASSWORD`、`DB_NAME`、`DB_SSLMODE`、`DB_TIMEZONE`

主要接口：

- `GET /api/v1/health`
- `POST /api/v1/auth/login`
- `GET /api/v1/auth/me`
- `GET /api/v1/dashboard`
- `GET /api/v1/sources`
- `POST /api/v1/sources`
- `PUT /api/v1/sources/{id}`
- `DELETE /api/v1/sources/{id}`
- `POST /api/v1/sources/{id}/test`
- `POST /api/v1/sources/{id}/discover`
- `GET /api/v1/sources/{id}/tables`
- `GET /api/v1/jobs`
- `POST /api/v1/jobs`
- `GET /api/v1/jobs/{id}`
- `POST /api/v1/jobs/{id}/preview`
- `POST /api/v1/jobs/{id}/release`
- `GET /api/v1/jobs/{id}/releases`

## 前端

默认 Vite 地址：`http://localhost:5173`

已配置 `/api` 代理到 `http://localhost:8080`。

## Docker Compose

已经提供 [docker-compose.yml](/Users/Example/Downloads/flink-sync/lakehouse-platform/docker-compose.yml)。

推荐启动方式：

1. 在 `lakehouse-platform/` 下准备 `.env`
   可以直接参考 [/.env.example](/Users/Example/Downloads/flink-sync/lakehouse-platform/.env.example)
2. 启动全部服务
```bash
docker compose up --build
```

启动后默认访问：

- 前端：`http://localhost:5173`
- 后端：`http://localhost:8080`
- PostgreSQL：`localhost:5434`

### 初始化说明

- PostgreSQL 数据库由 `postgres` 容器根据 `POSTGRES_DB` 自动创建
- 业务表结构由后端启动时执行 `GORM AutoMigrate` 自动初始化
- 管理员账号由后端启动时自动初始化
- 当前不需要额外手写初始化 SQL 文件

如果后续需要预置枚举、管理员账号或初始化配置，再增加 `docker-entrypoint-initdb.d/*.sql` 即可

默认管理员账号来自环境变量：

- `ADMIN_USERNAME`
- `ADMIN_PASSWORD`
- `ADMIN_DISPLAY_NAME`

## Kubernetes 部署

已经提供 [deploy/README.md](/Users/Example/Downloads/flink-sync/lakehouse-platform/deploy/README.md) 和 [deploy/base/kustomization.yaml](/Users/Example/Downloads/flink-sync/lakehouse-platform/deploy/base/kustomization.yaml)。

当前部署清单包含：

- namespace
- PostgreSQL
- backend
- frontend
- ConfigMap
- Secret
- Ingress

## 下一步建议

1. 接 Kubernetes API，完成 FlinkDeployment / CronJob 发布。
2. 增加更完整的用户管理、修改密码和 RBAC。
3. 增加运行状态采集、错误摘要和日志跳转。
4. 把 SQL 模板做成真正可按源字段类型推导的生成器。
5. 增加任务编辑、删除和更细粒度的发布策略。
