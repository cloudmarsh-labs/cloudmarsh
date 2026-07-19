package service

import "lakehouse-platform/backend/internal/domain"

type DAGRuntimeSnapshot struct {
	DAGID     string                   `json:"dagId"`
	DAGStatus domain.DAGStatus         `json:"dagStatus"`
	RunStatus domain.DAGRunStatus      `json:"runStatus,omitempty"`
	Nodes     []DAGNodeRuntimeSnapshot `json:"nodes"`
}

type DAGNodeRuntimeSnapshot struct {
	DAGNodeID string           `json:"dagNodeId"`
	JobID     string           `json:"jobId"`
	JobStatus domain.JobStatus `json:"jobStatus,omitempty"`
	RunStatus string           `json:"runStatus"`
}

func (s *DAGService) Runtime(auth AuthContext, id string) (DAGRuntimeSnapshot, error) {
	workflow, err := s.store.GetDAG(auth.CurrentTenantID, id)
	if err != nil {
		return DAGRuntimeSnapshot{}, err
	}
	nodes, err := s.store.ListDAGNodes(auth.CurrentTenantID, workflow.ID)
	if err != nil {
		return DAGRuntimeSnapshot{}, err
	}

	jobIDs := make([]string, 0, len(nodes))
	for _, node := range nodes {
		jobIDs = append(jobIDs, node.JobID)
	}
	jobs, err := s.store.JobSummariesByIDs(auth.CurrentTenantID, jobIDs)
	if err != nil {
		return DAGRuntimeSnapshot{}, err
	}
	latestJobRuns, err := s.store.LatestJobRunsByJobIDs(auth.CurrentTenantID, jobIDs)
	if err != nil {
		return DAGRuntimeSnapshot{}, err
	}

	result := DAGRuntimeSnapshot{
		DAGID:     workflow.ID,
		DAGStatus: workflow.Status,
		Nodes:     make([]DAGNodeRuntimeSnapshot, 0, len(nodes)),
	}
	nodeRunsByNodeID := make(map[string]domain.DAGNodeRun, len(nodes))
	latestRuns, err := s.store.LatestDAGRunsByDAGIDs(auth.CurrentTenantID, []string{workflow.ID})
	if err != nil {
		return DAGRuntimeSnapshot{}, err
	}
	if latestRun, ok := latestRuns[workflow.ID]; ok {
		result.RunStatus = latestRun.Status
		nodeRuns, err := s.store.ListDAGNodeRuns(auth.CurrentTenantID, latestRun.ID)
		if err != nil {
			return DAGRuntimeSnapshot{}, err
		}
		for _, nodeRun := range nodeRuns {
			nodeRunsByNodeID[nodeRun.DAGNodeID] = nodeRun
		}
	}

	for _, node := range nodes {
		job := jobs[node.JobID]
		nodeRun, hasNodeRun := nodeRunsByNodeID[node.ID]
		latestJobRun, hasLatestJobRun := latestJobRuns[node.JobID]
		result.Nodes = append(result.Nodes, DAGNodeRuntimeSnapshot{
			DAGNodeID: node.ID,
			JobID:     node.JobID,
			JobStatus: job.Status,
			RunStatus: dagNodeCardRunStatus(nodeRun, hasNodeRun, latestJobRun, hasLatestJobRun, job.Status),
		})
	}
	return result, nil
}

func dagNodeCardRunStatus(
	nodeRun domain.DAGNodeRun,
	hasNodeRun bool,
	latestJobRun domain.JobRun,
	hasLatestJobRun bool,
	jobStatus domain.JobStatus,
) string {
	if hasNodeRun && nodeRun.Status != domain.DAGNodeRunStatusRunning {
		return string(nodeRun.Status)
	}
	if hasNodeRun && nodeRun.Status == domain.DAGNodeRunStatusRunning && hasLatestJobRun &&
		(latestJobRun.Status == domain.JobRunStatusFailed ||
			latestJobRun.Status == domain.JobRunStatusCanceled ||
			latestJobRun.Status == domain.JobRunStatusOffline) &&
		(nodeRun.JobRunID == latestJobRun.ID || jobRunTriggeredAfterDAGNodeStart(nodeRun, latestJobRun)) {
		return string(latestJobRun.Status)
	}
	if !hasNodeRun && hasLatestJobRun {
		return string(latestJobRun.Status)
	}
	if hasNodeRun && nodeRun.JobRunID != "" && hasLatestJobRun && nodeRun.JobRunID == latestJobRun.ID {
		return string(latestJobRun.Status)
	}
	if jobStatus == domain.JobStatusPaused || jobStatus == domain.JobStatusDraft {
		return string(jobStatus)
	}
	if hasNodeRun {
		return string(nodeRun.Status)
	}
	return "idle"
}
