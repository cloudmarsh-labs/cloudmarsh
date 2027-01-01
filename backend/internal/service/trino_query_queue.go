package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"lakehouse-platform/backend/internal/config"
)

var (
	ErrTrinoQueryQueueInvalid        = errors.New("查询队列参数无效")
	ErrTrinoQueryQueueNotFound       = errors.New("查询队列记录不存在")
	ErrTrinoQueryQueueForbidden      = errors.New("无权访问其他用户的查询结果")
	ErrTrinoQueryQueueNotFinished    = errors.New("查询尚未完成")
	ErrTrinoQueryQueueFailed         = errors.New("查询执行失败")
	ErrTrinoQueryQueueTerminal       = errors.New("查询已经结束")
	ErrTrinoQueryQueueUnavailable    = errors.New("查询队列尚未初始化")
	ErrTrinoQueryResourceUnavailable = errors.New("所选查询资源分组不可用")
)

type TrinoQuerySubmitInput struct {
	SQL      string `json:"sql"`
	Catalog  string `json:"catalog,omitempty"`
	Schema   string `json:"schema,omitempty"`
	GroupID  string `json:"groupId"`
	Priority string `json:"priority"`
}

type TrinoQueryResourceGroup struct {
	ID                   string   `json:"id"`
	Name                 string   `json:"name"`
	Description          string   `json:"description"`
	Available            bool     `json:"available"`
	Waiting              int      `json:"waiting"`
	Running              int      `json:"running"`
	Concurrency          int      `json:"concurrency"`
	EstimatedWaitSeconds int      `json:"estimatedWaitSeconds"`
	MaxRuntimeSeconds    int      `json:"maxRuntimeSeconds"`
	CPUCores             int      `json:"cpuCores"`
	MemoryGB             int      `json:"memoryGb"`
	Tags                 []string `json:"tags"`
}

type TrinoQueryResourceStats struct {
	Waiting        int     `json:"waiting"`
	Running        int     `json:"running"`
	SuccessToday   int     `json:"successToday"`
	P95WaitSeconds float64 `json:"p95WaitSeconds"`
}

type TrinoQueryResourceSummary struct {
	Groups      []TrinoQueryResourceGroup `json:"groups"`
	Stats       TrinoQueryResourceStats   `json:"stats"`
	RefreshedAt time.Time                 `json:"refreshedAt"`
}

type TrinoQueryQueueEntry struct {
	ID           string     `json:"id"`
	QueryID      string     `json:"queryId,omitempty"`
	SQLPreview   string     `json:"sqlPreview"`
	Catalog      string     `json:"catalog,omitempty"`
	Schema       string     `json:"schema,omitempty"`
	GroupID      string     `json:"groupId"`
	GroupName    string     `json:"groupName"`
	Owner        string     `json:"owner"`
	Submitter    string     `json:"submitter"`
	Priority     string     `json:"priority"`
	Status       string     `json:"status"`
	Position     int        `json:"position,omitempty"`
	SubmittedAt  time.Time  `json:"submittedAt"`
	StartedAt    *time.Time `json:"startedAt,omitempty"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty"`
	QueuedMS     *int64     `json:"queuedMs,omitempty"`
	DurationMS   *int64     `json:"durationMs,omitempty"`
	RowCount     int        `json:"rowCount,omitempty"`
	ErrorSummary string     `json:"errorSummary,omitempty"`
}

type TrinoQueryQueueOverview struct {
	Active      []TrinoQueryQueueEntry    `json:"active"`
	Recent      []TrinoQueryQueueEntry    `json:"recent"`
	Resources   TrinoQueryResourceSummary `json:"resources"`
	RefreshedAt time.Time                 `json:"refreshedAt"`
}

type trinoQueryQueueJob struct {
	entry          TrinoQueryQueueEntry
	input          TrinoQueryInput
	auth           AuthContext
	cancel         context.CancelFunc
	activeCancelID uint64
	result         TrinoQueryResult
	hasResult      bool
}

