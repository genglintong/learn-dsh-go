import assert from 'node:assert/strict';
import { watch } from 'node:fs';
import { cp, readFile, rename, mkdir } from 'node:fs/promises';
import { join } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { boot, setup, m, owner, port, method, home, dir, data, path, close } from './plugin-test-host.mjs';

const original = port === 'Original';
const entry = join(dir, 'node_modules', 'extra', 'plugin.mjs'),
  price = join(dir, 'node_modules', 'extra', 'price.mjs');
const script = (n) =>
  "export function apply(c){c.reloadTrace.push('start" +
  n +
  "');c.effect(()=>()=>{c.reloadTrace.push('stop" +
  n +
  "')})}";
const linked =
  "import {price} from './price.mjs';export function apply(c){c.reloadTrace.push('price'+price);c.effect(()=>()=>{c.reloadTrace.push('stop'+price)})}";
const trace = [];
const hooks = {
  './plugin.mjs': {
    file: entry,
    dependencies: method === 'Link' ? [price] : [],
    host: method === 'Host',
    // The course host accepts registered factories only. These markers switch
    // a fixed test implementation. Only upstream loads the fixture JavaScript.
    async start() {
      if (method === 'Reentrant') await assert.rejects(m.refreshProfile(), /nested/);
      const text = await readFile(entry, 'utf8');
      if (text.startsWith('throw')) throw new Error('candidate');
      if (text === linked) {
        const n = (await readFile(price, 'utf8')).split('=')[1];
        trace.push('price' + n);
        return () => {
          trace.push('stop' + n);
        };
      }
      const version = text === script(1) ? 1 : 2;
      trace.push('start' + version);
      return () => {
        trace.push('stop' + version);
      };
    },
  },
  './absent.mjs': {
    async start() {
      throw new Error('not found');
    },
  },
};
const list = async () =>
  (await m.listPlugins())
    .filter((row) => row.patchId === 'managed')
    .map((row) => [row.enabled, row.fiberPhase === 'active']);
const reconcile = (ids = []) =>
  original ? owner.hmr.runExclusive(() => owner.hmr.reconcileProfile(ids)) : m.refreshProfile(ids);
const clean = async () => {
  const r = await reconcile();
  assert.equal(r.restartReason, undefined);
  assert.deepEqual(r.warnings, []);
  assert.deepEqual(r.pending, []);
};
const waitFor = async (f) => {
  for (let i = 0; i < 300; i++) {
    if (await f()) return;
    await delay(25);
  }
  throw new Error('missing configuration refresh');
};
const set = async (on) => {
  const result = await m.setPluginEnabled('include:managed', on);
  assert.deepEqual([result.changed, result.application, result.restartReason], [true, 'applied', undefined]);
};
const cases = {
  async Toggle() {
    await set(false);
    assert.deepEqual(await list(), [[false, false]]);
    await set(true);
    assert.deepEqual(await list(), [[true, true]]);
    assert.deepEqual(trace, ['start1', 'stop1', 'start1']);
  },
  async Replace() {
    await data(entry, script(2) + '\n');
    await clean();
    await clean();
    assert.deepEqual(trace, ['start1', 'stop1', 'start2']);
  },
  async Link() {
    await data(price, 'export const price=7');
    await data(entry, linked);
    await clean();
    await data(price, 'export const price=12');
    await clean();
    await clean();
    assert.deepEqual(trace, ['start1', 'stop1', 'price7', 'stop7', 'price12']);
  },
  async External() {
    const before = JSON.parse(await readFile(path, 'utf8'));
    if (original) watch(dir).close();
    for (const disabled of [true, false]) {
      await data(path, [...before, { id: 'managed', disabled }]);
      await waitFor(async () => (await list())[0]?.[1] === !disabled);
    }
    assert.deepEqual(trace, ['start1', 'stop1', 'start1']);
  },
  async Drop() {
    const file = join(dir, 'package.json');
    const select = async (bundles) => {
      const value = JSON.parse(await readFile(file, 'utf8'));
      value.dsh.profile.bundles = bundles;
      await data(file, value);
      await clean();
    };
    await select(['core']);
    assert.deepEqual(await list(), []);
    await select(['core', 'extra']);
    assert.deepEqual(await list(), [[true, true]]);
    assert.deepEqual(trace, ['start1', 'stop1', 'start1']);
  },
  async Broken() {
    await data(entry, "throw new Error('candidate')");
    await assert.rejects(reconcile());
    assert.deepEqual(await list(), [[true, false]]);
    await data(entry, script(2) + '\n');
    await clean();
    assert.deepEqual(await list(), [[true, true]]);
    assert.deepEqual(trace, ['start1', 'stop1', 'start2']);
  },
  async Required() {
    const current = JSON.parse(await readFile(path, 'utf8'));
    await data(path, [...current, { insert: [{ id: 'other', name: './absent.mjs' }] }]);
    await assert.rejects(reconcile());
    const repair = await reconcile();
    assert.equal(repair.warnings.length, 1);
    await assert.rejects(reconcile(['other']));
    assert.deepEqual(await list(), [[true, true]]);
    assert.deepEqual(trace, ['start1']);
  },
  async Host() {
    await data(entry, script(2) + '\n');
    for (let i = 0; i < 2; i++) {
      const result = await reconcile();
      assert.equal(result.pending[0]?.reason, 'host-module');
    }
    assert.deepEqual(trace, ['start1']);
  },
  async Moved() {
    const current = join(dir, 'node_modules', 'extra');
    const newer = join(home, 'node_modules', 'extra');
    await mkdir(join(home, 'node_modules'), { recursive: true });
    if (original) {
      // Keep the original directory readable. Only change the candidate
      // mapping so a missing source cannot stop the old instance first.
      await cp(current, newer, { recursive: true });
      const source = { installAnchor: join(home, 'package.json'), home, profileDir: dir };
      const table = (packageDir) => ({
        profilesDir: home,
        profileDir: dir,
        localPackageNames: ['extra'],
        linkedRoots: [],
        entries: [
          { name: 'extra', version: '1.0.0', scope: 'profile', packageDir, declarer: join(dir, 'package.json') },
        ],
      });
      class Moved extends boot.ProfileRuntimeResolution {
        async computeLatestResolution() {
          return new boot.ProfileRuntimeResolution(source, table(newer));
        }
      }
      await owner.plugin(boot.PluginPackages, { resolution: new Moved(source, table(current)) });
    } else await rename(current, newer);
    const r = await reconcile();
    assert.equal(r.restartReason, 'package-moved');
    assert.deepEqual(trace, ['start1']);
  },
  async Reentrant() {
    await set(false);
    await set(true);
    assert.deepEqual(trace, ['start1', 'stop1', 'start1']);
  },
};
try {
  await setup({ hot: { trace, source: script(1) } });
  if (!original) await m.enableHotReload({ modules: hooks, watch: method === 'External', interval: 15 });
  assert.deepEqual(await list(), [[true, true]]);
  assert.deepEqual(trace, ['start1']);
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
