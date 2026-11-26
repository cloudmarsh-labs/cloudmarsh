package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"lakehouse-platform/backend/internal/config"
)

// TrinoQueryService is the server-side bridge between the platform session and
// Trino. The browser never receives the Trino signing key and never chooses a
// principal independently; the current platform user is used for both the JWT
// subject and X-Trino-User.
type TrinoQueryService struct {
	cfg    config.Config
	auth   *AuthService
	client *http.Client

	cancelMu   sync.Mutex
	cancels    map[uint64]*trinoStatementAbort
	nextCancel uint64
}

type trinoStatementAbort struct {
	cancel context.CancelFunc
}

type trinoQueueContextKey struct{}

type TrinoQueryInput struct {
	SQL     string `json:"sql"`
	Catalog string `json:"catalog,omitempty"`
	Schema  string `json:"schema,omitempty"`
}

type TrinoQueryColumn struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}

type TrinoQueryResult struct {
	QueryID   string             `json:"queryId"`
	Columns   []TrinoQueryColumn `json:"columns"`
	Rows      [][]any            `json:"rows"`
	Stats     map[string]any     `json:"stats,omitempty"`
	Warnings  []string           `json:"warnings,omitempty"`
	Truncated bool               `json:"truncated"`
	ElapsedMS int64              `json:"elapsedMs"`
}

type trinoStatementResponse struct {
	ID       string           `json:"id"`
	NextURI  string           `json:"nextUri"`
	Columns  []trinoColumn    `json:"columns"`
	Data     [][]any          `json:"data"`
	Stats    map[string]any   `json:"stats"`
	Warnings []string         `json:"warnings"`
	Error    *trinoQueryError `json:"error"`
}

type trinoColumn struct {
	Name          string `json:"name"`
	Type          string `json:"type"`
	TypeSignature any    `json:"typeSignature"`
}

type trinoQueryError struct {
	Message string `json:"message"`
	Name    string `json:"name"`
}

