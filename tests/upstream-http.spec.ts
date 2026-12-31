import { execFile, spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { buildForkSeed } from './packages/core/session/src/fork.ts';
import { SessionSeq } from './packages/core/session/src/types.ts';
import { createServer } from 'node:http';
import { join } from 'node:path';
import { promisify } from 'node:util';
import type { AddressInfo } from 'node:net';
import { expect, it } from 'vitest';
import { adapter, assemble, options, server, user } from './packages/llm/llm-deepseek/tests/helpers.ts';

import { applyLiteralEdit } from './packages/fs/fs-local/src/fsio.ts';
import { buildWindow, formatReadOutput } from './packages/fs/tool-fs/src/read-render.ts';
import { formatEditOutput, parseEditArgs } from './packages/fs/tool-fs/src/edit.ts';
import { parseReadArgs } from './packages/fs/tool-fs/src/read.ts';

const launch = promisify(execFile);

it('compares real original Messages HTTP with both course Chat Completions CLIs', async () => {
  const root = process.env.DSH_LESSON_ROOT;
  if (!root) throw new Error('DSH_LESSON_ROOT missing from offline runner');
  const prompt = 'report 3';
  const expectedText = 'Hello 世界';
  const requests: { path?: string; body: unknown; bearer: boolean }[] = [];
  const lessonEndpoint = createServer(async (request, response) => {
    const fragments: Buffer[] = [];
    for await (const fragment of request) fragments.push(fragment);
    requests.push({
      path: request.url, body: JSON.parse(Buffer.concat(fragments).toString()),
      bearer: request.headers.authorization?.startsWith('Bearer ') ?? false,
    });
    const data = JSON.stringify({ choices: [{ index: 0, delta: { content: expectedText } }] });
    response.writeHead(200, { 'Content-Type': 'text/event-stream' });
    response.end('data: ' + data + '\n\ndata: [DONE]\n\n');
  });

  const originalEndpoint = await server();
  try {
    await new Promise<void>(resolve => lessonEndpoint.listen(0, '127.0.0.1', resolve));
    const originalModel = adapter({ baseURL: originalEndpoint.url });
    const { message } = await assemble(originalModel.stream(options({ messages: [user(prompt)] })));
    expect(message.content).toEqual([{ type: 'text', text: expectedText }]);
    expect(originalEndpoint.requests).toHaveLength(1);
    const originalRequest = originalEndpoint.requests[0]!;
    expect(originalRequest.path).toBe('/anthropic/v1/messages');
    expect(originalRequest.body).toMatchObject({
      stream: true, messages: [{ role: 'user', content: [{ type: 'text', text: prompt }] }],
    });
    expect(Object.hasOwn(originalRequest.headers, 'x-api-key')).toBe(true);

    const base = 'http://127.0.0.1:' + (lessonEndpoint.address() as AddressInfo).port;
    const env = { DSH_PROVIDER: 'deepseek', DSH_BASE_URL: base, DSH_MODEL: 'fixture-model', DEEPSEEK_API_KEY: 'fixture-only' };
    for (const [bin, args] of [
      [join(root, 'dist/dsh-go'), ['run', prompt]],
      [process.execPath, [join(root, 'dist/ts/cli.js'), 'run', prompt]],
    ] as const) {
      const { stdout } = await launch(bin, [...args], { env, timeout: 5000 });
      expect(JSON.parse(stdout).text).toBe(expectedText);
    }
    expect(requests).toHaveLength(2);
    for (const request of requests) {
      expect(request).toMatchObject({
        path: '/chat/completions', bearer: true, body: {
          stream: true, messages: [{ role: 'user', content: prompt }],
        },
      });
    }
    console.log(JSON.stringify({
      original: { path: originalRequest.path, messages: originalRequest.body.messages },
      course: { path: requests[0]!.path, messages: (requests[0]!.body as { messages: unknown }).messages },
      finalText: expectedText,
    }));
  } finally {
    lessonEndpoint.closeAllConnections();
    await new Promise(resolve => lessonEndpoint.close(resolve));
    await originalEndpoint.close();
  }
}, 15_000);

it('compares workbench observations to the original read window and literal edit', async () => {
  const root = process.env.DSH_LESSON_ROOT!;
  const path = 'price.go';
  const source = 'package price\n\nfunc Total(q int) int { return q + 7 }\n';
  const read = async (text: string) => {
    const { offset, limit } = parseReadArgs({ file_path: path }, 2000);
    const window = await buildWindow([text], { offset, limit, maxLineLength: 2000, maxBytes: 51200 }, path);
    return formatReadOutput(path, { offset, lines: window.lines, totalLines: window.totalLines });
  };
  const { oldString, newString, replaceAll } = parseEditArgs({
    file_path: path, old_string: 'return q + 7', new_string: 'return q * 7',
  });
  const patched = applyLiteralEdit(source, oldString, newString, replaceAll, path);
  expect(patched.replacements).toBe(1);
  expect(() => applyLiteralEdit(source + source, oldString, newString, replaceAll, path)).toThrow();
  const expected = [await read(source), formatEditOutput(path, replaceAll), await read(patched.content)];
  for (const [bin, prefix] of [[join(root, 'dist/dsh-go'), []], [process.execPath, [join(root, 'dist/ts/cli.js')]]] as const) {
    const { stdout } = await launch(bin, [...prefix, 'run', 'fix total'], { env: { DSH_EXTENSIONS: 'workbench' }, timeout: 5000 });
    const events: { type: string; text?: string }[] = JSON.parse(stdout).events;
    expect(events.filter(e => e.type === 'tool.result').map(e => e.text)).toEqual(expected);
  }
});

it('compares the whole fork seed at every cut with the pinned session implementation', () => {
  const root = process.env.DSH_LESSON_ROOT!;
  const { events } = JSON.parse(readFileSync(join(root, 'tests/fixtures/fork.json'), 'utf8'));
  for (let boundary = 0; boundary < events.length; boundary++) {
    const input = JSON.stringify({ events, boundary });
    const expected = buildForkSeed(events, SessionSeq(boundary));
    for (const [bin, prefix] of [[join(root, 'dist/dsh-go'), []], [process.execPath, [join(root, 'dist/ts/cli.js')]]] as const) {
      const run = spawnSync(bin, [...prefix, 'fork-seed'], { env: {}, input, encoding: 'utf8', timeout: 5000 });
      expect(run.status).toBe(0);
      expect(JSON.parse(run.stdout)).toEqual({ inheritedEventCount: boundary + 1, events: expected });
    }
  }
}, 15_000);
