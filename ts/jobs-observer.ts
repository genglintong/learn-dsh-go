import { tail } from './jobs-output.js';

type Channel = 'stdout' | 'stderr' | 'log';
type Chunk = { text: string; channel?: Channel; gapBefore?: true };
export type Seed = { progress?: string; chunks?: Chunk[] };
export type JobHandle = {
  append: (text: string, props?: Omit<Chunk, 'text'>) => void;
  updateProgress: (text: string) => void;
};
export type Projection = {
  id: string;
  label: string;
  kind: string;
  owner?: string;
  status: string;
  detail?: string;
  progress?: string;
  startedAt: number;
  finishedAt?: number;
  output: { earliest: number; total: number };
};
export type JobEvent =
  | { type: 'registered' | 'progress' | 'stopping' | 'removed'; job: Projection }
  | { type: 'settled'; job: Projection; cause: string; awaited: boolean }
  | { type: 'output'; id: string; owner?: string; total: number };
export type Filter = { owner: string } | { owners: 'all' } | { scope: string };
type Subscription = { filter: Filter; listener: (event: JobEvent) => void };
export class Observers {
  private readonly listeners = new Set<Subscription>();
  private readonly queue: { next: JobEvent; to: Subscription[] }[] = [];
  private notifying = false;
  subscribe(filter: Filter, listener: Subscription['listener']) {
    const item = { filter: { ...filter }, listener };
    this.listeners.add(item);
    return () => {
      this.listeners.delete(item);
    };
  }
  dispose() {
    this.listeners.clear();
    this.queue.length = 0;
  }
  emit(next: JobEvent, scopes: readonly string[] = []) {
    const owner = next.type === 'output' ? next.owner : next.job.owner;
    const to = [...this.listeners].filter(({ filter: f }) =>
      'owner' in f ? !owner || owner === f.owner : 'scope' in f ? scopes.includes(f.scope) : f.owners === 'all'
    );
    if (!to.length) return;
    this.queue.push({ next, to });
    if (this.notifying) return;
    this.notifying = true;
    try {
      while (this.queue.length) {
        const row = this.queue.shift()!;
        for (const recipient of row.to)
          if (this.listeners.has(recipient)) {
            try {
              recipient.listener(structuredClone(row.next));
            } catch {
              /* One broken view cannot mask a settlement. */
            }
          }
      }
    } finally {
      this.notifying = false;
    }
  }
}

export class ObservationRing {
  private blocks: (Chunk & { at: number })[] = [];
  total = 0;
  cursor = 0;
  get earliest() {
    return this.blocks[0]?.at ?? this.total;
  }
  append(chunk: Chunk, cap: number) {
    if (!chunk.text.length) return false;
    this.blocks.push({ ...chunk, at: this.total });
    this.total += Buffer.byteLength(chunk.text);
    this.trim(cap);
    return true;
  }
  trim(limit: number) {
    while (this.total - this.earliest > limit && this.blocks.length > 1) this.blocks.shift();
    if (this.total - this.earliest > limit) {
      const block = this.blocks[0];
      const keep = tail(Buffer.from(block.text), limit);
      block.text = keep.toString('utf8');
      block.at = this.total - keep.length;
      block.gapBefore = true;
    }
  }
  readAt(from: number) {
    if (!Number.isSafeInteger(from) || from < 0) throw new Error('invalid output read offset');
    const chunks = this.blocks.filter((c) => c.at + Buffer.byteLength(c.text) > from).map((c) => ({ ...c }));
    return { chunks, next: this.total, lossy: from < this.earliest };
  }
  advance(active: boolean, limit: number) {
    this.cursor = this.total;
    if (!active) this.trim(limit);
  }
  settle(limit: number) {
    this.trim(Math.max(limit, this.total - this.cursor));
  }
}
