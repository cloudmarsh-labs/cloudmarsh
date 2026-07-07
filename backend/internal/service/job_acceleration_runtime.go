package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"lakehouse-platform/backend/internal/domain"
)

const jobAccelerationRuntimeObserveTimeout = 20 * time.Second
const jobAccelerationDDLApplyTimeout = 2 * time.Minute
const jobAccelerationDDLPollInterval = 300 * time.Millisecond
const jobAccelerationCronJobDisabledYAML = "# acceleration runtime runs as a long-lived FlinkDeployment; CronJob disabled."

type jobAccelerationDDLStatements struct {
	createDatabase    string
	createLocalTable  string
	createTargetTable string
}

type jobAccelerationClickHouseTableState struct {
	exists bool
	engine string
}

type jobAccelerationClickHouseReadyState struct {
	databaseExists bool
	localTable     jobAccelerationClickHouseTableState
	targetTable    jobAccelerationClickHouseTableState
}

func (s *JobAccelerationService) applyAccelerationRuntime(
	ctx context.Context,
	preview JobAccelerationPreview,
	runtimeJob domain.SyncJob,
) error {
	if s.templates == nil {
		return errors.New("任务加速模板服务未初始化")
	}
	if strings.TrimSpace(preview.FlinkSQL) == "" {
		return errors.New("任务加速 Flink SQL 为空")
	}

	releaser := NewKubernetesReleaseService(s.templates.cfg)
	if releaser == nil {
		return errors.New("任务加速运行时发布服务未初始化")
	}
	runtimeCtx, cancel := ensureJobAccelerationRuntimeTimeout(ctx)
	defer cancel()

	runtimePreview, err := s.buildAccelerationRuntimePreview(preview, runtimeJob)
	if err != nil {
		return err
	}
	if err := s.templates.ValidateRuntimeArtifactNames(
		runtimeJob,
		runtimePreview.FlinkDeploymentYAML,
		runtimePreview.CronJobYAML,
	); err != nil {
		return err
	}

	configMapYAML := s.templates.BuildConfigMapYAML(runtimeJob, runtimePreview)
	return releaser.Apply(runtimeCtx, configMapYAML, runtimePreview)
}

func (s *JobAccelerationService) buildAccelerationRuntimePreview(
	preview JobAccelerationPreview,
	runtimeJob domain.SyncJob,
) (domain.ArtifactPreview, error) {
	flinkDeploymentYAML := strings.TrimSpace(preview.FlinkDeploymentYAML)
	if flinkDeploymentYAML == "" {
		flinkDeploymentYAML = s.templates.buildGeneratedAccelerationFlinkDeployment(runtimeJob)
	}
	flinkDeploymentYAML, err := patchFlinkDeploymentRestartNonce(flinkDeploymentYAML, time.Now().UnixMilli())
	if err != nil {
		return domain.ArtifactPreview{}, err
	}
	sql := strings.TrimSpace(preview.FlinkSQL)
	runnerConfigYAML := strings.TrimSpace(preview.RunnerConfigYAML)
	if runnerConfigYAML == "" {
		return domain.ArtifactPreview{}, errors.New("任务加速运行配置为空")
	}
	return domain.ArtifactPreview{
		SQL:                 sql,
		FlinkDeploymentYAML: flinkDeploymentYAML,
		CronJobYAML:         jobAccelerationCronJobDisabledYAML,
		Resources:           s.templates.ResourceRefs(runtimeJob),
		AdditionalFiles: map[string]string{
			"config.yaml":    runnerConfigYAML,
			"statements.sql": sql,
		},
	}, nil
}

func (s *JobAccelerationService) deleteAccelerationRuntime(
	ctx context.Context,
	preview JobAccelerationPreview,
	runtimeJob domain.SyncJob,
) error {
	_ = preview
	if s.templates == nil {
		return errors.New("任务加速模板服务未初始化")
	}
	releaser := NewKubernetesReleaseService(s.templates.cfg)
	if releaser == nil {
		return errors.New("任务加速运行时发布服务未初始化")
	}
	runtimeCtx, cancel := ensureJobAccelerationRuntimeTimeout(ctx)
	defer cancel()
	return releaser.Delete(runtimeCtx, s.templates.ResourceRefs(runtimeJob))
}

