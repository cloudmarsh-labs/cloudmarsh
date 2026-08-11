package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"k8s.io/client-go/util/workqueue"

	"lakehouse-platform/backend/internal/alert"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type DAGService struct {
	store            *store.Repository
	jobs             *JobService
	alerts           *alert.Service
	activeReconciles sync.Map
	startOnce        sync.Once
	workers          sync.WaitGroup
	recoveryQueue    workqueue.RateLimitingInterface
	eventMu          sync.RWMutex
	onRunChanged     func(context.Context, domain.DAGRun) error
}

type CreateDAGInput struct {
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Schedule    domain.ScheduleSpec `json:"schedule"`
}

type UpdateDAGInput struct {
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Status      domain.DAGStatus    `json:"status"`
	Schedule    domain.ScheduleSpec `json:"schedule"`
}

type SaveDAGGraphInput struct {
	Nodes []DAGNodeInput `json:"nodes"`
	Edges []DAGEdgeInput `json:"edges"`
}

type RunDAGInput struct {
	StartNodeID string `json:"startNodeId"`
}

type DAGNodeInput struct {
	ID    string `json:"id"`
	JobID string `json:"jobId"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
}

type DAGEdgeInput struct {
	ID               string `json:"id"`
	UpstreamNodeID   string `json:"upstreamNodeId"`
	DownstreamNodeID string `json:"downstreamNodeId"`
}

const (
	dagNodeRunUnboundGrace        = 2 * time.Minute
	dagNodeRunUnboundRetry        = 5 * time.Second
	dagNodeRunMissingRecordReason = "DAG 节点已触发但缺少同步任务运行记录，已停止继续推进"
)

func NewDAGService(store *store.Repository, jobs *JobService, alerts ...*alert.Service) *DAGService {
	var alertService *alert.Service
	if len(alerts) > 0 {
		alertService = alerts[0]
	}
	return &DAGService{store: store, jobs: jobs, alerts: alertService}
}

func (s *DAGService) List(auth AuthContext) ([]domain.DAGWorkflow, error) {
	workflows, err := s.store.ListDAGs(auth.CurrentTenantID)
	if err != nil {
		return nil, err
	}
	return s.attachDAGLastRuns(auth.CurrentTenantID, workflows)
}

type DAGPage struct {
	Items    []domain.DAGWorkflow `json:"items"`
	Total    int64                `json:"total"`
	Page     int                  `json:"page"`
	PageSize int                  `json:"pageSize"`
}

type DAGPageFilter struct {
	Query string
}

func (s *DAGService) ListPage(auth AuthContext, page int, pageSize int, filter DAGPageFilter) (DAGPage, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	workflows, total, err := s.store.ListDAGsPage(auth.CurrentTenantID, page, pageSize, filter.Query)
	if err != nil {
		return DAGPage{}, err
	}
	if total > 0 && len(workflows) == 0 && page > 1 {
		page = int((total + int64(pageSize) - 1) / int64(pageSize))
		workflows, total, err = s.store.ListDAGsPage(auth.CurrentTenantID, page, pageSize, filter.Query)
		if err != nil {
			return DAGPage{}, err
		}
	}
	workflows, err = s.attachDAGLastRuns(auth.CurrentTenantID, workflows)
	if err != nil {
		return DAGPage{}, err
	}
	return DAGPage{
		Items:    workflows,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func (s *DAGService) attachDAGLastRuns(tenantID string, workflows []domain.DAGWorkflow) ([]domain.DAGWorkflow, error) {
	dagIDs := make([]string, 0, len(workflows))
	for _, workflow := range workflows {
		dagIDs = append(dagIDs, workflow.ID)
	}
	lastRuns, err := s.store.LatestDAGRunsByDAGIDs(tenantID, dagIDs)
	if err != nil {
		return nil, err
	}
	for i := range workflows {
		if run, ok := lastRuns[workflows[i].ID]; ok {
			workflows[i].LastRun = &run
		}
	}
	return workflows, nil
}

func (s *DAGService) Create(auth AuthContext, input CreateDAGInput) (domain.DAGWorkflow, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return domain.DAGWorkflow{}, errors.New("请填写 DAG 名称")
	}
	schedule := normalizeSchedule(input.Schedule)
	if err := validateSchedule(schedule); err != nil {
		return domain.DAGWorkflow{}, err
	}

	now := time.Now()
	tenantID, scope := auth.TenantScope()
	workflow := domain.DAGWorkflow{
		ID:            store.NewID("dag"),
		TenantID:      tenantID,
		ResourceScope: scope,
		CreatedBy:     auth.User.ID,
		Name:          name,
		Description:   strings.TrimSpace(input.Description),
		Status:        domain.DAGStatusDraft,
		Schedule:      schedule,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	created, err := s.store.CreateDAG(workflow)
	if err != nil {
		return domain.DAGWorkflow{}, err
	}
	if shouldHaveDAGCronJob(created) {
		if err := s.syncDAGSchedule(created); err != nil {
			return domain.DAGWorkflow{}, err
		}
	}
	return created, nil
}

func shouldHaveDAGCronJob(workflow domain.DAGWorkflow) bool {
	return workflow.Schedule.Enabled && workflow.Status == domain.DAGStatusActive
}

func shouldSyncDAGCronJob(previous domain.DAGWorkflow, next domain.DAGWorkflow) bool {
	return shouldHaveDAGCronJob(previous) || shouldHaveDAGCronJob(next)
}

func (s *DAGService) updateDAGScheduleIfNeeded(previous domain.DAGWorkflow, next domain.DAGWorkflow) error {
	if !shouldSyncDAGCronJob(previous, next) {
		return nil
	}
	return s.syncDAGSchedule(next)
}

func (s *DAGService) deleteDAGScheduleIfNeeded(workflow domain.DAGWorkflow) error {
	if !shouldHaveDAGCronJob(workflow) {
		return nil
	}
	workflow.Schedule.Enabled = false
	return s.syncDAGSchedule(workflow)
}

func (s *DAGService) Get(auth AuthContext, id string) (domain.DAGWorkflow, error) {
	workflow, err := s.store.GetDAG(auth.CurrentTenantID, id)
	if err != nil {
		return domain.DAGWorkflow{}, err
	}
	return s.attachGraph(auth, workflow)
}

func (s *DAGService) Update(auth AuthContext, id string, input UpdateDAGInput) (domain.DAGWorkflow, error) {
	workflow, err := s.store.GetDAG(auth.CurrentTenantID, id)
	if err != nil {
		return domain.DAGWorkflow{}, err
	}
	previous := workflow
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return domain.DAGWorkflow{}, errors.New("请填写 DAG 名称")
	}
	status := input.Status
	if status == "" {
		status = workflow.Status
	}
	if status != domain.DAGStatusDraft && status != domain.DAGStatusActive && status != domain.DAGStatusPaused {
		return domain.DAGWorkflow{}, errors.New("DAG 状态不合法")
	}
	schedule := normalizeSchedule(input.Schedule)
	if err := validateSchedule(schedule); err != nil {
		return domain.DAGWorkflow{}, err
	}

	workflow.Name = name
	workflow.Description = strings.TrimSpace(input.Description)
	workflow.Status = status
	workflow.Schedule = schedule
	workflow.UpdatedAt = time.Now()
	if err := s.store.UpdateDAG(workflow); err != nil {
		return domain.DAGWorkflow{}, err
	}
	if err := s.updateDAGScheduleIfNeeded(previous, workflow); err != nil {
		return domain.DAGWorkflow{}, err
	}
	return s.attachGraph(auth, workflow)
}

func (s *DAGService) Delete(auth AuthContext, id string) error {
	workflow, err := s.store.GetDAG(auth.CurrentTenantID, id)
	if err != nil {
		return err
	}
	if err := s.deleteDAGScheduleIfNeeded(workflow); err != nil {
		return err
	}
	return normalizeStoreNotFound(s.store.DeleteDAG(id), "dag")
}

func (s *DAGService) SaveGraph(auth AuthContext, id string, input SaveDAGGraphInput) (domain.DAGWorkflow, error) {
	workflow, err := s.store.GetDAG(auth.CurrentTenantID, id)
	if err != nil {
		return domain.DAGWorkflow{}, err
	}
	if running, err := s.store.HasRunningDAGRunForDAG(auth.CurrentTenantID, workflow.ID); err != nil {
		return domain.DAGWorkflow{}, err
	} else if running {
		return domain.DAGWorkflow{}, errors.New("DAG 正在运行中，请等待本次运行结束后再修改编排")
	}
	normalized, err := normalizeDAGGraphInput(input)
	if err != nil {
		return domain.DAGWorkflow{}, err
	}
	if err := detectDAGCycle(normalized.Nodes, normalized.Edges); err != nil {
		return domain.DAGWorkflow{}, err
	}

	now := time.Now()
	jobIDs := make(map[string]struct{}, len(normalized.Nodes))
	nodes := make([]domain.DAGNode, 0, len(normalized.Nodes))
	for _, node := range normalized.Nodes {
		if _, exists := jobIDs[node.JobID]; exists {
			return domain.DAGWorkflow{}, errors.New("同一个同步任务不能在一个 DAG 中重复添加")
		}
		jobIDs[node.JobID] = struct{}{}

		job, err := s.store.GetJob(auth.CurrentTenantID, node.JobID)
		if err != nil {
			return domain.DAGWorkflow{}, err
		}
		if job.JobType == domain.JobTypeCDCYAML {
			return domain.DAGWorkflow{}, fmt.Errorf("任务“%s”为 CDC YAML 常驻任务，暂不支持加入 DAG 编排", job.Name)
		}
		if job.Schedule.Enabled {
			return domain.DAGWorkflow{}, fmt.Errorf("任务“%s”已启用独立调度，加入 DAG 前请先关闭该任务调度", job.Name)
		}

		nodes = append(nodes, domain.DAGNode{
			ID:            node.ID,
			DAGID:         workflow.ID,
			TenantID:      workflow.TenantID,
			ResourceScope: workflow.ResourceScope,
			JobID:         node.JobID,
			X:             node.X,
			Y:             node.Y,
			CreatedAt:     now,
			UpdatedAt:     now,
		})
	}

	edges := make([]domain.DAGEdge, 0, len(normalized.Edges))
	for _, edge := range normalized.Edges {
		edges = append(edges, domain.DAGEdge{
			ID:               edge.ID,
			DAGID:            workflow.ID,
			TenantID:         workflow.TenantID,
			ResourceScope:    workflow.ResourceScope,
			UpstreamNodeID:   edge.UpstreamNodeID,
			DownstreamNodeID: edge.DownstreamNodeID,
			CreatedAt:        now,
			UpdatedAt:        now,
		})
	}

	if err := s.store.ReplaceDAGGraph(workflow.ID, nodes, edges); err != nil {
		return domain.DAGWorkflow{}, err
	}
	if shouldHaveDAGCronJob(workflow) {
		if err := s.syncDAGSchedule(workflow); err != nil {
			return domain.DAGWorkflow{}, err
		}
	}
	return s.Get(auth, id)
}

func (s *DAGService) RunOnce(auth AuthContext, id string, input RunDAGInput) (domain.DAGRun, error) {
	startNodeID := strings.TrimSpace(input.StartNodeID)
	run, restarted, err := s.restartRunningDAGRun(auth, id, startNodeID, nil)
	if err != nil {
		return domain.DAGRun{}, err
	}
	if restarted {
		if err := s.reconcileDAGRunWithAuth(context.Background(), auth, run); err != nil {
			return domain.DAGRun{}, err
		}
		return s.latestDAGRun(auth.CurrentTenantID, id, run)
	}

	run, _, _, err = s.startDAGRun(auth, id, "manual", startNodeID, nil)
	if err != nil {
		return domain.DAGRun{}, err
	}
	if err := s.reconcileDAGRunWithAuth(context.Background(), auth, run); err != nil {
		return domain.DAGRun{}, err
	}
	return s.latestDAGRun(auth.CurrentTenantID, id, run)
}

func (s *DAGService) RunOnceSync(auth AuthContext, id string, trigger string) (domain.DAGRun, error) {
	return s.RunOnceSyncWithVariables(auth, id, trigger, nil)
}

func (s *DAGService) RunOnceSyncWithVariables(auth AuthContext, id string, trigger string, variables map[string]string) (domain.DAGRun, error) {
	run, restarted, err := s.restartRunningDAGRun(auth, id, "", variables)
	if err != nil {
		return domain.DAGRun{}, err
	}
	if restarted {
		if err := s.reconcileDAGRunWithAuth(context.Background(), auth, run); err != nil {
			return domain.DAGRun{}, err
		}
		return s.latestDAGRun(auth.CurrentTenantID, id, run)
	}

	run, _, _, err = s.startDAGRun(auth, id, trigger, "", variables)
	if err != nil {
		return domain.DAGRun{}, err
	}
	if err := s.reconcileDAGRunWithAuth(context.Background(), auth, run); err != nil {
		return domain.DAGRun{}, err
	}
	return s.latestDAGRun(auth.CurrentTenantID, id, run)
}

func (s *DAGService) latestDAGRun(tenantID, dagID string, fallback domain.DAGRun) (domain.DAGRun, error) {
	latestRuns, err := s.store.LatestDAGRunsByDAGIDs(tenantID, []string{dagID})
	if err != nil {
		return domain.DAGRun{}, err
	}
	if latest, ok := latestRuns[dagID]; ok && latest.ID == fallback.ID {
		return latest, nil
	}
	return fallback, nil
}

func (s *DAGService) startDAGRun(auth AuthContext, id string, trigger string, startNodeID string, variables map[string]string) (domain.DAGRun, domain.DAGWorkflow, []domain.DAGNodeRun, error) {
	if s.jobs == nil {
		return domain.DAGRun{}, domain.DAGWorkflow{}, nil, errors.New("DAG 运行服务未初始化")
	}
	workflow, err := s.Get(auth, id)
	if err != nil {
		return domain.DAGRun{}, domain.DAGWorkflow{}, nil, err
	}
	if err := validateRunnableDAGWorkflow(workflow); err != nil {
		return domain.DAGRun{}, domain.DAGWorkflow{}, nil, err
	}
	participatingNodeIDs, err := dagRunParticipatingNodeIDs(workflow.Nodes, workflow.Edges, startNodeID)
	if err != nil {
		return domain.DAGRun{}, domain.DAGWorkflow{}, nil, err
	}

	now := time.Now()
	startedAt := now
	trigger = strings.TrimSpace(trigger)
	if trigger == "" {
		trigger = "manual"
	}
	run := domain.DAGRun{
		ID:            store.NewID("dagrun"),
		DAGID:         workflow.ID,
		TenantID:      workflow.TenantID,
		ResourceScope: workflow.ResourceScope,
		RunKey:        trigger + ":" + now.UTC().Format("20060102150405.000000000"),
		Status:        domain.DAGRunStatusRunning,
		RunVariables:  normalizeRuntimeVariables(variables),
		TriggeredAt:   now,
		StartedAt:     &startedAt,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	nodeRuns := make([]domain.DAGNodeRun, 0, len(workflow.Nodes))
	for _, node := range workflow.Nodes {
		status := domain.DAGNodeRunStatusPending
		var finishedAt *time.Time
		if _, ok := participatingNodeIDs[node.ID]; !ok {
			status = domain.DAGNodeRunStatusBypassed
			finishedAt = &now
		}
		nodeRun := domain.DAGNodeRun{
			ID:            store.NewID("dnrun"),
			DAGRunID:      run.ID,
			TenantID:      workflow.TenantID,
			ResourceScope: workflow.ResourceScope,
			DAGNodeID:     node.ID,
			JobID:         node.JobID,
			Status:        status,
			FinishedAt:    finishedAt,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		nodeRuns = append(nodeRuns, nodeRun)
	}
	if err := s.store.CreateDAGRunWithNodeRuns(run, nodeRuns); err != nil {
		if errors.Is(err, store.ErrDAGRunAlreadyRunning) {
			return domain.DAGRun{}, domain.DAGWorkflow{}, nil, errors.New("DAG 已有运行中的实例，请等待完成后再触发")
		}
		return domain.DAGRun{}, domain.DAGWorkflow{}, nil, err
	}

	return run, workflow, nodeRuns, nil
}

func (s *DAGService) restartRunningDAGRun(auth AuthContext, id string, startNodeID string, variables map[string]string) (domain.DAGRun, bool, error) {
	if s.jobs == nil {
		return domain.DAGRun{}, false, errors.New("DAG 运行服务未初始化")
	}
	workflow, err := s.Get(auth, id)
	if err != nil {
		return domain.DAGRun{}, false, err
	}
	if err := validateRunnableDAGWorkflow(workflow); err != nil {
		return domain.DAGRun{}, false, err
	}

	runningRun, err := s.store.GetRunningDAGRunForDAG(auth.CurrentTenantID, workflow.ID)
	if err != nil {
		return domain.DAGRun{}, false, err
	}
	if runningRun == nil {
		return domain.DAGRun{}, false, nil
	}

	participatingNodeIDs, err := dagRunParticipatingNodeIDs(workflow.Nodes, workflow.Edges, startNodeID)
	if err != nil {
		return domain.DAGRun{}, false, err
	}
	nodeIDs := orderedDAGNodeIDs(workflow.Nodes, participatingNodeIDs)
	if len(nodeIDs) == 0 {
		return domain.DAGRun{}, false, errors.New("DAG 没有可重跑的节点")
	}

	run, err := s.store.RestartDAGNodeRuns(auth.CurrentTenantID, runningRun.ID, nodeIDs, time.Now(), normalizeRuntimeVariables(variables))
	if err != nil {
		return domain.DAGRun{}, false, err
	}
	return run, true, nil
}

func validateRunnableDAGWorkflow(workflow domain.DAGWorkflow) error {
	if len(workflow.Nodes) == 0 {
		return errors.New("DAG 至少需要一个同步任务节点才能运行")
	}
	if workflow.Status != domain.DAGStatusActive {
		return errors.New("DAG 只有启用状态才允许运行，请先将状态改为启用")
	}
	for _, node := range workflow.Nodes {
		if node.Job == nil {
			return errors.New("DAG 节点引用的同步任务不存在")
		}
		if node.Job.JobType == domain.JobTypeCDCYAML {
			return fmt.Errorf("任务“%s”为 CDC YAML 常驻任务，暂不支持通过 DAG 运行", node.Job.Name)
		}
		if node.Job.Schedule.Enabled {
			return fmt.Errorf("任务“%s”已启用独立调度，运行 DAG 前请先关闭该任务调度", node.Job.Name)
		}
	}
	_, err := topologicalDAGNodes(workflow.Nodes, workflow.Edges)
	return err
}

func (s *DAGService) attachGraph(auth AuthContext, workflow domain.DAGWorkflow) (domain.DAGWorkflow, error) {
	nodes, err := s.store.ListDAGNodes(auth.CurrentTenantID, workflow.ID)
	if err != nil {
		return domain.DAGWorkflow{}, err
	}
	edges, err := s.store.ListDAGEdges(auth.CurrentTenantID, workflow.ID)
	if err != nil {
		return domain.DAGWorkflow{}, err
	}
	jobIDs := make([]string, 0, len(nodes))
	for _, node := range nodes {
		if strings.TrimSpace(node.JobID) != "" {
			jobIDs = append(jobIDs, node.JobID)
		}
	}
	latestJobRuns, err := s.store.LatestJobRunsByJobIDs(auth.CurrentTenantID, jobIDs)
	if err != nil {
		return domain.DAGWorkflow{}, err
	}
	for i := range nodes {
		job, err := s.store.GetJob(auth.CurrentTenantID, nodes[i].JobID)
		if err == nil {
			if run, ok := latestJobRuns[job.ID]; ok {
				latest := run
				job.LastRun = &latest
			}
			nodes[i].Job = &job
		}
	}
	workflow.Nodes = nodes
	workflow.Edges = edges
	latestRuns, err := s.store.LatestDAGRunsByDAGIDs(auth.CurrentTenantID, []string{workflow.ID})
	if err != nil {
		return domain.DAGWorkflow{}, err
	}
	if latest, ok := latestRuns[workflow.ID]; ok {
		workflow.LastRun = &latest
		nodeRuns, err := s.store.ListDAGNodeRuns(auth.CurrentTenantID, latest.ID)
		if err != nil {
			return domain.DAGWorkflow{}, err
		}
		workflow.LastNodeRuns = nodeRuns
	}
	return workflow, nil
}

func (s *DAGService) FailRunningDAGRunsForJob(ctx context.Context, auth AuthContext, job domain.SyncJob, reason string) error {
	if s == nil || s.store == nil {
		return nil
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = fmt.Sprintf("同步任务“%s”已下线，DAG 运行终止", job.Name)
	}
	tenantID := strings.TrimSpace(auth.CurrentTenantID)
	if tenantID == "" {
		tenantID = job.TenantID
	}
	runs, err := s.store.ListRunningDAGRunsByJobID(tenantID, job.ID)
	if err != nil {
		return err
	}
	for _, run := range runs {
		if err := ctx.Err(); err != nil {
			return err
		}
		affected, err := s.store.FailActiveDAGNodeRunsForJob(run.TenantID, run.ID, job.ID, reason, time.Now())
		if err != nil {
			return err
		}
		if affected == 0 {
			continue
		}
		workflow, err := s.loadDAGRunWorkflow(run)
		if err != nil {
			return err
		}
		nodeRuns, err := s.store.ListDAGNodeRuns(run.TenantID, run.ID)
		if err != nil {
			return err
		}
		nodeRunByNodeID := make(map[string]domain.DAGNodeRun, len(nodeRuns))
		for _, nodeRun := range nodeRuns {
			nodeRunByNodeID[nodeRun.DAGNodeID] = nodeRun
		}
		s.skipPendingDAGNodes(nodeRunByNodeID)
		s.finishDAGRun(workflow, run, domain.DAGRunStatusFailed, reason)
	}
	return nil
}

func (s *DAGService) syncDAGSchedule(workflow domain.DAGWorkflow) error {
	if s.jobs == nil || s.jobs.releaser == nil || s.jobs.templates == nil {
		return errors.New("DAG 调度服务未初始化")
	}
	namespace := s.jobs.templates.cfg.KubernetesNamespace
	cronJobName := dagCronJobName(workflow)
	return s.jobs.releaser.ApplyDAGSchedule(
		context.Background(),
		namespace,
		cronJobName,
		s.buildDAGCronJobYAML(workflow),
	)
}

func (s *DAGService) buildDAGCronJobYAML(workflow domain.DAGWorkflow) string {
	if !workflow.Schedule.Enabled || workflow.Status != domain.DAGStatusActive {
		return "# scheduling disabled\n"
	}
	cfg := s.jobs.templates.cfg
	cronJobName := dagCronJobName(workflow)
	return fmt.Sprintf(`apiVersion: batch/v1
kind: CronJob
metadata:
  name: %s
  namespace: %s
  labels:
%s
spec:
  schedule: "%s"
  timeZone: "Asia/Shanghai"
  startingDeadlineSeconds: 300
  concurrencyPolicy: Forbid
  successfulJobsHistoryLimit: 3
  failedJobsHistoryLimit: 3
  jobTemplate:
    metadata:
      labels:
%s
    spec:
      activeDeadlineSeconds: 21600
      backoffLimit: 0
      template:
        metadata:
          labels:
%s
        spec:
          serviceAccountName: %s
          restartPolicy: Never
          containers:
            - name: dag-runner
              image: %s
              imagePullPolicy: Always
              envFrom:
                - configMapRef:
                    name: lakehouse-platform-config
              env:
                - name: TZ
                  value: "Asia/Shanghai"
              command:
                - /app/lakehouse-platform
              args:
                - dag-run
                - --dag-id
                - %s
                - --tenant-id
                - %s
`, cronJobName, cfg.KubernetesNamespace, dagResourceLabelsYAML(workflow, 4), workflow.Schedule.Cron, dagResourceLabelsYAML(workflow, 8), dagResourceLabelsYAML(workflow, 12), cfg.KubernetesCronJobSA, cfg.KubernetesDAGRunnerImage, workflow.ID, workflow.TenantID)
}

func dagCronJobName(workflow domain.DAGWorkflow) string {
	namePart := trimK8sToken(k8sName(workflow.Name), 28)
	if namePart == "" {
		namePart = "dag"
	}
	return k8sJoinedName(k8sJoinedName("dag", namePart, 40), shortK8sSuffix(workflow.ID), 52)
}

func dagResourceLabelsYAML(workflow domain.DAGWorkflow, spaces int) string {
	padding := strings.Repeat(" ", spaces)
	safeName := k8sName(workflow.Name)
	return strings.Join([]string{
		fmt.Sprintf("%sapp.kubernetes.io/name: lakehouse-platform", padding),
		fmt.Sprintf("%sapp.kubernetes.io/part-of: lakehouse-platform", padding),
		fmt.Sprintf("%sapp.kubernetes.io/managed-by: lakehouse-platform-api", padding),
		fmt.Sprintf("%slakehouse-platform/dag-id: %q", padding, workflow.ID),
		fmt.Sprintf("%slakehouse-platform/dag-name: %q", padding, safeName),
	}, "\n")
}

func (s *DAGService) reconcileDAGRun(ctx context.Context, run domain.DAGRun) error {
	return s.reconcileDAGRunWithAuth(ctx, systemDAGAuth(run), run)
}

func (s *DAGService) reconcileDAGRunWithAuth(ctx context.Context, auth AuthContext, run domain.DAGRun) error {
	if run.Status != domain.DAGRunStatusRunning {
		return nil
	}
	if _, loaded := s.activeReconciles.LoadOrStore(run.ID, struct{}{}); loaded {
		return nil
	}
	defer s.activeReconciles.Delete(run.ID)
	defer func() {
		_ = s.store.TouchRunningDAGRun(run.TenantID, run.ID, time.Now())
	}()

	workflow, err := s.loadDAGRunWorkflow(run)
	if err != nil {
		return err
	}
	nodeRuns, err := s.store.ListDAGNodeRuns(run.TenantID, run.ID)
	if err != nil {
		return err
	}
	if err := s.reconcileDAGRunState(ctx, auth, workflow, run, nodeRuns); err != nil {
		return err
	}
	if err := s.notifyDAGRunChanged(ctx, run); err != nil {
		s.enqueueDAGRecovery(run)
	}
	return nil
}

func (s *DAGService) loadDAGRunWorkflow(run domain.DAGRun) (domain.DAGWorkflow, error) {
	workflow, err := s.store.GetDAG(run.TenantID, run.DAGID)
	if err != nil {
		return domain.DAGWorkflow{}, err
	}
	nodes, err := s.store.ListDAGNodes(run.TenantID, run.DAGID)
	if err != nil {
		return domain.DAGWorkflow{}, err
	}
	edges, err := s.store.ListDAGEdges(run.TenantID, run.DAGID)
	if err != nil {
		return domain.DAGWorkflow{}, err
	}
	workflow.Nodes = nodes
	workflow.Edges = edges
	return workflow, nil
}

func (s *DAGService) reconcileDAGRunState(ctx context.Context, auth AuthContext, workflow domain.DAGWorkflow, run domain.DAGRun, nodeRuns []domain.DAGNodeRun) error {
	nodeRunByNodeID := make(map[string]domain.DAGNodeRun, len(nodeRuns))
	for _, nodeRun := range nodeRuns {
		nodeRunByNodeID[nodeRun.DAGNodeID] = nodeRun
	}

	if err := s.refreshRunningDAGNodes(ctx, workflow, run, nodeRunByNodeID); err != nil {
		return err
	}
	if failed, summary := firstFailedDAGNodeRun(nodeRunByNodeID); failed {
		s.skipPendingDAGNodes(nodeRunByNodeID)
		s.finishDAGRun(workflow, run, domain.DAGRunStatusFailed, summary)
		return nil
	}
	if allDAGNodeRunsSucceeded(workflow.Nodes, nodeRunByNodeID) {
		s.finishDAGRun(workflow, run, domain.DAGRunStatusSuccess, "")
		return nil
	}

	readyNodes := readyPendingDAGNodes(workflow.Nodes, workflow.Edges, nodeRunByNodeID)
	if len(readyNodes) == 0 {
		if !hasRunningDAGNodeRun(nodeRunByNodeID) {
			s.skipPendingDAGNodes(nodeRunByNodeID)
			s.finishDAGRun(workflow, run, domain.DAGRunStatusFailed, "DAG 没有可继续执行的节点，请检查依赖状态")
		}
		return nil
	}

	results := s.triggerReadyDAGNodes(ctx, auth, run, readyNodes, nodeRunByNodeID)
	for _, result := range results {
		if result.nodeRun.ID != "" {
			nodeRunByNodeID[result.nodeRun.DAGNodeID] = result.nodeRun
		}
		if result.err != nil {
			if result.nodeRun.ID != "" {
				nodeRunByNodeID[result.nodeRun.DAGNodeID] = result.nodeRun
			}
			s.skipPendingDAGNodes(nodeRunByNodeID)
			s.finishDAGRun(workflow, run, domain.DAGRunStatusFailed, result.err.Error())
			return nil
		}
	}
	return nil
}

type dagNodeTriggerResult struct {
	nodeRun domain.DAGNodeRun
	err     error
}

func (s *DAGService) triggerReadyDAGNodes(ctx context.Context, auth AuthContext, run domain.DAGRun, nodes []domain.DAGNode, nodeRuns map[string]domain.DAGNodeRun) []dagNodeTriggerResult {
	results := make([]dagNodeTriggerResult, len(nodes))
	var wg sync.WaitGroup
	for i, node := range nodes {
		i, node := i, node
		nodeRun := nodeRuns[node.ID]
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := ctx.Err(); err != nil {
				results[i].err = err
				return
			}
			results[i].nodeRun, results[i].err = s.triggerDAGNode(auth, node, nodeRun, run.RunVariables)
		}()
	}
	wg.Wait()
	return results
}

func (s *DAGService) triggerDAGNode(auth AuthContext, node domain.DAGNode, nodeRun domain.DAGNodeRun, variables map[string]string) (domain.DAGNodeRun, error) {
	now := time.Now()
	claimed, ok, err := s.store.ClaimPendingDAGNodeRun(auth.CurrentTenantID, nodeRun.ID, now)
	if err != nil || !ok {
		return claimed, err
	}
	nodeRun = claimed

	release, err := s.jobs.ReleaseSyncWithVariables(auth, node.JobID, variables)
	if err != nil {
		return nodeRun, s.failDAGNode(&nodeRun, err)
	}
	runKey := manualRunKey(release.ID)
	if run, err := s.store.GetJobRunByKey(auth.CurrentTenantID, node.JobID, runKey); err != nil {
		return nodeRun, s.failDAGNode(&nodeRun, err)
	} else if run != nil {
		nodeRun.JobRunID = run.ID
		nodeRun.UpdatedAt = time.Now()
		if saved, err := s.store.SaveDAGNodeRun(nodeRun); err != nil {
			return nodeRun, s.failDAGNode(&nodeRun, err)
		} else {
			nodeRun = saved
		}
		return nodeRun, nil
	}

	return nodeRun, s.failDAGNode(&nodeRun, errors.New(dagNodeRunMissingRecordReason))
}

func (s *DAGService) refreshRunningDAGNodes(ctx context.Context, workflow domain.DAGWorkflow, run domain.DAGRun, nodeRuns map[string]domain.DAGNodeRun) error {
	for nodeID, nodeRun := range nodeRuns {
		if err := ctx.Err(); err != nil {
			return err
		}
		if nodeRun.Status != domain.DAGNodeRunStatusRunning {
			continue
		}
		node := dagNodeByID(workflow.Nodes, nodeID)
		if node.ID == "" {
			if err := s.saveFailedDAGNode(&nodeRun, errors.New("DAG 节点定义已不存在，运行终止")); err != nil {
				return err
			}
			nodeRuns[nodeID] = nodeRun
			continue
		}
		job, err := s.store.GetJob(run.TenantID, node.JobID)
		if err != nil {
			return err
		}
		if strings.TrimSpace(nodeRun.JobRunID) == "" {
			recovered, err := s.recoverUnboundDAGNode(ctx, run, nodeRun, job)
			if err != nil {
				return err
			}
			nodeRun = recovered
			nodeRuns[nodeID] = recovered
			if recovered.Status != domain.DAGNodeRunStatusRunning || strings.TrimSpace(recovered.JobRunID) == "" {
				continue
			}
		}
		jobRun, err := s.store.GetJobRunByID(run.TenantID, nodeRun.JobRunID)
		if err != nil {
			return err
		}
		if jobRun == nil {
			recovered, err := s.resetMissingDAGNodeForRetry(run, nodeRun)
			if err != nil {
				return err
			}
			nodeRuns[nodeID] = recovered
			continue
		}
		if !isTerminalJobRunStatus(jobRun.Status) {
			latestRun, err := s.latestTerminalJobRunForDAGNode(run.TenantID, nodeRun, *jobRun)
			if err != nil {
				return err
			}
			if latestRun != nil {
				saved, err := s.applyTerminalJobRunToDAGNode(nodeRun, *latestRun)
				if err != nil {
					return err
				}
				nodeRuns[nodeID] = saved
				continue
			}
			exists, err := s.jobs.runtimeResourceExists(ctx, job)
			if err != nil {
				return err
			}
			if !exists {
				recovered, err := s.resetMissingDAGNodeForRetry(run, nodeRun)
				if err != nil {
					return err
				}
				nodeRuns[nodeID] = recovered
				continue
			}
			if s.jobs != nil && s.jobs.runs != nil {
				s.jobs.runs.SyncJobBestEffort(ctx, job)
				refreshed, loadErr := s.store.GetJobRunByID(run.TenantID, nodeRun.JobRunID)
				if loadErr != nil {
					return loadErr
				}
				if refreshed == nil {
					recovered, resetErr := s.resetMissingDAGNodeForRetry(run, nodeRun)
					if resetErr != nil {
						return resetErr
					}
					nodeRuns[nodeID] = recovered
					continue
				}
				if isTerminalJobRunStatus(refreshed.Status) {
					saved, applyErr := s.applyTerminalJobRunToDAGNode(nodeRun, *refreshed)
					if applyErr != nil {
						return applyErr
					}
					nodeRuns[nodeID] = saved
				}
			}
			continue
		}
		saved, err := s.applyTerminalJobRunToDAGNode(nodeRun, *jobRun)
		if err != nil {
			return err
		}
		nodeRuns[nodeID] = saved
	}
	return nil
}

func (s *DAGService) latestTerminalJobRunForDAGNode(tenantID string, nodeRun domain.DAGNodeRun, boundRun domain.JobRun) (*domain.JobRun, error) {
	if s == nil || s.store == nil {
		return nil, nil
	}
	latest, err := s.store.GetLatestJobRunForJob(nodeRun.JobID)
	if err != nil {
		return nil, err
	}
	if latest == nil || latest.TenantID != tenantID || !shouldApplyLatestJobRunToDAGNode(nodeRun, boundRun, *latest) {
		return nil, nil
	}
	return latest, nil
}

func shouldApplyLatestJobRunToDAGNode(nodeRun domain.DAGNodeRun, boundRun domain.JobRun, latest domain.JobRun) bool {
	if !isTerminalJobRunStatus(latest.Status) {
		return false
	}
	if strings.TrimSpace(nodeRun.JobRunID) != "" && strings.TrimSpace(nodeRun.JobRunID) == strings.TrimSpace(latest.ID) {
		return true
	}
	if !boundRun.TriggeredAt.IsZero() && latest.TriggeredAt.Before(boundRun.TriggeredAt) {
		return false
	}
	if latest.Status == domain.JobRunStatusSuccess && !shouldReplaceBoundManualJobRun(boundRun, latest) {
		return false
	}
	return jobRunTriggeredAfterDAGNodeStart(nodeRun, latest)
}

func shouldReplaceBoundManualJobRun(boundRun domain.JobRun, latest domain.JobRun) bool {
	if !isManualRun(boundRun) || !isActiveRunStatus(boundRun.Status) || !isManualRun(latest) {
		return false
	}
	if boundRun.TriggeredAt.IsZero() {
		return true
	}
	return !latest.TriggeredAt.Before(boundRun.TriggeredAt)
}

func jobRunTriggeredAfterDAGNodeStart(nodeRun domain.DAGNodeRun, latest domain.JobRun) bool {
	baseline := nodeRun.CreatedAt
	if nodeRun.StartedAt != nil && !nodeRun.StartedAt.IsZero() {
		baseline = *nodeRun.StartedAt
	}
	if baseline.IsZero() {
		return true
	}
	return !latest.TriggeredAt.Add(observedRunMatchLeeway).Before(baseline)
}

func (s *DAGService) applyTerminalJobRunToDAGNode(nodeRun domain.DAGNodeRun, jobRun domain.JobRun) (domain.DAGNodeRun, error) {
	finishedAt := terminalJobRunFinishedAt(jobRun)
	nodeRun.JobRunID = jobRun.ID
	nodeRun.FinishedAt = &finishedAt
	nodeRun.UpdatedAt = time.Now()
	if jobRun.Status == domain.JobRunStatusSuccess {
		nodeRun.Status = domain.DAGNodeRunStatusSuccess
		nodeRun.ErrorSummary = ""
	} else {
		nodeRun.Status = domain.DAGNodeRunStatusFailed
		nodeRun.ErrorSummary = firstNonEmptyString(jobRun.ErrorSummary, "同步任务未成功完成")
	}
	return s.store.SaveDAGNodeRun(nodeRun)
}

func (s *DAGService) failDAGNode(nodeRun *domain.DAGNodeRun, cause error) error {
	if err := s.saveFailedDAGNode(nodeRun, cause); err != nil {
		return err
	}
	return cause
}

func (s *DAGService) saveFailedDAGNode(nodeRun *domain.DAGNodeRun, cause error) error {
	finishedAt := time.Now()
	nodeRun.Status = domain.DAGNodeRunStatusFailed
	nodeRun.FinishedAt = &finishedAt
	nodeRun.ErrorSummary = strings.TrimSpace(cause.Error())
	nodeRun.UpdatedAt = finishedAt
	if _, err := s.store.SaveDAGNodeRun(*nodeRun); err != nil {
		return err
	}
	return nil
}

func (s *DAGService) skipPendingDAGNodes(nodeRuns map[string]domain.DAGNodeRun) {
	now := time.Now()
	for id, nodeRun := range nodeRuns {
		if nodeRun.Status != domain.DAGNodeRunStatusPending {
			continue
		}
		nodeRun.Status = domain.DAGNodeRunStatusSkipped
		nodeRun.FinishedAt = &now
		nodeRun.UpdatedAt = now
		if s.store == nil {
			nodeRuns[id] = nodeRun
			continue
		}
		if _, err := s.store.SaveDAGNodeRun(nodeRun); err == nil {
			nodeRuns[id] = nodeRun
		}
	}
}

func (s *DAGService) finishDAGRun(workflow domain.DAGWorkflow, run domain.DAGRun, status domain.DAGRunStatus, summary string) {
	now := time.Now()
	run.Status = status
	run.FinishedAt = &now
	run.ErrorSummary = strings.TrimSpace(summary)
	run.UpdatedAt = now
	saved, changed, err := s.store.FinishRunningDAGRun(run)
	if err != nil || !changed {
		return
	}
	if saved.Status == domain.DAGRunStatusFailed {
		s.notifyDAGFailure(workflow, saved)
	}
}

func (s *DAGService) notifyDAGFailure(workflow domain.DAGWorkflow, run domain.DAGRun) {
	if s.alerts == nil || !s.alerts.Enabled() {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	nodeRuns, _ := s.store.ListDAGNodeRuns(workflow.TenantID, run.ID)
	input := alert.DAGFailure{
		Workflow: workflow,
		Run:      run,
		NodeRuns: nodeRuns,
	}
	if s.jobs != nil && s.jobs.ai != nil {
		if rootCause, err := s.jobs.ai.SummarizeDAGFailureAlert(ctx, input); err == nil {
			input.RootCause = rootCause
		}
	}
	_ = s.alerts.NotifyDAGFailure(ctx, input)
}

func topologicalDAGNodes(nodes []domain.DAGNode, edges []domain.DAGEdge) ([]domain.DAGNode, error) {
	nodeByID := make(map[string]domain.DAGNode, len(nodes))
	indegree := make(map[string]int, len(nodes))
	children := make(map[string][]string, len(nodes))
	for _, node := range nodes {
		nodeByID[node.ID] = node
		indegree[node.ID] = 0
	}
	for _, edge := range edges {
		if _, ok := nodeByID[edge.UpstreamNodeID]; !ok {
			return nil, errors.New("DAG 连线引用了不存在的上游节点")
		}
		if _, ok := nodeByID[edge.DownstreamNodeID]; !ok {
			return nil, errors.New("DAG 连线引用了不存在的下游节点")
		}
		children[edge.UpstreamNodeID] = append(children[edge.UpstreamNodeID], edge.DownstreamNodeID)
		indegree[edge.DownstreamNodeID]++
	}

	ready := make([]string, 0, len(nodes))
	for _, node := range nodes {
		if indegree[node.ID] == 0 {
			ready = append(ready, node.ID)
		}
	}

	ordered := make([]domain.DAGNode, 0, len(nodes))
	for len(ready) > 0 {
		current := ready[0]
		ready = ready[1:]
		ordered = append(ordered, nodeByID[current])
		for _, child := range children[current] {
			indegree[child]--
			if indegree[child] == 0 {
				ready = append(ready, child)
			}
		}
	}
	if len(ordered) != len(nodes) {
		return nil, errors.New("DAG 不能存在环形依赖")
	}
	return ordered, nil
}

func upstreamsCompleted(nodeID string, edges []domain.DAGEdge, completed map[string]struct{}) bool {
	for _, edge := range edges {
		if edge.DownstreamNodeID != nodeID {
			continue
		}
		if _, ok := completed[edge.UpstreamNodeID]; !ok {
			return false
		}
	}
	return true
}

func readyPendingDAGNodes(nodes []domain.DAGNode, edges []domain.DAGEdge, nodeRuns map[string]domain.DAGNodeRun) []domain.DAGNode {
	ready := make([]domain.DAGNode, 0, len(nodes))
	for _, node := range nodes {
		nodeRun, ok := nodeRuns[node.ID]
		if !ok || nodeRun.Status != domain.DAGNodeRunStatusPending {
			continue
		}
		if upstreamsSucceeded(node.ID, edges, nodeRuns) {
			ready = append(ready, node)
		}
	}
	return ready
}

func upstreamsSucceeded(nodeID string, edges []domain.DAGEdge, nodeRuns map[string]domain.DAGNodeRun) bool {
	for _, edge := range edges {
		if edge.DownstreamNodeID != nodeID {
			continue
		}
		upstream, ok := nodeRuns[edge.UpstreamNodeID]
		if !ok || !dagNodeRunSatisfiesDependency(upstream.Status) {
			return false
		}
	}
	return true
}

func hasRunningDAGNodeRun(nodeRuns map[string]domain.DAGNodeRun) bool {
	for _, nodeRun := range nodeRuns {
		if nodeRun.Status == domain.DAGNodeRunStatusRunning {
			return true
		}
	}
	return false
}

func allDAGNodeRunsSucceeded(nodes []domain.DAGNode, nodeRuns map[string]domain.DAGNodeRun) bool {
	if len(nodes) == 0 {
		return false
	}
	for _, node := range nodes {
		nodeRun, ok := nodeRuns[node.ID]
		if !ok || !dagNodeRunCountsAsCompleted(nodeRun.Status) {
			return false
		}
	}
	return true
}

func firstFailedDAGNodeRun(nodeRuns map[string]domain.DAGNodeRun) (bool, string) {
	for _, nodeRun := range nodeRuns {
		if nodeRun.Status != domain.DAGNodeRunStatusFailed {
			continue
		}
		return true, firstNonEmptyString(nodeRun.ErrorSummary, "DAG 节点执行失败")
	}
	return false, ""
}

func terminalJobRunFinishedAt(run domain.JobRun) time.Time {
	if run.FinishedAt != nil && !run.FinishedAt.IsZero() {
		return *run.FinishedAt
	}
	if !run.UpdatedAt.IsZero() {
		return run.UpdatedAt
	}
	return time.Now()
}

func dagNodeByID(nodes []domain.DAGNode, id string) domain.DAGNode {
	for _, node := range nodes {
		if node.ID == id {
			return node
		}
	}
	return domain.DAGNode{}
}

func orderedDAGNodeIDs(nodes []domain.DAGNode, selected map[string]struct{}) []string {
	ids := make([]string, 0, len(selected))
	for _, node := range nodes {
		if _, ok := selected[node.ID]; ok {
			ids = append(ids, node.ID)
		}
	}
	return ids
}

func systemDAGAuth(run domain.DAGRun) AuthContext {
	tenantID := strings.TrimSpace(run.TenantID)
	if tenantID == "" {
		tenantID = domain.PlatformTenantID
	}
	return AuthContext{
		User: AuthUser{
			ID:          "system:dag-reconciler",
			Username:    "dag-reconciler",
			DisplayName: "DAG Reconciler",
		},
		GlobalRole:        domain.GlobalRoleSuperAdmin,
		CurrentTenantID:   tenantID,
		CurrentTenantRole: domain.TenantRoleAdmin,
	}
}

func isTerminalJobRunStatus(status domain.JobRunStatus) bool {
	return status == domain.JobRunStatusSuccess ||
		status == domain.JobRunStatusFailed ||
		status == domain.JobRunStatusCanceled ||
		status == domain.JobRunStatusOffline
}

func dagNodeRunSatisfiesDependency(status domain.DAGNodeRunStatus) bool {
	return status == domain.DAGNodeRunStatusSuccess || status == domain.DAGNodeRunStatusBypassed
}

func dagNodeRunCountsAsCompleted(status domain.DAGNodeRunStatus) bool {
	return dagNodeRunSatisfiesDependency(status)
}

func dagRunParticipatingNodeIDs(nodes []domain.DAGNode, edges []domain.DAGEdge, startNodeID string) (map[string]struct{}, error) {
	all := make(map[string]struct{}, len(nodes))
	nodeByID := make(map[string]domain.DAGNode, len(nodes))
	childrenByNodeID := make(map[string][]string, len(nodes))
	parentsByNodeID := make(map[string][]string, len(nodes))

	for _, node := range nodes {
		all[node.ID] = struct{}{}
		nodeByID[node.ID] = node
	}
	if strings.TrimSpace(startNodeID) == "" {
		return all, nil
	}
	if _, ok := nodeByID[startNodeID]; !ok {
		return nil, errors.New("指定的 DAG 起跑节点不存在")
	}
	for _, edge := range edges {
		childrenByNodeID[edge.UpstreamNodeID] = append(childrenByNodeID[edge.UpstreamNodeID], edge.DownstreamNodeID)
		parentsByNodeID[edge.DownstreamNodeID] = append(parentsByNodeID[edge.DownstreamNodeID], edge.UpstreamNodeID)
	}

	participating := make(map[string]struct{}, len(nodes))
	stack := []string{startNodeID}
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if _, seen := participating[current]; seen {
			continue
		}
		participating[current] = struct{}{}
		stack = append(stack, childrenByNodeID[current]...)
	}

	queue := make([]string, 0, len(participating))
	for nodeID := range participating {
		if nodeID == startNodeID {
			continue
		}
		queue = append(queue, nodeID)
	}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, parentID := range parentsByNodeID[current] {
			if _, seen := participating[parentID]; seen {
				continue
			}
			participating[parentID] = struct{}{}
			if parentID != startNodeID {
				queue = append(queue, parentID)
			}
		}
	}
	return participating, nil
}

func normalizeDAGGraphInput(input SaveDAGGraphInput) (SaveDAGGraphInput, error) {
	nodeIDs := make(map[string]struct{}, len(input.Nodes))
	nodes := make([]DAGNodeInput, 0, len(input.Nodes))
	for _, node := range input.Nodes {
		node.ID = strings.TrimSpace(node.ID)
		node.JobID = strings.TrimSpace(node.JobID)
		if node.ID == "" {
			node.ID = store.NewID("dnode")
		}
		if node.JobID == "" {
			return SaveDAGGraphInput{}, errors.New("DAG 节点必须选择同步任务")
		}
		if _, exists := nodeIDs[node.ID]; exists {
			return SaveDAGGraphInput{}, errors.New("DAG 节点 ID 重复")
		}
		nodeIDs[node.ID] = struct{}{}
		nodes = append(nodes, node)
	}

	edgeKeys := make(map[string]struct{}, len(input.Edges))
	edges := make([]DAGEdgeInput, 0, len(input.Edges))
	for _, edge := range input.Edges {
		edge.ID = strings.TrimSpace(edge.ID)
		edge.UpstreamNodeID = strings.TrimSpace(edge.UpstreamNodeID)
		edge.DownstreamNodeID = strings.TrimSpace(edge.DownstreamNodeID)
		if edge.UpstreamNodeID == "" || edge.DownstreamNodeID == "" {
			return SaveDAGGraphInput{}, errors.New("DAG 连线缺少上下游节点")
		}
		if edge.UpstreamNodeID == edge.DownstreamNodeID {
			return SaveDAGGraphInput{}, errors.New("DAG 节点不能连接到自身")
		}
		if _, ok := nodeIDs[edge.UpstreamNodeID]; !ok {
			return SaveDAGGraphInput{}, errors.New("DAG 连线引用了不存在的上游节点")
		}
		if _, ok := nodeIDs[edge.DownstreamNodeID]; !ok {
			return SaveDAGGraphInput{}, errors.New("DAG 连线引用了不存在的下游节点")
		}
		key := edge.UpstreamNodeID + "->" + edge.DownstreamNodeID
		if _, exists := edgeKeys[key]; exists {
			continue
		}
		edgeKeys[key] = struct{}{}
		if edge.ID == "" {
			edge.ID = store.NewID("dedge")
		}
		edges = append(edges, edge)
	}

	return SaveDAGGraphInput{Nodes: nodes, Edges: edges}, nil
}

func detectDAGCycle(nodes []DAGNodeInput, edges []DAGEdgeInput) error {
	graph := make(map[string][]string, len(nodes))
	for _, node := range nodes {
		graph[node.ID] = []string{}
	}
	for _, edge := range edges {
		graph[edge.UpstreamNodeID] = append(graph[edge.UpstreamNodeID], edge.DownstreamNodeID)
	}

	visiting := map[string]bool{}
	visited := map[string]bool{}
	var visit func(string) bool
	visit = func(id string) bool {
		if visiting[id] {
			return true
		}
		if visited[id] {
			return false
		}
		visiting[id] = true
		for _, next := range graph[id] {
			if visit(next) {
				return true
			}
		}
		visiting[id] = false
		visited[id] = true
		return false
	}
	for _, node := range nodes {
		if visit(node.ID) {
			return errors.New("DAG 不能存在环形依赖")
		}
	}
	return nil
}
