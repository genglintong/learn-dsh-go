const step = { turn: 1, step: 1 };
const firstRoute = { provider: 'deepseek-official', model: 'fixture-primary' };
const alternateRoute = { provider: 'synthetic-alternate', model: 'fixture-secondary' };

const boundary = (type, data = step) => ({ type, data });
const sample = usage => ({ type: 'chunk', time: 3, chunk: { type: 'usage', usage } });
const message = (usage, { at = step, route = firstRoute, stream = [] } = {}) => boundary('assistant/message', {
  ...at, message: { source: { kind: 'model', ...route } }, stream, ...(usage === undefined ? {} : { usage }),
});
const failed = usage => boundary('assistant/attempt', { ...step, stream: usage === undefined ? [] : [sample(usage)] });
const end = boundary('turn/end', { turn: 1, reason: { kind: 'completed' } });
const complete = (...events) => [boundary('turn/start'), boundary('step/start'), ...events, boundary('step/end'), end];

const first = { inputTokens: 7, outputTokens: 3, totalTokens: 15, cacheReadTokens: 5, cacheWriteTokens: 0, reasoningTokens: 1 };
const second = { inputTokens: 11, outputTokens: 2, totalTokens: 19, cacheReadTokens: 4, cacheWriteTokens: 2 };
const partial = { inputTokens: 2, outputTokens: 1, totalTokens: 9 };
const failedThenRetried = complete(failed(first), boundary('llm/retry'), boundary('llm/retry-started'), message(second));
const secondStep = { turn: 1, step: 2 };
const multipleRoutes = [boundary('turn/start'), boundary('step/start'), message(first), boundary('step/end'),
  boundary('step/start', secondStep), message(second, { at: secondStep, route: alternateRoute }), boundary('step/end', secondStep), end];
const huge = { inputTokens: 0, outputTokens: 0, totalTokens: Number.MAX_SAFE_INTEGER };

export const turnUsageCases = [
  { name: 'count retry once', events: failedThenRetried, usage: { uncachedInputTokens: 18, outputTokens: 5,
    totalTokens: 34, cacheReadTokens: 9, cacheWriteTokens: 2 } },
  { name: 'retry only scheduled', events: complete(failed(first), boundary('llm/retry')),
    usage: { uncachedInputTokens: 7, outputTokens: 3, totalTokens: 15, cacheReadTokens: 5, cacheWriteTokens: 0, reasoningTokens: 1 } },
  { name: 'retry without evidence', events: complete(failed(), boundary('llm/retry'), boundary('llm/retry-started'), message(second)) },
  { name: 'prefer final usage', events: complete(message(partial, { stream: [sample(first)] })),
    usage: { uncachedInputTokens: 2, outputTokens: 1, totalTokens: 9, routes: [firstRoute] } },
  { name: 'last stream sample', events: complete(message(undefined, { stream: [sample(first), sample(second)] })),
    usage: { uncachedInputTokens: 11, outputTokens: 2, totalTokens: 19, cacheReadTokens: 4, cacheWriteTokens: 2, routes: [firstRoute] } },
  { name: 'both caches allow derivation', events: complete(message({ ...first, totalTokens: undefined })),
    usage: { uncachedInputTokens: 7, outputTokens: 3, totalTokens: 15, cacheReadTokens: 5, cacheWriteTokens: 0,
      reasoningTokens: 1, routes: [firstRoute] } },
  { name: 'incomplete cache without a total', events: complete(message({ inputTokens: 1, outputTokens: 1, cacheReadTokens: 0 })) },
  { name: 'contradictory exact total', events: complete(message({ ...first, totalTokens: 16 })) },
  { name: 'impossible reasoning', events: complete(message({ ...first, reasoningTokens: 4 })) },
  { name: 'null bucket', events: complete(message({ ...first, cacheWriteTokens: null })) },
  { name: 'multiple routes', events: multipleRoutes, usage: { uncachedInputTokens: 18, outputTokens: 5, totalTokens: 34,
    cacheReadTokens: 9, cacheWriteTokens: 2, routes: [firstRoute, alternateRoute] } },
  { name: 'aggregate unsafe integer', events: multipleRoutes.map(event => event.type === 'assistant/message'
    ? { ...event, data: { ...event.data, usage: huge } } : event) },
  { name: 'unrecorded next attempt', events: complete(failed(first), message(second)) },
  { name: 'retry started twice', events: complete(failed(first), boundary('llm/retry'), boundary('llm/retry-started'),
    boundary('llm/retry-started'), message(second)) },
  { name: 'started but unterminated', events: failedThenRetried.slice(0, -1), open: true },
];

export const nativeTurnUsage = {
  tool: { uncachedInputTokens: 18, outputTokens: 8, totalTokens: 28, cacheReadTokens: 2,
    routes: [{ provider: 'deepseek-official', model: 'deepseek-flash' }] },
  refusal: { uncachedInputTokens: 7, outputTokens: 3, totalTokens: 12, cacheReadTokens: 2, cacheWriteTokens: 0 },
  final: { uncachedInputTokens: 11, outputTokens: 5, totalTokens: 16, cacheReadTokens: 0,
    routes: [{ provider: 'deepseek-official', model: 'deepseek-flash' }] },
};

