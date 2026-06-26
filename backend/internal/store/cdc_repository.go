package store

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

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
		allocation, err := allocateCDCServerIDRangeTx(tx, job)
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
	var allocation domain.CDCServerIDAllocation
	err := tx.First(&allocation, "job_id = ?", job.ID).Error
	switch {
	case err == nil:
		return allocation, nil
	case errors.Is(err, gorm.ErrRecordNotFound):
	default:
		return domain.CDCServerIDAllocation{}, err
	}

	if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", cdcServerIDAllocationLock).Error; err != nil {
		return domain.CDCServerIDAllocation{}, err
	}

	reserved, err := loadReservedCDCServerIDRanges(tx, job.ID)
	if err != nil {
		return domain.CDCServerIDAllocation{}, err
	}
	start := nextAvailableCDCServerIDStart(reserved)

	allocation = domain.CDCServerIDAllocation{
		ID:            NewID("cdcserver"),
		JobID:         job.ID,
		TenantID:      job.TenantID,
		ResourceScope: job.ResourceScope,
		SourceID:      job.SourceID,
		StartID:       start,
		EndID:         start + cdcServerIDBlockSize - 1,
		CreatedAt:     time.Now(),
	}
	return allocation, tx.Create(&allocation).Error
}

func formatCDCServerIDRange(allocation domain.CDCServerIDAllocation) string {
	return fmt.Sprintf("%d-%d", allocation.StartID, allocation.EndID)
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
		return cdcServerIDRange{start: id, end: id}, err == nil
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
