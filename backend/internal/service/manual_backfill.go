package service

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
	"unicode"

	"k8s.io/client-go/util/workqueue"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

func containsControlRune(value string) bool {
	for _, item := range value {
		if item == '\n' || item == '\r' || item == '\t' {
			continue
		}
		if unicode.IsControl(item) {
			return true
		}
	}
	return false
}

type ManualBackfillService struct {
	store     *store.Repository
	jobs      *JobService
	dags      *DAGService
	location  *time.Location
	startOnce sync.Once
	workers   sync.WaitGroup
	queueMu   sync.RWMutex
	dispatch  workqueue.RateLimitingInterface
	reconcile workqueue.RateLimitingInterface
}

func NewManualBackfillService(
	repository *store.Repository,
	cfg config.Config,
	jobs *JobService,
	dags *DAGService,
) (*ManualBackfillService, error) {
	locationName := strings.TrimSpace(cfg.AppTimeZone)
	if locationName == "" {
		locationName = "Asia/Shanghai"
	}
	location, err := time.LoadLocation(locationName)
	if err != nil {
		return nil, fmt.Errorf("加载补数时区 %q 失败: %w", locationName, err)
	}
	return &ManualBackfillService{
		store:    repository,
		jobs:     jobs,
		dags:     dags,
		location: location,
	}, nil
}

