// A package or method name is a navigation anchor, never an equivalence score.
// Compare the inventory to immutable git objects, even in a dirty checkout.
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import { readFileSync, readdirSync } from 'node:fs';

const pinned = '841f76d3c51966375ebed9b25512ebce4ac02079';
const doc = readFileSync('docs/go-gaps.md', 'utf8');
const groups = { R: [], M: [], B: [], D: [], A: [] };
const ids = new Set();
for (const line of doc.split('\n')) {
  if (!/^\| [RMBDA]\d\d /.test(line)) continue;
  const [, id, names, state, note] = line.split('|').map(v => v.trim());
  assert.ok(!ids.has(id) && /^(实测|部分|待验|缺实现|支撑)$/.test(state) && note.length > 12, line);
  ids.add(id);
  const tokens = names.match(/[a-z][a-z./-]*/g);
  assert.ok(tokens?.length, line);
  groups[id[0]].push(...tokens);
}
for (const [key, entries] of Object.entries(groups)) {
  assert.ok(entries.length, key);
  assert.equal(new Set(entries).size, entries.length, 'duplicate in ' + key);
}
assert.ok(doc.includes(pinned));
for (const [dir, files] of [['go/cmd/dsh', /^sdk.*(?<!_test)\.go$/], ['ts', /^sdk.*\.ts$/]]) {
  const code = readdirSync(dir).filter(f => files.test(f)).map(f => readFileSync(dir + '/' + f, 'utf8')).join('\n');
  for (const key of groups.R) assert.ok(code.includes('"' + key + '"') || code.includes("'" + key + "'"), dir + ' missing ' + key);
}
const repo = process.argv[2];
if (repo && repo !== '--local') {
  const git = (...args) => execFileSync('git', ['-C', repo, ...args], { encoding: 'utf8' });
  const blob = path => git('show', pinned + ':' + path);
  const methods = blob('packages/sdk/protocol/src/types.ts');
  const source = [...methods.matchAll(/export interface HarnessSdk(?:HostRequest|ClientRequest|Request|Notification)Map \{([\s\S]*?)^\}/gm)]
    .flatMap(([, body]) => Array.from(body.matchAll(/^  '([^']+)':/gm), m => m[1]));
  // Parse only the direct id rows. Deployment YAML also contains !!js.
  // Reading the inventory never evaluates boot-time expressions.
  const bundle = profile => Array.from(blob('packages/bundle/' + profile + '/cordis.patch.yml')
    .matchAll(/^    - id: ([a-z0-9-]+)$/gm), m => m[1]);
  const dirs = parent => git('ls-tree', '-d', '--name-only', pinned + ':' + parent).trim().split('\n');
  const minimal = bundle('sdk-minimal'), base = bundle('base');
  const checks = { R: source, M: minimal, B: base.filter(id => !minimal.includes(id)), D: dirs('packages'), A: dirs('apps') };
  for (const [group, values] of Object.entries(checks)) {
    assert.deepEqual([...groups[group]].sort(), values.sort(), group + ' does not match ' + pinned);
  }
  console.log('固定提交已核对。SDK 名称 %d，最小配置 %d，基础配置额外条目 %d，包目录 %d，应用目录 %d。',
    ...Object.values(groups).map(entries => entries.length));
} else if (repo !== '--local') {
  console.error('Usage: npm run compare:surface -- <upstream-git-directory>');
  process.exitCode = 2;
}
