import type { LineageEdge, LineageMap, LineageNode } from '../types/lineage'

const externalSourceRank = 0
const lakehouseBaseRank = 1

export function computeLineagePositions(map: LineageMap, compact: boolean) {
  const nodeLookup = new Map(map.nodes.map((node) => [node.id, node]))
  const adjacency = new Map<string, LineageEdge[]>()
  const incoming = new Map<string, LineageEdge[]>()
  const ranks = new Map<string, number>()
  const baseRanks = new Map<string, number>()

  map.nodes.forEach((node) => {
    adjacency.set(node.id, [])
    incoming.set(node.id, [])
    const baseRank = node.kind === 'external' ? externalSourceRank : lakehouseBaseRank
    ranks.set(node.id, baseRank)
    baseRanks.set(node.id, baseRank)
  })

  map.edges.forEach((edge) => {
    adjacency.set(edge.source, [...(adjacency.get(edge.source) ?? []), edge])
    incoming.set(edge.target, [...(incoming.get(edge.target) ?? []), edge])
  })

  rankLakehouseByDependencyDepth(map, nodeLookup, ranks, baseRanks, adjacency)

  const maxLakehouseRank = Math.max(
    lakehouseBaseRank,
    ...map.nodes
      .filter((node) => node.kind === 'lakehouse')
      .map((node) => ranks.get(node.id) ?? lakehouseBaseRank)
  )
  const externalOutputRank = maxLakehouseRank + 1

  map.nodes.forEach((node) => {
    switch (externalLineageRole(node, map.edges, nodeLookup)) {
      case 'source':
        ranks.set(node.id, externalSourceRank)
        break
      case 'bridge':
        ranks.set(node.id, externalOutputRank)
        break
      case 'target':
        ranks.set(node.id, externalOutputRank)
        break
      default:
        break
    }
  })

  const columns = new Map<number, LineageNode[]>()
  map.nodes.forEach((node) => {
    const rank = ranks.get(node.id) ?? lakehouseBaseRank
    columns.set(rank, [...(columns.get(rank) ?? []), node])
  })

  orderLineageColumns(columns, incoming, adjacency)

  const positions = new Map<string, { x: number; y: number }>()
  const sortedRanks = [...columns.keys()].sort((left, right) => left - right)
  const rankIndex = new Map(sortedRanks.map((rank, index) => [rank, index]))
  const xSpacing = compact ? 230 : 340
  const ySpacing = compact ? 58 : 92

  sortedRanks.forEach((rank) => {
    const nodes = columns.get(rank) ?? []
    nodes.forEach((node, index) => {
      positions.set(node.id, {
        x: (rankIndex.get(rank) ?? rank) * xSpacing,
        y: index * ySpacing
      })
    })
  })

  return positions
}

function rankLakehouseByDependencyDepth(
  map: LineageMap,
  nodeLookup: Map<string, LineageNode>,
  ranks: Map<string, number>,
  baseRanks: Map<string, number>,
  adjacency: Map<string, LineageEdge[]>
) {
  const modelEdges = map.edges.filter((edge) => lineageEdgeType(edge, nodeLookup) === 'model')
  const indegree = new Map<string, number>()
  map.nodes.forEach((node) => {
    if (node.kind === 'lakehouse') {
      indegree.set(node.id, 0)
    }
  })
  modelEdges.forEach((edge) => {
    if (!indegree.has(edge.source) || !indegree.has(edge.target)) return
    indegree.set(edge.target, (indegree.get(edge.target) ?? 0) + 1)
  })

  const queue = map.nodes
    .filter((node) => node.kind === 'lakehouse' && (indegree.get(node.id) ?? 0) === 0)
    .sort(sortLineageNodesForLayout)
    .map((node) => node.id)

  while (queue.length > 0) {
    const sourceId = queue.shift()
    if (!sourceId) continue

    for (const edge of adjacency.get(sourceId) ?? []) {
      if (lineageEdgeType(edge, nodeLookup) !== 'model' || !indegree.has(edge.target)) {
        continue
      }

      ranks.set(edge.target, Math.max(
        baseRanks.get(edge.target) ?? lakehouseBaseRank,
        (ranks.get(sourceId) ?? lakehouseBaseRank) + 1,
        ranks.get(edge.target) ?? lakehouseBaseRank
      ))

      const nextIndegree = (indegree.get(edge.target) ?? 0) - 1
      indegree.set(edge.target, nextIndegree)
      if (nextIndegree === 0) {
        queue.push(edge.target)
      }
    }
  }
}

function externalLineageRole(
  node: LineageNode,
  edges: LineageEdge[],
  nodeLookup: Map<string, LineageNode>
) {
  if (node.kind !== 'external') return ''
  const hasIngestOut = hasLineageEdge(node.id, edges, nodeLookup, 'ingest', 'out')
  const hasExportIn = hasLineageEdge(node.id, edges, nodeLookup, 'export', 'in')
  if (hasIngestOut && hasExportIn) return 'bridge'
  if (hasIngestOut) return 'source'
  if (hasExportIn) return 'target'
  if (node.downstream > 0 && node.upstream === 0) return 'source'
  if (node.upstream > 0 && node.downstream > 0) return 'bridge'
  if (node.upstream > 0 && node.downstream === 0) return 'target'
  return 'source'
}

