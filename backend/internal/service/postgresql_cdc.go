package service

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

const (
	postgreSQLCDCSlotPrefix      = "lh_pg_"
	postgreSQLCDCUnavailableText = "PostgreSQL 流式同步暂不可用。"
)

var (
	postgreSQLCDCSlotPattern        = regexp.MustCompile(`^[a-z0-9_]{1,63}$`)
	postgreSQLCDCPublicationPattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_$]{0,62}$`)
)

// postgreSQLCDCMaxSlotNameLength is the hard limit of PostgreSQL replication
// slot names. Flink CDC 3.7.0 appends "_<index>" to the configured slot name
// for every incremental snapshot subtask, so the configured base name must
// leave room for that suffix.
const postgreSQLCDCMaxSlotNameLength = 63

type PostgreSQLCDCCapability struct {
	Enabled bool   `json:"enabled"`
	Reason  string `json:"reason"`
}

// PostgreSQLCDCCapability reports whether the configured runtime image has
// been explicitly accepted for PostgreSQL CDC. The feature is off by default.
// Disabled states intentionally share one short user-facing reason so platform
// deployment details (environment names, images, jars) never reach the UI.
func (s *JobService) PostgreSQLCDCCapability(_ AuthContext) PostgreSQLCDCCapability {
	cfg := s.templates.cfg
	image := strings.TrimSpace(cfg.KubernetesFlinkImage)
	if !cfg.PostgreSQLCDCEnabled || len(cfg.PostgreSQLCDCApprovedImages) == 0 {
		return PostgreSQLCDCCapability{Enabled: false, Reason: postgreSQLCDCUnavailableText}
	}
	for _, approved := range cfg.PostgreSQLCDCApprovedImages {
		if strings.TrimSpace(approved) == image {
			return PostgreSQLCDCCapability{Enabled: true, Reason: ""}
		}
	}
	return PostgreSQLCDCCapability{Enabled: false, Reason: postgreSQLCDCUnavailableText}
}

func isPostgreSQLCDCJob(job domain.SyncJob) bool {
	return job.SyncMode == domain.SyncModeCDC &&
		job.CDC.Enabled &&
		strings.TrimSpace(job.CDC.PublicationName) != ""
}

func (s *JobService) normalizePostgreSQLCDCConfig(input domain.CDCConfig, table domain.SourceTable) (domain.CDCConfig, error) {
	config := input
	config.Enabled = true
	config.StartupMode = domain.CDCStartupMode(strings.TrimSpace(string(config.StartupMode)))
	config.UpgradeMode = domain.CDCUpgradeMode(strings.TrimSpace(string(config.UpgradeMode)))
	config.SlotName = strings.TrimSpace(config.SlotName)
	config.PublicationName = strings.TrimSpace(config.PublicationName)
	config.ServerID = ""
	config.ServerTimeZone = ""
	config.MySQLConnectionOptions = ""
	config.TableTransforms = nil
	config.Kafka = nil

	if config.StartupMode == "" {
		config.StartupMode = domain.CDCStartupModeInitial
	}
	if config.StartupMode != domain.CDCStartupModeInitial {
		return domain.CDCConfig{}, errors.New("PostgreSQL CDC 仅支持 initial 启动模式，首次快照后持续读取 WAL")
	}
	if config.UpgradeMode == "" {
		config.UpgradeMode = domain.CDCUpgradeModeLastState
	}
	if config.UpgradeMode != domain.CDCUpgradeModeLastState {
		return domain.CDCConfig{}, errors.New("PostgreSQL CDC 仅支持 last-state 升级恢复方式，以保证复制槽与 checkpoint 一致恢复")
	}
	if config.PublicationName == "" {
		return domain.CDCConfig{}, errors.New("PostgreSQL CDC 必须填写 publicationName，平台不会自动创建或修改 publication")
	}
	if !postgreSQLCDCPublicationPattern.MatchString(config.PublicationName) {
		return domain.CDCConfig{}, errors.New("publicationName 只能包含字母、数字、下划线和 $，且必须以字母或下划线开头，长度不超过 63")
	}
	if config.SlotName != "" && !postgreSQLCDCSlotPattern.MatchString(config.SlotName) {
		return domain.CDCConfig{}, errors.New("slotName 只能包含小写字母、数字和下划线，长度不超过 63；留空时平台会自动稳定分配")
	}
	if len(primaryKeyColumns(table)) == 0 {
		return domain.CDCConfig{}, fmt.Errorf("PostgreSQL CDC 需要源表 %s 存在主键，用于 Iceberg v2 upsert；表级 REPLICA IDENTITY DEFAULT 依赖主键", table.TableName)
	}
	capability := s.PostgreSQLCDCCapability(AuthContext{})
	if !capability.Enabled {
		return domain.CDCConfig{}, errors.New(capability.Reason)
	}
	return config, nil
}

func (s *JobService) preparePostgreSQLCDCJob(auth AuthContext, job *domain.SyncJob) error {
	if job == nil || !isPostgreSQLCDCJob(*job) {
		return nil
	}
	if strings.TrimSpace(job.TargetTable) == "" {
		return errors.New("PostgreSQL CDC 必须填写目标表")
	}
	if strings.Contains(job.TargetTable, ".") {
		return errors.New("PostgreSQL CDC 目标表只能填写单表名，不能包含库名或完整路径")
	}
	if strings.TrimSpace(job.TargetCatalog) == "" || strings.TrimSpace(job.TargetDatabase) == "" {
		return errors.New("PostgreSQL CDC 必须填写目标 Catalog 和目标库")
	}
	if strings.TrimSpace(job.CDC.SlotName) == "" {
		job.CDC.SlotName = defaultPostgreSQLCDCSlotName(job.ID)
	}
	if !postgreSQLCDCSlotPattern.MatchString(job.CDC.SlotName) {
		return errors.New("slotName 只能包含小写字母、数字和下划线，长度不超过 63")
	}
	parallelism := job.Resources.Parallelism
	if parallelism < 1 {
		parallelism = 1
	}
	if tooLongName, ok := postgreSQLCDCSlotNameTooLong(job.CDC.SlotName, parallelism); ok {
		return fmt.Errorf("slotName %q 加上增量快照后缀后为 %q，超过 PostgreSQL 复制槽 63 字符上限；请缩短 slotName 或降低任务并行度", job.CDC.SlotName, tooLongName)
	}
	source, sourceErr := s.store.GetUsableSource(auth.CurrentTenantID, job.SourceID)
	if sourceErr != nil {
		// The saved source database is enough for the identity check; a stale
		// or disabled source is reported by the normal save/preview path.
		source = domain.SourceInstance{}
	}
	if err := s.ensurePostgreSQLCDCReleaseIdentity(auth, *job, source); err != nil {
		return err
	}

	jobs, err := s.store.ListJobs(auth.CurrentTenantID)
	if err != nil {
		return err
	}
	for _, other := range jobs {
		if other.ID == job.ID || other.SyncMode != domain.SyncModeCDC || other.SourceID != job.SourceID {
			continue
		}
		otherSlot := strings.TrimSpace(other.CDC.SlotName)
		if otherSlot == "" {
			continue
		}
		if conflict, ok := postgreSQLCDCSlotConflict(job.CDC.SlotName, parallelism, otherSlot, other.Resources.Parallelism); ok {
			return fmt.Errorf("复制槽名冲突：任务 %q 使用的槽名 %q 与当前任务 %q 的增量快照槽重叠，PostgreSQL CDC 要求每个任务使用独立且稳定的复制槽", other.Name, conflict, job.CDC.SlotName)
		}
	}
	return nil
}

// postgreSQLCDCSlotNames returns the slots Flink CDC 3.7.0 uses for one task:
// one global slot plus one slot per incremental snapshot subtask.
func postgreSQLCDCSlotNames(baseSlot string, parallelism int) []string {
	if parallelism < 1 {
		parallelism = 1
	}
	names := make([]string, 0, parallelism+1)
	names = append(names, baseSlot)
	for index := 0; index < parallelism; index++ {
		names = append(names, fmt.Sprintf("%s_%d", baseSlot, index))
	}
	return names
}

func postgreSQLCDCSlotNameTooLong(baseSlot string, parallelism int) (string, bool) {
	for _, name := range postgreSQLCDCSlotNames(baseSlot, parallelism) {
		if len(name) > postgreSQLCDCMaxSlotNameLength {
			return name, true
		}
	}
	return "", false
}

// postgreSQLCDCSlotConflict reports whether the derived slot names of two
// PostgreSQL CDC tasks overlap. Comparing only the configured base names is not
// enough: base "lh_pg_ab" and base "lh_pg_ab_0" produce overlapping slots.
func postgreSQLCDCSlotConflict(leftBase string, leftParallelism int, rightBase string, rightParallelism int) (string, bool) {
	leftBase = strings.TrimSpace(leftBase)
	rightBase = strings.TrimSpace(rightBase)
	if leftBase == "" || rightBase == "" {
		return "", false
	}
	rightSlots := make(map[string]bool)
	for _, name := range postgreSQLCDCSlotNames(rightBase, rightParallelism) {
		rightSlots[name] = true
	}
	for _, name := range postgreSQLCDCSlotNames(leftBase, leftParallelism) {
		if rightSlots[name] {
			return name, true
		}
	}
	return "", false
}

// postgreSQLCDCOwnedSlot reports whether name is the configured base slot or
// one of its numbered incremental snapshot slots. It intentionally does not
// use a generic prefix match, so "lh_pg_ab" never claims "lh_pg_ab_other".
func postgreSQLCDCOwnedSlot(baseSlot string, name string) bool {
	baseSlot = strings.TrimSpace(baseSlot)
	name = strings.TrimSpace(name)
	if baseSlot == "" || name == "" {
		return false
	}
	if name == baseSlot {
		return true
	}
	prefix := baseSlot + "_"
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	index := name[len(prefix):]
	if index == "" {
		return false
	}
	_, err := strconv.Atoi(index)
	return err == nil
}

func defaultPostgreSQLCDCSlotName(jobID string) string {
	sum := sha256.Sum256([]byte("lakehouse-postgres-cdc:" + strings.TrimSpace(jobID)))
	return postgreSQLCDCSlotPrefix + fmt.Sprintf("%x", sum[:8])
}
