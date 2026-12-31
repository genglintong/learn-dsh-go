// Everything installed on a scope is released exactly once. Callbacks
// can safely dispose themselves, including from inside another callback.
type Clock = Pick<typeof globalThis, 'setTimeout' | 'clearTimeout' | 'setInterval' | 'clearInterval'> & {
  now(): number;
};
type Stop = () => void;
type Trigger<A extends unknown[]> = ((...args: A) => void) & { dispose: Stop };
const host = { now: Date.now, setTimeout, clearTimeout, setInterval, clearInterval };
const disposed = () => new Error('Context has been disposed');

export class TimerScope {
  private readonly live = new Set<Stop>();
  private closed = false;
  constructor(private clock: Clock = host) {}
  private own(clean: Stop) {
    const drop = () => {
      if (this.live.delete(drop)) clean();
    };
    if (this.closed) clean();
    else this.live.add(drop);
    return drop;
  }
  dispose() {
    this.closed = true;
    for (const stop of this.live) stop();
  }
  setTimeout(fn: () => void, ms: number) {
    return this.timeout(fn, ms);
  }
  setInterval(fn: () => void, ms: number) {
    return this.interval(fn, ms);
  }
  timeout(ms: number): Promise<void>;
  timeout(fn: () => void, ms: number): Stop;
  timeout(first: number | (() => void), ms?: number): Stop | Promise<void> {
    if (typeof first === 'number')
      return new Promise<void>((resolve, reject) => {
        const id = this.clock.setTimeout(() => {
          resolve();
          stop();
        }, first);
        const stop = this.own(() => {
          this.clock.clearTimeout(id);
          reject(disposed());
        });
      });
    const id = this.clock.setTimeout(() => {
      stop();
      first();
    }, ms);
    const stop = this.own(() => this.clock.clearTimeout(id));
    return stop;
  }
  interval(ms: number): AsyncIterableIterator<void>;
  interval(fn: () => void, ms: number): Stop;
  interval(first: number | (() => void), ms?: number): Stop | AsyncIterableIterator<void> {
    if (typeof first === 'function') {
      const id = this.clock.setInterval(first, ms);
      return this.own(() => this.clock.clearInterval(id));
    }
    type Result = IteratorResult<void>;
    const queue: { resolve: (value: Result) => void; reject: (reason: unknown) => void }[] = [];
    let ended: { value: unknown } | { reason: unknown } | undefined;
    const finish = (state: NonNullable<typeof ended>) => {
      if (ended) return;
      ended = state;
      for (const reader of queue.splice(0)) {
        if ('reason' in state) reader.reject(state.reason);
        else reader.resolve({ done: true, value: state.value });
      }
    };
    const id = this.clock.setInterval(() => queue.shift()?.resolve({ done: false, value: undefined }), first);
    const stop = this.own(() => {
      this.clock.clearInterval(id);
      finish({ reason: disposed() });
    });
    const reader: AsyncIterableIterator<void> = {
      [Symbol.asyncIterator]() {
        return this;
      },
      next() {
        if (ended)
          return 'reason' in ended
            ? Promise.reject(ended.reason)
            : Promise.resolve({ done: true as const, value: ended.value });
        return new Promise<Result>((resolve, reject) => queue.push({ resolve, reject }));
      },
      async return(value) {
        finish({ value });
        stop();
        return { done: true, value };
      },
      async throw(reason) {
        finish({ reason });
        stop();
        return { done: true, value: undefined };
      },
    };
    return reader;
  }
  private schedule<A extends unknown[]>(
    fn: (...args: A) => void,
    ms: number,
    mode: 'debounce' | 'both' | 'first'
  ): Trigger<A> {
    let last = -Infinity,
      active = true,
      pending: NodeJS.Timeout | undefined;
    const dispose = this.own(() => {
      active = false;
      this.clock.clearTimeout(pending);
    });
    const send = (...args: A) => {
      if (!active) return;
      this.clock.clearTimeout(pending);
      const run = () => {
        pending = undefined;
        last = this.clock.now();
        fn(...args);
      };
      const wait = mode === 'debounce' ? ms : last + ms - this.clock.now();
      if (wait <= 0 && mode !== 'debounce') run();
      else if (mode !== 'first') pending = this.clock.setTimeout(run, wait);
    };
    return Object.assign(send, { dispose });
  }
  debounce<A extends unknown[]>(fn: (...args: A) => void, ms: number) {
    return this.schedule(fn, ms, 'debounce');
  }
  throttle<A extends unknown[]>(fn: (...args: A) => void, ms: number, noTrailing = false) {
    return this.schedule(fn, ms, noTrailing ? 'first' : 'both');
  }
}
