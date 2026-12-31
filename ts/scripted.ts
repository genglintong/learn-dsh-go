import { repairStep } from './workbench.js';
import type { Message, Model } from './runtime.js';
import type { ToolCall } from './tools.js';

function toolCall(id: string, name: string, args: string): ToolCall {
  return { id, type: 'function', function: { name, arguments: args } };
}

function assistantCalls(...calls: ToolCall[]): Message {
  return { role: 'assistant', content: '', tool_calls: calls };
}

export const scripted: Model = {
  async complete(messages, tools) {
    const repair = repairStep(messages, tools);
    if (repair) return repair;
    if (messages.some(message => message.role === 'developer')) messages = messages.filter(message => message.role !== 'developer');
    if (messages.some(message => message.sdk_context)) {
      messages = messages.filter(message => !message.sdk_context);
      if (messages.at(-1)?.role === 'assistant') return { role: 'assistant', content: 'directory observed' };
    }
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
