import type { JobRunStatus } from './domain'

export type LineageNodeStatus = 'normal' | 'failed' | 'impacted'
export type LineageEdgeStatus = 'normal' | 'failed' | 'impacted'
export type LineageNodeKind = 'lakehouse' | 'external'
export type LineageEdgeType = 'ingest' | 'model' | 'export' | 'external' | 'unknown'

export interface LineageNode {
  id: string
  label: string
  fullName: string
  catalog?: string
  database: string
  table: string
  sourceId?: string
  tenantId?: string
  kind: LineageNodeKind
  status: LineageNodeStatus
  upstream: number
  downstream: number
  searchText: string
}

export interface LineageEdge {
  id: string
  source: string
  target: string
  label: string
  jobId: string
  jobName: string
  tenantId?: string
  tenantCode?: string
  tenantName?: string
  lineageType?: LineageEdgeType
  status: LineageEdgeStatus
  lastRunStatus?: JobRunStatus
  errorSummary?: string
  updatedAt: string
}

export interface LineageStats {
  nodeCount: number
  edgeCount: number
  failedEdgeCount: number
  impactedEdgeCount: number
  tenantCount: number
}

export interface LineageMap {
  nodes: LineageNode[]
  edges: LineageEdge[]
  stats: LineageStats
}
