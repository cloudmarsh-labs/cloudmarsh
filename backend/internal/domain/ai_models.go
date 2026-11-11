package domain

import "time"

type AIMessageRole string

const (
	AIMessageRoleUser      AIMessageRole = "user"
	AIMessageRoleAssistant AIMessageRole = "assistant"
	AIMessageRoleSystem    AIMessageRole = "system_summary"
)

type AIToolRisk string

const (
	AIToolRiskReadonly AIToolRisk = "readonly"
	AIToolRiskDraft    AIToolRisk = "draft"
	AIToolRiskMedium   AIToolRisk = "medium"
	AIToolRiskHigh     AIToolRisk = "high"
)

type AIToolCallStatus string

const (
	AIToolCallStatusPlanned  AIToolCallStatus = "planned"
	AIToolCallStatusRunning  AIToolCallStatus = "running"
	AIToolCallStatusSuccess  AIToolCallStatus = "success"
	AIToolCallStatusFailed   AIToolCallStatus = "failed"
	AIToolCallStatusCanceled AIToolCallStatus = "canceled"
)

type AIConversation struct {
	ID            string        `gorm:"primaryKey;type:varchar(64)" json:"id"`
	TenantID      string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	UserID        string        `gorm:"type:varchar(64);index;not null" json:"userId"`
	Title         string        `gorm:"type:varchar(255);not null" json:"title"`
	Page          string        `gorm:"type:varchar(64);index;not null;default:ai_task_console" json:"page"`
	ContextType   string        `gorm:"type:varchar(32);index;not null;default:''" json:"contextType"`
	ContextID     string        `gorm:"type:varchar(64);index;not null;default:''" json:"contextId"`
	CreatedAt     time.Time     `json:"createdAt"`
	UpdatedAt     time.Time     `json:"updatedAt"`
}

type AIMessage struct {
	ID             string        `gorm:"primaryKey;type:varchar(64)" json:"id"`
	ConversationID string        `gorm:"type:varchar(64);index;not null" json:"conversationId"`
	TenantID       string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope  ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	Role           AIMessageRole `gorm:"type:varchar(32);index;not null" json:"role"`
	Content        string        `gorm:"type:text;not null" json:"content"`
	Intent         string        `gorm:"type:varchar(64);index;not null;default:''" json:"intent,omitempty"`
	EntityType     string        `gorm:"type:varchar(32);index;not null;default:''" json:"entityType,omitempty"`
	EntityID       string        `gorm:"type:varchar(64);index;not null;default:''" json:"entityId,omitempty"`
	CreatedAt      time.Time     `json:"createdAt"`
}

type AIToolCall struct {
	ID             string           `gorm:"primaryKey;type:varchar(64)" json:"id"`
	ConversationID string           `gorm:"type:varchar(64);index;not null" json:"conversationId"`
	MessageID      string           `gorm:"type:varchar(64);index;not null;default:''" json:"messageId"`
	TenantID       string           `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope  ResourceScope    `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	ToolName       string           `gorm:"type:varchar(96);index;not null" json:"toolName"`
	RiskLevel      AIToolRisk       `gorm:"type:varchar(32);index;not null" json:"riskLevel"`
	Status         AIToolCallStatus `gorm:"type:varchar(32);index;not null" json:"status"`
	InputJSON      string           `gorm:"type:jsonb;not null;default:'{}'" json:"inputJson"`
	OutputJSON     string           `gorm:"type:jsonb;not null;default:'{}'" json:"outputJson"`
	Error          string           `gorm:"type:text;not null;default:''" json:"error,omitempty"`
	CreatedAt      time.Time        `json:"createdAt"`
	UpdatedAt      time.Time        `json:"updatedAt"`
	FinishedAt     *time.Time       `json:"finishedAt,omitempty"`
}

type AIActionAudit struct {
	ID            string        `gorm:"primaryKey;type:varchar(64)" json:"id"`
	TenantID      string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	UserID        string        `gorm:"type:varchar(64);index;not null" json:"userId"`
	Action        string        `gorm:"type:varchar(96);index;not null" json:"action"`
	ResourceType  string        `gorm:"type:varchar(32);index;not null" json:"resourceType"`
	ResourceID    string        `gorm:"type:varchar(64);index;not null" json:"resourceId"`
	Confirmed     bool          `gorm:"not null;default:false" json:"confirmed"`
	BeforeJSON    string        `gorm:"type:jsonb;not null;default:'{}'" json:"beforeJson"`
	AfterJSON     string        `gorm:"type:jsonb;not null;default:'{}'" json:"afterJson"`
	Status        string        `gorm:"type:varchar(32);index;not null" json:"status"`
	Error         string        `gorm:"type:text;not null;default:''" json:"error,omitempty"`
	CreatedAt     time.Time     `json:"createdAt"`
}

type ConsoleArtifact struct {
	ID             string        `gorm:"primaryKey;type:varchar(64)" json:"id"`
	TenantID       string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	ResourceScope  ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	ConversationID string        `gorm:"type:varchar(64);index;not null" json:"conversationId"`
	UserID         string        `gorm:"type:varchar(64);index;not null" json:"userId"`
	ObjectKey      string        `gorm:"type:text;not null" json:"-"`
	FileName       string        `gorm:"type:varchar(512);not null" json:"fileName"`
	ContentType    string        `gorm:"type:varchar(128);not null;default:application/octet-stream" json:"contentType"`
	Size           int64         `gorm:"not null;default:0" json:"size"`
	CreatedAt      time.Time     `json:"createdAt"`
	ExpiresAt      time.Time     `gorm:"index" json:"expiresAt"`
}
