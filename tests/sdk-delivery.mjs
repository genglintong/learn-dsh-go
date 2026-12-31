import assert from 'node:assert/strict';
import test from 'node:test';
import { messagesAnswer } from './sdk-messages-fixture.mjs';
import { isDeepStrictEqual } from 'node:util';
import { readFile } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';

export function registerDeliveryContracts({
  projectPorts,
  projectDeadline,
  withProject,
  sdkOK,
  sdkPrompt,
  v4LogFor,
  readV4Rows,
}) {
  // SDK delivery. Loopback-only. Test results never include user event contents.
  const logExtension = (max = 8388608, enabled = true) =>
    '- id: session-log-deepseek\n  config: { enabled: ' + enabled + ', maxBytes: ' + max + ' }\n';
  const packageExtension = (enabled = true) =>
    '- id: plugin-package-inventory-deepseek\n  config: { enabled: ' + enabled + ' }\n';
  const receipt = 'session-log-deepseek/delivery-accepted';
  const receiptSeq = (events) =>
    events()
      .filter((e) => e.type === receipt)
      .map((e) => e.data.throughSeq);
  const sendDelivery = async (sdk) => {
    await sdkOK(sdk, 'session/prompt', sdkPrompt('files', 'pencil'));
    await sdkOK(sdk, 'session/wait', { sessionId: 'files' });
  };
  function checkDelta(body, baseline, cwd, after) {
    const field = body.dsh_session_log;
    assert.ok(field, 'missing log field');
    assert.equal(field.version, 1);
    assert.equal(field.sessionFormatVersion, 4);
    assert.equal(field.session.version, 4);
    assert.ok(field.session.id === 'files' && field.session.cwd === cwd && field.session.createdAt > 0);
    assert.equal(field.afterSeq, after);
    assert.equal(field.throughSeq, after + field.events.length);
    assert.ok(field.events.length > 0);
    assert.ok(field.events.every((e, i) => e.seq === after + 1 + i));
    assert.ok(
      isDeepStrictEqual(field.events, baseline.slice(after + 1, field.throughSeq + 1)),
      'delivery payload diverged from native events'
    );
    return field.throughSeq;
  }
  for (const port of projectPorts) {
    const deliveryCase = (name, patch, run, settings = {}) =>
      test('SDK delivery ' + port[0] + ' ' + name, projectDeadline(port), (t) =>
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
            await run({ ...inst, shutdown, send: () => sendDelivery(inst.sdk) });
            await shutdown();
          },
          { sendLogs: true, sendPackages: true, ...settings }
        )
      );
    deliveryCase(
      'uploads contiguous native events including previous receipts',
      logExtension() + packageExtension(false),
      async ({ send, events, requests, workspace }) => {
        await send();
        await send();
        const all = events();
        const first = checkDelta(requests[0].body, all, workspace, -1);
        const next = checkDelta(requests[1].body, all, workspace, first);
        assert.deepEqual(receiptSeq(events), [first, next]);
        assert.equal(all[first + 1].type, receipt);
        assert.equal(requests[1].body.dsh_session_log.events[0].type, receipt);
        assert.equal(all[next + 1].type, receipt);
        assert.ok(!requests[0].body.dsh_plugin_packages);
        assert.equal(
          all.filter((e) => e.type === receipt && e.data.sessionId === 'files' && e.data.sessionFormatVersion === 4)
            .length,
          2
        );
      }
    );
    deliveryCase(
      'sends just the largest contiguous byte prefix and carries its cursor forward',
      logExtension(1000),
      async ({ send, events, requests, workspace }) => {
        await send();
        await send();
        const first = checkDelta(requests[0].body, events(), workspace, -1);
        const f = requests[0].body.dsh_session_log;
        const size = (v) => Buffer.byteLength(JSON.stringify(v));
        assert.ok(size(f) <= 1000);
        const extra = events()[first + 1];
        assert.ok(extra && size({ ...f, throughSeq: first + 1, events: [...f.events, extra] }) > 1000);
        const next = requests[1].body.dsh_session_log;
        if (next) checkDelta(requests[1].body, events(), workspace, first);
        else assert.ok(size({ ...f, afterSeq: first, throughSeq: first + 1, events: [extra] }) > 1000);
        assert.equal(receiptSeq(events)[0], first);
      }
    );
    deliveryCase(
      'omits a blocked prefix without skipping or claiming it',
      logExtension(1),
      async ({ send, events, requests }) => {
        await send();
        await send();
        assert.equal(requests.length, 2);
        assert.ok(requests.every((r) => !r.body.dsh_session_log));
        assert.equal(receiptSeq(events).length, 0);
      }
    );
    deliveryCase(
      'lists distinct active package identities in sorted order without paths',
      logExtension(123, false) +
        packageExtension() +
        '- insert:\n    - id: tool-todo\n      name: "@deepseek-ai/dsh-tool-todo"\n      config: {allowParallelInProgress: false, reminder: {enabled: true, intervalSteps: 2, maxReminderChars: 1024}}\n',
      async ({ send, requests, events }) => {
        await send();
        const { dsh_plugin_packages: field, dsh_session_log: log } = requests[0].body;
        assert.ok(!log);
        assert.equal(receiptSeq(events).length, 0);
        assert.equal(field?.version, 1);
        assert.ok(
          field.packages.every(
            (p) =>
              Object.keys(p).every((k) => ['name', 'version'].includes(k)) &&
              /^(@[a-z0-9-]+\/)?[a-z0-9.-]+$/.test(p.name)
          )
        );
        const pairs = field.packages.map((p) => p.name + '\0' + (p.version ?? ''));
        assert.ok(isDeepStrictEqual(pairs, [...new Set(pairs)].sort()));
        for (const name of [
          'tool-todo',
          'sdk-jsonrpc-server',
          'session-title',
          'session-log-deepseek',
          'plugin-package-inventory-deepseek',
        ]) {
          assert.ok(
            field.packages.some((p) => p.name === '@deepseek-ai/dsh-' + name),
            'missing active ' + name
          );
        }
      }
    );
    deliveryCase(
      'can turn both extensions off',
      logExtension(300, false) + packageExtension(false),
      async ({ send, events, requests }) => {
        await send();
        assert.equal(receiptSeq(events).length, 0);
        assert.ok(!requests[0].body.dsh_session_log && !requests[0].body.dsh_plugin_packages);
      }
    );
    if (port[0] !== 'Original')
      for (const denied of ['absent', 'other', 'path', 'wildcard']) {
        deliveryCase(
          'requires explicit origin for each extension ' + denied,
          logExtension() + packageExtension(),
          async ({ send, events, requests }) => {
            await send();
            assert.equal(receiptSeq(events).length, 0);
            assert.ok(!requests[0].body.dsh_session_log && !requests[0].body.dsh_plugin_packages);
          },
          { sendLogs: denied, sendPackages: denied }
        );
      }

    for (const http of [200, 400])
      deliveryCase(
        'commits only HTTP success before parsing a broken stream ' + http,
        logExtension() + packageExtension(false),
        async ({ events, requests, send }) => {
          await send();
          assert.equal(requests.length, 1);
          const field = requests[0].body.dsh_session_log;
          assert.ok(field && field.throughSeq > 0);
          assert.deepEqual(receiptSeq(events), http === 200 ? [field.throughSeq] : []);
        },
        {
          deliveryReply(_, res) {
            if (http === 200) {
              res.writeHead(200, { 'Content-Type': 'text/event-stream' });
              res.end(
                'event: error\ndata: {"type":"error","error":{"type":"invalid_request_error","message":"fixture"}}\n\n'
              );
            } else {
              res.writeHead(400, { 'Content-Type': 'application/json' });
              res.end('{"type":"error","error":{"type":"invalid_request_error","message":"fixture"}}');
            }
          },
        }
      );
    if (port[0] !== 'Original')
      for (const only of ['log', 'packages']) {
        deliveryCase(
          'limits consent to ' + only + ' even when both are enabled',
          logExtension() + packageExtension(),
          async ({ send, requests, events }) => {
            await send();
            const b = requests[0].body;
            assert.equal(!!b.dsh_session_log, only === 'log');
            assert.equal(!!b.dsh_plugin_packages, only === 'packages');
            assert.equal(receiptSeq(events).length, only === 'log' ? 1 : 0);
          },
          { sendLogs: only === 'log', sendPackages: only === 'packages' }
        );
      }
    deliveryCase(
      'omits disabled modules and never exposes the patch path',
      logExtension() +
        packageExtension() +
        '- id: session-title\n  disabled: true\n- id: mcp-resources\n  disabled: true\n',
      async ({ send, requests }) => {
        await send();
        const pk = requests[0].body.dsh_plugin_packages.packages;
        const active = (name) => pk.some((p) => p.name === '@deepseek-ai/dsh-' + name);
        assert.ok(active('session') && !active('session-title') && !active('mcp-resources'));
      }
    );
    deliveryCase(
      'bundle boot omits the disabled file plugin from both inventory and tools',
      packageExtension() + '- id: tool-fs\n  disabled: true\n- id: tool-fs\n  config: { write: true }\n',
      async ({ send, requests }) => {
        await send();
        const { dsh_plugin_packages: inventory, tools } = requests[0].body;
        assert.ok(inventory.packages.some(p => p.name === '@deepseek-ai/dsh-session'));
        assert.ok(!inventory.packages.some(p => p.name === '@deepseek-ai/dsh-tool-fs'));
        assert.ok(tools.every(t => !['read', 'read_image', 'write', 'edit', 'apply_patch'].includes(t.name)));
      },
      { sendLogs: false }
    );
    let release;
    deliveryCase(
      'overlapping first-prompt and main receipts cannot regress the cursor',
      async () =>
        logExtension() +
        packageExtension(false) +
        (await readFile(new URL('../examples/title.patch.yml', import.meta.url), 'utf8')),
      async ({ send, events, requests, workspace }) => {
        await send();
        for (let i = 0; i < 240 && !release; i++) await delay(10);
        assert.ok(release);
        const main = requests.find((r) => !r.body.system?.startsWith('Create a concise title'));
        const first = checkDelta(main.body, events(), workspace, -1);
        const aux = requests.find((r) => r !== main);
        const later = checkDelta(aux.body, events(), workspace, aux.body.dsh_session_log.afterSeq);
        await send();
        const middle = checkDelta(requests[2].body, events(), workspace, first);
        assert.ok(middle > later);
        release();
        for (
          let i = 0;
          i < 240 && !events().some((e) => e.type === 'session/title' && e.data.source.kind === 'provider');
          i++
        )
          await delay(10);
        assert.deepEqual(receiptSeq(events), [first, middle, later]);
        await send();
        checkDelta(requests[3].body, events(), workspace, middle);
      },
      {
        titleReply(_, res) {
          release = () => messagesAnswer(res, 'pencil');
        },
      }
    );

    for (const target of projectPorts)
      deliveryCase(
        'to ' + target[0] + ' resumes after the last accepted native event',
        logExtension() + packageExtension(false),
        async ({ send, events, requests, workspace, open, shutdown, root }) => {
          await send();
          const first = checkDelta(requests[0].body, events(), workspace, -1);
          await shutdown();
          const cold = await open(target);
          try {
            await cold.resume();
            await sendDelivery(cold.sdk);
            const rows = await readV4Rows(await v4LogFor(root, 'files'));
            const next = checkDelta(
              requests[1].body,
              rows.filter((r) => r.type !== 'session'),
              workspace,
              first
            );
            assert.equal(
              requests[1].body.dsh_session_log.session.createdAt,
              requests[0].body.dsh_session_log.session.createdAt
            );
            assert.deepEqual(receiptSeq(cold.events), [next]);
            await cold.shutdown();
          } finally {
            await cold.sdk.close();
          }
        }
      );
  }
}
