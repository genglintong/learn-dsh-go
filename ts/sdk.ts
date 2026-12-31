import { randomUUID } from 'node:crypto';
import type { App } from './app.js';
import { Failure } from './errors.js';
import { DeepSeekMessages } from './messages.js';
import { inputFrames } from './rpc.js';
import { scripted, type Model } from './runtime.js';
import { requireSession } from './store.js';

type Fields = Record<string, unknown>;
type ID = string | number;
type Request = { id: ID; method: string; params: Fields };
type Provider = 'scripted' | 'deepseek-official';
type TextBlock = { type: 'text'; text: string };
type UserMessage = {
  id: string;
  role: 'user';
  content: TextBlock[];
  source: { kind: 'user'; clientTimeZone?: string };
};
type Job = { prompt: string; message: UserMessage; receipt: Promise<void> };
type Route = { app: App; provider: Provider; model: string; signal: AbortSignal };
type Write = (value: Fields) => Promise<void>;

const utf8 = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });
const zoneName = /^[A-Za-z][A-Za-z0-9_+.-]*(?:\/[A-Za-z0-9_+.-]+)+$/;
const messageID = () => 'msg-' + randomUUID().replaceAll('-', '');
const reason = (error: unknown) => error instanceof Failure ? error.message : 'internal_error';

function object(value: unknown): value is Fields {
  return value !== null && typeof value === 'object' && !Array.isArray(value);
}

function readRequest(line: Buffer): Request | undefined {
  let value: unknown;
  try {
    value = JSON.parse(utf8.decode(line));
  } catch {
    return;
  }
  // The SDK transport ignores malformed input and notification-only frames.
  if (!object(value) || typeof value.method !== 'string' || !value.method ||
      (typeof value.id !== 'string' && (typeof value.id !== 'number' || !Number.isSafeInteger(value.id)))) {
    return;
  }
  return { id: value.id, method: value.method, params: object(value.params) ? value.params : {} };
}

function result(write: Write, id: ID, data: Fields): Promise<void> {
  return write({ jsonrpc: '2.0', id, result: data });
}

function sessionID(value: unknown): string {
  if (typeof value !== 'string') throw new Failure('invalid_session');
  requireSession(value);
  return value;
}

function timeZone(value: unknown): string {
  if (typeof value === 'string' && (value === 'UTC' || zoneName.test(value))) {
    try {
      const canonical = new Intl.DateTimeFormat('en-US', { timeZone: value }).resolvedOptions().timeZone;
      if (canonical === 'UTC' || zoneName.test(canonical)) return canonical;
    } catch {
      // Invalid IANA identifiers map to the same stable wire error.
    }
  }
  throw new Failure('invalid_time_zone');
}

function textBlocks(value: unknown): TextBlock[] {
  if (!Array.isArray(value) || value.length === 0) throw new Failure('invalid_prompt');
  return value.map(block => {
    if (!object(block) || block.type !== 'text' || typeof block.text !== 'string') {
      throw new Failure('unsupported_content_block');
    }
    return { type: 'text', text: block.text };
  });
}

class Session {
  private seq = 0;
  private readonly queue: Job[] = [];
  private work?: Promise<void>;

  constructor(
    private readonly id: string,
    private readonly route: Route,
    private readonly write: Write,
    private turn = 0,
  ) {}

  admit(request: Request, prompt: string, message: UserMessage): Promise<void> {
    const admitted = this.event('agent/inbox/spliced', {
      target: 'next-turn', start: this.queue.length, inserted: [message],
    });
    const receipt = admitted.then(() => result(this.write, request.id, {
      ...(request.method === 'session/query' ? { kind: 'prompt' } : {}), messageId: message.id,
    }));
    this.queue.push({ prompt, message, receipt });
    if (!this.work) {
      this.work = this.drain();
      void this.work.catch(() => {}); // Output failures also stop the reader.
    }
    return receipt;
  }

