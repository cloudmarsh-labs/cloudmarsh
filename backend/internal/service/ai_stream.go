package service

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func (s *AISQLService) streamAICompletion(
	ctx context.Context,
	payload aiRequest,
	writer io.Writer,
	flush func(),
	emptyMessage string,
) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal ai request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.AIAPIBaseURL, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("create ai request: %w", err)
	}
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", s.cfg.AIAPIKey))
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.streamClient.Do(req)
	if err != nil {
		return fmt.Errorf("request ai service: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			return fmt.Errorf("read ai response: %w", readErr)
		}
		return fmt.Errorf("ai service returned %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}

	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	var fallback strings.Builder
	sawSSEPayload := false
	wroteContent := false

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		if strings.HasPrefix(line, "data:") {
			sawSSEPayload = true
			payloadLine := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if payloadLine == "" || payloadLine == "[DONE]" {
				continue
			}

			delta, err := extractAIStreamContent([]byte(payloadLine))
			if err != nil {
				return err
			}
			if delta == "" {
				continue
			}

			if _, err := io.WriteString(writer, delta); err != nil {
				return fmt.Errorf("write analysis stream: %w", err)
			}
			wroteContent = true
			flush()
			continue
		}

		if !sawSSEPayload {
			if fallback.Len() > 0 {
				fallback.WriteByte('\n')
			}
			fallback.WriteString(line)
		}
	}

	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read ai stream: %w", err)
	}

	if wroteContent {
		return nil
	}

	if fallback.Len() > 0 {
		content, err := parseAIResponseContent([]byte(fallback.String()))
		if err != nil {
			return err
		}
		if strings.TrimSpace(content) == "" {
			return errors.New(emptyMessage)
		}
		if _, err := io.WriteString(writer, strings.TrimSpace(content)); err != nil {
			return fmt.Errorf("write fallback analysis: %w", err)
		}
		flush()
		return nil
	}

	return errors.New(emptyMessage)
}
