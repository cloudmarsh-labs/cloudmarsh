const STACK_FRAME_START =
  /(?:^|\s)at\s+(?:[A-Za-z_$][\w$]*\.)+[A-Za-z_$][\w$]*(?=[\s.(:]|$)/;

const EXCEPTION_CLASS_PREFIX =
  /^(?:[A-Za-z_$][\w$]*\.)*[A-Za-z_$][\w$]*(?:Exception|Error|Throwable)\s*:\s*/;

function removeStackFrames(value: string): string {
  const frameIndex = value.search(STACK_FRAME_START);
  return frameIndex >= 0 ? value.slice(0, frameIndex) : value;
}

function stripExceptionClassPrefix(value: string): string {
  return value.replace(EXCEPTION_CLASS_PREFIX, '').trim();
}

function normalizeReason(value: string): string {
  return removeStackFrames(value.replace(/\r\n?/g, '\n'))
    .replace(/\s+/g, ' ')
    .replace(/^[:\s–—-]+/, '')
    .trim();
}

/**
 * Produce a compact one-line reason for the runs table. Prefer the last
 * non-empty `Caused by:` message, drop Java stack frames, and strip the leading
 * exception class so the actionable message is visible first. The original
 * full text stays untouched for the hover/focus popover.
 */
export function extractJobErrorSummary(raw?: string | null): string {
  if (typeof raw !== 'string') return '';
  const normalized = raw.replace(/\r\n?/g, '\n').trim();
  if (!normalized) return '';

  const causedByPattern = /Caused by:\s*/gi;
  const causes: Array<{ end: number; start: number }> = [];
  let match: RegExpExecArray | null;
  while ((match = causedByPattern.exec(normalized))) {
    causes.push({
      start: match.index,
      end: match.index + match[0].length,
    });
  }

  for (let index = causes.length - 1; index >= 0; index -= 1) {
    const current = causes[index];
    if (!current) continue;
    const next = causes[index + 1];
    const segment = normalized.slice(
      current.end,
      next ? next.start : normalized.length,
    );
    const reason = stripExceptionClassPrefix(normalizeReason(segment));
    if (reason) return reason;
  }

  return stripExceptionClassPrefix(normalizeReason(normalized));
}
