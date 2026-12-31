import { watch as nativeWatch, readFileSync } from 'node:fs';
import { strict as assert } from 'node:assert';
import {
  realpathSync,
  existsSync,
  mkdirSync,
  writeFileSync,
  rmSync,
  utimesSync,
  symlinkSync,
  readdirSync,
  renameSync,
} from 'node:fs';
import { join, sep, dirname } from 'node:path';
import { pathToFileURL } from 'node:url';
import { setTimeout as delay } from 'node:timers/promises';
import { AsyncLocalStorage } from 'node:async_hooks';
import { componentInternals } from './official-component.mjs';
const [, , port, method] = process.argv;
const original = port === 'Original';
const implementation = original
  ? await componentInternals(process.env.DSH_TEST_AUTH_ROOT, 'dsh-hmr', [
      'ModuleFiles',
      'watchConfig',
      'profileRoots',
      'packageManifests',
    ])
  : await import('../dist/ts/hmr.js');
const { ModuleFiles, watchConfig, profileRoots, packageManifests, default: Hmr } = implementation;
const base = realpathSync(process.cwd());
const url = (p) => pathToFileURL(p).href;
const file = join(base, 'item.mjs'),
  u = url(file);
const save = (path, text, ms) => {
  mkdirSync(dirname(path), { recursive: true });
  writeFileSync(path, text);
  if (ms !== undefined) utimesSync(path, ms / 1000, ms / 1000);
};
const stamp = (ms, text = 'stock') => save(file, text, ms);
const waitFor = async (f) => {
  for (let i = 0; i < 400; i++) {
    if (await f()) return;
    await delay(20);
  }
  throw new Error('watch event was not delivered');
};
const queue = () => {
  if (!original) return new Hmr();
  const h = Object.create(Hmr.prototype);
  Object.assign(h, { executing: new AsyncLocalStorage(), operations: Promise.resolve(), closing: false });
  return h;
};
const plans = async ({ stale, graph, host = [], running = [], managed = [], files = [base + sep] }) => {
  if (!original) return implementation.planReplacement({ stale, graph, host, running, managed, roots: files });
  const entries = [],
    registry = new Map(),
    all = new Map(),
    names = new Map();
  for (const [id, plugin, parent] of running) {
    const fiber = { uid: id, parent: { fiber: parent ? all.get(parent) : { uid: 0 } } };
    all.set(id, fiber);
    names.set(fiber, id);
    if (managed.includes(id)) {
      const e = { fiber: { ctx: { fiber } } };
      fiber.entry = e;
      entries.push(e);
    }
    if (!registry.has(plugin)) registry.set(plugin, { fibers: new Set() });
    registry.get(plugin).fibers.add(fiber);
  }
  const plan = await Hmr.prototype.planReplacement.call(
    {
      ctx: { loader: { entries: () => entries }, registry },
      hostModules: async () => new Set(host),
      moduleGraph: async () => new Map(graph),
      pluginsOf: (mod) => (registry.has(mod) ? [mod] : []),
    },
    new Set(stale),
    files
  );
  return {
    pending: plan.pending,
    evicted: [...plan.evicted],
    fibers: [...plan.fibers].map((r) => names.get(r)),
    plugins: [...plan.plugins],
    manifests: [...plan.manifests],
  };
};
const watcher = () => {
  const log = [];
  const ctx = { logger: { warn: () => log.push('warn') }, effect: (effect) => effect() };
  const watch = async (path, cb, inTransaction) => {
    const stop = await watchConfig(
      ctx,
      path,
      { awaitWriteFinish: false, atomic: false, interval: 15 },
      cb,
      inTransaction
    );
    // Match upstream ensureNativeWatchLive. On Darwin the ready notification
    // can precede the start of the process-wide FSEvents stream.
    if (original) nativeWatch(base).close();
    return stop;
  };
  return { log, watch };
};

