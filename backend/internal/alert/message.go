package alert

import (
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

func buildSyncJobFailureMarkdown(digest alertDigest, input SyncJobFailure) string {
	lines := []string{
		fmt.Sprintf("### %s", digest.Title),
		fmt.Sprintf(">任务：<font color=\"warning\">%s</font>", safeText(digest.Name, "-")),
		fmt.Sprintf(">运行：%s", safeText(digest.RunKey, "-")),
		fmt.Sprintf(">状态：%s", safeText(digest.Status, "-")),
		fmt.Sprintf(">时间：%s", formatAlertTime(digest.OccurredAt)),
		fmt.Sprintf(">AI根因：%s", safeText(digest.Reason, "AI 暂未给出明确根因")),
	}
	if strings.TrimSpace(input.Run.FlinkJobID) != "" {
		lines = append(lines, fmt.Sprintf(">Flink Job：%s", input.Run.FlinkJobID))
	}
	if strings.TrimSpace(digest.Link) != "" {
		lines = append(lines, fmt.Sprintf("[查看湖仓任务](%s)", digest.Link))
	}
	return strings.Join(lines, "\n")
}

func buildDAGFailureMarkdown(digest alertDigest, input DAGFailure) string {
	lines := []string{
		fmt.Sprintf("### %s", digest.Title),
		fmt.Sprintf(">DAG：<font color=\"warning\">%s</font>", safeText(digest.Name, "-")),
		fmt.Sprintf(">运行：%s", safeText(digest.RunKey, "-")),
		fmt.Sprintf(">状态：%s", safeText(digest.Status, "-")),
		fmt.Sprintf(">时间：%s", formatAlertTime(digest.OccurredAt)),
		fmt.Sprintf(">AI根因：%s", safeText(digest.Reason, "AI 暂未给出明确根因")),
	}
	if failedNode := firstFailedNode(input); failedNode != "" {
		lines = append(lines, fmt.Sprintf(">失败节点：%s", failedNode))
	}
	if strings.TrimSpace(digest.Link) != "" {
		lines = append(lines, fmt.Sprintf("[查看湖仓DAG](%s)", digest.Link))
	}
	return strings.Join(lines, "\n")
}

func firstFailedNode(input DAGFailure) string {
	jobNameByID := make(map[string]string)
	for _, node := range input.Workflow.Nodes {
		if node.Job == nil {
			continue
		}
		jobNameByID[node.JobID] = node.Job.Name
	}
	for _, nodeRun := range input.NodeRuns {
		if nodeRun.Status != domain.DAGNodeRunStatusFailed {
			continue
		}
		if name := strings.TrimSpace(jobNameByID[nodeRun.JobID]); name != "" {
			return name
		}
		if strings.TrimSpace(nodeRun.JobID) != "" {
			return nodeRun.JobID
		}
		return nodeRun.DAGNodeID
	}
	return ""
}

func formatAlertTime(value time.Time) string {
	if value.IsZero() {
		value = time.Now()
	}
	return value.Local().Format("2006-01-02 15:04:05")
}

func safeText(value string, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	value = redactSensitive(value)
	value = strings.ReplaceAll(value, "\n", " ")
	value = strings.ReplaceAll(value, "\r", " ")
	if len([]rune(value)) > 160 {
		value = string([]rune(value)[:160]) + "..."
	}
	return value
}
