import { Failure } from './errors.js';
import { canPriceSurfaceEvent, shadowPrice, surfaceMessageTokens, type ShadowPrice } from './sdk-surface-tokens.js';
import { object, type SDKEvent } from './sdk-timeline.js';
import { isTokenCount, reportedUsageSample } from './token-usage.js';

export type ContextPressure = { contextWindow?: number; pressureTokens?: number; projectedTokens?: number };
export type PressureCheckpoint = {
  surfaceTokens: number; contextWindow?: number; pressureTokens?: number; sampledSurfaceTokens?: number; claim?: ShadowPrice;
};
type Sample = { pressure: number; surface: number };

const corrupt = (): never => { throw new Failure('session_corrupt'); };

function promptPressure(event: SDKEvent): number | undefined {
  const sample = reportedUsageSample(event.type, event.data);
  if (sample === undefined) return;
  if (!object(sample)) return corrupt();
  const { inputTokens, cacheReadTokens, cacheWriteTokens } = sample;
  const read = cacheReadTokens ?? 0, written = cacheWriteTokens ?? 0;
  if (!isTokenCount(inputTokens) || !isTokenCount(read) || !isTokenCount(written)) return corrupt();
  const pressure = inputTokens + read + written;
  if (!isTokenCount(pressure)) return corrupt();
  return pressure;
}

/** Keep the last prompt sample and the signed change to its original surface. */
export class ContextPressureProjection {
  private contextWindow?: number;
  private sample?: Sample;
  private surface = 0;
  private claim?: ShadowPrice;

  constructor(state?: PressureCheckpoint) {
    if (!state) return;
    this.surface = state.surfaceTokens;
    this.contextWindow = state.contextWindow;
    if (state.pressureTokens !== undefined && state.sampledSurfaceTokens !== undefined) {
      this.sample = { pressure: state.pressureTokens, surface: state.sampledSurfaceTokens };
    }
    this.claim = state.claim;
  }

  checkpoint(): PressureCheckpoint {
    return { surfaceTokens: this.surface,
      ...(this.contextWindow === undefined ? {} : { contextWindow: this.contextWindow }),
      ...(this.sample ? { pressureTokens: this.sample.pressure, sampledSurfaceTokens: this.sample.surface } : {}),
      ...(this.claim ? { claim: this.claim } : {}) };
  }

  apply(event: SDKEvent): void {
    const { type, data, surfaceOp } = event;
    if (type === 'compaction/summary' || type === 'compaction/prune') {
      this.claim = shadowPrice(data);
      return;
    }
    let delta = 0;
    if (surfaceOp && canPriceSurfaceEvent(type)) {
      if (surfaceOp === 'append') delta = surfaceMessageTokens(event);
      else if (this.claim) {
        if (this.claim.start !== surfaceOp.startSeq || this.claim.end !== surfaceOp.endSeq) return corrupt();
        delta = surfaceMessageTokens(event) - this.claim.tokens;
      }
    }
    if (type === 'request/context') {
      const window = data.contextWindow;
      if (window !== undefined && (!isTokenCount(window) || window === 0)) return corrupt();
      this.contextWindow = window;
    }
    const pressure = promptPressure(event);
    if (pressure !== undefined) this.sample = { pressure, surface: this.surface };
    this.surface += delta;
    this.claim = undefined;
    if (!isTokenCount(this.surface)) return corrupt();
  }

  view(): ContextPressure {
    const { contextWindow, sample } = this;
    if (!sample) return { contextWindow };
    const projectedTokens = Math.max(0, sample.pressure + (this.surface - sample.surface));
    if (!isTokenCount(projectedTokens)) return corrupt();
    return { contextWindow, pressureTokens: sample.pressure, projectedTokens };
  }
}
