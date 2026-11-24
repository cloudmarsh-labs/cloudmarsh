package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

func (h *Handler) trinoCatalogs(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	if h.trinoQueries == nil {
		writeError(c, http.StatusServiceUnavailable, errors.New("Trino 查询服务未初始化"))
		return
	}
	result, err := h.trinoQueries.Query(c.Request.Context(), authContext, service.TrinoQueryInput{SQL: "SHOW CATALOGS"})
	if err != nil {
		status := http.StatusBadGateway
		if strings.Contains(err.Error(), "Trino 查询未配置") {
			status = http.StatusServiceUnavailable
		}
		writeError(c, status, err)
		return
	}

	catalogs := make([]string, 0, len(result.Rows))
	seen := make(map[string]struct{}, len(result.Rows))
	for _, row := range result.Rows {
		if len(row) == 0 || row[0] == nil {
			continue
		}
		catalog := strings.TrimSpace(fmt.Sprint(row[0]))
		if catalog == "" {
			continue
		}
		if _, ok := seen[catalog]; ok {
			continue
		}
		seen[catalog] = struct{}{}
		catalogs = append(catalogs, catalog)
	}
	c.JSON(http.StatusOK, catalogs)
}

func (h *Handler) trinoQuery(c *gin.Context) {
	authContext, err := mustAuthContext(c)
	if err != nil {
		writeError(c, http.StatusUnauthorized, err)
		return
	}
	var input service.TrinoQueryInput
	if err := c.ShouldBindJSON(&input); err != nil {
		writeError(c, http.StatusBadRequest, err)
		return
	}
	if h.trinoQueries == nil {
		writeError(c, http.StatusServiceUnavailable, errors.New("Trino 查询服务未初始化"))
		return
	}
	result, err := h.trinoQueries.Query(c.Request.Context(), authContext, input)
	if err != nil {
		status := http.StatusBadGateway
		message := err.Error()
		if strings.Contains(message, "无权执行") {
			status = http.StatusForbidden
		} else if message == "SQL 不能为空" || message == "SQL 工作台当前只允许查询语句" || strings.Contains(message, "暂不支持 SQL 操作") || strings.Contains(message, "无法识别") || strings.Contains(message, "只允许访问 Trino Catalog") {
			status = http.StatusBadRequest
		} else if strings.Contains(message, "Trino 查询未配置") {
			status = http.StatusServiceUnavailable
		}
		writeError(c, status, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

func (h *Handler) trinoAccessControlRules(c *gin.Context) {
	if h.trinoAccess == nil {
		writeError(c, http.StatusServiceUnavailable, errors.New("Trino access-control service 未初始化"))
		return
	}
	rules, err := h.trinoAccess.RulesJSON()
	if err != nil {
		writeError(c, http.StatusServiceUnavailable, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("X-Content-Type-Options", "nosniff")
	c.Data(http.StatusOK, "application/json", rules)
}
