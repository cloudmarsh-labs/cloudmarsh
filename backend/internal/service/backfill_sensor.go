package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"lakehouse-platform/backend/internal/config"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

const (
	backfillSensorScanInterval   = 30 * time.Second
	backfillSensorScanBatchSize  = 50
	backfillSensorMaxBuckets     = 256
	backfillSensorDAGTriggerHead = "sensor"
	backfillSensorScanClaimTTL   = 15 * time.Minute
	backfillSensorScanRenewEvery = backfillSensorScanClaimTTL / 3
)

var (
	backfillTimeLocationMu sync.RWMutex
	backfillTimeLocation   = time.Local
)

type backfillSensorScanClaimState struct {
	mu  sync.RWMutex
	err error
}

func (s *backfillSensorScanClaimState) MarkLost(err error) {
	if s == nil || err == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err == nil {
		s.err = err
	}
}

func (s *backfillSensorScanClaimState) Held() bool {
	return s != nil && s.Err() == nil
}

func (s *backfillSensorScanClaimState) Err() error {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.err
}

type backfillSnapshotSelection struct {
	Snapshot      LakehouseSnapshot
	Snapshots     []LakehouseSnapshot
	Initial       bool
	OffsetMissing bool
	UnseenCount   int
}

type backfillBucketMatch struct {
	Bucket        string
	Snapshot      LakehouseSnapshot
	SnapshotOrder int
	Notes         []string
}

type backfillSensorScanLease struct {
	mu  sync.RWMutex
	err error
}

func (l *backfillSensorScanLease) fail(err error) {
	if l == nil || err == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.err == nil {
		l.err = err
	}
}

func (l *backfillSensorScanLease) Err() error {
	if l == nil {
		return nil
	}
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.err
}

type BackfillSensorService struct {
	store            *store.Repository
	cfg              config.Config
	jobs             *JobService
	dags             *DAGService
	scanClaims       sync.Map
	tableCacheMu     sync.Mutex
	tableListCache   backfillSensorTableCatalogCache
	tableDetailMu    sync.RWMutex
	tableDetailCache map[string]backfillSensorTableDetailCache
}

func NewBackfillSensorService(store *store.Repository, cfg config.Config) *BackfillSensorService {
	configureBackfillTimeLocation(cfg.AppTimeZone)
	return &BackfillSensorService{
		store:            store,
		cfg:              cfg,
		tableDetailCache: map[string]backfillSensorTableDetailCache{},
	}
}

func (s *BackfillSensorService) SetRuntimeServices(jobs *JobService, dags *DAGService) {
	s.jobs = jobs
	s.dags = dags
}

func (s *BackfillSensorService) StartBackgroundScan(ctx context.Context) {
	if s == nil || s.store == nil {
		return
	}
	go func() {
		ticker := time.NewTicker(backfillSensorScanInterval)
		defer ticker.Stop()

		if err := s.ScanDueSensors(ctx); err != nil {
			slog.Error("backfill sensor initial scan failed", "error", err)
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := s.ScanDueSensors(ctx); err != nil {
					slog.Error("backfill sensor background scan failed", "error", err)
				}
			}
		}
	}()
}

func (s *BackfillSensorService) ScanDueSensors(ctx context.Context) error {
	rules, err := s.store.ListActiveBackfillSensors(backfillSensorScanBatchSize)
	if err != nil {
		return err
	}
	for _, rule := range rules {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := s.scanRule(ctx, rule, false); err != nil {
			slog.Error("backfill sensor scan failed", "sensor_id", rule.ID, "error", err)
		}
	}
	return nil
}

