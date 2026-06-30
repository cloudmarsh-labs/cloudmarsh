package service

import (
	"encoding/base64"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

const (
	lakehouseAssetIDSeparator        = "\x1f"
	lakehouseAssetCacheTTL           = 90 * time.Second
	lakehouseAssetPrefetchPageSize   = 1000
	lakehouseAssetMetadataParallel   = 4
	lakehouseAssetDefaultOwner       = "数据平台"
	lakehouseAssetDefaultDescription = "围绕湖仓表的生产状态、来源任务和基础质量信息。"
)

type LakehouseAssetQuality string

const (
	LakehouseAssetQualityHealthy   LakehouseAssetQuality = "healthy"
	LakehouseAssetQualityObserving LakehouseAssetQuality = "observing"
	LakehouseAssetQualityError     LakehouseAssetQuality = "error"
	LakehouseAssetQualityUnknown   LakehouseAssetQuality = "unknown"
)

type LakehouseAssetService struct {
	store *store.Repository
	cfg   config.Config

	listMu      sync.RWMutex
	listCache   map[string]lakehouseAssetListCacheEntry
	detailMu    sync.RWMutex
	detailCache map[string]lakehouseAssetDetailCacheEntry
}

type lakehouseAssetListCacheEntry struct {
	LoadedAt time.Time
	Items    []LakehouseAssetListItem
}

type lakehouseAssetDetailCacheEntry struct {
	LoadedAt time.Time
	Item     LakehouseAssetDetail
}

type LakehouseAssetListFilter struct {
	Query    string `json:"query"`
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	Refresh  bool   `json:"refresh"`
}

type LakehouseAssetListResult struct {
	Items    []LakehouseAssetListItem `json:"items"`
	Total    int64                    `json:"total"`
	Page     int                      `json:"page"`
	PageSize int                      `json:"pageSize"`
}

type LakehouseAssetListItem struct {
	ID                 string                  `json:"id"`
	Catalog            string                  `json:"catalog"`
	Database           string                  `json:"database"`
	Table              string                  `json:"table"`
	Path               string                  `json:"path"`
	FullName           string                  `json:"fullName"`
	Status             string                  `json:"status"`
	JobCount           int64                   `json:"jobCount"`
	PublishedJobCount  int64                   `json:"publishedJobCount"`
	SourceTaskCount    int                     `json:"sourceTaskCount"`
	SourceTaskNames    []string                `json:"sourceTaskNames"`
	SourceName         string                  `json:"sourceName"`
	SourceModeLabel    string                  `json:"sourceModeLabel"`
	LatestWrite        *LakehouseAssetRunBrief `json:"latestWrite,omitempty"`
	LatestWriteAt      *time.Time              `json:"latestWriteAt,omitempty"`
	LatestWriteDisplay string                  `json:"latestWriteDisplay"`
	RowCount           *int64                  `json:"rowCount,omitempty"`
	RowCountDisplay    string                  `json:"rowCountDisplay"`
	SizeBytes          *int64                  `json:"sizeBytes,omitempty"`
	SizeDisplay        string                  `json:"sizeDisplay"`
	PartitionKeys      []string                `json:"partitionKeys,omitempty"`
	PartitionDisplay   string                  `json:"partitionDisplay"`
	Quality            LakehouseAssetQuality   `json:"quality"`
	QualityLabel       string                  `json:"qualityLabel"`
	RelatedTasks       []LakehouseAssetTask    `json:"relatedTasks"`
	CreatedAt          time.Time               `json:"createdAt"`
	UpdatedAt          time.Time               `json:"updatedAt"`
}

type LakehouseAssetDetail struct {
	LakehouseAssetListItem
	Owner       string                     `json:"owner"`
	Domain      string                     `json:"domain"`
	Description string                     `json:"description"`
	Checks      []LakehouseAssetCheck      `json:"checks"`
	Fields      []LakehouseAssetField      `json:"fields"`
	RelatedJobs []LakehouseAssetRelatedJob `json:"relatedJobs,omitempty"`
	RecentRuns  []LakehouseAssetRunBrief   `json:"recentRuns,omitempty"`
}

type LakehouseAssetTask struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	ModeLabel   string                `json:"modeLabel"`
	StatusLabel string                `json:"statusLabel"`
	StatusTone  LakehouseAssetQuality `json:"statusTone"`
	UpdatedAt   *time.Time            `json:"updatedAt,omitempty"`
}

type LakehouseAssetCheck struct {
	Key       string                `json:"key"`
	Label     string                `json:"label"`
	Value     string                `json:"value"`
	Level     LakehouseAssetQuality `json:"level"`
	UpdatedAt *time.Time            `json:"updatedAt,omitempty"`
}

type LakehouseAssetField struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	DataType     string `json:"dataType"`
	Nullable     bool   `json:"nullable"`
	IsPrimaryKey bool   `json:"isPrimaryKey"`
	Comment      string `json:"comment,omitempty"`
}

