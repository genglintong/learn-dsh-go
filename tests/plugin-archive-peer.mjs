import { strict as assert } from 'node:assert';
import { copyFile, readFile } from 'node:fs/promises';
import { join } from 'node:path';
import { setup, close, m, dir } from './plugin-test-host.mjs';
let stage = 'open';
try {
  const {
    DSH_TEST_PNPM_NODE: command,
    DSH_TEST_PNPM_SCRIPT: program,
    DSH_TEST_PACKAGE_ARCHIVE: archive,
  } = process.env;
  await setup({
    blank: true,
    packageManager: {
      command,
      args: [program, '--config.offline=true', '--config.ignore-scripts=true', '--config.ignore-pnpmfile=true'],
    },
    config: { fallbackRegistries: [] },
  });
  const bundle = join(dir, 'stock.tgz');
  await copyFile(archive, bundle);
  const profile = async () => JSON.parse(await readFile(join(dir, 'package.json'), 'utf8'));
  stage = 'inspect';
  assert.equal((await m.inspect(bundle)).kind, 'tarball');
  stage = 'install';
  const add = await m.installBundle(bundle, { enabled: false });
  stage = add.error?.code ?? 'added';
  assert.deepEqual(
    [add.application, add.bundle, add.version, add.changed],
    ['restart-required', 'stock', '1.0.0', true]
  );
  const pkg = await profile();
  assert.ok(pkg.dependencies.stock);
  assert.ok(!pkg.dsh.profile.bundles.includes('stock'));
  stage = 'inventory';
  const stock = (await m.listBundles()).find((v) => v.name === 'stock');
  assert.deepEqual([stock.installed, stock.rows[0].rowId], [true, 'inventory']);
  stage = 'remove';
  const removed = await m.removeBundle('stock');
  assert.equal(removed.application, 'restart-required');
  assert.ok(!(await profile()).dependencies?.stock);
  console.log('ok');
} catch {
  console.error('stage ' + stage);
  process.exitCode = 1;
} finally {
  await close();
}
