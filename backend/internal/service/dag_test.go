package service

import (
	"testing"
	"time"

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

func TestReadyPendingDAGNodesSupportsFanOutAndFanIn(t *testing.T) {
	nodes := []domain.DAGNode{
		{ID: "root", JobID: "job-root"},
		{ID: "left", JobID: "job-left"},
		{ID: "right", JobID: "job-right"},
		{ID: "join", JobID: "job-join"},
	}
	edges := []domain.DAGEdge{
		{UpstreamNodeID: "root", DownstreamNodeID: "left"},
		{UpstreamNodeID: "root", DownstreamNodeID: "right"},
		{UpstreamNodeID: "left", DownstreamNodeID: "join"},
		{UpstreamNodeID: "right", DownstreamNodeID: "join"},
	}
	nodeRuns := map[string]domain.DAGNodeRun{
		"root":  {DAGNodeID: "root", Status: domain.DAGNodeRunStatusSuccess},
		"left":  {DAGNodeID: "left", Status: domain.DAGNodeRunStatusPending},
		"right": {DAGNodeID: "right", Status: domain.DAGNodeRunStatusPending},
		"join":  {DAGNodeID: "join", Status: domain.DAGNodeRunStatusPending},
	}

	ready := readyPendingDAGNodes(nodes, edges, nodeRuns)
	if len(ready) != 2 || ready[0].ID != "left" || ready[1].ID != "right" {
		t.Fatalf("readyPendingDAGNodes() = %v, want left and right", ready)
	}

	nodeRuns["left"] = domain.DAGNodeRun{DAGNodeID: "left", Status: domain.DAGNodeRunStatusSuccess}
	nodeRuns["right"] = domain.DAGNodeRun{DAGNodeID: "right", Status: domain.DAGNodeRunStatusRunning}
	if ready := readyPendingDAGNodes(nodes, edges, nodeRuns); len(ready) != 0 {
		t.Fatalf("readyPendingDAGNodes() = %v, want join blocked until both upstreams succeed", ready)
	}

	nodeRuns["right"] = domain.DAGNodeRun{DAGNodeID: "right", Status: domain.DAGNodeRunStatusSuccess}
	ready = readyPendingDAGNodes(nodes, edges, nodeRuns)
	if len(ready) != 1 || ready[0].ID != "join" {
		t.Fatalf("readyPendingDAGNodes() = %v, want join", ready)
	}
}

func TestReadyPendingDAGNodesAllowsBypassedUpstreams(t *testing.T) {
	nodes := []domain.DAGNode{
		{ID: "left", JobID: "job-left"},
		{ID: "right", JobID: "job-right"},
		{ID: "join", JobID: "job-join"},
	}
	edges := []domain.DAGEdge{
		{UpstreamNodeID: "left", DownstreamNodeID: "join"},
		{UpstreamNodeID: "right", DownstreamNodeID: "join"},
	}
	nodeRuns := map[string]domain.DAGNodeRun{
		"left":  {DAGNodeID: "left", Status: domain.DAGNodeRunStatusSuccess},
		"right": {DAGNodeID: "right", Status: domain.DAGNodeRunStatusBypassed},
		"join":  {DAGNodeID: "join", Status: domain.DAGNodeRunStatusPending},
	}

	ready := readyPendingDAGNodes(nodes, edges, nodeRuns)
	if len(ready) != 1 || ready[0].ID != "join" {
		t.Fatalf("readyPendingDAGNodes() = %v, want join", ready)
	}
}

func TestAllDAGNodeRunsSucceededRequiresEveryNode(t *testing.T) {
	nodes := []domain.DAGNode{
		{ID: "extract"},
		{ID: "load"},
	}
	nodeRuns := map[string]domain.DAGNodeRun{
		"extract": {DAGNodeID: "extract", Status: domain.DAGNodeRunStatusSuccess},
		"load":    {DAGNodeID: "load", Status: domain.DAGNodeRunStatusPending},
	}
	if allDAGNodeRunsSucceeded(nodes, nodeRuns) {
		t.Fatal("allDAGNodeRunsSucceeded() should require every node to succeed")
	}

	nodeRuns["load"] = domain.DAGNodeRun{DAGNodeID: "load", Status: domain.DAGNodeRunStatusSuccess}
	if !allDAGNodeRunsSucceeded(nodes, nodeRuns) {
		t.Fatal("allDAGNodeRunsSucceeded() should accept all-success node runs")
	}
}

func TestAllDAGNodeRunsSucceededTreatsBypassedNodesAsComplete(t *testing.T) {
	nodes := []domain.DAGNode{
		{ID: "extract"},
		{ID: "load"},
	}
	nodeRuns := map[string]domain.DAGNodeRun{
		"extract": {DAGNodeID: "extract", Status: domain.DAGNodeRunStatusSuccess},
		"load":    {DAGNodeID: "load", Status: domain.DAGNodeRunStatusBypassed},
	}
	if !allDAGNodeRunsSucceeded(nodes, nodeRuns) {
		t.Fatal("allDAGNodeRunsSucceeded() should accept bypassed nodes as complete")
	}
}

func TestDagRunParticipatingNodeIDsReturnsAllNodesWithoutStartNode(t *testing.T) {
	nodes := []domain.DAGNode{
		{ID: "a"},
		{ID: "b"},
		{ID: "c"},
	}
	edges := []domain.DAGEdge{{UpstreamNodeID: "a", DownstreamNodeID: "b"}}

	participating, err := dagRunParticipatingNodeIDs(nodes, edges, "")
	if err != nil {
		t.Fatalf("dagRunParticipatingNodeIDs() error = %v", err)
	}
	if len(participating) != len(nodes) {
		t.Fatalf("dagRunParticipatingNodeIDs() count = %d, want %d", len(participating), len(nodes))
	}
}

func TestDagRunParticipatingNodeIDsExpandsRequiredSiblingBranchesOnly(t *testing.T) {
	nodes := []domain.DAGNode{
		{ID: "a"},
		{ID: "b"},
		{ID: "join"},
		{ID: "leaf"},
		{ID: "other"},
	}
	edges := []domain.DAGEdge{
		{UpstreamNodeID: "a", DownstreamNodeID: "join"},
		{UpstreamNodeID: "b", DownstreamNodeID: "join"},
		{UpstreamNodeID: "join", DownstreamNodeID: "leaf"},
		{UpstreamNodeID: "b", DownstreamNodeID: "other"},
	}

	participating, err := dagRunParticipatingNodeIDs(nodes, edges, "a")
	if err != nil {
		t.Fatalf("dagRunParticipatingNodeIDs() error = %v", err)
	}

	expected := map[string]struct{}{
		"a":    {},
		"b":    {},
		"join": {},
		"leaf": {},
	}
	if len(participating) != len(expected) {
		t.Fatalf("dagRunParticipatingNodeIDs() count = %d, want %d", len(participating), len(expected))
	}
	for nodeID := range expected {
		if _, ok := participating[nodeID]; !ok {
			t.Fatalf("dagRunParticipatingNodeIDs() missing %s", nodeID)
		}
	}
	if _, ok := participating["other"]; ok {
		t.Fatal("dagRunParticipatingNodeIDs() should not include unrelated sibling descendants")
	}
}

func TestDagRunParticipatingNodeIDsTreatsSelectedNodeAsRunRoot(t *testing.T) {
	nodes := []domain.DAGNode{
		{ID: "left"},
		{ID: "right"},
		{ID: "join"},
	}
	edges := []domain.DAGEdge{
		{UpstreamNodeID: "left", DownstreamNodeID: "join"},
		{UpstreamNodeID: "right", DownstreamNodeID: "join"},
	}

	participating, err := dagRunParticipatingNodeIDs(nodes, edges, "join")
	if err != nil {
		t.Fatalf("dagRunParticipatingNodeIDs() error = %v", err)
	}
	if len(participating) != 1 {
		t.Fatalf("dagRunParticipatingNodeIDs() count = %d, want 1", len(participating))
	}
	if _, ok := participating["join"]; !ok {
		t.Fatal("dagRunParticipatingNodeIDs() should include selected node")
	}
}

func TestDagRunParticipatingNodeIDsRecursivelyAddsRequiredAncestors(t *testing.T) {
	nodes := []domain.DAGNode{
		{ID: "a"},
		{ID: "b"},
		{ID: "x"},
		{ID: "join"},
	}
	edges := []domain.DAGEdge{
		{UpstreamNodeID: "a", DownstreamNodeID: "join"},
		{UpstreamNodeID: "b", DownstreamNodeID: "join"},
		{UpstreamNodeID: "x", DownstreamNodeID: "b"},
	}

	participating, err := dagRunParticipatingNodeIDs(nodes, edges, "a")
	if err != nil {
		t.Fatalf("dagRunParticipatingNodeIDs() error = %v", err)
	}
	for _, nodeID := range []string{"a", "b", "x", "join"} {
		if _, ok := participating[nodeID]; !ok {
			t.Fatalf("dagRunParticipatingNodeIDs() missing %s", nodeID)
		}
	}
}

func TestDagRunParticipatingNodeIDsRejectsUnknownStartNode(t *testing.T) {
	nodes := []domain.DAGNode{{ID: "a"}}
	_, err := dagRunParticipatingNodeIDs(nodes, nil, "missing")
	if err == nil {
		t.Fatal("dagRunParticipatingNodeIDs() should reject unknown start node")
	}
}

func TestTerminalJobRunFinishedAtPrefersFinishedAt(t *testing.T) {
	updatedAt := time.Date(2026, 6, 23, 10, 0, 0, 0, time.UTC)
	finishedAt := updatedAt.Add(-time.Minute)

	got := terminalJobRunFinishedAt(domain.JobRun{
		FinishedAt: &finishedAt,
		UpdatedAt:  updatedAt,
	})
	if !got.Equal(finishedAt) {
		t.Fatalf("terminalJobRunFinishedAt() = %s, want %s", got, finishedAt)
	}
}

func TestShouldFailDAGNodeFromLatestJobRunAcceptsNewerFailure(t *testing.T) {
	startedAt := time.Date(2026, 6, 24, 10, 0, 0, 0, time.UTC)
	nodeRun := domain.DAGNodeRun{
		JobRunID:  "run-dag",
		StartedAt: &startedAt,
		CreatedAt: startedAt.Add(-time.Minute),
	}
	latest := domain.JobRun{
		ID:          "run-latest",
		Status:      domain.JobRunStatusFailed,
		TriggeredAt: startedAt.Add(2 * time.Minute),
	}

	if !shouldFailDAGNodeFromLatestJobRun(nodeRun, latest) {
		t.Fatal("shouldFailDAGNodeFromLatestJobRun() should accept newer failed job run")
	}
}

func TestShouldFailDAGNodeFromLatestJobRunRejectsOlderFailure(t *testing.T) {
	startedAt := time.Date(2026, 6, 24, 10, 0, 0, 0, time.UTC)
	nodeRun := domain.DAGNodeRun{
		JobRunID:  "run-dag",
		StartedAt: &startedAt,
		CreatedAt: startedAt,
	}
	latest := domain.JobRun{
		ID:          "run-old",
		Status:      domain.JobRunStatusFailed,
		TriggeredAt: startedAt.Add(-10 * time.Minute),
	}

	if shouldFailDAGNodeFromLatestJobRun(nodeRun, latest) {
		t.Fatal("shouldFailDAGNodeFromLatestJobRun() should reject failure older than this DAG node run")
	}
}

func TestShouldFailDAGNodeFromLatestJobRunRejectsMismatchedSuccess(t *testing.T) {
	startedAt := time.Date(2026, 6, 24, 10, 0, 0, 0, time.UTC)
	nodeRun := domain.DAGNodeRun{
		JobRunID:  "run-dag",
		StartedAt: &startedAt,
		CreatedAt: startedAt,
	}
	latest := domain.JobRun{
		ID:          "run-success",
		Status:      domain.JobRunStatusSuccess,
		TriggeredAt: startedAt.Add(time.Minute),
	}

	if shouldFailDAGNodeFromLatestJobRun(nodeRun, latest) {
		t.Fatal("shouldFailDAGNodeFromLatestJobRun() should not complete DAG nodes from unrelated successful runs")
	}
}
