import assert from 'node:assert/strict';
import { readFile, symlink } from 'node:fs/promises';
import { join } from 'node:path';
import { parse } from 'yaml';
import { boot, method, home, dir, path, data, setup, m, events, close } from './plugin-test-host.mjs';
const eq = assert.deepEqual;
const f = JSON.parse(await readFile(new URL('./fixtures/compatibility.json', import.meta.url), 'utf8'));
const policy = join(dir, 'compatibility.json'),
  version = '0.2.3-alpha.3',
  item = { name: 'fruit', version: '1.2.0' };
const inspect = async () => parse(await readFile(path, 'utf8'));
const plugin = async () => (await m.listPlugins()).find((x) => x.entryId === 'include:managed');
const toggle = (v) => m.setPluginEnabled('include:managed', v);
const check = (r, change, err) => {
  eq(r.changed, change);
  eq(r.error?.code, err);
  eq(r.application, err ? 'failed' : 'restart-required');
  eq(r.restartReason, err ? undefined : 'no-hmr');
};
const look = async (name) => (await m.listBundles()).find((b) => b.name === name);
const cases = {
  async Platform() {
    boot.assertBundlePlatform(undefined, 'linux', { env: {}, osRelease: 'desktop' });
    for (const [platform, allow, wsl, want] of f.platform) {
      let got = 'ok';
      try {
        boot.assertBundlePlatform(allow, platform, { env: {}, osRelease: wsl ? '5.1-Microsoft' : 'desktop' });
      } catch (e) {
        got = e instanceof boot.UnsupportedBundlePlatformError ? 'unsupported' : 'invalid';
      }
      eq(got, want);
    }
  },
  async Range() {
    eq(boot.getDshRuntimeVersion(), version);
    for (const [v, q, ok] of f.range)
      eq(!boot.evaluatePluginCompatibility({ ...item, engines: { dsh: q } }, {}, v), ok);
    for (const key of f.stable) boot.validatePluginVersionExemption(key, version);
    for (const key of f.invalidKeys) assert.throws(() => boot.validatePluginVersionExemption(key, version));
  },
  async Requirements() {
    const deps = { '@deepseek-ai/dsh': 'workspace:*', '@deepseek-ai/dsh-tools': '^3', other: '9' };
    const manifest = { ...item, peerDependencies: deps };
    const result = {
      ...item,
      runtimeVersion: version,
      requirements: { '@deepseek-ai/dsh-tools': '^3' },
      exempted: false,
    };
    eq(boot.evaluatePluginCompatibility(manifest), result);
    eq(boot.evaluatePluginCompatibility(manifest, { 'fruit@1.2.0': [version] }), { ...result, exempted: true });
    eq(boot.evaluatePluginCompatibility({ ...manifest, engines: { dsh: '^0.2.0' } }), undefined);
    eq(boot.evaluatePluginCompatibility({ ...manifest, engines: { dsh: '>=4.0.0' } }), {
      ...result,
      requirements: { 'engines.dsh': '>=4.0.0' },
    });
    for (const bad of [
      { engines: { dsh: true } },
      { peerDependencies: { other: false } },
      { engines: { dsh: '6' } },
    ])
      assert.throws(() => boot.evaluatePluginCompatibility(bad));
  },
  async Exempt() {
    const key = '@shop/fruit@1.0.0';
    const set = (v, b, ok) => boot.setProfileVersionExemption(dir, key, v, b, ok);
    await assert.rejects(() => set(version, true, false));
    await assert.rejects(() => set('9.0.0', true, true));
    eq(boot.readProfileCompatibility(dir), { exemptions: {}, warnings: [], rewritable: true });
    for (let i = 0; i < 2; i++) await set(version, true, true);
    eq(JSON.parse(await readFile(policy, 'utf8')), { [key]: [version] });
    await data(policy, { [key]: [version, '2.0.0'] });
    await set('2.0.0', false, false);
    eq(boot.readProfileVersionExemptions(dir), { [key]: [version] });
    await set(version, false, false);
    eq(boot.readProfileVersionExemptions(dir), {});
  },
  async Records() {
    const good = { 'fruit@1.2.0': [version] };
    await data(policy, { ...good, ignored: [version], 'stock@1.0.0': ['1'] });
    let r = boot.readProfileCompatibility(dir);
    eq(r.rewritable, false);
    eq(r.warnings.length, 2);
    eq(r.exemptions, good);
    for (const raw of [await readFile(policy, 'utf8'), '[', 'null', '[]']) {
      await data(policy, raw);
      r = boot.readProfileCompatibility(dir);
      eq(r.rewritable, false);
      await assert.rejects(() => boot.setProfileVersionExemption(dir, 'fruit@1.2.0', version, false, false));
      eq(await readFile(policy, 'utf8'), raw);
    }
  },
  async Toggle() {
    await setup();
    eq((await plugin()).patchId, 'managed');
    check(await toggle(true), false);
    check(await toggle(false), true);
    eq(await inspect(), [{ id: 'managed', disabled: true }]);
    eq((await plugin()).enabled, true);
    check(await toggle(false), false);
    check(await toggle(true), true);
    eq(await inspect(), []);
    assert.match(await readFile(path, 'utf8'), /basket/);
  },
  async Preserve() {
    await setup();
    await data(path, '# merchant\n- id: managed\n  config: { price: 3 }\n- id: other\n  disabled: false\n');
    check(await toggle(false), true);
    check(await toggle(true), true);
    eq(await inspect(), [
      { id: 'managed', config: { price: 3 }, disabled: false },
      { id: 'other', disabled: false },
    ]);
    assert.match(await readFile(path, 'utf8'), /merchant/);
  },
  async Inherited() {
    await setup();
    await data(path, '- id: managed\n  disabled: true\n# customer\n- id: managed\n  disabled: false\n');
    check(await toggle(false), true);
    eq(await inspect(), [{ id: 'managed', disabled: true }]);
    assert.match(await readFile(path, 'utf8'), /customer/);
    await data(path, '- id: managed\n  name: other\n  disabled: true\n');
    check(await toggle(false), true);
    eq(await inspect(), [
      { id: 'managed', name: 'other', disabled: true },
      { id: 'managed', disabled: true },
    ]);
  },
  async Protected() {
    await setup();
    for (const [id, err] of [
      ['missing', 'unknown-plugin'],
      ['include', 'unaddressable'],
      ['include:manager', 'management-required'],
    ])
      check(await m.setPluginEnabled(id, false), false, err);
    check(await m.setBundleEnabled('core', false), false, 'management-required');
    eq(await inspect(), []);
  },
  async Rows() {
    await setup();
    const a = await look('extra'),
      b = await look('core');
    eq(
      [a.name, a.installed, a.enabled, a.removable, a.availability, a.update],
      ['extra', true, true, true, 'profile', 'registry']
    );
    eq(
      a.rows.map((r) => [r.rowId, r.entryId]),
      [['managed', 'include:managed']]
    );
    eq([b.installed, b.removable, b.readOnlyReason], [false, false, 'management-required']);
    await data(join(dir, 'node_modules/extra/cordis.patch.yml'), [
      {
        insert: [
          { id: 'managed', name: './plugin.mjs' },
          { id: 'shelf', name: 'cordis:group', group: true, config: [{ id: 'inside', name: 'cordis:item' }] },
        ],
      },
      { id: 'base', disabled: true },
      { id: 'base', disabled: false },
      { id: 'managed', disabled: true },
    ]);
    const row = await look('extra');
    eq(
      row.rows.map((r) => r.rowId),
      ['managed', 'inside']
    );
    eq(row.overrides, ['base']);
  },
  async Select() {
    await setup();
    const use = (b) => m.setBundleEnabled('extra', b);
    check(await use(false), true);
    eq((await look('extra')).enabled, false);
    eq((await plugin()).readOnlyReason, 'unaddressable');
    check(await use(false), false);
    check(await use(true), true);
    eq((await plugin()).patchId, 'managed');
    eq(JSON.parse(await readFile(join(dir, 'package.json'), 'utf8')).dsh.profile.bundles, ['core', 'extra']);
  },
  async Version() {
    await setup();
    const file = join(dir, 'node_modules/extra/package.json');
    await data(file, { ...JSON.parse(await readFile(file, 'utf8')), engines: { dsh: '>=7.0.0' } });
    eq((await look('extra')).error.code, 'incompatible-version');
    check(await m.setBundleEnabled('extra', false), true);
    check(await m.setBundleEnabled('extra', true), false, 'incompatible-version');
    const allow = (enabled, risk) => m.setVersionExemption('extra@1.0.0', version, enabled, risk);
    check(await allow(true, false), false, 'operation-error');
    check(await allow(true, true), true);
    check(await m.setBundleEnabled('extra', true), true);
    eq((await look('extra')).error, undefined);
    eq((await m.listVersionExemptions()).exemptions, { 'extra@1.0.0': [version] });
    check(await allow(false, false), true);
  },
  async Removal() {
    await setup();
    check(await m.removeBundle('core'), false, 'not-removable');
    check(await m.removeBundle('extra'), false, 'stop-profile');
    check(await m.setBundleEnabled('extra', false), true);
    check(await m.removeBundle('extra'), false, 'stop-profile');
    eq((await look('extra')).installed, true);
  },
  async Operation() {
    await setup();
    await toggle(false);
    await m.setPluginEnabled('/private-input.mov', false);
    await m.setBundleEnabled('extra', false);
    eq(
      events.map((e) => [e.phase, e.reason, e.target]),
      [
        ['started', 'plugin', 'include:managed'],
        ['settled', 'plugin', 'include:managed'],
        ['started', 'plugin', null],
        ['settled', 'plugin', null],
        ['started', 'bundle', 'extra'],
        ['settled', 'bundle', 'extra'],
      ]
    );
    for (let i = 0; i < events.length; i += 2) eq(events[i].id, events[i + 1].id);
    eq(events[3].errorCode, 'unknown-plugin');
    eq(events[5].version, '1.0.0');
    assert.ok(!JSON.stringify(events).includes('private-input'));
  },
  async Boundary() {
    await setup();
    await data(join(home, 'outside'), '[]\n');
    const alt = join(dir, 'node_modules/extra/outside.yml');
    await symlink(join(home, 'outside'), alt);
    await data(join(dir, 'node_modules/extra/package.json'), {
      name: 'extra',
      version: '1.0.0',
      dsh: { bundle: { patch: 'outside.yml' } },
    });
    check(await m.setBundleEnabled('extra', true), false, 'operation-error');
    eq((await look('extra')).rows, []);
    assert.ok(!JSON.stringify(await m.listPublicBundles()).includes(dir));
  },
  async Snapshot() {
    await setup();
    const before = await m.listPlugins();
    before[1].enabled = false;
    eq((await m.listPlugins())[1].enabled, true);
    const copy = await m.listBundles();
    copy.find((b) => b.name === 'extra').rows.length = 0;
    eq((await look('extra')).rows.length, 1);
    const a = await m.listPublicBundles();
    assert.ok(!JSON.stringify(a).includes('plugin.mjs'));
    assert.ok(!JSON.stringify(a).includes('node_modules'));
  },
};
try {
  await cases[method]();
  console.log('ok');
} catch (e) {
  console.error(
    e?.code ?? e?.name,
    e?.stack
      ?.split('\n')
      .filter((v) => v.includes('peer.mjs:'))
      .map((v) => v.match(/peer.mjs:\d+/)?.[0] ?? '')
      .join(' ')
  );
  process.exitCode = 1;
} finally {
  await close();
}