func (s *BackfillSensorService) List(auth AuthContext, page int, pageSize int, filter BackfillSensorFilter) (BackfillSensorPage, error) {
	page, pageSize = normalizeBackfillSensorPage(page, pageSize)
	rules, total, err := s.store.ListBackfillSensors(auth.CurrentTenantID, page, pageSize, store.BackfillSensorListFilter{
		Query:  filter.Query,
		Status: filter.Status,
	})
	if err != nil {
		return BackfillSensorPage{}, err
	}
	items := make([]BackfillSensorSummaryView, 0, len(rules))
	for _, rule := range rules {
		items = append(items, mapBackfillSensorSummary(rule))
	}
	return BackfillSensorPage{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}

func (s *BackfillSensorService) Get(auth AuthContext, id string) (BackfillSensorRuleView, error) {
	rule, err := s.store.GetBackfillSensor(auth.CurrentTenantID, id)
	if err != nil {
		return BackfillSensorRuleView{}, err
	}
	return mapBackfillSensorRule(rule), nil
}

func (s *BackfillSensorService) ListTriggerTargets(
	auth AuthContext,
	triggerType domain.BackfillSensorTriggerType,
	page int,
	pageSize int,
	filter BackfillSensorTriggerTargetFilter,
) (BackfillSensorTriggerTargetPage, error) {
	page, pageSize = normalizeBackfillSensorOptionPage(page, pageSize)
	switch triggerType {
	case domain.BackfillSensorTriggerJob:
		rows, total, err := s.store.ListBackfillJobTargets(auth.CurrentTenantID, page, pageSize, strings.TrimSpace(filter.Query))
		if err != nil {
			return BackfillSensorTriggerTargetPage{}, err
		}
		return BackfillSensorTriggerTargetPage{
			Items:    mapBackfillTargets(rows),
			Total:    total,
			Page:     page,
			PageSize: pageSize,
		}, nil
	case domain.BackfillSensorTriggerDAG:
		rows, total, err := s.store.ListBackfillDAGTargets(auth.CurrentTenantID, page, pageSize, strings.TrimSpace(filter.Query))
		if err != nil {
			return BackfillSensorTriggerTargetPage{}, err
		}
		return BackfillSensorTriggerTargetPage{
			Items:    mapBackfillTargets(rows),
			Total:    total,
			Page:     page,
			PageSize: pageSize,
		}, nil
	default:
		return BackfillSensorTriggerTargetPage{}, errors.New("触发对象类型不合法")
	}
}

func (s *BackfillSensorService) Create(auth AuthContext, input BackfillSensorUpsertInput) (BackfillSensorRuleView, error) {
	rule, err := s.buildBackfillSensorRule(auth, "", input)
	if err != nil {
		return BackfillSensorRuleView{}, err
	}
	created, err := s.store.CreateBackfillSensor(rule)
	if err != nil {
		return BackfillSensorRuleView{}, err
	}
	if err := s.syncBackfillSensorSchedule(created); err != nil {
		return BackfillSensorRuleView{}, err
	}
	return mapBackfillSensorRule(created), nil
}

func (s *BackfillSensorService) Update(auth AuthContext, id string, input BackfillSensorUpsertInput) (BackfillSensorRuleView, error) {
	existing, err := s.store.GetBackfillSensor(auth.CurrentTenantID, id)
	if err != nil {
		return BackfillSensorRuleView{}, err
	}
	rule, err := s.buildBackfillSensorRule(auth, existing.ID, input)
	if err != nil {
		return BackfillSensorRuleView{}, err
	}
	rule.TenantID = existing.TenantID
	rule.ResourceScope = existing.ResourceScope
	rule.CreatedBy = existing.CreatedBy
	rule.CreatedAt = existing.CreatedAt
	rule.Status = existing.Status
	if backfillSensorRuleSemanticsChanged(existing, rule) {
		rule.Version = nextBackfillSensorRuleVersion(existing.Version)
		rule.ScanClaimToken = ""
		rule.ScanClaimUntil = nil
		resetBackfillSensorRuntimeState(&rule, "规则语义已更新，等待重新扫描")
	} else {
		rule.Version = normalizeBackfillSensorRuleVersion(existing.Version)
		rule.ScanClaimToken = existing.ScanClaimToken
		rule.ScanClaimUntil = cloneTime(existing.ScanClaimUntil)
		rule.LastScanAt = cloneTime(existing.LastScanAt)
		rule.LastEventAt = cloneTime(existing.LastEventAt)
		rule.LastResult = existing.LastResult
		rule.EventCount = existing.EventCount
	}
	if err := s.store.UpdateBackfillSensor(rule); err != nil {
		return BackfillSensorRuleView{}, err
	}
	if err := s.syncBackfillSensorSchedule(rule); err != nil {
		return BackfillSensorRuleView{}, err
	}
	return mapBackfillSensorRule(rule), nil
}

func (s *BackfillSensorService) SetStatus(auth AuthContext, id string, status domain.BackfillSensorStatus) (BackfillSensorRuleView, error) {
	if status != domain.BackfillSensorStatusActive && status != domain.BackfillSensorStatusPaused {
		return BackfillSensorRuleView{}, errors.New("感知任务状态不合法")
	}
	rule, err := s.store.GetBackfillSensor(auth.CurrentTenantID, id)
	if err != nil {
		return BackfillSensorRuleView{}, err
	}
	if status == domain.BackfillSensorStatusActive {
		if err := s.validateBackfillRuleReadiness(rule); err != nil {
			return BackfillSensorRuleView{}, err
		}
	}
	rule.Status = status
	rule.LastResult = map[domain.BackfillSensorStatus]string{
		domain.BackfillSensorStatusActive: "等待下次扫描",
		domain.BackfillSensorStatusPaused: "已暂停",
	}[status]
	rule.UpdatedAt = time.Now()
	if err := s.store.UpdateBackfillSensor(rule); err != nil {
		return BackfillSensorRuleView{}, err
	}
	if err := s.syncBackfillSensorSchedule(rule); err != nil {
		return BackfillSensorRuleView{}, err
	}
	return mapBackfillSensorRule(rule), nil
}

func (s *BackfillSensorService) Run(auth AuthContext, id string) (BackfillSensorRuleView, error) {
	return s.RunWithContext(context.Background(), auth, id)
}

func (s *BackfillSensorService) RunWithContext(ctx context.Context, auth AuthContext, id string) (BackfillSensorRuleView, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	rule, err := s.store.GetBackfillSensor(auth.CurrentTenantID, id)
	if err != nil {
		return BackfillSensorRuleView{}, err
	}
	rule.Version = normalizeBackfillSensorRuleVersion(rule.Version)
	if err := s.validateBackfillRuleReadiness(rule); err != nil {
		return BackfillSensorRuleView{}, err
	}
	updated, err := s.scanRule(ctx, rule, true)
	if err != nil {
		return BackfillSensorRuleView{}, err
	}
	return mapBackfillSensorRule(updated), nil
}

func (s *BackfillSensorService) ListEvents(auth AuthContext, id string, page int, pageSize int) (BackfillSensorEventPage, error) {
	page, pageSize = normalizeBackfillSensorEventPage(page, pageSize)
	rule, err := s.store.GetBackfillSensor(auth.CurrentTenantID, id)
	if err != nil {
		return BackfillSensorEventPage{}, err
	}
	items, total, err := s.store.ListBackfillSensorEvents(auth.CurrentTenantID, id, normalizeBackfillSensorRuleVersion(rule.Version), page, pageSize)
	if err != nil {
		return BackfillSensorEventPage{}, err
	}
	return BackfillSensorEventPage{
		Items:    mapBackfillSensorEvents(items),
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (s *BackfillSensorService) scanRule(ctx context.Context, rule domain.BackfillSensorRule, manual bool) (domain.BackfillSensorRule, error) {
	rule.Version = normalizeBackfillSensorRuleVersion(rule.Version)
	claimToken, claimed, err := s.claimBackfillSensorScan(rule, !manual)
	if err != nil {
		return domain.BackfillSensorRule{}, err
	}
	if !claimed {
		return domain.BackfillSensorRule{}, errors.New("感知任务正在扫描中，请稍后重试")
	}
	claimState := &backfillSensorScanClaimState{}
	stopRenewClaim := s.startBackfillSensorScanClaimRenewal(ctx, rule, claimToken, claimState)
	defer stopRenewClaim()
	defer s.releaseBackfillSensorScan(rule, claimToken)

	scannedAt := time.Now()
	offset, err := s.loadBackfillSensorOffset(rule, scannedAt)
	if err != nil {
		return domain.BackfillSensorRule{}, err
	}
	if err := ensureBackfillSensorClaimHeld(claimState); err != nil {
		return domain.BackfillSensorRule{}, s.failBackfillSensorScan(rule, claimToken, &offset, scannedAt, manual, err)
	}

	state, err := s.loadBackfillSensorTableState(rule)
	if err != nil {
		return domain.BackfillSensorRule{}, s.failBackfillSensorScan(rule, claimToken, &offset, scannedAt, manual, err)
	}
	if err := validateBackfillRuleReadinessWithState(rule, state); err != nil {
		return domain.BackfillSensorRule{}, s.failBackfillSensorScan(rule, claimToken, &offset, scannedAt, manual, err)
	}
	if err := ensureBackfillSensorClaimHeld(claimState); err != nil {
		return domain.BackfillSensorRule{}, s.failBackfillSensorScan(rule, claimToken, &offset, scannedAt, manual, err)
	}
	selection, ok := selectBackfillSnapshot(state.Snapshots, offset.LastSnapshotID)
	if !ok {
		offset.LastError = ""
		offset.LastScannedAt = &scannedAt
		offset.LastSuccessfulAt = &scannedAt
		if err := s.finishBackfillSensorScan(
			rule,
			claimToken,
			&offset,
			scannedAt,
			nil,
			s.manualAwareSummary(manual, "未发现新 snapshot"),
			backfillSensorStatusAfterSuccessfulScan(rule.Status),
		); err != nil {
			return domain.BackfillSensorRule{}, err
		}
		return s.store.GetBackfillSensor(rule.TenantID, rule.ID)
	}
	if selection.Initial && !manual {
		offset.LastSnapshotID = selection.Snapshot.ID
		offset.LastSnapshotAt = cloneTime(selection.Snapshot.Timestamp)
		offset.LastError = ""
		offset.LastScannedAt = &scannedAt
		offset.LastSuccessfulAt = &scannedAt
		if err := s.finishBackfillSensorScan(
			rule,
			claimToken,
			&offset,
			scannedAt,
			nil,
			s.manualAwareSummary(manual, fmt.Sprintf("首次建立 snapshot offset 基线，已记录当前最新 snapshot=%s，未触发历史补扫", selectionSnapshotID(selection.Snapshot))),
			backfillSensorStatusAfterSuccessfulScan(rule.Status),
		); err != nil {
			return domain.BackfillSensorRule{}, err
		}
		return s.store.GetBackfillSensor(rule.TenantID, rule.ID)
	}
	matches := make([]backfillBucketMatch, 0, 16)
	matchBuckets := make(map[string]int)
	allowedBucketSet := make(map[string]struct{})
	scanNotes := make([]string, 0, 4)
	snapshotsToScan := selection.Snapshots
	if len(snapshotsToScan) == 0 {
		snapshotsToScan = []LakehouseSnapshot{selection.Snapshot}
	}
	if len(snapshotsToScan) > 1 {
		scanNotes = append(scanNotes, fmt.Sprintf("按顺序扫描 %d 个未处理 snapshot", len(snapshotsToScan)))
	}
	for snapshotOrder, snapshot := range snapshotsToScan {
		if err := ensureBackfillSensorClaimHeld(claimState); err != nil {
			return domain.BackfillSensorRule{}, s.failBackfillSensorScan(rule, claimToken, &offset, scannedAt, manual, err)
		}
		if strings.TrimSpace(snapshot.ManifestList) == "" {
			err := fmt.Errorf("snapshot %s 缺少 manifest-list，无法继续扫描", selectionSnapshotID(snapshot))
			return domain.BackfillSensorRule{}, s.failBackfillSensorScan(rule, claimToken, &offset, scannedAt, manual, err)
		}

		allowedBuckets, rangeNotes, err := buildAllowedBackfillBuckets(rule, snapshot, scannedAt)
		if err != nil {
			return domain.BackfillSensorRule{}, s.failBackfillSensorScan(rule, claimToken, &offset, scannedAt, manual, err)
		}
		for _, bucket := range allowedBuckets {
			allowedBucketSet[bucket] = struct{}{}
		}

		matchedBuckets, strategyNotes, err := s.matchManifestBuckets(rule, state, snapshot, allowedBuckets)
		if err != nil {
			var skippedSnapshotErr *backfillSkippedSnapshotError
			if errors.As(err, &skippedSnapshotErr) {
				scanNotes = appendUniqueStrings(scanNotes, skippedSnapshotErr.SummaryNote())
				continue
			}
			return domain.BackfillSensorRule{}, s.failBackfillSensorScan(rule, claimToken, &offset, scannedAt, manual, err)
		}

		notes := append([]string(nil), rangeNotes...)
		notes = append(notes, strategyNotes...)
		scanNotes = appendUniqueStrings(scanNotes, notes...)
		matches = appendBackfillBucketMatches(matches, matchBuckets, snapshot, snapshotOrder, matchedBuckets, notes)
	}

	offset.LastScannedAt = &scannedAt
	offset.LastError = ""

	if len(matches) == 0 {
		if err := ensureBackfillSensorClaimHeld(claimState); err != nil {
			return domain.BackfillSensorRule{}, err
		}
		offset.LastSnapshotID = selection.Snapshot.ID
		offset.LastSnapshotAt = cloneTime(selection.Snapshot.Timestamp)
		offset.LastSuccessfulAt = &scannedAt
		summary := composeBackfillSensorScanSummary(selection, len(allowedBucketSet), 0, 0, manual, scanNotes, "未命中配置时间窗口")
		if err := s.finishBackfillSensorScan(
			rule,
			claimToken,
			&offset,
			scannedAt,
			nil,
			summary,
			backfillSensorStatusAfterSuccessfulScan(rule.Status),
		); err != nil {
			return domain.BackfillSensorRule{}, err
		}
		return s.store.GetBackfillSensor(rule.TenantID, rule.ID)
	}

	failedCount := 0
	freshPendingCount := 0
	var eventAt *time.Time
	sortedMatches := sortBackfillBucketMatches(matches)
	for _, match := range sortedMatches {
		if err := ensureBackfillSensorClaimHeld(claimState); err != nil {
			return domain.BackfillSensorRule{}, s.failBackfillSensorScan(rule, claimToken, &offset, scannedAt, manual, err)
		}
		existingEvent, err := s.loadRecordedBackfillSensorEvent(rule, match.Snapshot, match.Bucket)
		if err != nil {
			return domain.BackfillSensorRule{}, s.failBackfillSensorScan(rule, claimToken, &offset, scannedAt, manual, err)
		}
		if existingEvent != nil && !shouldRetryBackfillSensorEvent(*existingEvent, scannedAt) {
			if existingEvent.Status == domain.BackfillSensorEventStatusPending {
				freshPendingCount++
			}
			continue
		}
		pendingEvent := s.buildPendingBackfillBucketEvent(rule, match.Snapshot, match.Bucket, match.Notes)
		eventAt = &pendingEvent.HappenedAt
		if existingEvent != nil {
			if err := s.store.RetryBackfillSensorPendingEvent(rule.TenantID, rule, claimToken, *existingEvent, pendingEvent); err != nil {
				return domain.BackfillSensorRule{}, normalizeBackfillSensorClaimError(err)
			}
		} else {
			if err := s.store.RecordBackfillSensorPendingEvent(rule.TenantID, rule, claimToken, pendingEvent); err != nil {
				return domain.BackfillSensorRule{}, normalizeBackfillSensorClaimError(err)
			}
			existingEvent = &pendingEvent
		}
		if err := ensureBackfillSensorClaimHeld(claimState); err != nil {
			return domain.BackfillSensorRule{}, s.failBackfillSensorScan(rule, claimToken, &offset, scannedAt, manual, err)
		}
		event, run, triggerErr := s.triggerBackfillBucket(rule, match.Snapshot, match.Bucket, match.Notes, backfillSensorLatestTime(match.Snapshot, scannedAt))
		if triggerErr != nil {
			failedCount++
		} else if event.Status == domain.BackfillSensorEventStatusPending {
			freshPendingCount++
		}
		eventAt = &event.HappenedAt
		if err := s.store.RetryBackfillSensorTriggerOutcome(rule.TenantID, rule, claimToken, *existingEvent, event, run, nil); err != nil {
			return domain.BackfillSensorRule{}, normalizeBackfillSensorClaimError(err)
		}
	}
	offset.LastSuccessfulAt = &scannedAt
	if shouldAdvanceBackfillSensorOffset(failedCount, freshPendingCount, claimState.Held()) {
		offset.LastSnapshotID = selection.Snapshot.ID
		offset.LastSnapshotAt = cloneTime(selection.Snapshot.Timestamp)
	}
	if failedCount > 0 {
		offset.LastError = fmt.Sprintf("%d/%d 个时间窗口触发失败", failedCount, len(sortedMatches))
	} else if freshPendingCount > 0 {
		offset.LastError = fmt.Sprintf("%d/%d 个时间窗口仍在等待触发执行结果回写", freshPendingCount, len(sortedMatches))
	}
	if err := ensureBackfillSensorClaimHeld(claimState); err != nil {
		return domain.BackfillSensorRule{}, s.failBackfillSensorScan(rule, claimToken, &offset, scannedAt, manual, err)
	}
	summaryExtra := ""
	if freshPendingCount > 0 {
		summaryExtra = fmt.Sprintf("%d/%d 个时间窗口仍在等待触发执行结果回写，暂不推进 snapshot offset", freshPendingCount, len(sortedMatches))
	}
	summary := composeBackfillSensorScanSummary(selection, len(allowedBucketSet), len(sortedMatches), failedCount, manual, scanNotes, summaryExtra)
	status := backfillSensorStatusAfterSuccessfulScan(rule.Status)
	if failedCount > 0 {
		status = backfillSensorStatusAfterFailedScan(rule.Status)
	}
	if err := s.finishBackfillSensorScan(
		rule,
		claimToken,
		&offset,
		scannedAt,
		eventAt,
		summary,
		status,
	); err != nil {
		return domain.BackfillSensorRule{}, err
	}
	return s.store.GetBackfillSensor(rule.TenantID, rule.ID)
}

func (s *BackfillSensorService) finishBackfillSensorScan(
	rule domain.BackfillSensorRule,
	claimToken string,
	offset *domain.BackfillSensorOffset,
	scannedAt time.Time,
	eventAt *time.Time,
	summary string,
	status *domain.BackfillSensorStatus,
) error {
	if offset != nil {
		if offset.CreatedAt.IsZero() {
			offset.CreatedAt = scannedAt
		}
		offset.UpdatedAt = scannedAt
		offset.LastScannedAt = &scannedAt
	}
	return normalizeBackfillSensorClaimTouchResult(
		s.store.TouchBackfillSensorScan(
			rule.TenantID,
			rule.ID,
			claimToken,
			normalizeBackfillSensorRuleVersion(rule.Version),
			scannedAt,
			summary,
			eventAt,
			status,
			offset,
		),
	)
}

func (s *BackfillSensorService) failBackfillSensorScan(
	rule domain.BackfillSensorRule,
	claimToken string,
	offset *domain.BackfillSensorOffset,
	scannedAt time.Time,
	manual bool,
	cause error,
) error {
	if cause == nil {
		return nil
	}
	if offset != nil {
		offset.LastError = cause.Error()
	}
	summary := s.manualAwareSummary(manual, "扫描失败: "+cause.Error())
	if err := s.finishBackfillSensorScan(
		rule,
		claimToken,
		offset,
		scannedAt,
		nil,
		summary,
		backfillSensorStatusAfterFailedScan(rule.Status),
	); err != nil {
		return err
	}
	return cause
}

func (s *BackfillSensorService) triggerBackfillBucket(rule domain.BackfillSensorRule, snapshot LakehouseSnapshot, bucket string, notes []string, latestTime time.Time) (domain.BackfillSensorEvent, domain.BackfillSensorTriggerRun, error) {
	now := time.Now()
	auth := systemBackfillSensorAuth(rule)
	variables, variableErr := buildBackfillSensorRuntimeVariables(rule, bucket, latestTime, now)
	externalRunID := ""
	triggerSummary := ""
	var triggerErr error

	if variableErr != nil {
		triggerErr = variableErr
	} else {
		switch rule.TriggerType {
		case domain.BackfillSensorTriggerJob:
			if s.jobs == nil {
				triggerErr = errors.New("JobService 未初始化")
			} else {
				release, err := s.jobs.ReleaseSyncWithVariables(auth, rule.TriggerTargetID, variables)
				if err != nil {
					triggerErr = err
				} else {
					externalRunID = release.ID
					triggerSummary = fmt.Sprintf("已触发任务发布 %s", release.ID)
				}
			}
		case domain.BackfillSensorTriggerDAG:
			if s.dags == nil {
				triggerErr = errors.New("DAGService 未初始化")
			} else {
				run, err := s.dags.RunOnceSyncWithVariables(auth, rule.TriggerTargetID, backfillSensorDAGTriggerKey(rule.ID, bucket), variables)
				if err != nil {
					triggerErr = err
				} else {
					externalRunID = run.ID
					triggerSummary = fmt.Sprintf("已触发 DAG 运行 %s", run.ID)
				}
			}
		default:
			triggerErr = fmt.Errorf("不支持的触发对象类型 %s", rule.TriggerType)
		}
	}

	runStatus := domain.BackfillSensorTriggerRunStatusSuccess
	eventStatus := domain.BackfillSensorEventStatusTriggered
	if triggerErr != nil {
		runStatus = domain.BackfillSensorTriggerRunStatusFailed
		eventStatus = domain.BackfillSensorEventStatusFailed
		triggerSummary = triggerErr.Error()
	}

	run := domain.BackfillSensorTriggerRun{
		ID:                store.NewID("bstrun"),
		SensorID:          rule.ID,
		RuleVersion:       normalizeBackfillSensorRuleVersion(rule.Version),
		TenantID:          rule.TenantID,
		ResourceScope:     rule.ResourceScope,
		TriggerType:       rule.TriggerType,
		TriggerTargetID:   rule.TriggerTargetID,
		TriggerTargetName: rule.TriggerTargetName,
		ExternalRunID:     externalRunID,
		Status:            runStatus,
		Summary:           triggerSummary,
		TriggeredAt:       now,
		FinishedAt:        &now,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	event := domain.BackfillSensorEvent{
		ID:                store.NewID("bsevt"),
		SensorID:          rule.ID,
		RuleVersion:       normalizeBackfillSensorRuleVersion(rule.Version),
		TenantID:          rule.TenantID,
		ResourceScope:     rule.ResourceScope,
		Catalog:           rule.Catalog,
		DatabaseName:      rule.DatabaseName,
		Table:             rule.Table,
		TimeField:         rule.TimeField,
		Granularity:       rule.Granularity,
		TimeBucketValue:   bucket,
		SnapshotID:        selectionSnapshotID(snapshot),
		Operation:         strings.TrimSpace(snapshot.Operation),
		TriggerType:       rule.TriggerType,
		TriggerTargetID:   rule.TriggerTargetID,
		TriggerTargetName: rule.TriggerTargetName,
		Status:            eventStatus,
		RunID:             run.ID,
		Summary:           composeBackfillSensorEventSummary(rule, snapshot, bucket, triggerSummary, notes, triggerErr == nil),
		RuntimeVariables:  normalizeRuntimeVariables(variables),
		HappenedAt:        now,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	return event, run, triggerErr
}

func backfillSensorLatestTime(snapshot LakehouseSnapshot, fallback time.Time) time.Time {
	if snapshot.Timestamp != nil && !snapshot.Timestamp.IsZero() {
		return *snapshot.Timestamp
	}
	return fallback
}

func buildBackfillSensorRuntimeVariables(rule domain.BackfillSensorRule, bucket string, latestTime time.Time, executionTime time.Time) (map[string]string, error) {
	return buildCanonicalBackfillRuntimeVariables(rule.Granularity, bucket, latestTime, executionTime)
}

func formatBackfillRuntimeTime(value time.Time) string {
	return value.In(currentBackfillTimeLocation()).Format("2006-01-02 15:04:05")
}

func (s *BackfillSensorService) loadBackfillSensorOffset(rule domain.BackfillSensorRule, now time.Time) (domain.BackfillSensorOffset, error) {
	offset, err := s.store.GetBackfillSensorOffset(rule.TenantID, rule.ID)
	if err == nil {
		offset.RuleVersion = normalizeBackfillSensorRuleVersion(offset.RuleVersion)
		if offset.RuleVersion == normalizeBackfillSensorRuleVersion(rule.Version) {
			return offset, nil
		}
		return domain.BackfillSensorOffset{
			SensorID:      rule.ID,
			RuleVersion:   normalizeBackfillSensorRuleVersion(rule.Version),
			TenantID:      rule.TenantID,
			ResourceScope: rule.ResourceScope,
			Catalog:       rule.Catalog,
			DatabaseName:  rule.DatabaseName,
			Table:         rule.Table,
			CreatedAt:     now,
			UpdatedAt:     now,
		}, nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "not found") {
		return domain.BackfillSensorOffset{
			SensorID:      rule.ID,
			RuleVersion:   normalizeBackfillSensorRuleVersion(rule.Version),
			TenantID:      rule.TenantID,
			ResourceScope: rule.ResourceScope,
			Catalog:       rule.Catalog,
			DatabaseName:  rule.DatabaseName,
			Table:         rule.Table,
			CreatedAt:     now,
			UpdatedAt:     now,
		}, nil
	}
	return domain.BackfillSensorOffset{}, err
}

func (s *BackfillSensorService) loadRecordedBackfillSensorEvent(rule domain.BackfillSensorRule, snapshot LakehouseSnapshot, bucket string) (*domain.BackfillSensorEvent, error) {
	event, err := s.store.GetBackfillSensorEventByKey(rule.TenantID, rule.ID, normalizeBackfillSensorRuleVersion(rule.Version), selectionSnapshotID(snapshot), bucket)
	if err == nil {
		return &event, nil
	}
	if strings.Contains(strings.ToLower(err.Error()), "not found") {
		return nil, nil
	}
	return nil, err
}

func (s *BackfillSensorService) validateBackfillRuleReadiness(rule domain.BackfillSensorRule) error {
	state, err := s.loadBackfillSensorTableState(rule)
	if err != nil {
		return err
	}
	return validateBackfillRuleReadinessWithState(rule, state)
}

func validateBackfillRuleReadinessWithState(rule domain.BackfillSensorRule, state backfillSensorTableState) error {
	if rule.Strategy != domain.BackfillSensorStrategyDataFiles {
		return nil
	}
	if !backfillDataFileStrategySupported(state) {
		return fmt.Errorf(
			"当前表默认数据文件格式为 %s，暂不支持按 data file 精确读取业务时间字段，请改用时间分区键字段或使用 Parquet 表",
			backfillConfiguredDataFileFormat(state),
		)
	}
	return nil
}

func backfillConfiguredDataFileFormat(state backfillSensorTableState) string {
	format := strings.TrimSpace(state.DefaultDataFileFormat)
	if format == "" {
		return "PARQUET"
	}
	return format
}

func backfillDataFileStrategySupported(state backfillSensorTableState) bool {
	return backfillConfiguredDataFileFormat(state) == "PARQUET"
}

func (s *BackfillSensorService) claimBackfillSensorScan(rule domain.BackfillSensorRule, requireDue bool) (string, bool, error) {
	sensorID := strings.TrimSpace(rule.ID)
	token := store.NewID("bfscan")
	_, loaded := s.scanClaims.LoadOrStore(sensorID, token)
	if loaded {
		return "", false, nil
	}
	if s.store == nil {
		return token, true, nil
	}
	now := time.Now()
	claimed, err := s.store.ClaimBackfillSensorScan(
		rule.TenantID,
		sensorID,
		token,
		now,
		now.Add(backfillSensorScanClaimTTL),
		requireDue,
	)
	if err != nil {
		s.scanClaims.Delete(sensorID)
		return "", false, err
	}
	if !claimed {
		s.scanClaims.Delete(sensorID)
	}
	return token, claimed, nil
}

func (s *BackfillSensorService) releaseBackfillSensorScan(rule domain.BackfillSensorRule, token string) {
	sensorID := strings.TrimSpace(rule.ID)
	if s.store != nil {
		if err := s.store.ReleaseBackfillSensorScan(rule.TenantID, sensorID, token); err != nil {
			slog.Error("backfill sensor advisory unlock failed", "sensor_id", sensorID, "error", err)
		}
	}
	s.scanClaims.Delete(sensorID)
}

func (s *BackfillSensorService) startBackfillSensorScanClaimRenewal(
	ctx context.Context,
	rule domain.BackfillSensorRule,
	token string,
	claimState *backfillSensorScanClaimState,
) func() {
	if s.store == nil {
		return func() {}
	}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(backfillSensorScanRenewEvery)
		defer ticker.Stop()
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case <-stop:
				return
			case <-ticker.C:
				held, err := s.store.RenewBackfillSensorScan(rule.TenantID, rule.ID, token, time.Now().Add(backfillSensorScanClaimTTL))
				if err != nil {
					claimState.MarkLost(normalizeBackfillSensorClaimError(err))
					if errors.Is(err, store.ErrBackfillSensorClaimLost) {
						s.scanClaims.Delete(strings.TrimSpace(rule.ID))
						slog.Error("backfill sensor claim lost during renewal", "sensor_id", rule.ID, "error", err)
					} else {
						slog.Error("backfill sensor claim renew failed", "sensor_id", rule.ID, "error", err)
					}
					return
				}
				if !held {
					err = normalizeBackfillSensorClaimError(store.ErrBackfillSensorClaimLost)
					claimState.MarkLost(err)
					s.scanClaims.Delete(strings.TrimSpace(rule.ID))
					slog.Error("backfill sensor claim lost during renewal", "sensor_id", rule.ID, "error", err)
					return
				}
			}
		}
	}()
	return func() {
		close(stop)
		<-done
	}
}

func ensureBackfillSensorClaimHeld(claimState *backfillSensorScanClaimState) error {
	if claimState == nil || claimState.Held() {
		return nil
	}
	return claimState.Err()
}

func shouldAdvanceBackfillSensorOffset(failedCount int, freshPendingCount int, claimHeld bool) bool {
	return failedCount == 0 && freshPendingCount == 0 && claimHeld
}

func normalizeBackfillSensorClaimError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, store.ErrBackfillSensorClaimLost) {
		return fmt.Errorf("感知任务扫描 claim 已失效，请等待下一轮重试: %w", err)
	}
	return err
}

