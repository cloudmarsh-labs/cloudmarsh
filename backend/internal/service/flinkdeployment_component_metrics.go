package service

import "strings"

func jobHasComponentMetrics(yaml string) bool {
	return strings.Contains(yaml, "metrics.reporter.prom.factory.class")
}