// TrinoQueryQueue serializes each resource group while retaining independent
// concurrency limits. Queue entries are process-local and contain SQL only in
// memory, so restarting the backend clears active and recent queue records.
type TrinoQueryQueue struct {
	cfg          config.Config
	runner       *TrinoQueryService
	groups       []config.TrinoQueryResourceGroupConfig
	defaultGroup string
	historyLimit int

	mu       sync.Mutex
	cond     *sync.Cond
	sequence uint64
	jobs     map[string]*trinoQueryQueueJob
	active   []*trinoQueryQueueJob
	finished []*trinoQueryQueueJob
	stop     chan struct{}
	stopOnce sync.Once
	wake     chan struct{}
	stopped  bool
	workerWG sync.WaitGroup
	now      func() time.Time
}

func NewTrinoQueryQueue(cfg config.Config, runner *TrinoQueryService) *TrinoQueryQueue {
	cfg.TrinoQueryQueueDefaultGroup = strings.TrimSpace(cfg.TrinoQueryQueueDefaultGroup)
	if cfg.TrinoQueryQueueHistoryLimit <= 0 {
		cfg.TrinoQueryQueueHistoryLimit = 200
	}
	cfg.NormalizeTrinoQueryQueue()
	queue := &TrinoQueryQueue{
		cfg:          cfg,
		runner:       runner,
		defaultGroup: cfg.TrinoQueryQueueDefaultGroup,
		historyLimit: cfg.TrinoQueryQueueHistoryLimit,
		jobs:         make(map[string]*trinoQueryQueueJob),
		stop:         make(chan struct{}),
		now:          time.Now,
	}
	queue.cond = sync.NewCond(&queue.mu)
	return queue
}

func (q *TrinoQueryQueue) Start() {
	if q == nil {
		return
	}
	for i := 0; i < q.workerCount(); i++ {
		q.workerWG.Add(1)
		go q.worker()
	}
}

func (q *TrinoQueryQueue) Stop() {
	if q == nil {
		return
	}
	q.mu.Lock()
	if !q.stopped {
		q.stopped = true
		q.stopOnce.Do(func() { close(q.stop) })
		for _, job := range q.active {
			if job.cancel != nil {
				job.cancel()
			}
		}
		q.wakeGroupLocked("")
	}
	q.mu.Unlock()
	q.workerWG.Wait()
}

func (q *TrinoQueryQueue) groupsLocked() []config.TrinoQueryResourceGroupConfig {
	groups, ok := parseConfiguredTrinoGroups(q.cfg.TrinoQueryResourceGroupsJSON)
	if !ok || len(groups) == 0 {
		groups = parseBuiltinTrinoGroups()
	}
	q.cfg.TrinoQueryResourceGroups = groups
	return groups
}

func (q *TrinoQueryQueue) groupByIDLocked(id string) config.TrinoQueryResourceGroupConfig {
	for _, group := range q.groupsLocked() {
		if group.ID == id {
			return group
		}
	}
	return config.TrinoQueryResourceGroupConfig{}
}