func (s *JobAccelerationService) applyAccelerationDDL(
	ctx context.Context,
	preview JobAccelerationPreview,
	target domain.SourceInstance,
) error {
	if strings.TrimSpace(target.ID) == "" {
		return fmt.Errorf("任务加速目标 ClickHouse 集群 `%s` 不存在或不可用", strings.TrimSpace(preview.TargetCluster))
	}
	runtimeCtx, cancel := ensureJobAccelerationDDLTimeout(ctx)
	defer cancel()

	probe := clickHouseSourceProbe{
		source:              target,
		defaultDatabaseName: target.DatabaseName,
	}
	return probe.withDB(runtimeCtx, func(db *sql.DB) error {
		return ensureJobAccelerationClickHouseReady(runtimeCtx, db, preview)
	})
}

func (s *JobAccelerationService) observeAccelerationRuntime(
	ctx context.Context,
	preview JobAccelerationPreview,
	runtimeJob domain.SyncJob,
) (domain.JobAccelerationStatus, error) {
	if s.templates == nil {
		return domain.JobAccelerationStatus{}, errors.New("任务加速模板服务未初始化")
	}
	releaser := NewKubernetesReleaseService(s.templates.cfg)
	if releaser == nil {
		return domain.JobAccelerationStatus{}, errors.New("任务加速运行时发布服务未初始化")
	}
	runtimeCtx, cancel := ensureJobAccelerationRuntimeTimeout(ctx)
	defer cancel()

	resources := s.templates.ResourceRefs(runtimeJob)
	serviceName := k8sJoinedName(resources.FlinkDeploymentName, "rest", 63)

	serviceAvailable, err := releaser.ServiceExists(runtimeCtx, resources.Namespace, serviceName)
	if err != nil {
		return domain.JobAccelerationStatus{}, err
	}

	observed, err := releaser.ObserveLatestFlinkJob(runtimeCtx, resources.Namespace, serviceName)
	if err != nil {
		return domain.JobAccelerationStatus{}, err
	}

	if deploymentObserved, err := releaser.ObserveFlinkDeploymentJob(runtimeCtx, resources.Namespace, resources.FlinkDeploymentName); err == nil && deploymentObserved != nil {
		if observed == nil || isTerminalFlinkState(deploymentObserved.State) {
			observed = deploymentObserved
		}
	} else if err != nil {
		return domain.JobAccelerationStatus{}, err
	}

	return buildObservedJobAccelerationStatus(preview, observed, nil, serviceAvailable), nil
}

