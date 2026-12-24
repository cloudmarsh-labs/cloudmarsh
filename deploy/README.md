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

至少修改数据库、Amoro/MinIO 和运行镜像。默认依赖已切换到可验证的 Apache/Iceberg/Flink CDC 3.7.0-1.20 构件，并打包进部署 YAML 指定的 Flink Runtime 镜像；ClickHouse 的 Flink JDBC 方言仍是来源未闭环的历史快照，当前只作为兼容构件随镜像发布，不能标记为官方构件。密码、JWT、对象存储密钥、AI key 和告警 webhook 只放在 `backend-agent-secret.yaml`，部署前请替换其中全部 `REPLACE_*` 值。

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
  -t harbor-dc.example.invalid/lakehouse/lakehouse-platform-frontend-vben:<tag> \
  ./ \
  --push
```

构建 context 是 `lakehouse-platform` 根目录，镜像中包含平台 Web 和部署文档。部署后从平台的 `/guide/` 打开文档，`/docs/` 仍是 Swagger。已有旧镜像需重新构建；若镜像 tag 已存在，请换用新 tag。文档开发仍可在 `docs-site` 中运行 `npm run dev` 独立预览。

The Vben image defaults to `VITE_DSH_ENABLED=false`. Keep that default when
the DSH Agent is not part of the installation; the backend capability check
still gates the route at runtime. When an external DSH Agent and matching
Secret are deployed, add `--build-arg VITE_DSH_ENABLED=true` and set the
installer platform component to that image.

## 部署

```bash
# For a raw Kustomize apply, create lakehouse-trino-jwt first (the local
# installer creates it automatically; see the Trino JWT section below).
kubectl apply -k deploy/base
```

This raw Kustomize command is for development or an already prepared cluster.
For the packaged distribution, use `cloudmarshctl install`; it injects the
selected images, service endpoints, credentials, and bootstrap configuration.

## 前端如何连接后端

前端代码里统一请求相对路径：

- `/api/v1/...`

开发环境下通过 Vite 代理转发，配置在：

- `frontend-vben/apps/web-antd/vite.config.ts`

Kubernetes 生产环境下通过前端容器内的 Nginx 反代，配置在：

- `frontend-vben/apps/web-antd/nginx.conf`

当前已经配置成：

- `/api/*` -> `http://lakehouse-platform-api:8080`
- `/.well-known/trino-jwks.json` -> `404`；Trino 通过集群内 API Service 读取 JWKS
- `/` -> 前端静态资源

## Trino JWT

平台登录 JWT 继续使用现有 HS256。Trino 使用单独的 RS256 密钥：私钥挂在
`lakehouse-trino-jwt` Secret，后端通过 `/api/v1/auth/trino-token` 签发短期
Token，Trino Coordinator 通过集群内 API Service 获取公钥集合。

生产环境中 Trino 不再依赖公网 JWKS 路由，Coordinator 应使用集群内地址：

```text
http://lakehouse-platform-api.lakehouse.svc.cluster.local:8080/api/v1/auth/trino-jwks.json
```

前端公网的 `/.well-known/trino-jwks.json` 路由返回 `404`，只保留内部访问路径。

私钥不能放进前端镜像或 Git。`cloudmarshctl local` 和通过 `cloudmarshctl init --profile demo`
生成配置后执行的 `cloudmarshctl install`
会在目标 namespace 中检查 `lakehouse-trino-jwt`；缺失时只在本地开发配置下生成一次
临时 RSA 私钥并创建 Secret，重复安装会复用已有 Secret。生产配置不会生成私钥，必须在
应用后端 Deployment 前创建 Secret：

```bash
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out trino-jwt-private.pem
kubectl -n lakehouse create secret generic lakehouse-trino-jwt \
  --from-file=private.pem=trino-jwt-private.pem \
  --dry-run=client -o yaml | kubectl apply -f -
```

后端始终把 Secret 的 `private.pem` 挂载到 `/etc/lakehouse/trino-jwt/private.pem`，
该路径也是 `TRINO_JWT_PRIVATE_KEY_FILE` 的默认值。`TRINO_BASE_URL` 默认使用
`http://...`；需要 TLS 时改为 `https://...`，连接层会拒绝其他协议。

Trino 的 `http-server.authentication.jwt.*` 只放在 Coordinator 配置，不能
放进全局 `additionalConfigProperties`，否则 Worker 会加载不适用的 HTTP JWT
配置并启动失败。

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

现在平台里 `ClickHouse` 数据源支持三种协议：

- `http`
- `https`
- `native`

如果你在页面里选择的是：

- `http`，建议端口填 `8123` 或 `8443`
- `https`，建议端口填 `8443`（客户端会启用 TLS）
- `native`，建议端口填 `9000` 或 `9440`

本地安装的 ClickHouse `default` 用户默认不设置密码，平台默认数据源也使用空密码；若通过
`DEFAULT_CLICKHOUSE_SOURCE_PASSWORD` 或 Secret 设置了密码，请同时把 ClickHouse 的
`defaultUser`/凭证 Secret 设置为同一个值。
## Trino 原生库表权限（迁移阶段）

平台权限组会由后端实时编译成 Trino file access-control JSON。普通用户的 Trino principal 是
`<平台用户名>@<租户ID>`，超级管理员使用 `TRINO_SUPER_ADMIN_PRINCIPAL`，JWT 只负责认证身份，
库表权限由 Trino 规则执行。

Trino 1.42/1.43 系列 Helm chart 的 `accessControl` 顶层配置只会生成 Coordinator 的
access-control ConfigMap；不要把 `access-control.name`、`security.config-file`、
`security.refresh-period` 放进顶层 `additionalConfigProperties`，因为该字段会同时写入 Worker，
Worker 会因未使用这些属性而启动失败。

保留如下结构：

```yaml
accessControl:
  type: configmap
  refreshPeriod: 60s
  configFile: access-control.json
  rules:
    access-control.json: |-
      { ... }
```

如果使用的是更新版 chart，先以该 chart 的 `values.yaml` 为准；只有明确支持
`accessControl.coordinator` 角色覆盖时，才使用嵌套写法。`security.config-file` 使用集群内平台
API Service 地址时，应通过 Coordinator 专属配置接入；不要使用公网前端域名。Trino 483 官方支持
HTTP 规则源和 `security.refresh-period` 到期刷新。

如果现有 Trino 还维护了密码认证账号，平台会读取当前 Helm 管理的 `access-control.json` 作为静态基线，
并按以下顺序合并规则：平台权限组规则、静态账号规则、静态通用规则、静态默认拒绝规则。
Trino 按首条匹配规则执行，所以平台动态规则放在静态账号规则前面；静态密码账号仍会保留，
但同名主体的动态平台授权优先。
因此旧账号继续使用，平台用户的租户主体（`<用户名>@<租户ID>`）不会被静态默认拒绝提前拦截。
文件中的 `system_information` 及未知顶层段也会原样保留。

文件挂载回退配置（只有平台无法读取 Helm ConfigMap 时才需要）：

```yaml
data:
  TRINO_ACCESS_CONTROL_BASE_FILE: /etc/lakehouse/trino-access-control/base-rules.json
```

如果采用文件回退，后端 Deployment 才需要增加一个只读 ConfigMap 挂载：

```yaml
volumeMounts:
  - name: trino-access-control-base
    mountPath: /etc/lakehouse/trino-access-control
    readOnly: true
volumes:
  - name: trino-access-control-base
    configMap:
      name: lakehouse-trino-access-control-base
      items:
        - key: access-control.json
          path: base-rules.json
```

不要手工复制或重写 Helm 管理的 ACL。只有在使用文件回退时，才把它同步到平台所在 namespace。
如果旧文件存在不带 `user` 的宽泛 `allow` 规则，请先确认它只用于遗留账号；平台用户规则按首条匹配生效，建议将宽泛规则改为拒绝或改成明确的遗留账号规则。
规则接口仍只允许 Coordinator 通过集群内 Service 访问，公网前端保持 404。

如果 Helm 生成的 ConfigMap 能被平台 ServiceAccount 读取，则不需要创建副本。注意：仓库内置的
Trino demo values 没有启用 `accessControl`，因此 `base/configmap.yaml` 默认将
`TRINO_ACCESS_CONTROL_CONFIGMAP_NAME` 留空；只有你在 Trino values 中明确配置了
`accessControl.type=configmap` 后，才填写实际生成的 ConfigMap 名称。

配置示例：

```yaml
data:
  TRINO_ACCESS_CONTROL_CONFIGMAP_NAME: lakehouse-trino-trino-access-control-volume-coordinator
  TRINO_ACCESS_CONTROL_CONFIGMAP_NAMESPACE: lakehouse
  TRINO_ACCESS_CONTROL_CONFIGMAP_KEY: access-control.json
```

后端会通过 Kubernetes API 在每次规则刷新时读取这份 Helm ConfigMap。跨 namespace 读取需要在 Trino
namespace 给平台 ServiceAccount 授予该 ConfigMap 的 `get` 权限；如果两个工作负载在同一 namespace，
也可以直接把这个 ConfigMap 挂载到后端并继续使用 `TRINO_ACCESS_CONTROL_BASE_FILE`。

跨 namespace 的最小授权示例（在实际 Trino namespace 创建）。仓库也提供了可直接应用的
[`trino-jwt/access-control-rbac.yaml`](./trino-jwt/access-control-rbac.yaml)：

```yaml
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata:
  name: lakehouse-platform-read-trino-access-control
  namespace: trino
rules:
  - apiGroups: [""]
    resources: ["configmaps"]
    resourceNames: ["trino-cluster-trino-access-control-volume-coordinator"]
    verbs: ["get"]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: lakehouse-platform-read-trino-access-control
  namespace: trino
subjects:
  - kind: ServiceAccount
    name: lakehouse-platform-runtime
    namespace: lakehouse
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: Role
  name: lakehouse-platform-read-trino-access-control
```

只有无法跨 namespace 授权或读取时，才使用一个同步副本作为文件回退：

```bash
kubectl -n lakehouse create configmap lakehouse-trino-access-control-base \
  --from-file=access-control.json=/path/to/current/access-control.json \
  --dry-run=client -o yaml | kubectl apply -f -
```

使用直接读取方案时，不需要创建这个副本；只需先授予后端 ServiceAccount 对现有 Helm ConfigMap 的 `get` 权限。

部署顺序：

1. 创建并挂载 `lakehouse-trino-jwt` Secret，配置 Coordinator 使用集群内 JWKS 地址、issuer、audience 和 `principal-field=sub`；
2. 先保持平台 `TRINO_AUTHORIZATION_MODE=both`，升级后用普通用户验证允许和拒绝路径；
3. 确认 Trino 已从内部规则地址成功刷新后，再将平台切换为 `TRINO_AUTHORIZATION_MODE=trino`；
4. 规则接口只供 Trino Coordinator 访问，不能通过公网前端代理暴露。
