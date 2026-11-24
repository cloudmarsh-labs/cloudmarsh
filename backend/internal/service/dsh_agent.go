package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

type FlinkSQLAgentService struct {
	cfg    config.Config
	client *http.Client
}

type FlinkSQLAgentInput struct {
	Message        string `json:"message"`
	CurrentSQL     string `json:"currentSql"`
	ConversationID string `json:"conversationId"`
	Schema         string `json:"schema"`
	Logs           string `json:"logs"`
}

type FlinkSQLAgentResult struct {
	ConversationID string   `json:"conversationId"`
	Message        string   `json:"message"`
	SQL            string   `json:"sql"`
	Warnings       []string `json:"warnings"`
}

type dshAgentRequest struct {
	ConversationID string         `json:"conversationId,omitempty"`
	Message        string         `json:"message"`
	Context        map[string]any `json:"context"`
}

type dshAgentResponse struct {
	ConversationID string   `json:"conversationId"`
	Message        string   `json:"message"`
	SQL            string   `json:"sql"`
	Warnings       []string `json:"warnings"`
	Error          string   `json:"error"`
}

func NewFlinkSQLAgentService(cfg config.Config) *FlinkSQLAgentService {
	timeout := time.Duration(cfg.DSHAgentTimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 180 * time.Second
	}
	return &FlinkSQLAgentService{
		cfg:    cfg,
		client: &http.Client{Timeout: timeout},
	}
}

// Enabled reports whether the optional DSH integration is configured well
// enough for the platform to expose it.  The URL alone is not sufficient:
// requests are authenticated with the service token, so an incomplete
// configuration must behave as disabled.
func (s *FlinkSQLAgentService) Enabled() bool {
	return s != nil && strings.TrimSpace(s.cfg.DSHAgentURL) != "" && strings.TrimSpace(s.cfg.DSHAgentServiceToken) != ""
}

func (s *FlinkSQLAgentService) Chat(ctx context.Context, auth AuthContext, job domain.SyncJob, input FlinkSQLAgentInput) (FlinkSQLAgentResult, error) {
	if strings.TrimSpace(s.cfg.DSHAgentURL) == "" || strings.TrimSpace(s.cfg.DSHAgentServiceToken) == "" {
		return FlinkSQLAgentResult{}, errors.New("DSH Agent 未配置")
	}
	message := strings.TrimSpace(input.Message)
	if message == "" {
		return FlinkSQLAgentResult{}, errors.New("message 不能为空")
	}
	if len(message) > 20000 {
		return FlinkSQLAgentResult{}, errors.New("message 过长")
	}

	contextPayload := map[string]any{
		"tenantId":   auth.CurrentTenantID,
		"jobId":      job.ID,
		"jobName":    job.Name,
		"jobType":    string(job.JobType),
		"currentSql": truncateText(input.CurrentSQL, 60000),
	}
	if strings.TrimSpace(input.Schema) != "" {
		contextPayload["schema"] = truncateText(input.Schema, 30000)
	}
	if strings.TrimSpace(input.Logs) != "" {
		contextPayload["logs"] = truncateText(input.Logs, 30000)
	}

	payload := dshAgentRequest{
		ConversationID: strings.TrimSpace(input.ConversationID),
		Message:        message,
		Context:        contextPayload,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return FlinkSQLAgentResult{}, fmt.Errorf("encode DSH request: %w", err)
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(s.cfg.DSHAgentURL, "/")+"/v1/chat", bytes.NewReader(body))
	if err != nil {
		return FlinkSQLAgentResult{}, fmt.Errorf("create DSH request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Authorization", "Bearer "+s.cfg.DSHAgentServiceToken)

	response, err := s.client.Do(request)
	if err != nil {
		return FlinkSQLAgentResult{}, fmt.Errorf("调用 DSH Agent 失败: %w", err)
	}
	defer response.Body.Close()

	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 4<<20))
	if err != nil {
		return FlinkSQLAgentResult{}, fmt.Errorf("读取 DSH 响应失败: %w", err)
	}
	if response.StatusCode >= 400 {
		return FlinkSQLAgentResult{}, fmt.Errorf("DSH Agent 返回 %d: %s", response.StatusCode, strings.TrimSpace(string(responseBody)))
	}

	var parsed dshAgentResponse
	if err := json.Unmarshal(responseBody, &parsed); err != nil {
		return FlinkSQLAgentResult{}, fmt.Errorf("解析 DSH 响应失败: %w", err)
	}
	if parsed.Error != "" {
		return FlinkSQLAgentResult{}, errors.New(parsed.Error)
	}
	return FlinkSQLAgentResult{
		ConversationID: parsed.ConversationID,
		Message:        parsed.Message,
		SQL:            parsed.SQL,
		Warnings:       parsed.Warnings,
	}, nil
}

func (s *FlinkSQLAgentService) CloseIdleConnections() {
	if s.client != nil {
		s.client.CloseIdleConnections()
	}
}

func truncateText(text string, limit int) string {
	if limit <= 0 || len(text) <= limit {
		return text
	}
	return text[:limit] + "\n[已截断]"
}

type DSHConsoleInput struct {
	Message        string `json:"message"`
	ConversationID string `json:"conversationId"`
}