func normalizeBackfillSensorClaimTouchResult(held bool, err error) error {
	if err != nil {
		return err
	}
	if held {
		return nil
	}
	return normalizeBackfillSensorClaimError(store.ErrBackfillSensorClaimLost)
}

func backfillSensorStatusAfterSuccessfulScan(current domain.BackfillSensorStatus) *domain.BackfillSensorStatus {
	if current != domain.BackfillSensorStatusError {
		return nil
	}
	return backfillSensorStatusPointer(domain.BackfillSensorStatusActive)
}

func backfillSensorStatusAfterFailedScan(current domain.BackfillSensorStatus) *domain.BackfillSensorStatus {
	switch current {
	case domain.BackfillSensorStatusActive, domain.BackfillSensorStatusError:
		return backfillSensorStatusPointer(domain.BackfillSensorStatusError)
	default:
		return nil
	}
}

func backfillSensorStatusPointer(status domain.BackfillSensorStatus) *domain.BackfillSensorStatus {
	value := status
	return &value
}

func (s *BackfillSensorService) manualAwareSummary(manual bool, summary string) string {
	if !manual {
		return strings.TrimSpace(summary)
	}
	return "手动扫描完成，" + strings.TrimSpace(summary)
}

func selectBackfillSnapshot(snapshots []LakehouseSnapshot, lastSnapshotID string) (backfillSnapshotSelection, bool) {
	if len(snapshots) == 0 {
		return backfillSnapshotSelection{}, false
	}
	lastSnapshotID = strings.TrimSpace(lastSnapshotID)
	latest := snapshots[len(snapshots)-1]
	if lastSnapshotID == "" {
		return backfillSnapshotSelection{
			Snapshot:    latest,
			Snapshots:   append([]LakehouseSnapshot(nil), snapshots...),
			Initial:     true,
			UnseenCount: len(snapshots),
		}, true
	}
	for index, snapshot := range snapshots {
		if snapshot.ID != lastSnapshotID {
			continue
		}
		if index == len(snapshots)-1 {
			return backfillSnapshotSelection{}, false
		}
		return backfillSnapshotSelection{
			Snapshot:    latest,
			Snapshots:   append([]LakehouseSnapshot(nil), snapshots[index+1:]...),
			UnseenCount: len(snapshots) - index - 1,
		}, true
	}
	return backfillSnapshotSelection{
		Snapshot:      latest,
		Snapshots:     append([]LakehouseSnapshot(nil), snapshots...),
		OffsetMissing: true,
		UnseenCount:   len(snapshots),
	}, true
}

