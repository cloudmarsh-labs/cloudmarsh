package service

import (
	"time"

	"lakehouse-platform/backend/internal/store"
)

const lakehouseAssetOverviewJobBatchSize = 500

type LakehouseAssetOverview struct {
	TotalRows       int64 `json:"totalRows"`
	TableCount      int64 `json:"tableCount"`
	TodayIncrement  int64 `json:"todayIncrement"`
	ErrorTableCount int64 `json:"errorTableCount"`
}

type lakehouseAssetOverviewCacheEntry struct {
	LoadedAt time.Time
	Item     LakehouseAssetOverview
}

func (s *LakehouseAssetService) Overview(auth AuthContext, refresh bool) (LakehouseAssetOverview, error) {
	if !refresh {
		if cached, ok := s.getCachedLakehouseAssetOverview(auth.CurrentTenantID); ok {
			return cached, nil
		}
	}

	rows, err := s.listAllLakehouseAssetRows(auth.CurrentTenantID)
	if err != nil {
		return LakehouseAssetOverview{}, err
	}
	if len(rows) == 0 {
		result := LakehouseAssetOverview{}
		s.storeLakehouseAssetOverview(auth.CurrentTenantID, result)
		return result, nil
	}

	keys := make([]store.LakehouseAssetKey, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, store.LakehouseAssetKey{
			Catalog:  row.Catalog,
			Database: row.Database,
			Table:    row.Table,
		})
	}

	jobRows, err := s.listLakehouseAssetJobsInBatches(auth.CurrentTenantID, keys)
	if err != nil {
		return LakehouseAssetOverview{}, err
	}
	jobIDs := uniqueLakehouseAssetJobIDs(jobRows)
	latestRuns, err := s.listLakehouseAssetLatestRunsInBatches(auth.CurrentTenantID, jobIDs)
	if err != nil {
		return LakehouseAssetOverview{}, err
	}

	latestRunByJobID := make(map[string]store.LakehouseAssetLatestWriteRow, len(latestRuns))
	for _, row := range latestRuns {
		latestRunByJobID[row.JobID] = row
	}
	jobsByAsset := make(map[string][]store.LakehouseAssetJobRow, len(rows))
	for _, row := range jobRows {
		key := composeLakehouseAssetMapKey(row.Catalog, row.Database, row.Table)
		jobsByAsset[key] = append(jobsByAsset[key], row)
	}

	metadataByAsset := s.loadLakehouseAssetLiveMetadataBatch(keys)
	result := LakehouseAssetOverview{TableCount: int64(len(rows))}
	for _, row := range rows {
		key := composeLakehouseAssetMapKey(row.Catalog, row.Database, row.Table)
		metadata := metadataByAsset[key]
		if metadata.RowCount != nil {
			result.TotalRows += *metadata.RowCount
		}
		if metadata.TodayIncrement != nil {
			result.TodayIncrement += *metadata.TodayIncrement
		}

		tasks := buildLakehouseAssetTasks(jobsByAsset[key], latestRunByJobID)
		if deriveLakehouseAssetQuality(tasks) == LakehouseAssetQualityError {
			result.ErrorTableCount++
		}
	}

	s.storeLakehouseAssetOverview(auth.CurrentTenantID, result)
	return result, nil
}

func (s *LakehouseAssetService) listAllLakehouseAssetRows(tenantID string) ([]store.LakehouseAssetListRow, error) {
	rows, total, err := s.store.ListLakehouseAssets(tenantID, store.LakehouseAssetListFilter{
		Page:     1,
		PageSize: lakehouseAssetPrefetchPageSize,
	})
	if err != nil {
		return nil, err
	}
	result := append([]store.LakehouseAssetListRow(nil), rows...)
	for page := 2; int64(len(result)) < total; page++ {
		pageRows, _, err := s.store.ListLakehouseAssets(tenantID, store.LakehouseAssetListFilter{
			Page:     page,
			PageSize: lakehouseAssetPrefetchPageSize,
		})
		if err != nil {
			return nil, err
		}
		if len(pageRows) == 0 {
			break
		}
		result = append(result, pageRows...)
	}
	return result, nil
}

func (s *LakehouseAssetService) listLakehouseAssetJobsInBatches(tenantID string, keys []store.LakehouseAssetKey) ([]store.LakehouseAssetJobRow, error) {
	result := make([]store.LakehouseAssetJobRow, 0)
	for start := 0; start < len(keys); start += lakehouseAssetPrefetchPageSize {
		end := min(start+lakehouseAssetPrefetchPageSize, len(keys))
		rows, err := s.store.ListLakehouseAssetJobs(tenantID, keys[start:end])
		if err != nil {
			return nil, err
		}
		result = append(result, rows...)
	}
	return result, nil
}

func (s *LakehouseAssetService) listLakehouseAssetLatestRunsInBatches(tenantID string, jobIDs []string) ([]store.LakehouseAssetLatestWriteRow, error) {
	result := make([]store.LakehouseAssetLatestWriteRow, 0, len(jobIDs))
	for start := 0; start < len(jobIDs); start += lakehouseAssetOverviewJobBatchSize {
		end := min(start+lakehouseAssetOverviewJobBatchSize, len(jobIDs))
		rows, err := s.store.ListLakehouseAssetLatestJobRuns(tenantID, jobIDs[start:end])
		if err != nil {
			return nil, err
		}
		result = append(result, rows...)
	}
	return result, nil
}

func uniqueLakehouseAssetJobIDs(rows []store.LakehouseAssetJobRow) []string {
	result := make([]string, 0, len(rows))
	seen := make(map[string]struct{}, len(rows))
	for _, row := range rows {
		if row.JobID == "" {
			continue
		}
		if _, ok := seen[row.JobID]; ok {
			continue
		}
		seen[row.JobID] = struct{}{}
		result = append(result, row.JobID)
	}
	return result
}

func (s *LakehouseAssetService) getCachedLakehouseAssetOverview(tenantID string) (LakehouseAssetOverview, bool) {
	s.overviewMu.RLock()
	entry, ok := s.overviewCache[tenantID]
	s.overviewMu.RUnlock()
	if !ok || entry.LoadedAt.IsZero() || time.Since(entry.LoadedAt) >= lakehouseAssetCacheTTL {
		return LakehouseAssetOverview{}, false
	}
	return entry.Item, true
}

func (s *LakehouseAssetService) storeLakehouseAssetOverview(tenantID string, item LakehouseAssetOverview) {
	s.overviewMu.Lock()
	s.overviewCache[tenantID] = lakehouseAssetOverviewCacheEntry{
		LoadedAt: time.Now(),
		Item:     item,
	}
	s.overviewMu.Unlock()
}