func buildObservedJobAccelerationStatus(
	preview JobAccelerationPreview,
	observed *FlinkObservedJob,
	cronRuns []CronTriggeredJob,
	serviceAvailable bool,
) domain.JobAccelerationStatus {
	state := domain.JobAccelerationStateUnknown
	message := "任务尚未发布"
	lastSyncAt := jobAccelerationObservedRunTime(observed, cronRuns)
	lastSnapshotID := ""
	lastRunID := ""
	lagSeconds := int64(0)

	if observed != nil {
		state, message = mapObservedJobAccelerationState(observed)
		lastRunID = firstNonEmpty(strings.TrimSpace(observed.JobID), strings.TrimSpace(observed.JobName))
	} else if len(cronRuns) > 0 {
		latestCron := cronRuns[0]
		switch {
		case latestCron.Failed:
			state = domain.JobAccelerationStateFailed
			message = firstNonEmpty(strings.TrimSpace(latestCron.FailureReason), "最近一次同步失败")
		case latestCron.FinishedAt != nil:
			state = domain.JobAccelerationStateHealthy
			message = "最近一次同步成功"
		case latestCron.StartedAt != nil:
			state = domain.JobAccelerationStateRunning
			message = "同步中"
		default:
			state = domain.JobAccelerationStatePending
			message = "等待首轮同步"
		}
		lastRunID = firstNonEmpty(latestCron.KubernetesJobName, latestCron.Name)
	} else if serviceAvailable {
		state = domain.JobAccelerationStatePending
		message = "等待首轮同步"
	}

	if lastSyncAt != nil && !lastSyncAt.IsZero() {
		lagSeconds = int64(time.Since(*lastSyncAt).Seconds())
		if lagSeconds < 0 {
			lagSeconds = 0
		}
	}
	status := domain.JobAccelerationStatus{
		Enabled:        true,
		State:          state,
		StatusMessage:  message,
		LastSyncAt:     lastSyncAt,
		LastSnapshotID: lastSnapshotID,
		LagSeconds:     lagSeconds,
		LastRunID:      lastRunID,
		RecentRuns:     buildObservedJobAccelerationRuns(observed, cronRuns),
	}
	if observed != nil {
		status.LastRunID = strings.TrimSpace(observed.JobID)
		status.LastRunStatus = jobAccelerationJobRunStatus(observed.State)
		if state == domain.JobAccelerationStateFailed {
			status.LastError = strings.TrimSpace(observed.ErrorSummary)
		}
	}
	if len(status.RecentRuns) > 0 {
		status.LastRowsSynced = status.RecentRuns[0].RowsSynced
	}
	_ = preview
	return status
}

func buildObservedJobAccelerationRuns(observed *FlinkObservedJob, cronRuns []CronTriggeredJob) []domain.JobAccelerationRun {
	runs := make([]domain.JobAccelerationRun, 0, len(cronRuns)+1)
	for _, run := range cronRuns {
		item := domain.JobAccelerationRun{
			ID:         firstNonEmpty(run.Name, run.KubernetesJobName),
			Label:      run.TriggeredAt.Format("2006-01-02 15:04:05"),
			FinishedAt: run.FinishedAt,
			SnapshotID: firstNonEmpty(run.KubernetesJobName, run.Name),
		}
		switch {
		case run.Failed:
			item.State = domain.JobAccelerationStateFailed
			item.ErrorSummary = strings.TrimSpace(run.FailureReason)
		case run.FinishedAt != nil:
			item.State = domain.JobAccelerationStateHealthy
		case run.StartedAt != nil:
			item.State = domain.JobAccelerationStateRunning
		default:
			item.State = domain.JobAccelerationStatePending
		}
		if when := jobAccelerationCronRunTime(run); when != nil {
			item.LagSeconds = maxInt64(0, int64(time.Since(*when).Seconds()))
		}
		runs = append(runs, item)
	}
	if len(runs) > 0 || observed == nil {
		return runs
	}

	state, message := mapObservedJobAccelerationState(observed)
	finishedAt := observed.FinishedAt
	if finishedAt == nil {
		finishedAt = observed.StartedAt
	}
	run := domain.JobAccelerationRun{
		ID:           strings.TrimSpace(observed.JobID),
		Label:        jobAccelerationObservedLabel(observed),
		State:        state,
		FinishedAt:   finishedAt,
		SnapshotID:   strings.TrimSpace(observed.JobID),
		ErrorSummary: strings.TrimSpace(observed.ErrorSummary),
	}
	if finishedAt != nil {
		run.LagSeconds = maxInt64(0, int64(time.Since(*finishedAt).Seconds()))
	}
	if run.Label == "" {
		run.Label = message
	}
	return []domain.JobAccelerationRun{run}
}

