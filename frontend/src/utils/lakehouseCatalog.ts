import type { LakehouseCatalogTable } from '../api/client'

export interface LakehouseAutoCompleteOption {
  value: string
}

export interface LakehouseFieldOptions {
  catalogs: LakehouseAutoCompleteOption[]
  databases: LakehouseAutoCompleteOption[]
  tables: LakehouseAutoCompleteOption[]
}

export function buildLakehouseFieldOptions(
  entries: readonly LakehouseCatalogTable[],
  catalog: string,
  database: string
): LakehouseFieldOptions {
  const normalizedCatalog = normalizeKey(catalog)
  const normalizedDatabase = normalizeKey(database)

  return {
    catalogs: toOptions(distinctSorted(entries.map((entry) => entry.catalog))),
    databases: toOptions(
      distinctSorted(
        entries
          .filter((entry) => normalizedCatalog !== '' && normalizeKey(entry.catalog) === normalizedCatalog)
          .map((entry) => entry.database)
      )
    ),
    tables: toOptions(
      distinctSorted(
        entries
          .filter(
            (entry) =>
              normalizedCatalog !== '' &&
              normalizedDatabase !== '' &&
              normalizeKey(entry.catalog) === normalizedCatalog &&
              normalizeKey(entry.database) === normalizedDatabase
          )
          .map((entry) => entry.table)
      )
    )
  }
}

function toOptions(values: string[]): LakehouseAutoCompleteOption[] {
  return values.map((value) => ({ value }))
}

function distinctSorted(values: string[]): string[] {
  const seen = new Map<string, string>()
  for (const value of values) {
    const trimmed = value.trim()
    if (!trimmed) continue
    const key = normalizeKey(trimmed)
    if (!seen.has(key)) {
      seen.set(key, trimmed)
    }
  }

  return [...seen.values()].sort((left, right) => left.localeCompare(right, 'zh-CN', { sensitivity: 'base' }))
}

function normalizeKey(value: string): string {
  return value.trim().toLocaleLowerCase()
}
