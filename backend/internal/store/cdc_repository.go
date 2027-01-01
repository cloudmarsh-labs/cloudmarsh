package store

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"lakehouse-platform/backend/internal/domain"
)

const (
	cdcServerIDAllocationLock = 420260622
	cdcServerIDBase           = 5400
	cdcServerIDBlockSize      = 100
)

func (r *Repository) AllocateCDCServerIDRange(job domain.SyncJob) (domain.CDCServerIDAllocation, error) {
	var allocation domain.CDCServerIDAllocation
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var err error
		allocation, err = allocateCDCServerIDRangeTx(tx, job)
		return err
	})
	if err != nil {
		return domain.CDCServerIDAllocation{}, err
	}
	return allocation, nil
}

func (r *Repository) CreateCDCYAMLJob(job domain.SyncJob) (domain.SyncJob, error) {
	config := job.CDCYAMLConfig
	job.CDCYAMLConfig = nil
	err := r.db.Transaction(func(tx *gorm.DB) error {
		allocation, err := reserveCDCServerIDRangeTx(tx, job, job.CDC.ServerID)
		if err != nil {
			return err
		}
		serverID := formatCDCServerIDRange(allocation)
		job.CDC.ServerID = serverID
		if config != nil {
			config.JobID = job.ID
			config.ServerID = serverID
		}
		if err := tx.Omit("CDCYAMLConfig").Create(&job).Error; err != nil {
			return err
		}
		if config != nil {
			if err := tx.Create(config).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return domain.SyncJob{}, err
	}
	job.CDCYAMLConfig = config
	return job, nil
}

func (r *Repository) UpdateCDCYAMLJob(job domain.SyncJob, allocateServerID bool) error {
	return r.updateCDCYAMLJob(job, allocateServerID, nil)
}

func (r *Repository) UpdateCDCYAMLJobIfUnchanged(job domain.SyncJob, allocateServerID bool, expectedUpdatedAt time.Time) error {
	return r.updateCDCYAMLJob(job, allocateServerID, &expectedUpdatedAt)
}

func (r *Repository) updateCDCYAMLJob(job domain.SyncJob, allocateServerID bool, expectedUpdatedAt *time.Time) error {
	config := job.CDCYAMLConfig
	job.CDCYAMLConfig = nil
	return normalizeNotFound(r.db.Transaction(func(tx *gorm.DB) error {
		if allocateServerID {
			allocation, err := reserveCDCServerIDRangeTx(tx, job, job.CDC.ServerID)
			if err != nil {
				return err
			}
			job.CDC.ServerID = formatCDCServerIDRange(allocation)
			if config != nil {
				config.ServerID = job.CDC.ServerID
			}
		} else {
			if err := tx.Where("job_id = ?", job.ID).Delete(&domain.CDCServerIDAllocation{}).Error; err != nil {
				return err
			}
			job.CDC.ServerID = ""
			if config != nil {
				config.ServerID = ""
			}
		}

		if err := saveJobTx(tx, job, expectedUpdatedAt); err != nil {
			return err
		}
		if config != nil {
			config.JobID = job.ID
			return tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "job_id"}},
				UpdateAll: true,
			}).Create(config).Error
		}
		return nil
	}), "job")
}

func (r *Repository) CreateJobWithAllocatedCDCServerID(job domain.SyncJob) (domain.SyncJob, error) {
	if job.CDC.ServerID != "" {
		return r.CreateJob(job)
	}
	err := r.db.Transaction(func(tx *gorm.DB) error {
		allocation, err := allocateCDCServerIDRangeTx(tx, job)
		if err != nil {
			return err
		}
		job.CDC.ServerID = formatCDCServerIDRange(allocation)
		return tx.Omit("CDCYAMLConfig").Create(&job).Error
	})
	if err != nil {
		return domain.SyncJob{}, err
	}
	return job, nil
}

func allocateCDCServerIDRangeTx(tx *gorm.DB, job domain.SyncJob) (domain.CDCServerIDAllocation, error) {
	return reserveCDCServerIDRangeTx(tx, job, "")
}

