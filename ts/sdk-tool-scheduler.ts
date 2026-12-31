import { Failure } from './errors.js';
import { cancelledResult, toolSkipped, type Registry, type SDKToolGate, type ToolCall, type ToolResult } from './tools.js';

export const defaultToolParallelism = 10;

export function maxParallelToolCalls(value: string | undefined): number {
  if (value === undefined || value === '') return defaultToolParallelism;
  const limit = Number(value);
  if (!/^[0-9]+$/.test(value) || !Number.isSafeInteger(limit) || limit < 1) throw new Failure('invalid_config');
  return limit;
}

export async function runSDKToolBatch(
  registry: Registry, calls: readonly ToolCall[], limit: number, signal: AbortSignal,
  start: (call: ToolCall) => Promise<void>, commit: (call: ToolCall, result: ToolResult) => Promise<void>,
  before?: SDKToolGate,
): Promise<void> {
  if (!Number.isSafeInteger(limit) || limit < 1) throw new Failure('invalid_config');
  const running = new Map<number, Promise<number>>();
  const settled = new Map<number, ToolResult>();
  let next = 0;
  let committed = 0;
  let failure: { error: unknown } | undefined;

  const checkFailure = (): void => {
    if (failure) throw failure.error;
  };

  const commitReady = async (): Promise<void> => {
    for (let result = settled.get(committed); result; result = settled.get(committed)) {
      checkFailure();
      // A successful body that finished out of order can still be cancelled before commit.
      await commit(calls[committed], signal.aborted ? cancelledResult(result) : result);
      settled.delete(committed++);
    }
  };

  const awaitOne = async (): Promise<void> => {
    // Any completed body frees a slot, even if its result must wait for an earlier call.
    const finished = await Promise.race(running.values());
    running.delete(finished);
    checkFailure();
    await commitReady();
  };

  try {
    while (next < calls.length && !signal.aborted) {
      checkFailure();
      if (running.size >= limit) {
        await awaitOne();
        continue;
      }
      const call = calls[next];
      const parallel = registry.parallel(call);
      if (!parallel && running.size > 0) {
        // A completion can change the next tool's classification.
        await awaitOne();
        continue;
      }

      // Await the durable start before preparing arguments and invoking the body.
      await start(call);
      checkFailure();
      const index = next++;
      if (signal.aborted) {
        settled.set(index, toolSkipped);
        break;
      }
      running.set(index, registry.dispatchSDK(call, signal, before).then(result => {
        settled.set(index, result);
        return index;
      }, error => {
        failure ??= { error };
        return index;
      }));
      if (!parallel) await awaitOne();
      else await commitReady();
    }

    while (running.size > 0) await awaitOne();
    await commitReady();
    if (signal.aborted) {
      for (const call of calls.slice(next)) {
        await start(call);
        await commit(call, toolSkipped);
      }
    }
  } catch (error) {
    failure ??= { error };
    // Let begun bodies finish before the SDK records recovery results for unresolved calls.
    await Promise.all(running.values());
    throw failure.error;
  }
}
