import type { SyncJob } from '../types/domain'
import type { LineageEdge, LineageMap, LineageNode } from '../types/lineage'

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

export function buildMockLineageMap(jobs: SyncJob[]): LineageMap {
  const nodesById = new Map<string, LineageNode>()
  const edges: LineageEdge[] = []
  const downstream = new Map<string, number[]>()
  const tenantIds = new Set<string>()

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
    const edge: LineageEdge = {
      id: job.id,
      source: source.id,
      target: target.id,
      label: job.name,
      jobId: job.id,
      jobName: job.name,
      tenantId,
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