func buildAllowedBackfillBuckets(rule domain.BackfillSensorRule, snapshot LakehouseSnapshot, scannedAt time.Time) ([]string, []string, error) {
	notes := make([]string, 0, 2)
	switch rule.RangeType {
	case domain.BackfillSensorRangeRecentWindows:
		if rule.RecentWindowCount > backfillSensorMaxBuckets {
			return nil, nil, fmt.Errorf("最近时间窗口数量不能超过 %d", backfillSensorMaxBuckets)
		}
		count := rule.RecentWindowCount
		if count <= 0 {
			count = 3
		}
		base := shiftBackfillTime(
			truncateBackfillTime(rule.Granularity, scannedAt.In(currentBackfillTimeLocation())),
			rule.Granularity,
			-1,
		)
		buckets := make([]string, 0, count)
		for step := count - 1; step >= 0; step-- {
			buckets = append(buckets, formatBackfillBucket(rule.Granularity, shiftBackfillTime(base, rule.Granularity, -step)))
		}
		return buckets, notes, nil
	case domain.BackfillSensorRangeSpecificTimes:
		return uniqueSortedBuckets(rule.SpecificTimeValues), notes, nil
	case domain.BackfillSensorRangeTimeRange:
		start, err := parseBackfillBucket(rule.TimeRangeStart, rule.Granularity)
		if err != nil {
			return nil, nil, err
		}
		end, err := parseBackfillBucket(rule.TimeRangeEnd, rule.Granularity)
		if err != nil {
			return nil, nil, err
		}
		if end.Before(start) {
			return nil, nil, errors.New("业务时间范围结束值不能早于开始值")
		}
		buckets := make([]string, 0, 16)
		for cursor := start; !cursor.After(end); cursor = shiftBackfillTime(cursor, rule.Granularity, 1) {
			buckets = append(buckets, formatBackfillBucket(rule.Granularity, cursor))
			if len(buckets) > backfillSensorMaxBuckets {
				return nil, nil, fmt.Errorf("时间窗口数量不能超过 %d", backfillSensorMaxBuckets)
			}
		}
		return buckets, notes, nil
	default:
		return nil, nil, errors.New("感知范围类型不合法")
	}
}

