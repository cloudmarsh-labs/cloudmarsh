package service

import (
	"errors"
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"

	"lakehouse-platform/backend/internal/domain"
)

func (s *JobService) normalizeCDCConfigForJob(auth AuthContext, syncMode domain.SyncMode, sourceID string, sourceTableID string, targetSourceID string, input domain.CDCConfig) (domain.CDCConfig, error) {
	if syncMode != domain.SyncModeCDC {
		if isLakehouseEndpoint(sourceID) || !isLakehouseEndpoint(targetSourceID) {
			return domain.CDCConfig{Enabled: false}, nil
		}
		source, table, err := s.loadUsableSourceTableForTemplate(auth, sourceID, sourceTableID)
		if err != nil {
			return domain.CDCConfig{}, err
		}
		if source.Type != domain.SourceTypeKafka {
			return domain.CDCConfig{Enabled: false}, nil
		}
		config, _, err := normalizeKafkaJobConfig(valueOrKafkaConfig(input.Kafka), source, table)
		if err != nil {
			return domain.CDCConfig{}, err
		}
		return domain.CDCConfig{Enabled: false, Kafka: &config}, nil
	}
	if isLakehouseEndpoint(sourceID) || !isLakehouseEndpoint(targetSourceID) {
		return domain.CDCConfig{}, errors.New("CDC 任务当前仅支持 MySQL、MongoDB 或 Kafka 入湖")
	}

	source, table, err := s.loadUsableSourceTableForTemplate(auth, sourceID, sourceTableID)
	if err != nil {
		return domain.CDCConfig{}, err
	}
	if source.Type == domain.SourceTypePostgreSQL {
		return s.normalizePostgreSQLCDCConfig(input, table)
	}
	if source.Type == domain.SourceTypeKafka {
		config, _, err := normalizeKafkaJobConfig(valueOrKafkaConfig(input.Kafka), source, table)
		if err != nil {
			return domain.CDCConfig{}, err
		}
		return domain.CDCConfig{Enabled: false, Kafka: &config}, nil
	}
	if source.Type != domain.SourceTypeMySQL && source.Type != domain.SourceTypeMongoDB {
		return domain.CDCConfig{}, errors.New("CDC 任务当前仅支持 PostgreSQL、MySQL、MongoDB 或 Kafka 数据源")
	}
	if len(primaryKeyColumns(table)) == 0 ||
		(source.Type == domain.SourceTypeMongoDB && !mongoDBCDCCollectionHasIDPrimaryKey(primaryKeyColumns(table))) {
		return domain.CDCConfig{}, fmt.Errorf("CDC 任务需要源表 %s 存在主键，用于 Iceberg upsert", table.TableName)
	}

	config := normalizeCDCConfig(input)
	config.TableTransforms = nil
	if source.Type == domain.SourceTypeMySQL && config.ServerID == "" {
		config.ServerID = defaultCDCServerIDRange(sourceID, sourceTableID)
	}
	if source.Type == domain.SourceTypeMongoDB {
		config.ServerID = ""
		config.ServerTimeZone = ""
	}
	config, err = normalizeMySQLCDCConnectionOptionsForSource(source.Type, source.ConnectionOptions, config)
	if err != nil {
		return domain.CDCConfig{}, err
	}
	if err := validateCDCStartupConfig(source.Type, config); err != nil {
		return domain.CDCConfig{}, err
	}
	return config, nil
}

func normalizeMySQLCDCConnectionOptionsForSource(sourceType domain.SourceType, sourceOptions string, config domain.CDCConfig) (domain.CDCConfig, error) {
	if sourceType != domain.SourceTypeMySQL {
		config.MySQLConnectionOptions = ""
		return config, nil
	}
	normalized, err := normalizeMySQLConnectionOptions(config.MySQLConnectionOptions)
	if err != nil {
		return config, err
	}
	config.MySQLConnectionOptions = normalized
	if _, err := effectiveMySQLConnectionOptions(sourceOptions, normalized); err != nil {
		return config, err
	}
	return config, nil
}

func valueOrKafkaConfig(config *domain.KafkaJobConfig) domain.KafkaJobConfig {
	if config == nil {
		return domain.KafkaJobConfig{}
	}
	return *config
}

