import { readFileSync, writeFileSync } from 'node:fs';
import { setTimeout as delay } from 'node:timers/promises';
import { basename } from 'node:path';
if (
  basename(process.cwd()) !== 'profile' ||
  JSON.parse(readFileSync('package.json', 'utf8')).name !== 'dsh-profile-test'
)
  process.exit(95);
const args = process.argv.slice(2);
if (args.includes('add')) {
  writeFileSync('.test-started', 'ok');
  await delay(8500);
  process.exitCode = 1;
} else if (args.includes('config')) console.log('https://registry.npmjs.org/');
else process.exitCode = 96;
