package service

import (
	"strings"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

const redactedManagedCredential = "******"

func (s *JobService) redactArtifactPreviewCredentials(preview domain.ArtifactPreview) domain.ArtifactPreview {
	if s == nil || s.templates == nil {
		return preview
	}
	preview.SQL = redactManagedBootstrapCredentials(preview.SQL, s.templates.cfg)
	return preview
}

// redactManagedBootstrapCredentials replaces only the platform-generated
// connection credential values inside the marked bootstrap block. It retains
// every SQL option and marker so the existing runtime strip still applies.
func redactManagedBootstrapCredentials(sql string, cfg config.Config) string {
	startMarker := "-- lakehouse-platform bootstrap:start"
	endMarker := "-- lakehouse-platform bootstrap:end"
	start := strings.Index(sql, startMarker)
	if start < 0 || start > 0 && sql[start-1] != '\n' && sql[start-1] != '\r' {
		return sql
	}
	startLineEnd := strings.IndexByte(sql[start:], '\n')
	if startLineEnd < 0 || strings.TrimSpace(strings.TrimSuffix(sql[start:start+startLineEnd], "\r")) != startMarker {
		return sql
	}
	endOffset := strings.Index(sql[start+startLineEnd:], endMarker)
	if endOffset < 0 {
		return sql
	}
	end := start + startLineEnd + endOffset
	endLineEnd := strings.IndexByte(sql[end:], '\n')
	if endLineEnd < 0 {
		endLineEnd = len(sql) - end
	}
	if strings.TrimSpace(strings.TrimSuffix(sql[end:end+endLineEnd], "\r")) != endMarker {
		return sql
	}
	bodyStart := start + startLineEnd + 1
	var body strings.Builder
	body.Grow(end - bodyStart)
	for lineStart := bodyStart; lineStart < end; {
		lineEnd := strings.IndexByte(sql[lineStart:end], '\n')
		if lineEnd < 0 {
			lineEnd = end
		} else {
			lineEnd += lineStart
		}
		body.WriteString(redactExactManagedOptionLine(sql[lineStart:lineEnd], redactedManagedCredential, cfg.AmoroUsername, cfg.AmoroPassword, cfg.S3AccessKey, cfg.S3SecretKey))
		if lineEnd < end {
			body.WriteByte('\n')
			lineEnd++
		}
		lineStart = lineEnd
	}
	return sql[:bodyStart] + body.String() + sql[end:]
}

func redactExactManagedOptionLine(line, mask, amoroUser, amoroPassword, s3AccessKey, s3SecretKey string) string {
	content := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	newline := line[len(content):]
	keyStart := strings.Index(content, "'")
	if keyStart < 0 {
		return line
	}
	keyEnd := strings.IndexByte(content[keyStart+1:], '\'')
	if keyEnd < 0 {
		return line
	}
	keyEnd += keyStart + 1
	var secret string
	switch strings.ToLower(content[keyStart+1 : keyEnd]) {
	case "rest.auth.basic.username":
		secret = amoroUser
	case "rest.auth.basic.password":
		secret = amoroPassword
	case "s3.access-key-id":
		secret = s3AccessKey
	case "s3.secret-access-key":
		secret = s3SecretKey
	default:
		return line
	}
	if secret == "" {
		return line
	}
	equalsStart := keyEnd + 1
	for equalsStart < len(content) && (content[equalsStart] == ' ' || content[equalsStart] == '\t') {
		equalsStart++
	}
	if equalsStart >= len(content) || content[equalsStart] != '=' {
		return line
	}
	valueStart := equalsStart + 1
	for valueStart < len(content) && (content[valueStart] == ' ' || content[valueStart] == '\t') {
		valueStart++
	}
	if valueStart >= len(content) || content[valueStart] != '\'' {
		return line
	}
	valueEnd := -1
	for index := valueStart + 1; index < len(content); index++ {
		if content[index] != '\'' {
			continue
		}
		if index+1 < len(content) && content[index+1] == '\'' {
			index++
			continue
		}
		valueEnd = index
		break
	}
	if valueEnd < 0 || content[valueStart+1:valueEnd] != escapeSQLString(secret) {
		return line
	}
	tailStart := valueEnd + 1
	for tailStart < len(content) && (content[tailStart] == ' ' || content[tailStart] == '\t') {
		tailStart++
	}
	if tailStart < len(content) && content[tailStart] == ',' {
		tailStart++
	}
	if strings.TrimSpace(content[tailStart:]) != "" {
		return line
	}
	return content[:valueStart+1] + mask + "'" + content[valueEnd+1:] + newline
}