func (q *TrinoQueryQueue) overviewLocked() TrinoQueryQueueOverview {
	now := q.now()
	groups := q.groupsLocked()
	resourceGroups := make([]TrinoQueryResourceGroup, 0, len(groups))
	waitingTotal := 0
	runningTotal := 0
	var waits []time.Duration
	for _, group := range groups {
		running := 0
		waiting := 0
		for _, job := range q.active {
			if job.entry.GroupID != group.ID {
				continue
			}
			if job.entry.Status == "running" {
				running++
			} else {
				waiting++
			}
		}
		waitingTotal += waiting
		runningTotal += running
		for _, job := range q.finished {
			if job.entry.GroupID == group.ID && job.entry.QueuedMS != nil {
				waits = append(waits, time.Duration(*job.entry.QueuedMS)*time.Millisecond)
			}
		}
		estimate := 0
		if waiting > 0 {
			estimate = (waiting*group.MaxRuntimeSeconds + group.Concurrency - 1) / group.Concurrency
		}
		resourceGroups = append(resourceGroups, TrinoQueryResourceGroup{
			// A configured queue is usable even before Trino has returned data;
			// execution errors are retained on the individual queue entry.
			Available: true,
			ID:        group.ID, Name: group.Name, Description: group.Description,
			Waiting: waiting, Running: running, Concurrency: group.Concurrency,
			EstimatedWaitSeconds: estimate, MaxRuntimeSeconds: group.MaxRuntimeSeconds,
			CPUCores: group.CPUCores, MemoryGB: group.MemoryGB, Tags: copyNonNilStrings(group.Tags),
		})
	}
	today := now.In(time.Local)
	successToday := 0
	for _, job := range q.finished {
		if job.entry.Status == "success" && job.entry.FinishedAt != nil {
			finished := job.entry.FinishedAt.In(time.Local)
			if finished.Year() == today.Year() && finished.YearDay() == today.YearDay() {
				successToday++
			}
		}
	}
	active := make([]TrinoQueryQueueEntry, 0, len(q.active))
	for _, job := range q.active {
		entry := job.entry
		if entry.Status == "queued" {
			entry.Position = trinoQueuePosition(q.active, entry)
		}
		active = append(active, entry)
	}
	sort.SliceStable(active, func(i, j int) bool {
		if active[i].Status != active[j].Status {
			return active[i].Status == "running"
		}
		if active[i].Priority != active[j].Priority {
			return trinoQueuePriority(active[i].Priority) > trinoQueuePriority(active[j].Priority)
		}
		return active[i].SubmittedAt.Before(active[j].SubmittedAt)
	})
	recent := make([]TrinoQueryQueueEntry, 0, len(q.finished))
	for _, job := range q.finished {
		recent = append(recent, job.entry)
	}
	return TrinoQueryQueueOverview{
		Active: active,
		Recent: recent,
		Resources: TrinoQueryResourceSummary{
			Groups: resourceGroups,
			Stats: TrinoQueryResourceStats{
				Waiting: waitingTotal, Running: runningTotal, SuccessToday: successToday,
				P95WaitSeconds: trinoQueueP95(waits).Seconds(),
			},
			RefreshedAt: now,
		},
		RefreshedAt: now,
	}
}

func (q *TrinoQueryQueue) Overview() (TrinoQueryQueueOverview, error) {
	if q == nil {
		return TrinoQueryQueueOverview{}, ErrTrinoQueryQueueUnavailable
	}
	return q.OverviewFor(AuthContext{}), nil
}