func mapObservedJobAccelerationState(observed *FlinkObservedJob) (domain.JobAccelerationState, string) {
	if observed == nil {
		return domain.JobAccelerationStateUnknown, "任务尚未发布"
	}
	switch strings.ToUpper(strings.TrimSpace(observed.State)) {
	case "RUNNING":
		return domain.JobAccelerationStateRunning, "同步中"
	case "RECONCILING", "CREATED", "INITIALIZING":
		return domain.JobAccelerationStatePending, "等待运行时就绪"
	case "FINISHED", "SUCCEEDED":
		return domain.JobAccelerationStateHealthy, "最近一次同步成功"
	case "FAILED", "FAILING":
		return domain.JobAccelerationStateFailed, firstNonEmpty(strings.TrimSpace(observed.ErrorSummary), "最近一次同步失败")
	case "CANCELED", "CANCELLING":
		return domain.JobAccelerationStateFailed, "最近一次同步已取消"
	default:
		return domain.JobAccelerationStatePending, "等待首轮同步"
	}
}

func jobAccelerationObservedRunTime(observed *FlinkObservedJob, cronRuns []CronTriggeredJob) *time.Time {
	var latest *time.Time
	if observed != nil {
		switch {
		case observed.FinishedAt != nil:
			latest = observed.FinishedAt
		case observed.StartedAt != nil:
			latest = observed.StartedAt
		}
	}
	for _, run := range cronRuns {
		candidate := jobAccelerationCronRunTime(run)
		if candidate == nil {
			continue
		}
		if latest == nil || candidate.After(*latest) {
			copyValue := *candidate
			latest = &copyValue
		}
	}
	return latest
}

func jobAccelerationCronRunTime(run CronTriggeredJob) *time.Time {
	switch {
	case run.FinishedAt != nil:
		return run.FinishedAt
	case run.StartedAt != nil:
		return run.StartedAt
	case !run.TriggeredAt.IsZero():
		value := run.TriggeredAt
		return &value
	default:
		return nil
	}
}

func jobAccelerationObservedLabel(observed *FlinkObservedJob) string {
	if observed == nil {
		return ""
	}
	if observed.FinishedAt != nil {
		return observed.FinishedAt.Format("2006-01-02 15:04:05")
	}
	if observed.StartedAt != nil {
		return observed.StartedAt.Format("2006-01-02 15:04:05")
	}
	return firstNonEmpty(strings.TrimSpace(observed.JobName), strings.TrimSpace(observed.JobID))
}

func jobAccelerationJobRunStatus(state string) domain.JobRunStatus {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case "RUNNING":
		return domain.JobRunStatusRunning
	case "RECONCILING", "CREATED", "INITIALIZING":
		return domain.JobRunStatusDeploying
	case "FINISHED", "SUCCEEDED":
		return domain.JobRunStatusSuccess
	case "FAILED", "FAILING":
		return domain.JobRunStatusFailed
	case "CANCELED", "CANCELLING":
		return domain.JobRunStatusCanceled
	default:
		return domain.JobRunStatusDeploying
	}
}

func splitJobAccelerationStatements(value string) []string {
	return splitClickHouseSQLStatements(value)
}

func isJobAccelerationCreateDatabaseStatement(statement string) bool {
	upper := strings.ToUpper(strings.TrimSpace(statement))
	return strings.HasPrefix(upper, "CREATE DATABASE")
}

func isJobAccelerationLocalTableStatement(statement string, targetTable string) bool {
	upper := strings.ToUpper(strings.TrimSpace(statement))
	if !strings.HasPrefix(upper, "CREATE TABLE") {
		return false
	}
	return strings.Contains(statement, quoteColumn(jobAccelerationLocalTableName(targetTable)))
}

func isJobAccelerationTargetTableStatement(statement string, targetTable string) bool {
	upper := strings.ToUpper(strings.TrimSpace(statement))
	if !strings.HasPrefix(upper, "CREATE TABLE") {
		return false
	}
	if !strings.Contains(upper, "ENGINE = DISTRIBUTED") {
		return false
	}
	return strings.Contains(statement, quoteColumn(strings.TrimSpace(targetTable)))
}

func jobAccelerationLocalTableName(targetTable string) string {
	targetTable = strings.TrimSpace(targetTable)
	if targetTable == "" {
		return "_local"
	}
	return targetTable + "_local"
}

