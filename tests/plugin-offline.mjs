// A finite, offline pnpm command double. Both ports and the original manager
// run the exact same child process, with a disposable profile as cwd.
import { readFileSync, writeFileSync, existsSync, mkdirSync, appendFileSync } from 'node:fs';
import { join, basename } from 'node:path';
const json = (name) => JSON.parse(readFileSync(name, 'utf8'));
const save = (name, value) => writeFileSync(name, JSON.stringify(value));
const root = process.cwd();
if (
  basename(root) !== 'profile' ||
  !existsSync('.test-package-dir') ||
  json('package.json').name !== 'dsh-profile-test'
)
  process.exit(97);
const [op, request, ...args] = process.argv.slice(2);
const mirror = args.some((v) => v === '--registry=https://mirror.example.org/');
const show = (v) => console.log(JSON.stringify(v));
const fail = (msg) => {
  console.error(msg);
  process.exit(1);
};
const existing = json('package.json');
const lock = 'pnpm-lock.yaml',
  deps = existing.dependencies;
const local = /^(file|link):/.test(request) || request?.startsWith('/');
const [name, ver] = local ? ['local', '1.0.0'] : String(request).split('@');
if (!/^[a-z][a-z0-9-]*$/.test(name) && op !== 'install') process.exit(99);
const version = ver || '1.0.0';
const pack = (id, v) => ({
  name: id,
  version: v,
  description: 'seasonal stock',
  ...(id === 'ordinary' ? {} : { dsh: { bundle: { patch: 'rows.yml' } } }),
  ...(id === 'incompatible' || v === '3.0.0' ? { engines: { dsh: '>=9' } } : {}),
  ...(v === '1.1.0' ? { deprecated: 'move to 2' } : {}),
});
const publish = (n, v) => {
  const dir = join('node_modules', n);
  mkdirSync(dir, { recursive: true });
  save(join(dir, 'package.json'), pack(n, v));
  save(join(dir, 'rows.yml'), [{ insert: [{ id: n + '-row', name: 'cordis:inventory' }] }]);
};
appendFileSync(
  '.test-calls',
  op + ' ' + (op === 'install' ? 'repair' : name) + ' ' + (mirror ? 'mirror' : 'default') + '\n'
);
if (op === 'config') {
  console.log('offline\nhttps://registry.npmjs.org/');
} else if (op === 'view') {
  if (name === 'invalid') console.log('not JSON');
  else if (name === 'missing') fail('ERR_PNPM_FETCH_404');
  else if (name === 'retry' && !mirror) fail('ENOTFOUND');
  else if (args.includes('versions'))
    show({
      versions: ['0.5.0', '1.0.0', '1.1.0', '1.2.0', '2.0.0', '3.0.0'],
      'dist-tags': { latest: '2.0.0' },
      time: { '1.1.0': '2024-12-01' },
    });
  else if (name === 'many') show([pack(name, '0.1.0'), pack(name, '1.0.0')]);
  else show(pack(name, version));
} else if (op === 'add') {
  if (name === 'hang' || name === 'slow') {
    writeFileSync('.test-entered', 'ok');
    await new Promise((r) => setTimeout(r, name === 'hang' ? 7000 : 350));
  }
  if (
    name === 'build' &&
    !/fruit:\s*true/.test(existsSync('pnpm-workspace.yaml') ? readFileSync('pnpm-workspace.yaml', 'utf8') : '')
  )
    fail('ERR_PNPM_IGNORED_BUILDS\nIgnored build scripts: fruit');
  if (name === 'retry' && mirror && deps.leak) fail('not restored');
  if ((name === 'retry' && !mirror) || name === 'fail' || name === 'broken') {
    deps.leak = '2.0.0';
    save('package.json', existing);
    writeFileSync(lock, 'dirty');
    fail(name === 'retry' ? 'ECONNRESET' : 'ENOSPC simulated-input-only');
  }
  if (name === 'extra' && version === '2.0.0' && !args.includes('--save-exact')) fail('missing exact flag');
  deps[name] = version;
  if (name === 'multi') deps.second = '2.0.0';
  save('package.json', existing);
  writeFileSync(lock, 'changed');
  publish(name, name === 'wrong' ? '1.0.1' : version);
  if (name === 'late' || name === 'repairfail') {
    const meta = pack(name, version);
    meta.engines = { dsh: '>=15' };
    save(join('node_modules', name, 'package.json'), meta);
    if (name === 'repairfail') writeFileSync('.test-repair-fails', 'yes');
  }
  if (name === 'source') {
    console.log('x'.repeat(20000) + ' synthetic-only');
  }
} else if (op === 'remove') {
  delete deps[name];
  save('package.json', existing);
  writeFileSync(lock, 'removed');
} else if (op === 'install') {
  if (existsSync('.test-repair-fails')) fail('repair refused');
  if (!['--frozen-lockfile', '--config.lockfile=false'].includes(request)) fail('repair flag missing');
  writeFileSync('.test-repaired', request);
} else process.exit(96);
