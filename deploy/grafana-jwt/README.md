# Grafana JWT SSO 部署

完整说明见 [docs/grafana-jwt-sso.md](../../docs/grafana-jwt-sso.md)。

这里只放可直接复用的两个片段：

- `backend-patch.yaml`：给后端挂载私钥 Secret，并设置 `GRAFANA_JWT_PRIVATE_KEY_FILE`；
- `grafana-values.yaml`：Grafana Helm 的公钥挂载和 `auth.jwt` 配置。

## 顺序

```bash
# 1. 生成密钥（不要提交私钥）
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out grafana-jwt-private.pem
openssl rsa -in grafana-jwt-private.pem -pubout -out grafana-jwt-public.pem

# 2. 创建 Secret
kubectl -n lakehouse create secret generic grafana-jwt-private \
  --from-file=private.pem=grafana-jwt-private.pem
kubectl -n prometheus create secret generic grafana-jwt-public \
  --from-file=public.pem=grafana-jwt-public.pem

# 3. 给后端加挂载
kubectl -n lakehouse patch deployment lakehouse-platform-api \
  --patch-file deploy/grafana-jwt/backend-patch.yaml

# 4. 把 grafana-values.yaml 合并进 Grafana Helm values 后 upgrade
```

后端启动后访问：

```http
GET /api/v1/jobs/:id/grafana-embed-url
```

未配置私钥时返回 503，前端显示「Grafana 单点登录未配置」。
