package config

import "strings"

// PaimonToIcebergConfig configures the Paimon snapshot adapter image. Paimon
// catalog options remain on each data source so jobs can point at different
// Paimon warehouses. Adapter runner and source connector artifacts have no
// defaults because the stock Flink runtime does not provide them.
type PaimonToIcebergConfig struct {
	Warehouse           string
	FileIO              string
	S3Endpoint          string
	S3PathStyleAccess   string
	S3AccessKey         string
	S3SecretKey         string
	PaimonOptions       string
	TempDatabase        string
	AdapterRunnerJarURL string
	AdapterEntryClass   string
	SourceJarPath       string
	IcebergJarPath      string
}

func (config PaimonToIcebergConfig) Normalized() PaimonToIcebergConfig {
	config.Warehouse = strings.TrimSpace(config.Warehouse)
	config.FileIO = strings.TrimSpace(config.FileIO)
	config.S3Endpoint = strings.TrimSpace(config.S3Endpoint)
	config.S3PathStyleAccess = strings.TrimSpace(config.S3PathStyleAccess)
	config.S3AccessKey = strings.TrimSpace(config.S3AccessKey)
	config.S3SecretKey = strings.TrimSpace(config.S3SecretKey)
	config.PaimonOptions = strings.TrimSpace(config.PaimonOptions)
	config.TempDatabase = strings.ToLower(strings.TrimSpace(config.TempDatabase))
	config.AdapterRunnerJarURL = strings.TrimSpace(config.AdapterRunnerJarURL)
	config.AdapterEntryClass = strings.TrimSpace(config.AdapterEntryClass)
	config.SourceJarPath = strings.TrimSpace(config.SourceJarPath)
	config.IcebergJarPath = strings.TrimSpace(config.IcebergJarPath)
	if config.S3PathStyleAccess == "" {
		config.S3PathStyleAccess = "true"
	}
	if config.S3PathStyleAccess != "true" && config.S3PathStyleAccess != "false" {
		config.S3PathStyleAccess = "true"
	}
	if config.TempDatabase == "" {
		config.TempDatabase = "lakehouse_sync_temp"
	}
	return config
}