export const turnUsagePrompts = ['synthetic usage tools', 'synthetic usage retry', 'synthetic usage refusal', 'synthetic usage final'];

export function turnUsageScenario(waitForFinal, waitForToolFollowup) {
  let rejected = false;
  return async (body, response) => {
    const prompt = body.messages.filter(message => message.role === 'user').flatMap(message => message.content)
      .findLast(block => turnUsagePrompts.includes(block.text))?.text;
    if (prompt === turnUsagePrompts[1] && !rejected) {
      rejected = true;
      response.writeHead(429, { 'Content-Type': 'application/json', 'Retry-After': '0.02' });
      response.end(JSON.stringify({ error: { type: 'rate_limit_error', message: 'synthetic retry' } }));
      return;
    }
    if (prompt === turnUsagePrompts[3]) await waitForFinal?.();
    const returned = body.messages.at(-1).content.some(block => block.type === 'tool_result');
    if (prompt === turnUsagePrompts[0] && returned) await waitForToolFollowup?.();
    const kind = prompt === turnUsagePrompts[0] && !returned ? 'tool'
      : prompt === turnUsagePrompts[2] ? 'refusal' : 'end_turn';
    response.writeHead(200, { 'Content-Type': 'text/event-stream' });
    response.end(turnUsageSSE(kind, body.model));
  };
}

export function usageBuckets(uncachedInputTokens, outputTokens, cacheReadTokens = 0, cacheWriteTokens = 0) {
  return { uncachedInputTokens, outputTokens, cacheReadTokens, cacheWriteTokens };
}

const replacement = { inputTokens: 9, outputTokens: 3, cacheReadTokens: 2, totalTokens: 99 };
const newer = { inputTokens: 8, outputTokens: 4, cacheReadTokens: 1, cacheWriteTokens: 3 };
const next = { turn: 2, step: 1 };

// Expected session projection after each event, including snapshots before turn/end.
export const sessionUsageSteps = [
  [boundary('turn/start'), usageBuckets(0, 0)],
  [boundary('step/start'), usageBuckets(0, 0)],
  [boundary('assistant/attempt', { ...step, usage: second, stream: [sample(second), sample(first)] }), usageBuckets(7, 3, 5)],
  [message(replacement, { stream: [sample(second)] }), usageBuckets(9, 3, 2)],
  [message(replacement), usageBuckets(9, 3, 2)],
  [boundary('llm/retry'), usageBuckets(9, 3, 2)],
  [boundary('llm/retry-started', secondStep), usageBuckets(9, 3, 2)],
  [boundary('compaction/summary', { ...step, usage: second }), usageBuckets(9, 3, 2)],
  [failed(), usageBuckets(9, 3, 2)],
  [message(newer), usageBuckets(8, 4, 1, 3)],
  [boundary('llm/retry-started'), usageBuckets(8, 4, 1, 3)],
  [message(undefined, { stream: [sample(first), sample(second)] }), usageBuckets(19, 6, 5, 5)],
  [boundary('step/start', secondStep), usageBuckets(19, 6, 5, 5)],
  [message({ inputTokens: 2, outputTokens: 1, cacheReadTokens: null, cacheWriteTokens: null },
    { at: secondStep }), usageBuckets(21, 7, 5, 5)],
  [boundary('step/end', secondStep), usageBuckets(21, 7, 5, 5)],
  [end, usageBuckets(21, 7, 5, 5)],
  [boundary('turn/start', next), usageBuckets(21, 7, 5, 5)],
  [message(first, { at: next }), usageBuckets(28, 10, 10, 5)],
];

export function turnUsageSSE(kind, model) {
  const tool = kind === 'tool';
  const regular = kind === 'end_turn';
  const content = tool ? { type: 'tool_use', id: 'usage-tool', name: 'read_image', input: { file_path: 'absent.png' } }
    : { type: 'text', text: 'synthetic settlement' };
  const usage = regular ? { input_tokens: 11, output_tokens: 5, cache_read_input_tokens: 0 }
    : { input_tokens: 7, output_tokens: 3, cache_read_input_tokens: 2, cache_creation_input_tokens: 0 };
  const frames = [
    { type: 'message_start', message: { id: 'turn-usage-fixture', model, usage: { ...usage, output_tokens: 0 } } },
    { type: 'content_block_start', index: 0, content_block: content },
    { type: 'content_block_stop', index: 0 },
    { type: 'message_delta', delta: { stop_reason: tool ? 'tool_use' : kind }, usage: { output_tokens: usage.output_tokens } },
    { type: 'message_stop' },
  ];
  return frames.map(frame => `event: ${frame.type}\ndata: ${JSON.stringify(frame)}\n\n`).join('');
}
