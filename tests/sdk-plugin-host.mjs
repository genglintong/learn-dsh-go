import assert from 'node:assert/strict';
import { inertArchive } from './plugin-archive.mjs';
import { fileURLToPath } from 'node:url';
import { stat } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';

import test from 'node:test';
import { writeFile, readFile, mkdir } from 'node:fs/promises';
import { join } from 'node:path';
import { parse } from 'yaml';

export async function prepareShop(dir) {
  const create = async (path, value) => {
    await mkdir(join(path, '..'), { recursive: true });
    await writeFile(path, JSON.stringify(value));
  };
  await create(join(dir, 'package.json'), {
    name: 'demo-profile',
    private: true,
    dependencies: { extra: '1.0.0' },
    dsh: { profile: { bundles: ['core', 'extra'] } },
  });
  for (const [name, row] of [
    ['core', { id: 'manager', name: '@deepseek-ai/dsh-plugin-manager' }],
    ['extra', { id: 'stock', name: './plugin.mjs', config: { memo: 'orchard-label' } }],
  ]) {
    const folder = join(dir, 'node_modules', name);
    await create(join(folder, 'package.json'), {
      name,
      version: '1.0.0',
      dsh: { bundle: { patch: './cordis.patch.yml' } },
    });
    await create(join(folder, 'cordis.patch.yml'), [{ insert: [row] }]);
  }
}
export function registerPluginHost({ ports, run, sdkOK, sdkPrompt, sdkEvents, send, messagesToolCalls }) {
  const enabled = { DSH_LESSON_PLUGINS: '1' };
  const call = (sdk, name, input = {}) => sdkOK(sdk, 'pluginManager/' + name, input);
  const ask = async (sdk, id, prompt) => {
    await sdkOK(sdk, 'session/prompt', sdkPrompt(id, prompt));
    await sdkOK(sdk, 'session/wait', { sessionId: id });
  };
  const read = async (sdk) => (await call(sdk, 'listPlugins')).find((v) => v.patchId === 'stock');
  const set = (sdk, on) => call(sdk, 'setPluginEnabled', { entryId: 'include:stock', enabled: on });
  const onlyText = (req) =>
    req.body.messages
      .flatMap((m) => m.content.filter((block) => block.type === 'text').map((b) => b.text))
      .join('\n');
  for (const port of ports) {
    const other = ports.find((x) => x !== port);
    const add = (label, fn) =>
      test('SDK plugin host ' + port[0] + ' ' + label, { timeout: 30000 }, (t) => run(t, fn));
    add('requires a separately configured offline installer', async ({ dir, launch }) => {
      await prepareShop(dir);
      const sdk = await launch(port, {}, enabled);
      try {
        for (const method of ['inspect', 'installBundle', 'waitForInstall', 'cancelInstall', 'progress']) {
          const r = await sdk.request('pluginManager/' + method, { spec: 'stock.tgz', requestId: 'local-run' });
          assert.match(r.error?.message ?? '', /unknown DeepSeek Harness SDK runtime method/);
        }
        await sdkOK(sdk, 'shutdown');
      } finally {
        await sdk.close();
      }
    });
    test(
      'SDK plugin tool ' + port[0] + ' shuts down before a held tool install can publish',
      { timeout: 15000 },
      (t) =>
        run(
          t,
          async ({ dir, launch, requests }) => {
            const manifest = JSON.stringify({
              name: 'dsh-profile-test',
              private: true,
              dsh: { profile: { bundles: [] } },
            });
            await writeFile(join(dir, 'package.json'), manifest);
            await inertArchive(dir);
            const sdk = await launch(
              port,
              {},
              {
                ...enabled,
                DSH_LESSON_PLUGIN_TOOL: '1',
                DSH_LESSON_PNPM_NODE: process.execPath,
                DSH_LESSON_PNPM_SCRIPT: fileURLToPath(new URL('./plugin-archive-delay.mjs', import.meta.url)),
              }
            );
            try {
              await sdkOK(sdk, 'session/prompt', sdkPrompt('shop', 'local purchase'));
              const signal = AbortSignal.any([t.signal, AbortSignal.timeout(5000)]);
              while (!(await stat(join(dir, '.test-started')).catch(() => null)))
                await delay(20, undefined, { signal });
              const start = performance.now();
              await sdkOK(sdk, 'shutdown');
              assert.deepEqual(await sdk.closed, [0, null]);
              assert.ok(
                performance.now() - start < 7000,
                'the test add command would take 8500 ms without cancellation'
              );
              assert.equal(requests.length, 1);
              assert.equal(await readFile(join(dir, 'package.json'), 'utf8'), manifest);
            } finally {
              await sdk.close();
            }
          },
          (body, response) =>
            messagesToolCalls(response, [
              {
                type: 'tool_use',
                id: 'purchase',
                name: 'plugin_manager',
                input: { action: 'install_bundle', target: 'stock.tgz' },
              },
            ])
        )
    );

    add('cancels a running archive install without blocking the SDK reader', async ({ dir, launch }) => {
      await writeFile(
        join(dir, 'package.json'),
        JSON.stringify({ name: 'dsh-profile-test', private: true, dsh: { profile: { bundles: [] } } })
      );
      await inertArchive(dir);
      const sdk = await launch(
        port,
        {},
        {
          ...enabled,
          DSH_LESSON_PNPM_NODE: process.execPath,
          DSH_LESSON_PNPM_SCRIPT: fileURLToPath(new URL('./plugin-archive-delay.mjs', import.meta.url)),
        }
      );
      try {
        const requestId = 'local-run';
        const start = call(sdk, 'installBundle', { spec: 'stock.tgz', requestId });
        start.catch(() => {});
        let noticed = false;
        for (let n = 0; n < 200; n++) {
          if (await stat(join(dir, '.test-started')).catch(() => null)) {
            noticed = true;
            break;
          }
          await delay(16);
        }
        assert.equal(noticed, true);
        const waiting = call(sdk, 'waitForInstall', { requestId });
        const interruption = call(sdk, 'cancelInstall', { requestId });
        const [r, other, stopped] = await Promise.all([start, waiting, interruption]);
        assert.deepEqual(stopped, { status: 'cancelled' });
        assert.deepEqual(other, r);
        assert.deepEqual([r.application, r.stage, r.changed, r.target], ['cancelled', 'install', false, '']);
        const progress = await call(sdk, 'progress');
        assert.deepEqual(
          progress.map((x) => x.phase),
          ['installing', 'cancelling']
        );
        assert.ok(!JSON.stringify([r, progress, await call(sdk, 'operations')]).includes(dir));
        assert.deepEqual(await call(sdk, 'cancelInstall', { requestId }), { status: 'not-running' });
        await sdkOK(sdk, 'shutdown');
      } finally {
        await sdk.close();
      }
    });
    if (process.env.DSH_TEST_PNPM_NODE && process.env.DSH_TEST_PNPM_SCRIPT) {
      add('hands off a real local pnpm installation to ' + other[0], async ({ dir, launch }) => {
        const options = {
          ...enabled,
          DSH_LESSON_PNPM_NODE: process.env.DSH_TEST_PNPM_NODE,
          DSH_LESSON_PNPM_SCRIPT: process.env.DSH_TEST_PNPM_SCRIPT,
        };
        await writeFile(
          join(dir, 'package.json'),
          JSON.stringify({ name: 'dsh-profile-test', private: true, dsh: { profile: { bundles: [] } } })
        );
        await inertArchive(dir);
        const sdk = await launch(port, {}, options);
        try {
          for (const spec of [
            '../stock.tgz',
            'stock',
            'file:///tmp/stock.tgz',
            '--help',
            'https://example.org/stock.tgz',
          ]) {
            const r = await sdk.request('pluginManager/installBundle', { spec });
            assert.equal(r.error?.message, 'gateway/bad-request');
          }
          const ref = await call(sdk, 'inspect', { spec: 'stock.tgz' });
          assert.deepEqual(ref, { status: 'accepted', kind: 'tarball', bundle: null, registry: null });
          const r = await call(sdk, 'installBundle', { spec: 'stock.tgz', enabled: false, requestId: 'shop' });
          assert.deepEqual(
            [r.bundle, r.version, r.application, r.changed],
            ['stock', '1.0.0', 'restart-required', true]
          );
          assert.ok(!JSON.stringify([r, await call(sdk, 'operations')]).includes(dir));
          await sdkOK(sdk, 'shutdown');
        } finally {
          await sdk.close();
        }
        const next = await launch(other, {}, options);
        try {
          const bundles = await call(next, 'listBundles');
          const stock = bundles.find((b) => b.name === 'stock');
          assert.deepEqual([stock.enabled, stock.installed, stock.rows[0].rowId], [false, true, 'inventory']);
          assert.ok(!JSON.stringify(bundles).includes(dir));
          const r = await call(next, 'removeBundle', { name: 'stock' });
          assert.deepEqual([r.changed, r.application], [true, 'restart-required']);
          assert.equal(
            (await call(next, 'listBundles')).some((x) => x.name === 'stock'),
            false
          );
          await sdkOK(next, 'shutdown');
        } finally {
          await next.close();
        }
      });
    }

    add('is opt-in and ignores plugin text when absent', async ({ dir, launch, requests }) => {
      await prepareShop(dir);
      const sdk = await launch(port);
      try {
        const res = await sdk.request('pluginManager/listPlugins', {});
        assert.match(res.error?.message ?? '', /unknown DeepSeek Harness SDK runtime method/);
        await ask(sdk, 'opt', '@[货架](dsh-plugin:extra)');
        assert.ok(!onlyText(requests[0]).includes('<referenced-plugins>'));
        await sdkOK(sdk, 'shutdown');
      } finally {
        await sdk.close();
      }
    });
    add('keeps live state until ' + other[0] + ' reopens the profile', async ({ dir, launch, path }) => {
      await prepareShop(dir);
      const a = await launch(port, {}, enabled);
      try {
        const items = await call(a, 'listBundles');
        const row = items.find((v) => v.name === 'extra');
        assert.deepEqual([row.installed, row.enabled, row.removable, row.update], [true, true, true, 'registry']);
        assert.ok(
          !JSON.stringify(items).includes(dir) &&
            !JSON.stringify(items).includes('plugin.mjs') &&
            !JSON.stringify(items).includes('orchard-label')
        );
        assert.equal((await read(a)).enabled, true);
        const first = await set(a, false);
        assert.deepEqual(
          [first.changed, first.application, first.restartReason],
          [true, 'restart-required', 'no-hmr']
        );
        assert.equal((await set(a, false)).changed, false);
        assert.equal((await read(a)).enabled, true);
        const saved = parse(await readFile(path, 'utf8'));
        assert.deepEqual(saved.at(-1), { id: 'stock', disabled: true });
        assert.equal(saved[0].id, 'agent-default-model');
        await sdkOK(a, 'shutdown');
      } finally {
        await a.close();
      }
      const b = await launch(other, {}, enabled);
      try {
        assert.equal((await read(b)).enabled, false);
        assert.equal((await set(b, true)).changed, true);
        assert.equal(parse(await readFile(path, 'utf8')).length, 1);
        await sdkOK(b, 'shutdown');
      } finally {
        await b.close();
      }
    });
    add(
      'refuses protected edits and keeps the operation trail free of raw input',
      async ({ dir, launch, path }) => {
        await prepareShop(dir);
        const before = await readFile(path, 'utf8');
        const sdk = await launch(port, {}, enabled);
        try {
          const refuse = await call(sdk, 'setPluginEnabled', { entryId: 'include:manager', enabled: false });
          assert.equal(refuse.error.code, 'management-required');
          const bad = await sdk.request('pluginManager/setPluginEnabled', {
            entryId: 'include:stock',
            enabled: 'no',
          });
          assert.equal(bad.error?.message, 'gateway/bad-request');
          const unknown = await call(sdk, 'setPluginEnabled', {
            entryId: 'missing/private-input.mov',
            enabled: true,
          });
          assert.equal(unknown.error.code, 'unknown-plugin');
          assert.ok(!JSON.stringify(unknown).includes('private-input'));
          const remove = await call(sdk, 'removeBundle', { name: 'extra' });
          assert.equal(remove.error.code, 'stop-profile');
          const events = await call(sdk, 'operations');
          assert.deepEqual(
            events.map((e) => e.phase),
            ['started', 'settled', 'started', 'settled', 'started', 'settled']
          );
          assert.equal(events[2].target, null);
          assert.ok(!JSON.stringify(events).includes('private-input'));
          assert.equal(await readFile(path, 'utf8'), before);
          await sdkOK(sdk, 'shutdown');
        } finally {
          await sdk.close();
        }
      }
    );
    add(
      'writes one bounded recall and ' + other[0] + ' replays it without re-expansion',
      async ({ dir, launch, requests }) => {
        await prepareShop(dir);
        const a = await launch(port, {}, enabled);
        const id = 'orchard';
        try {
          await ask(a, id, '请检查 @[货架](dsh-plugin:extra) @[重复](dsh-plugin:extra) @[未知](dsh-plugin:absent)');
          const events = sdkEvents(a.frames, id).filter((e) => e.type === 'user/message');
          const recalls = events.filter((e) => e.data.source.kind === 'plugin-reference');
          assert.equal(recalls.length, 1);
          const value = recalls[0].data;
          assert.deepEqual(value.source, {
            kind: 'plugin-reference',
            form: 'recall',
            version: 1,
            packages: [
              { packageName: 'extra', label: '货架' },
              { packageName: 'absent', label: '未知' },
            ],
          });
          const text = value.content[0].text;
          const visible = JSON.parse(text.split('<referenced-plugins>')[1].split('</referenced-plugins>')[0]);
          assert.equal(visible.plugins[0].rows[0].enabled, true);
          assert.equal(visible.plugins[1].error, 'not a bundle in this profile');
          assert.ok(!text.includes('orchard-label') && !text.includes('plugin.mjs') && !text.includes(dir));
          assert.equal(onlyText(requests[0]).split('<referenced-plugins>').length, 2);
          await sdkOK(a, 'shutdown');
        } finally {
          await a.close();
        }
        const b = await launch(other, {}, enabled);
        try {
          await sdkOK(b, 'session/resume', { sessionId: id });
          await send(b, id);
          const shared = onlyText(requests.at(-1));
          assert.equal(shared.split('<referenced-plugins>').length, 2);
          assert.ok(!shared.includes('orchard-label'));
          await sdkOK(b, 'shutdown');
        } finally {
          await b.close();
        }
      }
    );
    add('binds a version exemption to both exact versions', async ({ dir, launch }) => {
      await prepareShop(dir);
      const sdk = await launch(port, {}, enabled);
      try {
        const request = { packageVersion: 'extra@1.0.0', runtimeVersion: '0.2.3-alpha.3', enabled: true };
        assert.equal((await call(sdk, 'setVersionExemption', request)).application, 'failed');
        assert.equal((await call(sdk, 'setVersionExemption', { ...request, acceptRisk: true })).changed, true);
        assert.deepEqual((await call(sdk, 'listVersionExemptions')).exemptions, {
          'extra@1.0.0': ['0.2.3-alpha.3'],
        });
        assert.equal((await call(sdk, 'setVersionExemption', { ...request, enabled: false })).changed, true);
        assert.deepEqual((await call(sdk, 'listVersionExemptions')).exemptions, {});
        await sdkOK(sdk, 'shutdown');
      } finally {
        await sdk.close();
      }
    });
  }
}
