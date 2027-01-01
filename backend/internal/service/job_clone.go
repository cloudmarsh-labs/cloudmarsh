package service

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

const maxClonedJobNameLength = 128

type CloneJobInput struct {
	Name                        string `json:"name"`
	CopySQLOverride             bool   `json:"copySqlOverride"`
	CopyFlinkDeploymentOverride bool   `json:"copyFlinkDeploymentOverride"`
	CopyCronJobOverride         bool   `json:"copyCronJobOverride"`
}

func (s *JobService) Clone(auth AuthContext, id string, input CloneJobInput) (domain.SyncJob, error) {
	sourceJob, err := s.store.GetJob(auth.CurrentTenantID, id)
	if err != nil {
		return domain.SyncJob{}, err
	}
	if err := s.rejectLegacyMongoYAMLJob(auth, sourceJob); err != nil {
		return domain.SyncJob{}, err
	}

	name, err := s.nextCloneJobName(auth, sourceJob.Name, input.Name)
	if err != nil {
		return domain.SyncJob{}, err
	}

	createInput := cloneJobCreateInput(sourceJob, name, input)
	created, err := s.Create(auth, createInput)
	if err != nil {
		return domain.SyncJob{}, err
	}

	if err := s.applyClonedArtifactOverrides(auth, sourceJob, &created, input); err != nil {
		_ = s.store.DeleteJob(created.ID)
		deleteLineageBestEffort(s.lineage, created.ID)
		return domain.SyncJob{}, err
	}
	return created, nil
}

func cloneJobCreateInput(job domain.SyncJob, name string, input CloneJobInput) CreateJobInput {
	sqlMode := domain.SQLModeTemplate
	sqlOverride := ""
	if input.CopySQLOverride && strings.TrimSpace(job.SQLOverride) != "" {
		sqlMode = domain.SQLModeCustom
		sqlOverride = clonePrimaryArtifactOverride(job)
	}
	cdcYAML := cloneCDCYAMLConfig(job.CDCYAMLConfig)
	cdcYAML.TableTransforms = cloneCDCYAMLTableTransforms(job.CDC.TableTransforms)
	cdcConfig := cloneCDCConfig(job.CDC)
	if strings.TrimSpace(string(cdcConfig.ExecutionEngine)) == "" && job.SyncMode == domain.SyncModeCDC && job.CDC.Enabled {
		cdcConfig.ExecutionEngine = cdcEngineFromJobType(job.JobType)
	}

	return CreateJobInput{
		JobType:             normalizeJobType(job.JobType),
		CreationPurpose:     string(job.CreationPurpose),
		Name:                name,
		SourceID:            job.SourceID,
		SourceTableID:       job.SourceTableID,
		SourceCatalog:       job.SourceCatalog,
		SourceDatabase:      job.SourceDatabase,
		SourceTable:         job.SourceTable,
		TargetSourceID:      job.TargetSourceID,
		TargetCatalog:       job.TargetCatalog,
		TargetDatabase:      job.TargetDatabase,
		TargetTable:         job.TargetTable,
		SyncMode:            job.SyncMode,
		SQLMode:             sqlMode,
		Schedule:            domain.ScheduleSpec{Enabled: false, Cron: ""},
		Resources:           job.Resources,
		ClickHouseSink:      job.ClickHouseSink,
		Incremental:         job.Incremental,
		CDC:                 cdcConfig,
		CDCYAML:             cdcYAML,
		SQLOverride:         sqlOverride,
		allocateCDCServerID: job.SyncMode == domain.SyncModeCDC && !isCDCYAMLJob(job),
	}
}

func (s *JobService) applyClonedArtifactOverrides(auth AuthContext, sourceJob domain.SyncJob, created *domain.SyncJob, input CloneJobInput) error {
	copySQL := input.CopySQLOverride && strings.TrimSpace(sourceJob.SQLOverride) != ""
	copyFlinkDeployment := input.CopyFlinkDeploymentOverride && strings.TrimSpace(sourceJob.FlinkDeploymentOverride) != ""
	copyCronJob := input.CopyCronJobOverride && strings.TrimSpace(sourceJob.CronJobOverride) != ""
	if !copySQL && !copyFlinkDeployment && !copyCronJob {
		return nil
	}

	if copySQL {
		created.SQLMode = domain.SQLModeCustom
		created.SQLOverride = rewriteClonedSnapshotTableReference(
			sourceJob,
			*created,
			clonePrimaryArtifactOverride(sourceJob),
		)
	}
	if copyFlinkDeployment {
		created.FlinkDeploymentOverride = s.rewriteClonedRuntimeYAML(sourceJob, *created, sourceJob.FlinkDeploymentOverride)
	}
	if copyCronJob {
		created.CronJobOverride = s.rewriteClonedRuntimeYAML(sourceJob, *created, sourceJob.CronJobOverride)
	}
	created.ComponentMetricsEnabled = jobHasComponentMetrics(created.FlinkDeploymentOverride)
	s.applyCDCYAMLComponentMetrics(created)
	created.UpdatedAt = jobUpdatedAtNow()
	restoreCDCYAMLTableTransformsForPersistence(created)

	if err := s.templates.ValidateRuntimeArtifactNames(*created, created.FlinkDeploymentOverride, created.CronJobOverride); err != nil {
		return err
	}
	if err := s.store.UpdateJob(*created); err != nil {
		return err
	}
	attachCDCYAMLTableTransforms(created)
	rebuildLineageBestEffort(s.lineage, auth, *created, created.SQLOverride)
	return nil
}

