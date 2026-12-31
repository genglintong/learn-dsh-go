// Maintainer check for trusted teaching snapshots. All Git worktrees belong to
// a disposable local clone, never to the reader's checkout.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const pairs = [
  ['001', '00', '01'], ['015', '01', '02'], ['034', '02', '03'],
  ['045', '04-start', '04'], ['065', '04', '05'], ['071', '04', '05'],
  ['081', '05', '06'], ['089', '08-start', '08'], ['093', '07-start', '07'],
  ['09', '09-start', '09'],
];
const base = mkdtempSync(join(tmpdir(), 'course-tags-'));
const repo = join(base, 'repo');
const tree = tag => join(base, 'lesson-' + tag);

function run(cwd, command, args, expected = 0) {
  const result = spawnSync(command, args, { cwd, encoding: 'utf8', timeout: 240_000 });
  const label = command + ' ' + args[0];
  // Keep stdout and stderr local. A failed installation, signal or timeout
  // must never count as the exercise's expected assertion failure.
  assert.ifError(result.error);
  assert.equal(result.status, expected, label + ' exited with ' + (result.signal ?? result.status));
  return result.stdout;
}

function prepare(tag) {
  const ref = 'refs/tags/lesson-' + tag;
  const cwd = tree(tag);
  run(repo, 'git', ['merge-base', '--is-ancestor', ref, 'HEAD']);
  run(repo, 'git', ['worktree', 'add', '--detach', '--quiet', cwd, ref]);
  const read = name => readFileSync(join(cwd, name), 'utf8');
  assert.match(read('LICENSE'), /^MIT License/);
  assert.match(read('licenses/CC-BY-4.0.txt'), /^Attribution 4\.0 International/);
  assert.match(read('THIRD_PARTY.md'), /DeepSeek Harness/);
  for (const [name, pkg] of Object.entries(JSON.parse(read('package-lock.json')).packages)) {
    if (!name) continue;
    assert.match(pkg.resolved, /^https:\/\/registry\.npmjs\.org\//, name);
    assert.match(pkg.integrity, /^sha512-/, name);
  }
  run(cwd, 'npm', ['ci', '--no-fund', '--no-audit', '--ignore-scripts']);
}

function exercise(number, tag, starter) {
  const sdk = number === '09';
  const args = ['tests/lesson.mjs', number];
  if (!sdk) args.push('--practice', tree(tag));
  const output = run(sdk ? tree(tag) : process.cwd(), process.execPath, args, starter ? 1 : 0);
  if (starter) {
    assert.match(output, /not ok \d+ - chapter \d+ /);
    assert.match(output, /# fail [1-9]/);
    assert.match(output, sdk ? /closed|initialize/ : /ERR_ASSERTION/);
  } else {
    assert.match(output, /# pass [1-9]/);
    assert.match(output, /# fail 0\b/);
  }
}

try {
  run(process.cwd(), 'git', ['clone', '--quiet', '--no-hardlinks', '--no-checkout', '.', repo]);
  const tags = new Set(pairs.flatMap(([, from, to]) => [from, to]));
  for (const tag of tags) {
    console.log('准备 lesson-' + tag);
    prepare(tag);
  }
  for (const [lesson, from, to] of pairs) {
    console.log('%s  lesson-%s → lesson-%s', lesson, from, to);
    exercise(lesson, from, true);
    exercise(lesson, to, false);
    console.log('%s  起点按预期失败，完成版通过。', lesson);
  }
  console.log('%d 个快照、%d 组练习已验证。', tags.size, pairs.length);
} finally {
  rmSync(base, { recursive: true, force: true });
}
