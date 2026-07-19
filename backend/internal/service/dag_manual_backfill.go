package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
	"lakehouse-platform/backend/internal/store"
)

type ManualBackfillDAGRuntime struct {
	Run         domain.DAGRun
	CloneDAGID  string
	CloneJobIDs []string
}

func (s *DAGService) StartManualBackfillRun(
	auth AuthContext,
	dagID string,
	executionKey string,
	variables map[string]string,
	snapshot domain.ManualBackfillTargetSnapshot,
) (ManualBackfillDAGRuntime, error) {
	if s == nil || s.store == nil || s.jobs == nil {
		return ManualBackfillDAGRuntime{}, errors.New("DAG 运行服务未初始化")
	}
	executionKey = strings.TrimSpace(executionKey)
	if executionKey == "" {
		return ManualBackfillDAGRuntime{}, errors.New("补数执行标识不能为空")
	}
	variables = normalizeRuntimeVariables(variables)
	if len(variables) == 0 {
		return ManualBackfillDAGRuntime{}, errors.New("补数运行变量不能为空")
	}
	source, err := s.Get(auth, strings.TrimSpace(dagID))
	if err != nil {
		return ManualBackfillDAGRuntime{}, err
	}
	if err := validateManualBackfillDAG(source); err != nil {
		return ManualBackfillDAGRuntime{}, err
	}
	if len(snapshot.DAGNodes) == 0 {
		return ManualBackfillDAGRuntime{}, errors.New("补数批次缺少冻结的 DAG 节点")
	}

	cloneDAGName := manualBackfillDAGCloneName(source.Name, executionKey)
	existingDAG, err := s.store.FindDAGClone(auth.CurrentTenantID, source.ID, manualBackfillCloneKind, cloneDAGName)
	if err != nil {
		return ManualBackfillDAGRuntime{}, err
	}
	runtime := ManualBackfillDAGRuntime{}
	if existingDAG != nil {
		runtime.CloneDAGID = existingDAG.ID
		nodes, loadErr := s.store.ListDAGNodes(auth.CurrentTenantID, existingDAG.ID)
		if loadErr != nil {
			return runtime, loadErr
		}
		for _, node := range nodes {
			runtime.CloneJobIDs = append(runtime.CloneJobIDs, node.JobID)
		}
		latest, loadErr := s.store.LatestDAGRunsByDAGIDs(auth.CurrentTenantID, []string{existingDAG.ID})
		if loadErr != nil {
			return runtime, loadErr
		}
		if run, ok := latest[existingDAG.ID]; ok {
			runtime.Run = run
			return runtime, nil
		}
	}

	runtime.CloneJobIDs = nil
	cloneNodes := make([]DAGNodeInput, 0, len(snapshot.DAGNodes))
	nodeIDMap := make(map[string]string, len(snapshot.DAGNodes))
	for index, node := range snapshot.DAGNodes {
		sourceJob, loadErr := s.store.GetJob(auth.CurrentTenantID, node.JobID)
		if loadErr != nil {
			_ = s.cleanupManualBackfillDAGRuntime(auth, runtime)
			return runtime, loadErr
		}
		if validateErr := validateManualBackfillJob(sourceJob); validateErr != nil {
			_ = s.cleanupManualBackfillDAGRuntime(auth, runtime)
			return runtime, validateErr
		}
		cloneExecutionKey := executionKey + ":" + node.ID
		cloneName := manualBackfillCloneName(sourceJob.Name, cloneExecutionKey)
		existingClone, cloneErr := s.store.FindJobClone(auth.CurrentTenantID, sourceJob.ID, manualBackfillCloneKind, cloneName)
		if cloneErr != nil {
			_ = s.cleanupManualBackfillDAGRuntime(auth, runtime)
			return runtime, cloneErr
		}
		var clone domain.SyncJob
		if existingClone != nil {
			clone = *existingClone
		} else {
			clone, cloneErr = s.jobs.createManualBackfillClone(auth, sourceJob, cloneExecutionKey)
			if cloneErr != nil {
				_ = s.cleanupManualBackfillDAGRuntime(auth, runtime)
				return runtime, cloneErr
			}
		}
		runtime.CloneJobIDs = append(runtime.CloneJobIDs, clone.ID)
		cloneNodeID := store.NewID("dnode")
		nodeIDMap[node.ID] = cloneNodeID
		cloneNodes = append(cloneNodes, DAGNodeInput{
			ID:    cloneNodeID,
			JobID: clone.ID,
			X:     80 + (index%4)*260,
			Y:     80 + (index/4)*140,
		})
	}

	var cloneDAG domain.DAGWorkflow
	if existingDAG != nil {
		cloneDAG = *existingDAG
	} else {
		cloneDAG, err = s.Create(auth, CreateDAGInput{
			Name:        cloneDAGName,
			Description: source.Description,
			Schedule:    domain.ScheduleSpec{Enabled: false},
		})
		if err != nil {
			_ = s.cleanupManualBackfillDAGRuntime(auth, runtime)
			return runtime, err
		}
		runtime.CloneDAGID = cloneDAG.ID
		cloneDAG.CloneSourceDAGID = source.ID
		cloneDAG.CloneKind = manualBackfillCloneKind
		cloneDAG.UpdatedAt = time.Now()
		if err := s.store.UpdateDAG(cloneDAG); err != nil {
			_ = s.cleanupManualBackfillDAGRuntime(auth, runtime)
			return runtime, err
		}
	}

	cloneEdges := make([]DAGEdgeInput, 0, len(snapshot.DAGEdges))
	for _, edge := range snapshot.DAGEdges {
		cloneEdges = append(cloneEdges, DAGEdgeInput{
			ID:               store.NewID("dedge"),
			UpstreamNodeID:   nodeIDMap[edge.UpstreamNodeID],
			DownstreamNodeID: nodeIDMap[edge.DownstreamNodeID],
		})
	}
	if _, err := s.SaveGraph(auth, cloneDAG.ID, SaveDAGGraphInput{Nodes: cloneNodes, Edges: cloneEdges}); err != nil {
		_ = s.cleanupManualBackfillDAGRuntime(auth, runtime)
		return runtime, err
	}
	if _, err := s.Update(auth, cloneDAG.ID, UpdateDAGInput{
		Name:        cloneDAG.Name,
		Description: cloneDAG.Description,
		Status:      domain.DAGStatusActive,
		Schedule:    domain.ScheduleSpec{Enabled: false},
	}); err != nil {
		_ = s.cleanupManualBackfillDAGRuntime(auth, runtime)
		return runtime, err
	}

	run, err := s.RunOnceSyncWithVariables(auth, cloneDAG.ID, "manual-backfill:"+executionKey, variables)
	if err != nil {
		if latest, lookupErr := s.store.LatestDAGRunsByDAGIDs(auth.CurrentTenantID, []string{cloneDAG.ID}); lookupErr == nil {
			if createdRun, ok := latest[cloneDAG.ID]; ok {
				runtime.Run = createdRun
				return runtime, err
			}
		}
		return runtime, err
	}
	runtime.Run = run
	return runtime, nil
}

