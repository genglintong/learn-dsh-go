import assert from 'node:assert/strict';
import test from 'node:test';
import { readFile } from 'node:fs/promises';
import { parse, stringify } from 'yaml';
import { setTimeout as delay } from 'node:timers/promises';
import { messagesAnswer, messagesToolCalls } from './sdk-messages-fixture.mjs';

const titleProviderPatch = await readFile(new URL('../examples/title.patch.yml', import.meta.url), 'utf8');

export function registerTitleContracts({
  projectPorts,
  projectDeadline,
  withProject,
  sdkOK,
  sdkPrompt,
  v4LogFor,
  readV4Rows,
}) {
  // SDK session titles. The loopback model never sees a real session.
  const titleLimits =
    '- id: session-title\n  config:\n    fallbackMaxWords: 3\n    fallbackMaxBytes: 12\n    maxTitleBytes: 16\n';
  const titleEvents = (events) => events().filter((e) => e.type === 'session/title');
  const titleRequests = (events) => events().filter((e) => e.type === 'session/title-llm-request');
  const humanEvents = (events) =>
    events().filter((e) => e.type === 'user/message' && e.data.source.kind === 'user');
  async function sendTitleTurn(sdk, text, id = 'files') {
    await sdkOK(sdk, 'session/prompt', sdkPrompt(id, text));
    await sdkOK(sdk, 'session/wait', { sessionId: id });
  }
  const titleCases = (port, t, patch, run, reply) =>
    withProject(
      t,
      port,
      patch,
      async (inst) => {
        let ended = false;
        const shutdown = async () => {
          if (!ended) {
            await inst.shutdown();
            ended = true;
          }
        };
        await run({ ...inst, shutdown, send: (text) => sendTitleTurn(inst.sdk, text) });
        await shutdown();
      },
      { titleReply: reply }
    );
  for (const port of projectPorts) {
    const onTitle = (name, patch, run, reply) =>
      test('SDK title ' + port[0] + ' ' + name, projectDeadline(port), (t) =>
        titleCases(port, t, patch, run, reply)
      );
    onTitle(
      'records only the first human message, outside the model history',
      '',
      async ({ send, events, requests }) => {
        await send('find  the  pencil\n  price and notes today');
        await send('change the subject');
        const [first, second] = humanEvents(events);
        const titles = titleEvents(events);
        assert.equal(titles.length, 1);
        assert.deepEqual(titles[0].data, {
          title: 'find the pencil price and',
          messageSeqs: [first.seq],
          source: { kind: 'fallback' },
        });
        const context = events().find((e) => e.type === 'request/context');
        assert.ok(titles[0].seq > context.seq && titles[0].seq < second.seq);
        assert.equal(titleRequests(events).length, 0);
        assert.equal(requests.length, 2);
        assert.ok(!JSON.stringify(requests[1].body.messages).includes('find the pencil price and'));
      }
    );
    onTitle(
      'cleans ANSI and directional controls and clips on UTF-8 boundaries',
      titleLimits,
      async ({ send, events }) => {
        const text = '\x1b[33m铅笔\x1b[0m \t七元\n\u202e报价';
        await send(text);
        await send('third');
        const first = humanEvents(events)[0];
        assert.deepEqual(
          titleEvents(events).map((e) => e.data),
          [{ title: '铅笔 七', messageSeqs: [first.seq], source: { kind: 'fallback' } }]
        );
      }
    );
    onTitle('ignores control-only input before the first eligible message', '', async ({ send, events }) => {
      await send('\u200b\u2066\u2069');
      assert.equal(titleEvents(events).length, 0);
      await send('pencil after blank');
      const first = humanEvents(events)[1];
      assert.deepEqual(
        titleEvents(events).map((e) => e.data),
        [{ title: 'pencil after blank', messageSeqs: [first.seq], source: { kind: 'fallback' } }]
      );
    });
    onTitle(
      'can disable the default title observer',
      '- id: session-title\n  disabled: true\n',
      async ({ send, events }) => {
        await send('No fallback');
        assert.equal(titleEvents(events).length, 0);
      }
    );
    const until = async (test, message) => {
      for (let i = 0; i < 280; i++) {
        if (test()) return;
        await delay(10);
      }
      assert.fail(message);
    };
    const aux = (requests) =>
      requests.filter(
        ({ body }) =>
          typeof body.system === 'string' &&
          body.system.startsWith('Create a concise title for an AI coding-assistant session')
      );
    const plugin = (cfg) => {
      const patch = parse(titleProviderPatch);
      Object.assign(patch[0].insert[0].config, cfg);
      return stringify(patch);
    };
    const frame = (text) =>
      'Generate the session title from this JSON array of human messages:\n' + JSON.stringify([{ seq: 5, text }]);
    for (const override of [false, true]) {
      const route = { provider: 'deepseek-official', model: override ? 'deepseek-v4-flash' : 'deepseek-v4-pro' };
      let respond;
      const text = 'Pencil  "price"\n铅笔 <sale>&';
      const cap = Buffer.byteLength(frame(text));
      onTitle(
        'frames exactly one raw message and releases the turn before the ' +
          (override ? 'overridden' : 'inherited') +
          ' route answers',
        titleLimits +
          plugin({
            maxInputBytes: cap,
            maxOutputTokens: 92,
            targetWords: 4,
            targetCjkCharacters: 8,
            ...(override ? route : {}),
          }),
        async ({ events, requests, send }) => {
          await send(text);
          await until(() => respond, 'no title request');
          try {
            const [first] = humanEvents(events);
            assert.equal(first.seq, 5);
            assert.deepEqual(
              titleEvents(events).map((e) => e.data.source.kind),
              ['fallback']
            );
            const [entry] = titleRequests(events);
            assert.ok(entry.seq > titleEvents(events)[0].seq);
            const d = entry.data;
            assert.deepEqual(d.route, route);
            assert.equal(d.titleProvider, 'session-title-first-prompt-llm');
            assert.equal(d.maxTokens, 92);
            assert.deepEqual(d.messageSeqs, [first.seq]);
            assert.equal(d.reasoningEffort, 'off');
            assert.equal(d.messages.length, 1);
            const [message] = d.messages;
            assert.ok(message.id);
            assert.equal(message.role, 'user');
            assert.deepEqual(message.source, { kind: 'dsh-session-title-llm' });
            assert.deepEqual(message.content, [{ type: 'text', text: frame(text) }]);
            const b = aux(requests)[0].body;
            assert.equal(b.max_tokens, 92);
            assert.equal(b.model, route.model);
            assert.deepEqual(b.thinking, { type: 'disabled' });
            assert.ok(!b.tools?.length && !b.output_config);
            assert.equal(b.system, d.system);
            assert.match(d.system, /about 4 words .* or 8 CJK characters/);
            assert.equal(b.messages.length, 1);
            assert.deepEqual(b.messages[0].content, message.content);
            await send('another question');
            assert.equal(titleRequests(events).length, 1);
          } finally {
            respond();
          }
          await until(() => titleEvents(events).length === 2, 'no accepted title');
          assert.deepEqual(titleEvents(events).at(-1).data, {
            title: '铅笔报价单',
            messageSeqs: [5],
            source: { kind: 'provider', provider: 'session-title-first-prompt-llm', model: route },
          });
          assert.equal(requests.length, 3);
          assert.equal(aux(requests).length, 1);
        },
        (_, res) => {
          respond = () => messagesAnswer(res, '\n  ***铅笔报价单明细***  \nextra');
        }
      );
    }
    const tooBig = '铅笔';
    onTitle(
      'rejects a frame one UTF-8 byte over budget before logging or sending it',
      plugin({ maxInputBytes: Buffer.byteLength(frame(tooBig)) - 1 }),
      async ({ send, events, requests, shutdown }) => {
        await send(tooBig);
        await send('x');
        await shutdown();
        assert.equal(titleRequests(events).length, 0);
        assert.equal(requests.length, 2);
        assert.deepEqual(
          titleEvents(events).map((e) => e.data.title),
          [tooBig]
        );
      }
    );
    for (const [reason, reply] of [
      ['truncated', (r) => messagesAnswer(r, 'partial', 1, 'max_tokens')],
      ['empty', (r) => messagesAnswer(r, '\n \u200b ')],
      [
        'tool',
        (r) =>
          messagesToolCalls(r, [
            { type: 'tool_use', id: 'bad-response', name: 'read_file', input: { path: 'sample' } },
          ]),
      ],
      ['timeout', () => {}],
    ]) {
      let closed = false;
      onTitle(
        'keeps the fallback and never retries a ' + reason + ' response',
        plugin(reason === 'timeout' ? { timeoutMs: 400 } : {}),
        async ({ send, events, requests, shutdown }) => {
          await send('first question');
          await until(() => closed, 'auxiliary response still open');
          await send('new topic');
          await shutdown();
          assert.equal(titleRequests(events).length, 1);
          assert.equal(aux(requests).length, 1);
          assert.equal(requests.length, 3);
          assert.deepEqual(
            titleEvents(events).map((e) => e.data.source.kind),
            ['fallback']
          );
          assert.equal(events().filter((e) => e.type === 'tool/result').length, 0);
        },
        (_, res) => {
          res.on('close', () => {
            closed = true;
          });
          reply(res);
        }
      );
    }

    onTitle(
      'can still generate once when the first rune cannot fit a local caption',
      titleLimits.replace('fallbackMaxBytes: 12', 'fallbackMaxBytes: 1') + titleProviderPatch,
      async ({ events, send, requests }) => {
        await send('铅笔');
        await until(() => titleEvents(events).length, 'no provider result');
        await send('x');
        assert.equal(aux(requests).length, 1);
        assert.deepEqual(
          titleEvents(events).map((e) => [e.data.source.kind, e.data.title]),
          [['provider', 'OK']]
        );
      },
      (_, res) => messagesAnswer(res, 'OK')
    );
    let started = false,
      stopped = false;
    onTitle(
      'closes an unfinished request on shutdown and leaves no orphan generation',
      titleProviderPatch,
      async ({ events, send, shutdown, root, requests }) => {
        await send('pencil');
        await until(() => started, 'no HTTP request');
        await shutdown();
        await until(() => stopped, 'title did not stop');
        const rows = await readV4Rows(await v4LogFor(root, 'files'));
        assert.deepEqual(
          rows.filter((r) => r.type === 'session/title').map((e) => e.data.source.kind),
          ['fallback']
        );
        assert.equal(aux(requests).length, 1);
      },
      (_, res) => {
        started = true;
        res.on('close', () => {
          stopped = true;
        });
      }
    );
    for (const target of projectPorts)
      onTitle(
        'to ' + target[0] + ' keeps the generated title and never resends the first prompt on resume',
        titleProviderPatch,
        async ({ events, requests, send, shutdown, open, root }) => {
          await send('pencil');
          await until(() => titleEvents(events).length === 2, 'no provider result');
          await shutdown();
          const cold = await open(target);
          try {
            await cold.resume();
            await sendTitleTurn(cold.sdk, 'brush');
            await cold.shutdown();
            const rows = await readV4Rows(await v4LogFor(root, 'files'));
            assert.deepEqual(
              rows.filter((r) => r.type === 'session/title').map((e) => [e.data.source.kind, e.data.title]),
              [
                ['fallback', 'pencil'],
                ['provider', '**Price** of **pencils**'],
              ]
            );
            assert.equal(rows.filter((r) => r.type === 'session/title-llm-request').length, 1);
            assert.equal(aux(requests).length, 1);
            assert.equal(requests.length, 3);
            assert.ok(!JSON.stringify(requests.at(-1).body.messages).includes('**Price**'));
          } finally {
            await cold.sdk.close();
          }
        },
        (_, res) => messagesAnswer(res, '**Price** of **pencils**')
      );

    for (const target of projectPorts)
      onTitle(
        'to ' + target[0] + ' reopens a fallback without appending a second title',
        '',
        async ({ send, events, shutdown, open, requests, root }) => {
          await send('Pencil from the first turn');
          const [entry] = titleEvents(events);
          assert.equal(entry?.data.title, 'Pencil from the first turn');
          await shutdown();
          const cold = await open(target);
          try {
            await cold.resume();
            await sendTitleTurn(cold.sdk, 'Do not retitle after resume');
            assert.equal(titleEvents(cold.events).length, 0);
            const rows = await readV4Rows(await v4LogFor(root, 'files'));
            assert.deepEqual(
              rows.filter((r) => r.type === 'session/title').map((r) => r.data),
              [entry.data]
            );
            assert.equal(requests.length, 2);
            await cold.shutdown();
          } finally {
            await cold.sdk.close();
          }
        }
      );
  }
}
