package service

import (
	"encoding/json"
	"fmt"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *AITaskConsoleService) classifyIntent(message string) string {
	lower := strings.ToLower(message)
	switch {
	case containsAny(lower, "扩容", "加资源", "调大内存", "增加内存", "增加 slot", "增加slot", "oom 扩容", "oom扩容", "network buffer", "network memory", "direct buffer", "buffer不足", "buffer 不足", "网络缓冲", "网络内存"):
		return "resource_scale_up"
	case containsAny(lower, "为什么失败", "失败原因", "诊断", "排查", "报错", "挂了"):
		return "troubleshooting"
	case containsAny(lower, "日志", "log", "logs"):
		return "runtime_log_analysis"
	case containsAny(lower, "检查 sql", "sql 检查", "检查sql", "风险检查sql"):
		return "sql_check"
	case containsAny(lower, "生成 sql", "改写", "改成增量", "修复草稿", "sql 草稿"):
		return "sql_generation"
	case containsAny(lower, "刷新库表", "探表", "字段探测", "schema", "库表"):
		return "metadata_refresh"
	case containsAny(lower, "连接测试", "测试连接", "连通", "连不上"):
		return "source_test"
	case containsAny(lower, "发布前", "发布风险", "发布检查"):
		return "release_risk_check"
	case containsAny(lower, "查任务", "任务状态", "最近运行", "发布版本"):
		return "job_query"
	case containsAny(lower, "你能做什么", "可以做什么", "功能", "帮助"):
		return "platform_question"
	default:
		return "unsupported"
	}
}

func normalizeTaskConsoleIntent(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	switch value {
	case "troubleshooting", "runtime_log_analysis", "sql_generation", "sql_check", "metadata_refresh", "source_test", "job_query", "release_risk_check", "fix_draft", "resource_scale_up", "platform_question":
		return value
	default:
		return "unsupported"
	}
}

func matchJobs(jobs []domain.SyncJob, hint string) []domain.SyncJob {
	keywords := searchKeywords(hint)
	if len(keywords) == 0 {
		return nil
	}
	matches := make([]domain.SyncJob, 0)
	for _, job := range jobs {
		haystack := strings.ToLower(strings.Join([]string{
			job.ID,
			job.Name,
			job.SourceTable,
			job.SourceDatabase,
			job.TargetTable,
			job.TargetDatabase,
			job.TargetCatalog + "." + job.TargetDatabase + "." + job.TargetTable,
		}, " "))
		if allKeywordsMatch(haystack, keywords) || anyExactMatch(job, keywords) {
			matches = append(matches, job)
		}
	}
	if len(matches) > 5 {
		return matches[:5]
	}
	return matches
}

func jobCandidates(jobs []domain.SyncJob) []AITaskConsoleCandidate {
	candidates := make([]AITaskConsoleCandidate, 0, len(jobs))
	for _, job := range jobs {
		candidates = append(candidates, AITaskConsoleCandidate{
			ID:          job.ID,
			Name:        job.Name,
			Type:        "job",
			Description: fmt.Sprintf("%s.%s.%s", job.TargetCatalog, job.TargetDatabase, job.TargetTable),
		})
	}
	return candidates
}

func anyExactMatch(job domain.SyncJob, keywords []string) bool {
	for _, keyword := range keywords {
		if strings.EqualFold(job.ID, keyword) || strings.EqualFold(job.Name, keyword) || strings.EqualFold(job.TargetTable, keyword) {
			return true
		}
	}
	return false
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, strings.ToLower(needle)) {
			return true
		}
	}
	return false
}

func summarizeTableChanges(before []domain.SourceTable, after []domain.SourceTable) string {
	beforeByName := make(map[string]domain.SourceTable, len(before))
	afterByName := make(map[string]domain.SourceTable, len(after))
	for _, table := range before {
		beforeByName[table.TableName] = table
	}
	for _, table := range after {
		afterByName[table.TableName] = table
	}

	addedTables := 0
	removedTables := 0
	changedTables := 0
	for name, table := range afterByName {
		previous, exists := beforeByName[name]
		if !exists {
			addedTables++
			continue
		}
		if columnSignature(previous.Columns) != columnSignature(table.Columns) {
			changedTables++
		}
	}
	for name := range beforeByName {
		if _, exists := afterByName[name]; !exists {
			removedTables++
		}
	}
	return fmt.Sprintf("共发现 %d 张表，新增 %d 张，删除 %d 张，字段变化 %d 张。", len(after), addedTables, removedTables, changedTables)
}

func columnSignature(columns []domain.SourceColumn) string {
	parts := make([]string, 0, len(columns))
	for _, column := range columns {
		parts = append(parts, strings.ToLower(column.Name)+" "+strings.ToLower(column.DataType))
	}
	return strings.Join(parts, "|")
}

func scheduleSummary(schedule domain.ScheduleSpec) string {
	if !schedule.Enabled {
		return "单次执行"
	}
	return "Cron " + schedule.Cron
}

func contextResource(context AITaskConsoleContextInput) (string, string) {
	if strings.TrimSpace(context.SelectedJobID) != "" {
		return "job", strings.TrimSpace(context.SelectedJobID)
	}
	if strings.TrimSpace(context.SelectedSourceID) != "" {
		return "source", strings.TrimSpace(context.SelectedSourceID)
	}
	if strings.TrimSpace(context.SelectedDAGID) != "" {
		return "dag", strings.TrimSpace(context.SelectedDAGID)
	}
	return "", ""
}

func toolResource(call domain.AIToolCall) (string, string) {
	var input map[string]string
	_ = json.Unmarshal([]byte(call.InputJSON), &input)
	if sourceID := strings.TrimSpace(input["sourceId"]); sourceID != "" {
		return "source", sourceID
	}
	if jobID := strings.TrimSpace(input["jobId"]); jobID != "" {
		return "job", jobID
	}
	return "", ""
}

func defaultString(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func mustJSON(value any) string {
	body, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(body)
}

func supportedTaskConsoleText() string {
	return "当前AI任务控制台可以帮你做：任务失败诊断、运行日志分析、SQL 草稿/检查、刷新库表、连接测试、字段探测、任务查询、发布前风险检查和内存/网络缓冲资源不足确认后的任务资源扩容。请提供任务名、任务 ID、数据源名或目标表名。"
}
