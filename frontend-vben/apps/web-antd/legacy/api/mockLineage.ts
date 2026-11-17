// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import type { SyncJob } from '../types/domain'
import type { LineageEdge, LineageMap, LineageNode } from '../types/lineage'
import type { LineageMapQuery } from './client'

interface LineageRef {
  id: string
  label: string
  fullName: string
  catalog?: string
  database: string
  table: string
  sourceId?: string
  tenantId?: string
  kind: LineageNode['kind']
}

interface MockLineageTenant {
  id: string
  code: string
  name: string
}

export function buildMockLineageMap(
  jobs: SyncJob[],
  query: LineageMapQuery = {},
  tenants: MockLineageTenant[] = []
): LineageMap {
  const fullMap = buildMockFullLineageMap(jobs, tenants)
  if (query.mode === 'neighborhood') {
    return buildNeighborhoodMap(fullMap, query)
  }
  return fullMap
}

function buildMockFullLineageMap(jobs: SyncJob[], tenants: MockLineageTenant[]): LineageMap {
  const nodesById = new Map<string, LineageNode>()
  const edges: LineageEdge[] = []
  const downstream = new Map<string, number[]>()
  const tenantIds = new Set<string>()
  const tenantsById = new Map(tenants.map((tenant) => [tenant.id, tenant]))

  jobs.forEach((job) => {
    const source = sourceRef(job)
    const target = targetRef(job)
    ensureNode(nodesById, source)
    ensureNode(nodesById, target)

    nodesById.get(source.id)!.downstream += 1
    nodesById.get(target.id)!.upstream += 1

    const tenantId = readTenantId(job)
    if (tenantId) {
      tenantIds.add(tenantId)
    }

    const failed = job.lastRun?.status === 'failed'
    const tenant = tenantsById.get(tenantId)
    const edge: LineageEdge = {
      id: job.id,
      source: source.id,
      target: target.id,
      label: job.name,
      jobId: job.id,
      jobName: job.name,
      tenantId,
      tenantCode: tenant?.code,
      tenantName: tenant?.name,
      lineageType: lineageEdgeType(source, target),
      status: failed ? 'failed' : 'normal',
      lastRunStatus: job.lastRun?.status,
      errorSummary: job.lastRun?.errorSummary,
      updatedAt: job.updatedAt
    }

    if (failed) {
      nodesById.get(target.id)!.status = 'failed'
    }
    downstream.set(source.id, [...(downstream.get(source.id) ?? []), edges.length])
    edges.push(edge)
  })

  markDownstreamImpact(nodesById, edges, downstream)

  const nodes = [...nodesById.values()].sort((left, right) => {
    if (left.kind !== right.kind) {
      return left.kind.localeCompare(right.kind)
    }
    return left.fullName.localeCompare(right.fullName)
  })

  return {
    nodes,
    edges,
    stats: {
      nodeCount: nodes.length,
      edgeCount: edges.length,
      failedEdgeCount: edges.filter((edge) => edge.status === 'failed').length,
      impactedEdgeCount: edges.filter((edge) => edge.status === 'impacted').length,
      tenantCount: tenantIds.size || 1
    }
  }
}

function buildOverviewMap(fullMap: LineageMap): LineageMap {
  const groups = new Map<string, LineageNode>()
  const groupEdges = new Map<string, LineageEdge>()
  const nodeLookup = new Map(fullMap.nodes.map((node) => [node.id, node]))

  fullMap.nodes.forEach((node) => {
    const groupId = overviewGroupId(node)
    const existing = groups.get(groupId)
    if (existing) {
      existing.searchText = `${existing.searchText} ${node.searchText}`
      if (node.status === 'failed' || (node.status === 'impacted' && existing.status === 'normal')) {
        existing.status = node.status
      }
      return
    }
    groups.set(groupId, overviewNode(node, groupId))
  })

  fullMap.edges.forEach((edge) => {
    const source = nodeLookup.get(edge.source)
    const target = nodeLookup.get(edge.target)
    if (!source || !target) return
    const sourceGroupId = overviewGroupId(source)
    const targetGroupId = overviewGroupId(target)
    if (sourceGroupId === targetGroupId) return

    const key = `${sourceGroupId}->${targetGroupId}`
    const existing = groupEdges.get(key)
    const next: LineageEdge =
      existing ?? {
        id: `overview:${key}`,
        source: sourceGroupId,
        target: targetGroupId,
        label: overviewEdgeLabel(edge.lineageType),
        jobId: edge.jobId,
        jobName: edge.jobName,
        tenantId: edge.tenantId,
        tenantCode: edge.tenantCode,
        tenantName: edge.tenantName,
        lineageType: edge.lineageType,
        status: 'normal',
        lastRunStatus: edge.lastRunStatus,
        errorSummary: edge.errorSummary,
        updatedAt: edge.updatedAt
      }
    if (edge.status === 'failed' || (edge.status === 'impacted' && next.status === 'normal')) {
      next.status = edge.status
      next.jobId = edge.jobId
      next.jobName = edge.jobName
      next.tenantId = edge.tenantId
      next.tenantCode = edge.tenantCode
      next.tenantName = edge.tenantName
      next.errorSummary = edge.errorSummary
    }
    if (new Date(edge.updatedAt).getTime() > new Date(next.updatedAt).getTime()) {
      next.updatedAt = edge.updatedAt
    }
    groupEdges.set(key, next)
  })

  const nodesById = new Map<string, LineageNode>()
  groups.forEach((node) => {
    node.upstream = 0
    node.downstream = 0
    nodesById.set(node.id, node)
  })
  const edges = [...groupEdges.values()]
  const downstream = new Map<string, number[]>()
  edges.forEach((edge, index) => {
    const source = nodesById.get(edge.source)
    const target = nodesById.get(edge.target)
    if (source) source.downstream += 1
    if (target) {
      target.upstream += 1
      if (edge.status === 'failed') target.status = 'failed'
    }
    downstream.set(edge.source, [...(downstream.get(edge.source) ?? []), index])
  })
  markDownstreamImpact(nodesById, edges, downstream)

  return {
    nodes: [...nodesById.values()],
    edges,
    stats: {
      ...fullMap.stats,
      failedEdgeCount: edges.filter((edge) => edge.status === 'failed').length,
      impactedEdgeCount: edges.filter((edge) => edge.status === 'impacted').length
    }
  }
}

