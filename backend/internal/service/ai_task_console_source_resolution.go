package service

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *AITaskConsoleService) resolveSource(auth AuthContext, hint string, context AITaskConsoleContextInput) (UsableSource, []AITaskConsoleCandidate, error) {
	if strings.TrimSpace(context.SelectedSourceID) != "" {
		sources, err := s.sources.ListUsable(auth)
		if err != nil {
			return UsableSource{}, nil, err
		}
		for _, source := range sources {
			if source.ID == strings.TrimSpace(context.SelectedSourceID) {
				return source, nil, nil
			}
		}
	}

	sources, err := s.sources.ListUsable(auth)
	if err != nil {
		return UsableSource{}, nil, err
	}

	if sourceID := explicitSourceID(hint); sourceID != "" {
		for _, source := range sources {
			if strings.EqualFold(source.ID, sourceID) {
				return source, nil, nil
			}
		}
		return UsableSource{}, nil, fmt.Errorf("没有找到 ID 为 %s 的数据源，请确认后重新输入", sourceID)
	}

	matches := matchSources(sources, hint)
	if len(matches) == 1 {
		return matches[0], nil, nil
	}
	if len(matches) > 1 {
		return UsableSource{}, sourceCandidates(matches), nil
	}
	return UsableSource{}, nil, errors.New("没有找到匹配的数据源，请提供数据源名或数据源 ID")
}

func (s *AITaskConsoleService) intentSourceContext(auth AuthContext) string {
	sources, err := s.sources.ListUsable(auth)
	if err != nil || len(sources) == 0 {
		return ""
	}
	limit := len(sources)
	if limit > 30 {
		limit = 30
	}
	lines := []string{
		"当前空间可用数据源摘要，仅用于识别用户提到的对象，不要泄露或编造连接敏感信息：",
	}
	for index := 0; index < limit; index++ {
		source := sources[index]
		lines = append(lines, fmt.Sprintf("- id=%s, name=%s, type=%s, database=%s", source.ID, source.Name, source.Type, source.DatabaseName))
	}
	if len(sources) > limit {
		lines = append(lines, fmt.Sprintf("- 其余 %d 个数据源未列出", len(sources)-limit))
	}
	return strings.Join(lines, "\n")
}

func (s *AITaskConsoleService) resolveSourceForTool(auth AuthContext, hint string, context AITaskConsoleContextInput, messageText string, toolName string) (UsableSource, []AITaskConsoleCandidate, error) {
	if toolName == "discover_source_tables" {
		return s.resolveMetadataRefreshSource(auth, hint, context, messageText)
	}
	return s.resolveSource(auth, hint, context)
}

func isSourceToolIntent(intent string) bool {
	return intent == "metadata_refresh" || intent == "source_test"
}

func explicitSourceID(value string) string {
	for _, token := range identifierTokens(value) {
		if strings.HasPrefix(strings.ToLower(token), "src-") {
			return token
		}
	}
	return ""
}

func identifierTokens(value string) []string {
	return strings.FieldsFunc(value, func(item rune) bool {
		return !isIdentifierRune(item)
	})
}

func isIdentifierRune(item rune) bool {
	return isASCIIIdentifierRune(item) || item == '-' || item == '_'
}

func (s *AITaskConsoleService) resolveMetadataRefreshSource(auth AuthContext, hint string, context AITaskConsoleContextInput, messageText string) (UsableSource, []AITaskConsoleCandidate, error) {
	sources, err := s.sources.ListUsable(auth)
	if err != nil {
		return UsableSource{}, nil, err
	}
	if len(sources) == 0 {
		return UsableSource{}, nil, errorsNewNoSource()
	}

	if source, ok := selectedSource(sources, context.SelectedSourceID); ok {
		return source, nil, nil
	}

	combined := strings.TrimSpace(strings.Join([]string{hint, messageText}, " "))
	if sourceID := explicitSourceID(combined); sourceID != "" {
		for _, source := range sources {
			if strings.EqualFold(source.ID, sourceID) {
				return source, nil, nil
			}
		}
		return UsableSource{}, nil, fmt.Errorf("没有找到 ID 为 %s 的数据源，请确认后重新输入", sourceID)
	}

	if matches := exactOrKeywordSourceMatches(sources, hint, messageText); len(matches) > 0 {
		return singleOrCandidates(matches)
	}

	if matches := s.matchSourcesFromJobsOrCachedTables(auth, sources, combined); len(matches) > 0 {
		return singleOrCandidates(matches)
	}

	if mentionsClickHouse(combined) {
		matches := sourcesByType(sources, domain.SourceTypeClickHouse)
		if len(matches) > 0 {
			return singleOrCandidates(matches)
		}
	}

	if len(sources) == 1 {
		return sources[0], nil, nil
	}
	return UsableSource{}, sourceCandidates(sources), nil
}

