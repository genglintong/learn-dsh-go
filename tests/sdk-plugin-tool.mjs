import assert from 'node:assert/strict';
import { mkdir, writeFile } from 'node:fs/promises';
import { inertArchive } from './plugin-archive.mjs';
import { test } from 'node:test';
import { setTimeout as delay } from 'node:timers/promises';
import { join } from 'node:path';
import { prepareShop } from './sdk-plugin-host.mjs';

const enable = `- insert:
    - id: plugin-manager
      name: '@deepseek-ai/dsh-plugin-manager'
    - id: tool-plugin-manager
      name: '@deepseek-ai/dsh-plugin-manager/tools'
`;
const permission = `- insert:
    - id: bash-sandbox
      name: "@deepseek-ai/dsh-bash-sandbox"
    - id: approval
      name: "@deepseek-ai/dsh-user-approval"
    - id: permission
      name: "@deepseek-ai/dsh-permission-presets"
      config:
        defaultPreset: fixture-read
        presets:
          fixture-read: {sandbox: read-only, approval: ask}
          fixture-write: {sandbox: workspace-write, approval: ask}
`;

const name = 'plugin_manager';
const input = (id, action, options = {}) => ({ type: 'tool_use', id, name, input: { action, ...options } });
const read = (result) => {
  assert.equal(!!result.message.isError, false);
  return JSON.parse(result.message.content[0].text);
};
const hasSecrets = (row) => {
  if (!row || typeof row !== 'object') return false;
  return Object.keys(row).some(
    (key) => ['meta', 'config', 'directory', 'listedByDefault', 'update'].includes(key) || hasSecrets(row[key])
  );
};