func (s *DAGService) SyncManualBackfillRun(
	ctx context.Context,
	auth AuthContext,
	dagRunID string,
) (*domain.DAGRun, error) {
	run, err := s.store.GetDAGRunByID(auth.CurrentTenantID, strings.TrimSpace(dagRunID))
	if err != nil || run == nil || run.Status != domain.DAGRunStatusRunning {
		return run, err
	}
	if err := s.reconcileDAGRunWithAuth(ctx, auth, *run); err != nil {
		return run, err
	}
	return s.store.GetDAGRunByID(auth.CurrentTenantID, run.ID)
}

func (s *DAGService) CleanupManualBackfillDAGExecution(
	auth AuthContext,
	cloneDAGID string,
) error {
	cloneDAGID = strings.TrimSpace(cloneDAGID)
	if cloneDAGID == "" {
		return nil
	}
	nodes, err := s.store.ListDAGNodes(auth.CurrentTenantID, cloneDAGID)
	if err != nil {
		if isManualBackfillCleanupNotFound(err) {
			return nil
		}
		return err
	}
	runtime := ManualBackfillDAGRuntime{CloneDAGID: cloneDAGID}
	for _, node := range nodes {
		runtime.CloneJobIDs = append(runtime.CloneJobIDs, node.JobID)
	}
	return s.cleanupManualBackfillDAGRuntime(auth, runtime)
}

func (s *DAGService) cleanupManualBackfillDAGRuntime(
	auth AuthContext,
	runtime ManualBackfillDAGRuntime,
) error {
	var cleanupErr error
	for _, cloneJobID := range runtime.CloneJobIDs {
		cleanupErr = errors.Join(cleanupErr, s.jobs.CleanupManualBackfillJobExecution(auth, cloneJobID))
	}
	if strings.TrimSpace(runtime.CloneDAGID) != "" {
		err := s.Delete(auth, runtime.CloneDAGID)
		if !isManualBackfillCleanupNotFound(err) {
			cleanupErr = errors.Join(cleanupErr, err)
		}
	}
	return cleanupErr
}

func manualBackfillDAGCloneName(sourceName string, executionKey string) string {
	sourceName = strings.TrimSpace(sourceName)
	if sourceName == "" {
		sourceName = "dag"
	}
	digest := sha256.Sum256([]byte(executionKey))
	suffix := "_补数_" + hex.EncodeToString(digest[:4])
	return truncateRunes(sourceName, 128-len([]rune(suffix))) + suffix
}
