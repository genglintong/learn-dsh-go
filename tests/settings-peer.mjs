import assert from 'node:assert/strict';
import { component } from './official-component.mjs';
import { mkdtemp, mkdir, readFile, realpath, writeFile, rm, stat } from 'node:fs/promises';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { setTimeout as wait } from 'node:timers/promises';
const [port, method] = process.argv.slice(2),
  real = port === 'Original';
const fixture = JSON.parse(await readFile(new URL('./fixtures/settings.json', import.meta.url), 'utf8'));
const home = await realpath(await mkdtemp(join(tmpdir(), 'dsh-form-'))),
  dir = join(home, 'profiles', 'test'),
  patchPath = join(dir, 'cordis.patch.yml'),
  legacy = join(home, 'settings.yaml');
let s, ctrl, redactSecrets, close, entry, configure, editor, register;
const pick = () => s.describe({ redactSecrets: true }).find((v) => v.ns === 'probe');
const ns = 'probe';
const expand = ({ uid, refs }) => {
  const walk = (i) => {
    const n = { ...refs[i] };
    if (n.dict) n.dict = Object.fromEntries(Object.entries(n.dict).map(([k, v]) => [k, walk(v)]));
    for (const k of ['inner', 'sKey']) if (n[k]) n[k] = walk(n[k]);
    if (n.list) n.list = n.list.map(walk);
    return n;
  };
  return walk(uid);
};
const paths = (items) => items.map((v) => (v.set ? '+' : '-') + v.path.join('/')).sort();
const startOriginal = async () => {
  const get = (name) => component(process.env.DSH_TEST_AUTH_ROOT, name);
  const [
    { default: z },
    boot,
    { default: editorPlugin },
    { default: model },
    { default: settings, redactSecrets: redact },
    { SettingsController },
  ] = await Promise.all(
    [
      'schemastery',
      'dsh-app-boot',
      'dsh-config-editor',
      'dsh-agent-default-model',
      'dsh-settings',
      'dsh-api-settings-controller',
    ].map(get)
  );
  const build = ({ type, dict, inner, meta }) => {
    let n =
      type === 'object'
        ? z.object(Object.fromEntries(Object.entries(dict).map(([k, v]) => [k, build(v)])))
        : inner
          ? z[type](build(inner))
          : z[type]();
    for (const [k, v] of Object.entries(meta)) n = k === 'volatile' || k === 'required' ? n[k]() : n[k](v);
    return n;
  };
  const name = 'store-bundle',
    filename = boot.PROFILE_PATCH_FILENAME;
  const profile = {
    name: 'test',
    startedBundles: [name],
    dir,
    patchPath,
    installAnchor: join(home, 'package.json'),
    cwd: home,
    home,
    overlayPaths: [],
  };
  const bundle = [
    { id: 'config-editor', name: 'cordis:editor' },
    { id: 'settings', name: 'cordis:settings' },
    { id: ns, name: 'cordis:probe', config: fixture.config },
    { id: 'agent-default-model', name: 'cordis:model', config: fixture.initial },
    { id: 'ui-settings', name: 'cordis:ui', config: { score: 1 } },
  ];
  boot.initProfile(dir, [name]);
  const location = join(dir, 'node_modules', name);
  await mkdir(location, { recursive: true });
  await writeFile(profile.installAnchor, JSON.stringify({ name: 'local-installation' }));
  await writeFile(
    join(location, 'package.json'),
    JSON.stringify({ name, version: '1.0.0', dsh: { bundle: { patch: filename } } })
  );
  await writeFile(join(location, filename), JSON.stringify([{ insert: bundle }]));
  await writeFile(join(dir, 'cordis.yml'), '[]\n');
  const ctx = await boot.boot('test', join(dir, 'cordis.yml'), boot.readProfilePatches('test', profile), (c) => {
    c.provide('profileContext', profile);
    c.provide('appReady', {
      onReady: (fn) => {
        fn();
        return () => {};
      },
    });
    Object.assign(c.loader.builtins, {
      editor: editorPlugin,
      model,
      settings,
      probe: { name: 'probe', Config: build(fixture.schema), apply() {} },
      ui: { name: 'ui', Config: z.object({ score: z.number().volatile() }), apply() {} },
    });
  });
  close = () => ctx.fiber.dispose();
  s = ctx.settings;
  redactSecrets = redact;
  ctrl = Object.create(SettingsController.prototype);
  Object.defineProperty(ctrl, 'ctx', { value: ctx });
  entry = () => ctx.configEditor.entries().find((e) => e.options.id === ns);
  configure = (auto) => s.configure({ auto }, entry().fiber);
};
const startCourse = async () => {
  const { ConfigEditor } = await import('../dist/ts/profile.js');
  const mod = await import('../dist/ts/settings.js');
  redactSecrets = mod.redactSecrets;
  await mkdir(dir, { recursive: true });
  editor = await ConfigEditor.open({
    dir,
    bundle: [
      { id: ns, name: 'probe', config: fixture.config },
      { id: 'agent-default-model', name: 'model', config: fixture.initial },
      { id: 'ui-settings', name: 'ui', config: { score: 1 } },
    ],
  });
  s = new mod.SettingsForms(editor);
  register = () => s.register(ns, fixture.schema);
  register();
  s.register('agent-default-model', fixture.model);
  s.configure('agent-default-model', false);
  s.register('ui-settings', { type: 'object', dict: { score: { type: 'number', meta: { volatile: true } } } });
  ctrl = new mod.SettingsController(s);
  entry = () => editor.find(ns);
  configure = (auto) => s.configure(ns, auto);
  close = async () => {
    s.close();
    await editor.close();
  };
  if (method === 'Legacy') await s.importLegacy(home);
};
const eq = assert.deepEqual;
const scenarios = {
  async Forms() {
    const d = pick();
    eq([d.ns, d.autoGenerate, d.revision, d.applies], [ns, true, 0, 'live']);
    eq(s.describe().find((v) => v.ns === 'agent-default-model').autoGenerate, false);
    eq(d.value, fixture.base);
    eq(d.base, fixture.base);
    eq(d.user, {});
    eq(expand(d.schema), fixture.clean);
    eq(paths(d.secrets), paths(fixture.secretPaths));
    d.value.page.accent = 'purple';
    eq(pick().value, fixture.base);
    await s.update(ns, { wrap: 'paper' }, 0);
    const changed = pick();
    assert.doesNotMatch(JSON.stringify(changed), /paper|ribbon|foil|closed/);
    eq(changed.value, fixture.base);
    eq(changed.revision, 1);
  },
  async Layers() {
    await s.update(ns, { page: { accent: 'green' }, score: 6, tags: { b: 'bee' } }, 0);
    await s.update(ns, { score: 7 }, 1);
    eq(pick().user, { page: { accent: 'green' }, score: 7, tags: { a: 'a', b: 'bee' } });
    await s.replace(ns, { score: 5 }, 2);
    eq(pick().value, { ...fixture.base, score: 5 });
    eq(pick().base, fixture.base);
    eq(entry().options.config.page.host, 'closed');
    await s.mutate(ns, [{ op: 'unset', path: [] }], 3);
    eq(pick().user, {});
    eq(pick().value, fixture.base);
  },
  async Paths() {
    await s.mutate(ns, fixture.paths, 0);
    eq(pick().value, {
      page: { accent: 'red' },
      score: 4,
      tags: { a: 'a', b: 'extra' },
      tray: [{ name: 'pot' }, { name: 'cup' }],
    });
    eq(paths(pick().secrets), ['+tray/0/wrap', '+wrap', '-tray/1/wrap']);
    await s.mutate(ns, fixture.removed, 1);
    eq(pick().value, { ...fixture.base, tray: [{ name: 'cup' }] });
    await s.mutate(ns, [{ op: 'set', path: [], value: { ...fixture.config, page: { accent: 'amber' } } }], 2);
    eq(pick().value, { ...fixture.base, page: { accent: 'amber' } });
  },
  async Invalid() {
    const original = pick().value;
    for (const [mode, arg] of fixture.invalid) {
      await assert.rejects(() => s[mode](ns, arg));
      eq(pick().value, original);
      eq(pick().revision, 0);
    }
    for (const score of [Infinity, NaN, new Date()]) await assert.rejects(() => s.update(ns, { score }));
    const circular = {};
    circular.x = circular;
    await assert.rejects(() => s.update(ns, { tags: circular }));
    await assert.rejects(() => s.update('unknown', {}));
  },
  async Conflict() {
    const results = await Promise.allSettled([s.update(ns, { score: 9 }, 0), s.update(ns, { score: 10 }, 0)]);
    eq(results.filter((r) => r.status === 'fulfilled').length, 1);
    const error = results.find((r) => r.status === 'rejected').reason;
    eq([error.code, error.expected, error.actual], ['SETTINGS_CONFLICT', 0, 1]);
    await writeFile(
      patchPath,
      JSON.stringify([
        { id: ns, config: { page: { host: 'closed', accent: 'blue' }, score: 11, tags: { a: 'a' } } },
      ])
    );
    await assert.rejects(() => s.update(ns, { score: 12 }, 1), {
      code: 'SETTINGS_CONFLICT',
      expected: 1,
      actual: 2,
    });
    eq(pick().value.score, 11);
  },
  async Redact() {
    for (const { node, input, output, paths: expected } of fixture.redactions) {
      const clean = redactSecrets(node, input);
      eq(JSON.parse(JSON.stringify(clean.value)), output);
      eq(paths(clean.secrets), expected);
    }
  },
  async Policy() {
    eq(pick().autoGenerate, true);
    const first = configure(false);
    eq(pick().autoGenerate, false);
    eq(pick().revision, 0);
    assert.throws(() => configure(true));
    first();
    eq(pick().autoGenerate, true);
    const last = configure(false);
    first();
    eq(pick().autoGenerate, false);
    last();
    eq(pick().revision, 0);
    eq(pick().autoGenerate, true);
  },
  async Legacy() {
    for (let n = 0; n < 100 && s.describe().find((v) => v.ns === 'ui-settings').value.score !== 8; n++)
      await wait(20);
    eq(pick().value.score, 7);
    eq(s.describe().find((v) => v.ns === 'ui-settings').value.score, 8);
    assert.ok((await stat(legacy + '.imported')).isFile());
    await assert.rejects(() => stat(legacy), { code: 'ENOENT' });
    if (!real) {
      await writeFile(legacy, 'probe:\n  score: 9\n');
      await assert.rejects(() => s.importLegacy(home));
      eq(pick().value.score, 7);
    }
  },
  async Controller() {
    const d = ctrl.describe();
    eq([d.writable, d.hasDocument], [true, true]);
    eq(d.namespaces.find((v) => v.ns === ns).value, fixture.base);
    const u = await ctrl.update(ns, { score: 5 }, 0);
    eq(u.value.score, 5);
    await assert.rejects(() => ctrl.replace(ns, {}, 0), {
      code: 'settings/conflict',
      details: { ns, expected: 0, actual: 1 },
    });
    await assert.rejects(() => ctrl.update(ns, { score: 100 }, 1), { code: 'settings/rejected' });
    await assert.rejects(() => ctrl.update('', {}, 1), { code: 'gateway/bad-request' });
    const r = await ctrl.replace(ns, {}, 1);
    eq(r.value, fixture.base);
    eq((await ctrl.mutate(ns, fixture.paths, 2)).value.tray[0].name, 'pot');
    let opened = 0;
    const open = async (path) => {
      eq(path, patchPath);
      opened++;
    };
    if (real) Object.defineProperty(ctrl, 'openTextFile', { value: open });
    else ctrl.openTextFile = open;
    const signal = new AbortController();
    eq(await ctrl.openSettingsDocument(signal.signal), { opened: true });
    signal.abort();
    await assert.rejects(() => ctrl.openSettingsDocument(signal.signal), { code: 'gateway/cancelled' });
    eq(opened, 1);
  },
  async Lifecycle() {
    const events = [];
    s.onUpdated((name, rev) => {
      if (name === ns) events.push(rev);
    });
    pick();
    pick();
    await writeFile(patchPath, JSON.stringify([{ id: ns, disabled: true }]));
    await s.reload();
    eq(pick(), undefined);
    eq(pick(), undefined);
    await writeFile(patchPath, '[]');
    await s.reload();
    eq(pick().revision, 2);
    const dispose = configure(false);
    pick();
    dispose();
    pick();
    s.close();
    eq(s.describe(), []);
    eq(events, [0, 1, 2, 2, 2]);
  },
  async Concurrent() {
    pick();
    const outcomes = await Promise.allSettled(
      Array.from({ length: 12 }, (_, i) => s.update(ns, { score: i + 6 }, 0))
    );
    eq(outcomes.filter((r) => r.status === 'fulfilled').length, 1);
    eq(pick().revision, 1);
    await s.update(ns, JSON.parse('{"tags":{"__proto__":"paper","constructor":"foil"}}'), 1);
    eq(Object.hasOwn(pick().value.tags, '__proto__'), true);
    eq({}.paper, undefined);
  },
};
try {
  if (method === 'Legacy') await writeFile(legacy, 'probe:\n  score: 7\nui-developer-tools:\n  score: 8\n');
  await (real ? startOriginal() : startCourse());
  await scenarios[method]();
  console.log('ok');
} finally {
  await close?.();
  await rm(home, { recursive: true, force: true });
}