// StreamTaskConsole proxies the DSH task-console stream. It deliberately does
// not run the old AI intent engine: the agent decides which platform CLI tools
// to call, while this service only forwards the conversation stream.
func (s *FlinkSQLAgentService) StreamTaskConsole(
	ctx context.Context,
	auth AuthContext,
	input DSHConsoleInput,
	writer io.Writer,
	flush func(),
) error {
	if strings.TrimSpace(s.cfg.DSHAgentURL) == "" || strings.TrimSpace(s.cfg.DSHAgentServiceToken) == "" {
		return errors.New("DSH Agent 未配置")
	}
	message := strings.TrimSpace(input.Message)
	if message == "" {
		return errors.New("message 不能为空")
	}
	if len(message) > 20000 {
		return errors.New("message 过长")
	}
	payload := dshAgentRequest{
		ConversationID: strings.TrimSpace(input.ConversationID),
		Message:        message,
		Context: map[string]any{
			"tenantId": auth.CurrentTenantID,
			"mode":     "task-console",
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("encode DSH request: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(s.cfg.DSHAgentURL, "/")+"/v1/chat/stream", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create DSH stream request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "text/event-stream")
	request.Header.Set("Authorization", "Bearer "+s.cfg.DSHAgentServiceToken)
	response, err := s.client.Do(request)
	if err != nil {
		return fmt.Errorf("request DSH stream: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		payload, _ := io.ReadAll(io.LimitReader(response.Body, 4096))
		return fmt.Errorf("DSH stream returned %d: %s", response.StatusCode, strings.TrimSpace(string(payload)))
	}
	// Proxies and browsers commonly close an idle text/event-stream. DSH can
	// be silent for a long time while a CLI tool runs, so keep the browser
	// connection alive with SSE comments until the stream ends.
	var writeMu sync.Mutex
	done := make(chan struct{})
	defer close(done)
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				writeMu.Lock()
				if _, err := io.WriteString(writer, ": ping\n\n"); err == nil {
					flush()
				}
				writeMu.Unlock()
			}
		}
	}()

	buffer := make([]byte, 32*1024)
	for {
		n, readErr := response.Body.Read(buffer)
		if n > 0 {
			writeMu.Lock()
			_, writeErr := writer.Write(buffer[:n])
			if writeErr == nil {
				flush()
			}
			writeMu.Unlock()
			if writeErr != nil {
				return writeErr
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			return readErr
		}
	}
}

type DSHConsolePermissionInput struct {
	PermissionID string `json:"permissionId"`
	Decision     string `json:"decision"`
}

func (s *FlinkSQLAgentService) ResolveTaskConsolePermission(ctx context.Context, input DSHConsolePermissionInput) error {
	if strings.TrimSpace(s.cfg.DSHAgentURL) == "" || strings.TrimSpace(s.cfg.DSHAgentServiceToken) == "" {
		return errors.New("DSH Agent 未配置")
	}
	if strings.TrimSpace(input.PermissionID) == "" {
		return errors.New("permissionId 不能为空")
	}
	if input.Decision != "allow" && input.Decision != "deny" {
		return errors.New("decision 必须是 allow 或 deny")
	}
	body, err := json.Marshal(input)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(s.cfg.DSHAgentURL, "/")+"/v1/chat/permission", bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+s.cfg.DSHAgentServiceToken)
	response, err := s.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(response.Body, 2048))
		return fmt.Errorf("DSH permission returned %d: %s", response.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

func (s *FlinkSQLAgentService) CancelTaskConsole(ctx context.Context, conversationID string) error {
	if strings.TrimSpace(s.cfg.DSHAgentURL) == "" || strings.TrimSpace(s.cfg.DSHAgentServiceToken) == "" {
		return errors.New("DSH Agent 未配置")
	}
	if strings.TrimSpace(conversationID) == "" {
		return errors.New("conversationId 不能为空")
	}
	body, err := json.Marshal(map[string]string{"conversationId": conversationID})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(s.cfg.DSHAgentURL, "/")+"/v1/chat/cancel", bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+s.cfg.DSHAgentServiceToken)
	response, err := s.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(response.Body, 2048))
		return fmt.Errorf("DSH cancel returned %d: %s", response.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

type DSHConsoleQuestionInput struct {
	QuestionID string           `json:"questionId"`
	Answers    []map[string]any `json:"answers"`
}

func (s *FlinkSQLAgentService) AnswerTaskConsoleQuestion(ctx context.Context, input DSHConsoleQuestionInput) error {
	if strings.TrimSpace(s.cfg.DSHAgentURL) == "" || strings.TrimSpace(s.cfg.DSHAgentServiceToken) == "" {
		return errors.New("DSH Agent 未配置")
	}
	if strings.TrimSpace(input.QuestionID) == "" {
		return errors.New("questionId 不能为空")
	}
	body, err := json.Marshal(input)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(s.cfg.DSHAgentURL, "/")+"/v1/chat/question", bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+s.cfg.DSHAgentServiceToken)
	response, err := s.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(response.Body, 2048))
		return fmt.Errorf("DSH question returned %d: %s", response.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}

func (s *FlinkSQLAgentService) DeleteTaskConsoleConversation(ctx context.Context, conversationID string) error {
	if strings.TrimSpace(s.cfg.DSHAgentURL) == "" || strings.TrimSpace(s.cfg.DSHAgentServiceToken) == "" {
		return errors.New("DSH Agent 未配置")
	}
	if strings.TrimSpace(conversationID) == "" {
		return errors.New("conversationId 不能为空")
	}
	body, err := json.Marshal(map[string]string{"conversationId": conversationID})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(s.cfg.DSHAgentURL, "/")+"/v1/chat/delete", bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+s.cfg.DSHAgentServiceToken)
	response, err := s.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(response.Body, 2048))
		return fmt.Errorf("DSH delete returned %d: %s", response.StatusCode, strings.TrimSpace(string(raw)))
	}
	return nil
}
