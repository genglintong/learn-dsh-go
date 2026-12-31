import { readFile } from 'node:fs/promises';

export function requestMeasurements() {
  return readFile(new URL('./request-measurement-fixture.json', import.meta.url), 'utf8').then(JSON.parse);
}

export const measurementHeader = { config: { provider: 'scripted', model: 'measure-fixture' } };
const text = value => ({ type: 'text', text: value });
const user = (value, id) => ({ id: 'msg-' + id.repeat(32), role: 'user', content: [text(value)], source: { kind: 'user' } });

export function measurementEvents({ inputTokens, durable, stream }) {
  const boundary = { turn: 1, step: 1 };
  const usage = inputTokens === null ? {} : { usage: { inputTokens, outputTokens: 9, cacheReadTokens: 7, cacheWriteTokens: 2, totalTokens: inputTokens + 18 } };
  return [
    { type: 'user/message', data: user('abcd', 'a'), surfaceOp: 'append' },
    { type: 'step/start', data: boundary },
    { type: 'request/header', data: { header: measurementHeader, reason: 'initial' } },
    { type: 'user/message', data: user('late', 'b'), surfaceOp: 'append' },
    { type: 'assistant/message', data: { ...boundary, ...usage, stream, message: {
      id: 'msg-' + 'c'.repeat(32), role: 'assistant', content: durable ? [text(durable)] : [],
      source: { kind: 'model', provider: measurementHeader.config.provider, model: measurementHeader.config.model },
    } }, surfaceOp: 'append' },
    { type: 'step/end', data: boundary },
  ];
}
