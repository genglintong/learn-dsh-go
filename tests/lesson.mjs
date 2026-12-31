import { spawnSync } from 'node:child_process';

const chapter = process.argv[2];
if (!/^(0[1-6])$/.test(chapter ?? '')) {
  console.error('Usage: npm run lesson -- 01 (choose 01–06)');
  process.exit(2);
}
const build = spawnSync('npm', ['run', 'build'], { stdio: 'inherit' });
if (build.status !== 0) process.exit(build.status ?? 1);
const check = spawnSync(process.execPath, [
  '--test', '--test-name-pattern', `^chapter ${chapter} `, 'tests/contract.mjs',
], { stdio: 'inherit' });
process.exit(check.status ?? 1);