func ensureJobAccelerationClickHouseReady(ctx context.Context, db *sql.DB, preview JobAccelerationPreview) error {
	statements := collectJobAccelerationDDLStatements(preview)
	readyState, err := readJobAccelerationClickHouseReadyState(ctx, db, preview)
	if err != nil {
		return fmt.Errorf("probe job acceleration clickhouse tables: %w", err)
	}
	missingStatements, err := planJobAccelerationMissingDDL(preview, statements, readyState)
	if err != nil {
		return err
	}

	for _, statement := range missingStatements {
		if _, err := db.ExecContext(clickHouseProbeContext(ctx), statement); err != nil {
			return fmt.Errorf("apply job acceleration ddl: %w", err)
		}
		switch {
		case isJobAccelerationCreateDatabaseStatement(statement):
			if err := waitClickHouseDatabaseExists(ctx, db, preview.TargetCluster, preview.TargetDatabase); err != nil {
				return fmt.Errorf("wait job acceleration database ready: %w", err)
			}
		case isJobAccelerationLocalTableStatement(statement, preview.TargetTable):
			if err := waitClickHouseTableExists(ctx, db, preview.TargetCluster, preview.TargetDatabase, jobAccelerationLocalTableName(preview.TargetTable)); err != nil {
				return fmt.Errorf("wait job acceleration local table ready: %w", err)
			}
		case isJobAccelerationTargetTableStatement(statement, preview.TargetTable):
			if err := waitClickHouseTableExists(ctx, db, preview.TargetCluster, preview.TargetDatabase, preview.TargetTable); err != nil {
				return fmt.Errorf("wait job acceleration distributed table ready: %w", err)
			}
		}
	}

	if err := waitJobAccelerationClickHouseReady(ctx, db, preview); err != nil {
		return fmt.Errorf("verify job acceleration clickhouse ready: %w", err)
	}
	return nil
}

func collectJobAccelerationDDLStatements(preview JobAccelerationPreview) jobAccelerationDDLStatements {
	statements := jobAccelerationDDLStatements{}
	for _, statement := range splitJobAccelerationStatements(preview.DDL) {
		switch {
		case statements.createDatabase == "" && isJobAccelerationCreateDatabaseStatement(statement):
			statements.createDatabase = statement
		case statements.createLocalTable == "" && isJobAccelerationLocalTableStatement(statement, preview.TargetTable):
			statements.createLocalTable = statement
		case statements.createTargetTable == "" && isJobAccelerationTargetTableStatement(statement, preview.TargetTable):
			statements.createTargetTable = statement
		}
	}
	return statements
}

func planJobAccelerationMissingDDL(
	preview JobAccelerationPreview,
	statements jobAccelerationDDLStatements,
	state jobAccelerationClickHouseReadyState,
) ([]string, error) {
	missing := make([]string, 0, 3)
	if !state.databaseExists {
		if strings.TrimSpace(statements.createDatabase) == "" {
			return nil, fmt.Errorf("job acceleration ddl missing database statement for %s", strings.TrimSpace(preview.TargetDatabase))
		}
		missing = append(missing, statements.createDatabase)
	}
	if !state.localTable.exists {
		if strings.TrimSpace(statements.createLocalTable) == "" {
			return nil, fmt.Errorf(
				"job acceleration ddl missing local table statement for %s.%s",
				strings.TrimSpace(preview.TargetDatabase),
				jobAccelerationLocalTableName(preview.TargetTable),
			)
		}
		missing = append(missing, statements.createLocalTable)
	}
	if !state.targetTable.exists {
		if strings.TrimSpace(statements.createTargetTable) == "" {
			return nil, fmt.Errorf(
				"job acceleration ddl missing distributed table statement for %s.%s",
				strings.TrimSpace(preview.TargetDatabase),
				strings.TrimSpace(preview.TargetTable),
			)
		}
		missing = append(missing, statements.createTargetTable)
	}
	return missing, nil
}

