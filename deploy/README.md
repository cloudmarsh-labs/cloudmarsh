# Kubernetes Deploy

这套目录用于把 `lakehouse-platform` 部署到 Kubernetes。

当前默认部署 namespace：

- `lakehouse`

当前提供的是一套可直接改参数后落地的基础清单，包含：

- `namespace`
- `lakehouse-platform-api`
- `lakehouse-platform-web`
- `ConfigMap`
- `ServiceAccount + RBAC`

## 目录结构

- `base/`
  - 基础部署清单

## 部署前需要改的内容

1. 修改镜像地址

文件：

- `base/backend.yaml`
- `base/frontend.yaml`

把以下占位镜像改成你自己的仓库地址：

- `harbor-dc.example.invalid/lakehouse/lakehouse-platform-backend:<tag>`
- `harbor-dc.example.invalid/lakehouse/lakehouse-platform-frontend:<tag>`

2. 修改连接与鉴权参数

文件：

- `base/configmap.yaml`
- `base/backend-agent-secret.yaml`

至少修改数据库、Amoro/MinIO、运行镜像和依赖 JAR 地址。密码、JWT、对象存储密钥、AI key 和告警 webhook 只放在 `backend-agent-secret.yaml`，部署前请替换其中全部 `REPLACE_*` 值。

管理员密码必须满足当前后端强密码规则：

- 至少 12 位
- 包含大写字母
- 包含小写字母
- 包含数字
- 包含特殊字符
- 不能包含空格

## Agent CLI 鉴权

后端新增了 OAuth2 Client Credentials 端点：

```text
POST /api/v1/auth/agent-token
```

`base/configmap.yaml` 配置客户端 ID、Agent 用户和 TTL；client secret 放在独立 Secret：

```text
base/backend-agent-secret.yaml
  AGENT_AUTH_CLIENT_SECRET
```

以及：

```text
AGENT_AUTH_CLIENT_ID
AGENT_AUTH_USERNAME
AGENT_AUTH_TOKEN_TTL_SECONDS
```

并创建一个专用平台用户（例如 `agent-bot`）分配给对应租户，按最小权限授予任务查看/发布权限。不要把 admin 账号给 Agent 使用。

DSH Agent 的 Secret 中使用相同的 client id/secret：

```text
LAKEHOUSE_API_URL
LAKEHOUSE_AGENT_CLIENT_ID
LAKEHOUSE_AGENT_CLIENT_SECRET
LAKEHOUSE_TENANT_ID
```

CLI 会自动换取短时 Token 并刷新；发布命令必须带 `--yes`，由用户确认后执行。

## 镜像构建示例

后端：

```bash
docker buildx build \
  --platform linux/amd64 \
  -t harbor-dc.example.invalid/lakehouse/lakehouse-platform-backend:<tag> \
  ./backend \
  --push
```

前端：

```bash
docker buildx build \
  --platform linux/amd64 \
  -f ./frontend-vben/apps/web-antd/Dockerfile.k8s \
  --build-arg BUILD_VERSION=$(date +%Y%m%d%H%M%S) \
  -t harbor-dc.example.invalid/lakehouse/lakehouse-platform-frontend:<tag> \
  ./frontend-vben \
  --push
```

## 部署

```bash
kubectl apply -k deploy/base
```

## 前端如何连接后端

前端代码里统一请求相对路径：

- `/api/v1/...`

开发环境下通过 Vite 代理转发，配置在：

- `frontend-vben/apps/web-antd/vite.config.ts`

Kubernetes 生产环境下通过前端容器内的 Nginx 反代，配置在：

- `frontend-vben/apps/web-antd/nginx.conf`

当前已经配置成：

- `/api/*` -> `http://lakehouse-platform-api:8080`
- `/` -> 前端静态资源

## 当前环境变量说明

后端非敏感配置放在 `ConfigMap`：

- `APP_PORT`
- `DB_HOST`
- `DB_PORT`
- `DB_NAME`
- `DB_SSLMODE`
- `DB_TIMEZONE`
- `JWT_ISSUER`
- `JWT_EXPIRE_HOURS`
- `ADMIN_USERNAME`
- `ADMIN_DISPLAY_NAME`
- `DB_USER`

敏感配置放在 `lakehouse-agent-auth` Secret：

- `DB_PASSWORD`
- `JWT_SECRET`
- `ADMIN_PASSWORD`
- `AMORO_PASSWORD`
- `S3_ACCESS_KEY` / `S3_SECRET_KEY`
- `AI_API_KEY`
- `WECOM_ALERT_WEBHOOK_URL`

## 当前默认数据库配置

基础清单使用通用的 `postgres` 服务名和 `lakehouse_platform` 数据库名。请按测试集群修改 `base/configmap.yaml` 中的主机、用户名和库名，并把数据库密码放进 Secret。

## Kubernetes 发布配置

平台发布同步任务到集群时，后端会使用 Pod 自身的 ServiceAccount 调用 Kubernetes API。

当前基础清单已经包含：

- `lakehouse-platform-runtime` ServiceAccount
- 读写 `ConfigMap`
- 读写 `CronJob`
- 读写 `flinkdeployments.flink.apache.org`

任务生成产物默认使用的运行账号来自：

- `K8S_RELEASE_SERVICE_ACCOUNT`

如你集群内实际执行 Flink 作业使用的不是 `flink`，请同步修改：

- `base/configmap.yaml`

## ClickHouse 协议说明

现在平台里 `ClickHouse` 数据源支持两种协议：

- `http`
- `native`

如果你在页面里选择的是：

- `http`，建议端口填 `8123` 或 `8443`
- `native`，建议端口填 `9000` 或 `9440`
