import { Failure } from './errors.js';
import { canPriceSurfaceEvent, shadowPrice, surfaceMessageTokens, type ShadowPrice } from './sdk-surface-tokens.js';
import { object, type SDKEvent } from './sdk-timeline.js';
import { isTokenCount } from './token-usage.js';

export type ContextBreakdown = { systemTokens: number; toolsTokens: number; messageTokens: number };
export type BreakdownCheckpoint = {
  systems: {seq:number; tokens:number}[]; surfaceTokens: number; breakdown: ContextBreakdown;
  claim?: ShadowPrice & { systemSeqs: number[] };
};
type BreakdownClaim = ShadowPrice & { sourceSeqs: number[] };

export class ContextBreakdownProjection {
  private readonly systems = new Map<number, number>();
  private surface = 0;
  private tools = 0;
  private claim?: BreakdownClaim;

  constructor(state?: BreakdownCheckpoint) {
    if (!state) return;
    this.surface = state.surfaceTokens;
    this.tools = state.breakdown.toolsTokens;
    for (const {seq, tokens} of state.systems) this.systems.set(seq, tokens);
    if (state.claim) {
      const {systemSeqs, ...price} = state.claim;
      this.claim = {...price, sourceSeqs: systemSeqs};
    }
  }

  checkpoint(): BreakdownCheckpoint {
    const state: BreakdownCheckpoint = {surfaceTokens: this.surface, breakdown: this.view(),
      systems: [...this.systems].map(([seq, tokens]) => ({seq, tokens}))};
    if (this.claim) {
      const {sourceSeqs, ...price} = this.claim;
      state.claim = {...price, systemSeqs: sourceSeqs};
    }
    return state;
  }

  apply(event: SDKEvent): void {
    const { type, seq, data, surfaceOp } = event;
    if (type === 'compaction/summary' || type === 'compaction/prune') {
      const shadowed = data.shadowedSeqs ?? [];
      if (!Array.isArray(shadowed) || !shadowed.every(isTokenCount)) throw new Failure('session_corrupt');
      this.claim = { ...shadowPrice(data), sourceSeqs: shadowed.filter(source => this.systems.has(source)) };
      return;
    }
    const claim = this.claim;
    this.claim = undefined;
    if (type === 'request/header') {
      if (!object(data.header)) throw new Failure('session_corrupt');
      const tools = data.header.tools ?? [];
      if (!Array.isArray(tools)) throw new Failure('session_corrupt');
      this.tools = tools.length ? 4 + Math.ceil(JSON.stringify(tools).length / 4) : 0;
      return;
    }
    if (!surfaceOp || !canPriceSurfaceEvent(type)) return;
    const price = surfaceMessageTokens(event);
    const system = type === 'system/message';
    let delta = price;
    if (surfaceOp !== 'append') {
      const { startSeq, endSeq } = surfaceOp;
      if (!isTokenCount(startSeq) || !isTokenCount(endSeq)) throw new Failure('session_corrupt');
      if (claim) {
        if (claim.start !== startSeq || claim.end !== endSeq || system) throw new Failure('session_corrupt');
        for (const source of claim.sourceSeqs) this.systems.delete(source);
        delta -= claim.tokens;
      } else {
        const old = this.systems.get(startSeq);
        if (startSeq !== endSeq || old === undefined) return; // Historical unmetered ranges have no known price.
        this.systems.delete(startSeq);
        delta -= old;
      }
    }
    if (system) this.systems.set(seq, price);
    this.surface = Math.max(0, this.surface + delta);
    if (!isTokenCount(this.surface)) throw new Failure('session_corrupt');
  }

  view(): ContextBreakdown {
    let systemTokens = 0;
    for (const price of this.systems.values()) systemTokens += price;
    return { systemTokens, toolsTokens: this.tools, messageTokens: Math.max(0, this.surface - systemTokens) };
  }
}
