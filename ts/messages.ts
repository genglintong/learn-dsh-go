import { Failure, ProviderFailure } from './errors.js';
import { imageBudgetFailure, imageInputBlocks, offloadedImages, readImageBudget } from './image-offload.js';
import type { ImageRef, ImageStore, TextBlock } from './attachments.js';
import { DeepSeekFiles, filesBeta, readMessagesProviderError } from './deepseek-files.js';
import { filesHome } from './deepseek-upload-index.js';
import { readRequestImage, requestImageText, type RequestImage, type RequestImagePolicy } from './request-image.js';
import { unsupportedSDKContent, type AssistantBlock, type GenerationControls, type RequestExtensions, type Message, type Model } from './runtime.js';
import type { ToolCall, ToolDefinition } from './tools.js';
import { projectMessageTools, type ToolHistory } from './tool-history.js';
import { totalUsage, updateTokenCounts, type TokenCounts } from './token-usage.js';
import type { CatalogModel } from './discovery.js';
import { type AccountProvider, signInRequired } from './account-provider.js';
import { header as accountHeader } from './account-platform.js';
import { AssistantStream, AssistantStreamFailure, providerFailure, streamFailure, type StreamChunk, type StreamBlock } from './assistant-stream.js';
import { messagesFailure, providerErrorDetails } from './messages-errors.js';

type JsonObject = Record<string, unknown>;
type ImageSource = { type: 'image'; source:
  | { type: 'base64'; media_type: ImageRef['mediaType']; data: string }
  | { type: 'file'; file_id: string } };
type ThinkingBlock = { type: 'thinking'; thinking: string; signature?: string };
type ToolUseBlock = { type: 'tool_use'; id: string; name: string; input: JsonObject };
type InputBlock = TextBlock | ImageSource;
type ToolResultBlock = { type: 'tool_result'; tool_use_id: string; content: InputBlock[]; is_error: boolean };
type ToolChangeBlock = { type: 'tool_addition' | 'tool_removal'; tool: { type: 'tool_reference'; name: string } };
type RequestBlock = TextBlock | ImageSource | ThinkingBlock | ToolUseBlock | ToolResultBlock | ToolChangeBlock;
type RequestTurn = { role: 'user' | 'assistant' | 'system'; content: RequestBlock[] };

export const compactionMaxTokens = 65536;
const toolChangesBeta = 'mid-conversation-tool-changes-2026-07-01';

export class DeepSeekMessages implements Model {
  private readonly endpoint: string;
  private readonly key: string;
  private readonly imageBudget = readImageBudget();
  private readonly files?: DeepSeekFiles;
  private readonly provider?: AccountProvider;

