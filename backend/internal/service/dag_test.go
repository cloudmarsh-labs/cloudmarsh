package service

import (
	"testing"

	"lakehouse-platform/backend/internal/domain"
)

func TestDetectDAGCycleRejectsCircularDependency(t *testing.T) {
	input := SaveDAGGraphInput{
		Nodes: []DAGNodeInput{
			{ID: "a", JobID: "job-a"},
			{ID: "b", JobID: "job-b"},
			{ID: "c", JobID: "job-c"},
		},
		Edges: []DAGEdgeInput{
			{UpstreamNodeID: "a", DownstreamNodeID: "b"},
			{UpstreamNodeID: "b", DownstreamNodeID: "c"},
			{UpstreamNodeID: "c", DownstreamNodeID: "a"},
		},
	}

	normalized, err := normalizeDAGGraphInput(input)
	if err != nil {
		t.Fatalf("normalizeDAGGraphInput() error = %v", err)
	}
	if err := detectDAGCycle(normalized.Nodes, normalized.Edges); err == nil {
		t.Fatal("detectDAGCycle() should reject circular DAG")
	}
}

func TestDetectDAGCycleAllowsFanInFanOut(t *testing.T) {
	input := SaveDAGGraphInput{
		Nodes: []DAGNodeInput{
			{ID: "ods-a", JobID: "job-a"},
			{ID: "ods-b", JobID: "job-b"},
			{ID: "dwd", JobID: "job-c"},
			{ID: "ads-a", JobID: "job-d"},
			{ID: "ads-b", JobID: "job-e"},
		},
		Edges: []DAGEdgeInput{
			{UpstreamNodeID: "ods-a", DownstreamNodeID: "dwd"},
			{UpstreamNodeID: "ods-b", DownstreamNodeID: "dwd"},
			{UpstreamNodeID: "dwd", DownstreamNodeID: "ads-a"},
			{UpstreamNodeID: "dwd", DownstreamNodeID: "ads-b"},
		},
	}

	normalized, err := normalizeDAGGraphInput(input)
	if err != nil {
		t.Fatalf("normalizeDAGGraphInput() error = %v", err)
	}
	if err := detectDAGCycle(normalized.Nodes, normalized.Edges); err != nil {
		t.Fatalf("detectDAGCycle() error = %v", err)
	}
}

func TestNormalizeDAGGraphInputRejectsUnknownEdgeNode(t *testing.T) {
	_, err := normalizeDAGGraphInput(SaveDAGGraphInput{
		Nodes: []DAGNodeInput{{ID: "a", JobID: "job-a"}},
		Edges: []DAGEdgeInput{{UpstreamNodeID: "a", DownstreamNodeID: "missing"}},
	})
	if err == nil {
		t.Fatal("normalizeDAGGraphInput() should reject edges that reference missing nodes")
	}
}

func TestTopologicalDAGNodesOrdersUpstreamsFirst(t *testing.T) {
	nodes := []domain.DAGNode{
		{ID: "extract", JobID: "job-a"},
		{ID: "dwd", JobID: "job-b"},
		{ID: "ads", JobID: "job-c"},
	}
	edges := []domain.DAGEdge{
		{UpstreamNodeID: "extract", DownstreamNodeID: "dwd"},
		{UpstreamNodeID: "dwd", DownstreamNodeID: "ads"},
	}

	ordered, err := topologicalDAGNodes(nodes, edges)
	if err != nil {
		t.Fatalf("topologicalDAGNodes() error = %v", err)
	}
	if got := []string{ordered[0].ID, ordered[1].ID, ordered[2].ID}; got[0] != "extract" || got[1] != "dwd" || got[2] != "ads" {
		t.Fatalf("topologicalDAGNodes() order = %v", got)
	}
}

func TestShouldHaveDAGCronJobRequiresActiveStatus(t *testing.T) {
	base := domain.DAGWorkflow{
		Schedule: domain.ScheduleSpec{Enabled: true, Cron: "0 * * * *"},
	}

	cases := []struct {
		name     string
		status   domain.DAGStatus
		expected bool
	}{
		{name: "draft disabled", status: domain.DAGStatusDraft, expected: false},
		{name: "paused disabled", status: domain.DAGStatusPaused, expected: false},
		{name: "active enabled", status: domain.DAGStatusActive, expected: true},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			workflow := base
			workflow.Status = tt.status
			if got := shouldHaveDAGCronJob(workflow); got != tt.expected {
				t.Fatalf("shouldHaveDAGCronJob() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestSkipPendingDAGNodesLeavesCompletedAndFailedNodesAlone(t *testing.T) {
	service := &DAGService{}
	nodeRuns := map[string]domain.DAGNodeRun{
		"failed":  {DAGNodeID: "failed", Status: domain.DAGNodeRunStatusFailed},
		"pending": {DAGNodeID: "pending", Status: domain.DAGNodeRunStatusPending},
		"success": {DAGNodeID: "success", Status: domain.DAGNodeRunStatusSuccess},
	}

	service.skipPendingDAGNodes(nodeRuns)

	if nodeRuns["pending"].Status != domain.DAGNodeRunStatusSkipped {
		t.Fatalf("pending node status = %s, want skipped", nodeRuns["pending"].Status)
	}
	if nodeRuns["failed"].Status != domain.DAGNodeRunStatusFailed {
		t.Fatalf("failed node status = %s, want failed", nodeRuns["failed"].Status)
	}
	if nodeRuns["success"].Status != domain.DAGNodeRunStatusSuccess {
		t.Fatalf("success node status = %s, want success", nodeRuns["success"].Status)
	}
}
