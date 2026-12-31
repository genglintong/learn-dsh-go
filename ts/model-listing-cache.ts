import { createHash } from 'node:crypto';
import { isDeepStrictEqual } from 'node:util';
import { DirectoryError, type ModelListing, modelListingURL, parseModelListing } from './discovery.js';

export type ListingSettings = { url: string; timeoutMs: number; maxAgeMs: number };
export type ListingView = { authenticated: boolean; listing?: ModelListing };
type HeaderFields = Readonly<Record<string, string>>;
type Dependencies = {
  settings: () => ListingSettings | undefined;
  credential: (url: string) => Promise<HeaderFields | undefined>;
  load?: (url: string, headers: HeaderFields, signal: AbortSignal) => Promise<ModelListing>;
  now?: () => number;
  warn?: () => void;
  changed?: () => void;
};
const maxTimer = 2147483647;
export async function requestModelListing(url: string, headers: HeaderFields, signal: AbortSignal) {
  if (modelListingURL(url) !== url) throw new DirectoryError('invalid_config');
  const u = new URL(url);
  if (u.protocol === 'http:' && !['localhost', '127.0.0.1', '[::1]'].includes(u.hostname))
    throw new DirectoryError('invalid_config');
  let response: Response;
  try {
    response = await fetch(url, { headers: { accept: 'application/json', ...headers }, signal, redirect: 'error' });
  } catch {
    throw new DirectoryError(signal.aborted ? 'ABORTED' : 'TRANSPORT');
  }
  if (!response.ok || !response.body) {
    await response.body?.cancel().catch(() => {});
    throw new DirectoryError(response.ok ? 'INVALID_RESPONSE' : 'HTTP_' + response.status);
  }
  const stream = response.body.getReader(),
    chunks: Uint8Array[] = [];
  try {
    let size = 0;
    for (;;) {
      const part = await stream.read();
      if (part.done) break;
      size += part.value.byteLength;
      if (size > 4 * 1024 * 1024) throw new DirectoryError('INVALID_RESPONSE');
      chunks.push(part.value);
    }
    return parseModelListing(JSON.parse(Buffer.concat(chunks).toString('utf8')));
  } catch {
    throw new DirectoryError(signal.aborted ? 'ABORTED' : 'INVALID_RESPONSE');
  } finally {
    await stream.cancel().catch(() => {});
    stream.releaseLock();
  }
}
async function waitFor(shared: Promise<void>, signal?: AbortSignal) {
  if (!signal) return shared;
  signal.throwIfAborted();
  let stop: () => void;
  const interrupted = new Promise<never>((_, fail) => {
    stop = () => fail(signal.reason);
    signal.addEventListener('abort', stop, { once: true });
  });
  try {
    await Promise.race([shared, interrupted]);
  } finally {
    signal.removeEventListener('abort', stop!);
  }
}
export class ModelListingCache {
  #scope?: string;
  #listing?: ModelListing;
  #generation = 0;
  #last?: number;
  #failed = false;
  #closed = false;
  #timer?: ReturnType<typeof setTimeout>;
  #flight?: { cancel: AbortController; done: Promise<void> };
  #pending = new Set<Promise<void>>();
  constructor(private readonly deps: Dependencies) {}
  #now() {
    return this.deps.now?.() ?? Date.now();
  }
  #notify() {
    try {
      this.deps.changed?.();
    } catch {
      this.deps.warn?.();
    }
  }
  current(): ListingView {
    return { authenticated: this.#scope !== undefined, listing: structuredClone(this.#listing) };
  }
  #stop() {
    this.#generation++;
    clearTimeout(this.#timer);
    this.#flight?.cancel.abort();
    this.#flight = undefined;
  }
  invalidate() {
    this.#stop();
    this.#listing = undefined;
    this.#last = undefined;
    this.#failed = false;
  }
  async dispose() {
    this.#closed = true;
    this.#stop();
    await Promise.allSettled(this.#pending);
  }
  async view(settings: ListingSettings, signal?: AbortSignal): Promise<ListingView> {
    if (
      !Number.isFinite(settings.timeoutMs) ||
      settings.timeoutMs <= 0 ||
      settings.timeoutMs > maxTimer ||
      !Number.isSafeInteger(settings.maxAgeMs) ||
      settings.maxAgeMs < 0
    )
      throw new DirectoryError('invalid_config');
    const headers = await this.deps.credential(settings.url);
    signal?.throwIfAborted();
    if (this.#closed) return this.current();
    const scope =
      headers === undefined
        ? undefined
        : createHash('sha256')
            .update(
              settings.url + '\n' + JSON.stringify(Object.entries(headers).sort(([a], [b]) => a.localeCompare(b)))
            )
            .digest('hex');
    if (scope !== this.#scope) {
      this.invalidate();
      this.#scope = scope;
    }
    if (headers !== undefined) {
      if (this.#last === undefined) await waitFor(this.#start(settings, headers), signal);
      else if (this.#now() - this.#last >= settings.maxAgeMs) void this.#start(settings, headers);
    }
    return this.current();
  }
  #track(task: Promise<void>) {
    this.#pending.add(task);
    const done = () => {
      this.#pending.delete(task);
    };
    task.then(done, done);
    return task;
  }
  #schedule(settings: ListingSettings) {
    clearTimeout(this.#timer);
    if (this.#closed || settings.maxAgeMs === 0) return;
    const remaining = settings.maxAgeMs - (this.#now() - (this.#last ?? this.#now()));
    this.#timer = setTimeout(
      () => {
        this.#track(this.#refresh(settings));
      },
      Math.min(maxTimer, Math.max(1, remaining))
    );
    this.#timer.unref();
  }
  async #refresh(previous: ListingSettings) {
    let settings = previous;
    try {
      const selected = this.deps.settings();
      if (!selected) {
        this.invalidate();
        this.#notify();
        return;
      }
      settings = selected;
      const signed = this.#scope !== undefined;
      await this.view(settings);
      if (!this.#closed && signed && !this.#scope) this.#notify();
    } catch {
      if (this.#closed) return;
      if (!this.#failed) this.deps.warn?.();
      this.#failed = true;
      this.#last = this.#now();
    }
    if (!this.#flight) this.#schedule(settings);
  }
  #start(settings: ListingSettings, headers: HeaderFields) {
    if (this.#flight) return this.#flight.done;
    clearTimeout(this.#timer);
    const generation = ++this.#generation;
    const cancel = new AbortController();
    const timer = setTimeout(() => cancel.abort(), settings.timeoutMs);
    timer.unref();
    const load = this.deps.load ?? requestModelListing;
    const done = Promise.resolve()
      .then(() => load(settings.url, headers, cancel.signal))
      .then((listing) => {
        if (generation !== this.#generation) return;
        if (cancel.signal.aborted) throw new DirectoryError('TIMEOUT');
        const changed = !isDeepStrictEqual(listing, this.#listing);
        this.#listing = structuredClone(listing);
        this.#last = this.#now();
        this.#failed = false;
        if (changed) this.#notify();
      })
      .catch(() => {
        if (generation !== this.#generation) return;
        if (!this.#failed) this.deps.warn?.();
        this.#failed = true;
        this.#last = this.#now();
      })
      .finally(() => {
        clearTimeout(timer);
        if (generation === this.#generation) {
          this.#flight = undefined;
          this.#schedule(settings);
        }
      });
    this.#flight = { cancel, done };
    return this.#track(done);
  }
}