func readJobAccelerationClickHouseReadyState(
	ctx context.Context,
	db *sql.DB,
	preview JobAccelerationPreview,
) (jobAccelerationClickHouseReadyState, error) {
	databaseExists, err := clickHouseDatabaseExists(ctx, db, preview.TargetCluster, preview.TargetDatabase)
	if err != nil {
		return jobAccelerationClickHouseReadyState{}, err
	}
	localTable, err := readClickHouseTableState(ctx, db, preview.TargetCluster, preview.TargetDatabase, jobAccelerationLocalTableName(preview.TargetTable))
	if err != nil {
		return jobAccelerationClickHouseReadyState{}, err
	}
	targetTable, err := readClickHouseTableState(ctx, db, preview.TargetCluster, preview.TargetDatabase, preview.TargetTable)
	if err != nil {
		return jobAccelerationClickHouseReadyState{}, err
	}
	return jobAccelerationClickHouseReadyState{
		databaseExists: databaseExists,
		localTable:     localTable,
		targetTable:    targetTable,
	}, nil
}

func clickHouseDatabaseExists(ctx context.Context, db *sql.DB, cluster string, databaseName string) (bool, error) {
	databaseName = strings.TrimSpace(databaseName)
	if databaseName == "" {
		return false, errors.New("clickhouse database name is empty")
	}
	var exists uint8
	err := db.QueryRowContext(
		clickHouseProbeContext(ctx),
		fmt.Sprintf("SELECT count() > 0 FROM %s WHERE name = ?", jobAccelerationClusterAllReplicasSystemTable(cluster, "databases")),
		databaseName,
	).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists > 0, nil
}

func readClickHouseTableState(
	ctx context.Context,
	db *sql.DB,
	cluster string,
	databaseName string,
	tableName string,
) (jobAccelerationClickHouseTableState, error) {
	databaseName = strings.TrimSpace(databaseName)
	tableName = strings.TrimSpace(tableName)
	if databaseName == "" || tableName == "" {
		return jobAccelerationClickHouseTableState{}, errors.New("clickhouse table reference is empty")
	}

	var engine string
	err := db.QueryRowContext(
		clickHouseProbeContext(ctx),
		fmt.Sprintf(
			"SELECT engine FROM %s WHERE database = ? AND name = ? GROUP BY engine ORDER BY count() DESC LIMIT 1",
			jobAccelerationClusterAllReplicasSystemTable(cluster, "tables"),
		),
		databaseName,
		tableName,
	).Scan(&engine)
	if errors.Is(err, sql.ErrNoRows) {
		return jobAccelerationClickHouseTableState{}, nil
	}
	if err != nil {
		return jobAccelerationClickHouseTableState{}, err
	}
	return jobAccelerationClickHouseTableState{
		exists: true,
		engine: strings.TrimSpace(engine),
	}, nil
}

func waitJobAccelerationClickHouseReady(ctx context.Context, db *sql.DB, preview JobAccelerationPreview) error {
	ticker := time.NewTicker(jobAccelerationDDLPollInterval)
	defer ticker.Stop()

	for {
		state, err := readJobAccelerationClickHouseReadyState(ctx, db, preview)
		if err == nil && isJobAccelerationClickHouseReadyState(state) {
			return nil
		}

		select {
		case <-ctx.Done():
			if err != nil {
				return fmt.Errorf(
					"target=%s.%s local=%s: %w",
					strings.TrimSpace(preview.TargetDatabase),
					strings.TrimSpace(preview.TargetTable),
					jobAccelerationLocalTableName(preview.TargetTable),
					err,
				)
			}
			return fmt.Errorf(
				"target=%s.%s local=%s state=(%s): %w",
				strings.TrimSpace(preview.TargetDatabase),
				strings.TrimSpace(preview.TargetTable),
				jobAccelerationLocalTableName(preview.TargetTable),
				describeJobAccelerationClickHouseReadyState(state),
				ctx.Err(),
			)
		case <-ticker.C:
		}
	}
}

