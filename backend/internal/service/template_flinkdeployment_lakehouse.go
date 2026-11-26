package service

func defaultLakehouseFlinkDeploymentTemplate() string {
	template := withFlinkBatchTuning(defaultFlinkDeploymentTemplate())
	return lakehouseBatchTemplate(template)
}

func lakehouseBatchTemplate(template string) string {
	template = upsertFlinkConfigurationEntry(template, "table.exec.iceberg.infer-source-parallelism.max", `"24"`)
	template = upsertFlinkConfigurationEntry(template, "kubernetes.taskmanager.cpu.limit-factor", `"80"`)
	template = upsertFlinkConfigurationEntry(template, "taskmanager.numberOfTaskSlots", `"6"`)
	return template
}
