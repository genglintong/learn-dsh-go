import { cancelledResult, toolDetails, type Registry, type SDKToolGate, type ToolFormatter, type SDKToolReviewer, type Tool, type ToolCall, type ToolDefinition, type ToolDetails, type ToolResult } from './tools.js';
import type { UserContentBlock } from './attachments.js';
import { Failure } from './errors.js';
import { offloadedImages } from './image-offload.js';
import { runSDKToolBatch } from './sdk-tool-scheduler.js';
import type { ToolChange, ToolHistory } from './tool-history.js';
import type { TokenUsage } from './token-usage.js';
import type { AssistantStreamRecord, StreamChunk } from './assistant-stream.js';

export type AssistantBlock = { type: 'text'; text: string } |
  { type: 'reasoning'; text: string; signature?: string } | { type: 'tool_use'; call_id: string };

export const unsupportedSDKContent = Symbol('unsupportedSDKContent');

export type Message = {
  role: 'user' | 'assistant' | 'tool' | 'system' | 'developer';
  content: string;
  tool_calls?: ToolCall[];
  tool_call_id?: string;
  is_error?: true;
  assistant_blocks?: AssistantBlock[];
  assistant_replay_model?: string;
  sdk_context?: true;
  user_text_blocks?: string[];
  user_content_blocks?: UserContentBlock[];
  tool_content_blocks?: UserContentBlock[];
  systemSeq?: number;
  developer?: { id: string; changes: ToolChange[] };
  usage?: TokenUsage;
  maxTokensReached?: true;
  stream?: AssistantStreamRecord[];
  [offloadedImages]?: readonly number[];
  [unsupportedSDKContent]?: string;
};
export type Event = {
  seq: number;
  type: string;
  round?: number;
  tool?: string;
  callId?: string;
  text?: string;
  code?: string;
  [toolDetails]?: ToolDetails;
};
export type Result = { text: string; events: Event[] };
export type Draft = Result & { messages: Message[] };
export type GenerationControls = { maxTokens?: number; reasoningEffort?: string };
export type RequestExtensions = (endpoint: string) => {
  fields?: Record<string, unknown>; parent?: string; accept?: () => Promise<void>;
};
export type SDKRequestInput = { observe?: (chunk:StreamChunk)=>void; extensions?: RequestExtensions; controls: GenerationControls; toolHistory: ToolHistory; developer?: Message };

export interface Model {
  complete(messages: readonly Message[], tools: readonly ToolDefinition[], signal?: AbortSignal, controls?: GenerationControls,
    toolHistory?: ToolHistory, sessionId?: string, prepare?: RequestExtensions, observe?: SDKRequestInput['observe']): Promise<Message>;
  summarize?(messages: readonly Message[], tools: readonly ToolDefinition[], signal?: AbortSignal, controls?: GenerationControls,
    toolHistory?: ToolHistory, sessionId?: string, prepare?: RequestExtensions): Promise<Message>;
}

export { scripted } from './scripted.js';

export function maxRounds(value: string | undefined): number {
  if (!value) return 4;
  const rounds = Number(value);
  if (!/^\d+$/.test(value) || rounds < 1 || rounds > 20) throw new Failure('invalid_config');
  return rounds;
}

export type Observer = (event: Event) => void | Promise<void>;
export type AssistantObserver = (round: number, message: Message) => void | Promise<void>;
export type SDKStepInput = {
  model?: Model;
  beforePrompt: Message[]; afterPrompt: Message[]; prompt?: Message;
  history?: Message[];
  tools?: Tool[];
  systemEdits?: { target: number; message: Message }[];
};
type SDKRun = {
  sessionId: string;
  assistant: AssistantObserver;
  maxParallelToolCalls: number;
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
};

export type SDKModelRetry = (error: unknown) => Promise<{ history?: Message[] } | undefined>;

