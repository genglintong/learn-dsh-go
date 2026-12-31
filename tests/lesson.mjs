import { spawnSync } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { lesson } from './course-map.mjs';

function launch(command, args) {
  const result = spawnSync(command, args, { stdio: 'inherit' });
  return result.status ?? 1;
}

const selection = process.argv[2];
let pattern;
if (/^(0[0-9][0-9]|100)$/.test(selection ?? '') && selection !== '000') {
  const number = Number(selection);
  const { file, gate, focused } = lesson(number);
  const lines = readFileSync(file, 'utf8').split('\n');
  const index = lines.findIndex(line => line.startsWith(`## ${selection} `));
  if (index === -1) throw new Error(`Lesson ${selection} is missing from ${file}`);
  console.log(`${lines[index].slice(3)} · ${file}:${index + 1}`);
  if (number === 100) process.exit(launch('npm', ['run', 'verify']));
  pattern = `^chapter ${gate} ` + (focused ?? '');
} else if (/^0[1-9]$/.test(selection ?? '')) {
  pattern = `^chapter ${selection} `;
} else {
  console.error('Usage: npm run lesson -- 001 (001–100) or -- 01 (stage 01–09)');
  process.exit(2);
}

const build = launch('npm', ['run', 'build']);
if (build !== 0) process.exit(build);
process.exit(launch(process.execPath, [
  '--test', '--test-name-pattern', pattern, 'tests/contract.mjs',
]));