  async wait(): Promise<void> {
    while (this.work) await this.work;
  }

  private event(type: string, data: Fields, surface?: Fields): Promise<void> {
    return this.notify('session.event', { event: { seq: ++this.seq, time: Date.now(), type, data, ...surface } });
  }

  private notify(method: string, params: Fields): Promise<void> {
    if (this.route.signal.aborted) return Promise.resolve();
    return this.write({ jsonrpc: '2.0', method, params: { sessionId: this.id, ...params } });
  }

  private async drain(): Promise<void> {
    try {
      let running = false;
      while (this.queue.length && !this.route.signal.aborted) {
        const job = this.queue[0];
        // Registering the job keeps the session busy. Its model can start only
        // once both admission notifications and the result are on stdout.
        await job.receipt;
        if (this.route.signal.aborted) break;
        if (!running) {
          running = true;
          await this.notify('session.status', { status: 'running' });
        }
        const turn = ++this.turn;
        await this.event('turn/start', { turn });
        this.queue.shift();
        await this.event('agent/inbox/spliced', { target: 'next-turn', start: 0, removedCount: 1, inserted: [] });
        await this.run(turn, job);
      }
      // Queue idle synchronously before clearing work so the next admission
      // and any wait response appear after this generation's idle frame.
      this.queue.length = 0;
      return this.notify('session.status', { status: 'idle' });
    } finally {
      this.work = undefined;
    }
  }

  private async run(turn: number, job: Job): Promise<void> {
    let step = 0;
    const boundary = (type: string) => this.event(type, { turn, step });
    let terminal: Fields;
    try {
      const answer = await this.route.app.run(job.prompt, this.id, async event => {
        if (event.type !== 'model.request') return;
        if (step) await boundary('step/end');
        step = event.round!;
        await boundary('step/start');
        if (step === 1) await this.event('user/message', job.message, { surfaceOp: 'append' });
      }, this.route.signal);
      await this.event('assistant/message', { turn, step, stream: [], message: {
        id: messageID(), role: 'assistant', content: [{ type: 'text', text: answer.text }],
        source: { provider: this.route.provider, model: this.route.model },
      } }, { surfaceOp: 'append' });
      terminal = { kind: 'completed' };
    } catch (error) {
      terminal = { kind: 'error', error: { code: 'UNKNOWN', message: reason(error) } };
    }
    if (step) await boundary('step/end');
    await this.event('turn/end', { turn, reason: terminal });
  }
}

class SDKRuntime {
  private readonly lifetime = new AbortController();
  private route?: Route;
  private readonly sessions = new Map<string, Session>();

  constructor(private readonly createApp: (model: Model) => App, private readonly write: Write) {}

  async dispatch(request: Request): Promise<void> {
    try {
      const { id, method, params } = request;
      switch (method) {
        case 'initialize':
          this.initialize(params);
          return result(this.write, id, { serverInfo: { name: 'deepseek-harness-sdk-runtime', version: '0.0.1' } });
        case 'session/prompt':
        case 'session/query':
          await this.admit(request);
          return;
        case 'session/wait':
          await this.session(params).wait();
          return result(this.write, id, {});
        case 'session/resume':
          await this.resume(params);
          return result(this.write, id, {});
        default:
          throw new Failure('unknown_method');
      }
    } catch (error) {
      await this.write({ jsonrpc: '2.0', id: request.id, error: { code: -32603, message: reason(error) } });
    }
  }

  async stop(): Promise<void> {
    this.lifetime.abort();
    await Promise.all([...this.sessions.values()].map(session => session.wait()));
  }

