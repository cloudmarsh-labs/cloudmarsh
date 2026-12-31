// Layout and interaction helpers dedicated to the lineage map page.
// Kept separate from lineageGraph.ts / lineageLayout.ts so the shared
// job-detail lineage canvas is not affected by the page redesign.
import type { LineageEdge, LineageMap, LineageNode } from '../types/lineage'
import { lineageNodeDisplayName } from './lineageGraph'

export interface LineageFlowPoint {
  x: number
  y: number
}

export interface LineageFlowNodeLayout {
  node: LineageNode
  x: number
  y: number
  width: number
  height: number
  rank: number
  badge: string
  title: string
  subtitle: string
}

export interface LineageFlowEdgeLayout {
  edge: LineageEdge
  path: string
  length: number
  labelPoint: LineageFlowPoint
  labelText: string
  flowDuration: number
  flowDelay: number
}

export interface LineageFlowBounds {
  minX: number
  minY: number
  maxX: number
  maxY: number
  width: number
  height: number
}

export interface LineageFlowLayout {
  compact: boolean
  columns: number
  nodes: LineageFlowNodeLayout[]
  edges: LineageFlowEdgeLayout[]
  nodeMap: Map<string, LineageFlowNodeLayout>
  edgeMap: Map<string, LineageFlowEdgeLayout>
  bounds: LineageFlowBounds
}

export interface LineageFlowChain {
  nodes: Set<string>
  edges: Set<string>
}

export interface LineageFlowGraphIndex {
  nodeIds: Set<string>
  edgeMap: Map<string, LineageEdge>
  outgoing: Map<string, LineageEdge[]>
  incoming: Map<string, LineageEdge[]>
}

const NORMAL_NODE_WIDTH = 220
const NORMAL_NODE_HEIGHT = 70
const COMPACT_NODE_WIDTH = 168
const COMPACT_NODE_HEIGHT = 46
const NORMAL_COLUMN_GAP = 300
const COMPACT_COLUMN_GAP = 218
const NORMAL_ROW_GAP = 94
const COMPACT_ROW_GAP = 66
const PARALLEL_PORT_SPREAD = 4
const PARALLEL_BULGE_SPREAD = 28
const FLOW_SPEED = 118

const NORMAL_TITLE_CHARS = 25
const NORMAL_SUBTITLE_CHARS = 31
const COMPACT_TITLE_CHARS = 19

export function shouldUseCompactLineageFlow(map: LineageMap) {
  return map.nodes.length > 64 || map.edges.length > 110
}

export function buildLineageFlowGraphIndex(map: LineageMap): LineageFlowGraphIndex {
  const nodeIds = new Set(map.nodes.map((node) => node.id))
  const edgeMap = new Map<string, LineageEdge>()
  const outgoing = new Map<string, LineageEdge[]>()
  const incoming = new Map<string, LineageEdge[]>()

  nodeIds.forEach((id) => {
    outgoing.set(id, [])
    incoming.set(id, [])
  })

  map.edges.forEach((edge) => {
    if (!nodeIds.has(edge.source) || !nodeIds.has(edge.target)) return
    edgeMap.set(edge.id, edge)
    outgoing.get(edge.source)!.push(edge)
    incoming.get(edge.target)!.push(edge)
  })

  return { nodeIds, edgeMap, outgoing, incoming }
}

export function collectLineageFlowNodeChain(
  index: LineageFlowGraphIndex,
  nodeId: string
): LineageFlowChain {
  const nodes = new Set<string>([nodeId])
  const edges = new Set<string>()
  if (!index.nodeIds.has(nodeId)) return { nodes, edges }

  walkChain(index, nodeId, 'upstream', nodes, edges)
  walkChain(index, nodeId, 'downstream', nodes, edges)
  return { nodes, edges }
}

export function collectLineageFlowEdgeChain(
  index: LineageFlowGraphIndex,
  edge: LineageEdge
): LineageFlowChain {
  const nodes = new Set<string>([edge.source, edge.target])
  const edges = new Set<string>([edge.id])

  walkChain(index, edge.source, 'upstream', nodes, edges)
  walkChain(index, edge.target, 'downstream', nodes, edges)
  return { nodes, edges }
}

