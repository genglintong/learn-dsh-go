import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { pathToFileURL } from 'node:url';
import { setTimeout as delay } from 'node:timers/promises';
import { setup, m, owner, port, method, dir, data, close } from './plugin-test-host.mjs';

const original = port === 'Original',
  trace = [];
const file = join(dir, 'plugin.mjs'),
  other = join(dir, 'second.mjs');
const script = (n) =>
  "export function apply(c){c.reloadTrace.push('start" +
  n +
  "');c.effect(()=>()=>{c.reloadTrace.push('stop" +
  n +
  "')})}";
const failImport = "throw new Error('unavailable')";
const failActivate = "export function apply(){throw new Error('activation')}";
const definition = (name) => ({
  file: name,
  async prepare() {
    const text = (await readFile(name, 'utf8')).trim();
    if (text === failImport) throw new Error('import');
    const v =
      name === other ? (text === script('a') ? 'a' : 'b') : text === script(1) ? 1 : text === script(2) ? 2 : 3;
    return async () => {
      if (text === failActivate) throw new Error('activation');
      trace.push('start' + v);
      return () => {
        trace.push('stop' + v);
      };
    };
  },
});
const replace = async (code, paths = [file]) => {
  await data(file, code);
  if (original)
    await owner.hmr.runExclusive(async () => {
      for (const path of paths) owner.hmr.stashed.add(pathToFileURL(path).href);
      await owner.hmr.partialReload();
    });
  else await m.replaceSources(paths);
};
const active = async () =>
  assert.ok((await m.listPlugins()).some((r) => r.patchId === 'managed' && r.fiberPhase === 'active'));
const cases = {
  async Commit() {
    await replace(script(2));
    assert.deepEqual(trace, ['start1', 'stop1', 'start2']);
    await active();
  },
  async Import() {
    await assert.rejects(replace(failImport));
    assert.deepEqual(trace, ['start1']);
    await active();
  },
  async Activation() {
    await assert.rejects(replace(failActivate));
    assert.deepEqual(trace, ['start1', 'stop1', 'start1']);
    await active();
  },
  async Retry() {
    await replace(script(2));
    await assert.rejects(replace(failImport));
    await assert.rejects(replace(failActivate));
    await replace(script(3));
    assert.deepEqual(trace, ['start1', 'stop1', 'start2', 'stop2', 'start2', 'stop2', 'start3']);
    await active();
  },
  async Separate() {
    await replace(script(2), [other]);
    assert.deepEqual(trace, ['start1']);
    await active();
  },
  async Watch() {
    await data(file, script(2) + '\n');
    for (let i = 0; i < 200 && trace.length < 3; i++) await delay(15);
    assert.deepEqual(trace, ['start1', 'stop1', 'start2']);
  },
  async Batch() {
    await data(other, failImport);
    await assert.rejects(replace(script(2), [file, other]));
    assert.deepEqual(trace, ['start1', 'starta']);
    await data(other, failActivate);
    await assert.rejects(replace(script(2), [file, other]));
    assert.deepEqual(trace, ['start1', 'starta', 'stop1', 'start2', 'stopa', 'stop2', 'start1', 'starta']);
    await active();
  },
  async Late() {
    const off = await m.setPluginEnabled('include:managed', false);
    assert.equal(off.application, 'applied');
    await replace(script(2));
    assert.deepEqual(trace, ['start1', 'stop1']);
  },
};
try {
  await setup({ hot: { trace, local: true, source: script(1), second: method === 'Batch' ? script('a') : null } });
  if (!original) {
    await m.enableHotReload({
      modules: { './plugin.mjs': definition(file), './second.mjs': definition(other) },
      watchSources: method === 'Watch',
      interval: 15,
    });
  }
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