func composeBackfillSensorScanSummary(selection backfillSnapshotSelection, allowedCount int, matchedCount int, failedCount int, manual bool, notes []string, extra string) string {
	parts := make([]string, 0, 8)
	if manual {
		parts = append(parts, "手动扫描完成")
	} else {
		parts = append(parts, "扫描完成")
	}
	switch {
	case selection.Initial:
		parts = append(parts, fmt.Sprintf("首次建立 snapshot offset，扫描当前保留的 %d 个 snapshot", selection.UnseenCount))
	case selection.OffsetMissing:
		parts = append(parts, fmt.Sprintf("历史 offset 已失效，改为扫描当前保留的 %d 个 snapshot", selection.UnseenCount))
	case selection.UnseenCount > 1:
		parts = append(parts, fmt.Sprintf("合并 %d 个新 snapshot", selection.UnseenCount))
	default:
		parts = append(parts, "发现 1 个新 snapshot")
	}
	parts = append(parts, fmt.Sprintf("snapshot=%s", selectionSnapshotID(selection.Snapshot)))
	parts = append(parts, fmt.Sprintf("候选窗口=%d", allowedCount))
	if matchedCount > 0 {
		parts = append(parts, fmt.Sprintf("命中窗口=%d", matchedCount))
	}
	if failedCount > 0 {
		parts = append(parts, fmt.Sprintf("触发失败=%d", failedCount))
	}
	if strings.TrimSpace(extra) != "" {
		parts = append(parts, strings.TrimSpace(extra))
	}
	if len(notes) > 0 {
		parts = append(parts, strings.Join(notes, "；"))
	}
	return strings.Join(parts, "，")
}

