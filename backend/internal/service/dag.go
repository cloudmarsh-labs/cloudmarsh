package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/alert"
	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type DAGService struct {
	store  *store.Repository
	jobs   *JobService
	alerts *alert.Service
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
	dagRunPollInterval = 15 * time.Second
	dagRunMaxWait      = 6 * time.Hour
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
	dagIDs := make([]string, 0, len(workflows))
	for _, workflow := range workflows {
		dagIDs = append(dagIDs, workflow.ID)
	}
	lastRuns, err := s.store.LatestDAGRunsByDAGIDs(auth.CurrentTenantID, dagIDs)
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

func (s *DAGService) RunOnce(auth AuthContext, id string) (domain.DAGRun, error) {
	run, workflow, nodeRuns, err := s.startDAGRun(auth, id, "manual")
	if err != nil {
		return domain.DAGRun{}, err
	}
	go s.executeDAGRun(auth, workflow, run, nodeRuns)
	return run, nil
}

func (s *DAGService) RunOnceSync(auth AuthContext, id string, trigger string) (domain.DAGRun, error) {
	run, workflow, nodeRuns, err := s.startDAGRun(auth, id, trigger)
	if err != nil {
		return domain.DAGRun{}, err
	}
	s.executeDAGRun(auth, workflow, run, nodeRuns)
	latestRuns, err := s.store.LatestDAGRunsByDAGIDs(auth.CurrentTenantID, []string{id})
	if err != nil {
		return domain.DAGRun{}, err
	}
	if latest, ok := latestRuns[id]; ok && latest.ID == run.ID {
		return latest, nil
	}
	return run, nil
}

func (s *DAGService) startDAGRun(auth AuthContext, id string, trigger string) (domain.DAGRun, domain.DAGWorkflow, []domain.DAGNodeRun, error) {
	if s.jobs == nil {
		return domain.DAGRun{}, domain.DAGWorkflow{}, nil, errors.New("DAG 运行服务未初始化")
	}
	workflow, err := s.Get(auth, id)
	if err != nil {
		return domain.DAGRun{}, domain.DAGWorkflow{}, nil, err
	}
	if len(workflow.Nodes) == 0 {
		return domain.DAGRun{}, domain.DAGWorkflow{}, nil, errors.New("DAG 至少需要一个同步任务节点才能运行")
	}
	if workflow.Status != domain.DAGStatusActive {
		return domain.DAGRun{}, domain.DAGWorkflow{}, nil, errors.New("DAG 只有启用状态才允许运行，请先将状态改为启用")
	}
	for _, node := range workflow.Nodes {
		if node.Job == nil {
			return domain.DAGRun{}, domain.DAGWorkflow{}, nil, errors.New("DAG 节点引用的同步任务不存在")
		}
		if node.Job.Schedule.Enabled {
			return domain.DAGRun{}, domain.DAGWorkflow{}, nil, fmt.Errorf("任务“%s”已启用独立调度，运行 DAG 前请先关闭该任务调度", node.Job.Name)
		}
	}
	if _, err := topologicalDAGNodes(workflow.Nodes, workflow.Edges); err != nil {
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
		TriggeredAt:   now,
		StartedAt:     &startedAt,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if _, err := s.store.SaveDAGRun(run); err != nil {
		return domain.DAGRun{}, domain.DAGWorkflow{}, nil, err
	}

	nodeRuns := make([]domain.DAGNodeRun, 0, len(workflow.Nodes))
	for _, node := range workflow.Nodes {
		nodeRun := domain.DAGNodeRun{
			ID:            store.NewID("dnrun"),
			DAGRunID:      run.ID,
			TenantID:      workflow.TenantID,
			ResourceScope: workflow.ResourceScope,
			DAGNodeID:     node.ID,
			JobID:         node.JobID,
			Status:        domain.DAGNodeRunStatusPending,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		saved, err := s.store.SaveDAGNodeRun(nodeRun)
		if err != nil {
			return domain.DAGRun{}, domain.DAGWorkflow{}, nil, err
		}
		nodeRuns = append(nodeRuns, saved)
	}

	return run, workflow, nodeRuns, nil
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
	for i := range nodes {
		job, err := s.store.GetJob(auth.CurrentTenantID, nodes[i].JobID)
		if err == nil {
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

func (s *DAGService) executeDAGRun(auth AuthContext, workflow domain.DAGWorkflow, run domain.DAGRun, nodeRuns []domain.DAGNodeRun) {
	nodeRunByNodeID := make(map[string]domain.DAGNodeRun, len(nodeRuns))
	for _, nodeRun := range nodeRuns {
		nodeRunByNodeID[nodeRun.DAGNodeID] = nodeRun
	}

	orderedNodes, err := topologicalDAGNodes(workflow.Nodes, workflow.Edges)
	if err != nil {
		s.finishDAGRun(workflow, run, domain.DAGRunStatusFailed, err.Error())
		return
	}
	completed := make(map[string]struct{}, len(orderedNodes))
	for _, node := range orderedNodes {
		if !upstreamsCompleted(node.ID, workflow.Edges, completed) {
			continue
		}
		nodeRun := nodeRunByNodeID[node.ID]
		if err := s.executeDAGNode(auth, node, &nodeRun); err != nil {
			nodeRunByNodeID[node.ID] = nodeRun
			s.skipPendingDAGNodes(nodeRunByNodeID)
			s.finishDAGRun(workflow, run, domain.DAGRunStatusFailed, err.Error())
			return
		}
		nodeRunByNodeID[node.ID] = nodeRun
		completed[node.ID] = struct{}{}
	}
	s.finishDAGRun(workflow, run, domain.DAGRunStatusSuccess, "")
}

func (s *DAGService) executeDAGNode(auth AuthContext, node domain.DAGNode, nodeRun *domain.DAGNodeRun) error {
	now := time.Now()
	nodeRun.Status = domain.DAGNodeRunStatusRunning
	nodeRun.StartedAt = &now
	nodeRun.UpdatedAt = now
	if _, err := s.store.SaveDAGNodeRun(*nodeRun); err != nil {
		return err
	}

	release, err := s.jobs.Release(auth, node.JobID)
	if err != nil {
		return s.failDAGNode(nodeRun, err)
	}

	jobRun, err := s.waitJobRunTerminal(auth, node.JobID, manualRunKey(release.ID))
	if err != nil {
		return s.failDAGNode(nodeRun, err)
	}
	if jobRun == nil || jobRun.Status != domain.JobRunStatusSuccess {
		reason := "同步任务未成功完成"
		if jobRun != nil {
			nodeRun.JobRunID = jobRun.ID
			if strings.TrimSpace(jobRun.ErrorSummary) != "" {
				reason = jobRun.ErrorSummary
			}
		}
		return s.failDAGNode(nodeRun, errors.New(reason))
	}

	finishedAt := time.Now()
	nodeRun.Status = domain.DAGNodeRunStatusSuccess
	nodeRun.JobRunID = jobRun.ID
	nodeRun.FinishedAt = &finishedAt
	nodeRun.UpdatedAt = finishedAt
	_, err = s.store.SaveDAGNodeRun(*nodeRun)
	return err
}

func (s *DAGService) waitJobRunTerminal(auth AuthContext, jobID string, runKey string) (*domain.JobRun, error) {
	deadline := time.Now().Add(dagRunMaxWait)
	ticker := time.NewTicker(dagRunPollInterval)
	defer ticker.Stop()

	for {
		job, err := s.store.GetJob(auth.CurrentTenantID, jobID)
		if err != nil {
			return nil, err
		}
		if s.jobs.runs != nil {
			s.jobs.runs.SyncJobBestEffort(context.Background(), job)
		}
		run, err := s.store.GetJobRunByKey(auth.CurrentTenantID, jobID, runKey)
		if err != nil {
			return nil, err
		}
		if run != nil && isTerminalJobRunStatus(run.Status) {
			return run, nil
		}
		if time.Now().After(deadline) {
			return run, errors.New("等待同步任务完成超时")
		}
		<-ticker.C
	}
}

func (s *DAGService) failDAGNode(nodeRun *domain.DAGNodeRun, cause error) error {
	finishedAt := time.Now()
	nodeRun.Status = domain.DAGNodeRunStatusFailed
	nodeRun.FinishedAt = &finishedAt
	nodeRun.ErrorSummary = strings.TrimSpace(cause.Error())
	nodeRun.UpdatedAt = finishedAt
	if _, err := s.store.SaveDAGNodeRun(*nodeRun); err != nil {
		return err
	}
	return cause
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
	saved, err := s.store.SaveDAGRun(run)
	if err != nil {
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

func isTerminalJobRunStatus(status domain.JobRunStatus) bool {
	return status == domain.JobRunStatusSuccess ||
		status == domain.JobRunStatusFailed ||
		status == domain.JobRunStatusCanceled ||
		status == domain.JobRunStatusOffline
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
