package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

var dorisBootstrapHTTPClient = &http.Client{
	Timeout: 5 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// probeDorisStreamLoad verifies the FE HTTP endpoint separately from the
// MySQL protocol port. Test only reads bootstrap metadata and never sends a
// pending Stream Load transaction.
func probeDorisStreamLoad(ctx context.Context, source domain.SourceInstance) error {
	endpoint, err := dorisStreamLoadBootstrapURL(source)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("创建 Doris FE HTTP 探测请求失败: %w", err)
	}
	response, err := dorisBootstrapHTTPClient.Do(request)
	if err != nil {
		return fmt.Errorf("Doris FE HTTP 端口 %s 不可达，请检查 Stream Load HTTP 端口和网络: %w", endpoint, err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("Doris FE HTTP 探测返回状态 %d (%s)，请确认 Stream Load HTTP 端口", response.StatusCode, endpoint)
	}
	if _, err := io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20)); err != nil {
		return fmt.Errorf("读取 Doris FE HTTP 探测响应失败: %w", err)
	}
	return nil
}

func dorisStreamLoadBootstrapURL(source domain.SourceInstance) (string, error) {
	if source.Type != domain.SourceTypeDoris {
		return "", errors.New("仅 Doris 数据源需要测试 FE HTTP 端口")
	}
	host := strings.TrimSpace(source.Host)
	if host == "" {
		return "", errors.New("Doris 数据源缺少主机")
	}
	httpPort := source.StreamLoadHTTPPort
	if httpPort == 0 {
		httpPort = 8030
	}
	parsed, err := url.Parse("http://" + host)
	if err != nil || parsed.Host == "" || parsed.Path != "" || parsed.User != nil {
		return "", fmt.Errorf("Doris 数据源主机格式无效: %q", host)
	}
	lookupHost := parsed.Hostname()
	if lookupHost == "" {
		return "", fmt.Errorf("Doris 数据源主机格式无效: %q", host)
	}
	if port := parsed.Port(); port != "" {
		httpPort, err = strconv.Atoi(port)
		if err != nil || httpPort < 1 || httpPort > 65535 {
			return "", fmt.Errorf("Doris FE HTTP 端口无效: %q", port)
		}
	}
	address := net.JoinHostPort(lookupHost, strconv.Itoa(httpPort))
	return "http://" + address + "/api/bootstrap", nil
}
