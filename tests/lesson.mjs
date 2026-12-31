import { spawnSync } from 'node:child_process';
import { resolve } from 'node:path';
import { lesson } from './course-map.mjs';

function launch(command, args, options = {}) {
  const result = spawnSync(command, args, { stdio: 'inherit', ...options });
  if (result.error) console.error(result.error.message);
  return result.status ?? 1;
}

const [selection, flag, directory, ...extra] = process.argv.slice(2);
const isLesson = /^(0[0-9]{2}|100)$/.test(selection) && selection !== '000';
const isStage = /^[0-9]{2}$/.test(selection) && selection !== '00';
const readOnly = isLesson && flag === '--read' && directory === undefined;
const practice = isLesson && selection !== '100' && flag === '--practice' && directory;
if ((!isLesson && !isStage) || extra.length || (flag !== undefined && !readOnly && !practice)) {
  console.error('Usage: npm run lesson -- 001 [--read | --practice <dir>] (001–099, 100 runs verify) or npm run lesson -- 01 (01–99)');
  process.exit(2);
}

let pattern = `^chapter ${selection} `;
if (isLesson) {
  const item = lesson(Number(selection));
  console.log(`${item.title} · ${item.file}:${item.line}`);
  if (readOnly) {
    console.log('\n' + item.exercise);
    console.log(`\n运行关联检查  npm run lesson -- ${selection}`);
    process.exit(0);
  }
  if (item.pattern === null) process.exit(launch('npm', ['run', 'verify']));
  pattern = item.pattern;
}

const cwd = practice ? resolve(directory) : process.cwd();
const env = { ...process.env };
if (practice) {
  console.log('练习目录  ' + cwd);
  env.DSH_TEST_GO_BIN = resolve(cwd, 'dist/dsh-go');
  env.DSH_TEST_TS_ENTRY = resolve(cwd, 'dist/ts/cli.js');
}
const build = launch('npm', ['run', 'build'], { cwd });
if (build !== 0) process.exit(build);
const suite = isLesson || Number(selection) <= 8 ? 'tests/course-contract.mjs' : 'tests/contract.mjs';
process.exit(launch(process.execPath, ['--test', '--test-name-pattern', pattern, suite], { env }));