func selectedSource(sources []UsableSource, selectedSourceID string) (UsableSource, bool) {
	selectedSourceID = strings.TrimSpace(selectedSourceID)
	if selectedSourceID == "" {
		return UsableSource{}, false
	}
	for _, source := range sources {
		if source.ID == selectedSourceID {
			return source, true
		}
	}
	return UsableSource{}, false
}

func exactOrKeywordSourceMatches(sources []UsableSource, hint string, messageText string) []UsableSource {
	for _, value := range []string{hint, messageText} {
		if matches := exactSourceMatches(sources, value); len(matches) > 0 {
			return matches
		}
	}
	for _, value := range []string{hint, messageText} {
		if matches := matchSources(sources, value); len(matches) > 0 {
			return matches
		}
	}
	return nil
}

func matchSources(sources []UsableSource, hint string) []UsableSource {
	keywords := searchKeywords(hint)
	if len(keywords) == 0 {
		return nil
	}
	matches := make([]UsableSource, 0)
	for _, source := range sources {
		haystack := strings.ToLower(strings.Join([]string{
			source.ID,
			source.Name,
			source.DatabaseName,
			string(source.Type),
		}, " "))
		if allKeywordsMatch(haystack, keywords) || strings.EqualFold(source.Name, strings.TrimSpace(hint)) || strings.EqualFold(source.ID, strings.TrimSpace(hint)) {
			matches = append(matches, source)
		}
	}
	if len(matches) > 5 {
		return matches[:5]
	}
	return matches
}

func sourceCandidates(sources []UsableSource) []AITaskConsoleCandidate {
	candidates := make([]AITaskConsoleCandidate, 0, len(sources))
	for _, source := range sources {
		candidates = append(candidates, AITaskConsoleCandidate{
			ID:          source.ID,
			Name:        source.Name,
			Type:        "source",
			Description: fmt.Sprintf("%s / %s", source.Type, source.DatabaseName),
		})
	}
	return candidates
}

func searchKeywords(value string) []string {
	value = strings.ToLower(strings.TrimSpace(value))
	replacer := strings.NewReplacer("，", " ", "。", " ", "？", " ", "?", " ", "`", " ", "\"", " ", "'", " ", "：", " ", ":", " ")
	value = replacer.Replace(value)
	parts := strings.Fields(value)
	stop := map[string]struct{}{
		"这个": {}, "任务": {}, "数据源": {}, "为什么": {}, "失败": {}, "诊断": {}, "刷新": {}, "库表": {}, "帮我": {}, "一下": {},
		"sql": {}, "检查": {}, "生成": {}, "改写": {}, "连接": {}, "测试": {}, "the": {}, "a": {}, "an": {},
	}
	keywords := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if _, ok := stop[part]; ok {
			continue
		}
		keywords = append(keywords, part)
	}
	return keywords
}

func allKeywordsMatch(haystack string, keywords []string) bool {
	for _, keyword := range keywords {
		if !strings.Contains(haystack, keyword) {
			return false
		}
	}
	return len(keywords) > 0
}

func exactSourceMatches(sources []UsableSource, value string) []UsableSource {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	tokens := tableLookupTokens(value)
	matches := make([]UsableSource, 0)
	for _, source := range sources {
		if strings.EqualFold(source.ID, value) || strings.EqualFold(source.Name, value) || strings.EqualFold(source.DatabaseName, value) {
			matches = append(matches, source)
			continue
		}
		for token := range tokens {
			if strings.EqualFold(source.ID, token) || strings.EqualFold(source.Name, token) || strings.EqualFold(source.DatabaseName, token) {
				matches = append(matches, source)
				break
			}
		}
	}
	return uniqueSources(matches)
}

func (s *AITaskConsoleService) matchSourcesFromJobsOrCachedTables(auth AuthContext, sources []UsableSource, value string) []UsableSource {
	tokens := tableLookupTokens(value)
	if len(tokens) == 0 {
		return nil
	}
	sourceByID := make(map[string]UsableSource, len(sources))
	for _, source := range sources {
		sourceByID[source.ID] = source
	}

	matches := make([]UsableSource, 0)
	jobs, err := s.jobs.List(auth)
	if err == nil {
		for _, job := range jobs {
			if jobTargetMatches(job, tokens) {
				if source, ok := sourceByID[job.TargetSourceID]; ok {
					matches = append(matches, source)
				}
			}
			if jobSourceMatches(job, tokens) {
				if source, ok := sourceByID[job.SourceID]; ok {
					matches = append(matches, source)
				}
			}
		}
	}

	for _, source := range sources {
		tables, tableErr := s.store.ListUsableTables(auth.CurrentTenantID, source.ID)
		if tableErr != nil {
			continue
		}
		for _, table := range tables {
			if cachedTableMatches(table, tokens) {
				matches = append(matches, source)
				break
			}
		}
	}
	return uniqueSources(matches)
}