func reserveCDCServerIDRangeTx(tx *gorm.DB, job domain.SyncJob, requested string) (domain.CDCServerIDAllocation, error) {
	if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", cdcServerIDAllocationLock).Error; err != nil {
		return domain.CDCServerIDAllocation{}, err
	}

	var allocation domain.CDCServerIDAllocation
	err := tx.First(&allocation, "job_id = ?", job.ID).Error
	switch {
	case err == nil && strings.TrimSpace(requested) == "":
		return allocation, nil
	case err == nil:
	case errors.Is(err, gorm.ErrRecordNotFound):
	default:
		return domain.CDCServerIDAllocation{}, err
	}

	reserved, err := loadReservedCDCServerIDRanges(tx, job.ID)
	if err != nil {
		return domain.CDCServerIDAllocation{}, err
	}
	selected, err := selectCDCServerIDRange(requested, job.Resources.Parallelism, reserved)
	if err != nil {
		return domain.CDCServerIDAllocation{}, err
	}

	if allocation.ID == "" {
		allocation.ID = NewID("cdcserver")
		allocation.JobID = job.ID
		allocation.CreatedAt = time.Now()
	}
	allocation.TenantID = job.TenantID
	allocation.ResourceScope = job.ResourceScope
	allocation.SourceID = job.SourceID
	allocation.StartID = selected.start
	allocation.EndID = selected.end
	return allocation, tx.Save(&allocation).Error
}

func formatCDCServerIDRange(allocation domain.CDCServerIDAllocation) string {
	if allocation.StartID == allocation.EndID {
		return strconv.Itoa(allocation.StartID)
	}
	return fmt.Sprintf("%d-%d", allocation.StartID, allocation.EndID)
}

func selectCDCServerIDRange(requested string, parallelism int, reserved []cdcServerIDRange) (cdcServerIDRange, error) {
	requested = strings.TrimSpace(requested)
	if requested == "" {
		start := nextAvailableCDCServerIDStart(reserved)
		return cdcServerIDRange{start: start, end: start + cdcServerIDBlockSize - 1}, nil
	}

	selected, ok := parseCDCServerIDRange(requested)
	if !ok {
		return cdcServerIDRange{}, errors.New("server-id 必须是正整数或连续区间，例如 5800 或 5800-5899")
	}
	if parallelism < 1 {
		parallelism = 1
	}
	if selected.end-selected.start+1 < parallelism {
		return cdcServerIDRange{}, fmt.Errorf("server-id 范围 %s 少于任务并行度 %d", requested, parallelism)
	}
	for _, item := range reserved {
		if selected.overlaps(item) {
			return cdcServerIDRange{}, fmt.Errorf("server-id 范围 %s 与已有任务范围 %d-%d 冲突", requested, item.start, item.end)
		}
	}
	return selected, nil
}

func loadReservedCDCServerIDRanges(tx *gorm.DB, currentJobID string) ([]cdcServerIDRange, error) {
	var allocations []domain.CDCServerIDAllocation
	if err := tx.Find(&allocations).Error; err != nil {
		return nil, err
	}

	ranges := make([]cdcServerIDRange, 0, len(allocations))
	for _, allocation := range allocations {
		if allocation.JobID == currentJobID {
			continue
		}
		ranges = append(ranges, cdcServerIDRange{start: allocation.StartID, end: allocation.EndID})
	}

	var jobs []domain.SyncJob
	if err := tx.Select("id", "cdc").Find(&jobs).Error; err != nil {
		return nil, err
	}
	for _, job := range jobs {
		if job.ID == currentJobID {
			continue
		}
		parsed, ok := parseCDCServerIDRange(job.CDC.ServerID)
		if ok {
			ranges = append(ranges, parsed)
		}
	}
	return ranges, nil
}

func nextAvailableCDCServerIDStart(reserved []cdcServerIDRange) int {
	start := cdcServerIDBase
	for {
		candidate := cdcServerIDRange{start: start, end: start + cdcServerIDBlockSize - 1}
		conflict := false
		for _, item := range reserved {
			if candidate.overlaps(item) {
				start = item.end + 1
				conflict = true
				break
			}
		}
		if !conflict {
			return start
		}
	}
}

type cdcServerIDRange struct {
	start int
	end   int
}

func (r cdcServerIDRange) overlaps(other cdcServerIDRange) bool {
	return r.start <= other.end && other.start <= r.end
}

func parseCDCServerIDRange(value string) (cdcServerIDRange, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return cdcServerIDRange{}, false
	}
	parts := strings.Split(value, "-")
	if len(parts) == 1 {
		id, err := strconv.Atoi(strings.TrimSpace(parts[0]))
		return cdcServerIDRange{start: id, end: id}, err == nil && id > 0
	}
	if len(parts) != 2 {
		return cdcServerIDRange{}, false
	}
	start, startErr := strconv.Atoi(strings.TrimSpace(parts[0]))
	end, endErr := strconv.Atoi(strings.TrimSpace(parts[1]))
	if startErr != nil || endErr != nil || start <= 0 || end < start {
		return cdcServerIDRange{}, false
	}
	return cdcServerIDRange{start: start, end: end}, true
}