export function buildLineageFlowLayout(map: LineageMap, compact: boolean): LineageFlowLayout {
  const nodeWidth = compact ? COMPACT_NODE_WIDTH : NORMAL_NODE_WIDTH
  const nodeHeight = compact ? COMPACT_NODE_HEIGHT : NORMAL_NODE_HEIGHT
  const nodeLookup = new Map(map.nodes.map((node) => [node.id, node]))
  const edges = map.edges.filter(
    (edge) => nodeLookup.has(edge.source) && nodeLookup.has(edge.target)
  )
  const edgeSourceIds = new Set(edges.map((edge) => edge.source))
  const edgeTargetIds = new Set(edges.map((edge) => edge.target))
  const ranks = computeRanks(map.nodes, edges)
  const compressedRanks = compressRanks(ranks)
  const columnCount = Math.max(1, ...compressedRanks.values()) + 1
  const columns: string[][] = Array.from({ length: columnCount }, () => [])

  map.nodes
    .filter((node) => nodeLookup.has(node.id))
    .slice()
    .sort(sortLayoutNodes)
    .forEach((node) => {
      const rank = compressedRanks.get(node.id) ?? 0
      columns[rank]!.push(node.id)
    })

  orderColumns(columns, edges, map.nodes, compact)

  const columnGap = compact ? COMPACT_COLUMN_GAP : NORMAL_COLUMN_GAP
  const rowGap = compact ? COMPACT_ROW_GAP : NORMAL_ROW_GAP
  const centerX = (columnCount - 1) / 2
  const positions = new Map<string, { x: number; y: number }>()

  columns.forEach((column, rank) => {
    const centerY = (column.length - 1) / 2
    column.forEach((nodeId, index) => {
      positions.set(nodeId, {
        x: (rank - centerX) * columnGap,
        y: (index - centerY) * rowGap
      })
    })
  })

  const nodeLayouts: LineageFlowNodeLayout[] = []
  map.nodes.forEach((node) => {
    const position = positions.get(node.id)
    const rank = compressedRanks.get(node.id)
    if (!position || rank == null) return
    nodeLayouts.push({
      node,
      x: position.x,
      y: position.y,
      width: nodeWidth,
      height: nodeHeight,
      rank,
      badge:
        node.kind === 'external'
          ? edgeTargetIds.has(node.id) && !edgeSourceIds.has(node.id)
            ? '目标'
            : edgeSourceIds.has(node.id) && !edgeTargetIds.has(node.id)
              ? '来源'
              : '外部'
          : '湖仓',
      title: truncateFlowText(
        lineageNodeDisplayName(node) ?? '',
        compact ? COMPACT_TITLE_CHARS : NORMAL_TITLE_CHARS
      ),
      subtitle: compact
        ? ''
        : truncateFlowText(lineageFlowNodeSubtitle(node), NORMAL_SUBTITLE_CHARS)
    })
  })
  nodeLayouts.sort((left, right) => {
    if (left.rank !== right.rank) return left.rank - right.rank
    return compareStrings(left.node.fullName, right.node.fullName)
  })

  const nodeMap = new Map(nodeLayouts.map((item) => [item.node.id, item]))
  const edgeLayouts = buildEdgeLayouts(edges, nodeMap, compact)
  const edgeMap = new Map(edgeLayouts.map((item) => [item.edge.id, item]))
  const bounds = computeBounds(nodeLayouts)

  return {
    compact,
    columns: columnCount,
    nodes: nodeLayouts,
    edges: edgeLayouts,
    nodeMap,
    edgeMap,
    bounds
  }
}

export function lineageFlowNodeSubtitle(node: LineageNode) {
  const database = cleanText(node.database)
  if (node.kind === 'external') {
    const source = cleanText(node.sourceId).replace(/^source-/, '').replace(/^src-/, '')
    return [source, database].filter(Boolean).join(' / ') || cleanText(node.fullName)
  }
  const catalog = cleanText(node.catalog) || 'lakehouse'
  return [catalog, database].filter(Boolean).join('.') || cleanText(node.fullName)
}

