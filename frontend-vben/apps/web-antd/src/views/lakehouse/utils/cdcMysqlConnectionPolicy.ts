export interface CdcMysqlConnectionJobLike {
  cdc?: Record<string, unknown> | null
  cdcYaml?: Record<string, unknown> | null
  sourceId?: string | null
}

export function resolveCdcMysqlTaskOptions(input: {
  formSourceId: string
  job?: CdcMysqlConnectionJobLike | null
  mode: 'copy' | 'create' | 'edit'
  sourceType: string
}): string {
  if (input.sourceType !== 'mysql') return ''
  if (input.mode !== 'edit' || !input.job) return ''
  if (input.job.sourceId !== input.formSourceId) return ''
  const cdc = input.job.cdc ?? {}
  const cdcYaml = input.job.cdcYaml ?? {}
  return String(cdc.mysqlConnectionOptions ?? cdcYaml.mysqlConnectionOptions ?? '').trim()
}
