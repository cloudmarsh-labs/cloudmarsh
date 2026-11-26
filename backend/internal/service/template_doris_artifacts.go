package service

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"lakehouse-platform/backend/internal/domain"
)

func (s *ArtifactTemplateService) buildDorisFlinkDeployment(job domain.SyncJob) string {
	deployment, _ := s.defaultDorisFlinkDeploymentRuntimeWithResources(job, s.defaultManagedFlinkDeploymentTemplate(), job.Resources)
	return deployment
}

func setDorisFlinkParallelism(template string, parallelism int) string {
	quoted := fmt.Sprintf(`"%d"`, maxInt(parallelism, 1))
	return upsertFlinkConfigurationEntry(
		upsertFlinkConfigurationEntry(template, "parallelism.default", quoted),
		"table.exec.resource.default-parallelism",
		quoted,
	)
}

func setDorisRestartStrategyNone(deployment string) string {
	return upsertFlinkConfigurationEntry(deployment, "restart-strategy.type", "none")
}

const (
	dorisSQLTemplateVolume = "sql-template"
	dorisRenderedSQLVolume = "rendered-sql"
)

// namespacedDorisVolume prevents two Doris FlinkDeployments in the same
// namespace from overwriting each other's pod template volumes. Pod template
// volume names are shared within the namespace even when mount paths differ.
func namespacedDorisVolume(volume, runtimeName string) string {
	digest := sha256.Sum256([]byte(runtimeName + "/" + volume))
	suffix := "-" + hex.EncodeToString(digest[:])[:7]
	return strings.TrimSuffix(k8sJoinedName(runtimeName, volume, 63-len(suffix)), "-") + suffix
}

type dorisVolumeNames struct {
	sqlTemplate string
	renderedSQL string
}

func dorisVolumeNamesFor(baseName string) dorisVolumeNames {
	if strings.TrimSpace(baseName) == "" {
		baseName = "doris"
	}
	return dorisVolumeNames{
		sqlTemplate: namespacedDorisVolume(dorisSQLTemplateVolume, baseName),
		renderedSQL: namespacedDorisVolume(dorisRenderedSQLVolume, baseName),
	}
}

func (s *ArtifactTemplateService) defaultDorisFlinkDeploymentRuntimeWithResources(job domain.SyncJob, template string, resources domain.ResourceSpec) (string, error) {
	deployment := s.buildDorisFlinkDeploymentFromTemplate(job, template, resources)
	if strings.TrimSpace(deployment) == "" {
		return "", errors.New("Doris FlinkDeployment 模板渲染不完整，请恢复默认运行模板")
	}
	if job.SQLMode != domain.SQLModeCustom {
		deployment = insertDorisJarDownloads(deployment, s.cfg.DorisDriverJarURL, s.cfg.DorisFlinkConnectorJarURL)
		deployment = injectDorisRuntimeEnvironment(deployment, job)
		// Flink's parent classloader must see both the connector factory and its
		// MySQL driver. Keep both JARs in usrlib and avoid duplicate mounts that
		// differ from the fetch-deps download path.
		deployment = removeDorisLegacyJarMounts(deployment)
		if strings.EqualFold(strings.TrimSpace(s.cfg.FlinkArtifactMode), "image") {
			deployment = stripFlinkSharedArtifacts(deployment)
		}
	}
	replicas := maxInt(resources.TaskManagerReplicas, 1)
	parallelism := maxInt(resources.Parallelism, 1)
	deployment = normalizeDorisReplicaLine(deployment, replicas)
	deployment = setDorisFlinkParallelism(deployment, parallelism)
	deployment = normalizeFlinkDeploymentResourceLines(deployment, resources)
	return setDorisFlinkParallelism(deployment, parallelism), nil
}

func (s *ArtifactTemplateService) buildDorisOverrideDeployment(job domain.SyncJob) (string, error) {
	override := strings.TrimSpace(job.FlinkDeploymentOverride)
	if override == "" {
		return "", nil
	}
	return override, nil
}

func insertDorisJarDownloads(deployment, driverURL, connectorURL string) string {
	line := `              download_if_missing "${COREJARS_DIR}/flink-connector-jdbc.jar" `
	at := strings.Index(deployment, line)
	if at < 0 {
		return deployment
	}
	end := strings.Index(deployment[at:], "\n")
	if end < 0 {
		return deployment
	}
	end += at
	downloads := fmt.Sprintf(`
              download_if_missing "${USRLIB_DIR}/doris-mysql-connector-j.jar" "%s"
              download_if_missing "${USRLIB_DIR}/flink-doris-connector.jar" "%s"`, driverURL, connectorURL)
	return deployment[:end] + downloads + deployment[end:]
}

