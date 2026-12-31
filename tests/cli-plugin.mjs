import test from 'node:test';
import assert from 'node:assert/strict';
import { join, resolve, dirname } from 'node:path';
import { createRequire } from 'node:module';
import { realpathSync, existsSync } from 'node:fs';
import { chmod, readFile, access, mkdir, symlink } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { inHome } from './cli-launcher.mjs';
import { inertArchive } from './plugin-archive.mjs';

const runtime = '0.2.3-alpha.3';
const packageKey = '@shop/quote@1.0.0';
const scope = ['plugin', '--profile', 'shop'];
const base = '@deepseek-ai/dsh-base';
const originalFile = async (file) => JSON.parse(await readFile(file, 'utf8'));
const absent = (file) => assert.rejects(access(file), { code: 'ENOENT' });
const script = fileURLToPath(new URL('./plugin-cli-double.mjs', import.meta.url));
const quote = (value) => "'" + value.replaceAll("'", "'\\''") + "'";
export async function manager({ root, dir, put }, real = false) {
  const bin = join(root, 'bin'),
    file = join(bin, 'pnpm');
  const args = real
    ? [
        process.env.DSH_TEST_PNPM_NODE,
        process.env.DSH_TEST_PNPM_SCRIPT,
        '--config.offline=true',
        '--config.ignore-scripts=true',
        '--config.ignore-pnpmfile=true',
        '--config.verify-deps-before-run=false',
      ]
    : [process.execPath, script];
  await put(file, '#!/bin/sh\nexec ' + args.map(quote).join(' ') + ' "$@"\n');
  await chmod(file, 0o700);
  await put(join(dir('shop'), 'test-sandbox'), '');
  return { PATH: bin };
}

