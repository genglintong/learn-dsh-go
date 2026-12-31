import { execFile } from 'node:child_process';
import { createServer } from 'node:http';
import { join } from 'node:path';
import { promisify } from 'node:util';
import type { AddressInfo } from 'node:net';
import { expect, it } from 'vitest';
import { adapter, assemble, options, server, user } from './packages/llm/llm-deepseek/tests/helpers.ts';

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
