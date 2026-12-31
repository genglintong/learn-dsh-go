// A finite offline package manager for the CLI contract. All paths are under
// the test's throwaway profile. Never pass through to a system package manager.
import { existsSync, readFileSync, writeFileSync, mkdirSync, rmSync } from 'node:fs';
import { join, basename } from 'node:path';

const args = process.argv.slice(2),
  [command, spec] = args;
const file = 'package.json';
if (!existsSync(file) || !existsSync('test-sandbox')) process.exit(86);
const manifest = JSON.parse(readFileSync(file, 'utf8'));
const write = (file, value) => writeFileSync(file, JSON.stringify(value, null, 2) + '\n');
const stock = (name) => ({ name, version: '1.0.0', dsh: { bundle: { patch: 'rows.yml' } } });
const install = (pkg, as = pkg.name) => {
  const root = join('node_modules', as);
  mkdirSync(root, { recursive: true });
  write(join(root, 'package.json'), pkg);
  writeFileSync(join(root, 'rows.yml'), '- insert: [{id: ' + as + ', name: "cordis:stock"}]\n');
};
if (command === 'view') {
  const name = spec.split('@')[0];
  const meta = stock(name);
  if (name === 'unknown') process.exit(2);
  if (name === 'loud') process.stderr.write('preflight-only\n');
  if (name === 'denied') meta.engines = { dsh: '>=14' };
  process.stdout.write(JSON.stringify(meta) + '\n');
} else if (command === 'why') {
  process.stdout.write(JSON.stringify([basename(process.cwd()), ...args]) + '\n');
  process.stderr.write('diagnostic-only\n');
} else if (command === 'check-env') {
  const leaks = ['LAUNCHER_TEST_SENTINEL', 'DSH_CLI_TEST_VALUE'].filter((name) => !!process.env[name]);
  process.stdout.write(leaks.length ? 'unexpected-environment\n' : 'isolated\n');
} else if (command === 'fail') {
  process.stderr.write('operation refused\n');
  process.exitCode = 23;
} else if (command === 'add') {
  const name = spec;
  if (
    ![
      'stock',
      'shop-inventory-extra',
      'fresh',
      'unknown',
      'loud',
      'plain',
      'denied',
      'late',
      'foreign',
      'badrows',
    ].includes(name)
  )
    process.exit(83);
  const pkg = stock(name);
  if (name === 'late') pkg.engines = { dsh: '>=14' };
  if (name === 'foreign') pkg.dsh.bundle.platforms = ['aix'];
  if (name === 'plain') delete pkg.dsh;
  install(pkg);
  if (name === 'badrows') writeFileSync(join('node_modules', name, 'rows.yml'), '- insert: [broken');
  manifest.dependencies ??= {};
  manifest.dependencies[name] = '1.0.0';
  if (name === 'stock' && args[2] === 'foreign') {
    const foreign = stock('foreign');
    foreign.dsh.bundle.platforms = ['aix'];
    install(foreign);
    manifest.dependencies.foreign = '1.0.0';
  }
  write(file, manifest);
  writeFileSync('pnpm-lock.yaml', 'changed\n');
  writeFileSync('changed-package', name);
  if (name === 'loud') process.stdout.write('start\n' + '响'.repeat(20000) + '\n');
  process.stdout.write('installed\n');
} else if (command === 'remove' && spec === 'stock') {
  delete manifest.dependencies.stock;
  rmSync('node_modules/stock', { recursive: true, force: true });
  write(file, manifest);
} else if (command === 'install') {
  const rollback = args[1];
  if (existsSync('break-repair')) process.exit(22);
  if (!['--config.lockfile=false', '--frozen-lockfile'].includes(rollback)) process.exit(84);
  for (const name of ['late', 'badrows'])
    if (!manifest.dependencies?.[name]) rmSync(join('node_modules', name), { recursive: true, force: true });
  writeFileSync('repair-mode', rollback);
} else process.exit(85);