export function registerPluginTool({ projectPorts, projectDeadline, withProject, sdkOK }) {
  for (const port of projectPorts) {
    const original = port[0] === 'Original';
    const fixture =
      (policy = '') =>
      async (root) => {
        if (original) return enable + policy;
        await prepareShop(join(root, 'demo-profile'));
        return policy;
      };
    function run(label, body, policy = '', options = {}) {
      test('SDK plugin tool ' + port[0] + ' ' + label, projectDeadline(port), (t) =>
        withProject(t, port, fixture(policy), (state) => body(state, t), {
          controller: !original,
          fixturePlugins: !original,
          ...options,
        })
      );
    }
    run('publishes a bounded inventory without profile metadata', async ({ batch, requests, shutdown }) => {
      const [a, b, c, d, e] = await batch([
        input('first', 'list_plugins', { limit: 1 }),
        input('next', 'list_plugins', { offset: 1, limit: 1 }),
        input('empty', 'list_bundles', { offset: 99999 }),
        input('bundles', 'list_bundles', { limit: 1 }),
        input('compat', 'list_version_exemptions'),
      ]);
      const def = requests[0].body.tools.find((t) => t.name === name);
      assert.ok(def?.description.includes('requires danger-full-access'));
      assert.deepEqual(def.input_schema.required, ['action']);
      assert.deepEqual(def.input_schema.properties.action.enum, [
        'list_plugins',
        'list_bundles',
        'set_plugin',
        'set_bundle',
        'install_bundle',
        'remove_bundle',
        'list_version_exemptions',
        'set_version_exemption',
      ]);
      assert.deepEqual(def.input_schema.properties.approvedBuilds.items, { type: 'string' });
      const [first, next, empty, bundles, compat] = [a, b, c, d, e].map(read);
      assert.equal(first.entries.length, 1);
      assert.equal(first.nextOffset, 1);
      assert.ok(first.total >= 2);
      assert.equal(next.total, first.total);
      assert.notEqual(first.entries[0].entryId, next.entries[0].entryId);
      assert.deepEqual(empty, { entries: [], total: bundles.total, nextOffset: null });
      assert.ok(Array.isArray(bundles.entries[0].rows));
      assert.equal(hasSecrets([first, next, bundles]), false);
      assert.equal(JSON.stringify([first, next, bundles]).includes('orchard-label'), false);
      assert.equal(compat.runtimeVersion, '0.2.3-alpha.3');
      assert.deepEqual(compat.exemptions, {});
      assert.deepEqual(compat.warnings, []);
      await shutdown();
    });

    run('separates argument failures from a manager decision', async ({ batch, shutdown }) => {
      const outputs = await batch([
        input('low', 'list_plugins', { offset: -1 }),
        input('frac', 'list_plugins', { offset: 0.5 }),
        input('max', 'list_bundles', { limit: 101 }),
        input('zero', 'list_plugins', { limit: 0 }),
        input('switch', 'set_plugin'),
        input('bundle', 'set_bundle'),
        input('install', 'install_bundle'),
        input('remove', 'remove_bundle'),
        input('exemption', 'set_version_exemption'),
        input('unknown', 'set_plugin', { target: 'unknown', enabled: false }),
        input('risk', 'set_version_exemption', {
          target: 'fruit@1.0.0',
          enabled: true,
          runtimeVersion: '0.2.3-alpha.3',
        }),
      ]);
      for (const x of outputs.slice(0, 9)) {
        assert.deepEqual(x.error, { name: 'ToolArgsError', code: 'INVALID_ARGS' });
        assert.match(x.message.content[0].text, /^Error: invalid arguments: (offset must be|target)/);
      }
      const failure = read(outputs[9]);
      assert.equal(failure.application, 'failed');
      assert.equal(failure.error.code, 'unknown-plugin');
      assert.equal(failure.nextStep, 'Call list_plugins and retry with an exact entryId.');
      assert.equal(failure.changed, false);
      const risk = read(outputs[10]);
      assert.equal(risk.application, 'failed');
      assert.ok(risk.nextStep);
      await shutdown();
    });
    for (const preset of ['fixture-read', 'fixture-write'])
      run(
        'asks even on a list and never promotes ' + preset,
        async ({ batch, sdk, shutdown }, t) => {
          let n = 0;
          for (const outcome of ['rejected', 'allowed-once', 'cancelled', 'unavailable', 'rejected']) {
            const call = input('choice' + n++, 'list_plugins', { limit: 1 });
            const start = sdk.frames.length;
            const pending = batch([call]);
            const early = pending.then(() => {
              throw new Error('tool finished without approval');
            });
            const signal = AbortSignal.any([t.signal, AbortSignal.timeout(5000)]);
            let req;
            while (!(req = sdk.frames.slice(start).find((x) => x.method === 'approval/request')))
              await Promise.race([delay(10, undefined, { signal }), early]);
            assert.equal(req.params.toolName, call.name);
            assert.equal(req.params.callId, call.id);
            assert.match(
              req.params.reason,
              /danger-full-access.*plugin_manager.*list_plugins.*outside the workspace sandbox/
            );
            sdk.reply(req.id, { result: { outcome } });
            const [result] = await pending;
            if (outcome === 'allowed-once') assert.equal(read(result).nextOffset, 1);
            else
              assert.deepEqual(result.error, {
                name: 'SandboxEscalationError',
                code: 'SANDBOX_ESCALATION_' + outcome.toUpperCase(),
              });
          }
          await shutdown();
        },
        permission.replace('defaultPreset: fixture-read', 'defaultPreset: ' + preset),
        { approvalRequests: true }
      );
    run(
      'does not turn a missing approval channel into access',
      async ({ batch, shutdown }) => {
        const [reply] = await batch([input('no-channel', 'list_plugins')]);
        assert.equal(reply.error?.code, 'SANDBOX_ESCALATION_UNAVAILABLE');
        await shutdown();
      },
      permission
    );
    if (original) continue;
    const other = projectPorts.find((p) => p !== port && p[0] !== 'Original');
    if (process.env.DSH_TEST_PNPM_NODE && process.env.DSH_TEST_PNPM_SCRIPT) {
      test(
        'SDK plugin tool ' + port[0] + ' installs an inert archive and lets ' + other[0] + ' remove it',
        { timeout: 30000 },
        async (t) => {
          const prepare = async (root) => {
            const dir = join(root, 'demo-profile');
            await mkdir(dir);
            await writeFile(
              join(dir, 'package.json'),
              JSON.stringify({ name: 'dsh-local', private: true, dsh: { profile: { bundles: [] } } })
            );
            await inertArchive(dir);
            return '';
          };
          await withProject(
            t,
            port,
            prepare,
            async ({ root, batch, open, shutdown }) => {
              const [answer] = await batch([
                input('buy', 'install_bundle', { target: 'stock.tgz', enabled: false }),
              ]);
              const purchase = read(answer);
              assert.deepEqual(
                [purchase.changed, purchase.application, purchase.bundle, purchase.version],
                [true, 'restart-required', 'stock', '1.0.0']
              );
              assert.ok(purchase.nextStep.includes('restart DSH'));
              assert.ok(!JSON.stringify(purchase).includes(root));
              await shutdown();
              const next = await open(other);
              try {
                await next.resume();
                const [list, remove, after] = await next.batch([
                  input('inventory', 'list_bundles'),
                  input('sell', 'remove_bundle', { target: 'stock' }),
                  input('verify', 'list_bundles'),
                ]);
                const item = read(list).entries.find((row) => row.name === 'stock');
                assert.deepEqual([item.installed, item.enabled, item.rows[0].rowId], [true, false, 'inventory']);
                assert.equal(read(remove).changed, true);
                assert.equal(
                  read(after).entries.some((row) => row.name === 'stock'),
                  false
                );
                assert.ok(!JSON.stringify([list, remove, after]).includes(root));
                await next.shutdown();
              } finally {
                await next.sdk.close();
              }
            },
            { controller: true, fixturePlugins: 'archive' }
          );
        }
      );
    }

    run('shares writes with the host and returns restart instructions', async ({ batch, sdk, open, shutdown }) => {
      const [toggle, bulk, exempt, view, revoke, removed] = await batch([
        input('off', 'set_plugin', { target: 'include:stock', enabled: false }),
        input('both', 'set_bundle', { target: 'extra', enabled: true }),
        input('allow', 'set_version_exemption', {
          target: 'extra@1.0.0',
          runtimeVersion: '0.2.3-alpha.3',
          enabled: true,
          acceptRisk: true,
        }),
        input('read', 'list_version_exemptions'),
        input('revoke', 'set_version_exemption', {
          target: 'extra@1.0.0',
          runtimeVersion: '0.2.3-alpha.3',
          enabled: false,
        }),
        input('retain', 'remove_bundle', { target: 'core' }),
      ]);
      const off = read(toggle);
      assert.equal(off.application, 'restart-required');
      assert.equal(
        off.nextStep,
        'Tell the user to restart DSH to apply this change: this profile applies changes only at startup.'
      );
      // The bundle is already selected. Re-enabling it cannot undo an entry override.
      assert.equal(read(bulk).changed, false);
      assert.equal(read(exempt).changed, true);
      assert.equal(Object.keys(read(view).exemptions).length, 1);
      assert.equal(read(revoke).changed, true);
      assert.equal(read(removed).application, 'failed');
      assert.deepEqual((await sdkOK(sdk, 'pluginManager/listVersionExemptions', {})).exemptions, {});
      await shutdown();
      const next = await open(other);
      try {
        await next.resume();
        const [items, bundles] = await next.batch([
          input('rows', 'list_plugins'),
          input('selection', 'list_bundles'),
        ]);
        assert.equal(read(items).entries.find((row) => row.patchId === 'stock').enabled, false);
        assert.equal(read(bundles).entries.find((row) => row.name === 'extra').enabled, true);
        await next.shutdown();
      } finally {
        await next.sdk.close();
      }
    });
    run(
      'drops untrusted paths and unrelated fields before approval',
      async ({ batch, sdk, shutdown, events }, t) => {
        const call = input('private', 'install_bundle', {
          target: '../private-demo.tgz',
          registry: 'https://example.invalid/label',
          extra: 'private-demo',
        });
        const pending = batch([call]);
        const signal = AbortSignal.any([t.signal, AbortSignal.timeout(5000)]);
        let req;
        const early = pending.then(() => {
          throw new Error('approval was skipped');
        });
        while (!(req = sdk.frames.find((x) => x.method === 'approval/request')))
          await Promise.race([delay(10, undefined, { signal }), early]);
        assert.match(req.params.reason, /install_bundle/);
        assert.doesNotMatch(req.params.reason, /private-demo|example\.invalid/);
        sdk.reply(req.id, { result: { outcome: 'rejected' } });
        assert.equal((await pending)[0].error.code, 'SANDBOX_ESCALATION_REJECTED');
        const asked = events().filter((e) => e.type === 'approval/asked');
        assert.equal(asked.length, 1);
        assert.doesNotMatch(JSON.stringify(asked), /private-demo|example\.invalid/);
        await shutdown();
      },
      permission,
      { approvalRequests: true }
    );

    run('does not open a registry or grant persistent scripts', async ({ batch, shutdown }) => {
      const replies = await batch([
        input('fetch', 'install_bundle', { target: 'fruit', registry: 'https://example.invalid' }),
        input('script', 'install_bundle', { target: 'fruit.tgz', approvedBuilds: ['fruit'] }),
        input('path', 'install_bundle', { target: '../fruit.tgz' }),
        input('unknown', 'set_plugin', { target: '../private-demo', enabled: false }),
      ]);
      for (const r of replies.slice(0, 3)) assert.equal(r.error?.code, 'INVALID_ARGS');
      assert.equal(read(replies[3]).target, '');
      assert.ok(!JSON.stringify(read(replies[3])).includes('private-demo'));
      await shutdown();
    });
    run(
      'keeps the published host service separate from the model tool',
      async ({ batch, requests, sdk, shutdown }) => {
        await batch([input('hidden', 'list_plugins')]);
        assert.ok(!requests[0].body.tools?.some((t) => t.name === name));
        assert.ok((await sdkOK(sdk, 'pluginManager/listPlugins', {})).some((v) => v.patchId === 'stock'));
        await shutdown();
      },
      '',
      { fixturePlugins: 'no-tool' }
    );
  }
}
