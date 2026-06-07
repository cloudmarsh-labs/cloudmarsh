package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func (s *AISQLService) completeAIText(payload aiRequest) (string, error) {
	return s.completeAITextWithContext(context.Background(), payload)
}

func (s *AISQLService) completeAITextWithContext(ctx context.Context, payload aiRequest) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal ai request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.AIAPIBaseURL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create ai request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.cfg.AIAPIKey))
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("request ai service: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read ai response: %w", err)
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("ai service returned %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	return parseAIResponseContent(respBody)
}