export async function run(
  model: Model, registry: Registry, history: readonly Message[], prompt: string, limit: number, observe?: Observer, signal?: AbortSignal,
  sdk?: SDKRun,
): Promise<Draft> {
  if (!sdk && !prompt.trim()) throw new Failure('invalid_prompt');
  let messages: Message[] = [...history];
  // Compaction can replace the request history while this turn is still open.
  const turnMessages: Message[] = [];
  const appendMessages = (...added: Message[]) => {
    messages.push(...added);
    turnMessages.push(...added);
  };
  const events: Event[] = [];
  const record = async (fields: Omit<Event, 'seq'>): Promise<void> => {
    const event = { seq: events.length + 1, ...fields };
    await observe?.({ ...event });
    events.push(event);
  };
  const emit = async (fields: Omit<Event, 'seq'>): Promise<void> => {
    if (signal?.aborted) throw new Failure('provider_transport');
    await record(fields);
  };

  const continueTurn = async (lastRound: boolean) => {
    if (!sdk) return false;
    if (await sdk.pendingStepInput()) return true;
    if (!sdk.turnStopping) return false;
    await sdk.turnStopping(lastRound);
    return sdk.pendingStepInput();
  };

  await emit({ type: 'turn.started' });
  for (let round = 1; round <= limit; round++) {
    await emit({ type: 'model.request', round });
    const input = sdk?.stepInput();
    // Retry attempts share the adapter captured at this step boundary.
    if (input?.model) model = input.model;
    if (input?.history) messages = input.history;
    for (const edit of input?.systemEdits ?? []) {
      const position = messages.findIndex(message => message.role === 'system' && message.systemSeq === edit.target);
      if (position < 0) throw new Failure('session_corrupt');
      messages[position] = edit.message;
    }
    if (input) appendMessages(...input.beforePrompt);
    if (round === 1) appendMessages(input?.prompt ?? { role: 'user', content: prompt });
    if (input) appendMessages(...input.afterPrompt);
    const bound = input?.tools ? registry.withTools(input.tools) : registry;
    const stepRegistry = sdk?.exposeTools?.(bound) ?? bound;
    const definitions = stepRegistry.definitions(sdk !== undefined);
    let answer: Message;
    for (;;) {
      try {
        const request = await sdk?.beforeModel(definitions);
        if (request?.developer) messages.push(request.developer);
        answer = await model.complete(messages, definitions, signal, request?.controls, request?.toolHistory, sdk?.sessionId, request?.extensions, request?.observe);
        break;
      } catch (error) {
        const retry = await sdk?.retryModel(error);
        if (!retry) throw error;
        if (retry.history) messages = retry.history;
      }
    }
    const calls = answer.tool_calls ?? [];
    if (round < limit || sdk) {
      const ids = new Set<string>();
      for (const call of calls) {
        if (!call.id || !call.function.name || call.type !== 'function' || ids.has(call.id)) {
          throw new Failure('invalid_model_response');
        }
        ids.add(call.id);
      }
    }
    await sdk?.assistant(round, answer);
    appendMessages(answer);
    if (calls.length === 0) {
      if (await continueTurn(round === limit) && round < limit) continue;
      await emit({ type: 'turn.completed' });
      return { text: answer.content, events, messages: turnMessages };
    }
    if (round === limit) break;
    // SDK disposal still records the complete batch after cancelling dispatch.
    const toolEvent = sdk ? record : emit;
    const fields = (call: ToolCall) => ({ round, tool: call.function.name, callId: call.id });
    const start = (call: ToolCall) => toolEvent({ type: 'tool.request', ...fields(call) });
    let concluded = false;
    const contexts: {call: ToolCall; code?: string; failed: boolean; hints?: string[]}[] = [];
    const batchSignal = signal ?? new AbortController().signal;
    const commit = async (call: ToolCall, result: ToolResult) => {
      let hints: string[] | undefined;
      const observed = {call, code: result.code, failed: !!(result.code || result[toolDetails]?.isError)};
      let accepted = true;
      if (sdk?.afterTool && !batchSignal.aborted) {
        const projected = result[toolDetails]?.blocks?.flatMap(b => b.type === 'text' ? [b.text] : []).join('') ?? result.text;
        const review = await sdk.afterTool(call, projected, batchSignal);
        accepted = !review?.replacement;
        result = review?.replacement ?? result;
        hints = review?.context;
        if (batchSignal.aborted) result = cancelledResult(result);
      }
      if (accepted && sdk?.formatTool && !batchSignal.aborted) {
        result = await sdk.formatTool(call, result);
        if (batchSignal.aborted) result = cancelledResult(result);
      }
      await toolEvent({ type: 'tool.result', ...fields(call), ...result });
      if (hints?.length || sdk?.observeTool) contexts.push({ ...observed, hints: hints?.slice() });
      appendMessages({
        role: 'tool', content: result.text, tool_call_id: call.id, ...(result.code || result[toolDetails]?.isError ? { is_error: true } : {}),
        ...(result[toolDetails]?.blocks ? { tool_content_blocks: result[toolDetails].blocks } : {}),
      });
      concluded ||= result[toolDetails]?.concludeTurn === true;
    };
    if (sdk) {
      try {
        await runSDKToolBatch(stepRegistry, calls, sdk.maxParallelToolCalls, batchSignal, start, commit, sdk.beforeTool);
      } finally {
        // The next input may only follow the entire committed result prefix.
        for (const {call, code, failed, hints} of contexts) {
          await sdk.observeTool?.(call, code, failed);
          if (hints?.length) await sdk.toolContext?.(hints);
        }
      }
    } else {
      for (const call of calls) {
        await start(call);
        await commit(call, stepRegistry.dispatch(call));
      }
    }
    if (concluded) {
      if (await continueTurn(false)) continue;
      await emit({ type: 'turn.completed' });
      return { text: answer.content, events, messages: turnMessages };
    }
  }
  throw new Failure('round_limit');
}