type LakehouseAssetRelatedJob struct {
	ID             string                  `json:"id"`
	Name           string                  `json:"name"`
	RuntimeName    string                  `json:"runtimeName,omitempty"`
	Status         domain.JobStatus        `json:"status"`
	SyncMode       domain.SyncMode         `json:"syncMode"`
	SourceID       string                  `json:"sourceId,omitempty"`
	SourceCatalog  string                  `json:"sourceCatalog,omitempty"`
	SourceDatabase string                  `json:"sourceDatabase,omitempty"`
	SourceTable    string                  `json:"sourceTable,omitempty"`
	SourceTableID  string                  `json:"sourceTableId,omitempty"`
	UpdatedAt      time.Time               `json:"updatedAt"`
	LatestWrite    *LakehouseAssetRunBrief `json:"latestWrite,omitempty"`
}

type LakehouseAssetRunBrief struct {
	JobID             string              `json:"jobId,omitempty"`
	JobName           string              `json:"jobName,omitempty"`
	Status            domain.JobRunStatus `json:"status"`
	TriggeredAt       time.Time           `json:"triggeredAt"`
	StartedAt         *time.Time          `json:"startedAt,omitempty"`
	FinishedAt        *time.Time          `json:"finishedAt,omitempty"`
	FlinkJobID        string              `json:"flinkJobId,omitempty"`
	FlinkJobName      string              `json:"flinkJobName,omitempty"`
	KubernetesJobName string              `json:"kubernetesJobName,omitempty"`
	ErrorSummary      string              `json:"errorSummary,omitempty"`
}

type lakehouseAssetLiveMetadata struct {
	LatestWriteAt    *time.Time
	RowCount         *int64
	RowCountDisplay  string
	SizeBytes        *int64
	SizeDisplay      string
	PartitionKeys    []string
	PartitionDisplay string
	Fields           []LakehouseAssetField
}

func NewLakehouseAssetService(repo *store.Repository, cfg config.Config) *LakehouseAssetService {
	return &LakehouseAssetService{
		store:       repo,
		cfg:         cfg,
		listCache:   make(map[string]lakehouseAssetListCacheEntry),
		detailCache: make(map[string]lakehouseAssetDetailCacheEntry),
	}
}

func (s *LakehouseAssetService) List(auth AuthContext, filter LakehouseAssetListFilter) (LakehouseAssetListResult, error) {
	filter = normalizeLakehouseAssetFilter(filter)

	items, err := s.listAllAssets(auth, filter.Refresh)
	if err != nil {
		return LakehouseAssetListResult{}, err
	}
	items = filterLakehouseAssetItems(items, filter.Query)

	total := int64(len(items))
	start := (filter.Page - 1) * filter.PageSize
	if start > len(items) {
		start = len(items)
	}
	end := start + filter.PageSize
	if end > len(items) {
		end = len(items)
	}

	return LakehouseAssetListResult{
		Items:    cloneLakehouseAssetListItems(items[start:end]),
		Total:    total,
		Page:     filter.Page,
		PageSize: filter.PageSize,
	}, nil
}

func (s *LakehouseAssetService) Get(auth AuthContext, assetID string) (LakehouseAssetDetail, error) {
	key, err := DecodeLakehouseAssetID(assetID)
	if err != nil {
		return LakehouseAssetDetail{}, err
	}
	return s.GetByTable(auth, key.Catalog, key.Database, key.Table)
}