// OverviewFor shows tenant queue status while clearing SQL submitters'
// non-public account identifiers from other users' queue rows.
func (q *TrinoQueryQueue) OverviewFor(auth AuthContext) TrinoQueryQueueOverview {
	if q == nil {
		return TrinoQueryQueueOverview{RefreshedAt: time.Now()}
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	overview := q.overviewLocked()
	if auth.CurrentTenantID == "" || auth.User.ID == "" {
		return overview
	}
	submitters := make(map[string]string, len(q.jobs))
	for id, job := range q.jobs {
		if job.auth.CurrentTenantID == auth.CurrentTenantID && job.auth.User.ID == auth.User.ID {
			submitters[id] = job.entry.Submitter
		}
	}
	redact := func(entries []TrinoQueryQueueEntry) []TrinoQueryQueueEntry {
		visible := make([]TrinoQueryQueueEntry, 0, len(entries))
		for _, entry := range entries {
			if entry.Owner != auth.CurrentTenantID {
				continue
			}
			if submitter, ok := submitters[entry.ID]; ok {
				entry.Submitter = submitter
			} else {
				entry.Submitter = "同租户用户"
			}
			visible = append(visible, entry)
		}
		return visible
	}
	overview.Active = redact(overview.Active)
	overview.Recent = redact(overview.Recent)
	return overview
}

func (q *TrinoQueryQueue) HasGroup(id string) bool {
	if q == nil {
		return false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, group := range q.groupsLocked() {
		if group.ID == strings.TrimSpace(id) {
			return true
		}
	}
	return false
}

func (q *TrinoQueryQueue) Submit(auth AuthContext, input TrinoQuerySubmitInput) (TrinoQueryQueueEntry, error) {
	if q == nil || q.runner == nil {
		return TrinoQueryQueueEntry{}, ErrTrinoQueryQueueUnavailable
	}
	input.SQL = strings.TrimSpace(input.SQL)
	input.GroupID = strings.TrimSpace(input.GroupID)
	input.Priority = strings.ToLower(strings.TrimSpace(input.Priority))
	if input.Priority == "" {
		input.Priority = "normal"
	}
	if input.SQL == "" || (input.Priority != "normal" && input.Priority != "interactive") {
		return TrinoQueryQueueEntry{}, ErrTrinoQueryQueueInvalid
	}
	sqlText := normalizeTrinoSQL(input.SQL)
	if sqlText == "" {
		return TrinoQueryQueueEntry{}, errors.New("SQL 不能为空")
	}
	if q.runner.cfg.TrinoQueryReadOnly && !isReadOnlyTrinoSQL(sqlText) {
		return TrinoQueryQueueEntry{}, errors.New("SQL 工作台当前只允许查询语句")
	}
	if q.runner.authorizationMode() != "trino" {
		if err := q.runner.authorizeTrinoSQL(auth, TrinoQueryInput{Catalog: input.Catalog, Schema: input.Schema}, sqlText); err != nil {
			return TrinoQueryQueueEntry{}, err
		}
	}
	owner := strings.TrimSpace(auth.CurrentTenantID)
	if owner == "" {
		owner = strings.TrimSpace(auth.User.ID)
	}
	submitter := strings.TrimSpace(auth.User.DisplayName)
	if submitter == "" {
		submitter = strings.TrimSpace(auth.User.Username)
	}
	catalog := strings.TrimSpace(input.Catalog)
	if catalog == "" {
		catalog = strings.TrimSpace(q.runner.cfg.TrinoCatalog)
	}

	q.mu.Lock()
	defer q.mu.Unlock()
	if q.stopped {
		return TrinoQueryQueueEntry{}, ErrTrinoQueryQueueUnavailable
	}
	groupIDs := q.groupIDsLocked()
	groupID := input.GroupID
	if groupID == "" {
		groupID = strings.TrimSpace(q.defaultGroup)
		if groupID == "" && len(groupIDs) > 0 {
			groupID = groupIDs[0]
		}
	}
	var group config.TrinoQueryResourceGroupConfig
	found := false
	for _, candidate := range q.groupsLocked() {
		if candidate.ID == groupID {
			group = candidate
			found = true
			break
		}
	}
	if !found {
		return TrinoQueryQueueEntry{}, ErrTrinoQueryResourceUnavailable
	}
	q.sequence++
	job := &trinoQueryQueueJob{
		entry: TrinoQueryQueueEntry{
			ID:         fmt.Sprintf("qjob-%d-%s", q.now().UnixNano(), strconv.FormatUint(q.sequence, 36)),
			SQLPreview: compactTrinoQueueSQL(sqlText),
			Catalog:    catalog, Schema: strings.TrimSpace(input.Schema),
			GroupID: group.ID, GroupName: group.Name,
			Owner: owner, Submitter: submitter,
			Priority: input.Priority, Status: "queued", SubmittedAt: q.now(),
		},
		input: TrinoQueryInput{SQL: sqlText, Catalog: catalog, Schema: input.Schema},
		auth:  auth,
	}
	q.jobs[job.entry.ID] = job
	q.active = append(q.active, job)
	q.wakeGroupLocked(group.ID)
	entry := job.entry
	entry.Position = trinoQueuePosition(q.active, entry)
	return entry, nil
}

func (q *TrinoQueryQueue) wakeGroupLocked(_ string) {
	if q.cond != nil {
		q.cond.Broadcast()
	}
}

func (q *TrinoQueryQueue) worker() {
	defer q.workerWG.Done()
	for {
		groupID, job, ctx, cancel := q.nextRunBlocking()
		if job == nil {
			return
		}
		q.executeJob(groupID, job, ctx, cancel)
	}
}

func (q *TrinoQueryQueue) nextRunBlocking() (string, *trinoQueryQueueJob, context.Context, context.CancelFunc) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.cond == nil {
		q.cond = sync.NewCond(&q.mu)
	}
	for {
		if q.stopped {
			return "", nil, nil, nil
		}
		job, groupID := q.selectNextJobLocked()
		if job != nil {
			ctx, cancel := q.prepareJobLocked(job)
			return groupID, job, ctx, cancel
		}
		q.cond.Wait()
	}
}

func (q *TrinoQueryQueue) executeJob(groupID string, job *trinoQueryQueueJob, ctx context.Context, cancel context.CancelFunc) {
	defer cancel()
	started := q.now()
	input := job.input
	auth := job.auth
	groupCfg := config.TrinoQueryResourceGroupConfig{}
	q.mu.Lock()
	groupCfg = q.groupByIDLocked(groupID)
	q.mu.Unlock()
	if groupCfg.MaxRuntimeSeconds > 0 {
		var timeoutCancel context.CancelFunc
		ctx, timeoutCancel = context.WithTimeout(ctx, time.Duration(groupCfg.MaxRuntimeSeconds)*time.Second)
		defer timeoutCancel()
	}
	var result TrinoQueryResult
	var err error
	func() {
		// The cancel ID is ready before Trino is called, so a cancellation
		// can abort the HTTP request even while the first response is open.
		queueCtx := context.WithValue(ctx, trinoQueueContextKey{}, true)
		statementCtx, statementCancel := context.WithCancel(queueCtx)
		q.mu.Lock()
		cancelID := q.runner.trackQueuedStatement(statementCancel)
		job.activeCancelID = cancelID
		q.mu.Unlock()
		result, err = q.runner.Query(statementCtx, auth, input)
		q.runner.releaseQueuedStatement(cancelID)
		statementCancel()
	}()
	if ctx.Err() != nil {
		err = ctx.Err()
	}

	q.mu.Lock()
	finished := q.now()
	job.entry.FinishedAt = &finished
	job.entry.DurationMS = ptrInt64(finished.Sub(started).Milliseconds())
	job.cancel = nil
	job.activeCancelID = 0
	if job.entry.Status != "running" {
		// Cancellation owns the terminal state and final queue placement.
		q.mu.Unlock()
		return
	}
	if err == nil {
		job.entry.Status = "success"
		job.entry.QueryID = result.QueryID
		job.entry.RowCount = len(result.Rows)
		job.result = result
		job.hasResult = true
	} else {
		job.entry.Status = "failed"
		job.entry.ErrorSummary = compactTrinoQueueError(err.Error())
		if ctx.Err() == context.DeadlineExceeded {
			job.entry.ErrorSummary = "查询超过资源组最长运行时间"
		}
	}
	q.removeActiveLocked(job)
	q.appendFinishedLocked(job)
	q.wakeGroupLocked(groupID)
	q.mu.Unlock()
}

func (q *TrinoQueryQueue) nextRun() (string, *trinoQueryQueueJob, context.Context, context.CancelFunc) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.stopped {
		return "", nil, nil, nil
	}
	job, groupID := q.selectNextJobLocked()
	if job == nil {
		return "", nil, nil, nil
	}
	ctx, cancel := q.prepareJobLocked(job)
	return groupID, job, ctx, cancel
}

