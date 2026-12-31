// Scope the timer to execution. The caller's signal remains unchanged
// for post-execute observers. Other cancellations keep their own cause.
export async function runWithDeadline<T>(
  parent: AbortSignal,
  ms: number | undefined,
  next: (signal: AbortSignal) => Promise<T>,
  timeout: (ms: number) => T
): Promise<T> {
  if (!ms) return next(parent);
  const timer = new AbortController();
  const reason = new DOMException('tool deadline', 'TimeoutError');
  const signal = AbortSignal.any([parent, timer.signal]);
  const deadline = setTimeout(() => timer.abort(reason), ms);
  try {
    const value = await next(signal);
    return signal.reason === reason ? timeout(ms) : value;
  } catch (error) {
    if (signal.reason === reason && (error === reason || (error instanceof Error && error.name === 'AbortError')))
      return timeout(ms);
    throw error;
  } finally {
    clearTimeout(deadline);
  }
}
