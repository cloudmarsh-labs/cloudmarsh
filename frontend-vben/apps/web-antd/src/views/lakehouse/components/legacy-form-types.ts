export interface LakehouseFieldOptions {
  catalogs: Array<{ value: string }>;
  databases: Array<{ value: string }>;
  tables: Array<{ value: string }>;
}

export type SyncMode = 'cdc' | 'incremental' | 'overwrite';
export type SQLMode = 'custom' | 'template';

export interface ScheduleSpec {
  enabled: boolean;
  cron: string;
}

export type IncrementalLogic = 'AND' | 'OR';

export interface IncrementalCondition {
  field: string;
  logic?: IncrementalLogic;
}

export interface IncrementalConfig {
  enabled: boolean;
  conditions: IncrementalCondition[];
  cursor?: string[];
  cursorRunId?: string;
}

export interface ResourceSpec {
  jobManagerCpu: string;
  jobManagerMemory: string;
  taskManagerCpu: string;
  taskManagerMemory: string;
  taskManagerReplicas: number;
  parallelism: number;
}

export type CDCStartupMode =
  | 'earliest-offset'
  | 'initial'
  | 'latest-offset'
  | 'specific-offset'
  | 'timestamp';

export interface KafkaField {
  name: string;
  dataType: string;
  nullable: boolean;
  isPrimaryKey?: boolean;
  comment?: string;
}

export interface KafkaJobConfig {
  consumerGroup: string;
  startupMode: 'earliest-offset' | 'latest-offset' | 'group-offsets';
  jsonSchema: string;
  fields: KafkaField[];
}

export interface CDCConfig {
  enabled: boolean;
  startupMode: CDCStartupMode;
  startupTimestampMillis?: string;
  startupOffsetFile?: string;
  startupOffsetPos?: string;
  serverId?: string;
  serverTimeZone?: string;
  upgradeMode?: 'last-state' | 'savepoint' | 'stateless';
  kafka?: KafkaJobConfig;
}

export interface SourceColumn {
  name: string;
  dataType: string;
  nullable: boolean;
  isPrimaryKey: boolean;
  comment?: string;
}

export interface UsableSourceTable {
  id: string;
  databaseName: string;
  tableName: string;
  primaryKey: string;
  updateColumn: string;
}

export interface UsableSourceTableDetail {
  id: string;
  sourceId: string;
  databaseName: string;
  tableName: string;
  primaryKey: string;
  updateColumn: string;
  columns: SourceColumn[];
  scope: string;
}

export interface CdcYamlTableTransform {
  sourceTableId: string;
  primaryKeys?: string[];
  partitionKeys?: string[];
  partitionExpressions?: Array<{ field: string; expression: string }>;
  filter?: string;
}

export type CdcYamlCaptureScope = 'database' | 'table';
export type CdcYamlRouteMode = 'custom' | 'database-prefix' | 'same-name';
export type CdcYamlUpgradeMode = 'last-state' | 'savepoint' | 'stateless';
