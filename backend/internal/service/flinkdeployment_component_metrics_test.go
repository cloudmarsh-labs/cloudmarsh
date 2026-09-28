package service

import "testing"

func TestJobHasComponentMetrics(t *testing.T) {
	if jobHasComponentMetrics("") {
		t.Fatal("empty yaml should be false")
	}
	if jobHasComponentMetrics("flinkConfiguration:\n    parallelism.default: \"1\"") {
		t.Fatal("plain yaml should be false")
	}
	enabled := "    metrics.reporter.prom.factory.class: org.apache.flink.metrics.prometheus.PrometheusReporterFactory"
	if !jobHasComponentMetrics(enabled) {
		t.Fatal("prometheus factory should be true")
	}
}