func composeBackfillSensorEventSummary(rule domain.BackfillSensorRule, snapshot LakehouseSnapshot, bucket string, triggerSummary string, notes []string, success bool) string {
	parts := []string{
		fmt.Sprintf("snapshot=%s", selectionSnapshotID(snapshot)),
		fmt.Sprintf("bucket=%s", bucket),
	}
	if success {
		parts = append(parts, fmt.Sprintf("已触发%s“%s”", backfillTriggerTargetLabel(rule.TriggerType), rule.TriggerTargetName))
	} else {
		parts = append(parts, fmt.Sprintf("触发%s“%s”失败", backfillTriggerTargetLabel(rule.TriggerType), rule.TriggerTargetName))
	}
	if strings.TrimSpace(triggerSummary) != "" {
		parts = append(parts, strings.TrimSpace(triggerSummary))
	}
	if len(notes) > 0 {
		parts = append(parts, strings.Join(notes, "；"))
	}
	return strings.Join(parts, "，")
}

func backfillTriggerTargetLabel(triggerType domain.BackfillSensorTriggerType) string {
	switch triggerType {
	case domain.BackfillSensorTriggerJob:
		return "任务"
	case domain.BackfillSensorTriggerDAG:
		return "DAG"
	default:
		return "对象"
	}
}

