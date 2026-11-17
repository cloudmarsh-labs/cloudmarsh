export interface OperationAudit {
  id: string
  tenantId: string
  tenantCode: string
  tenantName: string
  resourceScope: 'platform_internal' | 'tenant_private'
  userId: string
  username: string
  displayName: string
  globalRole: 'user' | 'super_admin'
  method: string
  path: string
  route: string
  action: string
  resourceType: string
  resourceId: string
  queryJson: string
  requestJson: string
  statusCode: number
  success: boolean
  error?: string
  clientIp: string
  userAgent: string
  latencyMs: number
  createdAt: string
}

export interface OperationAuditPage {
  items: OperationAudit[]
  total: number
  page: number
  pageSize: number
}

export interface OperationAuditQuery {
  q?: string
  method?: string
  success?: boolean
  tenantId?: string
  userId?: string
  resourceType?: string
}

export interface AuditFilterState {
  q: string
  method: string
  success: '' | 'true' | 'false'
  resourceType: string
}
