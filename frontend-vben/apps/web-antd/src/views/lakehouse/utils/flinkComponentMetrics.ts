const METRIC_KEYS = [
  'metrics.reporters',
  'metrics.reporter.prom.factory.class',
  'metrics.reporter.prom.port'
] as const

const METRIC_LINES = [
  '    metrics.reporters: prom',
  '    metrics.reporter.prom.factory.class: org.apache.flink.metrics.prometheus.PrometheusReporterFactory',
  '    metrics.reporter.prom.port: "9249"'
]

export function flinkDeploymentHasComponentMetrics(yaml: string) {
  return yaml.includes('metrics.reporter.prom.factory.class')
}

export function patchFlinkDeploymentComponentMetrics(yaml: string, enabled: boolean) {
  const withoutMetrics = yaml
    .split('\n')
    .filter((line) => !METRIC_KEYS.some((key) => line.trim().startsWith(`${key}:`)))
    .join('\n')
  if (!enabled) {
    return withoutMetrics.replace(/\n{3,}/g, '\n\n')
  }
  if (flinkDeploymentHasComponentMetrics(withoutMetrics)) {
    return withoutMetrics
  }
  const lines = withoutMetrics.split('\n')
  const index = lines.findIndex((line) => line.trim() === 'flinkConfiguration:')
  if (index < 0) {
    return withoutMetrics
  }
  lines.splice(index + 1, 0, ...METRIC_LINES)
  return lines.join('\n')
}
