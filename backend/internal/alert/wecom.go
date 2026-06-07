package alert

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type weComSender struct {
	webhookURL string
	client     *http.Client
}

func newWeComSender(webhookURL string) *weComSender {
	return &weComSender{
		webhookURL: strings.TrimSpace(webhookURL),
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (s *weComSender) SendMarkdown(ctx context.Context, content string) error {
	if strings.TrimSpace(s.webhookURL) == "" {
		return nil
	}
	payload := weComMessage{
		MsgType: "markdown",
		Markdown: weComMarkdown{
			Content: strings.TrimSpace(content),
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal wecom alert: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.webhookURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create wecom alert request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("send wecom alert: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return fmt.Errorf("read wecom alert response: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("wecom alert returned %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	var parsed weComResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return fmt.Errorf("decode wecom alert response: %w", err)
	}
	if parsed.ErrCode != 0 {
		return fmt.Errorf("wecom alert failed: %s", strings.TrimSpace(parsed.ErrMsg))
	}
	return nil
}
