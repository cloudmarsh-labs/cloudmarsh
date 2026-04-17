package api

import (
	"errors"

	"github.com/gin-gonic/gin"

	"lakehouse-platform/backend/internal/service"
)

func mustAuthContext(c *gin.Context) (service.AuthContext, error) {
	value, ok := c.Get(currentAuthContextKey)
	if !ok {
		return service.AuthContext{}, errors.New("未登录或登录已失效")
	}

	authContext, ok := value.(service.AuthContext)
	if !ok {
		return service.AuthContext{}, errors.New("登录上下文无效")
	}
	return authContext, nil
}