function buildNeighborhoodMap(fullMap: LineageMap, query: LineageMapQuery): LineageMap {
  const nodeLookup = new Map(fullMap.nodes.map((node) => [node.id, node]))
  const centerId = query.nodeId || matchNode(fullMap.nodes, query.q ?? '')?.id
  if (!centerId) {
    return {
      nodes: [],
      edges: [],
      stats: { ...fullMap.stats, nodeCount: 0, edgeCount: 0, failedEdgeCount: 0, impactedEdgeCount: 0 }
    }
  }

  const depth = Math.max(1, Math.min(query.depth ?? 2, 5))
  const edgeByNode = new Map<string, LineageEdge[]>()
  fullMap.edges.forEach((edge) => {
    edgeByNode.set(edge.source, [...(edgeByNode.get(edge.source) ?? []), edge])
    edgeByNode.set(edge.target, [...(edgeByNode.get(edge.target) ?? []), edge])
  })

  const selectedNodes = new Set<string>([centerId])
  const selectedEdges = new Set<string>()
  let frontier = [centerId]
  for (let currentDepth = 0; currentDepth < depth; currentDepth += 1) {
    const next: string[] = []
    frontier.forEach((nodeId) => {
      ;(edgeByNode.get(nodeId) ?? []).forEach((edge) => {
        selectedEdges.add(edge.id)
        const other = edge.source === nodeId ? edge.target : edge.source
        if (selectedNodes.has(other)) return
        selectedNodes.add(other)
        next.push(other)
      })
    })
    frontier = next
    if (frontier.length === 0) break
  }

  const nodesById = new Map<string, LineageNode>()
  selectedNodes.forEach((nodeId) => {
    const node = nodeLookup.get(nodeId)
    if (!node) return
    nodesById.set(nodeId, { ...node, upstream: 0, downstream: 0, status: 'normal' })
  })

  const edges = fullMap.edges.filter((edge) => selectedEdges.has(edge.id) && nodesById.has(edge.source) && nodesById.has(edge.target))
  const downstream = new Map<string, number[]>()
  edges.forEach((edge, index) => {
    nodesById.get(edge.source)!.downstream += 1
    const target = nodesById.get(edge.target)!
    target.upstream += 1
    if (edge.status === 'failed') target.status = 'failed'
    downstream.set(edge.source, [...(downstream.get(edge.source) ?? []), index])
  })
  markDownstreamImpact(nodesById, edges, downstream)
  const nodes = [...nodesById.values()]
  return {
    nodes,
    edges,
    stats: {
      nodeCount: nodes.length,
      edgeCount: edges.length,
      failedEdgeCount: edges.filter((edge) => edge.status === 'failed').length,
      impactedEdgeCount: edges.filter((edge) => edge.status === 'impacted').length,
      tenantCount: new Set(edges.map((edge) => edge.tenantId).filter(Boolean)).size || 1
    }
  }
}

function matchNode(nodes: LineageNode[], keyword: string) {
  const cleanKeyword = keyword.trim().toLowerCase()
  if (!cleanKeyword) return undefined
  return (
    nodes.find(
      (node) =>
        node.id.toLowerCase() === cleanKeyword ||
        node.fullName.toLowerCase() === cleanKeyword ||
        node.table.toLowerCase() === cleanKeyword
    ) ?? nodes.find((node) => node.searchText.includes(cleanKeyword))
  )
}