func normalizeCDCConfig(input domain.CDCConfig) domain.CDCConfig {
	input.Enabled = true
	input.PublicationName = ""
	input.SlotName = ""
	input.StartupMode = domain.CDCStartupMode(strings.TrimSpace(string(input.StartupMode)))
	input.StartupTimestampMillis = strings.TrimSpace(input.StartupTimestampMillis)
	input.StartupOffsetFile = strings.TrimSpace(input.StartupOffsetFile)
	input.StartupOffsetPos = strings.TrimSpace(input.StartupOffsetPos)
	input.ServerID = strings.TrimSpace(input.ServerID)
	input.ServerTimeZone = strings.TrimSpace(input.ServerTimeZone)
	input.MySQLConnectionOptions = strings.TrimSpace(input.MySQLConnectionOptions)
	input.UpgradeMode = normalizeCDCUpgradeMode(input.UpgradeMode)
	if input.StartupMode == "" {
		input.StartupMode = domain.CDCStartupModeTimestamp
	}
	if input.ServerTimeZone == "" {
		input.ServerTimeZone = "Asia/Shanghai"
	}
	return input
}

func normalizeCDCUpgradeMode(value domain.CDCUpgradeMode) domain.CDCUpgradeMode {
	switch domain.CDCUpgradeMode(strings.TrimSpace(string(value))) {
	case domain.CDCUpgradeModeLastState:
		return domain.CDCUpgradeModeLastState
	case domain.CDCUpgradeModeStateless:
		return domain.CDCUpgradeModeStateless
	default:
		return domain.CDCUpgradeModeSavepoint
	}
}

func validateCDCStartupConfig(sourceType domain.SourceType, config domain.CDCConfig) error {
	if sourceType == domain.SourceTypeMongoDB {
		return validateMongoDBCDCStartupConfig(config)
	}
	switch config.StartupMode {
	case domain.CDCStartupModeInitial, domain.CDCStartupModeEarliestOffset, domain.CDCStartupModeLatestOffset:
		return nil
	case domain.CDCStartupModeTimestamp:
		if config.StartupTimestampMillis == "" {
			return errors.New("CDC timestamp 启动模式需要选择开始消费时间")
		}
		if _, err := strconv.ParseInt(config.StartupTimestampMillis, 10, 64); err != nil {
			return errors.New("CDC timestamp 启动时间必须是毫秒时间戳")
		}
		return nil
	case domain.CDCStartupModeSpecificOffset:
		if config.StartupOffsetFile == "" || config.StartupOffsetPos == "" {
			return errors.New("CDC specific-offset 启动模式需要填写 binlog 文件和 pos")
		}
		if _, err := strconv.ParseInt(config.StartupOffsetPos, 10, 64); err != nil {
			return errors.New("CDC specific-offset 的 pos 必须是数字")
		}
		return nil
	default:
		return errors.New("不支持的 CDC 启动模式")
	}
}

func validateMongoDBCDCStartupConfig(config domain.CDCConfig) error {
	switch config.StartupMode {
	case domain.CDCStartupModeInitial, domain.CDCStartupModeLatestOffset:
		return nil
	case domain.CDCStartupModeTimestamp:
		if config.StartupTimestampMillis == "" {
			return errors.New("MongoDB CDC timestamp 启动模式需要选择开始消费时间")
		}
		if _, err := strconv.ParseInt(config.StartupTimestampMillis, 10, 64); err != nil {
			return errors.New("MongoDB CDC timestamp 启动时间必须是毫秒时间戳")
		}
		return nil
	default:
		return errors.New("MongoDB CDC 当前仅支持 initial、latest-offset、timestamp 启动模式")
	}
}

func defaultCDCServerIDRange(parts ...string) string {
	hash := fnv.New32a()
	for _, part := range parts {
		_, _ = hash.Write([]byte(strings.TrimSpace(part)))
		_, _ = hash.Write([]byte{0})
	}
	start := 5400 + int(hash.Sum32()%50000)
	return fmt.Sprintf("%d-%d", start, start+99)
}