func (s *LakehouseAssetService) GetByTable(auth AuthContext, catalog, database, table string) (LakehouseAssetDetail, error) {
	key := store.LakehouseAssetKey{
		Catalog:  strings.TrimSpace(catalog),
		Database: strings.TrimSpace(database),
		Table:    strings.TrimSpace(table),
	}
	if key.Catalog == "" || key.Database == "" || key.Table == "" {
		return LakehouseAssetDetail{}, errors.New("lakehouse asset not found")
	}

	cacheKey := auth.CurrentTenantID + ":" + composeLakehouseAssetMapKey(key.Catalog, key.Database, key.Table)
	if cached, ok := s.getCachedAssetDetail(cacheKey); ok {
		return cached, nil
	}

	jobRows, err := s.store.GetLakehouseAssetJobs(auth.CurrentTenantID, key)
	if err != nil {
		return LakehouseAssetDetail{}, err
	}
	if len(jobRows) == 0 {
		return LakehouseAssetDetail{}, errors.New("lakehouse asset not found")
	}

	jobIDs := make([]string, 0, len(jobRows))
	sourceTableIDs := make([]string, 0, len(jobRows))
	sourceTableSeen := make(map[string]struct{}, len(jobRows))
	for _, row := range jobRows {
		jobIDs = append(jobIDs, row.JobID)
		if row.SourceTableID == "" {
			continue
		}
		if _, ok := sourceTableSeen[row.SourceTableID]; ok {
			continue
		}
		sourceTableSeen[row.SourceTableID] = struct{}{}
		sourceTableIDs = append(sourceTableIDs, row.SourceTableID)
	}

	latestJobRuns, err := s.store.ListLakehouseAssetLatestJobRuns(auth.CurrentTenantID, jobIDs)
	if err != nil {
		return LakehouseAssetDetail{}, err
	}
	latestRunByJobID := make(map[string]store.LakehouseAssetLatestWriteRow, len(latestJobRuns))
	for _, row := range latestJobRuns {
		latestRunByJobID[row.JobID] = row
	}

	recentRuns, err := s.store.ListLakehouseAssetRecentRuns(auth.CurrentTenantID, key, 20)
	if err != nil {
		return LakehouseAssetDetail{}, err
	}

	sourceTables, err := s.store.ListLakehouseAssetSourceTables(auth.CurrentTenantID, sourceTableIDs)
	if err != nil {
		return LakehouseAssetDetail{}, err
	}

	liveMetadata, _ := s.loadLakehouseAssetLiveMetadata(key.Catalog, key.Database, key.Table)

	tasks := buildLakehouseAssetTasks(jobRows, latestRunByJobID)
	sourceTaskNames, sourceTaskCount := summarizeLakehouseAssetTaskNames(tasks)
	sourceName, sourceMode := summarizeLakehouseAssetSource(tasks)
	quality := deriveLakehouseAssetQuality(tasks)
	qualityLabel := lakehouseAssetQualityLabel(quality)
	assetLatestWrite := pickLatestLakehouseAssetWrite(latestRunByJobID, liveMetadata.LatestWriteAt)

	createdAt, updatedAt := lakehouseAssetTimeBounds(jobRows)
	summary := LakehouseAssetListItem{
		ID:                 EncodeLakehouseAssetID(key.Catalog, key.Database, key.Table),
		Catalog:            key.Catalog,
		Database:           key.Database,
		Table:              key.Table,
		Path:               key.Database + "." + key.Table,
		FullName:           composeLakehouseAssetFullName(key.Catalog, key.Database, key.Table),
		Status:             string(assetLatestWrite.Status),
		JobCount:           int64(len(jobRows)),
		PublishedJobCount:  countPublishedLakehouseAssetJobs(jobRows),
		SourceTaskCount:    sourceTaskCount,
		SourceTaskNames:    sourceTaskNames,
		SourceName:         sourceName,
		SourceModeLabel:    sourceMode,
		LatestWrite:        lakehouseAssetRunFromRow(assetLatestWrite),
		LatestWriteAt:      lakehouseAssetLatestWriteTime(assetLatestWrite, liveMetadata.LatestWriteAt),
		LatestWriteDisplay: formatLakehouseAssetRelativeTime(lakehouseAssetLatestWriteTime(assetLatestWrite, liveMetadata.LatestWriteAt)),
		RowCount:           liveMetadata.RowCount,
		RowCountDisplay:    firstNonEmpty(liveMetadata.RowCountDisplay, "未知"),
		SizeBytes:          liveMetadata.SizeBytes,
		SizeDisplay:        firstNonEmpty(liveMetadata.SizeDisplay, "未知"),
		PartitionKeys:      cloneStringSlice(liveMetadata.PartitionKeys),
		PartitionDisplay:   firstNonEmpty(liveMetadata.PartitionDisplay, "未配置"),
		Quality:            quality,
		QualityLabel:       qualityLabel,
		RelatedTasks:       cloneLakehouseAssetTasks(tasks),
		CreatedAt:          createdAt,
		UpdatedAt:          updatedAt,
	}

	if summary.Status == "" {
		summary.Status = strings.ToLower(string(firstRelatedJobStatus(jobRows)))
	}

	fields := cloneLakehouseAssetFields(liveMetadata.Fields)
	if len(fields) == 0 {
		fields = mergeLakehouseAssetFields(sourceTables)
	}

	relatedJobs := make([]LakehouseAssetRelatedJob, 0, len(jobRows))
	for _, row := range jobRows {
		relatedJobs = append(relatedJobs, LakehouseAssetRelatedJob{
			ID:             row.JobID,
			Name:           row.JobName,
			RuntimeName:    row.RuntimeName,
			Status:         row.JobStatus,
			SyncMode:       row.SyncMode,
			SourceID:       row.SourceID,
			SourceCatalog:  row.SourceCatalog,
			SourceDatabase: row.SourceDatabase,
			SourceTable:    row.SourceTable,
			SourceTableID:  row.SourceTableID,
			UpdatedAt:      row.UpdatedAt,
			LatestWrite:    lakehouseAssetRunFromRow(latestRunByJobID[row.JobID]),
		})
	}

	recentWriteItems := make([]LakehouseAssetRunBrief, 0, len(recentRuns))
	for _, row := range recentRuns {
		recentWriteItems = append(recentWriteItems, LakehouseAssetRunBrief{
			JobID:             row.JobID,
			JobName:           row.JobName,
			Status:            row.Status,
			TriggeredAt:       row.TriggeredAt,
			StartedAt:         row.StartedAt,
			FinishedAt:        row.FinishedAt,
			FlinkJobID:        row.FlinkJobID,
			FlinkJobName:      row.FlinkJobName,
			KubernetesJobName: row.KubernetesJob,
			ErrorSummary:      row.ErrorSummary,
		})
	}

	detail := LakehouseAssetDetail{
		LakehouseAssetListItem: summary,
		Owner:                  lakehouseAssetDefaultOwner,
		Domain:                 key.Database,
		Description:            lakehouseAssetDefaultDescription,
		Checks:                 buildLakehouseAssetChecks(summary),
		Fields:                 fields,
		RelatedJobs:            relatedJobs,
		RecentRuns:             recentWriteItems,
	}
	s.storeAssetDetail(cacheKey, detail)
	return detail, nil
}

