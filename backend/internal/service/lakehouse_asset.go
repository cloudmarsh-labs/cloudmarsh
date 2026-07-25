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
	lakehouseAssetPrefetchPageSize   = 100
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

type LakehouseAssetAccelerationMode string

const (
	LakehouseAssetAccelerationModeDetail LakehouseAssetAccelerationMode = "detail"
	LakehouseAssetAccelerationModeLatest LakehouseAssetAccelerationMode = "latest"
)

type LakehouseAssetAccelerationEngineStrategy string

const (
	LakehouseAssetAccelerationEngineStrategyAuto   LakehouseAssetAccelerationEngineStrategy = "auto"
	LakehouseAssetAccelerationEngineStrategyAppend LakehouseAssetAccelerationEngineStrategy = "append"
	LakehouseAssetAccelerationEngineStrategyLatest LakehouseAssetAccelerationEngineStrategy = "latest"
)

type LakehouseAssetService struct {
	store *store.Repository
	cfg   config.Config

	listMu        sync.RWMutex
	listCache     map[string]lakehouseAssetListCacheEntry
	detailMu      sync.RWMutex
	detailCache   map[string]lakehouseAssetDetailCacheEntry
	overviewMu    sync.RWMutex
	overviewCache map[string]lakehouseAssetOverviewCacheEntry
	metadataMu    sync.RWMutex
	metadataCache map[string]lakehouseAssetMetadataCacheEntry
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
	Query      string                `json:"query"`
	Quality    LakehouseAssetQuality `json:"quality"`
	SourceMode string                `json:"sourceMode"`
	Partition  string                `json:"partition"`
	Page       int                   `json:"page"`
	PageSize   int                   `json:"pageSize"`
	Refresh    bool                  `json:"refresh"`
}

type LakehouseAssetListResult struct {
	Items    []LakehouseAssetListItem `json:"items"`
	Total    int64                    `json:"total"`
	Page     int                      `json:"page"`
	PageSize int                      `json:"pageSize"`
}