export function truncateFlowText(value: string, maxUnits: number) {
  const text = cleanText(value)
  if (!text) return '未命名表'
  if (measureTextUnits(text) <= maxUnits) return text

  let result = ''
  let used = 0
  for (const char of text) {
    const width = isWideChar(char) ? 1.75 : 1
    if (used + width > maxUnits - 1) break
    result += char
    used += width
  }
  return `${result.trimEnd()}…`
}

function walkChain(
  index: LineageFlowGraphIndex,
  startId: string,
  direction: 'upstream' | 'downstream',
  nodes: Set<string>,
  edges: Set<string>
) {
  const queue = [startId]
  const seen = new Set<string>([startId])
  while (queue.length > 0) {
    const current = queue.shift()!
    const list =
      direction === 'downstream'
        ? index.outgoing.get(current) ?? []
        : index.incoming.get(current) ?? []
    list.forEach((edge) => {
      edges.add(edge.id)
      const next = direction === 'downstream' ? edge.target : edge.source
      nodes.add(next)
      if (seen.has(next)) return
      seen.add(next)
      queue.push(next)
    })
  }
}

function computeRanks(nodes: LineageNode[], edges: LineageEdge[]) {
  const lookup = new Map(nodes.map((node) => [node.id, node]))
  const ranks = new Map<string, number>()
  const outgoing = new Map<string, LineageEdge[]>()
  const indegree = new Map<string, number>()

  nodes.forEach((node) => {
    ranks.set(node.id, node.kind === 'external' ? 0 : 1)
    outgoing.set(node.id, [])
    indegree.set(node.id, 0)
  })

  edges.forEach((edge) => {
    outgoing.get(edge.source)!.push(edge)
    indegree.set(edge.target, (indegree.get(edge.target) ?? 0) + 1)
  })

  const queue = nodes
    .filter((node) => (indegree.get(node.id) ?? 0) === 0)
    .sort(sortLayoutNodes)
    .map((node) => node.id)
  const processed = new Set<string>()

  while (queue.length > 0) {
    const current = queue.shift()!
    processed.add(current)
    const currentRank = ranks.get(current) ?? 0
    outgoing.get(current)!.forEach((edge) => {
      const targetNode = lookup.get(edge.target)
      const baseRank = targetNode?.kind === 'external' ? 0 : 1
      ranks.set(
        edge.target,
        Math.max(ranks.get(edge.target) ?? baseRank, currentRank + 1)
      )
      const nextDegree = (indegree.get(edge.target) ?? 0) - 1
      indegree.set(edge.target, nextDegree)
      if (nextDegree === 0) {
        insertSorted(queue, edge.target, lookup)
      }
    })
  }

  if (processed.size < nodes.length) {
    // Cycle safety: relax only the remaining part, bounded by node count.
    const remaining = nodes.filter((node) => !processed.has(node.id))
    for (let pass = 0; pass < remaining.length; pass += 1) {
      let changed = false
      edges.forEach((edge) => {
        if (!remaining.some((node) => node.id === edge.source)) return
        const sourceRank = ranks.get(edge.source) ?? 0
        const currentRank = ranks.get(edge.target) ?? 1
        if (sourceRank + 1 > currentRank) {
          ranks.set(edge.target, sourceRank + 1)
          changed = true
        }
      })
      if (!changed) break
    }
  }

  return ranks
}

function compressRanks(ranks: Map<string, number>) {
  const sorted = [...new Set(ranks.values())].sort((left, right) => left - right)
  const lookup = new Map(sorted.map((value, index) => [value, index]))
  const result = new Map<string, number>()
  ranks.forEach((value, key) => {
    result.set(key, lookup.get(value) ?? 0)
  })
  return result
}

