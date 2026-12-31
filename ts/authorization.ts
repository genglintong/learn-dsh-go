import { EnvironmentCredentials, parseCredentialKey, type CredentialRecord } from './credentials.js';
export class AuthorizationError extends Error {
  constructor(readonly code: string) {
    super(code);
  }
}
export class AuthorizationDeclinedError extends AuthorizationError {
  constructor() {
    super('DECLINED');
  }
}
type Method = { id: string; label: string };
type Notice = { message: string; url?: string; code?: string };
export type Prompt = { message: string; signal?: AbortSignal } & (
  | { kind: 'select'; options: readonly Method[] }
  | { kind: 'text' | 'secret'; placeholder?: string }
);
type Interaction = { prompt: (prompt: Prompt) => Promise<string>; notify: (notice: Notice) => void };
export type AuthorizationSession = Interaction & {
  signal: AbortSignal;
  method: string;
  commit: (value: CredentialRecord) => Promise<void>;
};
type Flow = {
  key: string;
  label: string;
  methods: readonly Method[];
  run: (session: AuthorizationSession) => Promise<void>;
};
type Request = { key: string; method?: string; interaction: Interaction; signal?: AbortSignal };
type Settlement = 'authorized' | 'cancelled' | 'failed';
type Active = { controller: AbortController; committing: boolean };
type Listener = (key: string, state: Settlement) => unknown;
export class AuthorizationService {
  #flows = new Map<string, Flow>();
  #running = new Map<string, Active>();
  #listeners = new Set<Listener>();
  constructor(private readonly credentials: EnvironmentCredentials) {}
  subscribe(listener: Listener) {
    this.#listeners.add(listener);
    return () => {
      this.#listeners.delete(listener);
    };
  }
  registerFlow(flow: Flow) {
    const key = parseCredentialKey(flow.key);
    if (this.#flows.has(key)) throw new AuthorizationError('DUPLICATE_FLOW');
    if (!flow.methods.length) throw new AuthorizationError('UNKNOWN_METHOD');
    const slot = { ...flow, methods: structuredClone(flow.methods) };
    this.#flows.set(key, slot);
    return () => {
      if (this.#flows.get(key) === slot) {
        this.#flows.delete(key);
        this.cancel(key);
      }
    };
  }
  describe(key: string) {
    const f = this.#flows.get(key);
    if (f) return { key, label: f.label, methods: structuredClone(f.methods), inFlight: this.#running.has(key) };
  }
  list() {
    return [...this.#flows.keys()].map((k) => this.describe(k)!);
  }
  cancel(key: string) {
    const task = this.#running.get(key);
    if (task && !task.committing) task.controller.abort();
  }
  async begin({
    key,
    method,
    interaction,
    signal: caller,
  }: Request): Promise<{ status: 'authorized' | 'cancelled' }> {
    const flow = this.#flows.get(key);
    if (!flow) throw new AuthorizationError('NO_FLOW');
    const selected = method ?? flow.methods[0].id;
    if (!flow.methods.some((m) => m.id === selected)) throw new AuthorizationError('UNKNOWN_METHOD');
    if (this.#running.has(key)) throw new AuthorizationError('ALREADY_IN_FLIGHT');
    if (caller?.aborted) return { status: 'cancelled' };
    const task: Active = { controller: new AbortController(), committing: false },
      signal = task.controller.signal;
    this.#running.set(key, task);
    let settlement: Settlement = 'failed',
      declined = false,
      observed = false;
    const cancelled = () => {
      settlement = 'cancelled';
      return { status: 'cancelled' as const };
    };
    const withdraw = () => {
      if (this.#running.get(key) === task) this.cancel(key);
    };
    caller?.addEventListener('abort', withdraw, { once: true });
    const stop = this.credentials.subscribe((k) => {
      if (k === key) observed = true;
    });
    try {
      const withdrawn = new Promise<false>((ok) =>
        signal.addEventListener('abort', () => ok(false), { once: true })
      );
      const running = flow.run({
        method: selected,
        signal,
        commit: async (value) => {
          signal.throwIfAborted();
          if (this.#running.get(key) !== task) throw new AuthorizationError('CANCELLED');
          task.committing = true;
          await this.credentials.modifyRecord(key, async () => value);
        },
        notify: (notice) => {
          try {
            interaction.notify(notice);
          } catch {
            /* rendering is optional */
          }
        },
        prompt: async (prompt) => {
          try {
            return await interaction.prompt(prompt);
          } catch (e) {
            if (e instanceof AuthorizationDeclinedError) declined = true;
            throw e;
          }
        },
      });
      try {
        if (!(await Promise.race([running.then(() => true), withdrawn]))) return cancelled();
      } catch (e) {
        if (signal.aborted || declined) return cancelled();
        throw e;
      }
      if (!observed || !(await this.credentials.describeRecord(key)).configured)
        throw new AuthorizationError('NOT_COMMITTED');
      settlement = 'authorized';
      return { status: settlement };
    } finally {
      stop();
      caller?.removeEventListener('abort', withdraw);
      this.#running.delete(key);
      for (const listener of [...this.#listeners]) {
        try {
          Promise.resolve(listener(key, settlement)).catch(() => {});
        } catch {
          /* the result has already been decided */
        }
      }
    }
  }
}
