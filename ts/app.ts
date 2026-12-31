import { Failure } from './errors.js';
import { run, type Model, type Result } from './runtime.js';
import { Journal, requireSession, type Record } from './store.js';
import type { Registry } from './tools.js';

export class App {
  constructor(
    private readonly model: Model,
    private readonly registry: Registry,
    private readonly limit: number,
    private readonly session: string,
    private readonly journal?: Journal,
  ) {}

  async run(prompt: string, session = this.session): Promise<Result> {
    requireSession(session);
    const records = await this.journal?.load(session) ?? [];
    const history = records.flatMap(record => record.messages);
    const draft = await run(this.model, this.registry, history, prompt, this.limit);
    await this.journal?.commit(session, { version: 1, revision: records.length + 1, ...draft });
    return { text: draft.text, events: draft.events };
  }

  async replay(session: string): Promise<Record[]> {
    if (!this.journal) throw new Failure('store_disabled');
    return this.journal.load(session);
  }
}
