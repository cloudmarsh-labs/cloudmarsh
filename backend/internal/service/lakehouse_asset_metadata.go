package service

import (
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"lakehouse-platform/backend/internal/store"
)

type lakehouseAssetMetadataCacheEntry struct {
	LoadedAt time.Time
	Item     lakehouseAssetLiveMetadata
}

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

func (s *LakehouseAssetService) loadLakehouseAssetLiveMetadata(catalog string, database string, table string) (lakehouseAssetLiveMetadata, error) {
	cacheKey := composeLakehouseAssetMapKey(catalog, database, table)
	if cached, ok := s.getCachedLakehouseAssetMetadata(cacheKey); ok {
		return cached, nil
	}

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
	todayIncrement := lakehouseAssetTodayIncrement(metadata, time.Now(), s.cfg.AppTimeZone)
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

	result := lakehouseAssetLiveMetadata{
		LatestWriteAt:    latestWriteAt,
		RowCount:         rowCount,
		TodayIncrement:   todayIncrement,
		RowCountDisplay:  formatLakehouseAssetRowCount(rowCount),
		SizeBytes:        sizeBytes,
		SizeDisplay:      formatLakehouseAssetBytes(sizeBytes),
		PartitionKeys:    partitionKeys,
		PartitionDisplay: partitionDisplay,
		Fields:           fields,
	}
	s.storeLakehouseAssetMetadata(cacheKey, result)
	return cloneLakehouseAssetLiveMetadata(result), nil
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

func (s *LakehouseAssetService) getCachedLakehouseAssetMetadata(cacheKey string) (lakehouseAssetLiveMetadata, bool) {
	s.metadataMu.RLock()
	entry, ok := s.metadataCache[cacheKey]
	s.metadataMu.RUnlock()
	if !ok || entry.LoadedAt.IsZero() || time.Since(entry.LoadedAt) >= lakehouseAssetCacheTTL {
		return lakehouseAssetLiveMetadata{}, false
	}
	return cloneLakehouseAssetLiveMetadata(entry.Item), true
}

func (s *LakehouseAssetService) storeLakehouseAssetMetadata(cacheKey string, item lakehouseAssetLiveMetadata) {
	s.metadataMu.Lock()
	s.metadataCache[cacheKey] = lakehouseAssetMetadataCacheEntry{
		LoadedAt: time.Now(),
		Item:     cloneLakehouseAssetLiveMetadata(item),
	}
	s.metadataMu.Unlock()
}

func cloneLakehouseAssetLiveMetadata(item lakehouseAssetLiveMetadata) lakehouseAssetLiveMetadata {
	cloned := item
	cloned.PartitionKeys = cloneStringSlice(item.PartitionKeys)
	cloned.Fields = cloneLakehouseAssetFields(item.Fields)
	return cloned
}

func lakehouseAssetTodayIncrement(metadata map[string]any, now time.Time, locationName string) *int64 {
	zone := strings.TrimSpace(locationName)
	if zone == "" {
		zone = "Asia/Shanghai"
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		location = time.FixedZone("Asia/Shanghai", 8*60*60)
	}
	localNow := now.In(location)
	dayStart := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), 0, 0, 0, 0, location)
	lineage := currentLakehouseAssetSnapshotLineage(metadata)
	if len(lineage) == 0 {
		return nil
	}

	current := lineage[len(lineage)-1]
	currentTimestamp := snapshotTimestamp(current)
	if currentTimestamp == nil {
		return nil
	}
	if currentTimestamp.Before(dayStart) {
		zero := int64(0)
		return &zero
	}

	currentTotal := lakehouseAssetSnapshotSummaryInt64(current, "total-records")
	for index := len(lineage) - 2; index >= 0; index-- {
		timestamp := snapshotTimestamp(lineage[index])
		if timestamp == nil || !timestamp.Before(dayStart) {
			continue
		}
		baseline := lakehouseAssetSnapshotSummaryInt64(lineage[index], "total-records")
		if currentTotal != nil && baseline != nil {
			delta := *currentTotal - *baseline
			return &delta
		}
		break
	}

	var delta int64
	hasDelta := false
	for _, snapshot := range lineage {
		timestamp := snapshotTimestamp(snapshot)
		if timestamp == nil || timestamp.Before(dayStart) {
			continue
		}
		added := lakehouseAssetSnapshotSummaryInt64(snapshot, "added-records")
		deleted := lakehouseAssetSnapshotSummaryInt64(snapshot, "deleted-records")
		if added == nil && deleted == nil {
			continue
		}
		hasDelta = true
		if added != nil {
			delta += *added
		}
		if deleted != nil {
			delta -= *deleted
		}
	}
	if hasDelta {
		return &delta
	}

	firstParentID := strings.TrimSpace(numberString(lineage[0]["parent-snapshot-id"]))
	if currentTotal != nil && firstParentID == "" {
		return currentTotal
	}
	return nil
}

func currentLakehouseAssetSnapshotLineage(metadata map[string]any) []map[string]any {
	current := currentIcebergSnapshot(metadata)
	if current == nil {
		return nil
	}
	currentID := strings.TrimSpace(numberString(current["snapshot-id"]))
	if currentID == "" {
		return []map[string]any{current}
	}

	rows := mapSlice(metadata["snapshots"])
	byID := make(map[string]map[string]any, len(rows))
	for _, row := range rows {
		id := strings.TrimSpace(numberString(row["snapshot-id"]))
		if id != "" {
			byID[id] = row
		}
	}

	reversed := make([]map[string]any, 0, len(rows))
	seen := make(map[string]struct{}, len(rows))
	for nextID := currentID; nextID != ""; {
		if _, ok := seen[nextID]; ok {
			break
		}
		seen[nextID] = struct{}{}
		snapshot, ok := byID[nextID]
		if !ok {
			break
		}
		reversed = append(reversed, snapshot)
		nextID = strings.TrimSpace(numberString(snapshot["parent-snapshot-id"]))
	}
	if len(reversed) == 0 {
		return []map[string]any{current}
	}

	lineage := make([]map[string]any, len(reversed))
	for index := range reversed {
		lineage[len(reversed)-1-index] = reversed[index]
	}
	return lineage
}

func lakehouseAssetSnapshotSummaryInt64(snapshot map[string]any, keys ...string) *int64 {
	summary, ok := snapshot["summary"].(map[string]any)
	if !ok {
		return nil
	}
	return parseLakehouseAssetInt64(stringMapValue(summary, keys...))
}
