import { Failure } from './errors.js';
import type { AssistantBlock, Message, Model } from './runtime.js';
import type { ToolCall, ToolDefinition } from './tools.js';

type JsonObject = Record<string, unknown>;
type TextBlock = { type: 'text'; text: string };
type ToolUseBlock = { type: 'tool_use'; id: string; name: string; input: JsonObject };
type ToolResultBlock = { type: 'tool_result'; tool_use_id: string; content: TextBlock[]; is_error?: true };
type RequestBlock = TextBlock | ToolUseBlock | ToolResultBlock;
type RequestTurn = { role: 'user' | 'assistant'; content: RequestBlock[] };

export class DeepSeekMessages implements Model {
  private readonly endpoint: string;
  private readonly key: string;

  constructor(base: string, private readonly model: string, key: string) {
    const configuration = base || 'https://api.deepseek.com/anthropic';
    let url: URL;
    try {
      url = new URL(configuration);
    } catch {
      throw new Failure('invalid_config');
    }
    const authority = /^[a-z]+:\/\/([^/?#\\]+)/i.exec(configuration)?.[1];
    const local = /^(localhost|127\.0\.0\.1|\[::1\])(:\d*)?$/.test(authority ?? '');
    this.key = key.trim();
    if (!authority || authority.includes('@') || url.username || url.password || /[?#\\]/.test(configuration) ||
        (url.protocol !== 'https:' && !(url.protocol === 'http:' && local)) ||
        !model.trim() || !this.key || /[\x00-\x20\x7f]/.test(this.key)) {
      throw new Failure('invalid_config');
    }
    const path = url.pathname.replace(/\/+$/, '');
    const version = path.endsWith('/v1') ? '' : '/v1';
    this.endpoint = url.origin + path + version + '/messages';
  }

  async complete(messages: readonly Message[], tools: readonly ToolDefinition[], caller?: AbortSignal): Promise<Message> {
    let body: string;
    try {
      body = JSON.stringify({
        model: this.model,
        messages: serializeHistory(messages),
        stream: true,
        max_tokens: 4096,
        thinking: { type: 'disabled' },
        ...(tools.length ? {
          tools: tools.map(({ function: { name, description, parameters } }) =>
            ({ name, description, input_schema: parameters })),
        } : {}),
      });
    } catch {
      throw new Failure('invalid_model_request');
    }
    const timeout = AbortSignal.timeout(20_000);
    const signal = caller ? AbortSignal.any([caller, timeout]) : timeout;
    let response: Response;
    try {
      response = await fetch(this.endpoint, {
        method: 'POST',
        redirect: 'manual',
        signal,
        headers: {
          'x-api-key': this.key,
          'anthropic-version': '2023-06-01',
          'Content-Type': 'application/json',
          Accept: 'text/event-stream',
        },
        body,
      });
    } catch {
      throw new Failure('provider_transport');
    }
    if (!response.ok) {
      await response.body?.cancel().catch(() => {});
      throw new Failure('provider_http');
    }
    if (!response.body) throw new Failure('provider_stream');
    try {
      return await readAssistant(response.body);
    } catch {
      throw new Failure(signal.aborted ? 'provider_transport' : 'provider_stream');
    }
  }
}

function jsonObject(value: unknown): value is JsonObject {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function historicalInput(raw: string): JsonObject {
  try {
    const input: unknown = JSON.parse(raw);
    if (jsonObject(input)) return input;
  } catch {
    // Chat Completions history can contain arguments rejected by the tool.
  }
  return {};
}

function serializeHistory(messages: readonly Message[]): RequestTurn[] {
  const history: RequestTurn[] = [];
  for (const message of messages) {
    const role = message.role === 'tool' ? 'user' : message.role;
    const text: TextBlock[] = message.content ? [{ type: 'text', text: message.content }] : [];
    let content: RequestBlock[] = text;
    if (message.role === 'assistant') {
      const tools = (message.tool_calls ?? []).map((call): ToolUseBlock => ({
        type: 'tool_use', id: call.id, name: call.function.name, input: historicalInput(call.function.arguments),
      }));
      if (message.assistant_blocks?.length) {
        const byId = new Map(tools.map(tool => [tool.id, tool]));
        content = message.assistant_blocks.map(block => {
          if (block.type === 'text') return { type: 'text', text: block.text ?? '' };
          const tool = block.type === 'tool_use' ? byId.get(block.call_id) : undefined;
          if (!tool) throw new Failure('invalid_model_request');
          byId.delete(tool.id);
          return tool;
        });
        if (byId.size) throw new Failure('invalid_model_request');
      } else content = [...text, ...tools];
    } else if (message.role === 'tool') {
      if (!message.tool_call_id) throw new Failure('invalid_model_request');
      content = [{
        type: 'tool_result', tool_use_id: message.tool_call_id, content: text,
        ...(message.is_error === true ? { is_error: true } : {}),
      }];
    }
    if (!content.length) continue;
    const last = history.at(-1);
    if (last?.role === role) last.content.push(...content);
    else history.push({ role, content });
  }
  const pending = new Set<string>();
  for (const turn of history) {
    if (turn.role === 'assistant') {
      for (const block of turn.content) {
        if (block.type !== 'tool_use') continue;
        if (!block.id || !block.name || pending.has(block.id)) throw new Failure('invalid_model_request');
        pending.add(block.id);
      }
      continue;
    }
    const results: ToolResultBlock[] = [];
    const other: RequestBlock[] = [];
    for (const block of turn.content) {
      if (block.type === 'tool_result') {
        if (!pending.delete(block.tool_use_id)) throw new Failure('invalid_model_request');
        results.push(block);
      } else {
        other.push(block);
      }
    }
    if (pending.size) throw new Failure('invalid_model_request');
    turn.content = [...results, ...other];
  }
  if (pending.size) throw new Failure('invalid_model_request');
  return history;
}

async function* frames(body: ReadableStream<Uint8Array>): AsyncGenerator<JsonObject> {
  const reader = body.getReader();
  const decoder = new TextDecoder('utf-8', { fatal: true });
  let pending = '';
  let size = 0;
  let eventName = '';
  let data: string[] = [];

  try {
    for (;;) {
      const { value, done } = await reader.read();
      if (done) break;
      size += value.byteLength;
      if (size > 8 * 1024 * 1024) throw new Failure('provider_stream');
      pending += decoder.decode(value, { stream: true });
      let newline: number;
      while ((newline = pending.indexOf('\n')) >= 0) {
        const raw = pending.slice(0, newline);
        pending = pending.slice(newline + 1);
        if (Buffer.byteLength(raw) >= 1024 * 1024) throw new Failure('provider_stream');
        const line = raw.replace(/\r$/, '');
        if (!line) {
          if (data.length) {
            const event: unknown = JSON.parse(data.join('\n'));
            if (!jsonObject(event) || typeof event.type !== 'string' || !event.type ||
                (eventName && eventName !== event.type)) throw new Failure('provider_stream');
            yield event;
          }
          eventName = '';
          data = [];
        } else {
          const colon = line.indexOf(':');
          const field = colon < 0 ? line : line.slice(0, colon);
          const content = colon < 0 ? '' : line.slice(colon + 1).replace(/^ /, '');
          if (field === 'event') eventName = content;
          if (field === 'data') data.push(content);
        }
      }
      if (Buffer.byteLength(pending) >= 1024 * 1024) throw new Failure('provider_stream');
    }
  } finally {
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}

type ResponseBlock =
  | { type: 'text'; text: string; closed: boolean }
  | { type: 'tool_use'; call: ToolCall; partialJson: string; closed: boolean };

function startBlock(native: unknown): ResponseBlock {
  if (jsonObject(native)) {
    if (native.type === 'text' && typeof native.text === 'string') {
      return { type: 'text', text: native.text, closed: false };
    }
    if (native.type === 'tool_use' && typeof native.id === 'string' && native.id &&
        typeof native.name === 'string' && native.name && jsonObject(native.input)) {
      return {
        type: 'tool_use', partialJson: '', closed: false,
        call: { id: native.id, type: 'function', function: { name: native.name, arguments: JSON.stringify(native.input) } },
      };
    }
  }
  throw new Failure('provider_stream');
}

function updateBlock(block: ResponseBlock, delta: unknown): void {
  if (jsonObject(delta)) {
    if (block.type === 'text' && delta.type === 'text_delta' && typeof delta.text === 'string') {
      block.text += delta.text;
      return;
    }
    if (block.type === 'tool_use' && delta.type === 'input_json_delta' && typeof delta.partial_json === 'string') {
      block.partialJson += delta.partial_json;
      return;
    }
  }
  throw new Failure('provider_stream');
}

function blockIndex(event: JsonObject): number {
  const index = event.index;
  if (typeof index !== 'number' || !Number.isSafeInteger(index) || index < 0) throw new Failure('provider_stream');
  return index;
}

function assistant(blocks: Iterable<ResponseBlock>): Message {
  const text: string[] = [];
  const calls: ToolCall[] = [];
  const ordered: AssistantBlock[] = [];
  for (const block of blocks) {
    if (!block.closed) throw new Failure('provider_stream');
    if (block.type === 'text') {
      text.push(block.text);
      ordered.push({ type: 'text', text: block.text });
      continue;
    }
    if (block.partialJson) {
      if (!jsonObject(JSON.parse(block.partialJson))) throw new Failure('provider_stream');
      block.call.function.arguments = block.partialJson;
    }
    calls.push(block.call);
    ordered.push({ type: 'tool_use', call_id: block.call.id });
  }
  return { role: 'assistant', content: text.join(''), assistant_blocks: ordered, ...(calls.length ? { tool_calls: calls } : {}) };
}

async function readAssistant(body: ReadableStream<Uint8Array>): Promise<Message> {
  const blocks = new Map<number, ResponseBlock>();
  let started = false;
  let stopReason: string | undefined;

  for await (const event of frames(body)) {
    switch (event.type) {
      case 'error':
        throw new Failure('provider_stream');
      case 'message_start':
        if (started || !jsonObject(event.message) || !jsonObject(event.message.usage)) {
          throw new Failure('provider_stream');
        }
        started = true;
        break;
      case 'content_block_start': {
        const index = blockIndex(event);
        if (!started || stopReason || blocks.has(index)) throw new Failure('provider_stream');
        // The wire index locates deltas. Map iteration follows block start arrival order.
        blocks.set(index, startBlock(event.content_block));
        break;
      }
      case 'content_block_delta':
      case 'content_block_stop': {
        const block = blocks.get(blockIndex(event));
        if (!block || block.closed) throw new Failure('provider_stream');
        if (event.type === 'content_block_stop') block.closed = true;
        else updateBlock(block, event.delta);
        break;
      }
      case 'message_delta': {
        if (!started || !jsonObject(event.delta)) throw new Failure('provider_stream');
        const reason = event.delta.stop_reason;
        if (reason == null || reason === '') break;
        if (reason !== 'end_turn' && reason !== 'stop_sequence' && reason !== 'tool_use') {
          throw new Failure('provider_stream');
        }
        stopReason = reason;
        break;
      }
      case 'message_stop':
        if (!stopReason || !blocks.size) throw new Failure('provider_stream');
        return assistant(blocks.values());
    }
  }
  throw new Failure('provider_stream');
}
