package api

import "github.com/gin-gonic/gin"

// features returns optional platform capabilities.  Keep this endpoint small
// and stable so the frontend can hide integrations that were not installed.
// It is intentionally served from the authenticated API group: capability
// flags are not a substitute for backend authorization.
func (h *Handler) features(c *gin.Context) {
	c.JSON(200, gin.H{
		"dsh": gin.H{"enabled": h.flinkSQLAgent != nil && h.flinkSQLAgent.Enabled()},
		"ai":  gin.H{"enabled": h.jobs != nil && h.jobs.AIEnabled()},
	})
}