func NewTrinoQueryService(cfg config.Config, auth *AuthService) *TrinoQueryService {
	timeout := time.Duration(cfg.TrinoQueryTimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &TrinoQueryService{
		cfg:     cfg,
		auth:    auth,
		client:  &http.Client{Timeout: timeout},
		cancels: make(map[uint64]*trinoStatementAbort),
	}
}

func (s *TrinoQueryService) Query(ctx context.Context, authContext AuthContext, input TrinoQueryInput) (TrinoQueryResult, error) {
	// Nested calls from the queue share this request's cancellation while a
	// direct synchronous query still enforces its configured time limit.
	if _, ok := ctx.Value(trinoQueueContextKey{}).(bool); !ok {
		timeout := time.Duration(s.cfg.TrinoQueryTimeoutSeconds) * time.Second
		if timeout <= 0 {
			timeout = 60 * time.Second
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	if s == nil || s.auth == nil {
		return TrinoQueryResult{}, errors.New("Trino 查询服务未初始化")
	}
	baseURL := strings.TrimRight(strings.TrimSpace(s.cfg.TrinoBaseURL), "/")
	if baseURL == "" {
		return TrinoQueryResult{}, errors.New("Trino 查询未配置，请先设置 TRINO_BASE_URL")
	}
	endpoint, err := statementEndpoint(baseURL)
	if err != nil {
		return TrinoQueryResult{}, err
	}
	sqlText := normalizeTrinoSQL(input.SQL)
	if sqlText == "" {
		return TrinoQueryResult{}, errors.New("SQL 不能为空")
	}
	if s.cfg.TrinoQueryReadOnly && !isReadOnlyTrinoSQL(sqlText) {
		return TrinoQueryResult{}, errors.New("SQL 工作台当前只允许查询语句")
	}
	if s.authorizationMode() != "trino" {
		if err := s.authorizeTrinoSQL(authContext, input, sqlText); err != nil {
			return TrinoQueryResult{}, err
		}
	}

	token, err := s.auth.IssueTrinoToken(authContext)
	if err != nil {
		return TrinoQueryResult{}, fmt.Errorf("签发 Trino 访问凭证: %w", err)
	}

	queryCtx := ctx
	startedAt := time.Now()
	if strings.TrimSpace(input.Catalog) == "" {
		input.Catalog = s.cfg.TrinoCatalog
	}
	if strings.TrimSpace(input.Schema) == "" {
		input.Schema = s.cfg.TrinoSchema
	}
	response, err := s.doStatement(queryCtx, endpoint, token, authContext, input, sqlText)
	if err != nil {
		return TrinoQueryResult{}, err
	}

	result := TrinoQueryResult{
		QueryID:  response.ID,
		Columns:  []TrinoQueryColumn{},
		Rows:     [][]any{},
		Stats:    response.Stats,
		Warnings: response.Warnings,
	}
	appendTrinoPage(&result, response, s.maxRows())
	nextURI := strings.TrimSpace(response.NextURI)
	for nextURI != "" {
		if result.Truncated {
			// Do not leave a large query running after the response limit is hit.
			_ = s.cancelStatement(queryCtx, nextURI, token, authContext, endpoint)
			break
		}
		page, pageErr := s.getStatement(queryCtx, nextURI, token, authContext, endpoint)
		if pageErr != nil {
			return TrinoQueryResult{}, pageErr
		}
		if result.QueryID == "" {
			result.QueryID = page.ID
		}
		appendTrinoPage(&result, page, s.maxRows())
		if page.Stats != nil {
			result.Stats = page.Stats
		}
		if len(page.Warnings) > 0 {
			result.Warnings = page.Warnings
		}
		nextURI = strings.TrimSpace(page.NextURI)
	}
	result.ElapsedMS = time.Since(startedAt).Milliseconds()
	return result, nil
}

// authorizationMode controls the staged migration from the platform's legacy
// SQL pre-check to Trino's native access-control rules. Unknown or empty values
// intentionally keep the safer compatibility mode.
func (s *TrinoQueryService) trackQueuedStatement(cancel context.CancelFunc) uint64 {
	s.cancelMu.Lock()
	defer s.cancelMu.Unlock()
	if s.cancels == nil {
		s.cancels = make(map[uint64]*trinoStatementAbort)
	}
	s.nextCancel++
	s.cancels[s.nextCancel] = &trinoStatementAbort{cancel: cancel}
	return s.nextCancel
}

func (s *TrinoQueryService) releaseQueuedStatement(id uint64) {
	s.cancelMu.Lock()
	delete(s.cancels, id)
	s.cancelMu.Unlock()
}

// CancelQueuedStatement cancels exactly one active queued query. Other
// requests using the same service continue normally.
func (s *TrinoQueryService) CancelQueuedStatement(id uint64) {
	if s == nil || id == 0 {
		return
	}
	s.cancelMu.Lock()
	abort, ok := s.cancels[id]
	delete(s.cancels, id)
	s.cancelMu.Unlock()
	if ok && abort.cancel != nil {
		abort.cancel()
	}
}

func (s *TrinoQueryService) authorizationMode() string {
	mode := strings.ToLower(strings.TrimSpace(s.cfg.TrinoAuthorizationMode))
	switch mode {
	case "platform", "both", "trino":
		return mode
	default:
		return "both"
	}
}

// Trino's HTTP statement endpoint accepts one statement without the SQL
// client's trailing statement delimiter. Keep the editor free to display a
// semicolon, but normalize it before sending the request to Trino.
func normalizeTrinoSQL(sqlText string) string {
	return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(sqlText), "; \t\r\n"))
}

func (s *TrinoQueryService) doStatement(ctx context.Context, endpoint string, token TrinoTokenResult, authContext AuthContext, input TrinoQueryInput, sqlText string) (trinoStatementResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewBufferString(sqlText))
	if err != nil {
		return trinoStatementResponse{}, fmt.Errorf("创建 Trino 查询请求: %w", err)
	}
	setTrinoHeaders(req, token, authContext, input.Catalog, input.Schema)
	return s.readStatementResponse(s.client.Do(req))
}