function orderColumns(
  columns: string[][],
  edges: LineageEdge[],
  nodes: LineageNode[],
  compact: boolean
) {
  const lookup = new Map(nodes.map((node) => [node.id, node]))
  const columnOf = new Map<string, number>()
  columns.forEach((column, index) => {
    column.forEach((id) => columnOf.set(id, index))
  })

  const incoming = new Map<string, LineageEdge[]>()
  const outgoing = new Map<string, LineageEdge[]>()
  nodes.forEach((node) => {
    incoming.set(node.id, [])
    outgoing.set(node.id, [])
  })
  edges.forEach((edge) => {
    outgoing.get(edge.source)?.push(edge)
    incoming.get(edge.target)?.push(edge)
  })

  const position = new Map<string, number>()
  const refreshPosition = () => {
    columns.forEach((column) => {
      column.forEach((id, index) => position.set(id, index))
    })
  }
  refreshPosition()

  const passes = compact ? 4 : 6
  for (let pass = 0; pass < passes; pass += 1) {
    for (let rank = 1; rank < columns.length; rank += 1) {
      sortByNeighborBarycenter(columns[rank]!, incoming, position, columnOf, rank, 'source', lookup)
      refreshPosition()
    }
    for (let rank = columns.length - 2; rank >= 0; rank -= 1) {
      sortByNeighborBarycenter(columns[rank]!, outgoing, position, columnOf, rank, 'target', lookup)
      refreshPosition()
    }
  }

  if (!compact && nodes.length <= 80 && edges.length <= 140) {
    reduceCrossings(columns, edges, position, columnOf)
  }
}

function sortByNeighborBarycenter(
  column: string[],
  neighborEdges: Map<string, LineageEdge[]>,
  position: Map<string, number>,
  columnOf: Map<string, number>,
  rank: number,
  endpoint: 'source' | 'target',
  lookup: Map<string, LineageNode>
) {
  if (column.length < 2) return
  const currentIndex = new Map(column.map((id, index) => [id, index]))
  const scores = new Map<string, number>()

  column.forEach((nodeId) => {
    const values = (neighborEdges.get(nodeId) ?? [])
      .map((edge) => {
        const neighbor = endpoint === 'source' ? edge.source : edge.target
        if ((columnOf.get(neighbor) ?? rank) === rank) return undefined
        return position.get(neighbor)
      })
      .filter((value): value is number => value != null)
    scores.set(
      nodeId,
      values.length > 0
        ? values.reduce((sum, value) => sum + value, 0) / values.length
        : currentIndex.get(nodeId) ?? 0
    )
  })

  column.sort((left, right) => {
    const difference = (scores.get(left) ?? 0) - (scores.get(right) ?? 0)
    if (Math.abs(difference) > 1e-6) return difference
    const leftIndex = currentIndex.get(left) ?? 0
    const rightIndex = currentIndex.get(right) ?? 0
    if (leftIndex !== rightIndex) return leftIndex - rightIndex
    return compareStrings(
      lookup.get(left)?.fullName ?? '',
      lookup.get(right)?.fullName ?? ''
    )
  })
}

function reduceCrossings(
  columns: string[][],
  edges: LineageEdge[],
  position: Map<string, number>,
  columnOf: Map<string, number>
) {
  const refreshPosition = () => {
    columns.forEach((column) => {
      column.forEach((id, index) => position.set(id, index))
    })
  }
  let current = countCrossings(columns, edges, position, columnOf)
  for (let pass = 0; pass < 2; pass += 1) {
    let improved = false
    columns.forEach((column) => {
      if (column.length < 2) return
      for (let index = 0; index < column.length - 1; index += 1) {
        ;[column[index], column[index + 1]] = [column[index + 1]!, column[index]!]
        refreshPosition()
        const next = countCrossings(columns, edges, position, columnOf)
        if (next < current) {
          current = next
          improved = true
        } else {
          ;[column[index], column[index + 1]] = [column[index + 1]!, column[index]!]
          refreshPosition()
        }
      }
    })
    if (!improved) break
  }
}