func removeDorisLegacyJarMounts(deployment string) string {
	for _, name := range []string{"doris-mysql-connector-j.jar", "flink-doris-connector.jar"} {
		mount := "\n            - name: shared-jars\n              mountPath: /opt/flink/lib/" + name + "\n              subPath: corejars/" + name
		deployment = strings.Replace(deployment, mount, "", 1)
		usrlibMount := strings.Replace(mount, "subPath: corejars/", "subPath: usrlib/", 1)
		deployment = strings.Replace(deployment, usrlibMount, "", 1)
	}
	return deployment
}

func setDorisRuntimeModeBatch(deployment string) string {
	return upsertFlinkConfigurationEntry(deployment, "execution.runtime-mode", "BATCH")
}

// setDorisIncrementalWindow freezes the scheduled run's window, excluding the
// unfinished tail of the source table. An hourly overlap replaces the source
// table's current-hour data on the next run; the completion margin in the
// CronJob leaves enough time for the previous load to finish.
func setDorisIncrementalWindow(template string, lookbackHours int) string {
	template = strings.Replace(template, `date +%%s`, `date +%s`, 1)
	startLine := `WINDOW_START_TS="$((WINDOW_END_TS - 3600))"`
	if !strings.Contains(template, startLine) {
		return template
	}
	for _, baseEnd := range []string{`WINDOW_END_TS="$(date +%s)"`, `WINDOW_END_TS="$(date +%%s)"`} {
		template = strings.Replace(template, baseEnd, `WINDOW_RUN_TS="$(date +%s)"`, 1)
	}
	endLine := `WINDOW_END_TS="$((WINDOW_RUN_TS - WINDOW_RUN_TS % 3600 - 3600))"`
	newStartLine := fmt.Sprintf(`WINDOW_START_TS="$((WINDOW_END_TS - (%d + 1) * 3600))"`, lookbackHours)
	return strings.Replace(template, startLine, endLine+"\n              "+newStartLine, 1)
}

func (s *ArtifactTemplateService) defaultManagedFlinkDeploymentTemplate() string {
	// Doris has its own runtime contract: BATCH mode, the SQL renderer, the
	// Doris connector, and the Secret. It must not inherit every later base
	// template change, which can shift positional arguments or change the
	// runtime mode back to streaming.
	if strings.TrimSpace(s.dorisFlinkDeploymentTemplate) != "" {
		return s.dorisFlinkDeploymentTemplate
	}
	if s.runtimeTemplateRepo != nil {
		if template, err := s.runtimeTemplateRepo.GetDefaultRuntimeTemplate(domain.RuntimeTemplateTypeFlinkDeployment); err == nil && strings.TrimSpace(template.Content) != "" {
			return normalizeFlinkDeploymentFetchDepsTemplate(template.Content)
		}
	}
	return defaultFlinkDeploymentTemplate()
}

func dorisLookbackHours(job domain.SyncJob) int {
	if job.DorisSink.LookbackHours > 0 {
		return job.DorisSink.LookbackHours
	}
	return defaultDorisIncrementalLookbackHours
}

func injectDorisRuntimeEnvironment(deployment string, job domain.SyncJob) string {
	secretName := strings.TrimSpace(job.DorisSink.SecretName)
	if secretName == "" {
		secretName = buildDorisSecretName(job.ID)
	}
	env := fmt.Sprintf(`            - name: DORIS_FE_NODES
              value: %q
            - name: DORIS_DATABASE
              value: %q
            - name: DORIS_TABLE
              value: %q
            - name: DORIS_USERNAME
              value: %q
            - name: DORIS_PASSWORD
              valueFrom:
                secretKeyRef:
                  name: %q
                  key: password
            - name: DORIS_LABEL_PREFIX
              value: "lakehouse_%s"`, strings.TrimSpace(job.DorisSink.FENodes), job.TargetDatabase, job.TargetTable, job.DorisSink.Username, secretName, strings.ToLower(job.ID))
	marker := `          env:
            - name: TZ
              value: "Asia/Shanghai"`
	if !strings.Contains(deployment, marker) {
		return deployment
	}
	return strings.Replace(deployment, marker, marker+"\n"+env, 1)
}

// repairDorisLegacyRuntimeTemplate copies missing containers to a malformed
// old runtime template. Admin edits to init scripts, images, and resources
// are retained; the default supplies only absent runtime pieces.
func repairDorisLegacyRuntimeTemplate(rendered, defaultDeployment string) (string, error) {
	var source, base yaml.Node
	if err := yaml.Unmarshal([]byte(rendered), &source); err != nil {
		return "", err
	}
	if err := yaml.Unmarshal([]byte(defaultDeployment), &base); err != nil {
		return "", err
	}
	if len(source.Content) == 0 || len(base.Content) == 0 {
		return "", errors.New("empty FlinkDeployment YAML")
	}
	copyDorisContainers(source.Content[0], base.Content[0])
	output, err := yaml.Marshal(&source)
	if err != nil {
		return "", err
	}
	return string(output), nil
}