func (q *TrinoQueryQueue) prepareJobLocked(job *trinoQueryQueueJob) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.Background())
	job.cancel = cancel
	started := q.now()
	job.entry.Status = "running"
	job.entry.StartedAt = &started
	queuedMS := started.Sub(job.entry.SubmittedAt).Milliseconds()
	job.entry.QueuedMS = &queuedMS
	return ctx, cancel
}

func (q *TrinoQueryQueue) workerCount() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	total := 0
	for _, group := range q.groupsLocked() {
		total += group.Concurrency
	}
	if total <= 0 {
		return 1
	}
	return total
}

func (q *TrinoQueryQueue) selectNextJobLocked() (*trinoQueryQueueJob, string) {
	var selected *trinoQueryQueueJob
	selectedGroup := ""
	selectedPriority := -1
	for _, group := range q.groupsLocked() {
		candidate := q.selectGroupJobLocked(group.ID)
		if candidate == nil {
			continue
		}
		priority := trinoQueuePriority(candidate.entry.Priority)
		if selected == nil || priority > selectedPriority || (priority == selectedPriority && candidate.entry.SubmittedAt.Before(selected.entry.SubmittedAt)) {
			selected = candidate
			selectedGroup = group.ID
			selectedPriority = priority
		}
	}
	return selected, selectedGroup
}

