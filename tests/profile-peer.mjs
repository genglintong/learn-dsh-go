import { component } from './official-component.mjs';
import assert from 'node:assert/strict';
import { mkdtemp, mkdir, readFile, realpath, writeFile, rm, stat } from 'node:fs/promises';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { parse } from 'yaml';

const [, , port, method] = process.argv;
const original = port === 'Original';
const get = (name) => component(process.env.DSH_TEST_AUTH_ROOT, name);
const [boot, editor, model] = original
  ? await Promise.all(['dsh-app-boot', 'dsh-config-editor', 'dsh-agent-default-model'].map(get))
  : [await import('../dist/ts/profile.js')];
const filename = 'cordis.patch.yml';
const home = await realpath(await mkdtemp(join(tmpdir(), 'dsh-model-lab-')));
const dir = join(home, 'profiles', 'test'),
  name = 'store-bundle',
  patchPath = join(dir, filename);
const profile = {
  name: 'test',
  startedBundles: [name],
  dir,
  patchPath,
  installAnchor: join(home, 'package.json'),
  cwd: home,
  home,
  overlayPaths: [],
  telemetryDisabledEnv: undefined,
};
const initial = { provider: 'sample', model: 'store', reasoningEffort: 'low' };
const next = { provider: 'sample', model: 'new' };
const defaults = 'agent-default-model';
const row = (id, options = {}) => ({ id, name: 'cordis:probe', config: options });
const bundle = [
  { id: 'config-editor', name: 'cordis:editor' },
  { id: defaults, name: 'cordis:model', config: initial },
  row('shelf', { label: 'base' }),
  { ...row('closed'), disabled: true },
];
let ctx;
const read = () => readFile(patchPath, 'utf8');
const start = async () => {
  if (!original) {
    const editor = await boot.ConfigEditor.open({
      dir,
      bundle,
      home,
      overlays: profile.overlayPaths,
      validate(entry) {
        if (entry.config?.invalid) throw Error('invalid row');
      },
      activate(entry) {
        if (entry.config?.fail) throw Error('activation');
      },
    });
    ctx = {
      configEditor: editor,
      agentDefaultModel: new boot.AgentDefaultModel(editor, defaults),
      fiber: { dispose: () => editor.close() },
    };
    return;
  }
  const { initProfile, readProfilePatches } = boot;
  initProfile(dir, [name]);
  const location = join(dir, 'node_modules', name);
  await mkdir(location, { recursive: true });
  await writeFile(profile.installAnchor, JSON.stringify({ name: 'local-installation' }));
  await writeFile(
    join(location, 'package.json'),
    JSON.stringify({ name, version: '1.0.0', dsh: { bundle: { patch: filename } } })
  );
  await writeFile(join(location, filename), JSON.stringify([{ insert: bundle }]));
  await writeFile(join(dir, 'cordis.yml'), '[]\n');
  ctx = await boot.boot('test', join(dir, 'cordis.yml'), readProfilePatches('test', profile), (c) => {
    c.provide('profileContext', profile);
    c.provide('appReady', {
      onReady: (fn) => {
        fn();
        return () => {};
      },
    });
    Object.assign(c.loader.builtins, {
      editor: editor.default,
      model: model.default,
      probe: {
        name: 'probe',
        Config: {
          '~standard': {
            version: 1,
            vendor: 'test',
            validate: (value) => (value.invalid ? { issues: [{ message: 'invalid' }] } : { value }),
          },
        },
        apply(c, opts) {
          if (opts.fail) throw Error('activation');
        },
      },
    });
  });
};
const entries = () => ctx.configEditor.entries();
const find = (id) => entries().find((e) => e.options.id === id);
const own = async (id) => (await ctx.configEditor.configuration()).find((e) => e.entry.options.id === id);
const header = '# Basket pricing\n';
const template = header + '[]\n';
const save = (selection) => ctx.agentDefaultModel.saveSelection(selection);
const current = () => ctx.agentDefaultModel.currentSelection();
try {
  await mkdir(dir, { recursive: true });
  await writeFile(patchPath, template);
  if (method === 'CrossWrite' || method === 'CrossRead') {
    const provider = 'deepseek-official';
    const before = { provider, model: 'store-fast', reasoningEffort: 'off' };
    const after = { provider, model: 'store-small' };
    const input = await readFile('in.yml', 'utf8');
    await writeFile(patchPath, input);
    await start();
    if (method === 'CrossWrite') {
      assert.deepEqual(current(), before);
      await save(after);
      await writeFile('out.yml', await read(), { flag: 'wx', mode: 0o600 });
    }
    assert.deepEqual(current(), after);
  } else if (method === 'Release') {
    const { writerLock } = await import('../dist/ts/pid-lock.js');
    const path = join(dir, 'package.json.lock');
    const acquire = () => writerLock(path, new AbortController().signal);
    const old = await acquire();
    await old();
    const current = await acquire();
    try {
      await old();
      await stat(path);
    } finally {
      await current();
    }
  } else if (method === 'Compose') {
    const suite = JSON.parse(await readFile(new URL('./fixtures/profile-rows.json', import.meta.url), 'utf8'));
    for (const { name, layers, rows, warnings } of suite) {
      const before = structuredClone(layers);
      let count = 0;
      const result = boot.composeEntries(layers, () => count++);
      assert.deepEqual(result, rows, name);
      assert.equal(count, warnings, name);
      result[0].name = 'mutated';
      assert.deepEqual(layers, before, name);
    }
  } else if (method === 'Defaults') {
    await start();
    assert.deepEqual(current(), initial);
    const copy = current();
    copy.model = 'other';
    assert.deepEqual(current(), initial);
    await save(next);
    assert.deepEqual(current(), next);
    assert.deepEqual((await own(defaults)).inherited, initial);
    assert.deepEqual((await own(defaults)).override, next);
    if (process.platform !== 'win32') assert.equal((await stat(patchPath)).mode & 0o777, 0o600);
    await ctx.fiber.dispose();
    await start();
    assert.deepEqual(current(), next);
    const service = ctx.configEditor,
      edit = service.edit.bind(service);
    const started = Promise.withResolvers(),
      unblock = Promise.withResolvers();
    let calls = 0;
    service.edit = async (...args) => {
      if (++calls === 1) {
        started.resolve();
        await unblock.promise;
        throw Error('unwritable');
      }
      return edit(...args);
    };
    const first = assert.rejects(save({ ...next, model: 'denied' }));
    await started.promise;
    const second = save(initial);
    await Promise.resolve();
    await Promise.resolve();
    assert.equal(calls, 1);
    unblock.resolve();
    await Promise.all([first, second]);
    assert.equal(calls, 2);
    assert.deepEqual(current(), initial);
    assert.equal(await read(), template);
    if (original) {
      const ctx2 = new (await get('cordis')).Context();
      try {
        await ctx2.plugin(model.default, initial);
        await ctx2.agentDefaultModel.saveSelection(next);
        assert.deepEqual(ctx2.agentDefaultModel.currentSelection(), initial);
      } finally {
        await ctx2.fiber.dispose();
      }
    } else {
      const local = new boot.AgentDefaultModel(undefined, defaults, initial);
      await local.saveSelection(next);
      assert.deepEqual(local.currentSelection(), initial);
    }
  } else if (method === 'Edit') {
    await start();
    const ed = ctx.configEditor;
    await assert.rejects(ed.insert(row('closed')));
    await assert.rejects(ed.remove(find('shelf')));
    await ed.insert(row('a', { label: 'first' }));
    await ed.insert(row('b'));
    assert.equal(parse(await read()).length, 1);
    assert.equal((await own('a')).inserted, true);
    await ed.edit(find('a'), () => ({ label: 'new' }));
    assert.deepEqual((await own('a')).inherited, { label: 'first' });
    assert.deepEqual((await own('a')).override, { label: 'new' });
    await ed.insert(row('c'));
    assert.equal(parse(await read()).length, 3);
    await ed.remove(find('a'));
    assert.equal(find('a'), undefined);
    assert.ok(find('b') && find('c'));
    await ed.remove(find('b'));
    await ed.remove(find('c'));
    assert.equal(await read(), template);
    await assert.rejects(ed.edit(find('closed'), () => ({ label: 'after' })));
    await ed.editRow(find('closed'), () => ({ label: 'after' }));
    assert.equal(find('closed').options.disabled, true);
    assert.deepEqual(find('closed').options.config, { label: 'after' });
  } else if (method === 'Restore') {
    await start();
    const ed = ctx.configEditor;
    await ed.edit(find('shelf'), (current) => ({ ...current, label: 'prior' }));
    const before = await read();
    await assert.rejects(ed.edit(find('shelf'), () => ({ invalid: true })));
    assert.equal(await read(), before);
    await assert.rejects(ed.edit(find('shelf'), () => ({ fail: true })));
    assert.equal(await read(), before);
    assert.deepEqual(find('shelf').options.config, { label: 'prior' });
    await ed.edit(find('shelf'), (_, inherited) => inherited);
    assert.equal(await read(), template);
    const other = header + '- id: shelf\n  config:\n    label: disk\n';
    await writeFile(patchPath, other);
    let saw;
    await ed.edit(find('shelf'), (config) => {
      saw = config.label;
      return { label: config.label + ' next' };
    });
    assert.equal(saw, 'disk');
    assert.deepEqual((await own('shelf')).override, { label: 'disk next' });
  } else if (method === 'Symbolic') {
    await start();
    await ctx.configEditor.insert(row('math', { label: { __jsExpr: '1 + 1' } }));
    await save(next);
    assert.ok((await read()).includes('!!js'));
    assert.ok((await read()).includes('1 + 1'));
    assert.deepEqual(current(), next);
  } else if (method === 'Overlay') {
    const overlay = join(home, 'picker.yml');
    profile.overlayPaths = [overlay];
    const override = (value) => JSON.stringify([{ id: defaults, config: { ...initial, model: value } }]);
    await writeFile(join(home, filename), override('home'));
    await writeFile(overlay, override('override'));
    await start();
    assert.equal(current().model, 'override');
    await assert.rejects(save(next));
    assert.equal(await read(), template);
    assert.equal(current().model, 'override');
  } else if (method === 'Lock') {
    await start();
    const lock = join(dir, 'package.json.lock');
    await writeFile(lock, process.pid + '\n');
    let done = false;
    const pending = save(next).then(() => {
      done = true;
    });
    await new Promise((resolve) => setTimeout(resolve, 75));
    assert.equal(done, false);
    assert.equal(await read(), template);
    await rm(lock);
    await pending;
    assert.deepEqual(current(), next);
    await writeFile(lock, '2147483647\n');
    await save(initial);
    assert.equal(await read(), template);
    await assert.rejects(stat(lock), { code: 'ENOENT' });
  } else throw Error('unknown test');
  console.log('ok');
} finally {
  await ctx?.fiber.dispose();
  await rm(home, { recursive: true, force: true });
}