func copyDorisContainers(source, base *yaml.Node) {
	sourceSpec := dorisYAMLMapValue(source, "spec")
	baseSpec := dorisYAMLMapValue(base, "spec")
	if sourceSpec == nil || baseSpec == nil {
		return
	}
	sourcePodSpec := dorisYAMLMapValue(dorisYAMLMapValue(sourceSpec, "podTemplate"), "spec")
	basePodSpec := dorisYAMLMapValue(dorisYAMLMapValue(baseSpec, "podTemplate"), "spec")
	if sourcePodSpec == nil || basePodSpec == nil {
		return
	}
	sourceContainers := dorisYAMLMapValue(sourcePodSpec, "containers")
	baseContainers := dorisYAMLMapValue(basePodSpec, "containers")
	if sourceContainers == nil || baseContainers == nil {
		return
	}
	mergeDorisYAMLMapping(sourceSpec, baseSpec, false)
	mergeDorisYAMLMapping(sourcePodSpec, basePodSpec, true)
	sourceContainers = dorisYAMLMapValue(sourcePodSpec, "containers")
	baseContainers = dorisYAMLMapValue(basePodSpec, "containers")
	present := make(map[string]struct{}, len(sourceContainers.Content))
	for _, container := range sourceContainers.Content {
		if name := dorisYAMLMapValue(container, "name"); name != nil {
			present[name.Value] = struct{}{}
		}
	}
	missing := make([]*yaml.Node, 0)
	for _, container := range baseContainers.Content {
		name := dorisYAMLMapValue(container, "name")
		if name != nil {
			if _, exists := present[name.Value]; !exists {
				copied := new(yaml.Node)
				if err := copied.Encode(container); err == nil {
					missing = append(missing, copied)
				}
			}
		}
	}
	sourceContainers.Content = append(sourceContainers.Content, missing...)
}

func mergeDorisYAMLMapping(dst, base *yaml.Node, pod bool) {
	if dst == nil || base == nil || dst.Kind != yaml.MappingNode || base.Kind != yaml.MappingNode {
		return
	}
	for index := 0; index+1 < len(base.Content); index += 2 {
		key, baseValue := base.Content[index].Value, base.Content[index+1]
		dstValue := dorisYAMLMapValue(dst, key)
		// Pod template volumes are task-scoped; the base task must never reuse
		// another Doris task's SQL ConfigMap or empty directory.
		if key == "volumes" {
			if dstValue == nil {
				if copied := dorisCopiedYAMLNode(baseValue); copied != nil {
					dst.Content = append(dst.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, copied)
				}
			}
			continue
		}
		if dstValue != nil {
			continue
		}
		if pod || baseValue.Kind == yaml.MappingNode || baseValue.Kind == yaml.SequenceNode {
			if copied := dorisCopiedYAMLNode(baseValue); copied != nil {
				dst.Content = append(dst.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, copied)
			}
		}
	}
}

func dorisCopiedYAMLNode(node *yaml.Node) *yaml.Node {
	if node == nil {
		return nil
	}
	copied := new(yaml.Node)
	if err := copied.Encode(node); err != nil {
		return nil
	}
	return copied
}

func mergeDorisContainers(dst, _ *yaml.Node, base, _ *yaml.Node) {
	if dst == nil || base == nil {
		return
	}
	for key, baseValue := range dorisYAMLPairs(base) {
		dstValue := dorisYAMLMapValue(dst, key)
		if dstValue != nil {
			continue
		}
		switch key {
		case "containers":
			continue
		case "volumes", "volumeMounts", "volumeClaimTemplates", "initContainers":
			if baseValue.Kind == yaml.SequenceNode {
				copied := new(yaml.Node)
				_ = copied.Encode(baseValue)
				dst.Content = append(dst.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, copied)
			}
		default:
			if dstValue == nil && (baseValue.Kind == yaml.MappingNode || baseValue.Kind == yaml.SequenceNode) {
				copied := new(yaml.Node)
				_ = copied.Encode(baseValue)
				dst.Content = append(dst.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: key}, copied)
			}
		}
	}
}

func dorisYAMLPairs(node *yaml.Node) map[string]*yaml.Node {
	result := make(map[string]*yaml.Node)
	if node == nil || node.Kind != yaml.MappingNode {
		return result
	}
	for index := 0; index+1 < len(node.Content); index += 2 {
		result[node.Content[index].Value] = node.Content[index+1]
	}
	return result
}

func dorisYAMLMapValue(node *yaml.Node, key string) *yaml.Node {
	value := dorisYAMLPairs(node)[key]
	if value != nil && value.Kind == yaml.MappingNode {
		return value
	}
	return nil
}
