package store

import (
	"gorm.io/gorm"

	"lakehouse-platform/backend/internal/domain"
)

func (r *Repository) ListDAGs(tenantID string) ([]domain.DAGWorkflow, error) {
	var workflows []domain.DAGWorkflow
	if err := applyResourceScope(r.db.Model(&domain.DAGWorkflow{}), tenantID).
		Order("created_at desc").
		Find(&workflows).Error; err != nil {
		return nil, err
	}
	return workflows, nil
}

func (r *Repository) CreateDAG(workflow domain.DAGWorkflow) (domain.DAGWorkflow, error) {
	if err := r.db.Create(&workflow).Error; err != nil {
		return domain.DAGWorkflow{}, err
	}
	return workflow, nil
}

func (r *Repository) GetDAG(tenantID, id string) (domain.DAGWorkflow, error) {
	var workflow domain.DAGWorkflow
	if err := applyResourceScope(r.db.Model(&domain.DAGWorkflow{}), tenantID).
		First(&workflow, "id = ?", id).Error; err != nil {
		return domain.DAGWorkflow{}, normalizeNotFound(err, "dag")
	}
	return workflow, nil
}

func (r *Repository) UpdateDAG(workflow domain.DAGWorkflow) error {
	return normalizeNotFound(r.db.Save(&workflow).Error, "dag")
}

func (r *Repository) DeleteDAG(id string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("dag_id = ?", id).Delete(&domain.DAGEdge{}).Error; err != nil {
			return err
		}
		if err := tx.Where("dag_id = ?", id).Delete(&domain.DAGNode{}).Error; err != nil {
			return err
		}

		var runs []domain.DAGRun
		if err := tx.Where("dag_id = ?", id).Find(&runs).Error; err != nil {
			return err
		}
		runIDs := make([]string, 0, len(runs))
		for _, run := range runs {
			runIDs = append(runIDs, run.ID)
		}
		if len(runIDs) > 0 {
			if err := tx.Where("dag_run_id IN ?", runIDs).Delete(&domain.DAGNodeRun{}).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("dag_id = ?", id).Delete(&domain.DAGRun{}).Error; err != nil {
			return err
		}

		result := tx.Delete(&domain.DAGWorkflow{}, "id = ?", id)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (r *Repository) ListDAGNodes(tenantID, dagID string) ([]domain.DAGNode, error) {
	var nodes []domain.DAGNode
	if err := applyResourceScope(r.db.Model(&domain.DAGNode{}), tenantID).
		Where("dag_id = ?", dagID).
		Order("created_at asc").
		Find(&nodes).Error; err != nil {
		return nil, err
	}
	return nodes, nil
}

func (r *Repository) ListDAGEdges(tenantID, dagID string) ([]domain.DAGEdge, error) {
	var edges []domain.DAGEdge
	if err := applyResourceScope(r.db.Model(&domain.DAGEdge{}), tenantID).
		Where("dag_id = ?", dagID).
		Order("created_at asc").
		Find(&edges).Error; err != nil {
		return nil, err
	}
	return edges, nil
}

func (r *Repository) ReplaceDAGGraph(dagID string, nodes []domain.DAGNode, edges []domain.DAGEdge) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("dag_id = ?", dagID).Delete(&domain.DAGEdge{}).Error; err != nil {
			return err
		}
		if err := tx.Where("dag_id = ?", dagID).Delete(&domain.DAGNode{}).Error; err != nil {
			return err
		}
		if len(nodes) > 0 {
			if err := tx.Create(&nodes).Error; err != nil {
				return err
			}
		}
		if len(edges) > 0 {
			if err := tx.Create(&edges).Error; err != nil {
				return err
			}
		}
		return tx.Model(&domain.DAGWorkflow{}).Where("id = ?", dagID).Update("updated_at", gorm.Expr("NOW()")).Error
	})
}

func (r *Repository) SaveDAGRun(run domain.DAGRun) (domain.DAGRun, error) {
	if err := r.db.Save(&run).Error; err != nil {
		return domain.DAGRun{}, err
	}
	return run, nil
}

func (r *Repository) SaveDAGNodeRun(run domain.DAGNodeRun) (domain.DAGNodeRun, error) {
	if err := r.db.Save(&run).Error; err != nil {
		return domain.DAGNodeRun{}, err
	}
	return run, nil
}

func (r *Repository) LatestDAGRunsByDAGIDs(tenantID string, dagIDs []string) (map[string]domain.DAGRun, error) {
	result := make(map[string]domain.DAGRun)
	if len(dagIDs) == 0 {
		return result, nil
	}

	var runs []domain.DAGRun
	if err := applyResourceScope(r.db.Model(&domain.DAGRun{}), tenantID).
		Where("dag_id IN ?", dagIDs).
		Order("dag_id asc").
		Order("triggered_at desc").
		Order("created_at desc").
		Find(&runs).Error; err != nil {
		return nil, err
	}
	for _, run := range runs {
		if _, exists := result[run.DAGID]; exists {
			continue
		}
		result[run.DAGID] = run
	}
	return result, nil
}

func (r *Repository) ListDAGNodeRuns(tenantID, dagRunID string) ([]domain.DAGNodeRun, error) {
	var runs []domain.DAGNodeRun
	if err := applyResourceScope(r.db.Model(&domain.DAGNodeRun{}), tenantID).
		Where("dag_run_id = ?", dagRunID).
		Order("created_at asc").
		Find(&runs).Error; err != nil {
		return nil, err
	}
	return runs, nil
}
