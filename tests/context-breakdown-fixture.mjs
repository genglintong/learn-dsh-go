const event = (type, data, surfaceOp) => ({ type, data, ...(surfaceOp ? { surfaceOp } : {}) });
const replace = (startSeq, endSeq = startSeq) => ({ op: 'replace', startSeq, endSeq });
const text = value => ({ type: 'text', text: value });
const user = (value, op = 'append') => event('user/message', { role: 'user', content: [text(value)] }, op);
const system = (value, op = 'append') => event('system/message', {
  message: { role: 'system', content: value ? [text(value)] : [] },
}, op);
const header = tools => event('request/header', {
  header: { config: { provider: 'deepseek-official', model: 'deepseek-v4-pro' }, ...(tools ? { tools } : {}) },
  reason: 'change',
});
const claim = (type, start, end, shadowedSeqs, shadowedTokenCount) =>
  event(type, { shadowedRange: { start, end }, shadowedSeqs, shadowedTokenCount });
const tools = [{ name: 'echo', description: '<&>🧪\u2028', parameters: { type: 'object', properties: {} } }];
const toolCost = 4 + Math.ceil(JSON.stringify(tools).length / 4);
export const breakdownView = (systemTokens, toolsTokens, messageTokens) => ({ systemTokens, toolsTokens, messageTokens });

export const breakdownProjectionSteps = [
  [system('head'), breakdownView(5, 0, 0)],
  [header(tools), breakdownView(5, toolCost, 0)],
  [user('abcd'), breakdownView(5, toolCost, 9)],
  [system('new head is longer', replace(1)), breakdownView(9, toolCost, 9)],
  [header(), breakdownView(9, 0, 9)],
  [system('trail prompt here'), breakdownView(18, 0, 9)],
  [user('more'), breakdownView(18, 0, 18)],
  [event('assistant/message', { message: { role: 'assistant', content: [] }, usage: { inputTokens: 900 } }, 'append'),
    breakdownView(18, 0, 18)],
  // Sequence 4 lies numerically in the range, but it rewrote the surviving head.
  [claim('compaction/summary', 3, 7, [3, 6, 7], 27), breakdownView(18, 0, 18)],
  [user('summary', replace(3, 7)), breakdownView(9, 0, 10)],
  [claim('compaction/prune', 10, 10, [10], 10), breakdownView(9, 0, 10)],
  [header([]), breakdownView(9, 0, 10)],
  [user('x', replace(10)), breakdownView(9, 0, 10)],
  [system('', replace(4)), breakdownView(0, 0, 10)],
  [system('again', replace(14)), breakdownView(6, 0, 10)],
];

export const breakdownInvalidReplacements = [
  [claim('compaction/prune', 10, 10, [10], 10), user('wrong range', replace(13))],
  [claim('compaction/summary', 10, 10, [10], 10), system('wrong node type', replace(10))],
];

// Replacing the oldest node puts the newest seq before an older node.
// A second compact spans the replacement and that older node in surface order.
export const repeatedCompactionSteps = [
  [user('0123456789ab'), 11, undefined],
  [user('mid!'), 20, undefined],
  [user('end!'), 29, undefined],
  [event('assistant/attempt', { stream: [{ type: 'chunk', time: 4,
    chunk: { type: 'usage', usage: { inputTokens: 100, outputTokens: 5 } } }] }), 29, 100],
  [claim('compaction/summary', 1, 1, [1], 11), 29, 100],
  [user('start!', replace(1)), 28, 99],
  [claim('compaction/summary', 6, 2, [6, 2], 19), 28, 99],
  [user('second summary', replace(6, 2)), 21, 92],
];
