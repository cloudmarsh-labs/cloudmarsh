// @ts-nocheck -- 迁移期保留的生产版本源码，严格类型检查在逐页迁回 src/ 时补齐。
import type { GraphData } from '@antv/g6'

import type { LineageEdge, LineageMap, LineageNode } from '../types/lineage'
import { computeLineagePositions } from './lineageLayout'

export interface LineageSearchOption {
  value: string
  label: string
}

export interface LineageElementFocus {
  nodes: Set<string>
  edges: Set<string>
}

export type LineageFocusState = 'normal' | 'focus' | 'related' | 'dimmed'

const failedColor = '#ef4444'
const impactedColor = '#f97316'
const normalColor = '#2563eb'
const externalColor = '#0891b2'

export function buildLineageGraphData(map: LineageMap, focusNodeId = '', compact = false): GraphData {
  const related = focusNodeId ? collectLineageNeighborhood(map, focusNodeId) : undefined
  const positions = computeLineagePositions(map, compact)
  return {
    nodes: map.nodes.map((node) => {
      const focusState = resolveNodeFocusState(node.id, focusNodeId, related)
      const position = positions.get(node.id)
      return {
        id: node.id,
        style: position,
        data: {
          ...node,
          focusState,
          compact
        }
      }
    }),
    edges: map.edges.map((edge) => {
      const focusState = resolveEdgeFocusState(edge.id, focusNodeId, related)
      return {
        id: edge.id,
        source: edge.source,
        target: edge.target,
        data: {
          ...edge,
          focusState,
          compact
        }
      }
    })
  }
}

export function shouldUseCompactLineageMode(map: LineageMap) {
  return map.nodes.length > 220 || map.edges.length > 320
}

export function buildLineageSearchOptions(nodes: LineageNode[]): LineageSearchOption[] {
  return [...nodes]
    .sort((left, right) => left.fullName.localeCompare(right.fullName))
    .map((node) => ({
      value: node.id,
      label: node.fullName || node.label
    }))
}

export function matchLineageNode(nodes: LineageNode[], keyword: string) {
  const normalized = keyword.trim().toLowerCase()
  if (!normalized) {
    return undefined
  }
  return nodes.find((node) =>
    [node.searchText, node.fullName, node.label, node.table, node.database]
      .filter(Boolean)
      .some((value) => value.toLowerCase().includes(normalized))
  )
}

export function lineageNodeDisplayName(node: LineageNode) {
  const table = cleanLineageText(node.table)
  if (table && table !== '未命名表') return table

  const label = cleanLineageText(node.label)
  if (label && label !== '未命名表') return lastLineageNamePart(label)

  const fullName = cleanLineageText(node.fullName)
  if (fullName && fullName !== '未命名表') return lastLineageNamePart(fullName)

  return cleanLineageText(node.sourceId) || '未命名表'
}

export function lineageNodeLabelText(node: LineageNode, compact: boolean) {
  return wrapLineageIdentifier(lineageNodeDisplayName(node), compact ? 14 : 20).join('\n')
}

export function collectLineageNeighborhood(map: LineageMap, focusNodeId: string): LineageElementFocus {
  const nodes = new Set<string>([focusNodeId])
  const edges = new Set<string>()
  walkLineage(map, focusNodeId, 'upstream', nodes, edges)
  walkLineage(map, focusNodeId, 'downstream', nodes, edges)
  return { nodes, edges }
}

export function isDarkLineageTheme() {
  return typeof document !== 'undefined' && document.documentElement.classList.contains('dark')
}

export function lineageNodeFill(node: LineageNode, focusState: LineageFocusState) {
  if (isDarkLineageTheme()) {
    if (node.status === 'failed') return '#2a1618'
    if (node.status === 'impacted') return '#2a2114'
    if (node.kind === 'external') return '#102327'
    if (focusState === 'focus') return '#1b2533'
    return '#1c1e23'
  }
  if (node.status === 'failed') return '#fef2f2'
  if (node.status === 'impacted') return '#fff7ed'
  if (node.kind === 'external') return '#ecfeff'
  if (focusState === 'focus') return '#eff6ff'
  return '#ffffff'
}

