import assert from 'node:assert/strict';
import test from 'node:test';
import { join } from 'node:path';
import { writeFile } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';
import { prepareShop } from './sdk-plugin-host.mjs';
import { registerComponent } from './register-component.mjs';

export function registerHMR() {
  registerComponent({
    pkg: 'plugin',
    peer: 'plugin-source',
    title: 'source reload',
    prefix: 'Source',
    methods: ['Commit', 'Import', 'Activation', 'Retry', 'Separate', 'Batch', 'Late'],
    extra: ['Watch'],
    originalArgs: ['--expose-internals'],
  });
  registerComponent({
    pkg: 'plugin',
    peer: 'plugin-hmr',
    title: 'live plugins',
    prefix: 'Live',
    methods: ['Toggle', 'Replace', 'Link', 'External', 'Drop', 'Broken', 'Required', 'Moved'],
    extra: ['Host', 'Reentrant'],
    originalArgs: ['--expose-internals'],
  });
  registerComponent({
    pkg: 'hmr',
    title: 'HMR',
    prefix: 'HMR',
    methods: [
      'Clock',
      'Snapshot',
      'Race',
      'Retained',
      'Resolve',
      'Importers',
      'Foreign',
      'Circular',
      'Ownership',
      'Exclusive',
      'Nested',
      'Watch',
      'Alias',
      'Coalesce',
      'Drain',
      'Missing',
      'Recovery',
    ],
    originalArgs: ['--expose-internals'],
  });
}
export function registerLiveSessions({ projectPorts, withProject, projectDeadline, sdkOK }) {
  for (const port of projectPorts.filter((p) => p[0] !== 'Original')) {
    const toggle = (sdk, enabled) =>
      sdkOK(sdk, 'pluginManager/setPluginEnabled', { entryId: 'include:tool-manager', enabled });
    const prepare = async (root) => {
      const dir = join(root, 'demo-profile');
      await prepareShop(dir);
      await writeFile(
        join(dir, 'node_modules', 'extra', 'cordis.patch.yml'),
        JSON.stringify([{ insert: [{ id: 'tool-manager', name: '@deepseek-ai/dsh-plugin-manager/tools' }] }])
      );
      return '';
    };
    const run = (label, fn) =>
      test('SDK live session ' + port[0] + ' ' + label, projectDeadline(port), (t) =>
        withProject(t, port, prepare, fn, { controller: true, fixturePlugins: 'hot' })
      );
    const list = (id) => ({ type: 'tool_use', id, name: 'plugin_manager', input: { action: 'list_plugins' } });
    run(
      'changes the next tool set in two sessions without a restart',
      async ({ batch, requests, sdk, shutdown }) => {
        const check = async (id, room, enabled) => {
          const index = requests.length;
          const [result] = await batch([list(id)], room);
          assert.equal(!!requests[index].body.tools?.some((t) => t.name === 'plugin_manager'), enabled);
          assert.equal(!result.message.isError, enabled);
        };
        await check('start', 'front', true);
        const off = await toggle(sdk, false);
        assert.deepEqual([off.application, off.changed, off.restartReason], ['applied', true, undefined]);
        await check('off', 'front', false);
        await check('other', 'side', false);
        const on = await toggle(sdk, true);
        assert.equal(on.application, 'applied');
        await check('again', 'side', true);
        await shutdown();
      }
    );
    run(
      'observes external patch writes and survives a temporarily invalid document',
      async ({ root, batch, sdk, shutdown }) => {
        const file = join(root, 'demo-profile', 'cordis.patch.yml');
        const wait = async (on) => {
          for (let i = 0; i < 120; i++) {
            const rows = await sdkOK(sdk, 'pluginManager/listPlugins', {});
            if (rows.some((row) => row.patchId === 'tool-manager' && row.enabled === on)) return;
            await delay(20);
          }
          assert.fail('did not consume the changed profile');
        };
        await writeFile(file, '- id: tool-manager\n  disabled: true\n');
        await wait(false);
        await writeFile(file, '- [unfinished\n');
        await delay(180);
        const [blocked] = await batch([list('still-off')]);
        assert.ok(blocked.message.isError);
        await writeFile(file, '[]\n');
        await wait(true);
        const [ok] = await batch([list('fixed')]);
        assert.ok(!ok.message.isError);
        await shutdown();
      }
    );
  }
}
