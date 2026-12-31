import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const commit = '841f76d3c51966375ebed9b25512ebce4ac02079';
const npmRegistry = 'https://registry.npmjs.org';
const upstream = process.argv[2];
if (!upstream) {
  console.error('Usage: npm run compare:upstream -- <path-to-upstream-dsh-git-checkout>');
  process.exit(2);
}
const repo = resolve(upstream);
const script = fileURLToPath(import.meta.url);
const cleanEnv = { PATH: process.env.PATH };
const base = process.env.DSH_COMPARE_TEMP;

function command(bin, args, options = {}) {
  const result = spawnSync(bin, args, { env: cleanEnv, stdio: 'inherit', ...options });
  assert.ifError(result.error);
  if (result.status !== 0) throw new Error(`${bin} exited ${result.status ?? result.signal}`);
  return result.stdout;
}

if (base) {
  const snapshot = join(base, 'original');
  const runner = join(base, 'runner');
  mkdirSync(snapshot);
  mkdirSync(runner);
  const tarball = join(base, 'original.tar');
  command('git', ['-C', repo, 'archive', '--output=' + tarball, commit]);
  command('tar', ['-xf', tarball, '-C', snapshot]);
  writeFileSync(join(runner, 'package.json'), '{"name":"dsh-offline-comparison","private":true}\n');
  command('pnpm', [
    'add', '--store-dir', join(base, 'store'), '--ignore-scripts', '--registry', npmRegistry,
    '--reporter=append-only', '--config.auto-install-peers=false',
    'vitest@4.1.11', 'vite@8.2.2', 'vite-tsconfig-paths@6.1.1', 'typescript@6.0.3',
    'diff@9.0.0', 'eventsource-parser@3.1.0', 'zod@4.6.6', 'semver@7.8.5', 'yaml@2.9.0',
    '@js-temporal/polyfill@0.5.1', 'rrule@2.8.1',
  ], { cwd: runner });
  symlinkSync(join(runner, 'node_modules'), join(snapshot, 'node_modules'), 'dir');
  const config = 'keyless-vitest.config.ts';
  copyFileSync(new URL('./upstream-vitest.config.ts', import.meta.url), join(snapshot, config));
  const comparison = 'keyless-http-comparison.spec.ts';
  copyFileSync(new URL('./upstream-http.spec.ts', import.meta.url), join(snapshot, comparison));
  const controller = 'keyless-controller.spec.ts';
  copyFileSync(new URL('./upstream-controller.spec.ts', import.meta.url), join(snapshot, controller));
  const turn = 'keyless-turn.spec.ts';
  copyFileSync(new URL('./upstream-turn.spec.ts', import.meta.url), join(snapshot, turn));
  const delegation = 'keyless-delegation.spec.ts';
  copyFileSync(new URL('./upstream-delegation.spec.ts', import.meta.url), join(snapshot, delegation));
  command(join(runner, 'node_modules', '.bin', 'vitest'), [
    'run', '--config', config,
    'packages/sdk/protocol/tests/transport.spec.ts',
    'packages/llm/llm-deepseek/tests/stream.spec.ts',
    'packages/core/session/tests/fork.spec.ts', 'packages/core/session/tests/repair.spec.ts',
    'packages/core/agent-loop/tests/tool-order.spec.ts',
    'packages/core/agent-loop/tests/loop.spec.ts',
    'packages/subagent/subagent/tests/assistant-output.spec.ts',
    'packages/subagent/subagent/tests/continuation-messages.spec.ts',
    comparison, controller, delegation, turn,
  ], { cwd: snapshot, env: { ...cleanEnv, DSH_LESSON_ROOT: process.cwd(), DSH_COMPARE_COMMIT: commit } });
} else {
  const temporary = mkdtempSync(join(tmpdir(), 'dsh-upstream-keyless-'));
  try {
    command('npm', ['exec', '--yes', '--registry', npmRegistry,
      '--package=node@24.22.3', '--package=pnpm@11.28.5', '--', 'node', script, repo,
    ], { env: { ...cleanEnv, npm_config_cache: join(temporary, 'npm-cache'), DSH_COMPARE_TEMP: temporary } });
  } finally {
    rmSync(temporary, { recursive: true, force: true });
  }
}