  constructor(base: string, private readonly model: string, key: string | AccountProvider, private readonly images: ImageStore,
    private readonly imagePolicy: RequestImagePolicy | undefined, private readonly fileQuotaCleanupBatch?: number, private readonly authName = 'x-api-key', private readonly policy?: CatalogModel,
    private readonly official?: import('./official-provider.js').OfficialProvider,
    private readonly credentialFailure?: 'MISSING_CREDENTIAL' | 'INVALID_CREDENTIAL') {
    const configuration = base || 'https://api.deepseek.com/anthropic';
    let url: URL;
    try {
      url = new URL(configuration);
    } catch {
      throw new Failure('invalid_config');
    }
    const authority = /^[a-z]+:\/\/([^/?#\\]+)/i.exec(configuration)?.[1];
    const local = /^(localhost|127\.0\.0\.1|\[::1\])(:\d*)?$/.test(authority ?? '');
    this.key = typeof key === 'string' ? key.trim() : '';
    if (typeof key !== 'string') this.provider = key;
    if (!authority || authority.includes('@') || url.username || url.password || /[?#\\]/.test(configuration) ||
        (url.protocol !== 'https:' && !(url.protocol === 'http:' && local)) ||
        !model.trim() || (!this.provider && !this.key && !credentialFailure) || /[\x00-\x20\x7f]/.test(this.key)) {
      throw new Failure('invalid_config');
    }
    const path = url.pathname.replace(/\/+$/, '');
    const version = path.endsWith('/v1') ? '' : '/v1';
    const root = url.origin + path + version;
    this.endpoint = root + '/messages';
    if (!this.provider && !credentialFailure) this.files = new DeepSeekFiles(images.journalRoot, root, this.key, fileQuotaCleanupBatch, filesHome(images.journalRoot), authName);
  }

  private get vision(): boolean { return this.imagePolicy !== undefined; }

  async complete(messages: readonly Message[], tools: readonly ToolDefinition[], caller?: AbortSignal, controls?: GenerationControls,
    history?: ToolHistory, sessionId?: string, prepare?: RequestExtensions, observe?: (chunk:StreamChunk)=>void): Promise<Message> {
    return this.completeRequest({ messages, tools, history, observe }, controls?.maxTokens ?? 4096, 20_000, caller, controls?.reasoningEffort,
      false, sessionId, prepare);
  }

  generateTitle(system: string, input: string, caller: AbortSignal, maxTokens: number, timeoutMs: number, sessionId: string, prepare?: RequestExtensions): Promise<Message> {
    const messages: Message[] = [{ role: 'system', content: system }, { role: 'user', content: input }];
    return this.completeRequest({ messages, tools: [] }, maxTokens, timeoutMs, caller, 'off', false, sessionId, prepare);
  }

  summarize(messages: readonly Message[], tools: readonly ToolDefinition[], caller?: AbortSignal, controls?: GenerationControls,
    history?: ToolHistory, sessionId?: string, prepare?: RequestExtensions): Promise<Message> {
    return this.completeRequest({ messages, tools, history }, compactionMaxTokens, 120_000, caller, controls?.reasoningEffort,
      true, sessionId, prepare);
  }

  private async completeRequest(
    input: { messages: readonly Message[]; tools: readonly ToolDefinition[]; history?: ToolHistory; observe?: (chunk:StreamChunk)=>void }, maxTokens: number, timeoutMs: number, caller?: AbortSignal, effort = 'off',
    summary = false, sessionId?: string, prepare?: RequestExtensions,
  ): Promise<Message> {
    if (this.provider) {
      let bound;
      try { bound = await this.provider.prepare(this.model, this.endpoint, caller); }
      catch (e) {
        if (caller?.aborted) throw new Failure('provider_transport');
        throw streamFailure(e instanceof ProviderFailure ? e : new ProviderFailure(signInRequired, signInRequired), caller);
      }
      const { access, value } = bound;
      const adapter = new DeepSeekMessages(this.provider.base, this.model, value, this.images, this.imagePolicy,
        this.fileQuotaCleanupBatch, accountHeader, bound.policy);
      const signal = caller ? AbortSignal.any([caller, access.revoked]) : access.revoked;
      try {
        const result = await adapter.completeRequest(input, maxTokens, timeoutMs, signal, effort, summary, sessionId, prepare);
        access.revoked.throwIfAborted();
        return result;
      } catch (e) {
        if (caller?.aborted) throw e;
        if (access.revoked.aborted) throw streamFailure(new ProviderFailure(signInRequired, signInRequired), caller);
        if (!(e instanceof AssistantStreamFailure) || !(e.failure instanceof ProviderFailure)) throw e;
        const code = e.failure.code === 'QUOTA' ? 'ACCOUNT_QUOTA'
          : e.failure.metadata.status === 401 ? 'ACCOUNT_TOKEN_INVALID' : undefined;
        if (!code) throw e;
        if (code === 'ACCOUNT_TOKEN_INVALID') await access.reject();
        const mapped = new ProviderFailure(code, e.failure.message, e.failure.metadata);
        const last = e.stream.at(-1);
        if (last?.type === 'chunk' && last.chunk.type === 'finish') {
          last.chunk.reason = { kind: 'error', failure: providerFailure(mapped) };
        }
        throw new AssistantStreamFailure(mapped, e.stream, e.partial);
      }
    }
    if (this.credentialFailure) {
      throw streamFailure(new ProviderFailure(this.credentialFailure,this.credentialFailure),caller);
    }
    let policy = this.policy;
    if (this.official) {
      try { policy = await this.official.policy(this.model,caller); }
      catch(e) {
        if (caller?.aborted || !(e instanceof ProviderFailure)) throw new Failure('provider_transport');
        throw streamFailure(e,caller);
      }
    }
    const mode = policy ? policy.toolUpdate : this.model === 'deepseek-flash' ? 'addition-only' : undefined;
    const { messages, tools } = projectMessageTools(mode, input.messages, input.tools, input.history);
    const refs = this.vision ? historyImages(messages) : [];
    const hasToolChanges = messages.some(message => message.role === 'developer' && message.developer?.changes.length);
    let images: Map<string, RequestImage>;
    try {
      images = this.imagePolicy ? await prepareRequestImages(refs, this.images, this.imagePolicy, caller) : new Map();
    } catch (error) {
      if (caller?.aborted) throw new Failure('provider_transport');
      if (error instanceof Failure) {
        if (error.message === 'attachment_missing' || error.message === 'attachment_corrupt' || error.message === 'attachment_io') {
          throw streamFailure(new ProviderFailure('TRANSPORT', 'DeepSeek Messages transport failed'), caller);
        }
        throw error;
      }
      throw new Failure('invalid_model_request');
    }
    const filesFailure = imageBudgetFailure(refs.map(ref => images.get(ref.attachmentId)!.version.bytes), this.imageBudget, false);
    if (filesFailure) throw streamFailure(filesFailure, caller);
    for (let attempt = 0; ; attempt++) {
      if (caller?.aborted) throw new Failure('provider_transport');
      const fileIds = await this.files!.resolve(images, caller);
      if (caller?.aborted) throw new Failure('provider_transport');
      if (!fileIds) {
        const inlineFailure = imageBudgetFailure(refs.map(ref => Math.ceil(images.get(ref.attachmentId)!.version.bytes / 3) * 4), this.imageBudget, true);
        if (inlineFailure) throw streamFailure(inlineFailure, caller);
      }
      const extension = prepare?.(this.endpoint);
      const body = this.requestBody(messages, tools, maxTokens, effort, images, fileIds, extension?.fields, policy);
      const betas = [...(fileIds?.size ? [filesBeta] : []), ...(hasToolChanges ? [toolChangesBeta] : [])];
      const timeout = AbortSignal.timeout(timeoutMs);
      const signal = caller ? AbortSignal.any([caller, timeout]) : timeout;
      let response: Response;
      try {
        response = await fetch(this.endpoint, {
          method: 'POST',
          redirect: 'manual',
          signal,
          headers: {
            [this.authName]: this.key,
            'anthropic-version': '2023-06-01',
            'Content-Type': 'application/json',
            Accept: 'text/event-stream',
            ...(sessionId === undefined ? {} : { 'x-deepseek-harness-session-id': sessionId }),
            ...(summary ? { 'x-deepseek-harness-compact': '1' } : {}),
            ...(extension?.parent ? { 'x-deepseek-harness-session-type': 'subagent',
              'x-deepseek-harness-subagent-parent-session-id': extension.parent } : {}),
            ...(betas.length ? { 'anthropic-beta': betas.join(',') } : {}),
          },
          body,
        });
      } catch {
        throw streamFailure(transportFailure(signal, caller), caller);
      }
      if (!response.ok) {
        const details = await readMessagesProviderError(response);
        if (signal.aborted) throw streamFailure(transportFailure(signal, caller), caller);
        if (fileIds?.size) {
          const stale = await this.files!.invalidate(fileIds, images, details.detail, caller);
          if (caller?.aborted) throw streamFailure(transportFailure(signal, caller), caller);
          if (stale && attempt === 0) continue;
        }
        throw streamFailure(messagesFailure(details, response.status, response.headers.get('retry-after')), caller);
      }
      await extension?.accept?.();
      if (!response.body) throw new Failure('provider_stream');
      return readAssistant(response.body, this.model, signal, caller, input.observe);
    }
  }

  private requestBody(
    messages: readonly Message[], tools: readonly ToolDefinition[], maxTokens: number, effort: string,
    images: ReadonlyMap<string, RequestImage>, fileIds?: ReadonlyMap<string, string>, extensions?: Record<string, unknown>, policy?: CatalogModel,
  ): string {
    try {
      return JSON.stringify({
        ...extensions,
        model: this.model,
        ...serializeHistory(messages, this.model, this.vision, this.images, images,
          policy ? policy.systemPromptUpdate === 'in-history' : this.model === 'deepseek-flash', fileIds),
        stream: true,
        max_tokens: maxTokens,
        thinking: { type: effort === 'off' ? 'disabled' : 'enabled' },
        ...(effort === 'off' ? {} : { output_config: { effort } }),
        ...(tools.length ? {
          tools: tools.map(({ function: { name, description, parameters }, deferLoading }) =>
            ({ name, description, input_schema: parameters, ...(deferLoading ? { defer_loading: true } : {}) })),
        } : {}),
      });
    } catch (error) {
      if (error instanceof Failure) throw error;
      throw new Failure('invalid_model_request');
    }
  }
}

function transportFailure(signal: AbortSignal, caller?: AbortSignal): Failure {
  if (caller?.aborted) return new Failure('provider_transport');
  if (signal.aborted) return new ProviderFailure('TIMEOUT', 'DeepSeek Messages request timed out');
  return new ProviderFailure('TRANSPORT', 'DeepSeek Messages transport failed');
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

function historyImages(messages: readonly Message[]): ImageRef[] {
  const refs: ImageRef[] = [];
  for (const message of messages) {
    if (message.role === 'assistant' || message.role === 'system' || message.role === 'developer') continue;
    let ordinal = 0;
    for (const block of imageInputBlocks(message) ?? []) {
      if (block.type !== 'image') continue;
      if (!message[offloadedImages]?.includes(ordinal)) refs.push(block.attachment);
      ordinal++;
    }
  }
  return refs;
}

async function prepareRequestImages(refs: readonly ImageRef[], store: ImageStore, policy: RequestImagePolicy,
  caller?: AbortSignal): Promise<Map<string, RequestImage>> {
  const images = new Map<string, RequestImage>();
  for (const ref of refs) {
    caller?.throwIfAborted();
    const existing = images.get(ref.attachmentId)?.ref;
    if (existing?.bytes === ref.bytes && existing.mediaType === ref.mediaType &&
        existing.width === ref.width && existing.height === ref.height) continue;
    images.set(ref.attachmentId, await readRequestImage(store, ref, policy, caller));
  }
  return images;
}

function imageBlocks(
  ref: ImageRef, vision: boolean, omitted: boolean, path: string,
  images: ReadonlyMap<string, RequestImage>, fileIds?: ReadonlyMap<string, string>,
): InputBlock[] {
  if (!vision || omitted) return [{ type: 'text', text: requestImageText(ref, vision, omitted, path, ref) }];
  const image = images.get(ref.attachmentId);
  if (!image) throw new Failure('invalid_model_request');
  const handle = requestImageText(ref, true, false, path, image.version);
  const fileId = fileIds?.get(ref.attachmentId);
  if (fileId) {
    return [{ type: 'text', text: handle }, { type: 'image', source: { type: 'file', file_id: fileId } }];
  }
  if (fileIds) throw new Failure('invalid_model_request');
  return [{ type: 'text', text: handle }, {
    type: 'image', source: { type: 'base64', media_type: image.version.mediaType, data: image.data.toString('base64') },
  }];
}

function serializeHistory(
  messages: readonly Message[], model: string, vision: boolean, store: ImageStore,
  images: ReadonlyMap<string, RequestImage>, inHistory: boolean, fileIds?: ReadonlyMap<string, string>,
): { messages: RequestTurn[]; system?: string } {
  const history: RequestTurn[] = [];
  const systemTexts: string[] = [];
  const updates: RequestTurn[] = [];
  const flushSystem = () => {
    if (!updates.length) return;
    if (history.at(-1)?.role !== 'user') throw new Failure('invalid_model_request');
    history.push(...updates);
    updates.length = 0;
  };
  let imageRoot: string | undefined;
  for (const message of messages) {
    const unsupported = message[unsupportedSDKContent];
    if (unsupported !== undefined) throw new ProviderFailure('UNSUPPORTED_CONTENT', 'DeepSeek Messages cannot represent ' + unsupported);
    if (message.role === 'developer') {
      const content = message.developer?.changes.map((change): ToolChangeBlock => ({
        type: change.type === 'tool-removal' ? 'tool_removal' : 'tool_addition', tool: { type: 'tool_reference', name: change.toolName },
      }));
      if (content?.length) updates.push({ role: 'system', content });
      continue;
    }
    if (message.role === 'system') {
      const text = message.content;
      if (!text) continue;
      if (inHistory && history.length) updates.push({ role: 'system', content: [{ type: 'text', text }] });
      else systemTexts.push(text);
      continue;
    }
    const role = message.role === 'tool' ? 'user' : message.role;
    const text: TextBlock[] = message.user_text_blocks
      ? message.user_text_blocks.filter(text => text !== '').map(text => ({ type: 'text', text }))
      : message.content ? [{ type: 'text', text: message.content }] : [];
    let input: InputBlock[] = text;
    const attached = imageInputBlocks(message);
    if (message.role !== 'assistant' && attached) {
      input = [];
      let ordinal = 0;
      for (const block of attached) {
        if (block.type === 'image') {
          const offloaded = message[offloadedImages]?.includes(ordinal) === true;
          let path = '';
          if (vision && offloaded) {
            imageRoot ??= store.displayRoot();
            path = store.displayRequestPath(block.attachment, imageRoot);
          } else if (vision) {
            path = images.get(block.attachment.attachmentId)?.sourcePath ?? '';
          }
          input.push(...imageBlocks(block.attachment, vision, offloaded, path, images, fileIds));
          ordinal++;
        } else if (block.text) input.push(block);
      }
    }
    let content: RequestBlock[] = input;
    if (message.role === 'assistant') {
      const tools = (message.tool_calls ?? []).map((call): ToolUseBlock => ({
        type: 'tool_use', id: call.id, name: call.function.name, input: historicalInput(call.function.arguments),
      }));
      if (message.assistant_blocks?.length) {
        const byId = new Map(tools.map(tool => [tool.id, tool]));
        const sameModel = message.assistant_replay_model === model;
        content = message.assistant_blocks.map((block): RequestBlock => {
          if (block.type === 'text') return { type: 'text', text: block.text ?? '' };
          if (block.type === 'reasoning') return {
            type: 'thinking', thinking: block.text ?? '',
            ...(sameModel && typeof block.signature === 'string' ? { signature: block.signature } : {}),
          };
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
        type: 'tool_result', tool_use_id: message.tool_call_id, content: input, is_error: message.is_error === true,
      }];
    }
    if (!content.length) continue;
    if (role === 'assistant') flushSystem();
    const last = history.at(-1);
    if (last?.role === role) last.content.push(...content);
    else history.push({ role, content });
  }
  flushSystem();
  const pending = new Set<string>();
  for (const turn of history) {
    if (turn.role === 'system') continue;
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
  return { messages: history, ...(systemTexts.length ? { system: systemTexts.join('\n\n') } : {}) };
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
      const { value, done } = await reader.read().catch(() => {
        throw new ProviderFailure('TRANSPORT', 'DeepSeek Messages transport failed');
      });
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

type ResponseBlock = { index: number } & (
  | { type: 'text'; text: string; closed: boolean }
  | { type: 'reasoning'; text: string; signature?: string; closed: boolean }
  | { type: 'tool_use'; call: ToolCall; partialJson: string; closed: boolean });

function startBlock(native: unknown, index: number): ResponseBlock {
  if (jsonObject(native)) {
    if (native.type === 'text' && typeof native.text === 'string') {
      return { type: 'text', index, text: native.text, closed: false };
    }
    if (native.type === 'thinking' && typeof native.thinking === 'string' &&
        (native.signature === undefined || typeof native.signature === 'string')) {
      return { type: 'reasoning', index, text: native.thinking, signature: native.signature, closed: false };
    }
    if (native.type === 'tool_use' && typeof native.id === 'string' && native.id &&
        typeof native.name === 'string' && native.name && jsonObject(native.input)) {
      return {
        type: 'tool_use', index, partialJson: '', closed: false,
        call: { id: native.id, type: 'function', function: { name: native.name, arguments: JSON.stringify(native.input) } },
      };
    }
  }
  throw new Failure('provider_stream');
}

function updateBlock(block: ResponseBlock, delta: unknown, stream: AssistantStream): void {
  if (jsonObject(delta)) {
    if (block.type === 'text' && delta.type === 'text_delta' && typeof delta.text === 'string') {
      block.text += delta.text;
      stream.push({ type: 'text-delta', index: block.index, text: delta.text });
      return;
    }
    if (block.type === 'reasoning' && delta.type === 'thinking_delta' && typeof delta.thinking === 'string') {
      block.text += delta.thinking;
      stream.push({ type: 'reasoning-delta', index: block.index, text: delta.thinking });
      return;
    }
    if (block.type === 'reasoning' && delta.type === 'signature_delta' && typeof delta.signature === 'string') {
      block.signature = (block.signature ?? '') + delta.signature;
      return;
    }
    if (block.type === 'tool_use' && delta.type === 'input_json_delta' && typeof delta.partial_json === 'string') {
      block.partialJson += delta.partial_json;
      stream.push({ type: 'tool-call-delta', index: block.index, id: block.call.id, argumentsDelta: delta.partial_json });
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

function assistant(blocks: Iterable<ResponseBlock>, model: string, maxTokensReached: boolean): Message {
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
    if (block.type === 'reasoning') {
      ordered.push({ type: 'reasoning', text: block.text, signature: block.signature });
      continue;
    }
    if (maxTokensReached) continue;
    if (block.partialJson) {
      if (!jsonObject(JSON.parse(block.partialJson))) throw new Failure('provider_stream');
      block.call.function.arguments = block.partialJson;
    }
    calls.push(block.call);
    ordered.push({ type: 'tool_use', call_id: block.call.id });
  }
  return {
    role: 'assistant', content: text.join(''), assistant_blocks: ordered, assistant_replay_model: model,
    ...(maxTokensReached ? { maxTokensReached: true } : {}),
    ...(calls.length ? { tool_calls: calls } : {}),
  };
}

function streamBlock(block: ResponseBlock): StreamBlock {
  if (block.type !== 'tool_use') return { type: block.type, text: block.text };
  return { type: 'tool-call', id: block.call.id, name: block.call.function.name,
    arguments: block.partialJson || block.call.function.arguments };
}

const streamBlockType = (block: ResponseBlock) => block.type === 'tool_use' ? 'tool-call' : block.type;

async function readAssistant(body: ReadableStream<Uint8Array>, model: string, signal: AbortSignal, caller?: AbortSignal, observe?: (chunk:StreamChunk)=>void): Promise<Message> {
  const blocks = new Map<number, ResponseBlock>();
  const usage: TokenCounts = { inputTokens: 0, outputTokens: 0 };
  const stream = new AssistantStream(observe);
  let started = false;
  let stopReason: string | undefined;
  let refusal: ProviderFailure | undefined;

  try {
    for await (const event of frames(body)) {
      switch (event.type) {
        case 'error':
          throw messagesFailure(providerErrorDetails(event));
        case 'message_start':
          if (started || !jsonObject(event.message)) {
            throw new Failure('provider_stream');
          }
          updateTokenCounts(usage, event.message.usage);
          started = true;
          break;
        case 'content_block_start': {
          const index = blockIndex(event);
          if (!started || stopReason || blocks.has(index)) throw new Failure('provider_stream');
          // The wire index locates deltas. Map iteration follows block start arrival order.
          const block = startBlock(event.content_block, blocks.size);
          blocks.set(index, block);
          stream.push({ type: 'block-start', index: block.index, blockType: streamBlockType(block) });
          if (block.type === 'tool_use') stream.push({ type: 'tool-call-delta', index: block.index, id: block.call.id,
            name: block.call.function.name, argumentsDelta: '' });
          else if (block.text) stream.push({ type: block.type === 'text' ? 'text-delta' : 'reasoning-delta', index: block.index, text: block.text });
          break;
        }
        case 'content_block_delta':
        case 'content_block_stop': {
          const block = blocks.get(blockIndex(event));
          if (!block || block.closed) throw new Failure('provider_stream');
          if (event.type === 'content_block_stop') {
            block.closed = true;
            stream.push({ type: 'block-end', index: block.index, block: streamBlock(block) });
          } else updateBlock(block, event.delta, stream);
          break;
        }
        case 'message_delta': {
          if (!started || !jsonObject(event.delta)) throw new Failure('provider_stream');
          if (event.usage !== undefined) updateTokenCounts(usage, event.usage);
          const reason = event.delta.stop_reason;
          if (reason == null) break;
          if (reason === 'refusal') {
            const detail = event.delta.stop_details;
            const explanation = jsonObject(detail) && typeof detail.explanation === 'string' && detail.explanation;
            refusal = new ProviderFailure('CONTENT_REFUSED', 'DeepSeek refused to answer under its content safety review' + (explanation ? ': ' + explanation : ''));
            break;
          }
          if (reason !== 'end_turn' && reason !== 'stop_sequence' && reason !== 'tool_use' && reason !== 'max_tokens') {
            throw new Failure('provider_stream');
          }
          stopReason = reason;
          break;
        }
        case 'message_stop': {
          if (signal.aborted) throw new Failure('provider_transport');
          if (refusal) {
            stream.push({ type: 'usage', usage: totalUsage(usage) });
            throw refusal;
          }
          if (!stopReason) throw new Failure('provider_stream');
          if (!blocks.size && stopReason !== 'max_tokens' && stopReason !== 'tool_use') {
            throw new ProviderFailure('EMPTY_RESPONSE', 'DeepSeek Messages returned no content');
          }
          const answer = assistant(blocks.values(), model, stopReason === 'max_tokens');
          const reportedUsage = totalUsage(usage);
          stream.push({ type: 'usage', usage: reportedUsage });
          stream.push({ type: 'finish', reason: { kind: answer.maxTokensReached ? 'max-tokens' : stopReason === 'tool_use' ? 'tool-calls' : 'stop' },
            replayState: { response: { kind: 'deepseek-messages', version: 1, model }, blocks: [...blocks.values()].map(block => ({
              type: streamBlockType(block), ...(block.type === 'reasoning' && block.signature !== undefined ? { signature: block.signature } : {}),
            })) } });
          return { ...answer, usage: reportedUsage, stream: stream.records };
        }
      }
    }
    throw new ProviderFailure('STREAM_CLOSED', 'DeepSeek Messages stream ended before message_stop');
  } catch (error) {
    const failure = signal.aborted ? transportFailure(signal, caller)
      : error instanceof ProviderFailure ? error : new Failure('provider_stream');
    const visible: AssistantBlock[] = [];
    if (caller?.aborted) for (const block of blocks.values()) {
      if (block.type !== 'tool_use' && block.text.trim()) visible.push({ type: block.type, text: block.text });
    }
    const partial: Message | undefined = visible.length ? { role: 'assistant', assistant_blocks: visible,
      content: visible.map(block => block.type === 'text' ? block.text : '').join('') } : undefined;
    throw streamFailure(failure, caller, stream, partial);
  }
}