  private initialize(params: Fields): void {
    const { cwd, provider, model } = params;
    if (typeof cwd !== 'string' || !cwd || typeof model !== 'string' || !model.trim()) {
      throw new Failure('invalid_initialize');
    }
    if (this.route) throw new Failure('already_initialized');
    const optionalParameters = ['maxTokens', 'reasoningEffort', 'approvalRequests', 'capabilities'];
    if (optionalParameters.some(option => Object.hasOwn(params, option))) throw new Failure('unsupported_initialize_option');
    if (provider !== 'scripted' && provider !== 'deepseek-official') throw new Failure('unsupported_provider');
    const adapter = provider === 'scripted' ? scripted : new DeepSeekMessages(
      process.env.DEEPSEEK_BASE_URL ?? '', model, process.env.DEEPSEEK_API_KEY ?? '',
    );
    this.route = { app: this.createApp(adapter), provider, model, signal: this.lifetime.signal };
  }

  private requireRoute(): Route {
    if (!this.route) throw new Failure('not_initialized');
    return this.route;
  }

  private async admit(request: Request): Promise<void> {
    const route = this.requireRoute();
    const { params } = request;
    let id: string;
    try {
      id = sessionID(params.sessionId);
    } catch {
      throw new Failure('invalid_prompt');
    }
    const source: UserMessage['source'] = { kind: 'user' };
    if (Object.hasOwn(params, 'timeZone')) source.clientTimeZone = timeZone(params.timeZone);
    const content = textBlocks(params.contentBlocks);
    const prompt = content.map(block => block.text).join('');
    if (!prompt.trim()) throw new Failure('invalid_prompt');
    if (request.method === 'session/query' && prompt.trimStart().startsWith('/')) throw new Failure('unsupported_command');
    let session = this.sessions.get(id);
    if (!session) {
      if ((await route.app.replay(id)).length) throw new Failure('session_already_exists');
      session = new Session(id, route, this.write);
      this.sessions.set(id, session);
    }
    return session.admit(request, prompt, { id: messageID(), role: 'user', content, source });
  }

  private session(params: Fields): Session {
    this.requireRoute();
    const session = this.sessions.get(sessionID(params.sessionId));
    if (!session) throw new Failure('unknown_session');
    return session;
  }

  private async resume(params: Fields): Promise<void> {
    const route = this.requireRoute();
    const id = sessionID(params.sessionId);
    if (Object.hasOwn(params, 'permissionMode')) throw new Failure('unsupported_permission_mode');
    if (this.sessions.has(id)) throw new Failure('session_already_open');
    const committed = await route.app.replay(id);
    if (!committed.length) throw new Failure('unknown_session');
    this.sessions.set(id, new Session(id, route, this.write, committed.length));
  }
}

export async function serveSDK(createApp: (model: Model) => App): Promise<void> {
  let outputFailed = false;
  const stopReading = () => {
    outputFailed = true;
    process.stdin.destroy();
  };
  const write: Write = frame => new Promise((resolve, reject) => {
    const failed = () => reject(new Failure('rpc_output'));
    if (outputFailed) return failed();
    process.stdout.write(JSON.stringify(frame) + '\n', error => {
      if (error) {
        stopReading();
        failed();
      } else resolve();
    });
  });
  const runtime = new SDKRuntime(createApp, write);
  const waitRequests = new Set<Promise<void>>();
  let shutdown: ID | undefined;
  let inputError: unknown;
  process.stdout.on('error', stopReading);
  try {
    try {
      for await (const line of inputFrames(false)) {
        const request = readRequest(line);
        if (!request) continue;
        if (request.method === 'shutdown') {
          shutdown = request.id;
          break;
        }
        const handled = runtime.dispatch(request);
        if (request.method === 'session/wait') {
          waitRequests.add(handled);
          const forget = () => waitRequests.delete(handled);
          void handled.then(forget, forget);
        } else await handled;
      }
    } catch (error) {
      inputError = error;
    }
    await runtime.stop();
    await Promise.all(waitRequests);
    if (outputFailed) throw new Failure('rpc_output');
    if (inputError) throw inputError;
    if (shutdown !== undefined) await result(write, shutdown, {});
  } finally {
    process.stdin.pause();
    process.stdout.off('error', stopReading);
  }
}