export function lineageNodeStroke(node: LineageNode, focusState: LineageFocusState) {
  if (node.status === 'failed') return failedColor
  if (node.status === 'impacted') return impactedColor
  if (focusState === 'focus') return normalColor
  if (node.kind === 'external') return externalColor
  return isDarkLineageTheme() ? '#475569' : '#93c5fd'
}

export function lineageEdgeStroke(edge: LineageEdge) {
  if (edge.status === 'failed') return failedColor
  if (edge.status === 'impacted') return impactedColor
  return isDarkLineageTheme() ? '#64748b' : '#94a3b8'
}

export function lineageElementOpacity(focusState: LineageFocusState) {
  return focusState === 'dimmed' ? 0.22 : 1
}

export function lineageEdgeWidth(edge: LineageEdge, focusState: LineageFocusState) {
  if (focusState === 'related') return 2.6
  if (edge.status === 'failed') return 3
  if (edge.status === 'impacted') return 2.4
  return 1.4
}

function walkLineage(
  map: LineageMap,
  nodeId: string,
  direction: 'upstream' | 'downstream',
  nodes: Set<string>,
  edges: Set<string>
) {
  const queue = [nodeId]
  const seen = new Set<string>([nodeId])
  while (queue.length > 0) {
    const current = queue.shift()
    if (!current) continue

    for (const edge of map.edges) {
      const next = direction === 'downstream'
        ? edge.source === current ? edge.target : ''
        : edge.target === current ? edge.source : ''
      if (!next) continue

      edges.add(edge.id)
      nodes.add(next)
      if (seen.has(next)) continue

      seen.add(next)
      queue.push(next)
    }
  }
}

function resolveNodeFocusState(
  nodeId: string,
  focusNodeId: string,
  related?: LineageElementFocus
): LineageFocusState {
  if (!focusNodeId) return 'normal'
  if (nodeId === focusNodeId) return 'focus'
  if (related?.nodes.has(nodeId)) return 'related'
  return 'dimmed'
}

function resolveEdgeFocusState(
  edgeId: string,
  focusNodeId: string,
  related?: LineageElementFocus
): LineageFocusState {
  if (!focusNodeId) return 'normal'
  if (related?.edges.has(edgeId)) return 'related'
  return 'dimmed'
}

function cleanLineageText(value?: string) {
  return (value ?? '').trim()
}

function lastLineageNamePart(value: string) {
  const parts = value.split('.').map((part) => part.trim()).filter(Boolean)
  return parts.length > 0 ? parts[parts.length - 1] : value
}

function wrapLineageIdentifier(value: string, maxChars: number) {
  const text = value.trim()
  if (!text) return ['未命名表']
  if (text.length <= maxChars) return [text]

  const lines: string[] = []
  let current = ''
  for (const part of splitLineageIdentifierParts(text)) {
    if (part.length > maxChars) {
      if (current) {
        lines.push(current)
        current = ''
      }
      lines.push(...splitLongLineagePart(part, maxChars))
      continue
    }

    const next = current ? `${current}${part}` : part
    if (next.length > maxChars && current) {
      lines.push(current)
      current = part
      continue
    }
    current = next
  }
  if (current) {
    lines.push(current)
  }
  return lines.length > 0 ? lines : [text]
}

function splitLineageIdentifierParts(value: string) {
  const parts: string[] = []
  let current = ''
  for (const token of value.split(/([_-])/)) {
    if (!token) continue
    current += token
    if (token === '_' || token === '-') {
      parts.push(current)
      current = ''
    }
  }
  if (current) {
    parts.push(current)
  }
  return parts
}

function splitLongLineagePart(value: string, maxChars: number) {
  const result: string[] = []
  for (let index = 0; index < value.length; index += maxChars) {
    result.push(value.slice(index, index + maxChars))
  }
  return result
}
