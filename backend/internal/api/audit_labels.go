package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

func inferAuditResource(method string, route string, path string, params gin.Params) (string, string, string) {
	if strings.TrimSpace(route) == "" {
		route = path
	}
	segments := auditRouteSegments(route)
	resourceType := auditResourceType(segments)
	resourceID := auditResourceID(params)
	action := auditAction(method, segments, resourceType, resourceID)
	return resourceType, resourceID, action
}

func auditRouteSegments(route string) []string {
	route = strings.TrimPrefix(route, "/api/v1")
	route = strings.Trim(route, "/")
	if route == "" {
		return nil
	}
	parts := strings.Split(route, "/")
	segments := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			segments = append(segments, part)
		}
	}
	return segments
}

func auditResourceType(segments []string) string {
	if len(segments) == 0 {
		return "platform"
	}
	first := segments[0]
	if first == "admin" && len(segments) > 1 {
		return singularAuditResource(segments[1])
	}
	if first == "ai" && len(segments) > 1 {
		return singularAuditResource(segments[1])
	}
	return singularAuditResource(first)
}

func auditResourceID(params gin.Params) string {
	for _, key := range []string{"id", "jobId", "dagId", "releaseId"} {
		value := strings.TrimSpace(params.ByName(key))
		if value != "" {
			return value
		}
	}
	return ""
}

func auditAction(method string, segments []string, resourceType string, resourceID string) string {
	for i := len(segments) - 1; i >= 0; i-- {
		segment := segments[i]
		if strings.HasPrefix(segment, ":") {
			continue
		}
		if action, ok := auditSpecialActions[segment]; ok {
			return action + "_" + resourceType
		}
	}

	switch strings.ToUpper(method) {
	case http.MethodPost:
		if resourceID != "" {
			return "execute_" + resourceType
		}
		return "create_" + resourceType
	case http.MethodPut, http.MethodPatch:
		return "update_" + resourceType
	case http.MethodDelete:
		return "delete_" + resourceType
	default:
		return strings.ToLower(method) + "_" + resourceType
	}
}

func singularAuditResource(segment string) string {
	switch segment {
	case "tenants":
		return "tenant"
	case "users":
		return "user"
	case "sources":
		return "source"
	case "jobs":
		return "job"
	case "dags":
		return "dag"
	case "conversations":
		return "ai_conversation"
	case "tool-calls":
		return "ai_tool_call"
	case "task-console":
		return "ai_task_console"
	default:
		return strings.TrimSuffix(strings.ReplaceAll(segment, "-", "_"), "s")
	}
}

var auditSpecialActions = map[string]string{
	"test":      "test",
	"discover":  "discover",
	"preview":   "preview",
	"clone":     "clone",
	"release":   "release",
	"sync":      "sync",
	"runtime":   "runtime",
	"rollback":  "rollback",
	"artifacts": "artifacts",
	"ai-sql":    "ai_sql",
	"graph":     "graph",
	"run":       "run",
	"confirm":   "confirm",
}
