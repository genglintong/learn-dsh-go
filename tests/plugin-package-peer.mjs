import { strict as assert } from 'node:assert';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';
import { readFile, stat } from 'node:fs/promises';
import { setTimeout as delay } from 'node:timers/promises';
import { method, dir, path, data, setup, m, events, progress, close } from './plugin-test-host.mjs';

const eq = assert.deepEqual,
  mirror = 'https://mirror.example.org/';
const file = (name) => join(dir, name);
const text = (name) => readFile(file(name), 'utf8');
const read = async () => JSON.parse(await text('package.json'));
const calls = async () => (await text('.test-calls').catch(() => '')).trim().split('\n').filter(Boolean);
const started = async () => {
  for (let n = 0; n < 250; n++) {
    if (await stat(file('.test-entered')).catch(() => false)) return;
    await delay(12);
  }
  throw Error('did not start');
};
const requestId = 'register-1',
  options = { requestId };
const has = async (name) => (await read()).dsh.profile.bundles.includes(name);
const check = (r, status = 'restart-required', code) => {
  eq(r.application, status);
  eq(r.error?.code, code);
  eq(r.restartReason, status === 'restart-required' ? 'no-hmr' : undefined);
};
const fail = (r, code) => check(r, 'failed', code);
let late;
const cases = {
  async Applying() {
    const r = await m.installBundle('fruit', options);
    check(r);
    eq(await late, { status: 'too-late' });
    eq(await has('fruit'), true);
  },
  async Registry() {
    const r = await m.registries();
    eq([r.registry, r.fallbackRegistries, r.resolved], [null, [mirror], 'https://registry.npmjs.org/']);
    eq((await m.inspect('extra')).problem, 'already-installed');
    eq((await m.inspect('bad spec')).problem, 'invalid-spec');
    eq(
      (await calls()).filter((c) => c.startsWith('view')),
      []
    );
  },
  async Inspect() {
    const r = await m.inspect('many');
    eq(
      [r.status, r.kind, r.name, r.version, r.bundle, r.registry],
      ['accepted', 'registry', 'many', '1.0.0', true, null]
    );
    eq((await m.inspect('ordinary')).problem, 'not-a-bundle');
    eq((await m.inspect('invalid')).problem, 'unknown');
  },
  async Origins() {
    const folder = file('local');
    eq((await m.inspect('file:' + folder)).problem, 'not-a-package');
    await data(join(folder, 'package.json'), {
      name: 'local',
      version: '1.0.0',
      dsh: { bundle: { patch: 'rows.yml' } },
    });
    const r = await m.inspect('file:' + folder);
    eq([r.kind, r.name, r.bundle], ['path', 'local', true]);
    const remote = await m.inspect('https://download.example.org/fruit.tgz');
    eq([remote.kind, remote.host, remote.bundle], ['tarball', 'download.example.org', null]);
    const git = await m.inspect('github:demo/fruit');
    eq([git.kind, git.host, git.bundle], ['git', 'github.com', null]);
  },
  async Lookup() {
    const r = await m.inspect('retry');
    eq([r.name, r.registry], ['retry', mirror]);
    const miss = await m.inspect('missing');
    eq([miss.status, miss.problem, miss.registries], ['refused', 'not-found', [null, mirror]]);
    eq((await m.inspect('missing', { registry: 'https://custom.example.org/' })).registries, [
      'https://custom.example.org/',
    ]);
  },
  async Versions() {
    const r = await m.listVersions('extra');
    eq([r.status, r.installed, r.omitted, r.registry], ['listed', '1.0.0', 1, null]);
    eq(
      r.versions.map((v) => [v.version, v.bundle, !!v.incompatible]),
      [
        ['3.0.0', true, true],
        ['2.0.0', true, false],
        ['1.2.0', true, false],
      ]
    );
    eq(r.versions[1].tags, ['latest']);
    eq((await m.listVersions('core')).problem, 'not-updatable');
  },
  async Install() {
    const r = await m.installBundle('fruit', options);
    check(r);
    eq([r.changed, r.bundle, r.version, r.stage, r.registries], [true, 'fruit', '1.0.0', 'enable', [null]]);
    eq(await has('fruit'), true);
    eq(
      progress.map((e) => e.phase),
      ['installing', 'applying']
    );
    eq(
      events.map((e) => e.phase),
      ['started', 'settled']
    );
    eq(await m.waitForInstall(requestId), null);
    eq(await m.cancelInstall(requestId), { status: 'not-running' });
  },
  async Disabled() {
    const r = await m.installBundle('fruit', { enabled: false });
    check(r);
    eq(await has('fruit'), false);
    eq((await read()).dependencies.fruit, '1.0.0');
    const b = (await m.listBundles()).find((b) => b.name === 'fruit');
    eq([b.enabled, b.installed], [false, true]);
  },
  async Fallback() {
    const r = await m.installBundle('retry', options);
    check(r);
    eq(r.registries, [null, mirror]);
    eq(r.failedAt, undefined);
    eq((await read()).dependencies.leak, undefined);
    eq(
      progress.filter((e) => e.attempt).map((e) => [e.attempt.index, e.attempt.total]),
      [
        [1, 2],
        [2, 2],
      ]
    );
  },
  async Restore() {
    const before = await text('package.json');
    await data(file('pnpm-lock.yaml'), 'saved');
    const r = await m.installBundle('fail');
    fail(r, 'operation-error');
    eq([r.changed, r.registries, r.packageResult.kind], [false, [null], 'disk-full']);
    eq(await text('package.json'), before);
    eq(await text('pnpm-lock.yaml'), 'saved');
    const many = await m.installBundle('multi');
    fail(many, 'ambiguous-install');
    eq(await text('package.json'), before);
  },
  async Preflight() {
    fail(await m.installBundle('incompatible'), 'incompatible-version');
    eq(
      (await calls()).some((c) => c.startsWith('add ')),
      false
    );
    check(await m.setVersionExemption('incompatible@1.0.0', '0.2.3-alpha.3', true, true));
    check(await m.installBundle('incompatible'));
  },
  async Identity() {
    fail(await m.installBundle('wrong', { expected: { name: 'wrong', version: '1.0.0' } }), 'unexpected-package');
    eq(await text('.test-repaired'), '--config.lockfile=false');
    eq((await read()).dependencies.wrong, undefined);
  },
  async Repair() {
    await data(file('pnpm-lock.yaml'), 'earlier');
    fail(await m.installBundle('late'), 'incompatible-version');
    eq(await text('pnpm-lock.yaml'), 'earlier');
    eq(await text('.test-repaired'), '--frozen-lockfile');
  },
  async Approval() {
    const r = await m.installBundle('build');
    fail(r, 'operation-error');
    eq([r.changed, r.pendingBuilds], [true, ['fruit']]);
    fail(await m.installBundle('build', { approvedBuilds: ['unknown'] }), 'stale-approval');
    fail(await m.installBundle('fail', { approvedBuilds: ['fruit'] }), 'operation-error');
    assert.match(await text('pnpm-workspace.yaml'), /fruit:\s*true/);
    check(await m.installBundle('build'));
  },
  async UnknownRun() {
    await data(file('.plugin-manager/run.json'), '[]');
    fail(await m.installBundle('fruit'), 'operation-error');
    eq(
      (await calls()).some((c) => c.startsWith('add ')),
      false
    );
    eq(await text('.plugin-manager/run.json'), '[]');
  },
  async Cancel() {
    const installing = m.installBundle('hang', options);
    await started();
    const waiting = m.waitForInstall(requestId);
    eq(await m.cancelInstall(requestId), { status: 'cancelled' });
    const [r, other] = await Promise.all([installing, waiting]);
    check(r, 'cancelled');
    eq(other, r);
    eq([r.changed, await m.waitForInstall(requestId)], [false, null]);
    eq(
      progress.map((e) => e.phase),
      ['installing', 'cancelling']
    );
  },
  async Wait() {
    const installing = m.installBundle('slow', options);
    await started();
    const [r, w] = await Promise.all([installing, m.waitForInstall(requestId)]);
    eq(w, r);
    check(r);
  },
  async Upgrade() {
    const r = await m.updateBundle('extra', '2.0.0', options);
    check(r.result);
    eq([r.from, r.to, r.step, r.result.version], ['1.0.0', '2.0.0', 'install', '2.0.0']);
    eq((await read()).dependencies.extra, '2.0.0');
    eq(await has('extra'), true);
    eq(
      progress.filter((e) => e.step).map((e) => e.step),
      ['checking', 'installing']
    );
  },
  async UpdateChecks() {
    for (const [v, kind] of [
      ['1.0.0', 'invalid-spec'],
      ['0.9.0', 'invalid-spec'],
      ['3.0.0', 'incompatible-version'],
    ]) {
      const r = await m.updateBundle('extra', v);
      eq(r.step, 'check');
      fail(r.result, kind);
    }
    eq(
      (await calls()).some((c) => c.startsWith('add ') || c.startsWith('remove ')),
      false
    );
  },
  async Remove() {
    check(await m.installBundle('fruit', { enabled: false }));
    check(await m.removeBundle('fruit'));
    eq((await read()).dependencies.fruit, undefined);
  },
  async Private() {
    const r = await m.installBundle('fail');
    assert.ok(!JSON.stringify([r, events, progress]).includes('simulated-input-only'));
    const s = await m.installBundle('source');
    eq(s.packageResult.truncated, true);
    assert.ok(!JSON.stringify(s).includes('synthetic-only'));
  },
  async SameRequest() {
    const first = m.installBundle('slow', options);
    await started();
    const second = await m.installBundle('fruit', options);
    fail(second, 'invalid-spec');
    check(await first);
  },
  async Concurrent() {
    const both = await Promise.all([m.installBundle('apple'), m.installBundle('pear')]);
    for (const r of both) check(r);
    eq([await has('apple'), await has('pear')], [true, true]);
  },
  async Idle() {
    const r = await m.installBundle('hang');
    fail(r, 'operation-error');
    eq(r.packageResult.timedOut, true);
    eq(r.registries, [null]);
  },
  async ActiveRun() {
    await data(file('.plugin-manager/run.json'), { pid: process.pid, grouped: false });
    fail(await m.installBundle('fruit'), 'operation-error');
    eq(
      (await calls()).some((c) => c.startsWith('add ')),
      false
    );
  },
  async ThenFail() {
    const r = await m.installBundle('repairfail');
    fail(r, 'incompatible-version');
    eq(r.repair, 'failed');
    eq((await read()).dependencies.repairfail, undefined);
  },
  async Recover() {
    const r = await m.installBundle('wrong', { expected: { name: 'wrong', version: '1.0.0' } });
    fail(r, 'unexpected-package');
    eq(r.repair, 'restored');
  },
  async HotUpgrade() {
    const u = await m.updateBundle('extra', '2.0.0', options);
    check(u.result, 'applied');
    eq(
      progress.filter((e) => e.step).map((e) => e.step),
      ['checking', 'removing', 'installing']
    );
    eq((await read()).dependencies.extra, '2.0.0');
  },
  async Rollback() {
    const u = await m.updateBundle('extra', '2.0.0', options);
    fail(u.result, 'operation-error');
    check(u.restore, 'applied');
    eq((await read()).dependencies.extra, '1.0.0');
  },
};
try {
  let reloaded = false;
  const hot = ['HotUpgrade', 'Rollback'].includes(method);
  const port = hot
    ? {
        reconcile: async (rows) => {
          if (
            method === 'Rollback' &&
            !reloaded &&
            rows.some((x) => x.id === 'extra-row') &&
            (await read()).dependencies.extra === '2.0.0'
          ) {
            reloaded = true;
            throw Error('reload refused');
          }
          return { live: [] };
        },
      }
    : {};
  await setup({
    notify: (e) => {
      if (method === 'Applying' && e.phase === 'applying') late = m.cancelInstall(e.requestId);
    },
    packageManager: {
      command: process.execPath,
      args: [fileURLToPath(new URL('./plugin-offline.mjs', import.meta.url))],
    },
    port,
    config: {
      fallbackRegistries: [mirror],
      versionListLimit: 3,
      versionLookupConcurrency: 2,
      ...(method === 'Idle' ? { idleTimeoutMs: 650 } : {}),
    },
  });
  await data(file('.test-package-dir'), 'ok');
  await cases[method]();
  console.log('ok');
} catch (e) {
  // Never spill the child command, absolute paths, output, or profile.
  console.error(
    e?.code ?? e?.name,
    e?.stack
      ?.split('\n')
      .filter((v) => v.includes('peer.mjs:'))
      .map((v) => v.match(/peer.mjs:\d+/)?.[0])
      .join(' ')
  );
  process.exitCode = 1;
} finally {
  await close();
}