function countCrossings(
  columns: string[][],
  edges: LineageEdge[],
  position: Map<string, number>,
  columnOf: Map<string, number>
) {
  const stride = Math.max(10, ...columns.map((column) => column.length)) + 1
  const endpoints = edges
    .map((edge) => {
      const sourceColumn = columnOf.get(edge.source)
      const targetColumn = columnOf.get(edge.target)
      if (sourceColumn == null || targetColumn == null) return undefined
      if (sourceColumn >= targetColumn) return undefined
      return {
        sourceOrder: sourceColumn * stride + (position.get(edge.source) ?? 0),
        targetOrder: targetColumn * stride + (position.get(edge.target) ?? 0)
      }
    })
    .filter((item): item is { sourceOrder: number; targetOrder: number } => Boolean(item))

  let crossings = 0
  for (let left = 0; left < endpoints.length; left += 1) {
    for (let right = left + 1; right < endpoints.length; right += 1) {
      const a = endpoints[left]!
      const b = endpoints[right]!
      if (
        (a.sourceOrder < b.sourceOrder && a.targetOrder > b.targetOrder) ||
        (a.sourceOrder > b.sourceOrder && a.targetOrder < b.targetOrder)
      ) {
        crossings += 1
      }
    }
  }
  return crossings
}

function buildEdgeLayouts(
  edges: LineageEdge[],
  nodeMap: Map<string, LineageFlowNodeLayout>,
  compact: boolean
) {
  const grouped = new Map<string, LineageEdge[]>()
  edges.forEach((edge) => {
    const key = `${edge.source}->${edge.target}`
    const list = grouped.get(key)
    if (list) list.push(edge)
    else grouped.set(key, [edge])
  })

  const groupMeta = new Map<string, { index: number; count: number }>()
  grouped.forEach((list) => {
    const sorted = [...list].sort((left, right) => {
      const difference = statusWeight(left.status) - statusWeight(right.status)
      if (difference !== 0) return difference
      return compareStrings(left.id, right.id)
    })
    sorted.forEach((edge, index) => {
      groupMeta.set(edge.id, { index, count: sorted.length })
    })
  })

  const result: LineageFlowEdgeLayout[] = []
  edges.forEach((edge, order) => {
    const source = nodeMap.get(edge.source)
    const target = nodeMap.get(edge.target)
    if (!source || !target) return
    const meta = groupMeta.get(edge.id) ?? { index: 0, count: 1 }
    const path = buildEdgeGeometry(
      source,
      target,
      meta.index,
      meta.count,
      compact
    )
    const length = estimateCubicLength(path)
    const duration = clamp(length / FLOW_SPEED, 1.5, 5.2)
    const delaySeed = ((order * 0.41 + (meta.index * 0.23)) % duration + duration) % duration
    result.push({
      edge,
      path: path.d,
      length,
      labelPoint: path.midpoint,
      labelText: edge.status === 'failed' ? '失败' : edge.status === 'impacted' ? '受影响' : '',
      flowDuration: duration,
      flowDelay: -delaySeed
    })
  })
  return result
}

function buildEdgeGeometry(
  source: LineageFlowNodeLayout,
  target: LineageFlowNodeLayout,
  groupIndex: number,
  groupCount: number,
  compact: boolean
) {
  const offsetFactor = groupCount > 1 ? groupIndex - (groupCount - 1) / 2 : 0
  const portOffset = offsetFactor * PARALLEL_PORT_SPREAD
  const bulge = offsetFactor * PARALLEL_BULGE_SPREAD
  const sx = source.x + source.width / 2
  const sy = source.y + portOffset
  const tx = target.x - target.width / 2 - 1
  const ty = target.y + portOffset
  const span = tx - sx

  let c1x: number
  let c1y: number
  let c2x: number
  let c2y: number

  if (span > 44) {
    const handle = Math.max(compact ? 28 : 36, span * 0.48)
    c1x = sx + handle
    c1y = sy + bulge
    c2x = tx - handle
    c2y = ty + bulge
  } else {
    const loop = compact ? 62 : 82
    c1x = sx + loop
    c1y = sy + bulge
    c2x = tx - loop
    c2y = ty + bulge
  }

  return {
    d: `M ${round(sx)} ${round(sy)} C ${round(c1x)} ${round(c1y)}, ${round(c2x)} ${round(c2y)}, ${round(tx)} ${round(ty)}`,
    midpoint: {
      x: round((sx + 3 * c1x + 3 * c2x + tx) / 8),
      y: round((sy + 3 * c1y + 3 * c2y + ty) / 8)
    }
  }
}