func jobTargetMatches(job domain.SyncJob, tokens map[string]struct{}) bool {
	return hasToken(tokens, job.TargetTable) ||
		hasToken(tokens, job.TargetDatabase+"."+job.TargetTable) ||
		hasToken(tokens, job.TargetCatalog+"."+job.TargetDatabase+"."+job.TargetTable)
}

func jobSourceMatches(job domain.SyncJob, tokens map[string]struct{}) bool {
	return hasToken(tokens, job.SourceTable) ||
		hasToken(tokens, job.SourceDatabase+"."+job.SourceTable) ||
		hasToken(tokens, job.SourceCatalog+"."+job.SourceDatabase+"."+job.SourceTable)
}

func cachedTableMatches(table domain.SourceTable, tokens map[string]struct{}) bool {
	return hasToken(tokens, table.TableName) || hasToken(tokens, table.DatabaseName+"."+table.TableName)
}

func hasToken(tokens map[string]struct{}, value string) bool {
	_, ok := tokens[strings.ToLower(strings.TrimSpace(value))]
	return ok
}

func tableLookupTokens(value string) map[string]struct{} {
	raw := identifierPathTokens(value)
	tokens := make(map[string]struct{}, len(raw)*3)
	for _, token := range raw {
		addTableLookupToken(tokens, token)
		if strings.HasPrefix(token, "ck") && len(token) > 2 {
			addTableLookupToken(tokens, strings.TrimPrefix(token, "ck"))
		}
	}
	return tokens
}

func addTableLookupToken(tokens map[string]struct{}, token string) {
	token = strings.Trim(strings.ToLower(strings.TrimSpace(token)), ".-_")
	if token == "" || token == "ck" || token == "clickhouse" {
		return
	}
	tokens[token] = struct{}{}
	parts := strings.Split(token, ".")
	if len(parts) > 1 {
		last := strings.TrimSpace(parts[len(parts)-1])
		if last != "" {
			tokens[last] = struct{}{}
		}
	}
}

func identifierPathTokens(value string) []string {
	value = strings.ToLower(value)
	tokens := make([]string, 0)
	var builder strings.Builder
	flush := func() {
		if builder.Len() == 0 {
			return
		}
		tokens = append(tokens, builder.String())
		builder.Reset()
	}
	for _, item := range value {
		if isIdentifierPathRune(item) {
			builder.WriteRune(item)
			continue
		}
		flush()
	}
	flush()
	return tokens
}

func isIdentifierPathRune(item rune) bool {
	return isASCIIIdentifierRune(item) || item == '_' || item == '-' || item == '.'
}

func isASCIIIdentifierRune(item rune) bool {
	return (item >= 'a' && item <= 'z') ||
		(item >= 'A' && item <= 'Z') ||
		(item >= '0' && item <= '9')
}

func mentionsClickHouse(value string) bool {
	value = strings.ToLower(value)
	if strings.Contains(value, "clickhouse") ||
		strings.Contains(value, "click house") ||
		strings.Contains(value, "ck表") ||
		strings.Contains(value, "ck 表") {
		return true
	}
	for _, token := range identifierPathTokens(value) {
		if token == "ck" || strings.HasPrefix(token, "ck.") || strings.HasPrefix(token, "ck_") {
			return true
		}
		if strings.HasPrefix(token, "ck") && strings.Contains(token, ".") {
			return true
		}
	}
	return false
}

func sourcesByType(sources []UsableSource, sourceType domain.SourceType) []UsableSource {
	matches := make([]UsableSource, 0)
	for _, source := range sources {
		if source.Type == sourceType {
			matches = append(matches, source)
		}
	}
	return matches
}

func singleOrCandidates(sources []UsableSource) (UsableSource, []AITaskConsoleCandidate, error) {
	sources = uniqueSources(sources)
	if len(sources) == 1 {
		return sources[0], nil, nil
	}
	return UsableSource{}, sourceCandidates(sources), nil
}

func uniqueSources(sources []UsableSource) []UsableSource {
	if len(sources) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(sources))
	result := make([]UsableSource, 0, len(sources))
	for _, source := range sources {
		if _, ok := seen[source.ID]; ok {
			continue
		}
		seen[source.ID] = struct{}{}
		result = append(result, source)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Type == result[j].Type {
			return result[i].Name < result[j].Name
		}
		return result[i].Type < result[j].Type
	})
	return result
}

func errorsNewNoSource() error {
	return errors.New("当前空间没有可用数据源，请先创建或接入数据源")
}
