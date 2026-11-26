# Lakehouse Platform

基于现有 `Kubernetes + Flink Operator + Amoro + MinIO + Trino` 的湖仓接入中台项目骨架。

> **交接/上手指南**：先读 [docs/handover/README.md](docs/handover/README.md)。  
> 里面有系统架构、代码地图、数据模型、核心流程、部署配置、运维排障、风险清单和新人 30 天计划。  
> 对应 skill：`skills/lakehouse-platform-handover/`。

当前目录结构：

- `docs/`
  - [交接文档包](docs/handover/README.md)：架构、代码地图、数据模型、流程、部署、运维、风险、上手
  - [Grafana JWT SSO](docs/grafana-jwt-sso.md)
- `skills/`
  - 平台架构、运行时、AI、交接与上手 skill
  - `lakehouse-ui-regression`：只在本地 mock 上做前端点击回归
- `backend/`
  - Go 控制面 API，技术栈为 `cobra + gin + gorm + PostgreSQL`
- `frontend/`
  - 旧版 Vue.js 企业后台控制台，迁移期间保留作回退和功能对照
- `frontend-vben/`
  - 当前默认前端，基于官方 Vben Admin Ant Design `v5.7.0`，已接入湖仓登录、控制面 API、Vben 路由权限和迁移中的业务页面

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

环境变量示例见 [backend/.env.example](backend/.env.example)。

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
- `GET /api/v1/jobs/{id}/grafana-embed-url`
- `GET /api/v1/jobs/{id}/flink-summary`

Swagger UI：`http://localhost:8080/docs/`；OpenAPI 文档：`http://localhost:8080/docs/openapi.json`。

Swagger 页面展示控制面 API 方法、路径和认证方式。登录接口返回 Bearer Token；点击页面右上角「Authorize」填入 Token 后，可在「Try it out」里直接调用接口。POST/PUT 接口的请求体按 JSON 编辑；文件上传使用 `multipart/form-data`。Swagger UI 的脚本和样式通过 jsDelivr 加载，离线环境请使用已缓存的 Swagger UI 资源。

## 前端

默认前端地址：`http://localhost:5173`

Compose 和 Kubernetes 默认使用 `frontend-vben/apps/web-antd` 构建的 Nginx 静态镜像，并将 `/api` 反代到控制面 API。

本地开发请进入 `frontend-vben`，命令见 [Vben 前端 README](frontend-vben/README.md)。旧版 `frontend/` 仍可单独启动用于迁移对照。

### 任务详情与监控

同步任务列表里的任务名可以点击进入 `/jobs/{jobId}`，详情页是一个任务工作台：

- **任务信息**：基本配置、同步链路、Kubernetes 资源和最近运行。
- **监控**：在同一个监控区里切换「Flink 运行状态」和「Grafana 业务监控」。Flink 由后端代理 `/api/v1/jobs/{id}/dashboard/`，Web UI 自动定位到当前任务并默认收起侧边栏；Grafana 按任务映射 Flink job_name。
- **血缘**：以当前任务的源表/目标表为锚点，展开 1-3 层上下游，支持聚焦和跳全局血缘。
- **日志**：运行日志面板，支持刷新、复制、10 秒自动刷新和日志级别着色。

右上角提供「编辑任务」和「发布任务」：

- 「编辑任务」直接在当前详情页打开原有配置侧边抽屉，不再跳回列表；SQL、CDC YAML、数据加速任务都复用原有表单。
- 「发布任务」会二次确认目标；发布后留在详情页。
- 列表的「配置」仍打开同一个抽屉。

批任务支持 Flink 监控，Grafana 监控只对 CDC 实时任务开放；批任务里的 Grafana 切换项保持禁用。

生产环境使用 Grafana JWT URL Login：后端为当前湖仓用户签发 60 秒 JWT，iframe 通过 `auth_token` 自动登录 Grafana，不需要额外认证代理。

- 后端私钥、Grafana 公钥和 `auth.jwt` 配置见 [Grafana JWT SSO](docs/grafana-jwt-sso.md)；
- Grafana 必须开启 `allow_embedding`；
- 未配置后端私钥时，详情页会显示「Grafana 单点登录未配置」；
- `auth_token` 只使用 HTTPS，并在日志中脱敏。

本地开发仍可使用 Vite 代理：

1. 复制 `frontend/.env.example` 为 `frontend/.env.development.local`（仅旧版前端的 Grafana 代理配置）
2. 填写 `GRAFANA_PROXY_TARGET` 和 `GRAFANA_BASIC_AUTH`（建议只读 Grafana 服务账号）
3. 设置 `VITE_GRAFANA_EMBED_MODE=proxy`
4. 运行 `npm run dev`

批任务（SQL 加工、数据加速、补数）支持「同步状态」里的 Flink Dashboard；「任务监控」Grafana 看板只对 CDC 实时任务开放。任务详情页还提供 Flink SQL / Pipeline YAML 编辑入口。

## Docker Compose

已经提供 [docker-compose.yml](docker-compose.yml)，默认构建 Vben 前端镜像。

推荐启动方式：

1. 在 `lakehouse-platform/` 下准备 `.env`
   可以直接参考 [.env.example](.env.example)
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

已经提供 [deploy/README.md](deploy/README.md) 和 [deploy/base/kustomization.yaml](deploy/base/kustomization.yaml)。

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
