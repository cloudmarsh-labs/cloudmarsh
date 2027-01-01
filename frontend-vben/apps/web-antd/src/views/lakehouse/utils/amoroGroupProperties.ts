import type { AmoroNativeOptimizerGroup } from '#/lakehouse-api';

export const AMORO_GROUP_MEMORY_KEY = 'memory';
export const AMORO_GROUP_CPU_FACTOR_KEY = 'cpu.factor';
export const AMORO_GROUP_JVM_HEAP_RATIO_KEY = 'extra.jvm.heap.ratio';
export const AMORO_GROUP_DEFAULT_MEMORY_MB = 1024;
export const AMORO_GROUP_DEFAULT_CPU_FACTOR = 1;
export const AMORO_GROUP_DEFAULT_JVM_HEAP_RATIO = 0.8;

export type AmoroGroupContainerKind = 'kubernetes' | 'local' | 'other';

export interface AmoroGroupResourceValues {
  cpuFactor?: null | number | string;
  jvmHeapRatio?: null | number | string;
  memory?: null | number | string;
}

export interface AmoroGroupResourceDefaults {
  cpuFactor: number;
  jvmHeapRatio: number;
  memory: number;
}

export function amoroGroupContainerKind(container?: string): AmoroGroupContainerKind {
  const normalized = container?.trim().toLowerCase();
  if (normalized === 'kubernetes') return 'kubernetes';
  if (normalized === 'local') return 'local';
  return 'other';
}

function readAmoroProperty(properties: Record<string, string> | undefined, key: string) {
  const value = properties?.[key];
  if (typeof value !== 'string') return undefined;
  const trimmed = value.trim();
  return trimmed || undefined;
}

function parseFiniteNumeric(value: unknown): null | number {
  if (typeof value === 'number') {
    return Number.isFinite(value) ? value : null;
  }
  if (typeof value !== 'string') return null;
  const trimmed = value.trim();
  if (!trimmed) return null;
  const parsed = Number(trimmed);
  return Number.isFinite(parsed) ? parsed : null;
}

export function parseAmoroPositiveInteger(value: unknown): null | number {
  if (typeof value === 'number') {
    return Number.isSafeInteger(value) && value > 0 ? value : null;
  }
  if (typeof value !== 'string') return null;
  const trimmed = value.trim();
  if (!/^\d+$/.test(trimmed)) return null;
  const parsed = Number(trimmed);
  return Number.isSafeInteger(parsed) && parsed > 0 ? parsed : null;
}

export function parseAmoroPositiveNumber(value: unknown): null | number {
  const parsed = parseFiniteNumeric(value);
  return parsed !== null && parsed > 0 ? parsed : null;
}

export function parseAmoroJvmHeapRatio(value: unknown): null | number {
  const parsed = parseFiniteNumeric(value);
  return parsed !== null && parsed >= 0 && parsed <= 1 ? parsed : null;
}

export function amoroGroupResourceDefaults(
  properties?: Record<string, string>,
): AmoroGroupResourceDefaults {
  return {
    memory:
      parseAmoroPositiveInteger(readAmoroProperty(properties, AMORO_GROUP_MEMORY_KEY)) ??
      AMORO_GROUP_DEFAULT_MEMORY_MB,
    cpuFactor:
      parseAmoroPositiveNumber(readAmoroProperty(properties, AMORO_GROUP_CPU_FACTOR_KEY)) ??
      AMORO_GROUP_DEFAULT_CPU_FACTOR,
    jvmHeapRatio:
      parseAmoroJvmHeapRatio(readAmoroProperty(properties, AMORO_GROUP_JVM_HEAP_RATIO_KEY)) ??
      AMORO_GROUP_DEFAULT_JVM_HEAP_RATIO,
  };
}