func (s *ManualBackfillService) Submit(
	auth AuthContext,
	input ManualBackfillSubmitInput,
) (ManualBackfillBatchView, error) {
	if s == nil || s.store == nil || s.jobs == nil || s.dags == nil {
		return ManualBackfillBatchView{}, errors.New("手动补数服务未初始化")
	}
	target, err := s.GetTarget(auth, input.TargetType, input.TargetID)
	if err != nil {
		return ManualBackfillBatchView{}, err
	}
	now := time.Now()
	values, err := expandManualBackfillValues(input, s.location, now)
	if err != nil {
		return ManualBackfillBatchView{}, err
	}
	if len(values) > manualBackfillMaxInstances {
		return ManualBackfillBatchView{}, fmt.Errorf("单次最多提交 %d 个补数实例", manualBackfillMaxInstances)
	}
	if input.Concurrency < 1 || input.Concurrency > manualBackfillMaxConcurrency {
		return ManualBackfillBatchView{}, fmt.Errorf("并发数必须在 1 到 %d 之间", manualBackfillMaxConcurrency)
	}
	if target.Type == domain.ManualBackfillTargetDAG && len(values)*target.NodeCount > manualBackfillMaxDAGExecutions {
		return ManualBackfillBatchView{}, fmt.Errorf("本次将产生 %d 次节点运行，单批次最多允许 %d 次", len(values)*target.NodeCount, manualBackfillMaxDAGExecutions)
	}
	idempotencyKey, err := normalizeManualBackfillRequestKey(input.RequestKey)
	if err != nil {
		return ManualBackfillBatchView{}, err
	}
	requestFingerprint, err := manualBackfillRequestFingerprint(input, values)
	if err != nil {
		return ManualBackfillBatchView{}, err
	}

	tenantID, scope := auth.TenantScope()
	batchID := store.NewID("mbf")
	snapshot, err := s.buildManualBackfillTargetSnapshot(auth, target)
	if err != nil {
		return ManualBackfillBatchView{}, err
	}
	instances := make([]domain.ManualBackfillInstance, 0, len(values))
	for index, value := range values {
		variables, err := buildManualBackfillRuntimeVariables(input.Granularity, value, now, s.location)
		if err != nil {
			return ManualBackfillBatchView{}, err
		}
		instanceID := store.NewID("mbfi")
		instances = append(instances, domain.ManualBackfillInstance{
			ID:               instanceID,
			BatchID:          batchID,
			TenantID:         tenantID,
			ResourceScope:    scope,
			Sequence:         index + 1,
			ExecutionKey:     "manual-backfill:" + instanceID,
			PartitionValue:   value,
			RuntimeVariables: variables,
			Status:           domain.ManualBackfillInstanceQueued,
			CreatedAt:        now,
			UpdatedAt:        now,
		})
	}

	batch := domain.ManualBackfillBatch{
		ID:                 batchID,
		TenantID:           tenantID,
		ResourceScope:      scope,
		CreatedBy:          auth.User.ID,
		SubmittedBy:        manualBackfillSubmitter(auth),
		IdempotencyKey:     idempotencyKey,
		RequestFingerprint: requestFingerprint,
		TargetType:         target.Type,
		TargetID:           target.ID,
		TargetName:         target.Name,
		TargetLabel:        target.TargetLabel,
		TargetSnapshot:     snapshot,
		PartitionVariable:  backfillTimeVariable,
		SelectionMode:      input.SelectionMode,
		Granularity:        input.Granularity,
		RangeLabel:         manualBackfillRangeLabel(input.SelectionMode, values),
		ExecutionTime:      now,
		Concurrency:        input.Concurrency,
		SharedVariables:    nil,
		InstanceCount:      len(instances),
		QueuedCount:        len(instances),
		Status:             domain.ManualBackfillBatchQueued,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	created, err := s.store.CreateManualBackfillBatch(batch, instances)
	if err != nil {
		return ManualBackfillBatchView{}, err
	}
	s.enqueueManualBackfillBatch(created.ID)
	return s.manualBackfillBatchView(created), nil
}

func (s *ManualBackfillService) ListBatches(
	auth AuthContext,
	page int,
	pageSize int,
	filter ManualBackfillListFilter,
) (ManualBackfillBatchPage, error) {
	page, pageSize = normalizeManualBackfillPage(page, pageSize)
	rows, total, err := s.store.ListManualBackfillBatches(auth.CurrentTenantID, page, pageSize, store.ManualBackfillListFilter{
		Status:     filter.Status,
		TargetType: filter.TargetType,
		Query:      filter.Query,
	})
	if err != nil {
		return ManualBackfillBatchPage{}, err
	}
	lastPage := int(math.Max(1, math.Ceil(float64(total)/float64(pageSize))))
	if page > lastPage {
		page = lastPage
		rows, total, err = s.store.ListManualBackfillBatches(auth.CurrentTenantID, page, pageSize, store.ManualBackfillListFilter{
			Status:     filter.Status,
			TargetType: filter.TargetType,
			Query:      filter.Query,
		})
		if err != nil {
			return ManualBackfillBatchPage{}, err
		}
	}
	singleInstanceBatchIDs := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.InstanceCount == 1 {
			singleInstanceBatchIDs = append(singleInstanceBatchIDs, row.ID)
		}
	}
	singlePartitionValues, err := s.store.ManualBackfillSinglePartitionValues(auth.CurrentTenantID, singleInstanceBatchIDs)
	if err != nil {
		return ManualBackfillBatchPage{}, err
	}
	items := make([]ManualBackfillBatchView, 0, len(rows))
	for _, row := range rows {
		view := s.manualBackfillBatchView(row)
		if value := strings.TrimSpace(singlePartitionValues[row.ID]); value != "" {
			view.RangeLabel = value
		}
		items = append(items, view)
	}
	return ManualBackfillBatchPage{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}

func (s *ManualBackfillService) GetBatch(auth AuthContext, id string) (ManualBackfillBatchDetail, error) {
	batch, err := s.store.GetManualBackfillBatch(auth.CurrentTenantID, strings.TrimSpace(id))
	if err != nil {
		return ManualBackfillBatchDetail{}, err
	}
	instances, err := s.store.ListManualBackfillInstances(auth.CurrentTenantID, batch.ID)
	if err != nil {
		return ManualBackfillBatchDetail{}, err
	}
	instanceViews, err := s.manualBackfillInstanceViews(auth.CurrentTenantID, batch, instances)
	if err != nil {
		return ManualBackfillBatchDetail{}, err
	}
	return ManualBackfillBatchDetail{Batch: s.manualBackfillBatchView(batch), Instances: instanceViews}, nil
}

func (s *ManualBackfillService) Cancel(auth AuthContext, id string) (ManualBackfillBatchView, error) {
	if s == nil || s.store == nil || s.jobs == nil || s.dags == nil {
		return ManualBackfillBatchView{}, errors.New("手动补数服务未初始化")
	}
	batch, instances, err := s.store.CancelManualBackfillBatch(auth.CurrentTenantID, strings.TrimSpace(id))
	if err != nil {
		return ManualBackfillBatchView{}, err
	}

	runtimeAuth := systemManualBackfillAuth(batch)
	var cleanupErr error
	for _, instance := range instances {
		if strings.TrimSpace(instance.CloneJobID) == "" && strings.TrimSpace(instance.CloneDAGID) == "" {
			continue
		}
		if err := s.cleanupManualBackfillInstance(runtimeAuth, batch, instance); err != nil {
			cleanupErr = errors.Join(cleanupErr, err)
		}
	}
	view := s.manualBackfillBatchView(batch)
	if cleanupErr != nil {
		return view, fmt.Errorf("补数批次已取消，但部分克隆资源清理失败: %w", cleanupErr)
	}
	return view, nil
}

func (s *ManualBackfillService) manualBackfillInstanceViews(
	tenantID string,
	batch domain.ManualBackfillBatch,
	instances []domain.ManualBackfillInstance,
) ([]ManualBackfillInstanceView, error) {
	jobIDSet := make(map[string]struct{})
	dagIDSet := make(map[string]struct{})
	for _, instance := range instances {
		if id := strings.TrimSpace(instance.CloneJobID); id != "" {
			jobIDSet[id] = struct{}{}
		}
		if id := strings.TrimSpace(instance.CloneDAGID); id != "" {
			dagIDSet[id] = struct{}{}
		}
	}
	jobIDs := stringSetValues(jobIDSet)
	dagIDs := stringSetValues(dagIDSet)
	jobs, err := s.store.JobSummariesByIDs(tenantID, jobIDs)
	if err != nil {
		return nil, err
	}
	jobRuns, err := s.store.LatestJobRunsByJobIDs(tenantID, jobIDs)
	if err != nil {
		return nil, err
	}
	dags, err := s.store.DAGSummariesByIDs(tenantID, dagIDs)
	if err != nil {
		return nil, err
	}
	dagRuns, err := s.store.LatestDAGRunsByDAGIDs(tenantID, dagIDs)
	if err != nil {
		return nil, err
	}

	views := make([]ManualBackfillInstanceView, 0, len(instances))
	for _, instance := range instances {
		view := ManualBackfillInstanceView{
			ID:             instance.ID,
			Sequence:       instance.Sequence,
			PartitionValue: instance.PartitionValue,
			BackfillTime:   instance.RuntimeVariables["backfill_time"],
			WindowStart:    instance.RuntimeVariables["window_start"],
			WindowEnd:      instance.RuntimeVariables["window_end"],
			Status:         instance.Status,
			Attempt:        instance.Attempt,
			ErrorSummary:   instance.ErrorSummary,
			StartedAt:      manualBackfillOptionalDisplayTime(instance.StartedAt, s.location),
			FinishedAt:     manualBackfillOptionalDisplayTime(instance.FinishedAt, s.location),
			UpdatedAt:      manualBackfillDisplayTime(instance.UpdatedAt, s.location),
		}
		if cloneJobID := strings.TrimSpace(instance.CloneJobID); cloneJobID != "" {
			related := ManualBackfillRelatedTaskView{
				Type:      domain.ManualBackfillTargetJob,
				ID:        cloneJobID,
				Name:      manualBackfillCloneName(batch.TargetName, instance.ExecutionKey),
				RunStatus: string(instance.Status),
			}
			if job, exists := jobs[cloneJobID]; exists {
				related.Name = job.Name
				related.RuntimeName = job.RuntimeName
			}
			if run, exists := jobRuns[cloneJobID]; exists {
				related.RunStatus = string(run.Status)
			}
			if instance.Status == domain.ManualBackfillInstanceCanceled {
				related.RunStatus = string(domain.ManualBackfillInstanceCanceled)
			}
			view.RelatedTask = &related
		}
		if cloneDAGID := strings.TrimSpace(instance.CloneDAGID); cloneDAGID != "" {
			related := ManualBackfillRelatedTaskView{
				Type:      domain.ManualBackfillTargetDAG,
				ID:        cloneDAGID,
				Name:      manualBackfillDAGCloneName(batch.TargetName, instance.ExecutionKey),
				RunStatus: string(instance.Status),
			}
			if workflow, exists := dags[cloneDAGID]; exists {
				related.Name = workflow.Name
			}
			if run, exists := dagRuns[cloneDAGID]; exists {
				related.RunStatus = string(run.Status)
			}
			if instance.Status == domain.ManualBackfillInstanceCanceled {
				related.RunStatus = string(domain.ManualBackfillInstanceCanceled)
			}
			view.RelatedTask = &related
		}
		views = append(views, view)
	}
	return views, nil
}

func stringSetValues(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	return result
}

func (s *ManualBackfillService) buildManualBackfillTargetSnapshot(
	auth AuthContext,
	target ManualBackfillTargetView,
) (domain.ManualBackfillTargetSnapshot, error) {
	snapshot := manualBackfillTargetSnapshot(target)
	if target.Type != domain.ManualBackfillTargetDAG {
		return snapshot, nil
	}
	workflow, err := s.dags.Get(auth, target.ID)
	if err != nil {
		return domain.ManualBackfillTargetSnapshot{}, err
	}
	return withManualBackfillDAGGraphSnapshot(snapshot, workflow), nil
}

func (s *ManualBackfillService) manualBackfillBatchView(batch domain.ManualBackfillBatch) ManualBackfillBatchView {
	return ManualBackfillBatchView{
		ID:             batch.ID,
		TargetType:     batch.TargetType,
		TargetID:       batch.TargetID,
		TargetName:     batch.TargetName,
		TargetLabel:    batch.TargetLabel,
		RangeLabel:     batch.RangeLabel,
		Granularity:    batch.Granularity,
		Concurrency:    batch.Concurrency,
		InstanceCount:  batch.InstanceCount,
		CompletedCount: batch.CompletedCount,
		QueuedCount:    batch.QueuedCount,
		SuccessCount:   batch.SuccessCount,
		FailedCount:    batch.FailedCount,
		CanceledCount:  batch.CanceledCount,
		RunningCount:   batch.RunningCount,
		Status:         batch.Status,
		SubmittedBy:    batch.SubmittedBy,
		SubmittedAt:    manualBackfillDisplayTime(batch.CreatedAt, s.location),
		StartedAt:      manualBackfillOptionalDisplayTime(batch.StartedAt, s.location),
		FinishedAt:     manualBackfillOptionalDisplayTime(batch.FinishedAt, s.location),
		ErrorSummary:   batch.ErrorSummary,
	}
}

func normalizeManualBackfillPage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}

