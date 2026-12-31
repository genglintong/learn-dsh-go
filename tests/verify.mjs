// Keep the very same test binary that ran the Go CLI tests. A later Go
// compiler failure must not look like a failure inside a scheduler scenario.
import { spawnSync } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('../', import.meta.url));
const go = join(root, 'go');
const contracts = process.argv[2] === '--contracts';
const tests = ['tests/privacy-test.mjs', 'tests/course.mjs', 'tests/contract.mjs'];

function run(command, args, options = {}) {
  const child = spawnSync(command, args, { cwd: go, stdio: 'inherit', encoding: 'utf8', ...options });
  if (child.error) throw child.error;
  if (child.status !== 0) throw new Error(command + ' exited with ' + (child.signal ?? child.status));
  return child.stdout;
}

function packages(pattern) {
  const output = run('go', ['list', pattern], { stdio: ['ignore', 'pipe', 'inherit'] });
  return output.trim().split(/\s+/);
}

if (!contracts) {
  run('go', ['test', './...']);
} else {
  const [cli] = packages('./cmd/dsh');
  const all = packages('./...');
  if (!all.includes(cli)) throw new Error('CLI tests are missing from go list');
  const others = all.filter(pkg => pkg !== cli);
  const temp = mkdtempSync(join(tmpdir(), 'dsh-verify-'));
  try {
    const binary = join(temp, process.platform === 'win32' ? 'scheduler.exe' : 'scheduler');
    run('go', ['test', '-o', binary, cli]);
    if (others.length) run('go', ['test', ...others]);
    run(process.execPath, ['--test', ...process.argv.slice(3), ...tests], {
      cwd: root, env: { ...process.env, DSH_TEST_GO_SCHEDULER_BIN: binary },
    });
  } finally {
    rmSync(temp, { force: true, recursive: true });
  }
}
