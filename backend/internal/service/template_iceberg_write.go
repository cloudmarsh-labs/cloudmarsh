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
	"time"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
)

type icebergTargetInspector func(context.Context, string, string, string) (LakehouseTableStructure, error)

type icebergTargetInspectionConfig = config.Config

type icebergKeyedWriteScopeKey struct{}

// icebergKeyedWriteScope shares one target metadata check between preview and
// release rendering for a SQL task.
type icebergKeyedWriteScope struct {
	checked map[string]bool
}

func withIcebergKeyedWriteScope(ctx context.Context, scope *icebergKeyedWriteScope) context.Context {
	return context.WithValue(ctx, icebergKeyedWriteScopeKey{}, scope)
}

func icebergKeyedWriteTargetKey(job domain.SyncJob) string {
	return strings.Join([]string{job.TargetCatalog, job.TargetDatabase, job.TargetTable, job.ID}, "\x1f")
}

func isIcebergKeyedWriteTargetChecked(ctx context.Context, job domain.SyncJob) bool {
	scope, _ := ctx.Value(icebergKeyedWriteScopeKey{}).(*icebergKeyedWriteScope)
	if scope == nil {
		return false
	}
	return scope.checked[icebergKeyedWriteTargetKey(job)]
}

func markIcebergKeyedWriteTargetChecked(ctx context.Context, job domain.SyncJob) {
	scope, _ := ctx.Value(icebergKeyedWriteScopeKey{}).(*icebergKeyedWriteScope)
	if scope != nil {
		scope.checked[icebergKeyedWriteTargetKey(job)] = true
	}
}

// InspectIcebergTarget loads the target's current identifier and format version
// through the same REST catalog used by the platform's other lakehouse views.
func InspectIcebergTarget(ctx context.Context, cfg icebergTargetInspectionConfig, job domain.SyncJob) (LakehouseTableStructure, error) {
	client, err := newIcebergRESTCatalogClient(cfg)
	if err != nil {
		return LakehouseTableStructure{}, err
	}
	client.replaceContext(ctx)
	return client.LoadTableStructure(job.TargetDatabase, job.TargetTable)
}

func requiresIcebergKeyedWrite(job domain.SyncJob, table domain.SourceTable) bool {
	if !isLakehouseEndpoint(job.TargetSourceID) || isLakehouseEndpoint(job.SourceID) || isCDCJob(job) || job.JobType == domain.JobTypeCDCYAML {
		return false
	}
	if isKafkaJob(job) {
		return len(primaryKeyColumns(table)) > 0
	}
	return job.SyncMode == domain.SyncModeIncremental && job.SQLMode != domain.SQLModeCustom
}

func icebergPrimaryKeyNames(columns []domain.SourceColumn) []string {
	keys := make([]string, 0)
	for _, column := range columns {
		if column.IsPrimaryKey {
			keys = append(keys, column.Name)
		}
	}
	return keys
}

func sameUnorderedColumns(left []string, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	seen := map[string]int{}
	for _, column := range left {
		key := strings.ToLower(strings.TrimSpace(column))
		if key != "" {
			seen[key]++
		}
	}
	for _, column := range right {
		key := strings.ToLower(strings.TrimSpace(column))
		if seen[key] == 0 {
			return false
		}
		seen[key]--
	}
	return true
}

