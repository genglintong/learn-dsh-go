import type { StreamChunk } from './assistant-stream.js';
import { object, type Fields, type SDKEvent } from './sdk-timeline.js';
type Sink = (s: string) => Promise<void>;
export const writeTo =
  (stream: NodeJS.WriteStream): Sink =>
  (line) =>
    new Promise((resolve, reject) => {
      stream.write(line, (err) => (err ? reject(err) : resolve()));
    });
const list = (v: unknown): unknown[] => (Array.isArray(v) ? v : []);
const fields = (v: unknown): Fields => (object(v) ? v : {});
const text = (v: unknown): string => (typeof v === 'string' ? v : '');

export function boundLine(event: Fields) {
  let cut = false;
  function clip(s: string) {
    if (Buffer.byteLength(s) <= 8192) return s;
    cut = true;
    return Buffer.from(s)
      .subarray(0, 8192)
      .toString('utf8')
      .replace(/\uFFFD$/u, '');
  }
  function bound(value: unknown, depth = 0): unknown {
    if (typeof value === 'string') return clip(value);
    if (!value || typeof value !== 'object') return value;
    if (depth >= 64) {
      cut = true;
      return '[truncated: depth]';
    }
    if (Array.isArray(value)) return value.map((v) => bound(v, depth + 1));
    const data: Fields = Object.create(null);
    for (const [k, v] of Object.entries(value)) data[clip(k)] = bound(v, depth + 1);
    return data;
  }
  const row = bound(event) as Fields;
  if (cut) row.truncated = true;
  const line = JSON.stringify(row) + '\n';
  if (Buffer.byteLength(line) <= 32768) return line;
  const scalars = Object.fromEntries(Object.entries(row).filter(([, v]) => v === null || typeof v !== 'object'));
  const small = JSON.stringify({ ...scalars, truncated: true }) + '\n';
  if (Buffer.byteLength(small) <= 32768) return small;
  return JSON.stringify({ type: row.type, truncated: true }) + '\n';
}
function argumentsOf(raw: string) {
  if (!raw) return {};
  try {
    return JSON.parse(raw, (_k, v) => {
      if (typeof v === 'number' && !Number.isFinite(v)) throw new Error();
      return v;
    });
  } catch {
    return raw;
  }
}
function streamUsage(raw: unknown) {
  const stream = list(raw);
  for (let i = stream.length - 1; i >= 0; i--) {
    const chunk = fields(fields(stream[i]).chunk);
    if (chunk.type === 'usage') return chunk.usage;
  }
}
function blocks(data: Fields) {
  return list(fields(data.message).content).map(fields);
}
function joined(data: Fields) {
  return blocks(data)
    .filter((b) => b.type === 'text')
    .map((b) => text(b.text))
    .join('');
}

export class RunOutput {
  private reasoning = false;
  private ended = true;
  private preview = Promise.resolve();
  private writeFailure = false;
  private writePreview(value: string) {
    this.preview = this.preview
      .then(() => this.diagnostic(value))
      .catch(() => {
        this.writeFailure = true;
      });
  }
  private endReasoning() {
    if (this.reasoning && !this.ended) this.writePreview('\n');
    this.reasoning = false;
  }
  readonly stream = (chunk: StreamChunk) => {
    if (this.json || !this.active) return;
    switch (chunk.type) {
      case 'reasoning-delta':
        if (!chunk.text) return;
        this.writePreview((this.reasoning ? '' : 'dsh: reasoning:\n') + chunk.text);
        this.reasoning = true;
        this.ended = chunk.text.endsWith('\n');
        return;
      case 'block-start':
        if (chunk.blockType !== 'reasoning') this.endReasoning();
        return;
      case 'block-end':
        if (chunk.block.type !== 'reasoning') this.endReasoning();
        return;
      case 'text-delta':
      case 'tool-call-delta':
      case 'finish':
        this.endReasoning();
        return;
    }
  };
  private started = false;
  private first = 0;
  private active = false;
  private usage?: Fields;
  private partial = false;
  private response = '';
  private reason?: Fields;
  constructor(
    readonly id: string,
    readonly json: boolean,
    private out: Sink = writeTo(process.stdout),
    private diagnostic: Sink = writeTo(process.stderr)
  ) {}
  private async emit(row: Fields) {
    if (this.json) await this.out(boundLine(row));
  }
  async begin(cwd: string, first: number) {
    this.active = true;
    this.first = first;
    await this.emit({ type: 'session', sessionId: this.id, cwd });
  }
  private addUsage(next: unknown) {
    if (!object(next)) {
      this.partial = true;
      return;
    }
    if (!this.usage) {
      this.usage = { ...next };
      return;
    }
    for (const [key, a] of Object.entries(this.usage)) {
      const b = next[key];
      if (typeof a === 'number' && typeof b === 'number') this.usage[key] = a + b;
      else delete this.usage[key];
    }
  }
  async observe(session: unknown, event: SDKEvent) {
    if (!this.active || session !== this.id || event.seq < this.first) return;
    if (!this.started && event.type !== 'turn/start') return;
    const d = event.data;
    switch (event.type) {
      case 'turn/start':
        this.started = true;
        this.reason = undefined;
        return this.emit({ type: 'status', phase: 'turn_start', turn: d.turn });
      case 'step/start':
        return this.emit({ type: 'status', phase: 'step_start', turn: d.turn, step: d.step });
      case 'assistant/attempt':
        return this.addUsage(streamUsage(d.stream));
      case 'assistant/message': {
        this.addUsage(d.usage ?? streamUsage(d.stream));
        this.response = joined(d) || this.response;
        for (const b of blocks(d)) {
          if (b.type === 'reasoning') {
            await this.emit({ type: 'thinking', text: b.text });
          } else if (b.type === 'text') await this.emit({ type: 'text', text: b.text });
        }
        return;
      }
      case 'step/end': {
        const usage = this.partial ? undefined : this.usage;
        this.partial = false;
        this.usage = undefined;
        return this.emit({ type: 'status', phase: 'step_end', turn: d.turn, step: d.step, usage });
      }
      case 'turn/end':
        this.reason = fields(d.reason);
        return this.emit({ type: 'status', phase: 'turn_end', turn: d.turn, reason: this.reason });
      case 'tool/call':
        return this.emit({
          type: 'tool_call',
          callId: d.callId,
          tool: d.name,
          input: argumentsOf(text(d.arguments)),
        });
      case 'tool/result': {
        if (event.surfaceOp !== 'append') return;
        const message = fields(d.message);
        return this.emit({
          type: 'tool_result',
          callId: message.toolCallId,
          status: message.isError === true ? 'error' : 'completed',
          result: joined(d),
          error: d.error,
        });
      }
    }
  }
  async finish() {
    if (!this.active) return 1;
    this.endReasoning();
    await this.preview;
    if (this.writeFailure) return 1;
    this.active = false;
    await this.out(
      this.json
        ? JSON.stringify({ type: 'final', sessionId: this.id, reason: this.reason ?? null, text: this.response }) +
            '\n'
        : this.response + '\n'
    );
    if (this.reason?.kind === 'completed') return 0;
    if (object(this.reason?.error))
      await this.diagnostic('dsh: ' + text(this.reason.error.code) + ': ' + text(this.reason.error.message) + '\n');
    return 1;
  }
  async fail(message: string, startup = false) {
    await this.emit({ type: 'error', message });
    if (!this.json || !startup) await this.diagnostic('dsh: ' + message + '\n');
    return 1;
  }
}