func (q *TrinoQueryQueue) selectGroupJobLocked(groupID string) *trinoQueryQueueJob {
	running := 0
	for _, job := range q.active {
		if job.entry.GroupID == groupID && job.entry.Status == "running" {
			running++
		}
	}
	group := q.groupByIDLocked(groupID)
	if group.Concurrency <= 0 || running >= group.Concurrency {
		return nil
	}
	var selected *trinoQueryQueueJob
	for _, job := range q.active {
		if job.entry.GroupID != groupID || job.entry.Status != "queued" {
			continue
		}
		if selected == nil ||
			trinoQueuePriority(job.entry.Priority) > trinoQueuePriority(selected.entry.Priority) ||
			(trinoQueuePriority(job.entry.Priority) == trinoQueuePriority(selected.entry.Priority) &&
				(job.entry.SubmittedAt.Before(selected.entry.SubmittedAt) ||
					(job.entry.SubmittedAt.Equal(selected.entry.SubmittedAt) && job.entry.ID < selected.entry.ID))) {
			selected = job
		}
	}
	return selected
}

func (q *TrinoQueryQueue) Entry(id string, auth AuthContext) (TrinoQueryQueueEntry, error) {
	if q == nil {
		return TrinoQueryQueueEntry{}, ErrTrinoQueryQueueUnavailable
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	job, ok := q.jobs[id]
	if !ok {
		return TrinoQueryQueueEntry{}, ErrTrinoQueryQueueNotFound
	}
	if !sameTrinoQueueOwner(job.auth, auth) {
		return TrinoQueryQueueEntry{}, ErrTrinoQueryQueueForbidden
	}
	return job.entry, nil
}

func (q *TrinoQueryQueue) Result(id string, auth AuthContext) (TrinoQueryResult, error) {
	if q == nil {
		return TrinoQueryResult{}, ErrTrinoQueryQueueUnavailable
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	job, ok := q.jobs[id]
	if !ok {
		return TrinoQueryResult{}, ErrTrinoQueryQueueNotFound
	}
	if !sameTrinoQueueOwner(job.auth, auth) {
		return TrinoQueryResult{}, ErrTrinoQueryQueueForbidden
	}
	if job.entry.Status == "failed" || job.entry.Status == "cancelled" {
		return TrinoQueryResult{}, fmt.Errorf("%w: %s", ErrTrinoQueryQueueFailed, job.entry.ErrorSummary)
	}
	if !job.hasResult {
		return TrinoQueryResult{}, ErrTrinoQueryQueueNotFinished
	}
	result := job.result
	result.Columns = append([]TrinoQueryColumn(nil), result.Columns...)
	result.Rows = append([][]any(nil), result.Rows...)
	result.Warnings = append([]string(nil), result.Warnings...)
	return result, nil
}

func (q *TrinoQueryQueue) Cancel(id string, auth AuthContext) (TrinoQueryQueueEntry, error) {
	if q == nil {
		return TrinoQueryQueueEntry{}, ErrTrinoQueryQueueUnavailable
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	job, ok := q.jobs[id]
	if !ok {
		return TrinoQueryQueueEntry{}, ErrTrinoQueryQueueNotFound
	}
	if !sameTrinoQueueOwner(job.auth, auth) {
		return TrinoQueryQueueEntry{}, ErrTrinoQueryQueueForbidden
	}
	if job.entry.Status == "success" || job.entry.Status == "failed" || job.entry.Status == "cancelled" {
		return job.entry, nil
	}
	job.entry.Status = "cancelled"
	finished := q.now()
	job.entry.FinishedAt = &finished
	job.entry.DurationMS = ptrInt64(0)
	job.entry.ErrorSummary = "用户取消查询"
	if job.entry.StartedAt != nil {
		job.entry.DurationMS = ptrInt64(finished.Sub(*job.entry.StartedAt).Milliseconds())
	}
	if job.cancel != nil {
		job.cancel()
	}
	q.runner.CancelQueuedStatement(job.activeCancelID)
	job.activeCancelID = 0
	q.removeActiveLocked(job)
	q.appendFinishedLocked(job)
	q.wakeGroupLocked(job.entry.GroupID)
	return job.entry, nil
}

func (q *TrinoQueryQueue) removeActiveLocked(job *trinoQueryQueueJob) {
	for i := 0; i < len(q.active); i++ {
		if q.active[i] == job {
			q.active = append(q.active[:i], q.active[i+1:]...)
			return
		}
	}
}

func (q *TrinoQueryQueue) appendFinishedLocked(job *trinoQueryQueueJob) {
	exists := false
	for _, finished := range q.finished {
		if finished == job {
			exists = true
			break
		}
	}
	if !exists {
		q.finished = append(q.finished, job)
	}
	for len(q.finished) > q.historyLimit {
		removed := q.finished[0]
		q.finished = q.finished[1:]
		delete(q.jobs, removed.entry.ID)
	}
}

func (q *TrinoQueryQueue) groupIDsLocked() []string {
	groups := q.groupsLocked()
	ids := make([]string, 0, len(groups))
	for _, group := range groups {
		ids = append(ids, group.ID)
	}
	return ids
}

func parseConfiguredTrinoGroups(raw string) ([]config.TrinoQueryResourceGroupConfig, bool) {
	var groups []config.TrinoQueryResourceGroupConfig
	if err := json.Unmarshal([]byte(raw), &groups); err != nil {
		return nil, false
	}
	return validateTrinoGroups(groups)
}

func parseBuiltinTrinoGroups() []config.TrinoQueryResourceGroupConfig {
	groups, _ := parseConfiguredTrinoGroups(config.DefaultTrinoQueryResourceGroups)
	return groups
}

func validateTrinoGroups(groups []config.TrinoQueryResourceGroupConfig) ([]config.TrinoQueryResourceGroupConfig, bool) {
	seen := map[string]struct{}{}
	valid := make([]config.TrinoQueryResourceGroupConfig, 0, len(groups))
	for _, group := range groups {
		group.ID = strings.TrimSpace(group.ID)
		group.Name = strings.TrimSpace(group.Name)
		if group.ID == "" || group.Name == "" || group.Concurrency <= 0 {
			return nil, false
		}
		if _, ok := seen[group.ID]; ok {
			return nil, false
		}
		seen[group.ID] = struct{}{}
		if group.MaxRuntimeSeconds <= 0 {
			group.MaxRuntimeSeconds = 1800
		}
		valid = append(valid, group)
	}
	return valid, len(valid) > 0
}

func sameTrinoQueueOwner(jobAuth AuthContext, auth AuthContext) bool {
	if jobAuth.User.ID != auth.User.ID {
		return false
	}
	return jobAuth.CurrentTenantID == auth.CurrentTenantID
}

func compactTrinoQueueError(message string) string {
	message = strings.TrimSpace(strings.Join(strings.Fields(message), " "))
	if len(message) > 240 {
		return message[:240] + "..."
	}
	if message == "" {
		return "查询未能完成"
	}
	return message
}

// Position is a projected execution order rather than a per-priority counter.
// Capacity granted before Submit returns therefore does not leave gaps.
func trinoQueuePosition(active []*trinoQueryQueueJob, target TrinoQueryQueueEntry) int {
	position := 1
	for _, other := range active {
		entry := other.entry
		if entry.GroupID != target.GroupID || entry.Status != "queued" || entry.ID == target.ID {
			continue
		}
		if trinoQueuePriority(entry.Priority) > trinoQueuePriority(target.Priority) ||
			(trinoQueuePriority(entry.Priority) == trinoQueuePriority(target.Priority) &&
				(entry.SubmittedAt.Before(target.SubmittedAt) ||
					(entry.SubmittedAt.Equal(target.SubmittedAt) && entry.ID < target.ID))) {
			position++
		}
	}
	return position
}

func trinoQueuePriority(priority string) int {
	if priority == "interactive" {
		return 1
	}
	return 0
}

func trinoQueueP95(waits []time.Duration) time.Duration {
	if len(waits) == 0 {
		return 0
	}
	sort.Slice(waits, func(i, j int) bool { return waits[i] < waits[j] })
	index := (len(waits)*95+99)/100 - 1
	if index < 0 {
		index = 0
	}
	return waits[index]
}

func compactTrinoQueueSQL(sqlText string) string {
	compact := strings.Join(strings.Fields(sqlText), " ")
	if len(compact) > 280 {
		return compact[:280] + "..."
	}
	return compact
}

func ptrInt64(value int64) *int64 {
	return &value
}

func copyNonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return append([]string(nil), values...)
}