func (s *JobService) rewriteClonedRuntimeYAML(sourceJob, clonedJob domain.SyncJob, value string) string {
	oldRefs := s.templates.ResourceRefs(sourceJob)
	newRefs := s.templates.ResourceRefs(clonedJob)
	pairs := replacementPairs(
		[2]string{oldRefs.FlinkDeploymentName, newRefs.FlinkDeploymentName},
		[2]string{oldRefs.ConfigMapName, newRefs.ConfigMapName},
		[2]string{oldRefs.CronJobName, newRefs.CronJobName},
		[2]string{oldRefs.JobManagerPodPrefix, newRefs.JobManagerPodPrefix},
		[2]string{oldRefs.TaskManagerPodPrefix, newRefs.TaskManagerPodPrefix},
		[2]string{oldRefs.BaseName, newRefs.BaseName},
		[2]string{sourceJob.RuntimeName, clonedJob.RuntimeName},
		[2]string{sourceJob.ID, clonedJob.ID},
	)
	if len(pairs) == 0 {
		return value
	}
	replacer := strings.NewReplacer(pairs...)
	return replacer.Replace(value)
}

func replacementPairs(values ...[2]string) []string {
	pairs := make([]string, 0, len(values)*2)
	seen := map[string]bool{}
	for _, value := range values {
		oldValue := strings.TrimSpace(value[0])
		newValue := strings.TrimSpace(value[1])
		if oldValue == "" || newValue == "" || oldValue == newValue || seen[oldValue] {
			continue
		}
		seen[oldValue] = true
		pairs = append(pairs, oldValue, newValue)
	}
	return pairs
}

func clonePrimaryArtifactOverride(job domain.SyncJob) string {
	if isStandaloneSQLJob(job) {
		return job.SQLOverride
	}
	if isCDCYAMLJob(job) {
		return strings.TrimSpace(job.SQLOverride)
	}
	return stripManagedBootstrapSQL(job.SQLOverride)
}

func rewriteClonedSnapshotTableReference(sourceJob, clonedJob domain.SyncJob, sql string) string {
	tableName := strings.TrimSpace(sourceJob.SourceTable)
	if strings.TrimSpace(sql) == "" || tableName == "" {
		return sql
	}

	table := domain.SourceTable{TableName: tableName}
	oldPath := "default_catalog.default_database." + sourceSnapshotTableName(sourceJob, table)
	newPath := "default_catalog.default_database." + sourceSnapshotTableName(clonedJob, table)
	if oldPath == newPath {
		return sql
	}
	return strings.ReplaceAll(sql, oldPath, newPath)
}

func cloneCDCConfig(config domain.CDCConfig) domain.CDCConfig {
	config.ServerID = ""
	config.SlotName = ""
	config.TableTransforms = cloneCDCYAMLTableTransforms(config.TableTransforms)
	return config
}

func cloneCDCYAMLConfig(config *domain.CDCYAMLJobConfig) domain.CDCYAMLJobConfig {
	if config == nil {
		return domain.CDCYAMLJobConfig{}
	}
	clone := *config
	clone.ID = ""
	clone.JobID = ""
	clone.TenantID = ""
	clone.ResourceScope = ""
	clone.ServerID = ""
	clone.SourceTableIDs = append([]string(nil), config.SourceTableIDs...)
	clone.TransformPrimaryKeys = append([]string(nil), config.TransformPrimaryKeys...)
	clone.TransformPartitionKeys = append([]string(nil), config.TransformPartitionKeys...)
	clone.TransformPartitionExpressions = append([]domain.CDCYAMLPartitionExpr(nil), config.TransformPartitionExpressions...)
	clone.TableTransforms = cloneCDCYAMLTableTransforms(config.TableTransforms)
	clone.CreatedAt = time.Time{}
	clone.UpdatedAt = time.Time{}
	return clone
}

func (s *JobService) nextCloneJobName(auth AuthContext, originalName string, requestedName string) (string, error) {
	base := strings.TrimSpace(requestedName)
	if base == "" {
		originalName = strings.TrimSpace(originalName)
		if originalName == "" {
			originalName = "sync_job"
		}
		base = originalName + "_copy"
	}
	base = truncateRunes(strings.TrimSpace(base), maxClonedJobNameLength)
	if base == "" {
		return "", errors.New("克隆任务名不能为空")
	}

	jobs, err := s.store.ListJobs(auth.CurrentTenantID)
	if err != nil {
		return "", err
	}
	used := make(map[string]bool, len(jobs))
	for _, job := range jobs {
		used[strings.TrimSpace(job.Name)] = true
	}
	if !used[base] {
		return base, nil
	}

	for index := 2; index < 10000; index++ {
		suffix := fmt.Sprintf("_%d", index)
		candidate := truncateRunes(base, maxClonedJobNameLength-len([]rune(suffix))) + suffix
		if !used[candidate] {
			return candidate, nil
		}
	}
	return "", errors.New("无法生成不重复的克隆任务名")
}

func truncateRunes(value string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}
