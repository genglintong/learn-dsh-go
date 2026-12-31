import { Failure } from './errors.js';
import { promptText, readUserContent, type UserContentBlock } from './attachments.js';
import type { AssistantBlock, Message } from './runtime.js';
import { object, type Fields } from './sdk-timeline.js';
import { validateStoredUsage } from './token-usage.js';
import type { ToolCall } from './tools.js';

type TextBlock = { type: 'text'; text: string };
type ReasoningBlock = { type: 'reasoning'; text: string };
type ToolCallBlock = { type: 'tool-call'; id: string; name: string; arguments: string };
type SDKAssistantBlock = TextBlock | ReasoningBlock | ToolCallBlock;
export type StepBoundary = { turn: number; step: number };
export type PendingCall = { call: ToolCall; started?: number; settled?: boolean };
export type ToolMessage = Message & { role: 'tool'; tool_call_id: string };
export type ToolError = { name: string; code: string; reason?: string };

const notStarted: ToolError = { name: 'ToolNotStartedError', code: 'TOOL_NOT_STARTED' };
const outcomeUnknown: ToolError = { name: 'ToolOutcomeUnknownError', code: 'TOOL_OUTCOME_UNKNOWN' };

export function writeAssistantBlocks(message: Message): SDKAssistantBlock[] {
  const calls = (message.tool_calls ?? []).map(({ id, function: { name, arguments: args } }): ToolCallBlock => (
    { type: 'tool-call', id, name, arguments: args }
  ));
  if (message.assistant_blocks) {
    const byID = new Map(calls.map(block => [block.id, block]));
    return message.assistant_blocks.map(block => {
      if (block.type === 'text') return block;
      if (block.type === 'reasoning') return { type: 'reasoning', text: block.text };
      const call = byID.get(block.call_id);
      if (!call) throw new Failure('session_corrupt');
      return call;
    });
  }
  if (message.content || calls.length === 0) return [{ type: 'text', text: message.content }, ...calls];
  return calls;
}

export function writeAssistantReplay(message: Message, content: readonly SDKAssistantBlock[]): Fields | undefined {
  if (message.assistant_replay_model === undefined) return undefined;
  return {
    response: { kind: 'deepseek-messages', version: 1, model: message.assistant_replay_model },
    blocks: content.map(({ type }, index) => {
      const block = message.assistant_blocks?.[index];
      return block?.type === 'reasoning' && block.signature !== undefined ? { type, signature: block.signature } : { type };
    }),
  };
}

function readAssistantReplay(source: unknown, content: readonly unknown[]) {
  if (!object(source) || source.kind !== 'model' || typeof source.model !== 'string' || !source.model ||
      !object(source.replayState)) return undefined;
  const { response, blocks } = source.replayState;
  if (!object(response) || response.kind !== 'deepseek-messages' || response.version !== 1 ||
      response.model !== source.model || !Array.isArray(blocks) || blocks.length !== content.length) return undefined;
  const valid = (value: unknown, index: number): value is Fields => {
    const block = content[index];
    return object(value) && object(block) && value.type === block.type &&
      (value.type === 'text' || value.type === 'reasoning' || value.type === 'tool-call') &&
      (value.signature === undefined || (value.type === 'reasoning' && typeof value.signature === 'string'));
  };
  if (!blocks.every(valid)) return undefined;
  return { model: source.model, blocks };
}

export function readSDKAssistant(data: Fields): Message {
  validateStoredUsage(data.usage);
  const { message } = data;
  if (!object(message) || message.role !== 'assistant' || !Array.isArray(message.content) || !Array.isArray(data.stream) ||
      (data.interrupted !== undefined && (data.interrupted !== true || message.content.some(block => object(block) && block.type === 'tool-call')))) {
    throw new Failure('session_corrupt');
  }
  let content = '';
  const blocks: AssistantBlock[] = [];
  const calls: ToolCall[] = [];
  const ids = new Set<string>();
  const replay = readAssistantReplay(message.source, message.content);
  for (const [index, block] of (message.content as unknown[]).entries()) {
    if (!object(block)) throw new Failure('session_corrupt');
    if (block.type === 'text' && typeof block.text === 'string') {
      content += block.text;
      blocks.push({ type: 'text', text: block.text });
    } else if (block.type === 'reasoning' && typeof block.text === 'string') {
      const signature = replay?.blocks[index].signature;
      blocks.push({ type: 'reasoning', text: block.text, ...(typeof signature === 'string' ? { signature } : {}) });
    } else if (block.type === 'tool-call' && typeof block.id === 'string' && block.id && !ids.has(block.id) &&
        typeof block.name === 'string' && block.name && typeof block.arguments === 'string') {
      ids.add(block.id);
      calls.push({ id: block.id, type: 'function', function: { name: block.name, arguments: block.arguments } });
      blocks.push({ type: 'tool_use', call_id: block.id });
    } else throw new Failure('session_corrupt');
  }
  return {
    role: 'assistant', content, assistant_blocks: blocks, tool_calls: calls,
    ...(replay ? { assistant_replay_model: replay.model } : {}),
  };
}

