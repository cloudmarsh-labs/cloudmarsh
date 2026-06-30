package service

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"lakehouse-platform/backend/internal/store"
)

func (c *icebergRESTCatalogClient) LoadLakehouseAssetMetadata(database string, table string) (map[string]any, error) {
	defer c.ctxCancel()
	if configuredPrefix, err := c.loadConfiguredPrefix(); err == nil && configuredPrefix != "" {
		c.prefix = configuredPrefix
	}

	namespace := splitNamespaceString(database)
	var firstErr error
	for _, prefix := range catalogPrefixCandidates(c.prefix) {
		c.prefix = prefix
		_, metadata, err := c.loadTableBodyWithCurrentPrefix(namespace, table)
		if err == nil {
			return metadata, nil
		}
		if isIcebergNotFound(err) {
			continue
		}
		if firstErr == nil {
			firstErr = err
		}
	}
	if firstErr != nil {
		return nil, firstErr
	}
	return nil, icebergRESTError{statusCode: http.StatusNotFound}
}

func (s *LakehouseAssetService) loadLakehouseAssetLiveMetadataBatch(keys []store.LakehouseAssetKey) map[string]lakehouseAssetLiveMetadata {
	result := make(map[string]lakehouseAssetLiveMetadata, len(keys))
	if len(keys) == 0 {
		return result
	}

	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	sem := make(chan struct{}, lakehouseAssetMetadataParallel)
	for _, key := range keys {
		key := key
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			metadata, err := s.loadLakehouseAssetLiveMetadata(key.Catalog, key.Database, key.Table)
			<-sem
			if err != nil {
				return
			}
			mu.Lock()
			result[composeLakehouseAssetMapKey(key.Catalog, key.Database, key.Table)] = metadata
			mu.Unlock()
		}()
	}
	wg.Wait()
	return result
}

func (s *LakehouseAssetService) loadLakehouseAssetLiveMetadata(_ string, database string, table string) (lakehouseAssetLiveMetadata, error) {
	client, err := newIcebergRESTCatalogClient(s.cfg)
	if err != nil {
		return lakehouseAssetLiveMetadata{}, err
	}
	metadata, err := client.LoadLakehouseAssetMetadata(database, table)
	if err != nil {
		return lakehouseAssetLiveMetadata{}, err
	}

	fields := make([]LakehouseAssetField, 0)
	for _, column := range icebergColumns(metadata) {
		fields = append(fields, LakehouseAssetField{
			Name:         column.Name,
			Type:         column.DataType,
			DataType:     column.DataType,
			Nullable:     column.Nullable,
			IsPrimaryKey: column.IsPrimaryKey,
			Comment:      column.Comment,
		})
	}

	partitionKeys := make([]string, 0)
	seen := make(map[string]struct{})
	for _, field := range icebergPartitionFields(metadata) {
		name := strings.TrimSpace(field.Name)
		if name == "" {
			continue
		}
		lower := strings.ToLower(name)
		if _, ok := seen[lower]; ok {
			continue
		}
		seen[lower] = struct{}{}
		partitionKeys = append(partitionKeys, name)
	}

	var latestWriteAt *time.Time
	if current := currentIcebergSnapshot(metadata); current != nil {
		latestWriteAt = snapshotTimestamp(current)
	}

	rowCount := parseLakehouseAssetInt64(snapshotSummaryValue(metadata, "total-records"))
	sizeBytes := parseLakehouseAssetInt64(snapshotSummaryValue(
		metadata,
		"total-files-size",
		"total-file-size-bytes",
		"total-file-size",
		"added-files-size",
	))

	partitionDisplay := "未分区"
	if len(partitionKeys) > 0 {
		partitionDisplay = strings.Join(partitionKeys, ", ")
	}

	return lakehouseAssetLiveMetadata{
		LatestWriteAt:    latestWriteAt,
		RowCount:         rowCount,
		RowCountDisplay:  formatLakehouseAssetRowCount(rowCount),
		SizeBytes:        sizeBytes,
		SizeDisplay:      formatLakehouseAssetBytes(sizeBytes),
		PartitionKeys:    partitionKeys,
		PartitionDisplay: partitionDisplay,
		Fields:           fields,
	}, nil
}

func parseLakehouseAssetInt64(value string) *int64 {
	text := strings.TrimSpace(value)
	if text == "" {
		return nil
	}
	parsed, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return nil
	}
	return &parsed
}