func manualBackfillRangeLabel(mode domain.ManualBackfillSelectionMode, values []string) string {
	if len(values) == 1 {
		return values[0]
	}
	if mode == domain.ManualBackfillSelectionRange && len(values) > 0 {
		return values[0] + " 至 " + values[len(values)-1]
	}
	return fmt.Sprintf("指定 %d 个分区", len(values))
}

func manualBackfillSubmitter(auth AuthContext) string {
	if value := strings.TrimSpace(auth.User.DisplayName); value != "" {
		return value
	}
	if value := strings.TrimSpace(auth.User.Username); value != "" {
		return value
	}
	return strings.TrimSpace(auth.User.ID)
}

func normalizeManualBackfillRequestKey(value string) (string, error) {
	key := strings.TrimSpace(value)
	if key == "" {
		return "", nil
	}
	if len(key) > 128 || containsControlRune(key) {
		return "", errors.New("补数请求幂等键不合法")
	}
	return key, nil
}

func manualBackfillRequestFingerprint(
	input ManualBackfillSubmitInput,
	values []string,
) (string, error) {
	payload := struct {
		TargetType    domain.ManualBackfillTargetType    `json:"targetType"`
		TargetID      string                             `json:"targetId"`
		SelectionMode domain.ManualBackfillSelectionMode `json:"selectionMode"`
		Granularity   domain.ManualBackfillGranularity   `json:"granularity"`
		Values        []string                           `json:"values"`
		Concurrency   int                                `json:"concurrency"`
	}{
		TargetType:    input.TargetType,
		TargetID:      strings.TrimSpace(input.TargetID),
		SelectionMode: input.SelectionMode,
		Granularity:   input.Granularity,
		Values:        append([]string(nil), values...),
		Concurrency:   input.Concurrency,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:]), nil
}