// prepareIcebergKeyedWriteTarget upgrades an unreleased v2 target before its
// first position-delete write. A populated target with a different identifier
// or partition layout must be migrated explicitly.
func prepareIcebergKeyedWriteTarget(
	ctx context.Context,
	cfg icebergTargetInspectionConfig,
	job domain.SyncJob,
	table domain.SourceTable,
	inspect icebergTargetInspector,
) error {
	structure, err := inspect(ctx, job.TargetCatalog, job.TargetDatabase, job.TargetTable)
	if err != nil {
		var restErr icebergRESTError
		if errors.As(err, &restErr) && restErr.statusCode == http.StatusNotFound {
			markIcebergKeyedWriteTargetChecked(ctx, job)
			return nil
		}
		return fmt.Errorf("读取已有 Iceberg 目标表 %s.%s 失败: %w", job.TargetDatabase, job.TargetTable, err)
	}
	gotKeys := icebergPrimaryKeyNames(structure.Columns)
	wantKeys := icebergKeyedWritePrimaryKeys(primaryKeyColumns(table))
	if len(gotKeys) > 0 && !sameUnorderedColumns(wantKeys, gotKeys) {
		return fmt.Errorf("已有 Iceberg 目标表主键为 [%s]，增量任务需要 [%s]；请更换目标表或先完成存量数据迁移", strings.Join(gotKeys, ", "), strings.Join(wantKeys, ", "))
	}
	if len(structure.PartitionFields) > 0 {
		return errors.New("已有 Iceberg 目标表带分区，无法安全升级为按主键合并的增量写入")
	}
	if structure.FormatVersion == 0 {
		return errors.New("已有 Iceberg 目标表缺少格式版本，无法安全升级写入模式")
	}
	if structure.FormatVersion < 3 {
		client, err := newIcebergRESTCatalogClient(cfg)
		if err != nil {
			return err
		}
		if err := client.commitFormatVersion(
			ctx,
			job.TargetDatabase,
			job.TargetTable,
			structure.FormatVersion,
			3,
			fmt.Sprintf("lakehouse-platform-%s-%d", job.ID, time.Now().UnixNano()),
		); err != nil {
			return fmt.Errorf("升级已有 Iceberg 目标表 %s.%s 到 v3 失败: %w", job.TargetDatabase, job.TargetTable, err)
		}
	}
	markIcebergKeyedWriteTargetChecked(ctx, job)
	return nil
}

func (c *icebergRESTCatalogClient) replaceContext(ctx context.Context) {
	if c.ctxCancel != nil {
		c.ctxCancel()
	}
	c.ctx, c.ctxCancel = context.WithTimeout(ctx, 15*time.Second)
}

// commitFormatVersion uses the REST catalog commit API with optimistic
// requirements so a concurrent table change is never overwritten.
func (c *icebergRESTCatalogClient) commitFormatVersion(ctx context.Context, namespace, table string, previous, formatVersion int, commitID string) error {
	c.replaceContext(ctx)
	defer c.ctxCancel()
	if previous >= formatVersion {
		return nil
	}
	metadata, err := c.loadTableMetadataWithCurrentPrefix(splitNamespaceString(namespace), table)
	if err != nil {
		return err
	}
	uuid := stringMapValue(metadata, "table-uuid")
	if uuid == "" {
		return errors.New("湖仓表元数据缺少 table-uuid，无法安全升级格式")
	}
	path := c.catalogPath("namespaces", encodeIcebergNamespace(splitNamespaceString(namespace)), "tables", url.PathEscape(strings.TrimSpace(table)))
	payload := map[string]any{
		"requirements": []any{
			map[string]any{"type": "assert-table-uuid", "uuid": uuid},
			map[string]any{"type": "assert-current-format-version", "format-version": previous},
		},
		"updates": []any{
			map[string]any{"action": "upgrade-format-version", "format-version": formatVersion},
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	values := url.Values{}
	values.Set("commit-id", commitID)
	request, err := http.NewRequestWithContext(c.ctx, http.MethodPost, c.endpoint(path, values), bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	if c.username != "" || c.password != "" {
		request.SetBasicAuth(c.username, c.password)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return icebergRESTError{statusCode: response.StatusCode, message: readShortBody(response.Body)}
	}
	_, _ = io.Copy(io.Discard, response.Body)
	return nil
}

// icebergKeyedWriteMode keeps row updates in position-delete files so a small
// update does not rewrite every affected data file. Iceberg format version 3
// is required by the bundled Iceberg 1.10 runtime for these modes.
func icebergKeyedWriteMode() []string {
	return []string{
		"  'format-version' = '3'",
		"  'write.target-file-size-bytes' = '268435456'",
		"  'write.distribution-mode' = 'shuffle'",
		"  'write.upsert.enabled' = 'true'",
		"  'write.merge.mode' = 'merge-on-read'",
		"  'write.update.mode' = 'merge-on-read'",
		"  'write.delete.mode' = 'merge-on-read'",
	}
}

// icebergKeyedWritePrimaryKeys identifies a target row across different
// upstream tables that write into the same lakehouse table.
func icebergKeyedWritePrimaryKeys(primaryKeys []string) []string {
	keys := append([]string{}, primaryKeys...)
	for _, key := range keys {
		if strings.EqualFold(strings.TrimSpace(key), "data_source") {
			return keys
		}
	}
	return append(keys, "data_source")
}
