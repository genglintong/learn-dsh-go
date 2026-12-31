const user = text => ({ id: 'synthetic-user', role: 'user', content: [{ type: 'text', text }], source: { kind: 'user' } });
const assistant = (content, usage) => ({ turn: 1, step: 1, stream: [],
  message: { id: 'synthetic-assistant', role: 'assistant', content,
    source: { kind: 'model', provider: 'deepseek-official', model: 'deepseek-v4-pro' } }, usage });
const event = (type, data, surfaceOp) => ({ type, data, ...(surfaceOp ? { surfaceOp } : {}) });
const priceText = text => 8 + Math.ceil(text.length / 4);
const first = 'a recurring alpha question '.repeat(40);
const answer = 'beta answer repeated '.repeat(12);
const tail = 'a second synthetic follow up '.repeat(35);
const usage = { inputTokens: 1000, outputTokens: 19, cacheReadTokens: 40, cacheWriteTokens: 10 };
const sample = usage => ({ type: 'chunk', time: 3, chunk: { type: 'usage', usage } });
const claim = (start, end, tokens) => ({ shadowedRange: { start, end }, shadowedTokenCount: tokens });
const replace = (startSeq, endSeq) => ({ op: 'replace', startSeq, endSeq });
const view = (contextWindow, pressureTokens, projectedTokens) => ({
  ...(contextWindow === undefined ? {} : { contextWindow }),
  ...(pressureTokens === undefined ? {} : { pressureTokens, projectedTokens }),
});

export const pressureProjectionSteps = [
  [event('request/context', { provider: 'deepseek-official', model: 'deepseek-v4-pro', contextWindow: 128000 }), view(128000)],
  [event('user/message', user(first), 'append'), view(128000)],
  [event('assistant/message', assistant([{ type: 'text', text: answer }], usage), 'append'), view(128000, 1050, 1121)],
  [event('user/message', user(tail), 'append'), view(128000, 1050, 1383)],
  [event('compaction/summary', { ...claim(2, 4, [first, answer, tail].map(priceText).reduce((a, b) => a + b)),
    usage: { inputTokens: 9999, outputTokens: 500 } }), view(128000, 1050, 1383)],
  [event('user/message', user('compact synthetic summary'), replace(2, 4)), view(128000, 1050, 787)],
  [event('request/context', { provider: 'scripted', model: 'fixture' }), view(undefined, 1050, 787)],
  [event('compaction/prune', claim(6, 6, priceText('compact synthetic summary'))), view(undefined, 1050, 787)],
  [event('step/start', { turn: 2, step: 1 }), view(undefined, 1050, 787)],
  [event('user/message', user('historical unmetered replacement'), replace(6, 6)), view(undefined, 1050, 787)],
  [event('assistant/attempt', { turn: 2, step: 1, stream: [sample(usage),
    sample({ inputTokens: 20, outputTokens: 100, cacheReadTokens: 4 })] }), view(undefined, 24, 24)],
  [event('assistant/message', assistant([], { inputTokens: 2, outputTokens: 99 }), 'append'), view(undefined, 2, 2)],
  [event('compaction/summary', claim(6, 6, priceText('compact synthetic summary'))), view(undefined, 2, 2)],
  [event('user/message', user('x'), replace(6, 6)), view(undefined, 2, 0)],
  [event('request/context', { provider: 'deepseek-official', model: 'deepseek-flash', contextWindow: 1048576 }), view(1048576, 2, 0)],
];

export const pressureMismatchRows = [event('compaction/prune', claim(6, 6, 1)),
  event('user/message', user('different shadow range'), replace(10, 10))];

const reference = { type: 'image', attachment: { attachmentId: 'sha256:' + 'a'.repeat(64), mediaType: 'image/png',
  bytes: 79, width: 1, height: 1, name: '<&>🧪\u2028literal\\u2029.png' } };
const extension = { type: 'synthetic-extension', label: '<&>🧪\u2029literal\\u2028', text: { caption: 'opaque' } };
const imageCost = 8 + Math.ceil(JSON.stringify(reference).length / 4);
const extensionCost = 8 + Math.ceil(JSON.stringify(extension).length / 4);
export const pressureStructureSteps = [
  [event('assistant/attempt', { stream: [sample({ inputTokens: 100, outputTokens: 80 })] }), view(undefined, 100, 100)],
  [event('system/message', { message: { role: 'system', content: [
    { type: 'text', text: '\uFEFF   abcdef ' }, { type: 'text', text: 'xyz' },
  ] } }, 'append'), view(undefined, 100, 107)],
  [event('user/message', { ...user(''), content: [{ ...reference, offloaded: true }] }, 'append'), view(undefined, 100, 107 + imageCost)],
  [event('developer/message', { message: { role: 'developer', content: [extension] } }, 'append'), view(undefined, 100, 107 + imageCost + extensionCost)],
  [event('assistant/message', assistant([{ type: 'reasoning', text: '🧪 ' },
    { type: 'tool-call', id: 'fixture', name: 'look', arguments: '{"x":1}' }]), 'append'),
  view(undefined, 100, 123 + imageCost + extensionCost)],
  [event('tool/result', { message: { role: 'tool', content: [] } }, 'append'), view(undefined, 100, 127 + imageCost + extensionCost)],
];

export const pressureSeed = 'Preserve the synthetic format and report the recovery result. '.repeat(85);
export const pressureTailPrompt = 'Keep the synthetic tail to verify the replacement.';
export const pressureSummary = 'Preserve the synthetic format and report the recovery result.';
export const pressureTailReply = 'tiny final';