func (s *LakehouseAssetService) listAllAssets(auth AuthContext, refresh bool) ([]LakehouseAssetListItem, error) {
	if !refresh {
		if cached, ok := s.getCachedAssetList(auth.CurrentTenantID); ok {
			return cached, nil
		}
	}

	rows, _, err := s.store.ListLakehouseAssets(auth.CurrentTenantID, store.LakehouseAssetListFilter{
		Page:     1,
		PageSize: lakehouseAssetPrefetchPageSize,
	})
	if err != nil {
		return nil, err
	}

	keys := make([]store.LakehouseAssetKey, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, store.LakehouseAssetKey{
			Catalog:  row.Catalog,
			Database: row.Database,
			Table:    row.Table,
		})
	}

	jobRows, err := s.store.ListLakehouseAssetJobs(auth.CurrentTenantID, keys)
	if err != nil {
		return nil, err
	}
	writeRows, err := s.store.ListLakehouseAssetLatestWrites(auth.CurrentTenantID, keys)
	if err != nil {
		return nil, err
	}

	jobsByAsset := make(map[string][]store.LakehouseAssetJobRow, len(rows))
	for _, row := range jobRows {
		jobsByAsset[composeLakehouseAssetMapKey(row.Catalog, row.Database, row.Table)] = append(
			jobsByAsset[composeLakehouseAssetMapKey(row.Catalog, row.Database, row.Table)],
			row,
		)
	}
	writesByAsset := make(map[string]store.LakehouseAssetLatestWriteRow, len(writeRows))
	for _, row := range writeRows {
		writesByAsset[composeLakehouseAssetMapKey(row.Catalog, row.Database, row.Table)] = row
	}

	metadataByAsset := s.loadLakehouseAssetLiveMetadataBatch(keys)
	items := make([]LakehouseAssetListItem, 0, len(rows))
	for _, row := range rows {
		mapKey := composeLakehouseAssetMapKey(row.Catalog, row.Database, row.Table)
		tasks := buildLakehouseAssetTasks(jobsByAsset[mapKey], map[string]store.LakehouseAssetLatestWriteRow{})
		write := writesByAsset[mapKey]
		for index := range tasks {
			if latest, ok := writesByAssetForJob(writeRows, tasks[index].ID); ok {
				tasks[index].StatusLabel = lakehouseAssetTaskStatusLabel(latest.Status, latest.Status != "")
				tasks[index].StatusTone = lakehouseAssetTaskTone(latest.Status, domain.JobStatus(""))
				tasks[index].UpdatedAt = latest.FinishedAt
				if tasks[index].UpdatedAt == nil {
					tasks[index].UpdatedAt = latest.StartedAt
				}
				if tasks[index].UpdatedAt == nil {
					tasks[index].UpdatedAt = &latest.TriggeredAt
				}
			}
		}
		names, taskCount := summarizeLakehouseAssetTaskNames(tasks)
		sourceName, sourceMode := summarizeLakehouseAssetSource(tasks)
		quality := deriveLakehouseAssetQuality(tasks)
		metadata := metadataByAsset[mapKey]
		latestWriteAt := lakehouseAssetLatestWriteTime(write, metadata.LatestWriteAt)
		item := LakehouseAssetListItem{
			ID:                 EncodeLakehouseAssetID(row.Catalog, row.Database, row.Table),
			Catalog:            row.Catalog,
			Database:           row.Database,
			Table:              row.Table,
			Path:               row.Database + "." + row.Table,
			FullName:           composeLakehouseAssetFullName(row.Catalog, row.Database, row.Table),
			Status:             lakehouseAssetSummaryStatus(write, row.PublishedJobCount),
			JobCount:           row.JobCount,
			PublishedJobCount:  row.PublishedJobCount,
			SourceTaskCount:    taskCount,
			SourceTaskNames:    names,
			SourceName:         sourceName,
			SourceModeLabel:    sourceMode,
			LatestWrite:        lakehouseAssetRunFromRow(write),
			LatestWriteAt:      latestWriteAt,
			LatestWriteDisplay: formatLakehouseAssetRelativeTime(latestWriteAt),
			RowCount:           metadata.RowCount,
			RowCountDisplay:    firstNonEmpty(metadata.RowCountDisplay, "未知"),
			SizeBytes:          metadata.SizeBytes,
			SizeDisplay:        firstNonEmpty(metadata.SizeDisplay, "未知"),
			PartitionKeys:      cloneStringSlice(metadata.PartitionKeys),
			PartitionDisplay:   firstNonEmpty(metadata.PartitionDisplay, "未配置"),
			Quality:            quality,
			QualityLabel:       lakehouseAssetQualityLabel(quality),
			RelatedTasks:       cloneLakehouseAssetTasks(tasks),
			CreatedAt:          row.FirstJobCreatedAt,
			UpdatedAt:          row.LastJobUpdatedAt,
		}
		items = append(items, item)
	}

	sort.Slice(items, func(i, j int) bool {
		left := strings.ToLower(items[i].Path)
		right := strings.ToLower(items[j].Path)
		if left == right {
			return items[i].UpdatedAt.After(items[j].UpdatedAt)
		}
		return left < right
	})
	s.storeAssetList(auth.CurrentTenantID, items)
	return cloneLakehouseAssetListItems(items), nil
}

