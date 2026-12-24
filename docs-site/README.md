# 云梦泽大数据管理平台（CloudMarsh）文档站

独立的静态技术文档站，使用 Vite 和原生 HTML/CSS/JavaScript 构建。不加载外部字体或 CDN。

## 本地运行

```bash
cd lakehouse-platform/docs-site
npm install
npm run dev
```

单独构建静态文件：

```bash
npm run build
```

部署工具单独维护在 [cloudmarsh-labs/cloudmarshctl](https://github.com/cloudmarsh-labs/cloudmarshctl)，安装流程、镜像条件和资源说明见根目录 [README.md](../../README.md) 与 [docs/](../../docs/README.md)。文档随平台 Web 前端镜像发布，入口在平台 Web 的 `/guide/`，Swagger 在 `/docs/`。已有安装要构建带文档的新前端镜像，并在安装配置里换成新 tag。

单独用 `npm run dev` 预览时，调用 API 请用控制面地址，本地默认是 `http://localhost:8080/api/v1`。随平台部署后，可以用同一域名的 `/api/v1`。

## 验证截图

验证须使用临时 Vite 端口，不操作正在运行的 Docker 站点。