export function validateAmoroGroupResourceValues(
  kind: AmoroGroupContainerKind,
  values: AmoroGroupResourceValues,
): null | string {
  if (kind === 'other') return null;
  if (parseAmoroPositiveInteger(values.memory) === null) {
    return '每并行内存（MiB）必须为正整数';
  }
  if (kind === 'kubernetes') {
    if (parseAmoroPositiveNumber(values.cpuFactor) === null) {
      return 'CPU 系数必须为正数';
    }
    if (parseAmoroJvmHeapRatio(values.jvmHeapRatio) === null) {
      return 'JVM 堆比例必须在 0 到 1 之间';
    }
  }
  return null;
}

export function buildAmoroGroupProperties(
  kind: AmoroGroupContainerKind,
  values: AmoroGroupResourceValues,
): Record<string, string> {
  const properties: Record<string, string> = {};
  if (kind === 'other') return properties;
  const memory = parseAmoroPositiveInteger(values.memory);
  if (memory !== null) {
    properties[AMORO_GROUP_MEMORY_KEY] = String(memory);
  }
  if (kind === 'kubernetes') {
    const cpuFactor = parseAmoroPositiveNumber(values.cpuFactor);
    if (cpuFactor !== null) {
      properties[AMORO_GROUP_CPU_FACTOR_KEY] = String(cpuFactor);
    }
    const jvmHeapRatio = parseAmoroJvmHeapRatio(values.jvmHeapRatio);
    if (jvmHeapRatio !== null) {
      properties[AMORO_GROUP_JVM_HEAP_RATIO_KEY] = String(jvmHeapRatio);
    }
  }
  return properties;
}

export function amoroGroupResourceSignature(
  kind: AmoroGroupContainerKind,
  values: AmoroGroupResourceValues,
): string {
  if (kind === 'other') return 'other';
  return JSON.stringify({
    kind,
    memory: parseAmoroPositiveInteger(values.memory),
    cpuFactor: kind === 'kubernetes' ? parseAmoroPositiveNumber(values.cpuFactor) : null,
    jvmHeapRatio: kind === 'kubernetes' ? parseAmoroJvmHeapRatio(values.jvmHeapRatio) : null,
  });
}

export function amoroGroupNeedsResourceSave(
  kind: AmoroGroupContainerKind,
  properties: Record<string, string> | undefined,
  values: AmoroGroupResourceValues,
): boolean {
  if (kind === 'other') return false;

  const memoryRaw = readAmoroProperty(properties, AMORO_GROUP_MEMORY_KEY);
  const existingMemory = parseAmoroPositiveInteger(memoryRaw);
  const formMemory = parseAmoroPositiveInteger(values.memory);
  if (memoryRaw === undefined || existingMemory === null) return true;
  if (formMemory === null || formMemory !== existingMemory) return true;
  if (kind === 'local') return false;

  const cpuRaw = readAmoroProperty(properties, AMORO_GROUP_CPU_FACTOR_KEY);
  const existingCpu = parseAmoroPositiveNumber(cpuRaw);
  const formCpu = parseAmoroPositiveNumber(values.cpuFactor);
  if (cpuRaw === undefined) {
    if (formCpu === null || formCpu !== AMORO_GROUP_DEFAULT_CPU_FACTOR) return true;
  } else if (existingCpu === null || formCpu === null || formCpu !== existingCpu) {
    return true;
  }

  const heapRaw = readAmoroProperty(properties, AMORO_GROUP_JVM_HEAP_RATIO_KEY);
  const existingHeap = parseAmoroJvmHeapRatio(heapRaw);
  const formHeap = parseAmoroJvmHeapRatio(values.jvmHeapRatio);
  if (heapRaw === undefined) {
    return formHeap === null || formHeap !== AMORO_GROUP_DEFAULT_JVM_HEAP_RATIO;
  }
  return existingHeap === null || formHeap === null || formHeap !== existingHeap;
}

export function formatAmoroResourceNumber(value: number): string {
  if (!Number.isFinite(value)) return '-';
  return String(Number(value.toFixed(4)));
}

export function amoroGroupUpdateId(group: AmoroNativeOptimizerGroup): string {
  return group.id || `amoro-group-${group.name}`;
}