func (s *LakehouseAssetService) getCachedAssetList(tenantID string) ([]LakehouseAssetListItem, bool) {
	s.listMu.RLock()
	entry, ok := s.listCache[tenantID]
	s.listMu.RUnlock()
	if !ok || entry.LoadedAt.IsZero() || time.Since(entry.LoadedAt) >= lakehouseAssetCacheTTL {
		return nil, false
	}
	return cloneLakehouseAssetListItems(entry.Items), true
}

func (s *LakehouseAssetService) storeAssetList(tenantID string, items []LakehouseAssetListItem) {
	s.listMu.Lock()
	s.listCache[tenantID] = lakehouseAssetListCacheEntry{
		LoadedAt: time.Now(),
		Items:    cloneLakehouseAssetListItems(items),
	}
	s.listMu.Unlock()
}

func (s *LakehouseAssetService) getCachedAssetDetail(cacheKey string) (LakehouseAssetDetail, bool) {
	s.detailMu.RLock()
	entry, ok := s.detailCache[cacheKey]
	s.detailMu.RUnlock()
	if !ok || entry.LoadedAt.IsZero() || time.Since(entry.LoadedAt) >= lakehouseAssetCacheTTL {
		return LakehouseAssetDetail{}, false
	}
	return cloneLakehouseAssetDetail(entry.Item), true
}

func (s *LakehouseAssetService) storeAssetDetail(cacheKey string, detail LakehouseAssetDetail) {
	s.detailMu.Lock()
	s.detailCache[cacheKey] = lakehouseAssetDetailCacheEntry{
		LoadedAt: time.Now(),
		Item:     cloneLakehouseAssetDetail(detail),
	}
	s.detailMu.Unlock()
}

func EncodeLakehouseAssetID(catalog, database, table string) string {
	raw := strings.Join([]string{
		strings.TrimSpace(catalog),
		strings.TrimSpace(database),
		strings.TrimSpace(table),
	}, lakehouseAssetIDSeparator)
	return base64.RawURLEncoding.EncodeToString([]byte(raw))
}

func DecodeLakehouseAssetID(assetID string) (store.LakehouseAssetKey, error) {
	value := strings.TrimSpace(assetID)
	if value == "" {
		return store.LakehouseAssetKey{}, errors.New("lakehouse asset not found")
	}
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return store.LakehouseAssetKey{}, errors.New("lakehouse asset not found")
	}
	parts := strings.Split(string(decoded), lakehouseAssetIDSeparator)
	if len(parts) != 3 {
		return store.LakehouseAssetKey{}, errors.New("lakehouse asset not found")
	}
	key := store.LakehouseAssetKey{
		Catalog:  strings.TrimSpace(parts[0]),
		Database: strings.TrimSpace(parts[1]),
		Table:    strings.TrimSpace(parts[2]),
	}
	if key.Catalog == "" || key.Database == "" || key.Table == "" {
		return store.LakehouseAssetKey{}, errors.New("lakehouse asset not found")
	}
	return key, nil
}

func composeLakehouseAssetMapKey(catalog, database, table string) string {
	return strings.ToLower(strings.TrimSpace(catalog)) + lakehouseAssetIDSeparator +
		strings.ToLower(strings.TrimSpace(database)) + lakehouseAssetIDSeparator +
		strings.ToLower(strings.TrimSpace(table))
}

func composeLakehouseAssetFullName(catalog, database, table string) string {
	return strings.Join([]string{
		strings.TrimSpace(catalog),
		strings.TrimSpace(database),
		strings.TrimSpace(table),
	}, ".")
}

