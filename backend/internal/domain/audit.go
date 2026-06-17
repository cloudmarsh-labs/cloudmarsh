package domain

import "time"

type OperationAudit struct {
	ID            string        `gorm:"primaryKey;type:varchar(64)" json:"id"`
	TenantID      string        `gorm:"type:varchar(64);index;not null;default:tenant-platform" json:"tenantId"`
	TenantCode    string        `gorm:"type:varchar(64);index;not null;default:''" json:"tenantCode"`
	TenantName    string        `gorm:"type:varchar(128);not null;default:''" json:"tenantName"`
	ResourceScope ResourceScope `gorm:"type:varchar(32);index;not null;default:platform_internal" json:"resourceScope"`
	UserID        string        `gorm:"type:varchar(64);index;not null" json:"userId"`
	Username      string        `gorm:"type:varchar(64);index;not null;default:''" json:"username"`
	DisplayName   string        `gorm:"type:varchar(128);not null;default:''" json:"displayName"`
	GlobalRole    GlobalRole    `gorm:"type:varchar(32);index;not null;default:user" json:"globalRole"`
	Method        string        `gorm:"type:varchar(16);index;not null" json:"method"`
	Path          string        `gorm:"type:varchar(512);index;not null" json:"path"`
	Route         string        `gorm:"type:varchar(512);index;not null;default:''" json:"route"`
	Action        string        `gorm:"type:varchar(128);index;not null;default:''" json:"action"`
	ResourceType  string        `gorm:"type:varchar(64);index;not null;default:''" json:"resourceType"`
	ResourceID    string        `gorm:"type:varchar(128);index;not null;default:''" json:"resourceId"`
	QueryJSON     string        `gorm:"type:jsonb;not null;default:'{}'" json:"queryJson"`
	RequestJSON   string        `gorm:"type:jsonb;not null;default:'{}'" json:"requestJson"`
	StatusCode    int           `gorm:"index;not null;default:0" json:"statusCode"`
	Success       bool          `gorm:"index;not null;default:false" json:"success"`
	Error         string        `gorm:"type:text;not null;default:''" json:"error,omitempty"`
	ClientIP      string        `gorm:"type:varchar(96);index;not null;default:''" json:"clientIp"`
	UserAgent     string        `gorm:"type:text;not null;default:''" json:"userAgent"`
	LatencyMs     int64         `gorm:"not null;default:0" json:"latencyMs"`
	CreatedAt     time.Time     `gorm:"index" json:"createdAt"`
}