function overviewGroupId(node: LineageNode) {
  if (node.kind === 'external') {
    return ['overview', 'external', node.sourceId || node.catalog, node.database].filter(Boolean).join(':').toLowerCase()
  }
  return ['overview', 'lakehouse', node.catalog || 'lakehouse', node.database].filter(Boolean).join(':').toLowerCase()
}

function overviewNode(node: LineageNode, id: string): LineageNode {
  const label = node.kind === 'external' ? node.database || node.sourceId || '外部数据源' : node.database || node.label
  const fullName =
    node.kind === 'external'
      ? [node.sourceId, node.database].filter(Boolean).join('.')
      : [node.catalog, node.database].filter(Boolean).join('.')
  return {
    ...node,
    id,
    label,
    fullName: fullName || label,
    table: '',
    upstream: 0,
    downstream: 0
  }
}

function overviewEdgeLabel(type?: LineageEdge['lineageType']) {
  if (type === 'ingest') return '入湖'
  if (type === 'model') return '建模'
  if (type === 'export') return '出湖'
  if (type === 'external') return '外部'
  return '依赖'
}

function lineageEdgeType(source: LineageRef, target: LineageRef): LineageEdge['lineageType'] {
  if (source.kind === 'external' && target.kind === 'lakehouse') return 'ingest'
  if (source.kind === 'lakehouse' && target.kind === 'lakehouse') return 'model'
  if (source.kind === 'lakehouse' && target.kind === 'external') return 'export'
  if (source.kind === 'external' && target.kind === 'external') return 'external'
  return 'unknown'
}

function sourceRef(job: SyncJob): LineageRef {
  if (isLakehouse(job.sourceId)) {
    return tableRef('lakehouse', job.sourceCatalog || 'lakehouse', job.sourceDatabase, job.sourceTable, job.sourceId, 'lakehouse')
  }
  return tableRef('source', job.sourceId, job.sourceDatabase, job.sourceTable, job.sourceId, 'external')
}

function targetRef(job: SyncJob): LineageRef {
  if (isLakehouse(job.targetSourceId)) {
    return tableRef('lakehouse', job.targetCatalog || 'lakehouse', job.targetDatabase, job.targetTable, job.targetSourceId, 'lakehouse')
  }
  return tableRef('source', job.targetSourceId, job.targetDatabase, job.targetTable, job.targetSourceId, 'external')
}

function tableRef(
  namespace: string,
  catalog: string,
  database: string,
  table: string,
  sourceId: string,
  kind: LineageNode['kind']
): LineageRef {
  const cleanCatalog = catalog.trim()
  const cleanDatabase = database.trim()
  const cleanTable = table.trim()
  const fullName = [cleanCatalog, cleanDatabase, cleanTable].filter(Boolean).join('.') || '未命名表'
  let label = cleanTable || '未命名表'
  if (label === '未命名表' && fullName !== '未命名表') {
    label = fullName
  }
  return {
    id: [namespace, cleanCatalog, cleanDatabase, cleanTable].join(':').toLowerCase(),
    label,
    fullName,
    catalog: cleanCatalog,
    database: cleanDatabase,
    table: cleanTable,
    sourceId,
    tenantId: '',
    kind
  }
}

function ensureNode(nodesById: Map<string, LineageNode>, ref: LineageRef) {
  if (nodesById.has(ref.id)) {
    return
  }

  nodesById.set(ref.id, {
    id: ref.id,
    label: ref.label,
    fullName: ref.fullName,
    catalog: ref.catalog,
    database: ref.database,
    table: ref.table,
    sourceId: ref.sourceId,
    tenantId: ref.tenantId,
    kind: ref.kind,
    status: 'normal',
    upstream: 0,
    downstream: 0,
    searchText: [ref.fullName, ref.label, ref.sourceId].filter(Boolean).join(' ').toLowerCase()
  })
}

function markDownstreamImpact(
  nodesById: Map<string, LineageNode>,
  edges: LineageEdge[],
  downstream: Map<string, number[]>
) {
  const queue: string[] = []
  const seenNodes = new Set<string>()

  edges.forEach((edge) => {
    if (edge.status !== 'failed') return
    queue.push(edge.target)
    seenNodes.add(edge.target)
  })

  while (queue.length > 0) {
    const nodeId = queue.shift()
    if (!nodeId) continue

    for (const edgeIndex of downstream.get(nodeId) ?? []) {
      if (edges[edgeIndex].status === 'normal') {
        edges[edgeIndex].status = 'impacted'
      }

      const targetId = edges[edgeIndex].target
      const node = nodesById.get(targetId)
      if (node && node.status === 'normal') {
        node.status = 'impacted'
      }
      if (seenNodes.has(targetId)) continue

      seenNodes.add(targetId)
      queue.push(targetId)
    }
  }
}

function isLakehouse(sourceId: string) {
  return !sourceId || sourceId === '__lakehouse__'
}

function readTenantId(job: SyncJob) {
  return (job as SyncJob & { tenantId?: string }).tenantId ?? 'tenant-platform'
}
