package service

import "testing"

func TestParseResourceScaleDecisionNotOOM(t *testing.T) {
	decision, err := parseResourceScaleDecision(`{
		"isOom": false,
		"rootCause": "success_or_no_failure",
		"summary": "日志只有 JVM 参数和正常 Metaspace 信息，不能作为 OOM 证据。",
		"evidence": ["JVM Metaspace: 256.000mb"],
		"recommendation": "无需扩容，先确认任务是否实际失败。",
		"confidence": "high"
	}`)
	if err != nil {
		t.Fatalf("parseResourceScaleDecision() error = %v", err)
	}
	if decision.IsOOM {
		t.Fatalf("decision should not be OOM: %#v", decision)
	}
	if decision.RootCause != "success_or_no_failure" {
		t.Fatalf("rootCause = %q, want success_or_no_failure", decision.RootCause)
	}
}

func TestParseResourceScaleDecisionOOM(t *testing.T) {
	decision, err := parseResourceScaleDecision("```json\n{\"isOom\":true,\"rootCause\":\"oom\",\"summary\":\"TaskManager 被 OOMKilled。\",\"evidence\":[\"OOMKilled\"],\"recommendation\":\"扩容 TaskManager。\",\"confidence\":\"high\"}\n```")
	if err != nil {
		t.Fatalf("parseResourceScaleDecision() error = %v", err)
	}
	if !decision.IsOOM {
		t.Fatalf("decision should be OOM: %#v", decision)
	}
	if len(decision.Evidence) != 1 || decision.Evidence[0] != "OOMKilled" {
		t.Fatalf("evidence = %#v, want OOMKilled", decision.Evidence)
	}
}

func TestParseResourceScaleDecisionNetworkBuffer(t *testing.T) {
	decision, err := parseResourceScaleDecision(`{
		"isOom": true,
		"rootCause": "network_buffer",
		"summary": "TaskManager network buffer 不足，允许提升 TaskManager 内存。",
		"evidence": ["Insufficient number of network buffers"],
		"recommendation": "扩容 TaskManager 内存并确认 slot 配置。",
		"confidence": "high"
	}`)
	if err != nil {
		t.Fatalf("parseResourceScaleDecision() error = %v", err)
	}
	if !decision.IsOOM {
		t.Fatalf("decision should allow scale up for network buffer shortage: %#v", decision)
	}
	if decision.RootCause != "network_buffer" {
		t.Fatalf("rootCause = %q, want network_buffer", decision.RootCause)
	}
	if len(decision.Evidence) != 1 || decision.Evidence[0] != "Insufficient number of network buffers" {
		t.Fatalf("evidence = %#v, want network buffer evidence", decision.Evidence)
	}
}