func normalizeLakehouseAssetFilter(filter LakehouseAssetListFilter) LakehouseAssetListFilter {
	filter.Query = strings.TrimSpace(filter.Query)
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 {
		filter.PageSize = 200
	}
	if filter.PageSize > lakehouseAssetPrefetchPageSize {
		filter.PageSize = lakehouseAssetPrefetchPageSize
	}
	return filter
}

func filterLakehouseAssetItems(items []LakehouseAssetListItem, keyword string) []LakehouseAssetListItem {
	query := strings.ToLower(strings.TrimSpace(keyword))
	if query == "" {
		return cloneLakehouseAssetListItems(items)
	}
	result := make([]LakehouseAssetListItem, 0, len(items))
	for _, item := range items {
		if containsLakehouseAssetKeyword(item, query) {
			result = append(result, cloneLakehouseAssetListItem(item))
		}
	}
	return result
}

func containsLakehouseAssetKeyword(item LakehouseAssetListItem, query string) bool {
	values := []string{
		item.Path,
		item.Catalog,
		item.Database,
		item.Table,
		item.SourceName,
		item.SourceModeLabel,
	}
	for _, value := range values {
		if strings.Contains(strings.ToLower(value), query) {
			return true
		}
	}
	return false
}

func buildLakehouseAssetTasks(jobRows []store.LakehouseAssetJobRow, latestRuns map[string]store.LakehouseAssetLatestWriteRow) []LakehouseAssetTask {
	result := make([]LakehouseAssetTask, 0, len(jobRows))
	for _, row := range jobRows {
		latest, ok := latestRuns[row.JobID]
		tone := lakehouseAssetTaskTone(domain.JobRunStatus(""), row.JobStatus)
		statusLabel := lakehouseAssetTaskStatusLabel(domain.JobRunStatus(""), false)
		var updatedAt *time.Time
		if ok {
			tone = lakehouseAssetTaskTone(latest.Status, row.JobStatus)
			statusLabel = lakehouseAssetTaskStatusLabel(latest.Status, latest.Status != "")
			switch {
			case latest.FinishedAt != nil:
				updatedAt = latest.FinishedAt
			case latest.StartedAt != nil:
				updatedAt = latest.StartedAt
			default:
				updatedAt = &latest.TriggeredAt
			}
		} else {
			statusLabel = string(row.JobStatus)
			updatedAt = &row.UpdatedAt
		}
		result = append(result, LakehouseAssetTask{
			ID:          row.JobID,
			Name:        row.JobName,
			ModeLabel:   lakehouseAssetModeLabel(row.SyncMode),
			StatusLabel: statusLabel,
			StatusTone:  tone,
			UpdatedAt:   updatedAt,
		})
	}
	return result
}

func summarizeLakehouseAssetTaskNames(tasks []LakehouseAssetTask) ([]string, int) {
	if len(tasks) == 0 {
		return []string{}, 0
	}
	names := make([]string, 0, 3)
	seen := make(map[string]struct{}, len(tasks))
	total := 0
	for _, task := range tasks {
		name := strings.TrimSpace(task.Name)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		total++
		if len(names) < 3 {
			names = append(names, name)
		}
	}
	return names, total
}

func summarizeLakehouseAssetSource(tasks []LakehouseAssetTask) (string, string) {
	if len(tasks) == 0 {
		return "未关联任务", "待补充"
	}
	return firstNonEmpty(tasks[0].Name, "未关联任务"), firstNonEmpty(tasks[0].ModeLabel, "待补充")
}

func deriveLakehouseAssetQuality(tasks []LakehouseAssetTask) LakehouseAssetQuality {
	if len(tasks) == 0 {
		return LakehouseAssetQualityUnknown
	}
	for _, task := range tasks {
		if task.StatusTone == LakehouseAssetQualityError {
			return LakehouseAssetQualityError
		}
	}
	for _, task := range tasks {
		if task.StatusTone == LakehouseAssetQualityObserving {
			return LakehouseAssetQualityObserving
		}
	}
	for _, task := range tasks {
		if task.StatusTone == LakehouseAssetQualityHealthy {
			return LakehouseAssetQualityHealthy
		}
	}
	return LakehouseAssetQualityUnknown
}

func lakehouseAssetQualityLabel(value LakehouseAssetQuality) string {
	switch value {
	case LakehouseAssetQualityHealthy:
		return "正常"
	case LakehouseAssetQualityObserving:
		return "观察中"
	case LakehouseAssetQualityError:
		return "异常"
	default:
		return "未知"
	}
}

func lakehouseAssetModeLabel(mode domain.SyncMode) string {
	if mode == domain.SyncModeCDC {
		return "CDC YAML 入湖"
	}
	return "批量入湖"
}