func (s *TrinoQueryService) getStatement(ctx context.Context, nextURI string, token TrinoTokenResult, authContext AuthContext, endpoint string) (trinoStatementResponse, error) {
	resolved, err := resolveNextURI(nextURI, endpoint)
	if err != nil {
		return trinoStatementResponse{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, resolved, nil)
	if err != nil {
		return trinoStatementResponse{}, fmt.Errorf("创建 Trino 结果请求: %w", err)
	}
	setTrinoHeaders(req, token, authContext, "", "")
	return s.readStatementResponse(s.client.Do(req))
}

func (s *TrinoQueryService) cancelStatement(ctx context.Context, nextURI string, token TrinoTokenResult, authContext AuthContext, endpoint string) error {
	resolved, err := resolveNextURI(nextURI, endpoint)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, resolved, nil)
	if err != nil {
		return err
	}
	setTrinoHeaders(req, token, authContext, "", "")
	resp, err := s.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	return nil
}

func (s *TrinoQueryService) readStatementResponse(resp *http.Response, err error) (trinoStatementResponse, error) {
	if err != nil {
		return trinoStatementResponse{}, fmt.Errorf("请求 Trino: %w", err)
	}
	if resp == nil {
		return trinoStatementResponse{}, errors.New("Trino 返回为空")
	}
	defer resp.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if readErr != nil {
		return trinoStatementResponse{}, fmt.Errorf("读取 Trino 响应: %w", readErr)
	}
	var statement trinoStatementResponse
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &statement); err != nil {
			if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
				return trinoStatementResponse{}, fmt.Errorf("Trino 返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
			}
			return trinoStatementResponse{}, fmt.Errorf("解析 Trino 响应: %w", err)
		}
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		if statement.Error != nil && statement.Error.Message != "" {
			return trinoStatementResponse{}, fmt.Errorf("Trino 查询失败: %s", statement.Error.Message)
		}
		return trinoStatementResponse{}, fmt.Errorf("Trino 返回 HTTP %d", resp.StatusCode)
	}
	if statement.Error != nil && statement.Error.Message != "" {
		return trinoStatementResponse{}, fmt.Errorf("Trino 查询失败: %s", statement.Error.Message)
	}
	return statement, nil
}

func appendTrinoPage(result *TrinoQueryResult, page trinoStatementResponse, maxRows int) {
	if len(result.Columns) == 0 && len(page.Columns) > 0 {
		result.Columns = make([]TrinoQueryColumn, 0, len(page.Columns))
		for _, column := range page.Columns {
			result.Columns = append(result.Columns, TrinoQueryColumn{Name: column.Name, Type: column.Type})
		}
	}
	if maxRows <= 0 {
		maxRows = 5000
	}
	remaining := maxRows - len(result.Rows)
	if remaining <= 0 {
		if len(page.Data) > 0 {
			result.Truncated = true
		}
		return
	}
	if len(page.Data) > remaining {
		result.Rows = append(result.Rows, page.Data[:remaining]...)
		result.Truncated = true
		return
	}
	result.Rows = append(result.Rows, page.Data...)
}

func setTrinoHeaders(req *http.Request, token TrinoTokenResult, authContext AuthContext, catalog, schema string) {
	username := strings.TrimSpace(token.Subject)
	if username == "" {
		username = strings.TrimSpace(authContext.User.Username)
	}
	if username != "" {
		req.Header.Set("X-Trino-User", username)
	}
	if token.AccessToken != "" {
		req.Header.Set("Authorization", "Bearer "+token.AccessToken)
	}
	if strings.TrimSpace(catalog) != "" {
		req.Header.Set("X-Trino-Catalog", strings.TrimSpace(catalog))
	}
	if strings.TrimSpace(schema) != "" {
		req.Header.Set("X-Trino-Schema", strings.TrimSpace(schema))
	}
	req.Header.Set("X-Trino-Source", "lakehouse-platform-sql-workbench")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "text/plain; charset=utf-8")
}