export const stepTools = (message: Message): PendingCall[] => (message.tool_calls ?? []).map(call => ({ call }));

export function pendingCall(tools: PendingCall[], id: unknown): PendingCall {
  const call = tools.find(tool => tool.call.id === id && !tool.settled);
  if (!call) throw new Failure('session_corrupt');
  return call;
}

export function toolResult(at: StepBoundary, id: string, message: ToolMessage, error?: ToolError, path?: string): Fields {
  const callId = message.tool_call_id;
  return { ...at, message: {
    id, role: 'tool', content: message.tool_content_blocks ?? [{ type: 'text', text: message.content }], toolCallId: callId,
    isError: message.is_error === true, source: { kind: 'tool', callId },
  }, error, ...(path ? { meta: { path } } : {}) };
}

export function readSDKToolResult(data: Fields): ToolMessage {
  const { message, error } = data;
  if (!object(message) || message.role !== 'tool' || typeof message.toolCallId !== 'string' || !message.toolCallId ||
      !object(message.source) || message.source.kind !== 'tool' || message.source.callId !== message.toolCallId ||
      !Array.isArray(message.content) || !message.content.length ||
      (message.isError != null && typeof message.isError !== 'boolean') ||
      (error != null && (message.isError !== true || !object(error) ||
        (error.name != null && typeof error.name !== 'string') || (error.code != null && typeof error.code !== 'string')))) {
    throw new Failure('session_corrupt');
  }
  const blocks: UserContentBlock[] = message.content.map(value => {
    const block = readUserContent(value);
    if (!block) throw new Failure('session_corrupt');
    return block;
  });
  const image = blocks.some(block => block.type === 'image');
  if ((image || blocks.length > 1) && message.isError === true) throw new Failure('session_corrupt');
  return {
    role: 'tool', tool_call_id: message.toolCallId, content: promptText(blocks),
    ...(image || blocks.length > 1 ? { tool_content_blocks: blocks } : {}),
    ...(message.isError === true ? { is_error: true } : {}),
  };
}

export function matchesToolResult(tool: PendingCall, error: unknown, source: number[]): boolean {
  const { name, code } = object(error) ? error : {};
  if (tool.started === undefined) {
    return source.length === 0 && name === notStarted.name && code === notStarted.code;
  }
  if (source.length !== 1 || source[0] !== tool.started) return false;
  if (name === notStarted.name || code === notStarted.code) return false;
  if (name === outcomeUnknown.name || code === outcomeUnknown.code) {
    return name === outcomeUnknown.name && code === outcomeUnknown.code;
  }
  return true;
}

export function interruptedTool(tool: PendingCall): { message: ToolMessage; error: ToolError } {
  const message: ToolMessage = { role: 'tool', tool_call_id: tool.call.id, is_error: true, content: '' };
  if (tool.started === undefined) {
    message.content = 'The tool call was interrupted before the Harness recorded it as started. Retry it if it is still needed.';
    return { message, error: notStarted };
  }
  message.content = 'The tool call was interrupted after it was recorded, but no result was durably recorded. Its outcome is unknown. Decide whether to retry from the tool semantics: retry only if the operation is read-only or idempotent; if it may have side effects, first verify external state or ask the user. Do not retry blindly.';
  return { message, error: outcomeUnknown };
}

export const interruptedToolID = (callId: string, seq: number) => `interrupted-tool-result-${callId}-${seq}`;