function hasLineageEdge(
  nodeId: string,
  edges: LineageEdge[],
  nodeLookup: Map<string, LineageNode>,
  type: string,
  direction: 'in' | 'out'
) {
  return edges.some((edge) => {
    if (direction === 'in' && edge.target !== nodeId) return false
    if (direction === 'out' && edge.source !== nodeId) return false
    return lineageEdgeType(edge, nodeLookup) === type
  })
}

function lineageEdgeType(edge: LineageEdge, nodeLookup: Map<string, LineageNode>) {
  if (edge.lineageType) return edge.lineageType
  const source = nodeLookup.get(edge.source)
  const target = nodeLookup.get(edge.target)
  if (source?.kind === 'external' && target?.kind === 'lakehouse') return 'ingest'
  if (source?.kind === 'lakehouse' && target?.kind === 'lakehouse') return 'model'
  if (source?.kind === 'lakehouse' && target?.kind === 'external') return 'export'
  if (source?.kind === 'external' && target?.kind === 'external') return 'external'
  return 'unknown'
}

function orderLineageColumns(
  columns: Map<number, LineageNode[]>,
  incoming: Map<string, LineageEdge[]>,
  adjacency: Map<string, LineageEdge[]>
) {
  const sortedRanks = [...columns.keys()].sort((left, right) => left - right)
  sortedRanks.forEach((rank) => {
    columns.set(rank, [...(columns.get(rank) ?? [])].sort(sortLineageNodesForLayout))
  })

  for (let pass = 0; pass < 4; pass += 1) {
    for (const rank of sortedRanks) {
      const neighborOrder = lineageColumnOrder(columns, sortedRanks.filter((item) => item < rank))
      sortLineageColumnByBarycenter(columns, rank, incoming, neighborOrder, 'source')
    }
    for (const rank of [...sortedRanks].reverse()) {
      const neighborOrder = lineageColumnOrder(columns, sortedRanks.filter((item) => item > rank))
      sortLineageColumnByBarycenter(columns, rank, adjacency, neighborOrder, 'target')
    }
  }
}

function lineageColumnOrder(columns: Map<number, LineageNode[]>, ranks: number[]) {
  const order = new Map<string, number>()
  ranks.forEach((rank) => {
    ;(columns.get(rank) ?? []).forEach((node, index) => {
      order.set(node.id, index)
    })
  })
  return order
}

function sortLineageColumnByBarycenter(
  columns: Map<number, LineageNode[]>,
  rank: number,
  edgeLookup: Map<string, LineageEdge[]>,
  neighborOrder: Map<string, number>,
  direction: 'source' | 'target'
) {
  const nodes = columns.get(rank)
  if (!nodes || neighborOrder.size === 0) return

  columns.set(rank, [...nodes].sort((left, right) => {
    const leftScore = lineageBarycenter(left.id, edgeLookup, neighborOrder, direction)
    const rightScore = lineageBarycenter(right.id, edgeLookup, neighborOrder, direction)
    if (leftScore !== rightScore) {
      return leftScore - rightScore
    }
    return sortLineageNodesForLayout(left, right)
  }))
}

function lineageBarycenter(
  nodeId: string,
  edgeLookup: Map<string, LineageEdge[]>,
  neighborOrder: Map<string, number>,
  direction: 'source' | 'target'
) {
  const values = (edgeLookup.get(nodeId) ?? [])
    .map((edge) => neighborOrder.get(direction === 'source' ? edge.source : edge.target))
    .filter((value): value is number => value != null)
  if (values.length === 0) {
    return Number.MAX_SAFE_INTEGER
  }
  return values.reduce((sum, value) => sum + value, 0) / values.length
}

function sortLineageNodesForLayout(left: LineageNode, right: LineageNode) {
  if (left.kind === 'external' && right.kind === 'external') {
    return compareLineageStrings(left.sourceId, right.sourceId) ||
      compareLineageStrings(left.database, right.database) ||
      compareLineageStrings(left.table, right.table) ||
      compareLineageStrings(left.fullName, right.fullName)
  }

  const leftWeight = lineageStatusWeight(left)
  const rightWeight = lineageStatusWeight(right)
  if (leftWeight !== rightWeight) {
    return leftWeight - rightWeight
  }
  return compareLineageStrings(left.fullName, right.fullName)
}

function lineageStatusWeight(node: LineageNode) {
  if (node.status === 'failed') return 0
  if (node.status === 'impacted') return 1
  return 2
}

function compareLineageStrings(left = '', right = '') {
  return left.localeCompare(right)
}