func backfillSensorDAGTriggerKey(sensorID, bucket string) string {
	value := strings.NewReplacer(" ", "_", ":", "_", "/", "_").Replace(strings.TrimSpace(bucket))
	if value == "" {
		value = "latest"
	}
	return backfillSensorDAGTriggerHead + ":" + sensorID + ":" + value
}

func systemBackfillSensorAuth(rule domain.BackfillSensorRule) AuthContext {
	return AuthContext{
		User: AuthUser{
			ID:          "system:backfill-sensor",
			Username:    "backfill-sensor",
			DisplayName: "Backfill Sensor",
		},
		GlobalRole:        domain.GlobalRoleSuperAdmin,
		CurrentTenantID:   valueOrDefault(strings.TrimSpace(rule.TenantID), domain.PlatformTenantID),
		CurrentTenantRole: domain.TenantRoleAdmin,
	}
}

func selectionSnapshotID(snapshot LakehouseSnapshot) string {
	return valueOrDefault(strings.TrimSpace(snapshot.ID), "latest")
}

func cloneTime(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	cloned := *value
	return &cloned
}

func configureBackfillTimeLocation(zone string) {
	zone = strings.TrimSpace(zone)
	if zone == "" {
		return
	}
	location, err := time.LoadLocation(zone)
	if err != nil {
		slog.Warn("backfill sensor timezone is invalid, fallback to local", "timezone", zone, "error", err)
		return
	}
	backfillTimeLocationMu.Lock()
	backfillTimeLocation = location
	backfillTimeLocationMu.Unlock()
}

