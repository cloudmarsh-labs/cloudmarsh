package alert

import (
	"time"

	"lakehouse-platform/backend/internal/domain"
)

type SyncJobFailure struct {
	Job             domain.SyncJob
	Run             domain.JobRun
	RuntimeLog      string
	RuntimeLogError string
	RootCause       string
}

type DAGFailure struct {
	Workflow  domain.DAGWorkflow
	Run       domain.DAGRun
	NodeRuns  []domain.DAGNodeRun
	RootCause string
}

type weComMessage struct {
	MsgType  string        `json:"msgtype"`
	Markdown weComMarkdown `json:"markdown"`
}

type weComMarkdown struct {
	Content string `json:"content"`
}

type weComResponse struct {
	ErrCode int    `json:"errcode"`
	ErrMsg  string `json:"errmsg"`
}

type alertDigest struct {
	Title      string
	Kind       string
	Name       string
	Status     string
	RunKey     string
	Reason     string
	Link       string
	OccurredAt time.Time
}
