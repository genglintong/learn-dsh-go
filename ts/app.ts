import { Failure } from './errors.js';
import { run, type AssistantObserver, type Event, type GenerationControls, type Message, type Model, type Observer, type Result, type SDKModelRetry, type SDKRequestInput, type RequestExtensions, type SDKStepInput } from './runtime.js';
import { acquireSDKLock } from './sdk-lock.js';
import { defaultToolParallelism } from './sdk-tool-scheduler.js';
import { Journal, requireSession, type Record } from './store.js';
import { Registry, type ToolCall, type SDKToolGate, type ToolFormatter, type SDKToolReviewer, type Tool, type ToolDefinition } from './tools.js';
import type { Attempt } from './attempts.js';
import { journalMessages, type ReplayIndex } from './assistant-replay.js';
import type { ToolHistory } from './tool-history.js';

export type SDKHistoryInput = { afterRevision: number; messages: Message[] };
type SDKTurn = {
  timed?: boolean;
  messageId: string;
  history: SDKHistoryInput[];
  timelineOwnsHistory?: boolean;
  replay: ReplayIndex;
  compactedHistory?: SDKHistoryInput[];
  observe: (event: Event, revision: number) => Promise<void>;
  assistant: AssistantObserver;
  stepInput: () => SDKStepInput;
  pendingStepInput: () => Promise<boolean>;
  turnStopping?: (lastRound: boolean) => Promise<void>;
  beforeModel: (tools: readonly ToolDefinition[]) => Promise<SDKRequestInput>;
  retryModel: SDKModelRetry;
  exposeTools?: (registry: Registry) => Registry;
  beforeTool?: SDKToolGate;
  afterTool?: SDKToolReviewer;
  formatTool?: ToolFormatter;
  observeTool?: (call: ToolCall, code: string | undefined, failed: boolean) => Promise<void>;
  toolContext?: (texts: string[]) => Promise<void>;
  tools: readonly Tool[];
};

export class App {
  constructor(
    private readonly model: Model,
    private readonly registry: Registry,
    private readonly limit: number,
    private readonly session: string,
    private readonly journal?: Journal,
    private readonly audit = false,
    private readonly sdkToolLimit = defaultToolParallelism,
  ) {}

  bindings(tools: Tool[]): Registry {
    return this.registry.withTools(tools);
  }

  withModel(model: Model): App {
    return new App(model, this.registry, this.limit, this.session, this.journal, this.audit, this.sdkToolLimit);
  }

  withoutTools(model = this.model): App {
    return new App(model, new Registry('', [], false), this.limit, this.session, this.journal, this.audit, this.sdkToolLimit);
  }

  get storeRoot(): string | undefined {
    return this.journal?.root;
  }

  async run(prompt: string, session = this.session, observer?: Observer, signal?: AbortSignal): Promise<Result> {
    requireSession(session);
    if (!prompt.trim()) throw new Failure('invalid_prompt');
    const release = this.journal && await acquireSDKLock(this.journal.root, session, false);
    try {
      return await this.runTurn(prompt, session, observer, signal);
    } finally {
      await release?.().catch(() => {});
    }
  }

  async runSDK(prompt: string, session: string, turn: SDKTurn, signal: AbortSignal): Promise<Result> {
    return this.runTurn(prompt, session, undefined, signal, turn);
  }

  summarize(history: Message[], signal: AbortSignal, route = this.model, options: {
    tools: readonly Tool[]; controls: GenerationControls; active?: readonly ToolDefinition[]; toolHistory?: ToolHistory; sessionId?: string; extensions?: RequestExtensions;
  }): Promise<Message> {
    if (!route.summarize) throw new Failure('summary_backend_unavailable');
    const active = options.active ?? this.registry.withTools(options.tools).definitions(true);
    return route.summarize(history, active, signal, options.controls, options.toolHistory, options.sessionId, options.extensions);
  }

  private async runTurn(prompt: string, session: string, observer?: Observer, signal?: AbortSignal, sdk?: SDKTurn): Promise<Result> {
    const journal = sdk?.timelineOwnsHistory ? undefined : this.journal;
    const audit = !sdk?.timelineOwnsHistory && this.audit;
    if (audit && !journal) throw new Failure('invalid_config');
    if (!sdk?.timelineOwnsHistory) requireSession(session);
    if (!sdk && !prompt.trim()) throw new Failure('invalid_prompt');
    const records = await journal?.load(session) ?? [];
    const history: Message[] = [];
    const inputs = sdk?.compactedHistory ?? sdk?.history ?? [];
    let next = 0;
    for (let revision = 0; revision <= records.length; revision++) {
      while (inputs[next]?.afterRevision === revision) {
        history.push(...inputs[next++].messages);
      }
      if (revision < records.length) {
        const record = records[revision];
        if (!sdk || sdk.compactedHistory && !record.sdkMessageId) history.push(...record.messages);
        else if (!sdk.compactedHistory) history.push(...journalMessages(record.messages, sdk.replay.get(record.revision)));
      }
    }
    if (next !== inputs.length) throw new Failure('session_corrupt');
    const observeTurn = sdk ? (event: Event) => sdk.observe(event, records.length) : observer;
    const writer = audit ? await journal?.startAttempt(session) : undefined;
    const observe: Observer | undefined = writer ? async event => {
      const { type, round, code } = event;
      await writer.append({ type, round, code });
      await observeTurn?.(event);
    } : observeTurn;

    try {
      const runtimeSDK = sdk && { ...sdk, sessionId: session, maxParallelToolCalls: this.sdkToolLimit };
      const registry = sdk ? this.registry.withTools(sdk.tools, sdk.timed) : this.registry;
      const draft = await run(this.model, registry, history, prompt, this.limit, observe, signal, runtimeSDK);
      if (signal?.aborted) throw new Failure('provider_transport');
      await journal?.commit(session, {
        version: 1, revision: records.length + 1, attemptId: writer?.id, sdkMessageId: sdk?.messageId, ...draft,
        messages: sdk ? journalMessages(draft.messages.filter(message => message.role !== 'system' && message.role !== 'developer')) : draft.messages,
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