func currentBackfillTimeLocation() *time.Location {
	backfillTimeLocationMu.RLock()
	defer backfillTimeLocationMu.RUnlock()
	return backfillTimeLocation
}

func (s *BackfillSensorService) buildBackfillSensorRule(auth AuthContext, existingID string, input BackfillSensorUpsertInput) (domain.BackfillSensorRule, error) {
	input = normalizeBackfillSensorInput(input)
	if strings.TrimSpace(input.Name) == "" {
		return domain.BackfillSensorRule{}, errors.New("请填写感知任务名称")
	}
	if input.TableID == "" {
		return domain.BackfillSensorRule{}, errors.New("请选择湖仓表")
	}
	var err error
	if input, err = canonicalizeBackfillRangeInput(input); err != nil {
		return domain.BackfillSensorRule{}, err
	}
	tableDetail, err := s.GetTableDetail(auth, input.TableID)
	if err != nil {
		return domain.BackfillSensorRule{}, err
	}
	fieldOption, err := validateBackfillTimeField(tableDetail, input.TimeField, input.Granularity)
	if err != nil {
		return domain.BackfillSensorRule{}, err
	}
	triggerTargetName, err := s.resolveTriggerTargetName(auth, input.TriggerType, input.TriggerTargetID)
	if err != nil {
		return domain.BackfillSensorRule{}, err
	}
	strategy := resolveBackfillSensorStrategy(fieldOption, input.Granularity)
	now := time.Now()
	tenantID, scope := auth.TenantScope()
	ruleID := existingID
	if strings.TrimSpace(ruleID) == "" {
		ruleID = store.NewID("bfs")
	}
	rule := domain.BackfillSensorRule{
		ID:                  ruleID,
		TenantID:            tenantID,
		ResourceScope:       scope,
		CreatedBy:           auth.User.ID,
		Version:             1,
		Name:                input.Name,
		Catalog:             tableDetail.Catalog,
		DatabaseName:        tableDetail.Database,
		Table:               tableDetail.Table,
		TimeField:           fieldOption.Name,
		Granularity:         input.Granularity,
		Strategy:            strategy,
		IsTimePartitionKey:  fieldOption.IsPartitionKey,
		PartitionTransform:  fieldOption.PartitionTransform,
		RangeType:           input.RangeType,
		RecentWindowCount:   input.RecentWindowCount,
		SpecificTimeValues:  input.SpecificTimeValues,
		TimeRangeStart:      input.TimeRangeStart,
		TimeRangeEnd:        input.TimeRangeEnd,
		TriggerType:         input.TriggerType,
		TriggerTargetID:     input.TriggerTargetID,
		TriggerTargetName:   triggerTargetName,
		Status:              domain.BackfillSensorStatusPaused,
		LastResult:          "草稿已保存",
		ScanIntervalValue:   input.ScanIntervalValue,
		ScanIntervalUnit:    input.ScanIntervalUnit,
		ScanIntervalSeconds: input.ScanIntervalSeconds,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	if strategy == domain.BackfillSensorStrategyDataFiles {
		state, err := s.loadBackfillSensorTableState(rule)
		if err != nil {
			return domain.BackfillSensorRule{}, err
		}
		if err := validateBackfillRuleReadinessWithState(rule, state); err != nil {
			return domain.BackfillSensorRule{}, err
		}
	}
	return rule, nil
}

func (s *BackfillSensorService) resolveTriggerTargetName(auth AuthContext, triggerType domain.BackfillSensorTriggerType, targetID string) (string, error) {
	targetID = strings.TrimSpace(targetID)
	if targetID == "" {
		return "", errors.New("请选择触发对象")
	}
	switch triggerType {
	case domain.BackfillSensorTriggerJob:
		job, err := s.store.GetJob(auth.CurrentTenantID, targetID)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "not found") {
				return "", errors.New("触发对象不存在或当前租户不可用")
			}
			return "", err
		}
		if err := validateManualBackfillJob(job); err != nil {
			return "", err
		}
		return job.Name, nil
	case domain.BackfillSensorTriggerDAG:
		if s.dags == nil {
			return "", errors.New("DAG 服务未初始化")
		}
		dag, err := s.dags.Get(auth, targetID)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "not found") {
				return "", errors.New("触发对象不存在或当前租户不可用")
			}
			return "", err
		}
		if err := validateManualBackfillDAG(dag); err != nil {
			return "", err
		}
		return dag.Name, nil
	default:
		return "", errors.New("触发对象类型不合法")
	}
}