function estimateCubicLength(geometry: ReturnType<typeof buildEdgeGeometry>) {
  // Parse the rounded coordinates back from the path is unnecessary; sample
  // by walking the same cubic control points via a compact parser.
  const numbers = geometry.d.match(/-?\d+(?:\.\d+)?/g)?.map(Number) ?? []
  if (numbers.length < 8) return 160
  const [x0, y0, x1, y1, x2, y2, x3, y3] = numbers as [
    number,
    number,
    number,
    number,
    number,
    number,
    number,
    number
  ]
  let length = 0
  let prevX = x0
  let prevY = y0
  const steps = 14
  for (let index = 1; index <= steps; index += 1) {
    const t = index / steps
    const inv = 1 - t
    const x =
      inv * inv * inv * x0 +
      3 * inv * inv * t * x1 +
      3 * inv * t * t * x2 +
      t * t * t * x3
    const y =
      inv * inv * inv * y0 +
      3 * inv * inv * t * y1 +
      3 * inv * t * t * y2 +
      t * t * t * y3
    length += Math.hypot(x - prevX, y - prevY)
    prevX = x
    prevY = y
  }
  return length
}

function computeBounds(nodes: LineageFlowNodeLayout[]): LineageFlowBounds {
  if (nodes.length === 0) {
    return { minX: 0, minY: 0, maxX: 0, maxY: 0, width: 0, height: 0 }
  }
  let minX = Infinity
  let minY = Infinity
  let maxX = -Infinity
  let maxY = -Infinity
  nodes.forEach((node) => {
    minX = Math.min(minX, node.x - node.width / 2)
    maxX = Math.max(maxX, node.x + node.width / 2)
    minY = Math.min(minY, node.y - node.height / 2)
    maxY = Math.max(maxY, node.y + node.height / 2)
  })
  return {
    minX,
    minY,
    maxX,
    maxY,
    width: maxX - minX,
    height: maxY - minY
  }
}

function insertSorted(queue: string[], id: string, lookup: Map<string, LineageNode>) {
  const node = lookup.get(id)
  if (!node) {
    queue.push(id)
    return
  }
  let index = queue.length
  for (let cursor = 0; cursor < queue.length; cursor += 1) {
    const candidate = lookup.get(queue[cursor]!)
    if (candidate && compareNodes(node, candidate) < 0) {
      index = cursor
      break
    }
  }
  queue.splice(index, 0, id)
}

function sortLayoutNodes(left: LineageNode, right: LineageNode) {
  return compareNodes(left, right)
}

function compareNodes(left: LineageNode, right: LineageNode) {
  const leftWeight = statusWeight(left.status)
  const rightWeight = statusWeight(right.status)
  if (leftWeight !== rightWeight) return leftWeight - rightWeight
  if (left.kind !== right.kind) return left.kind.localeCompare(right.kind)
  return compareStrings(left.fullName, right.fullName)
}

function statusWeight(status: string) {
  if (status === 'failed') return 0
  if (status === 'impacted') return 1
  return 2
}

function compareStrings(left = '', right = '') {
  return left.localeCompare(right)
}

function cleanText(value?: string) {
  return (value ?? '').trim()
}

function measureTextUnits(text: string) {
  let units = 0
  for (const char of text) {
    units += isWideChar(char) ? 1.75 : 1
  }
  return units
}

function isWideChar(char: string) {
  return /[\u2e80-\u9fff\uf900-\ufaff\uff00-\uffef]/.test(char)
}

function clamp(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value))
}

function round(value: number) {
  return Math.round(value * 10) / 10
}
