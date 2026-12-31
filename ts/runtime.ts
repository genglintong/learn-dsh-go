import { type Registry, type ToolCall, type ToolDefinition } from './tools.js';
import { Failure } from './errors.js';

export type AssistantBlock = { type: 'text'; text: string } | { type: 'tool_use'; call_id: string };

export type Message = {
  role: 'user' | 'assistant' | 'tool';
  content: string;
  tool_calls?: ToolCall[];
  tool_call_id?: string;
  is_error?: true;
  assistant_blocks?: AssistantBlock[];
};
export type Event = {
  seq: number;
  type: string;
  round?: number;
  tool?: string;
  callId?: string;
  text?: string;
  code?: string;
};
export type Result = { text: string; events: Event[] };
export type Draft = Result & { messages: Message[] };

export interface Model {
  complete(messages: readonly Message[], tools: readonly ToolDefinition[], signal?: AbortSignal): Promise<Message>;
}

function toolCall(id: string, name: string, args: string): ToolCall {
  return { id, type: 'function', function: { name, arguments: args } };
}

function assistantCalls(...calls: ToolCall[]): Message {
  return { role: 'assistant', content: '', tool_calls: calls };
}

export const scripted: Model = {
  async complete(messages) {
    const last = messages.at(-1)!;
    if (last.role === 'user' && last.content === 'recall') {
      const memory = messages.findLast(message => message.role === 'user' && message.content.startsWith('remember '));
      return { role: 'assistant', content: 'recall: ' + (memory ? memory.content.slice('remember '.length) : '(empty)') };
    }
    if (last.role === 'tool') {
      let i = messages.length - 1;
      while (i >= 0 && messages[i].role === 'tool') i--;
      if (i > 0 && messages[i - 1].content === 'loop') {
        return assistantCalls(toolCall('call-1', 'catalog_status', '{}'));
      }
      return { role: 'assistant', content: messages.slice(i + 1).map(result => result.content).join(' | ') };
    }

    const prompt = last.content;
    if (prompt === 'status' || prompt === 'loop') return assistantCalls(toolCall('call-1', 'catalog_status', '{}'));
    if (prompt === 'missing-tool') return assistantCalls(toolCall('call-1', 'missing', '{}'));
    const match = /^(total|report|label) ([\s\S]*)$/.exec(prompt);
    if (match) {
      const quantity = /^[+-]?\d+$/.test(match[2]) ? Number(match[2]) : null;
      if (match[1] === 'label') {
        return assistantCalls(toolCall('call-1', 'catalog_label', JSON.stringify({ id: quantity })));
      }
      const args = JSON.stringify({ quantity });
      if (match[1] === 'report') {
        return assistantCalls(toolCall('call-1', 'catalog_status', '{}'), toolCall('call-2', 'catalog_total', args));
      }
      return assistantCalls(toolCall('call-1', 'catalog_total', args));
    }
    return { role: 'assistant', content: 'echo: ' + prompt };
  },
};

export function maxRounds(value: string | undefined): number {
  if (!value) return 4;
  const rounds = Number(value);
  if (!/^\d+$/.test(value) || rounds < 1 || rounds > 20) throw new Failure('invalid_config');
  return rounds;
}

export type Observer = (event: Event) => void | Promise<void>;

export async function run(
  model: Model, registry: Registry, history: readonly Message[], prompt: string, limit: number, observe?: Observer, signal?: AbortSignal,
): Promise<Draft> {
  if (!prompt.trim()) throw new Failure('invalid_prompt');
  const messages: Message[] = [...history, { role: 'user', content: prompt }];
  const events: Event[] = [];
  const emit = async (fields: Omit<Event, 'seq'>): Promise<void> => {
    if (signal?.aborted) throw new Failure('provider_transport');
    const event = { seq: events.length + 1, ...fields };
    await observe?.({ ...event });
    events.push(event);
  };

  await emit({ type: 'turn.started' });
  for (let round = 1; round <= limit; round++) {
    await emit({ type: 'model.request', round });
    const answer = await model.complete(messages, registry.definitions(), signal);
    messages.push(answer);
    const calls = answer.tool_calls ?? [];
    if (calls.length === 0) {
      await emit({ type: 'turn.completed' });
      return { text: answer.content, events, messages: messages.slice(history.length) };
    }
    if (round === limit) break;
    const ids = new Set<string>();
    for (const call of calls) {
      if (!call.id || !call.function.name || call.type !== 'function' || ids.has(call.id)) {
        throw new Failure('invalid_model_response');
      }
      ids.add(call.id);
    }
    for (const call of calls) {
      const fields = { round, tool: call.function.name, callId: call.id };
      await emit({ type: 'tool.request', ...fields });
      const result = registry.dispatch(call);
      await emit({ type: 'tool.result', ...fields, ...result });
      messages.push({
        role: 'tool', content: result.text, tool_call_id: call.id, ...(result.code ? { is_error: true } : {}),
      });
    }
  }
  throw new Failure('round_limit');
}