func lakehouseAssetTaskTone(runStatus domain.JobRunStatus, jobStatus domain.JobStatus) LakehouseAssetQuality {
	switch runStatus {
	case domain.JobRunStatusFailed, domain.JobRunStatusOffline, domain.JobRunStatusCanceled:
		return LakehouseAssetQualityError
	case domain.JobRunStatusRunning, domain.JobRunStatusDeploying:
		return LakehouseAssetQualityObserving
	case domain.JobRunStatusSuccess:
		return LakehouseAssetQualityHealthy
	}
	switch jobStatus {
	case domain.JobStatusPublished:
		return LakehouseAssetQualityHealthy
	case domain.JobStatusPaused:
		return LakehouseAssetQualityObserving
	default:
		return LakehouseAssetQualityUnknown
	}
}

func lakehouseAssetTaskStatusLabel(runStatus domain.JobRunStatus, hasRun bool) string {
	if hasRun && runStatus != "" {
		return string(runStatus)
	}
	return "draft"
}

func firstRelatedJobStatus(jobRows []store.LakehouseAssetJobRow) domain.JobStatus {
	for _, row := range jobRows {
		if row.JobStatus != "" {
			return row.JobStatus
		}
	}
	return domain.JobStatusDraft
}

func countPublishedLakehouseAssetJobs(rows []store.LakehouseAssetJobRow) int64 {
	var total int64
	for _, row := range rows {
		if row.JobStatus == domain.JobStatusPublished {
			total++
		}
	}
	return total
}

func lakehouseAssetTimeBounds(rows []store.LakehouseAssetJobRow) (time.Time, time.Time) {
	if len(rows) == 0 {
		return time.Time{}, time.Time{}
	}
	createdAt := rows[0].CreatedAt
	updatedAt := rows[0].UpdatedAt
	for _, row := range rows[1:] {
		if createdAt.IsZero() || row.CreatedAt.Before(createdAt) {
			createdAt = row.CreatedAt
		}
		if updatedAt.IsZero() || row.UpdatedAt.After(updatedAt) {
			updatedAt = row.UpdatedAt
		}
	}
	return createdAt, updatedAt
}

func lakehouseAssetRunFromRow(row store.LakehouseAssetLatestWriteRow) *LakehouseAssetRunBrief {
	if row.JobID == "" || row.TriggeredAt.IsZero() {
		return nil
	}
	return &LakehouseAssetRunBrief{
		JobID:             row.JobID,
		JobName:           row.JobName,
		Status:            row.Status,
		TriggeredAt:       row.TriggeredAt,
		StartedAt:         row.StartedAt,
		FinishedAt:        row.FinishedAt,
		FlinkJobID:        row.FlinkJobID,
		FlinkJobName:      row.FlinkJobName,
		KubernetesJobName: row.KubernetesJob,
		ErrorSummary:      row.ErrorSummary,
	}
}

func lakehouseAssetLatestWriteTime(row store.LakehouseAssetLatestWriteRow, fallback *time.Time) *time.Time {
	switch {
	case row.FinishedAt != nil:
		return row.FinishedAt
	case row.StartedAt != nil:
		return row.StartedAt
	case !row.TriggeredAt.IsZero():
		return &row.TriggeredAt
	default:
		return fallback
	}
}

func lakehouseAssetSummaryStatus(row store.LakehouseAssetLatestWriteRow, publishedJobCount int64) string {
	if row.Status != "" {
		return string(row.Status)
	}
	if publishedJobCount > 0 {
		return string(domain.JobStatusPublished)
	}
	return string(domain.JobStatusDraft)
}

func buildLakehouseAssetChecks(summary LakehouseAssetListItem) []LakehouseAssetCheck {
	updatedAt := summary.LatestWriteAt
	taskLevel := summary.Quality
	freshnessLevel := LakehouseAssetQualityObserving
	if updatedAt != nil {
		freshnessLevel = LakehouseAssetQualityHealthy
	}
	partitionLevel := LakehouseAssetQualityHealthy
	if summary.PartitionDisplay == "未配置" || summary.PartitionDisplay == "未分区" {
		partitionLevel = LakehouseAssetQualityObserving
	}
	return []LakehouseAssetCheck{
		{
			Key:       "task-status",
			Label:     "任务状态",
			Value:     summary.QualityLabel,
			Level:     taskLevel,
			UpdatedAt: updatedAt,
		},
		{
			Key:       "freshness",
			Label:     "写入新鲜度",
			Value:     summary.LatestWriteDisplay,
			Level:     freshnessLevel,
			UpdatedAt: updatedAt,
		},
		{
			Key:       "partition",
			Label:     "分区配置",
			Value:     summary.PartitionDisplay,
			Level:     partitionLevel,
			UpdatedAt: updatedAt,
		},
	}
}

func mergeLakehouseAssetFields(tables []domain.SourceTable) []LakehouseAssetField {
	fields := make([]LakehouseAssetField, 0)
	seen := make(map[string]struct{})
	for _, table := range tables {
		for _, column := range table.Columns {
			name := strings.TrimSpace(column.Name)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			fields = append(fields, LakehouseAssetField{
				Name:         name,
				Type:         column.DataType,
				DataType:     column.DataType,
				Nullable:     column.Nullable,
				IsPrimaryKey: column.IsPrimaryKey,
				Comment:      column.Comment,
			})
		}
	}
	sort.Slice(fields, func(i, j int) bool {
		return strings.ToLower(fields[i].Name) < strings.ToLower(fields[j].Name)
	})
	return fields
}

