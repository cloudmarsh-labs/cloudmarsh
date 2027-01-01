package api

import (
	"embed"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

//go:embed swagger_ui.html
var swaggerAssets embed.FS

const openAPISpecPath = "/docs/openapi.json"
const swaggerUIPath = "/docs/"

type swaggerRoute struct {
	method  string
	pattern string
	secure  bool
}

// openAPIDocument describes the routes exposed by Router. Success schemas
// are left open so the hand-written document follows the existing handlers
// without duplicating their domain models.
func openAPIDocument() gin.H {
	publicOperations := map[string]gin.H{
		"get /api/v1/health": {
			"tags":        []string{"系统"},
			"summary":     "健康检查",
			"description": "检查控制面 API 是否可访问，无需认证。",
			"responses":   openAPIResponsesWithStatus("200", "服务正常"),
		},
		"post /api/v1/auth/login": {
			"tags":    []string{"认证"},
			"summary": "登录",
			"description": "使用用户名和密码获取移动端与前端共用的 Bearer Token。" +
				"响应中的 token 可直接粘贴到 Swagger 的 Authorize 对话框。",
			"requestBody": openAPIJSONBody("用户名和密码", gin.H{
				"type":     "object",
				"required": []string{"username", "password"},
				"properties": gin.H{
					"username": gin.H{"type": "string", "example": "admin"},
					"password": gin.H{"type": "string", "format": "password"},
				},
			}),
			"responses": openAPIResponsesWithStatus("200", "登录成功", "unauthorized"),
		},
		"post /api/v1/auth/agent-token": {
			"tags":        []string{"认证"},
			"summary":     "获取 Agent 访问令牌",
			"description": "使用 OAuth2 client_credentials 表单参数获取 Agent 访问令牌。",
			"requestBody": gin.H{
				"required": true,
				"content": gin.H{"application/x-www-form-urlencoded": gin.H{
					"schema": gin.H{
						"type":     "object",
						"required": []string{"grant_type", "client_id", "client_secret"},
						"properties": gin.H{
							"grant_type":    gin.H{"type": "string", "enum": []string{"client_credentials"}},
							"client_id":     gin.H{"type": "string"},
							"client_secret": gin.H{"type": "string", "format": "password"},
						},
					},
				}},
			},
			"responses": openAPIResponsesWithStatus("200", "令牌签发成功", "unauthorized"),
		},
		"get /api/v1/auth/trino-jwks.json": {
			"tags":        []string{"认证"},
			"summary":     "获取 Trino JWT 公钥",
			"description": "Trino 校验 JWT 时使用的公钥集合，无需认证。",
			"responses":   openAPIResponsesWithStatus("200", "JWKS 文档", "serviceUnavailable"),
		},
		"get /api/v1/auth/trino-access-control.json": {
			"tags":        []string{"认证"},
			"summary":     "获取 Trino 访问控制规则",
			"description": "供 Trino Coordinator 使用的内部接口；生产环境应仅允许集群内访问。",
			"responses":   openAPIResponsesWithStatus("200", "访问控制规则", "serviceUnavailable"),
		},
		"post /api/v1/ai/console/artifacts": {
			"tags":     []string{"AI 控制台"},
			"summary":  "注册控制台产物",
			"security": []gin.H{{"BearerAuth": []string{}}},
			"requestBody": openAPIJSONBody("产物内容", gin.H{
				"type":                 "object",
				"additionalProperties": true,
			}),
			"responses": openAPIResponsesWithStatus("200", "注册成功", "badRequest", "unauthorized"),
		},
	}

	operations := make(map[string]gin.H, len(routerRoutes))
	for _, route := range routerRoutes {
		key := route.method + " " + route.pattern
		if operation, ok := publicOperations[key]; ok {
			operations[key] = operation
			continue
		}
		operations[key] = openAPIEndpoint(route)
	}

	openAPI := gin.H{
		"openapi": "3.0.3",
		"info": gin.H{
			"title":       "lakehouse-platform API",
			"version":     "1.0.0",
			"description": "湖仓同步平台控制面 REST API。受保护接口需要 Bearer Token；登录接口在 /api/v1/auth/login。",
		},
		"servers": []gin.H{{"url": "/"}},
		"tags": []gin.H{
			{"name": "认证", "description": "登录与令牌"},
			{"name": "系统", "description": "健康检查"},
			{"name": "AI 控制台", "description": "AI 控制台接口"},
			openAPIGroupTag("amoro", "Amoro"),
			openAPIGroupTag("admin", "用户与权限"),
			openAPIGroupTag("audits", "审计"),
			openAPIGroupTag("auth", "认证"),
			openAPIGroupTag("backfill-sensors", "补数感知"),
			openAPIGroupTag("dags", "DAG 编排"),
			openAPIGroupTag("jobs", "同步任务"),
			openAPIGroupTag("lakehouse", "湖仓资产"),
			openAPIGroupTag("lineage", "血缘"),
			openAPIGroupTag("manual-backfills", "手动补数"),
			openAPIGroupTag("sources", "数据源"),
			openAPIGroupTag("trino", "Trino"),
		},
		"components": gin.H{
			"securitySchemes": gin.H{
				"BearerAuth": gin.H{
					"type":         "http",
					"scheme":       "bearer",
					"bearerFormat": "JWT",
				},
			},
			"schemas": gin.H{
				"Error": gin.H{
					"type":     "object",
					"required": []string{"error"},
					"properties": gin.H{
						"error": gin.H{"type": "string", "example": "请求失败"},
					},
				},
			},
		},
	}

	paths := make(map[string]gin.H)
	for _, route := range routerRoutes {
		operation := operations[route.method+" "+route.pattern]
		openAPIPath := strings.ReplaceAll(route.pattern, ":", "{")
		item, ok := paths[openAPIPath]
		if !ok {
			item = gin.H{}
			paths[openAPIPath] = item
		}
		item[strings.ToLower(route.method)] = operation
	}
	openAPI["paths"] = paths
	return openAPI
}

func openAPIGroupTag(group, name string) gin.H {
	descriptions := map[string]string{
		"amoro":            "数据湖表格式维护",
		"admin":            "租户、用户和权限组管理",
		"audits":           "操作审计记录",
		"auth":             "当前会话与 Trino 访问令牌",
		"backfill-sensors": "补数数据感知与触发",
		"dags":             "DAG 定义和运行",
		"jobs":             "同步任务、运行记录和监控",
		"lakehouse":        "湖仓表、目录和资产",
		"lineage":          "任务与资产血缘",
		"manual-backfills": "手动补数任务",
		"sources":          "数据源连接与表结构探查",
		"trino":            "Trino Catalog 与查询",
	}
	return gin.H{"name": name, "description": descriptions[group]}
}

func openAPIEndpoint(route swaggerRoute) gin.H {
	group, action, title := openAPIRouteDetails(route)
	operation := gin.H{
		"tags":        []string{group},
		"summary":     title,
		"operationId": openAPIOperationID(route),
		"parameters":  []gin.H{},
		"responses":   openAPIResponses(route, "请求成功", "badRequest", "unauthorized", "forbidden", "notFound", "serverError"),
	}
	parameters := openAPIQueryParameters(route)
	if group == "同步任务" {
		parameters = append(parameters, gin.H{
			"name": "X-Tenant-ID", "in": "header", "required": false,
			"description": "切换到指定租户；不传时使用当前用户所属租户。",
			"schema":      gin.H{"type": "string"},
		})
	}
	for _, segment := range strings.Split(route.pattern, "/") {
		if !strings.HasPrefix(segment, ":") {
			continue
		}
		parameters = append(parameters, gin.H{
			"name": segment[1:], "in": "path", "required": true,
			"description": "路径参数 " + segment[1:],
			"schema":      gin.H{"type": "string"},
		})
	}
	if route.method == http.MethodPost || route.method == http.MethodPut {
		if route.pattern == "/api/v1/sources/excel" {
			operation["requestBody"] = openAPIMultipartBody()
		} else if routeHasJSONBody(route) {
			operation["requestBody"] = openAPIJSONBody("JSON 请求体；字段定义以控制台对应页面的表单为准，服务端会校验必填项与取值。", gin.H{
				"type":                 "object",
				"additionalProperties": true,
			})
		}
	}
	operation["parameters"] = parameters
	if route.secure {
		operation["security"] = []gin.H{{"BearerAuth": []string{}}}
	}
	if action == "download" || action == "preview" {
		operation["parameters"] = append(parameters, gin.H{
			"name": "Accept", "in": "header", "required": false,
			"description": "根据产物类型返回 PDF、HTML 或文本。",
			"schema":      gin.H{"type": "string"},
		})
	}
	return operation
}

func routeHasJSONBody(route swaggerRoute) bool {
	if route.method != http.MethodPost && route.method != http.MethodPut {
		return false
	}
	return !strings.HasSuffix(route.pattern, "/ai/console/artifacts") &&
		!strings.Contains(route.pattern, "/artifacts/") &&
		!strings.HasSuffix(route.pattern, "/download")
}

func openAPIRouteDetails(route swaggerRoute) (string, string, string) {
	path := strings.TrimPrefix(route.pattern, "/api/v1/")
	segments := strings.Split(path, "/")
	group := "API"
	if segments[0] == "features" || segments[0] == "dashboard" {
		group = "features"
	} else if segments[0] != "" {
		group = segments[0]
	}
	groupNames := map[string]string{
		"amoro": "Amoro", "admin": "用户与权限", "audits": "审计", "auth": "认证",
		"backfill-sensors": "补数感知", "catalog": "湖仓资产", "dags": "DAG 编排",
		"dashboard": "系统", "features": "系统", "jobs": "同步任务", "lakehouse": "湖仓资产",
		"lineage": "血缘", "manual-backfills": "手动补数", "sources": "数据源", "trino": "Trino",
		"ai": "AI 控制台",
	}
	if group == "features" {
		group = "系统"
	}
	if name, ok := groupNames[group]; ok {
		group = name
	}
	resourceNames := map[string]string{
		"admin": "管理", "amoro": "Amoro", "audits": "审计记录", "auth": "认证",
		"backfill-sensors": "补数感知", "catalog": "湖仓目录", "dags": "DAG",
		"dashboard": "总览", "features": "功能开关", "jobs": "同步任务", "lakehouse": "湖仓资产",
		"lineage": "血缘", "manual-backfills": "补数记录", "sources": "数据源", "trino": "Trino",
		"ai": "AI 控制台",
	}
	resource := resourceNames[segments[0]]
	if resource == "" {
		resource = "控制台产物"
	}
	action, title := "获取", "查询"+resource
	switch route.method {
	case http.MethodPost:
		action, title = "执行", "操作"+resource
	case http.MethodPut:
		action, title = "更新", "更新"+resource
	case http.MethodDelete:
		action, title = "删除", "删除"+resource
	}
	if len(segments) > 1 {
		last := segments[len(segments)-1]
		if _, dynamic := strings.CutPrefix(last, ":"); !dynamic {
			lastActions := map[string]string{
				"login": "登录", "me": "获取当前用户", "tables": "查询数据表", "events": "查询运行事件",
				"runs": "查询运行记录", "logs": "查询运行日志", "preview": "预览", "release": "发布",
				"releases": "查询发布记录", "run": "运行", "status": "更新状态", "dashboard": "打开监控面板",
				"query": "执行查询", "graph": "保存编排图", "summary": "查询运行摘要", "monitor": "查询任务监控",
				"overview": "获取运营概览", "download": "下载产物", "targets": "查询补数目标",
				"cancel": "取消", "rollback": "回滚", "clone": "复制", "test": "测试连接", "discover": "探查数据表",
				"catalogs": "查询 Catalog", "databases": "查询数据库", "tokens": "获取令牌", "conversations": "管理会话",
				"tools": "管理工具", "permissions": "处理权限", "questions": "回答问题", "messages": "管理消息",
				"tenants": "管理租户", "users": "管理用户", "audits": "管理审计", "optimizer-groups": "管理优化组",
				"assets": "管理湖仓资产", "run-trend": "查询运行趋势", "stream": "流式请求", "matcher": "匹配数据表",
			}
			if translated, ok := lastActions[last]; ok {
				title = translated + resource
			}
		}
	}
	return group, action, title
}

func openAPIOperationID(route swaggerRoute) string {
	var value strings.Builder
	for _, part := range strings.FieldsFunc(route.pattern, func(r rune) bool {
		return r == '/' || r == '-' || r == '_' || r == '.' || r == ':'
	}) {
		if value.Len() == 0 {
			value.WriteString(strings.ToLower(route.method))
		}
		value.WriteString(strings.ToUpper(part[:1]))
		value.WriteString(part[1:])
	}
	return value.String()
}

func openAPIJSONBody(description string, schema gin.H) gin.H {
	return gin.H{
		"description": description,
		"required":    true,
		"content": gin.H{"application/json": gin.H{
			"schema": schema,
		}},
	}
}

func openAPIQueryParameters(route swaggerRoute) []gin.H {
	path := route.pattern
	switch {
	case path == "/api/v1/amoro/optimizers":
		parameters := []gin.H{openAPIQuery("group", "string", "all", "优化组名称；不传或 all 表示全部")}
		return append(parameters, openAPIPagination()...)
	case path == "/api/v1/amoro/optimizers/{resourceId}":
		return []gin.H{{
			"name": "resourceId", "in": "path", "required": true,
			"description": "优化器资源 ID（来自优化器列表的 resourceId）",
			"schema":      gin.H{"type": "string"},
		}}
	case path == "/api/v1/amoro/optimizing-processes":
		parameters := []gin.H{
			openAPIQuery("catalog", "string", "", "Catalog 名称（必须在当前配置范围内）"),
			openAPIQuery("database", "string", "", "数据库名称"),
			openAPIQuery("table", "string", "", "数据表名称"),
		}
		return append(parameters, openAPIPagination()...)
	case path == "/api/v1/amoro/optimizing-tasks":
		parameters := []gin.H{
			openAPIQuery("catalog", "string", "", "Catalog 名称（必须在当前配置范围内）"),
			openAPIQuery("database", "string", "", "数据库名称"),
			openAPIQuery("table", "string", "", "数据表名称"),
			openAPIQuery("processId", "string", "", "优化流程 ID"),
		}
		return append(parameters, openAPIPagination()...)
	case path == "/api/v1/trino/query-queue":
		return []gin.H{openAPIQuery("group", "string", "adhoc", "查询资源分组"), openAPIQuery("limit", "integer", 20, "最近完成记录数量")}
	case strings.HasSuffix(path, "/dashboard/run-trend"):
		return []gin.H{openAPIQuery("days", "integer", 7, "时间范围（天）")}
	case strings.HasSuffix(path, "/jobs/page"), strings.HasSuffix(path, "/dags/page"):
		parameters := openAPIPagination()
		return append(parameters,
			openAPIQuery("query", "string", "", "搜索关键字"),
			openAPIQuery("syncMode", "string", "", "同步模式"),
			openAPIQuery("lastRunStatus", "string", "", "最近运行状态"),
			openAPIQuery("includeBackfillClones", "boolean", false, "是否包含补数衍生任务"),
		)
	case strings.HasSuffix(path, "/sources/{id}/tables"), strings.HasSuffix(path, "/backfill-sensors/tables"),
		strings.HasSuffix(path, "/manual-backfills/targets"), strings.HasSuffix(path, "/manual-backfills"),
		strings.HasSuffix(path, "/admin/audits"), strings.HasSuffix(path, "/lakehouse/assets"),
		strings.HasSuffix(path, "/backfill-sensors"):
		parameters := append(openAPIPagination(), openAPIQuery("query", "string", "", "搜索关键字"))
		if strings.HasSuffix(path, "/lakehouse/assets") {
			parameters = append(parameters, openAPIQuery("refresh", "boolean", false, "是否刷新资产指标"))
		}
		return parameters
	case strings.HasSuffix(path, "/backfill-sensors/{id}/events"):
		return openAPIPagination()
	case strings.HasSuffix(path, "/lakehouse/assets/overview"):
		return []gin.H{openAPIQuery("refresh", "boolean", false, "是否刷新资产指标")}
	default:
		return []gin.H{}
	}
}

func openAPIPagination() []gin.H {
	return []gin.H{
		openAPIQuery("page", "integer", 1, "页码"),
		openAPIQuery("pageSize", "integer", 20, "每页数量"),
	}
}

func openAPIQuery(name, schemaType string, example any, description string) gin.H {
	return gin.H{
		"name": name, "in": "query", "required": false, "description": description,
		"schema": gin.H{"type": schemaType, "default": example},
	}
}

func openAPIMultipartBody() gin.H {
	file := gin.H{
		"type":       "object",
		"required":   []string{"file"},
		"properties": gin.H{"file": gin.H{"type": "string", "format": "binary"}},
	}
	return gin.H{
		"required":    true,
		"description": "上传 Excel 文件。",
		"content": gin.H{"multipart/form-data": gin.H{
			"schema": file,
		}},
	}
}

func openAPIResponses(route swaggerRoute, successDescription string, errorNames ...string) gin.H {
	successStatus := "200"
	if route.method == http.MethodPost && route.pattern != "/api/v1/trino/query" &&
		!strings.HasSuffix(route.pattern, "/test") && !strings.HasSuffix(route.pattern, "/discover") {
		successStatus = "201"
	}
	return openAPIResponsesWithStatus(successStatus, successDescription, errorNames...)
}

func openAPIResponsesWithStatus(successStatus, successDescription string, errorNames ...string) gin.H {
	responses := gin.H{
		successStatus: gin.H{
			"description": successDescription,
			"content": gin.H{
				"application/json": gin.H{"schema": gin.H{}},
			},
		},
	}
	errorStatuses := map[string]string{
		"badRequest": "400", "unauthorized": "401", "forbidden": "403",
		"notFound": "404", "conflict": "409", "serviceUnavailable": "503", "serverError": "500",
	}
	errorDescriptions := map[string]string{
		"badRequest": "请求参数错误", "unauthorized": "登录或令牌无效", "forbidden": "无权访问",
		"notFound": "资源不存在", "conflict": "资源状态冲突", "serviceUnavailable": "外部依赖暂不可用",
		"serverError": "服务端错误",
	}
	for _, name := range errorNames {
		status, ok := errorStatuses[name]
		if !ok {
			continue
		}
		responses[status] = gin.H{
			"description": errorDescriptions[name],
			"content": gin.H{"application/json": gin.H{
				"schema": gin.H{"$ref": "#/components/schemas/Error"},
			}},
		}
	}
	return responses
}

func serveOpenAPISpec(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, openAPIDocument())
}

func serveSwaggerUI(c *gin.Context) {
	html, err := swaggerAssets.ReadFile("swagger_ui.html")
	if err != nil {
		writeError(c, http.StatusInternalServerError, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline' https://cdn.jsdelivr.net; script-src 'unsafe-inline' https://cdn.jsdelivr.net; img-src data: https://validator.swagger.io; connect-src 'self' https://validator.swagger.io; base-uri 'none'; form-action 'none'")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Referrer-Policy", "no-referrer")
	c.Data(http.StatusOK, "text/html; charset=utf-8", html)
}