type LakehouseAssetListItem struct {
	ID                 string                      `json:"id"`
	Catalog            string                      `json:"catalog"`
	Database           string                      `json:"database"`
	Table              string                      `json:"table"`
	Path               string                      `json:"path"`
	FullName           string                      `json:"fullName"`
	Status             string                      `json:"status"`
	JobCount           int64                       `json:"jobCount"`
	PublishedJobCount  int64                       `json:"publishedJobCount"`
	SourceTaskCount    int                         `json:"sourceTaskCount"`
	SourceTaskNames    []string                    `json:"sourceTaskNames"`
	SourceName         string                      `json:"sourceName"`
	SourceModeLabel    string                      `json:"sourceModeLabel"`
	LatestWrite        *LakehouseAssetRunBrief     `json:"latestWrite,omitempty"`
	LatestWriteAt      *time.Time                  `json:"latestWriteAt,omitempty"`
	LatestWriteDisplay string                      `json:"latestWriteDisplay"`
	RowCount           *int64                      `json:"rowCount,omitempty"`
	RowCountDisplay    string                      `json:"rowCountDisplay"`
	SizeBytes          *int64                      `json:"sizeBytes,omitempty"`
	SizeDisplay        string                      `json:"sizeDisplay"`
	PartitionKeys      []string                    `json:"partitionKeys,omitempty"`
	PartitionDisplay   string                      `json:"partitionDisplay"`
	Quality            LakehouseAssetQuality       `json:"quality"`
	QualityLabel       string                      `json:"qualityLabel"`
	RelatedTasks       []LakehouseAssetTask        `json:"relatedTasks,omitempty"`
	Acceleration       *LakehouseAssetAcceleration `json:"acceleration,omitempty"`
	CreatedAt          time.Time                   `json:"createdAt"`
	UpdatedAt          time.Time                   `json:"updatedAt"`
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

type LakehouseAssetAcceleration struct {
	JobID               string                                   `json:"jobId,omitempty"`
	Enabled             bool                                     `json:"enabled"`
	Status              LakehouseAssetQuality                    `json:"status,omitempty"`
	StatusLabel         string                                   `json:"statusLabel,omitempty"`
	Mode                LakehouseAssetAccelerationMode           `json:"mode,omitempty"`
	ModeLabel           string                                   `json:"modeLabel,omitempty"`
	TargetSourceID      string                                   `json:"targetSourceId,omitempty"`
	TargetCluster       string                                   `json:"targetCluster,omitempty"`
	TargetDatabase      string                                   `json:"targetDatabase,omitempty"`
	TargetTable         string                                   `json:"targetTable,omitempty"`
	BusinessTimeField   string                                   `json:"businessTimeField,omitempty"`
	EngineStrategy      LakehouseAssetAccelerationEngineStrategy `json:"engineStrategy,omitempty"`
	EngineStrategyLabel string                                   `json:"engineStrategyLabel,omitempty"`
	EnginePreview       string                                   `json:"enginePreview,omitempty"`
	SyncMethod          string                                   `json:"syncMethod,omitempty"`
	SyncIntervalValue   int                                      `json:"syncIntervalValue,omitempty"`
	SyncIntervalUnit    string                                   `json:"syncIntervalUnit,omitempty"`
	InitialLoadValue    int                                      `json:"initialLoadValue,omitempty"`
	InitialLoadUnit     string                                   `json:"initialLoadUnit,omitempty"`
	HotRetentionValue   int                                      `json:"hotRetentionValue,omitempty"`
	HotRetentionUnit    string                                   `json:"hotRetentionUnit,omitempty"`
	PartitionBy         string                                   `json:"partitionBy,omitempty"`
	OrderBy             string                                   `json:"orderBy,omitempty"`
	TTLExpression       string                                   `json:"ttlExpression,omitempty"`
	LastSyncAt          *time.Time                               `json:"lastSyncAt,omitempty"`
	LastSyncDisplay     string                                   `json:"lastSyncDisplay,omitempty"`
	LagDisplay          string                                   `json:"lagDisplay,omitempty"`
	LastSnapshotID      string                                   `json:"lastSnapshotId,omitempty"`
	DDLPreview          string                                   `json:"ddlPreview,omitempty"`
	RecentRuns          []LakehouseAssetAccelerationRun          `json:"recentRuns,omitempty"`
}

type LakehouseAssetAccelerationRun struct {
	ID          string                `json:"id"`
	Label       string                `json:"label,omitempty"`
	StatusLabel string                `json:"statusLabel,omitempty"`
	StatusTone  LakehouseAssetQuality `json:"statusTone,omitempty"`
	FinishedAt  *time.Time            `json:"finishedAt,omitempty"`
	RowsDisplay string                `json:"rowsDisplay,omitempty"`
	LagDisplay  string                `json:"lagDisplay,omitempty"`
	SnapshotID  string                `json:"snapshotId,omitempty"`
}

type LakehouseAssetTask struct {
	ID          string                `json:"id"`
	Name        string                `json:"name"`
	ModeLabel   string                `json:"modeLabel"`
	StatusLabel string                `json:"statusLabel"`
	StatusTone  LakehouseAssetQuality `json:"statusTone"`
	UpdatedAt   *time.Time            `json:"updatedAt,omitempty"`
	SyncMode    domain.SyncMode       `json:"-"`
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
	TodayIncrement   *int64
	RowCountDisplay  string
	SizeBytes        *int64
	SizeDisplay      string
	PartitionKeys    []string
	PartitionDisplay string
	Fields           []LakehouseAssetField
}

func NewLakehouseAssetService(repo *store.Repository, cfg config.Config) *LakehouseAssetService {
	return &LakehouseAssetService{
		store:         repo,
		cfg:           cfg,
		listCache:     make(map[string]lakehouseAssetListCacheEntry),
		detailCache:   make(map[string]lakehouseAssetDetailCacheEntry),
		overviewCache: make(map[string]lakehouseAssetOverviewCacheEntry),
		metadataCache: make(map[string]lakehouseAssetMetadataCacheEntry),
	}
}

func (s *LakehouseAssetService) List(auth AuthContext, filter LakehouseAssetListFilter) (LakehouseAssetListResult, error) {
	filter = normalizeLakehouseAssetFilter(filter)
	if lakehouseAssetRequiresSummaryFilter(filter) {
		return s.listFilteredLakehouseAssets(auth, filter)
	}

	rows, total, err := s.store.ListLakehouseAssets(auth.CurrentTenantID, store.LakehouseAssetListFilter{
		Query:    filter.Query,
		Page:     filter.Page,
		PageSize: filter.PageSize,
	})
	if err != nil {
		return LakehouseAssetListResult{}, err
	}
	if len(rows) == 0 {
		return LakehouseAssetListResult{
			Items:    []LakehouseAssetListItem{},
			Total:    total,
			Page:     filter.Page,
			PageSize: filter.PageSize,
		}, nil
	}

	items, err := s.buildLakehouseAssetListItems(auth, rows)
	if err != nil {
		return LakehouseAssetListResult{}, err
	}

	return LakehouseAssetListResult{
		Items:    cloneLakehouseAssetListItems(items),
		Total:    total,
		Page:     filter.Page,
		PageSize: filter.PageSize,
	}, nil
}

func (s *LakehouseAssetService) listFilteredLakehouseAssets(auth AuthContext, filter LakehouseAssetListFilter) (LakehouseAssetListResult, error) {
	const scanPageSize = lakehouseAssetPrefetchPageSize
	targetStart := (filter.Page - 1) * filter.PageSize
	targetEnd := targetStart + filter.PageSize
	items := make([]LakehouseAssetListItem, 0, filter.PageSize)
	var matchedTotal int64
	scannedRows := 0

	for scanPage := 1; ; scanPage++ {
		rows, total, err := s.store.ListLakehouseAssets(auth.CurrentTenantID, store.LakehouseAssetListFilter{
			Query:    filter.Query,
			Page:     scanPage,
			PageSize: scanPageSize,
		})
		if err != nil {
			return LakehouseAssetListResult{}, err
		}
		if len(rows) == 0 {
			break
		}
		pageItems, err := s.buildLakehouseAssetListItems(auth, rows)
		if err != nil {
			return LakehouseAssetListResult{}, err
		}
		for _, item := range pageItems {
			if !lakehouseAssetMatchesSummaryFilter(item, filter) {
				continue
			}
			if int(matchedTotal) >= targetStart && int(matchedTotal) < targetEnd {
				items = append(items, cloneLakehouseAssetListItem(item))
			}
			matchedTotal++
		}
		scannedRows += len(rows)
		if int64(scannedRows) >= total {
			break
		}
	}

	return LakehouseAssetListResult{
		Items:    items,
		Total:    matchedTotal,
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
	accelerationConfigsByJobID, accelerationStatusesByJobID := s.loadLakehouseAssetAccelerationRecords(auth.CurrentTenantID, jobIDs)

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
	detail.Acceleration = s.loadLakehouseAssetAcceleration(
		auth.CurrentTenantID,
		detail,
		jobRows,
		accelerationConfigsByJobID,
		accelerationStatusesByJobID,
		nil,
		nil,
		true,
	)
	s.storeAssetDetail(cacheKey, detail)
	return detail, nil
}

func (s *LakehouseAssetService) buildLakehouseAssetListItems(auth AuthContext, rows []store.LakehouseAssetListRow) ([]LakehouseAssetListItem, error) {
	if len(rows) == 0 {
		return []LakehouseAssetListItem{}, nil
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
	jobIDs := make([]string, 0, len(jobRows))
	for _, row := range jobRows {
		jobIDs = append(jobIDs, row.JobID)
	}
	latestJobRuns, err := s.store.ListLakehouseAssetLatestJobRuns(auth.CurrentTenantID, jobIDs)
	if err != nil {
		return nil, err
	}
	latestRunByJobID := make(map[string]store.LakehouseAssetLatestWriteRow, len(latestJobRuns))
	for _, row := range latestJobRuns {
		latestRunByJobID[row.JobID] = row
	}
	writeRows, err := s.store.ListLakehouseAssetLatestWrites(auth.CurrentTenantID, keys)
	if err != nil {
		return nil, err
	}
	accelerationConfigsByJobID, accelerationStatusesByJobID := s.loadLakehouseAssetAccelerationRecords(auth.CurrentTenantID, jobIDs)
	accelerationConfigsByAsset, accelerationStatusesByAsset := s.loadLakehouseAssetAccelerationTableRecords(auth.CurrentTenantID, keys)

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
		tasks := buildLakehouseAssetTasks(jobsByAsset[mapKey], latestRunByJobID)
		write := writesByAsset[mapKey]
		names, taskCount := summarizeLakehouseAssetTaskNames(tasks)
		sourceName, sourceMode := summarizeLakehouseAssetSource(tasks)
		quality := deriveLakehouseAssetQuality(tasks)
		metadata := metadataByAsset[mapKey]
		latestWriteAt := lakehouseAssetLatestWriteTime(write, metadata.LatestWriteAt)
		if write.JobID != "" {
			sourceName, sourceMode = summarizeLakehouseAssetSourceForWrite(tasks, write.JobID, sourceName, sourceMode)
		}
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
		item.Acceleration = s.loadLakehouseAssetAcceleration(
			auth.CurrentTenantID,
			LakehouseAssetDetail{
				LakehouseAssetListItem: item,
				Fields:                 cloneLakehouseAssetFields(metadata.Fields),
			},
			jobsByAsset[mapKey],
			accelerationConfigsByJobID,
			accelerationStatusesByJobID,
			accelerationConfigsByAsset,
			accelerationStatusesByAsset,
			false,
		)
		item.Acceleration = lakehouseAssetAccelerationListSummary(item.Acceleration)
		item.RelatedTasks = nil
		items = append(items, item)
	}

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

func (s *LakehouseAssetService) invalidateTenantCache(tenantID string) {
	if s == nil {
		return
	}
	s.listMu.Lock()
	delete(s.listCache, tenantID)
	s.listMu.Unlock()
	s.overviewMu.Lock()
	delete(s.overviewCache, tenantID)
	s.overviewMu.Unlock()

	prefix := tenantID + ":"
	s.detailMu.Lock()
	for key := range s.detailCache {
		if strings.HasPrefix(key, prefix) {
			delete(s.detailCache, key)
		}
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
	filter.SourceMode = strings.TrimSpace(filter.SourceMode)
	filter.Partition = strings.TrimSpace(filter.Partition)
	if filter.Page < 1 {
		filter.Page = 1
	}
	if filter.PageSize < 1 {
		filter.PageSize = 20
	}
	if filter.PageSize > lakehouseAssetPrefetchPageSize {
		filter.PageSize = lakehouseAssetPrefetchPageSize
	}
	return filter
}

func lakehouseAssetRequiresSummaryFilter(filter LakehouseAssetListFilter) bool {
	return filter.Quality != "" || filter.SourceMode != "" || filter.Partition != ""
}

func lakehouseAssetMatchesSummaryFilter(item LakehouseAssetListItem, filter LakehouseAssetListFilter) bool {
	if filter.Quality != "" && item.Quality != filter.Quality {
		return false
	}
	if filter.SourceMode != "" && item.SourceModeLabel != filter.SourceMode {
		return false
	}
	switch filter.Partition {
	case "partitioned":
		if !lakehouseAssetItemHasPartition(item) {
			return false
		}
	case "unpartitioned":
		if lakehouseAssetItemHasPartition(item) {
			return false
		}
	}
	return true
}

func lakehouseAssetItemHasPartition(item LakehouseAssetListItem) bool {
	if len(item.PartitionKeys) > 0 {
		return true
	}
	value := strings.TrimSpace(strings.ToLower(item.PartitionDisplay))
	return value != "" && value != "未配置" && value != "未分区" && value != "未知" && value != "unknown"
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
		tone := lakehouseAssetTaskTone(domain.JobRunStatus(""), row.JobStatus, row.SyncMode)
		statusLabel := lakehouseAssetTaskStatusLabel(domain.JobRunStatus(""), false)
		var updatedAt *time.Time
		if ok {
			tone = lakehouseAssetTaskTone(latest.Status, row.JobStatus, row.SyncMode)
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
			SyncMode:    row.SyncMode,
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

func summarizeLakehouseAssetSourceForWrite(tasks []LakehouseAssetTask, jobID string, fallbackName string, fallbackMode string) (string, string) {
	for _, task := range tasks {
		if task.ID == jobID {
			return firstNonEmpty(task.Name, fallbackName), firstNonEmpty(task.ModeLabel, fallbackMode)
		}
	}
	return fallbackName, fallbackMode
}

func deriveLakehouseAssetQuality(tasks []LakehouseAssetTask) LakehouseAssetQuality {
	if len(tasks) == 0 {
		return LakehouseAssetQualityUnknown
	}
	for _, task := range tasks {
		if task.StatusTone == LakehouseAssetQualityHealthy {
			return LakehouseAssetQualityHealthy
		}
	}
	for _, task := range tasks {
		if task.StatusTone == LakehouseAssetQualityObserving {
			return LakehouseAssetQualityObserving
		}
	}
	for _, task := range tasks {
		if task.StatusTone == LakehouseAssetQualityError {
			return LakehouseAssetQualityError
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

func lakehouseAssetTaskTone(runStatus domain.JobRunStatus, jobStatus domain.JobStatus, syncMode domain.SyncMode) LakehouseAssetQuality {
	switch runStatus {
	case domain.JobRunStatusFailed, domain.JobRunStatusOffline, domain.JobRunStatusCanceled:
		return LakehouseAssetQualityError
	case domain.JobRunStatusRunning:
		if syncMode == domain.SyncModeCDC {
			return LakehouseAssetQualityHealthy
		}
		return LakehouseAssetQualityObserving
	case domain.JobRunStatusDeploying:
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
	var candidate *time.Time
	switch {
	case row.FinishedAt != nil:
		candidate = row.FinishedAt
	case row.StartedAt != nil:
		candidate = row.StartedAt
	case !row.TriggeredAt.IsZero():
		candidate = &row.TriggeredAt
	}
	if fallback != nil && !fallback.IsZero() && (candidate == nil || fallback.After(*candidate)) {
		return fallback
	}
	return candidate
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

type lakehouseAssetAccelerationCandidate struct {
	JobID      string
	Config     domain.JobAccelerationConfig
	Status     *domain.JobAccelerationStatus
	UpdatedAt  time.Time
	LastSyncAt *time.Time
}

func (s *LakehouseAssetService) loadLakehouseAssetAccelerationRecords(
	tenantID string,
	jobIDs []string,
) (map[string]domain.JobAccelerationConfig, map[string]domain.JobAccelerationStatus) {
	configsByJobID := make(map[string]domain.JobAccelerationConfig)
	statusesByJobID := make(map[string]domain.JobAccelerationStatus)
	jobIDs = lakehouseAssetUniqueStrings(jobIDs)
	if len(jobIDs) == 0 {
		return configsByJobID, statusesByJobID
	}

	if configs, err := s.store.ListJobAccelerationConfigs(tenantID, jobIDs); err == nil {
		for _, config := range configs {
			if strings.TrimSpace(config.JobID) == "" {
				continue
			}
			configsByJobID[config.JobID] = config
		}
	}
	if statuses, err := s.store.ListJobAccelerationStatuses(tenantID, jobIDs); err == nil {
		for _, status := range statuses {
			if strings.TrimSpace(status.JobID) == "" {
				continue
			}
			statusesByJobID[status.JobID] = status
		}
	}

	return configsByJobID, statusesByJobID
}

func (s *LakehouseAssetService) loadLakehouseAssetAccelerationTableRecords(
	tenantID string,
	keys []store.LakehouseAssetKey,
) (map[string][]domain.JobAccelerationConfig, map[string][]domain.JobAccelerationStatus) {
	configsByAsset := make(map[string][]domain.JobAccelerationConfig)
	statusesByAsset := make(map[string][]domain.JobAccelerationStatus)
	if s == nil || s.store == nil {
		return configsByAsset, statusesByAsset
	}

	tableKeys := make([]store.JobAccelerationTableKey, 0, len(keys))
	for _, key := range keys {
		tableKeys = append(tableKeys, store.JobAccelerationTableKey{
			Catalog:      key.Catalog,
			DatabaseName: key.Database,
			TableName:    key.Table,
		})
	}

	if configs, err := s.store.ListJobAccelerationConfigsByTables(tenantID, tableKeys); err == nil {
		for _, config := range configs {
			mapKey := composeLakehouseAssetMapKey(config.Catalog, config.DatabaseName, config.Table)
			configsByAsset[mapKey] = append(configsByAsset[mapKey], config)
		}
	}
	if statuses, err := s.store.ListJobAccelerationStatusesByTables(tenantID, tableKeys); err == nil {
		for _, status := range statuses {
			mapKey := composeLakehouseAssetMapKey(status.Catalog, status.DatabaseName, status.Table)
			statusesByAsset[mapKey] = append(statusesByAsset[mapKey], status)
		}
	}

	return configsByAsset, statusesByAsset
}

func (s *LakehouseAssetService) loadLakehouseAssetAcceleration(
	tenantID string,
	asset LakehouseAssetDetail,
	jobRows []store.LakehouseAssetJobRow,
	configsByJobID map[string]domain.JobAccelerationConfig,
	statusesByJobID map[string]domain.JobAccelerationStatus,
	fallbackConfigsByAsset map[string][]domain.JobAccelerationConfig,
	fallbackStatusesByAsset map[string][]domain.JobAccelerationStatus,
	allowTableFallback bool,
) *LakehouseAssetAcceleration {
	candidates := make([]lakehouseAssetAccelerationCandidate, 0, len(jobRows))
	seenJobIDs := make(map[string]struct{}, len(jobRows))
	for _, row := range jobRows {
		config, ok := configsByJobID[row.JobID]
		if !ok || !matchesLakehouseAssetAccelerationConfig(asset, config) {
			continue
		}
		candidate := lakehouseAssetAccelerationCandidate{
			JobID:     row.JobID,
			Config:    config,
			UpdatedAt: config.UpdatedAt,
		}
		if status, ok := statusesByJobID[row.JobID]; ok && matchesLakehouseAssetAccelerationStatus(asset, status) {
			statusCopy := status
			candidate.Status = &statusCopy
			candidate.LastSyncAt = lakehouseAssetAccelerationLastSyncAt(&statusCopy)
			if statusCopy.UpdatedAt.After(candidate.UpdatedAt) {
				candidate.UpdatedAt = statusCopy.UpdatedAt
			}
		}
		candidates = append(candidates, candidate)
		seenJobIDs[row.JobID] = struct{}{}
	}

	if len(candidates) == 0 {
		mapKey := composeLakehouseAssetMapKey(asset.Catalog, asset.Database, asset.Table)
		candidates = append(candidates, buildLakehouseAssetAccelerationFallbackCandidates(
			asset,
			seenJobIDs,
			fallbackConfigsByAsset[mapKey],
			fallbackStatusesByAsset[mapKey],
		)...)
	}

	if len(candidates) == 0 && allowTableFallback {
		key := lakehouseAssetAccelerationTableKey(asset)
		statuses, _ := s.store.ListJobAccelerationStatusesByTable(tenantID, key)
		configs, _ := s.store.ListJobAccelerationConfigsByTable(tenantID, key)
		candidates = append(candidates, buildLakehouseAssetAccelerationFallbackCandidates(
			asset,
			seenJobIDs,
			configs,
			statuses,
		)...)
	}

	if len(candidates) == 0 {
		return nil
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Config.Enabled != candidates[j].Config.Enabled {
			return candidates[i].Config.Enabled
		}
		if !candidates[i].UpdatedAt.Equal(candidates[j].UpdatedAt) {
			return candidates[i].UpdatedAt.After(candidates[j].UpdatedAt)
		}
		switch {
		case candidates[i].LastSyncAt == nil && candidates[j].LastSyncAt != nil:
			return false
		case candidates[i].LastSyncAt != nil && candidates[j].LastSyncAt == nil:
			return true
		case candidates[i].LastSyncAt != nil && candidates[j].LastSyncAt != nil && !candidates[i].LastSyncAt.Equal(*candidates[j].LastSyncAt):
			return candidates[i].LastSyncAt.After(*candidates[j].LastSyncAt)
		default:
			return strings.ToLower(candidates[i].JobID) < strings.ToLower(candidates[j].JobID)
		}
	})

	return s.buildLakehouseAssetAcceleration(asset, candidates[0].JobID, candidates[0].Config, candidates[0].Status)
}

func buildLakehouseAssetAccelerationFallbackCandidates(
	asset LakehouseAssetDetail,
	seenJobIDs map[string]struct{},
	configs []domain.JobAccelerationConfig,
	statuses []domain.JobAccelerationStatus,
) []lakehouseAssetAccelerationCandidate {
	if len(configs) == 0 {
		return nil
	}

	statusesByJobID := make(map[string]domain.JobAccelerationStatus, len(statuses))
	for _, status := range statuses {
		if strings.TrimSpace(status.JobID) == "" {
			continue
		}
		statusesByJobID[status.JobID] = status
	}

	candidates := make([]lakehouseAssetAccelerationCandidate, 0, len(configs))
	for _, config := range configs {
		if strings.TrimSpace(config.JobID) == "" {
			continue
		}
		if _, ok := seenJobIDs[config.JobID]; ok {
			continue
		}
		candidate := lakehouseAssetAccelerationCandidate{
			JobID:     config.JobID,
			Config:    config,
			UpdatedAt: config.UpdatedAt,
		}
		if status, ok := statusesByJobID[config.JobID]; ok && matchesLakehouseAssetAccelerationStatus(asset, status) {
			statusCopy := status
			candidate.Status = &statusCopy
			candidate.LastSyncAt = lakehouseAssetAccelerationLastSyncAt(&statusCopy)
			if statusCopy.UpdatedAt.After(candidate.UpdatedAt) {
				candidate.UpdatedAt = statusCopy.UpdatedAt
			}
		}
		candidates = append(candidates, candidate)
		seenJobIDs[config.JobID] = struct{}{}
	}
	return candidates
}

func (s *LakehouseAssetService) buildLakehouseAssetAcceleration(
	asset LakehouseAssetDetail,
	jobID string,
	config domain.JobAccelerationConfig,
	status *domain.JobAccelerationStatus,
) *LakehouseAssetAcceleration {
	serviceConfig := normalizeJobAccelerationConfig(asset, JobAccelerationConfig{
		Enabled:             config.Enabled,
		TargetSourceID:      config.TargetSourceID,
		TargetCluster:       config.TargetCluster,
		EngineMode:          JobAccelerationEngineMode(config.EngineMode),
		VersionField:        config.VersionField,
		PartitionEnabled:    config.PartitionEnabled,
		PartitionExpression: config.PartitionExpression,
		TTLDays:             config.TTLDays,
	})
	preview, _ := (&ArtifactTemplateService{cfg: s.cfg}).buildJobAccelerationPreview(asset, serviceConfig, nil)

	mode := LakehouseAssetAccelerationModeDetail
	engineStrategy := LakehouseAssetAccelerationEngineStrategyAppend
	if serviceConfig.EngineMode == JobAccelerationEngineReplacingMergeTree {
		mode = LakehouseAssetAccelerationModeLatest
		engineStrategy = LakehouseAssetAccelerationEngineStrategyLatest
	}
	lastSyncAt := lakehouseAssetAccelerationLastSyncAt(status)

	return &LakehouseAssetAcceleration{
		JobID:               strings.TrimSpace(jobID),
		Enabled:             serviceConfig.Enabled,
		Status:              lakehouseAssetAccelerationStatus(serviceConfig.Enabled, status),
		StatusLabel:         lakehouseAssetAccelerationStatusLabel(serviceConfig.Enabled, status),
		Mode:                mode,
		ModeLabel:           lakehouseAssetAccelerationModeLabel(mode),
		TargetSourceID:      serviceConfig.TargetSourceID,
		TargetCluster:       firstNonEmpty(preview.TargetCluster, serviceConfig.TargetCluster),
		TargetDatabase:      preview.TargetDatabase,
		TargetTable:         preview.TargetTable,
		BusinessTimeField:   serviceConfig.VersionField,
		EngineStrategy:      engineStrategy,
		EngineStrategyLabel: firstNonEmpty(preview.EngineLabel, lakehouseAssetAccelerationEngineStrategyLabel(engineStrategy)),
		EnginePreview:       preview.EngineExpression,
		SyncMethod:          firstNonEmpty(preview.SyncModeLabel, jobAccelerationSyncModeLabel),
		SyncIntervalValue:   0,
		SyncIntervalUnit:    "minute",
		InitialLoadValue:    0,
		InitialLoadUnit:     "day",
		HotRetentionValue:   serviceConfig.TTLDays,
		HotRetentionUnit:    "day",
		PartitionBy:         firstNonEmpty(preview.PartitionByLabel, preview.PartitionBySQL),
		OrderBy:             preview.OrderByLabel,
		TTLExpression:       preview.TTLSQL,
		LastSyncAt:          lastSyncAt,
		LastSyncDisplay:     lakehouseAssetAccelerationLastSyncDisplay(serviceConfig.Enabled, lastSyncAt),
		LagDisplay:          lakehouseAssetAccelerationLagDisplay(serviceConfig.Enabled, status),
		LastSnapshotID:      lakehouseAssetAccelerationLastSnapshotID(serviceConfig.Enabled, status),
		DDLPreview:          preview.DDL,
		RecentRuns:          buildLakehouseAssetAccelerationRuns(status),
	}
}

func lakehouseAssetAccelerationModeLabel(mode LakehouseAssetAccelerationMode) string {
	if mode == LakehouseAssetAccelerationModeLatest {
		return "最新态加速"
	}
	return "明细加速"
}

func lakehouseAssetAccelerationListSummary(acceleration *LakehouseAssetAcceleration) *LakehouseAssetAcceleration {
	if acceleration == nil {
		return nil
	}
	summary := &LakehouseAssetAcceleration{
		JobID:             acceleration.JobID,
		Enabled:           acceleration.Enabled,
		Status:            acceleration.Status,
		StatusLabel:       acceleration.StatusLabel,
		Mode:              acceleration.Mode,
		ModeLabel:         acceleration.ModeLabel,
		TargetSourceID:    acceleration.TargetSourceID,
		TargetCluster:     acceleration.TargetCluster,
		TargetDatabase:    acceleration.TargetDatabase,
		TargetTable:       acceleration.TargetTable,
		LastSyncAt:        acceleration.LastSyncAt,
		LastSyncDisplay:   acceleration.LastSyncDisplay,
		LagDisplay:        acceleration.LagDisplay,
		LastSnapshotID:    acceleration.LastSnapshotID,
		BusinessTimeField: acceleration.BusinessTimeField,
	}
	return summary
}

func lakehouseAssetAccelerationEngineStrategyLabel(value LakehouseAssetAccelerationEngineStrategy) string {
	switch value {
	case LakehouseAssetAccelerationEngineStrategyLatest:
		return "ReplacingMergeTree"
	case LakehouseAssetAccelerationEngineStrategyAppend:
		return "MergeTree"
	default:
		return "自动推荐"
	}
}

func lakehouseAssetAccelerationStatus(enabled bool, status *domain.JobAccelerationStatus) LakehouseAssetQuality {
	if enabled {
		return LakehouseAssetQualityHealthy
	}
	if status == nil {
		return LakehouseAssetQualityUnknown
	}
	switch status.State {
	case domain.JobAccelerationStateHealthy:
		return LakehouseAssetQualityHealthy
	case domain.JobAccelerationStatePending, domain.JobAccelerationStateRunning:
		return LakehouseAssetQualityObserving
	case domain.JobAccelerationStateFailed:
		return LakehouseAssetQualityError
	default:
		return LakehouseAssetQualityUnknown
	}
}

func lakehouseAssetAccelerationStatusLabel(enabled bool, status *domain.JobAccelerationStatus) string {
	if !enabled {
		return "未开启"
	}
	return "已开启"
}

func lakehouseAssetAccelerationLastSyncAt(status *domain.JobAccelerationStatus) *time.Time {
	if status == nil {
		return nil
	}
	if status.LastSyncAt != nil && !status.LastSyncAt.IsZero() {
		return status.LastSyncAt
	}
	for _, run := range status.RecentRuns {
		if run.FinishedAt != nil && !run.FinishedAt.IsZero() {
			return run.FinishedAt
		}
	}
	return nil
}

func lakehouseAssetAccelerationLastSyncDisplay(enabled bool, lastSyncAt *time.Time) string {
	if !enabled {
		return "未启用"
	}
	if lastSyncAt == nil || lastSyncAt.IsZero() {
		return "待回传"
	}
	return formatLakehouseAssetRelativeTime(lastSyncAt)
}

func lakehouseAssetAccelerationLagDisplay(enabled bool, status *domain.JobAccelerationStatus) string {
	if !enabled {
		return "未启用"
	}
	if status == nil {
		return "待回传"
	}
	if status.LagSeconds > 0 {
		return formatLakehouseAssetLagSeconds(status.LagSeconds)
	}
	switch status.State {
	case domain.JobAccelerationStateHealthy:
		return "已追平"
	case domain.JobAccelerationStateRunning:
		return "同步中"
	case domain.JobAccelerationStatePending:
		return "等待首轮同步"
	case domain.JobAccelerationStateFailed:
		return "存在失败"
	case domain.JobAccelerationStateDisabled:
		return "已禁用"
	default:
		return "待回传"
	}
}

func lakehouseAssetAccelerationLastSnapshotID(enabled bool, status *domain.JobAccelerationStatus) string {
	if !enabled {
		return "未启用"
	}
	if status == nil {
		return "待回传"
	}
	if value := strings.TrimSpace(status.LastSnapshotID); value != "" {
		return value
	}
	for _, run := range status.RecentRuns {
		if value := strings.TrimSpace(run.SnapshotID); value != "" {
			return value
		}
	}
	return "待回传"
}

func buildLakehouseAssetAccelerationRuns(status *domain.JobAccelerationStatus) []LakehouseAssetAccelerationRun {
	if status == nil || len(status.RecentRuns) == 0 {
		return nil
	}
	result := make([]LakehouseAssetAccelerationRun, 0, len(status.RecentRuns))
	for index, run := range status.RecentRuns {
		result = append(result, LakehouseAssetAccelerationRun{
			ID:          firstNonEmpty(strings.TrimSpace(run.ID), fmt.Sprintf("accel-run-%d", index+1)),
			Label:       lakehouseAssetAccelerationRunLabel(run, index),
			StatusLabel: lakehouseAssetAccelerationRunStatusLabel(run.State),
			StatusTone:  lakehouseAssetAccelerationRunTone(run.State),
			FinishedAt:  run.FinishedAt,
			RowsDisplay: lakehouseAssetAccelerationRowsDisplay(run.RowsSynced),
			LagDisplay:  lakehouseAssetAccelerationRunLagDisplay(run.LagSeconds),
			SnapshotID:  firstNonEmpty(strings.TrimSpace(run.SnapshotID), "未知"),
		})
	}
	return result
}

func lakehouseAssetAccelerationRunLabel(run domain.JobAccelerationRun, index int) string {
	if label := strings.TrimSpace(run.Label); label != "" {
		return label
	}
	if run.FinishedAt != nil && !run.FinishedAt.IsZero() {
		return run.FinishedAt.Format("01-02 15:04 同步")
	}
	return fmt.Sprintf("最近同步 %d", index+1)
}

func lakehouseAssetAccelerationRunStatusLabel(state domain.JobAccelerationState) string {
	switch state {
	case domain.JobAccelerationStatePending:
		return "pending"
	case domain.JobAccelerationStateRunning:
		return "running"
	case domain.JobAccelerationStateHealthy:
		return "healthy"
	case domain.JobAccelerationStateFailed:
		return "failed"
	case domain.JobAccelerationStateDisabled:
		return "disabled"
	default:
		return "unknown"
	}
}

func lakehouseAssetAccelerationRunTone(state domain.JobAccelerationState) LakehouseAssetQuality {
	switch state {
	case domain.JobAccelerationStateHealthy:
		return LakehouseAssetQualityHealthy
	case domain.JobAccelerationStatePending, domain.JobAccelerationStateRunning:
		return LakehouseAssetQualityObserving
	case domain.JobAccelerationStateFailed:
		return LakehouseAssetQualityError
	default:
		return LakehouseAssetQualityUnknown
	}
}

func lakehouseAssetAccelerationRowsDisplay(rowsSynced int64) string {
	if rowsSynced < 0 {
		return "未知"
	}
	return formatLakehouseAssetRowCount(&rowsSynced)
}

func lakehouseAssetAccelerationRunLagDisplay(lagSeconds int64) string {
	if lagSeconds <= 0 {
		return "未知"
	}
	return formatLakehouseAssetLagSeconds(lagSeconds)
}

func formatLakehouseAssetLagSeconds(lagSeconds int64) string {
	switch {
	case lagSeconds < 60:
		return fmt.Sprintf("%d 秒", lakehouseAssetMaxInt64(1, lagSeconds))
	case lagSeconds < 3600:
		return fmt.Sprintf("%d 分钟", lakehouseAssetMaxInt64(1, lagSeconds/60))
	case lagSeconds < 86400:
		return fmt.Sprintf("%d 小时", lakehouseAssetMaxInt64(1, lagSeconds/3600))
	default:
		return fmt.Sprintf("%d 天", lakehouseAssetMaxInt64(1, lagSeconds/86400))
	}
}

func matchesLakehouseAssetAccelerationConfig(asset LakehouseAssetDetail, config domain.JobAccelerationConfig) bool {
	key := lakehouseAssetAccelerationTableKey(asset)
	return lakehouseAssetNameEquals(firstNonEmpty(config.Catalog, jobAccelerationDefaultCatalog), key.Catalog) &&
		lakehouseAssetNameEquals(config.DatabaseName, key.DatabaseName) &&
		lakehouseAssetNameEquals(config.Table, key.TableName)
}

func matchesLakehouseAssetAccelerationStatus(asset LakehouseAssetDetail, status domain.JobAccelerationStatus) bool {
	key := lakehouseAssetAccelerationTableKey(asset)
	return lakehouseAssetNameEquals(firstNonEmpty(status.Catalog, jobAccelerationDefaultCatalog), key.Catalog) &&
		lakehouseAssetNameEquals(status.DatabaseName, key.DatabaseName) &&
		lakehouseAssetNameEquals(status.Table, key.TableName)
}

func lakehouseAssetAccelerationTableKey(asset LakehouseAssetDetail) store.JobAccelerationTableKey {
	return store.JobAccelerationTableKey{
		Catalog:      firstNonEmpty(asset.Catalog, jobAccelerationDefaultCatalog),
		DatabaseName: strings.TrimSpace(asset.Database),
		TableName:    strings.TrimSpace(asset.Table),
	}
}

func lakehouseAssetUniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; ok {
			continue
		}
		seen[trimmed] = struct{}{}
		result = append(result, trimmed)
	}
	return result
}

func lakehouseAssetNameEquals(left, right string) bool {
	return strings.EqualFold(strings.TrimSpace(left), strings.TrimSpace(right))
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
	if item.Acceleration != nil {
		copyValue := cloneLakehouseAssetAcceleration(*item.Acceleration)
		item.Acceleration = &copyValue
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

func cloneLakehouseAssetAcceleration(item LakehouseAssetAcceleration) LakehouseAssetAcceleration {
	item.RecentRuns = append([]LakehouseAssetAccelerationRun(nil), item.RecentRuns...)
	return item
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
