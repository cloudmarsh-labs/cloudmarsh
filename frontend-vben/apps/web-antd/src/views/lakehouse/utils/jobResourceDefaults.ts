export type JobResourceFormValues = {
  jobManagerCpu: string;
  jobManagerMemory: string;
  taskManagerCpu: string;
  taskManagerMemory: string;
  taskManagerReplicas: number;
  parallelism: number;
};

/** Defaults used only when a new task is being created. */
export const NEW_JOB_RESOURCE_DEFAULTS: JobResourceFormValues = {
  jobManagerCpu: '0.1',
  jobManagerMemory: '1024m',
  taskManagerCpu: '0.1',
  taskManagerMemory: '1024m',
  taskManagerReplicas: 1,
  parallelism: 1,
};

/**
 * Existing tasks render the persisted resource values. CPU keeps the
 * platform's display default for legacy rows that predate CPU persistence;
 * missing memory stays empty so it is not presented as a configured value.
 *
 * `artifactResources` is intentionally opt-in. Callers pass it only when a
 * saved FlinkDeployment override exists (or after an explicit artifact save),
 * so a generated YAML default cannot silently overwrite an old database row.
 */
export function resourceFormValuesForEdit(
  resources?: Partial<JobResourceFormValues> | null,
  artifactResources?: Partial<JobResourceFormValues> | null,
): JobResourceFormValues {
  const next: JobResourceFormValues = {
    jobManagerCpu: String(resources?.jobManagerCpu ?? '').trim() || '0.1',
    jobManagerMemory: String(resources?.jobManagerMemory ?? '').trim(),
    taskManagerCpu: String(resources?.taskManagerCpu ?? '').trim() || '0.1',
    taskManagerMemory: String(resources?.taskManagerMemory ?? '').trim(),
    taskManagerReplicas: resources?.taskManagerReplicas ?? 1,
    parallelism: resources?.parallelism ?? 1,
  };

  // Existing jobs can contain a stale structured `resources` JSON while the
  // persisted FlinkDeployment artifact is the resource actually released to
  // Kubernetes. Keep the artifact authoritative when it has a valid value;
  // leave missing artifact fields on the database-backed value.
  for (const [key, value] of Object.entries(artifactResources ?? {})) {
    if (value === undefined || value === null) continue;
    if (typeof value === 'string') {
      const normalized = value.trim();
      if (!normalized) continue;
      if (key === 'jobManagerCpu' || key === 'taskManagerCpu') {
        next[key] = normalized;
      } else if (key === 'jobManagerMemory' || key === 'taskManagerMemory') {
        next[key] = normalized;
      }
      continue;
    }
    if (key === 'taskManagerReplicas' || key === 'parallelism') {
      const normalized = Number(value);
      if (Number.isFinite(normalized) && normalized > 0) {
        next[key] = Math.floor(normalized);
      }
    }
  }

  return next;
}

export function newJobResourceValues(): JobResourceFormValues {
  return { ...NEW_JOB_RESOURCE_DEFAULTS };
}

export function resourceValuesForCreate(
  resources?: Partial<JobResourceFormValues> | null,
): JobResourceFormValues {
  const next = {
    ...NEW_JOB_RESOURCE_DEFAULTS,
    ...(resources ?? {}),
  };
  return {
    ...next,
    jobManagerCpu: String(next.jobManagerCpu ?? '').trim() || NEW_JOB_RESOURCE_DEFAULTS.jobManagerCpu,
    jobManagerMemory: String(next.jobManagerMemory ?? '').trim() || NEW_JOB_RESOURCE_DEFAULTS.jobManagerMemory,
    taskManagerCpu: String(next.taskManagerCpu ?? '').trim() || NEW_JOB_RESOURCE_DEFAULTS.taskManagerCpu,
    taskManagerMemory: String(next.taskManagerMemory ?? '').trim() || NEW_JOB_RESOURCE_DEFAULTS.taskManagerMemory,
    taskManagerReplicas: Number(next.taskManagerReplicas) > 0 ? Number(next.taskManagerReplicas) : 1,
    parallelism: Number(next.parallelism) > 0 ? Number(next.parallelism) : 1,
  };
}