func pickLatestLakehouseAssetWrite(rows map[string]store.LakehouseAssetLatestWriteRow, metadataTime *time.Time) store.LakehouseAssetLatestWriteRow {
	var latest store.LakehouseAssetLatestWriteRow
	var latestTime *time.Time
	for _, row := range rows {
		currentTime := lakehouseAssetLatestWriteTime(row, nil)
		if currentTime == nil {
			continue
		}
		if latestTime == nil || currentTime.After(*latestTime) {
			latest = row
			copyValue := *currentTime
			latestTime = &copyValue
		}
	}
	if latest.JobID == "" && metadataTime != nil {
		latest.TriggeredAt = *metadataTime
	}
	return latest
}

func writesByAssetForJob(rows []store.LakehouseAssetLatestWriteRow, jobID string) (store.LakehouseAssetLatestWriteRow, bool) {
	for _, row := range rows {
		if row.JobID == jobID {
			return row, true
		}
	}
	return store.LakehouseAssetLatestWriteRow{}, false
}

func formatLakehouseAssetRelativeTime(value *time.Time) string {
	if value == nil || value.IsZero() {
		return "未知"
	}
	delta := time.Since(*value)
	switch {
	case delta < time.Minute:
		return "刚刚"
	case delta < time.Hour:
		return fmt.Sprintf("%d分钟前", lakehouseAssetMaxInt64(1, int64(delta/time.Minute)))
	case delta < 24*time.Hour:
		return fmt.Sprintf("%d小时前", lakehouseAssetMaxInt64(1, int64(delta/time.Hour)))
	default:
		return fmt.Sprintf("%d天前", lakehouseAssetMaxInt64(1, int64(delta/(24*time.Hour))))
	}
}

func formatLakehouseAssetRowCount(value *int64) string {
	if value == nil {
		return "未知"
	}
	count := float64(*value)
	switch {
	case count >= 1e8:
		return trimFloat(count/1e8) + "亿"
	case count >= 1e4:
		return trimFloat(count/1e4) + "万"
	default:
		return strconv.FormatInt(*value, 10)
	}
}

func formatLakehouseAssetBytes(value *int64) string {
	if value == nil {
		return "未知"
	}
	size := float64(*value)
	units := []string{"B", "KB", "MB", "GB", "TB"}
	index := 0
	for size >= 1024 && index < len(units)-1 {
		size /= 1024
		index++
	}
	return trimFloat(size) + " " + units[index]
}

func trimFloat(value float64) string {
	text := strconv.FormatFloat(value, 'f', 1, 64)
	text = strings.TrimSuffix(text, ".0")
	if dot := strings.IndexByte(text, '.'); dot >= 0 {
		text = strings.TrimRight(text, "0")
		text = strings.TrimRight(text, ".")
	}
	return text
}

func lakehouseAssetMaxInt64(left, right int64) int64 {
	if left > right {
		return left
	}
	return right
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func cloneLakehouseAssetListItems(items []LakehouseAssetListItem) []LakehouseAssetListItem {
	result := make([]LakehouseAssetListItem, 0, len(items))
	for _, item := range items {
		result = append(result, cloneLakehouseAssetListItem(item))
	}
	return result
}

func cloneLakehouseAssetListItem(item LakehouseAssetListItem) LakehouseAssetListItem {
	item.SourceTaskNames = cloneStringSlice(item.SourceTaskNames)
	item.PartitionKeys = cloneStringSlice(item.PartitionKeys)
	item.RelatedTasks = cloneLakehouseAssetTasks(item.RelatedTasks)
	if item.LatestWrite != nil {
		copyValue := *item.LatestWrite
		item.LatestWrite = &copyValue
	}
	return item
}

func cloneLakehouseAssetDetail(detail LakehouseAssetDetail) LakehouseAssetDetail {
	detail.LakehouseAssetListItem = cloneLakehouseAssetListItem(detail.LakehouseAssetListItem)
	detail.Checks = append([]LakehouseAssetCheck(nil), detail.Checks...)
	detail.Fields = cloneLakehouseAssetFields(detail.Fields)
	detail.RelatedJobs = append([]LakehouseAssetRelatedJob(nil), detail.RelatedJobs...)
	detail.RecentRuns = append([]LakehouseAssetRunBrief(nil), detail.RecentRuns...)
	return detail
}

func cloneLakehouseAssetTasks(items []LakehouseAssetTask) []LakehouseAssetTask {
	return append([]LakehouseAssetTask(nil), items...)
}

func cloneLakehouseAssetFields(items []LakehouseAssetField) []LakehouseAssetField {
	return append([]LakehouseAssetField(nil), items...)
}

func cloneStringSlice(items []string) []string {
	return append([]string(nil), items...)
}