func statementEndpoint(baseURL string) (string, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", errors.New("TRINO_BASE_URL 不是有效的 HTTP 地址")
	}
	if !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https") {
		return "", errors.New("TRINO_BASE_URL 只支持 http 或 https")
	}
	if strings.HasSuffix(parsed.Path, "/v1/statement") {
		return parsed.String(), nil
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/v1/statement"
	return parsed.String(), nil
}

func resolveNextURI(nextURI, endpoint string) (string, error) {
	next, err := url.Parse(strings.TrimSpace(nextURI))
	if err != nil || (next.IsAbs() && next.Host == "") {
		return "", errors.New("Trino 返回了无效的 nextUri")
	}
	if next.IsAbs() {
		base, _ := url.Parse(endpoint)
		if base != nil && (!strings.EqualFold(next.Scheme, base.Scheme) || !strings.EqualFold(next.Host, base.Host)) {
			return "", errors.New("Trino nextUri 与配置的服务地址不一致")
		}
		return next.String(), nil
	}
	base, err := url.Parse(endpoint)
	if err != nil {
		return "", errors.New("Trino 配置地址无效")
	}
	return base.ResolveReference(next).String(), nil
}

func (s *TrinoQueryService) maxRows() int {
	if s.cfg.TrinoQueryMaxRows <= 0 {
		return 5000
	}
	return s.cfg.TrinoQueryMaxRows
}

func isReadOnlyTrinoSQL(sqlText string) bool {
	scan := scanTrinoSQL(sqlText)
	if scan.malformed || scan.multipleStatements || len(scan.tokens) == 0 {
		return false
	}

	first := scan.tokens[0]
	switch first {
	case "SELECT", "VALUES", "DESCRIBE", "DESC":
		return true
	case "WITH":
		mainStatement, ok := trinoWithMainStatement(scan.tokens)
		if !ok {
			return false
		}
		if trinoContainsMutation(scan.tokens) {
			return false
		}
		switch mainStatement {
		case "SELECT", "VALUES", "TABLE", "SHOW", "DESCRIBE", "DESC":
			return true
		default:
			return false
		}
	case "SHOW":
		// SHOW CREATE TABLE is metadata inspection, not a CREATE operation.
		// Other SHOW forms are also read-only, so no special handling is needed.
		return true
	case "EXPLAIN":
		if trinoContainsMutation(scan.tokens) {
			return false
		}
		return true
	default:
		return false
	}
}

type trinoSQLScan struct {
	tokens             []string
	multipleStatements bool
	malformed          bool
}

