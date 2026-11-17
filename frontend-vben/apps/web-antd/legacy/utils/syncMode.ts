import type { SyncMode } from '../types/domain'

const syncModeLabels: Record<SyncMode, string> = {
  overwrite: '全量覆盖',
  incremental: '增量同步',
  cdc: 'CDC 实时'
}

const syncModeTagColors: Record<SyncMode, string> = {
  overwrite: 'geekblue',
  incremental: 'cyan',
  cdc: 'purple'
}

export function syncModeLabel(mode: SyncMode) {
  return syncModeLabels[mode] ?? mode
}

export function syncModeTagColor(mode: SyncMode) {
  return syncModeTagColors[mode] ?? 'default'
}
