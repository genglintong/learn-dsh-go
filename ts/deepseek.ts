import { Failure } from './errors.js';
import type { Message, Model } from './runtime.js';
import type { ToolCall, ToolDefinition } from './tools.js';

export class DeepSeek implements Model {
  private readonly endpoint: string;

  constructor(base: string, private readonly model: string, private readonly key: string,
    private readonly provider: 'deepseek' | 'chat-completions' = 'deepseek') {
    if (!base && provider === 'chat-completions') throw new Failure('invalid_config');
    let url: URL;
    try {
      url = new URL(base || 'https://api.deepseek.com');
    } catch {
      throw new Failure('invalid_config');
    }
    const local = ['127.0.0.1', 'localhost', '[::1]'].includes(url.hostname);
    if ((url.protocol !== 'https:' && !(url.protocol === 'http:' && local)) ||
        url.username || url.password || base.includes('?') || base.includes('#') || !model.trim() || !key.trim()) {
      throw new Failure('invalid_config');
    }
    this.endpoint = url.toString().replace(/\/+$/, '') + '/chat/completions';
  }

  async complete(messages: readonly Message[], tools: readonly ToolDefinition[], signal?: AbortSignal): Promise<Message> {
    let response: Response;
    const timeout = AbortSignal.timeout(20_000);
    try {
      response = await fetch(this.endpoint, {
        method: 'POST', redirect: 'manual', signal: signal ? AbortSignal.any([signal, timeout]) : timeout,
        headers: { Authorization: 'Bearer ' + this.key, 'Content-Type': 'application/json', Accept: 'text/event-stream' },
        body: JSON.stringify({
          model: this.model,
          messages: messages.map(({ is_error: _isError, assistant_blocks: _nativeBlocks,
            assistant_replay_model: _nativeModel, sdk_context: _sdkContext, user_text_blocks: _userBlocks,
            user_content_blocks: _userContent, tool_content_blocks: _toolContent, ...message }) => message),
          ...(tools.length ? { tools } : {}),
          stream: true, ...(this.provider === 'deepseek' ? { thinking: { type: 'disabled' } } : {}),
        }),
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
      throw new Failure('provider_stream');
    }
  }
}

async function* frames(body: ReadableStream<Uint8Array>): AsyncGenerator<string> {
  const reader = body.getReader();
  const decoder = new TextDecoder('utf-8', { fatal: true });
  let pending = '';
  let size = 0;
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
        const rawLine = pending.slice(0, newline);
        if (Buffer.byteLength(rawLine) >= 1024 * 1024) throw new Failure('provider_stream');
        const line = rawLine.replace(/\r$/, '');
        pending = pending.slice(newline + 1);
        if (!line && data.length) {
          yield data.join('\n');
          data = [];
        } else if (line === 'data' || line.startsWith('data:')) {
          data.push(line.slice(5).replace(/^ /, ''));
        }
      }
      if (Buffer.byteLength(pending) >= 1024 * 1024) throw new Failure('provider_stream');
    }
  } finally {
    await reader.cancel().catch(() => {});
    reader.releaseLock();
  }
}

type Fragment = { index: number; id?: string; type?: string; function?: { name?: string; arguments?: string } };
type Frame = { error?: unknown; choices?: {
  index: number;
  finish_reason?: string | null;
  delta?: { content?: string | null; tool_calls?: Fragment[] };
}[] };

async function readAssistant(body: ReadableStream<Uint8Array>): Promise<Message> {
  const parts: string[] = [];
  const calls = new Map<number, ToolCall>();
  let sawChoice = false;
  for await (const frame of frames(body)) {
    if (frame === '[DONE]') {
      if (!sawChoice) break;
      const ordered = [...calls.entries()].sort(([a], [b]) => a - b).map(([, call]) => call);
      return { role: 'assistant', content: parts.join(''), ...(ordered.length ? { tool_calls: ordered } : {}) };
    }
    const chunk = JSON.parse(frame) as Frame | null;
    if (chunk?.error != null ||
        (chunk?.choices != null && !Array.isArray(chunk.choices))) break;
    for (const choice of chunk?.choices ?? []) {
      if (choice == null) continue;
      if (typeof choice !== 'object' || Array.isArray(choice) ||
          (choice.index != null && !Number.isInteger(choice.index)) ||
          (choice.delta != null && (typeof choice.delta !== 'object' || Array.isArray(choice.delta))) ||
          (choice.delta?.tool_calls != null && !Array.isArray(choice.delta.tool_calls))) {
        throw new Failure('provider_stream');
      }
      if (choice.index !== 0) continue;
      if (choice.finish_reason && !['stop', 'tool_calls'].includes(choice.finish_reason)) throw new Failure('provider_stream');
      sawChoice = true;
      const text = choice.delta?.content;
      if (text !== undefined && text !== null) {
        if (typeof text !== 'string') throw new Failure('provider_stream');
        parts.push(text);
      }
      for (const fragment of choice.delta?.tool_calls ?? []) {
        const { index, id, type, function: fields } = fragment;
        if (!Number.isInteger(index) || index < 0 || index >= 128 ||
            (id != null && typeof id !== 'string') ||
            (type != null && type !== '' && type !== 'function') ||
            (fields != null && (typeof fields !== 'object' || Array.isArray(fields))) ||
            (fields?.name != null && typeof fields.name !== 'string') ||
            (fields?.arguments != null && typeof fields.arguments !== 'string')) throw new Failure('provider_stream');
        const prior = calls.get(index);
        const call = {
          id: (prior?.id ?? '') + (id ?? ''),
          type: type || prior?.type || '',
          function: {
            name: (prior?.function.name ?? '') + (fields?.name ?? ''),
            arguments: (prior?.function.arguments ?? '') + (fields?.arguments ?? ''),
          },
        };
        calls.set(index, call as ToolCall); // The runtime validates the assembled call as a whole.
      }
    }
  }
  throw new Failure('provider_stream');
}