export function registerPluginCLI(ports) {
  for (const port of ports) {
    const lang = port[0];
    const scenario = (title, fn) =>
      test('CLI plugin ' + lang + ' ' + title, { timeout: lang === 'Original' ? 55000 : 18000 }, (t) =>
        inHome(t, port, fn)
      );
    scenario('exemptions initialize the correct template before changing anything', async ({ run, dir }) => {
      for (const [name, bundles] of [
        ['shop', [base]],
        ['headless', [base, '@deepseek-ai/dsh-headless']],
        ['sdk-minimal', ['@deepseek-ai/dsh-sdk-minimal']],
      ]) {
        const r = await run(['plugin', '--profile=' + name, 'version-exemptions']);
        assert.equal(r.code, 0);
        assert.deepEqual(JSON.parse(r.out), {});
        const profile = await originalFile(join(dir(name), 'package.json'));
        assert.deepEqual(profile.dsh.profile.bundles, bundles);
        assert.equal(profile.private, true);
        await absent(join(dir(name), 'cordis.yml'));
        await absent(join(dir(name), 'compatibility.json'));
      }
    });
    scenario(
      'allow only exact current versions then revoke without the risk flag',
      async ({ run, dir, put }) => {
        const file = join(dir('shop'), 'compatibility.json');
        await put(file, { 'tea@2.0.0': ['0.1.0'] });
        const change = async (command, ...args) => run([...scope, command, ...args]);
        for (const args of [
          [packageKey, '--dsh-version', runtime, '--accept-risk'],
          ['--accept-risk', '--dsh-version=' + runtime, packageKey],
        ]) {
          const r = await change('allow-version', ...args);
          assert.equal(r.code, 0);
          assert.equal(r.out, 'dsh: allowed ' + packageKey + ' for DSH ' + runtime + '\n');
          assert.ok(r.err.includes('warning'));
        }
        const list = await change('version-exemptions');
        assert.deepEqual(JSON.parse(list.out), { 'tea@2.0.0': ['0.1.0'], [packageKey]: [runtime] });
        assert.deepEqual(await originalFile(file), JSON.parse(list.out));
        const revoked = await change('revoke-version', packageKey, '--dsh-version=' + runtime);
        assert.equal(revoked.code, 0);
        assert.equal(revoked.out, 'dsh: revoked ' + packageKey + ' for DSH ' + runtime + '\n');
        assert.deepEqual(await originalFile(file), { 'tea@2.0.0': ['0.1.0'] });
        assert.equal((await change('revoke-version', '--dsh-version', '0.1.0', 'tea@2.0.0')).code, 0);
        assert.deepEqual(await originalFile(file), {});
      }
    );
    scenario('bad approvals never change a working policy', async ({ run, dir, put }) => {
      const file = join(dir('shop'), 'compatibility.json');
      const existing = { 'tea@2.0.0': ['0.1.0'] };
      await put(file, existing);
      for (const args of [
        ['allow-version', packageKey, '--dsh-version=' + runtime],
        ['allow-version', packageKey, '--dsh-version=0.1.0', '--accept-risk'],
        ['allow-version', '@shop/quote@^1', '--dsh-version=' + runtime, '--accept-risk'],
        ['allow-version', packageKey, '--accept-risk', '--accept-risk', '--dsh-version=' + runtime],
        [
          'allow-version',
          packageKey,
          '--dsh-version=' + runtime,
          '--dsh-version=' + runtime,
          '--accept-risk',
        ],
        ['revoke-version', packageKey, '--dsh-version=' + runtime, '--accept-risk'],
        ['version-exemptions', 'unexpected'],
      ]) {
        const r = await run([...scope, ...args]);
        assert.equal(r.code, 1);
        assert.equal(r.out, '');
        assert.ok(r.err.length > 0);
        assert.deepEqual(await originalFile(file), existing);
      }
    });
    scenario(
      'malformed compatibility is warning-only for listing and blocks writes',
      async ({ run, dir, put }) => {
        const file = join(dir('shop'), 'compatibility.json');
        await put(file, '{');
        const listed = await run([...scope, 'version-exemptions']);
        assert.equal(listed.code, 0);
        assert.deepEqual(JSON.parse(listed.out), {});
        assert.ok(listed.err.length > 0);
        const changed = await run([
          ...scope,
          'allow-version',
          packageKey,
          '--dsh-version',
          runtime,
          '--accept-risk',
        ]);
        assert.equal(changed.code, 1);
        assert.equal(await readFile(file, 'utf8'), '{');
      }
    );
    scenario(
      'a version decision changes real bundle admission on the next launch',
      async ({ run, dir, custom, put }) => {
        await custom('shop', ['stock']);
        const folder = join(dir('shop'), 'node_modules', 'stock');
        await put(join(folder, 'package.json'), {
          name: 'stock',
          version: '1.0.0',
          engines: { dsh: '>=14' },
          dsh: { bundle: { patch: 'rows.yml' } },
        });
        await put(join(folder, 'rows.yml'), '- insert: [{id: inventory, name: "cordis:stock"}]\n');
        const visible = async () => {
          const r = await run(['shop', '--dump-default-config']);
          assert.equal(r.code, 0);
          return r.out.includes('inventory');
        };
        assert.equal(await visible(), false);
        for (const command of ['allow-version', 'revoke-version']) {
          const r = await run([
            ...scope,
            command,
            'stock@1.0.0',
            '--dsh-version=' + runtime,
            ...(command === 'allow-version' ? ['--accept-risk'] : []),
          ]);
          assert.equal(r.code, 0);
          assert.equal(await visible(), command === 'allow-version');
        }
      }
    );
    scenario('help and invalid selectors never invoke a manager', async ({ run, home }) => {
      const help = await run(['plugin', '--help']);
      assert.equal(help.code, 0);
      assert.match(help.out, /--profile/);
      for (const args of [
        ['plugin', 'version-exemptions'],
        scope,
        [...scope, '--profile=other', 'version-exemptions'],
        ['plugin', '--profile=Desktop', 'version-exemptions'],
        ['plugin', '--profile', '../back', 'version-exemptions'],
      ]) {
        const r = await run(args);
        assert.equal(r.code, 1);
        assert.equal(r.out, '');
      }
      await absent(join(home, 'profiles'));
    });
    if (process.platform === 'win32') continue;
    scenario('missing package manager sets 127', async ({ run, root }) => {
      const path = join(root, 'empty');
      await mkdir(path);
      const res = await run([...scope, 'why', 'stock'], { PATH: path });
      assert.equal(res.code, 127);
      assert.ok(res.err.includes('pnpm'));
    });
    scenario(
      'manager receives intact args in the profile with local paths anchored at caller',
      async (box) => {
        const env = await manager(box),
          { run, dir, cwd } = box;
        const result = await run(
          [...scope, 'why', 'file:./with space.tgz', 'link:../stock', './a;b', '--profile', 'keep', '--help'],
          env
        );
        assert.equal(result.code, 0);
        assert.deepEqual(JSON.parse(result.out), [
          'shop',
          'why',
          'file:' + join(cwd, 'with space.tgz'),
          'link:' + resolve(cwd, '../stock'),
          join(cwd, 'a;b'),
          '--profile',
          'keep',
          '--help',
        ]);
        assert.ok(result.err.includes('diagnostic-only'));
        await absent(join(dir('shop'), 'cordis.yml'));
        const bad = await run([...scope, 'fail'], env);
        assert.equal(bad.code, 23);
        assert.ok(bad.err.includes('operation refused'));
        assert.ok(!bad.out);
      }
    );
    scenario('ordinary dependencies and bundles survive ordered installation and removal', async (box) => {
      const env = await manager(box),
        { dir, run } = box;
      const manifest = () => originalFile(join(dir('shop'), 'package.json'));
      const plain = await run([...scope, 'add', 'plain'], env);
      assert.equal(plain.code, 0);
      assert.ok(plain.err.includes('plain dependency'));
      assert.deepEqual((await manifest()).dsh.profile.bundles, [base]);
      assert.equal((await run([...scope, 'add', 'stock'], env)).code, 0);
      assert.deepEqual((await manifest()).dsh.profile.bundles, [base, 'stock']);
      const tree = await run(['shop', '--dump-config']);
      assert.equal(tree.code, 0);
      assert.ok(tree.out.includes('cordis:stock'));
      assert.equal((await run([...scope, 'remove', 'stock'], env)).code, 0);
      const after = await manifest();
      assert.deepEqual(after.dsh.profile.bundles, [base]);
      assert.deepEqual(after.dependencies, { plain: '1.0.0' });
    });
    scenario('a broken app overlay does not block a repair or reset the loader root', async (box) => {
      const env = await manager(box);
      const dir = box.dir('shop'),
        root = join(dir, 'cordis.yml'),
        overlay = join(dir, 'cordis.patch.yml');
      await box.custom('shop', [base]);
      await box.put(root, '# retained\n');
      await box.put(overlay, '- insert: [broken');
      for (const action of [['version-exemptions'], ['add', 'stock'], ['remove', 'stock']]) {
        const r = await box.run([...scope, ...action], env);
        assert.equal(r.code, 0);
        assert.equal(await readFile(root, 'utf8'), '# retained\n');
        assert.equal(await readFile(overlay, 'utf8'), '- insert: [broken');
      }
    });
    scenario('a disabled bundle stays disabled and unrelated manifest keys survive', async (box) => {
      const env = await manager(box),
        file = join(box.dir('shop'), 'package.json');
      await box.put(file, {
        name: 'shop',
        private: true,
        extra: 7,
        dependencies: { stock: '1.0.0' },
        dsh: { profile: { bundles: [base], theme: 'sand' } },
      });
      const r = await box.run([...scope, 'add', 'stock'], env);
      assert.equal(r.code, 0);
      const saved = await originalFile(file);
      assert.deepEqual(saved.dsh.profile, { bundles: [base], theme: 'sand' });
      assert.equal(saved.extra, 7);
      const more = await box.run([...scope, 'add', 'shop-inventory-extra'], env);
      assert.equal(more.code, 0);
      const next = await originalFile(file);
      assert.deepEqual(next.dsh.profile, { bundles: [base, 'shop-inventory-extra'], theme: 'sand' });
      assert.equal(next.extra, 7);
      assert.deepEqual(Object.keys(next.dependencies), ['stock', 'shop-inventory-extra']);
    });
    const original = process.env.DSH_TEST_PROJECT_BIN;
    const installed = original ? join(dirname(realpathSync(original)), '..', 'package.json') : undefined;
    const hasFresh =
      installed &&
      createRequire(installed)
        .resolve.paths('fresh')
        ?.some((d) => existsSync(join(d, 'fresh', 'package.json')));
    if (lang !== 'Original' || hasFresh)
      scenario(
        'an installation package shadows the local bundle even when it is an ordinary dependency',
        async (box) => {
          const env = await manager(box);
          const anchor = join(box.root, 'host', 'package.json');
          await box.put(anchor, { name: 'test-host' });
          await box.put(join(box.root, 'host', 'node_modules', 'fresh', 'package.json'), {
            name: 'fresh',
            version: '1.0.0',
          });
          env.DSH_LESSON_INSTALL_ANCHOR = hasFresh ? installed : anchor;
          const r = await box.run([...scope, 'add', 'fresh'], env);
          assert.equal(r.code, 0);
          assert.ok(r.err.includes('plain dependency'));
          const file = join(box.dir('shop'), 'package.json'),
            saved = await originalFile(file);
          assert.deepEqual(saved.dsh.profile.bundles, [base]);
          assert.equal(saved.dependencies.fresh, '1.0.0');
          saved.dsh.profile.bundles = ['fresh'];
          await box.put(file, saved);
          const tree = await box.run(['shop', '--dump-default-config'], env);
          assert.equal(tree.code, 0);
          assert.equal(tree.out.includes('cordis:stock'), false);
        }
      );
    if (lang !== 'Original')
      scenario('an installed bundle wins without traversing unrelated ancestor packages', async (box) => {
        const env = await manager(box);
        const anchor = join(box.root, 'host', 'package.json');
        await box.put(anchor, { name: 'test-host' });
        // An interrupted installation may leave a directory with no manifest.
        await mkdir(join(dirname(anchor), 'node_modules', 'shop-inventory-extra'), { recursive: true });
        for (const [name, root] of [
          ['stock', dirname(anchor)],
          ['shop-inventory-extra', box.root],
        ]) {
          const pkg = join(root, 'node_modules', name);
          await box.put(join(pkg, 'package.json'), {
            name,
            version: '1.0.0',
            dsh: { bundle: { patch: 'rows.yml' } },
          });
          await box.put(join(pkg, 'rows.yml'), '- insert: [{id: host, name: "cordis:installed"}]\n');
        }
        env.DSH_LESSON_INSTALL_ANCHOR = anchor;
        for (const name of ['stock', 'shop-inventory-extra'])
          assert.equal((await box.run([...scope, 'add', name], env)).code, 0);
        const tree = await box.run(['shop', '--dump-default-config'], env);
        assert.equal(tree.code, 0);
        assert.ok(tree.out.includes('cordis:installed'));
        assert.ok(tree.out.includes('cordis:stock'));
        const ordinary = await box.run(['shop', '--dump-default-config']);
        assert.ok(!ordinary.out.includes('cordis:installed'));
      });
    scenario('one unsupported member vetoes the entire proposed selection', async (box) => {
      const env = await manager(box);
      const r = await box.run([...scope, 'add', 'stock', 'foreign'], env);
      assert.equal(r.code, 1);
      const saved = await originalFile(join(box.dir('shop'), 'package.json'));
      assert.deepEqual(saved.dsh.profile.bundles, [base]);
      assert.deepEqual(saved.dependencies, { stock: '1.0.0', foreign: '1.0.0' });
    });
    scenario('repair failure does not claim the package tree was restored', async (box) => {
      const env = await manager(box),
        root = box.dir('shop'),
        file = join(root, 'package.json');
      await box.custom('shop', [base]);
      await box.put(join(root, 'break-repair'), '');
      const before = await readFile(file, 'utf8');
      const r = await box.run([...scope, 'add', 'late'], env);
      assert.equal(r.code, 1);
      assert.match(r.err, /could not be reinstalled|repair incomplete/);
      assert.equal(await readFile(file, 'utf8'), before);
      await absent(join(root, 'pnpm-lock.yaml'));
      await access(join(root, 'node_modules', 'late', 'package.json'));
    });
    scenario('an unreadable preflight reply defers to the installed package', async (box) => {
      const env = await manager(box);
      const r = await box.run([...scope, 'add', 'unknown'], env);
      assert.equal(r.code, 0);
      const saved = await originalFile(join(box.dir('shop'), 'package.json'));
      assert.deepEqual(saved.dsh.profile.bundles, [base, 'unknown']);
    });
    scenario(
      'child output is streamed without leaking preflight output or cutting it to the tail',
      async (box) => {
        const env = await manager(box);
        const r = await box.run([...scope, 'add', 'loud'], env);
        assert.equal(r.code, 0);
        assert.equal(r.out, 'start\n' + '响'.repeat(20000) + '\ninstalled\n');
        assert.ok(!r.err.includes('preflight-only'));
      }
    );
    scenario('incompatible named package rejected before installation', async (box) => {
      const env = await manager(box),
        { run, dir } = box;
      const r = await run([...scope, 'add', 'denied'], env);
      assert.equal(r.code, 1);
      await absent(join(dir('shop'), 'changed-package'));
      assert.deepEqual((await originalFile(join(dir('shop'), 'package.json'))).dependencies, {});
    });
    for (const lock of [true, false])
      scenario('late denial restores saved files ' + (lock ? 'with lock' : 'without lock'), async (box) => {
        const env = await manager(box),
          { run, dir, put, custom } = box;
        await custom('shop', [base]);
        const home = dir('shop'),
          file = join(home, 'package.json'),
          before = await readFile(file, 'utf8'),
          yaml = join(home, 'pnpm-lock.yaml');
        if (lock) await put(yaml, 'old-lock\n');
        const result = await run([...scope, 'add', 'late'], env);
        assert.equal(result.code, 1);
        assert.equal(await readFile(file, 'utf8'), before);
        if (lock) assert.equal(await readFile(yaml, 'utf8'), 'old-lock\n');
        else await absent(yaml);
        assert.equal(
          await readFile(join(home, 'repair-mode'), 'utf8'),
          lock ? '--frozen-lockfile' : '--config.lockfile=false'
        );
        await absent(join(home, 'node_modules', 'late'));
      });
    scenario('unsupported platform retains dependency but never activates a layer', async (box) => {
      const env = await manager(box);
      const result = await box.run([...scope, 'add', 'foreign'], env);
      assert.equal(result.code, 1);
      const saved = await originalFile(join(box.dir('shop'), 'package.json'));
      assert.deepEqual(saved.dsh.profile.bundles, [base]);
      assert.equal(saved.dependencies.foreign, '1.0.0');
    });
    if (lang !== 'Original')
      scenario('isolated manager and linked profile refusal', async (box) => {
        const env = await manager(box);
        const result = await box.run([...scope, 'check-env'], {
          ...env,
          DSH_CLI_TEST_VALUE: 'not-shared',
          LAUNCHER_TEST_SENTINEL: 'not-shared',
        });
        assert.equal(result.code, 0);
        assert.equal(result.out.trim(), 'isolated');
        await symlink(box.cwd, box.dir('alias'), 'dir');
        const link = await box.run(['plugin', '--profile', 'alias', 'version-exemptions'], env);
        assert.equal(link.code, 1);
        await absent(join(box.cwd, 'package.json'));
      });
    if (process.env.DSH_TEST_PNPM_NODE && process.env.DSH_TEST_PNPM_SCRIPT)
      scenario('real offline pnpm lifecycle', async (box) => {
        const archive = await inertArchive(box.root);
        const env = await manager(box, true);
        const m = () => originalFile(join(box.dir('shop'), 'package.json'));
        assert.equal((await box.run([...scope, 'add', '../stock.tgz'], env)).code, 0);
        assert.ok((await m()).dsh.profile.bundles.includes('stock'));
        assert.ok((await box.run(['shop', '--dump-default-config'])).out.includes('inventory'));
        assert.equal((await box.run([...scope, 'remove', 'stock'], env)).code, 0);
        assert.deepEqual((await m()).dsh.profile.bundles, [base]);
        assert.equal(archive, resolve(box.cwd, '../stock.tgz'));
      });
  }
}
