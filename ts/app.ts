import { Failure } from './errors.js';
import { run, type Model, type Observer, type Result } from './runtime.js';
import { Journal, requireSession, type Record } from './store.js';
import type { Registry } from './tools.js';
import type { Attempt } from './attempts.js';

export class App {
  constructor(
    private readonly model: Model,
    private readonly registry: Registry,
    private readonly limit: number,
    private readonly session: string,
    private readonly journal?: Journal,
    private readonly audit = false,
  ) {}

  async run(prompt: string, session = this.session, observer?: Observer, signal?: AbortSignal): Promise<Result> {
    if (this.audit && !this.journal) throw new Failure('invalid_config');
    requireSession(session);
    if (!prompt.trim()) throw new Failure('invalid_prompt');
    const records = await this.journal?.load(session) ?? [];
    const history = records.flatMap(record => record.messages);
    const writer = this.audit ? await this.journal?.startAttempt(session) : undefined;
    const observe: Observer | undefined = writer ? async event => {
      const { type, round, code } = event;
      await writer.append({ type, round, code });
      await observer?.(event);
    } : observer;

    try {
      const draft = await run(this.model, this.registry, history, prompt, this.limit, observe, signal);
      if (signal?.aborted) throw new Failure('provider_transport');
      await this.journal?.commit(session, {
        version: 1, revision: records.length + 1, attemptId: writer?.id, ...draft,
      });
      return { text: draft.text, events: draft.events };
    } catch (error) {
      const code = error instanceof Failure ? error.message : 'internal_error';
      if (writer && code !== 'audit_io') await writer.append({ type: 'attempt.failed', code });
      throw error;
    } finally {
      await writer?.close();
    }
  }

  async replay(session: string): Promise<Record[]> {
    if (!this.journal) throw new Failure('store_disabled');
    return this.journal.load(session);
  }

  async attempts(session: string): Promise<Attempt[]> {
    if (!this.journal) throw new Failure('store_disabled');
    const records = await this.journal.load(session);
    return this.journal.inspectAttempts(session, records);
  }
}
