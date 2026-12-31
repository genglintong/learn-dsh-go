export const expectedUsage = { inputTokens: 11, outputTokens: 8, cacheReadTokens: 30, cacheWriteTokens: 13, totalTokens: 62 };

export function usageSSE(reason, { model = 'deepseek-v4-pro', text = 'synthetic text', tools = true, invalid = false, reasoning = false } = {}) {
  const events = [{ type: 'message_start', message: { id: 'usage-fixture', model, usage: {
    input_tokens: 10, output_tokens: 1, cache_read_input_tokens: 30, cache_creation_input_tokens: 12,
  } } }];
  if (reasoning) events.push(
    { type: 'content_block_start', index: 7, content_block: { type: 'thinking', thinking: 'first ' } },
    { type: 'content_block_delta', index: 7, delta: { type: 'thinking_delta', thinking: 'thought' } },
    { type: 'content_block_stop', index: 7 },
  );
  if (text !== null) {
    const split = text.indexOf(' ') + 1 || text.length;
    events.push({ type: 'content_block_start', index: 0, content_block: { type: 'text', text: text.slice(0, split) } });
    if (split < text.length) events.push({ type: 'content_block_delta', index: 0, delta: { type: 'text_delta', text: text.slice(split) } });
    events.push({ type: 'content_block_stop', index: 0 });
  }
  if (reason === 'max_tokens' && tools) {
    for (const [index, id] of [[1, 'complete-tool'], [2, 'partial-tool']]) {
      events.push({ type: 'content_block_start', index, content_block: {
        type: 'tool_use', id, name: 'catalog_total', input: { quantity: 4 },
      } });
      if (index === 2) events.push({ type: 'content_block_delta', index, delta: { type: 'input_json_delta', partial_json: '{"quantity":' } });
      events.push({ type: 'content_block_stop', index });
    }
  }
  if (reason !== 'stream-closed') events.push(
    { type: 'message_delta', delta: {}, usage: { output_tokens: invalid ? -1 : 2 } },
    { type: 'message_delta', delta: { stop_reason: reason }, usage: { input_tokens: 11, output_tokens: 8, cache_creation_input_tokens: 13 } },
    { type: 'message_stop' },
  );
  return events.map(event => `event: ${event.type}\ndata: ${JSON.stringify(event)}\n\n`).join('');
}