// scanTrinoSQL tokenizes just enough SQL to enforce the platform's read-only
// guard. It deliberately ignores quoted strings, quoted identifiers, and SQL
// comments, so words such as "DROP" inside those constructs cannot bypass or
// accidentally trigger the guard. It also treats any non-trivia content after
// a statement delimiter as a second statement.
func scanTrinoSQL(sqlText string) trinoSQLScan {
	value := strings.TrimSpace(sqlText)
	scan := trinoSQLScan{}
	statementDelimiter := false
	for index := 0; index < len(value); {
		ch := value[index]
		switch {
		case ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n':
			index++
			continue
		case ch == '-' && index+1 < len(value) && value[index+1] == '-':
			index += 2
			for index < len(value) && value[index] != '\n' {
				index++
			}
			continue
		case ch == '/' && index+1 < len(value) && value[index+1] == '*':
			index += 2
			closed := false
			for index+1 < len(value) {
				if value[index] == '*' && value[index+1] == '/' {
					index += 2
					closed = true
					break
				}
				index++
			}
			if !closed {
				scan.malformed = true
				return scan
			}
			continue
		case ch == ';':
			if statementDelimiter {
				scan.multipleStatements = true
				return scan
			}
			statementDelimiter = true
			index++
			continue
		case ch == '\'' || ch == '"' || ch == '`':
			quote := ch
			index++
			quotedIdentifier := quote != '\''
			closed := false
			for index < len(value) {
				if value[index] == quote {
					if index+1 < len(value) && value[index+1] == quote {
						index += 2
						continue
					}
					index++
					closed = true
					break
				}
				index++
			}
			if !closed {
				scan.malformed = true
				return scan
			}
			if statementDelimiter {
				scan.multipleStatements = true
				return scan
			}
			if quotedIdentifier {
				// Keep a placeholder so a quoted CTE name can still be parsed,
				// without treating words inside the identifier as keywords.
				scan.tokens = append(scan.tokens, "__QUOTED_IDENTIFIER__")
			}
			continue
		default:
			if statementDelimiter {
				scan.multipleStatements = true
				return scan
			}
			if unicode.IsLetter(rune(ch)) || ch == '_' {
				start := index
				index++
				for index < len(value) {
					next := value[index]
					if !(unicode.IsLetter(rune(next)) || unicode.IsDigit(rune(next)) || next == '_' || next == '$') {
						break
					}
					index++
				}
				scan.tokens = append(scan.tokens, strings.ToUpper(value[start:index]))
				continue
			}
			// Punctuation is allowed before/inside a valid expression. It still
			// counts as content after a delimiter and therefore starts a second
			// statement, which must be rejected.
			if ch == '(' || ch == ')' || ch == ',' {
				scan.tokens = append(scan.tokens, string(ch))
			}
			index++
		}
	}
	return scan
}

// trinoWithMainStatement skips CTE definitions and returns the statement
// keyword that follows them. A mutating keyword in that position is rejected;
// a CTE name such as "insert" is still accepted as a name.
func trinoWithMainStatement(tokens []string) (string, bool) {
	index := 1
	if index < len(tokens) && tokens[index] == "RECURSIVE" {
		index++
	}
	for {
		if index >= len(tokens) || !isTrinoIdentifierToken(tokens[index]) {
			return "", false
		}
		index++ // CTE name
		if index < len(tokens) && tokens[index] == "(" {
			index = skipTrinoParenthesizedTokens(tokens, index)
			if index < 0 {
				return "", false
			}
		}
		if index >= len(tokens) || tokens[index] != "AS" {
			return "", false
		}
		index++
		if index >= len(tokens) || tokens[index] != "(" {
			return "", false
		}
		index = skipTrinoParenthesizedTokens(tokens, index)
		if index < 0 {
			return "", false
		}
		if index < len(tokens) && tokens[index] == "," {
			index++
			continue
		}
		if index >= len(tokens) {
			return "", false
		}
		return tokens[index], true
	}
}

func trinoContainsMutation(tokens []string) bool {
	for _, token := range tokens[1:] {
		switch token {
		case "INSERT", "UPDATE", "DELETE", "MERGE", "CREATE", "DROP", "ALTER", "TRUNCATE", "CALL", "ANALYZE", "GRANT", "REVOKE", "SET", "RESET", "USE", "EXECUTE", "PREPARE", "DEALLOCATE", "REFRESH", "COMMENT", "RENAME", "DENY", "START", "COMMIT", "ROLLBACK":
			return true
		}
	}
	return false
}

func skipTrinoParenthesizedTokens(tokens []string, index int) int {
	if index >= len(tokens) || tokens[index] != "(" {
		return -1
	}
	depth := 0
	for ; index < len(tokens); index++ {
		switch tokens[index] {
		case "(":
			depth++
		case ")":
			depth--
			if depth == 0 {
				return index + 1
			}
		}
	}
	return -1
}

func isTrinoIdentifierToken(token string) bool {
	if token == "" || token == "(" || token == ")" || token == "," {
		return false
	}
	for index, ch := range token {
		if !(unicode.IsLetter(ch) || unicode.IsDigit(ch) || ch == '_' || (index > 0 && ch == '$')) {
			return false
		}
	}
	return true
}