func isJobAccelerationClickHouseReadyState(state jobAccelerationClickHouseReadyState) bool {
	return state.databaseExists &&
		state.localTable.exists &&
		!strings.EqualFold(strings.TrimSpace(state.localTable.engine), "Distributed") &&
		state.targetTable.exists &&
		strings.EqualFold(strings.TrimSpace(state.targetTable.engine), "Distributed")
}

func describeJobAccelerationClickHouseReadyState(state jobAccelerationClickHouseReadyState) string {
	return fmt.Sprintf(
		"database_exists=%t local_exists=%t local_engine=%q target_exists=%t target_engine=%q",
		state.databaseExists,
		state.localTable.exists,
		strings.TrimSpace(state.localTable.engine),
		state.targetTable.exists,
		strings.TrimSpace(state.targetTable.engine),
	)
}

func waitClickHouseDatabaseExists(ctx context.Context, db *sql.DB, cluster string, databaseName string) error {
	databaseName = strings.TrimSpace(databaseName)
	if databaseName == "" {
		return errors.New("clickhouse database name is empty")
	}
	return waitClickHouseObjectExists(ctx, func(queryCtx context.Context) (bool, error) {
		return clickHouseDatabaseExists(queryCtx, db, cluster, databaseName)
	}, fmt.Sprintf("ClickHouse database %s not ready", databaseName))
}

func waitClickHouseTableExists(ctx context.Context, db *sql.DB, cluster string, databaseName string, tableName string) error {
	databaseName = strings.TrimSpace(databaseName)
	tableName = strings.TrimSpace(tableName)
	if databaseName == "" || tableName == "" {
		return errors.New("clickhouse table reference is empty")
	}
	return waitClickHouseObjectExists(ctx, func(queryCtx context.Context) (bool, error) {
		var exists uint8
		err := db.QueryRowContext(
			queryCtx,
			fmt.Sprintf(
				"SELECT count() > 0 FROM %s WHERE database = ? AND name = ?",
				jobAccelerationClusterAllReplicasSystemTable(cluster, "tables"),
			),
			databaseName,
			tableName,
		).Scan(&exists)
		return exists > 0, err
	}, fmt.Sprintf("ClickHouse table %s.%s not ready", databaseName, tableName))
}

func waitClickHouseObjectExists(
	ctx context.Context,
	check func(context.Context) (bool, error),
	timeoutMessage string,
) error {
	if check == nil {
		return errors.New("clickhouse readiness check is required")
	}
	ticker := time.NewTicker(jobAccelerationDDLPollInterval)
	defer ticker.Stop()

	for {
		queryCtx := clickHouseProbeContext(ctx)
		exists, err := check(queryCtx)
		if err == nil && exists {
			return nil
		}

		select {
		case <-ctx.Done():
			if err != nil {
				return fmt.Errorf("%s: %w", timeoutMessage, err)
			}
			return fmt.Errorf("%s: %w", timeoutMessage, ctx.Err())
		case <-ticker.C:
		}
	}
}

func jobAccelerationClusterAllReplicasSystemTable(cluster string, table string) string {
	table = strings.TrimSpace(table)
	switch table {
	case "databases", "tables":
	default:
		panic(fmt.Sprintf("unsupported ClickHouse system table for job acceleration: %s", table))
	}
	return fmt.Sprintf("clusterAllReplicas(%s, system.%s)", jobAccelerationClusterExpression(cluster), table)
}

func ensureJobAccelerationRuntimeTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		return context.WithTimeout(context.Background(), jobAccelerationRuntimeObserveTimeout)
	}
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, jobAccelerationRuntimeObserveTimeout)
}

func ensureJobAccelerationDDLTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		return context.WithTimeout(context.Background(), jobAccelerationDDLApplyTimeout)
	}
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, jobAccelerationDDLApplyTimeout)
}