const tests = {
  Clock() {
    const bank = new ModuleFiles();
    const now = bank.now();
    assert.ok(Math.abs(now - Date.now()) < 10000);
    assert.ok(!readdirSync(base).some((n) => n.startsWith('dsh-hmr-clock-')));
  },
  Snapshot() {
    const bank = new ModuleFiles();
    stamp(9000);
    bank.observe([u], { at: 10000 });
    assert.equal(bank.compare([u]).stale.size, 0);
    stamp(9000, 'new stock');
    const changed = bank.compare([u]);
    assert.ok(changed.stale.has(u));
    bank.observe([u], { at: 12000, seen: changed.seen });
    assert.equal(bank.compare([u]).stale.size, 0);
    rmSync(file);
    assert.ok(bank.compare([u]).stale.has(u));
    stamp(9000, 'same size');
    bank.refresh([u]);
    assert.equal(bank.compare([u]).stale.size, 0);
    save(file + '.next', 'same size', 9000);
    renameSync(file + '.next', file);
    assert.ok(bank.compare([u]).stale.has(u));
  },
  Race() {
    const bank = new ModuleFiles();
    bank.observe([], { at: 10000 });
    stamp(7999);
    assert.equal(bank.compare([u]).stale.size, 0);
    stamp(8000);
    assert.ok(bank.compare([u]).stale.has(u));
    stamp(13000);
    bank.observe([u], { at: 12000 });
    assert.ok(bank.compare([u]).stale.has(u));
    bank.refresh([u]);
    stamp(14000);
    const { seen } = bank.compare([u]);
    stamp(15000);
    bank.observe([u], { at: 14000, seen });
    assert.ok(bank.compare([u]).stale.has(u));
  },
  Retained() {
    const bank = new ModuleFiles();
    stamp(8000);
    bank.observe([u], { at: 9000 });
    stamp(10000);
    const snap = bank.compare([u]);
    bank.observe([u], { ...snap, retained: snap.stale, at: 14000 });
    assert.ok(bank.compare([u]).stale.has(u));
    bank.observe([], { at: 15000 });
    assert.equal(bank.compare([u]).stale.size, 0);
  },
  Resolve() {
    const dir = join(base, 'profile'),
      linked = join(base, 'linked');
    const scope = join(dir, 'node_modules', '@stock');
    mkdirSync(scope, { recursive: true });
    save(join(linked, 'package.json'), '{}');
    save(join(dir, 'package.json'), '{}');
    symlinkSync(linked, join(scope, 'store'), 'junction');
    const roots = profileRoots(dir);
    assert.deepEqual(new Set(roots), new Set([dir + sep, linked + sep]));
    save(join(linked, 'nested', 'package.json'), '{}');
    assert.deepEqual(packageManifests(url(join(linked, 'nested', 'name.js')), roots), [
      join(linked, 'nested', 'package.json'),
      join(linked, 'package.json'),
    ]);
    assert.deepEqual(packageManifests(url(join(base, 'linked-new', 'item')), roots), []);
  },
  async Importers() {
    const a = u,
      b = url(join(base, 'shop.mjs')),
      c = url(join(base, 'lead.mjs'));
    save(join(base, 'package.json'), '{}');
    const r = await plans({
      stale: [a, b],
      graph: [
        [a, [b, c]],
        [b, [c]],
        [c, [b]],
      ],
      running: [
        ['row', b],
        ['leaf', c, 'row'],
      ],
      managed: ['row'],
    });
    assert.deepEqual(r.pending, []);
    assert.deepEqual(r.evicted, [a, b, c]);
    assert.deepEqual(r.fibers, ['row', 'leaf']);
    assert.deepEqual(r.plugins, [b, c]);
    assert.deepEqual(r.manifests, [join(base, 'package.json')]);
  },
  async Foreign() {
    const r = await plans({
      files: [],
      stale: ['changed', 'other', u],
      graph: [
        ['changed', ['host']],
        ['other', ['outer']],
      ],
      host: ['host'],
      running: [
        ['live', 'host'],
        ['custom', 'outer'],
      ],
    });
    assert.deepEqual(r.pending, [
      { url: 'changed', reason: 'host-module' },
      { url: 'other', reason: 'unmanaged-plugin' },
    ]);
    assert.deepEqual(r.evicted, [u]);
    assert.deepEqual(r.fibers, []);
  },
  async Circular() {
    const h = {
      stashed: new Set(['a']),
      externals: new Set(['host']),
      getLinked: async (k) =>
        ({
          a: ['b', 'd', 'w', 'host', 'node:fs', '/node_modules/d'],
          b: ['c'],
          c: ['b', 'a'],
          d: ['e'],
          e: ['d'],
          w: ['host'],
        })[k] ?? [],
    };
    if (original) await Hmr.prototype.analyzeChanges.call(h);
    else Object.assign(h, await implementation.analyzeChanges(h));
    assert.deepEqual(h.accepted, new Set(['a', 'b', 'c']));
    assert.deepEqual(h.declined, new Set(['host', 'w', 'd', 'e']));
  },
  async Ownership() {
    const r = await plans({
      files: [],
      stale: ['leaf'],
      graph: [],
      running: [
        ['owner', 'unrelated'],
        ['child', 'leaf', 'owner'],
      ],
      managed: ['owner'],
    });
    assert.deepEqual(r.pending, [{ url: 'leaf', reason: 'unmanaged-plugin' }]);
    assert.deepEqual(r.fibers, []);
  },
  async Exclusive() {
    const h = queue(),
      trace = [],
      gate = Promise.withResolvers(),
      entered = Promise.withResolvers();
    const start = h.runExclusive(async () => {
      trace.push(1);
      entered.resolve();
      await gate.promise;
      trace.push(2);
      throw new Error('fault');
    });
    const finish = h.runExclusive(async () => {
      trace.push(3);
      return 'done';
    });
    await entered.promise;
    assert.deepEqual(trace, [1]);
    gate.resolve();
    await assert.rejects(start, /fault/);
    assert.equal(await finish, 'done');
    assert.deepEqual(trace, [1, 2, 3]);
  },
  async Nested() {
    const h = queue();
    await h.runExclusive(async () => {
      await assert.rejects(
        h.runExclusive(async () => {}),
        /nested/
      );
    });
    assert.equal(await h.runExclusive(async () => 15), 15);
    await h.runExclusive(async () => {
      h.closing = true;
    });
    await assert.rejects(
      h.runExclusive(async () => {}),
      /disposed/
    );
  },
  async Watch() {
    const { watch } = watcher();
    const changes = [];
    const stop = await watch(file, () => {
      const current = existsSync(file) ? readFileSync(file, 'utf8') : null;
      if (current !== changes.at(-1)) changes.push(current);
    });
    try {
      save(join(base, 'unrelated'), 'none');
      stamp(10000);
      await waitFor(() => changes.length === 1);
      stamp(12000, 'next');
      await waitFor(() => changes.length === 2);
      rmSync(file);
      await waitFor(() => changes.length === 3);
      assert.deepEqual(changes, ['stock', 'next', null]);
    } finally {
      await stop();
    }
  },
  async Alias() {
    const { watch } = watcher();
    const original = join(base, 'folder'),
      alias = join(base, 'shortcut');
    mkdirSync(original);
    symlinkSync(original, alias, 'junction');
    const stop = await watch(join(original, 'x'), () => {});
    try {
      await assert.rejects(
        watch(join(alias, 'x'), () => {}),
        /already registered/
      );
    } finally {
      await stop();
    }
    const release = await watch(join(alias, 'x'), () => {});
    await release();
  },
  async Coalesce() {
    const { watch } = watcher();
    const gate = Promise.withResolvers(),
      seen = [];
    let active = 0,
      peak = 0;
    const stop = await watch(file, async () => {
      active++;
      peak = Math.max(peak, active);
      seen.push('start');
      await gate.promise;
      seen.push('end');
      active--;
    });
    try {
      stamp(20000);
      await waitFor(() => seen.length > 0);
      for (const time of [23000, 25000, 27000]) {
        stamp(time);
        await delay(130);
      }
      gate.resolve();
      await waitFor(() => seen.length >= 4);
      assert.equal(peak, 1);
      assert.deepEqual(seen, ['start', 'end', 'start', 'end']);
    } finally {
      gate.resolve();
      await stop();
    }
  },
  async Drain() {
    const { watch } = watcher(),
      block = Promise.withResolvers(),
      start = Promise.withResolvers();
    const stop = await watch(file, async () => {
      start.resolve();
      await block.promise;
    });
    stamp(12000);
    await start.promise;
    let closed = false;
    const done = stop().then(() => {
      closed = true;
    });
    try {
      await delay(80);
      assert.equal(closed, false);
    } finally {
      block.resolve();
      await done;
    }
    assert.equal(closed, true);
    const inside = Promise.withResolvers();
    const another = await watch(
      file + '.second',
      () => inside.promise,
      () => true
    );
    save(file + '.second', 'load');
    await delay(140);
    await another();
    inside.resolve();
  },
  async Missing() {
    const { watch } = watcher();
    stamp(10000);
    await assert.rejects(watch(join(file, 'invalid'), () => {}));
    const nested = join(base, 'one', 'two', 'home.yaml');
    const observed = [];
    const stop = await watch(nested, () => {
      observed.push(readFileSync(nested, 'utf8'));
    });
    try {
      save(nested, 'version');
      await waitFor(() => observed.includes('version'));
      save(nested, 'replaced');
      await waitFor(() => observed.includes('replaced'));
    } finally {
      await stop();
    }
  },
  async Recovery() {
    const { watch, log } = watcher();
    let turns = 0;
    stamp(23000);
    const stop = await watch(file, () => {
      if (++turns === 1) throw new Error('parse');
    });
    try {
      await waitFor(() => log.length > 0);
      stamp(25000, 'repair');
      await waitFor(() => turns === 2);
    } finally {
      await stop();
    }
  },
};
await tests[method]();
process.stdout.write('ok\n');
