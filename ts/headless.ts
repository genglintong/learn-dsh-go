import { randomUUID } from 'node:crypto';
import { readFile, realpath } from 'node:fs/promises';
import { homedir } from 'node:os';
import { join } from 'node:path';
import type { App } from './app.js';
import { configuredDshHome } from './deepseek-upload-index.js';
import { Failure } from './errors.js';
import { help, jsonRequested, parseHeadless, readTask, required } from './headless-args.js';
import { RunOutput } from './headless-output.js';
import type { Model } from './runtime.js';
import { runHeadlessRuntime } from './sdk.js';
import { loadSDKConfig } from './sdk-model-catalog.js';
import type { Start } from './launcher.js';
import { maxParallelToolCalls } from './sdk-tool-scheduler.js';

function failure(error: unknown) {
  const text = error instanceof Failure ? error.message : '';
  if (text === 'unknown_session') return 'session does not exist; omit --session-id to start a new Session';
  if (text === 'session_already_open') return 'session is already open';
  if (text.startsWith('subagent session ')) return 'a subagent session cannot be driven directly';
  if (
    [
      'session was recorded in another working directory',
      'session recorded no working directory, so it cannot be adopted',
      'headless requires a persisted Session',
      'session has an agent preset this runner cannot compose',
      'session_corrupt',
      'session_io',
      'invalid_config',
      'session_format_unsupported',
      'invalid_session',
      required,
    ].includes(text)
  )
    return text;
  return 'could not complete headless task';
}

export async function runHeadless(
  start: Start,
  appFactory: (store: string, limit: number) => (model: Model) => App
): Promise<number> {
  let opts;
  try {
    opts = parseHeadless(start.args, !!process.stdin.isTTY);
  } catch (error) {
    return new RunOutput('', jsonRequested(start.args)).fail(
      error instanceof Failure ? error.message : 'invalid options',
      true
    );
  }
  if (opts.help) {
    process.stdout.write(help);
    return 0;
  }
  const out = new RunOutput(opts.sessionId ?? 'session-' + randomUUID(), opts.json);
  try {
    if (process.env.DSH_STORE) return out.fail('headless requires native session storage');
    if (!configuredDshHome()) process.env.DSH_HOME = join(homedir(), '.dsh-lesson');
    let base = await readFile(new URL('../../go/profiles/headless.yml', import.meta.url), 'utf8');
    if (process.platform === 'win32')
      base = base.replaceAll('tool-bash', 'tool-pwsh').replaceAll('bash-sandbox', 'pwsh-sandbox');
    const config = await loadSDKConfig([...start.paths, ...opts.patches], base, start.changes);
    if (opts.permission && !config.permissions.presets?.has(opts.permission))
      return out.fail('permission: unknown preset (known: read-only, workspace-write, danger-full-access)');
    const mode = process.env.DSH_PERMISSION_MODE;
    if (mode) {
      if (mode !== 'danger-full-access' && mode !== 'workspace-write' && mode !== 'read-only')
        return out.fail('invalid permission mode');
      config.permissions.mode = config.permissions.defaultPreset = mode;
      config.approval!.policy = config.permissions.presets?.get(mode)?.approval;
    }
    config.permissions.additionalRoots = [...(config.permissions.additionalRoots ?? []), ...opts.roots];
    const task = await readTask(opts.task);
    const cwd = await realpath(process.cwd());
    const store = join(configuredDshHome()!, 'lesson-sdk');
    const create = appFactory(store, maxParallelToolCalls(process.env.DSH_MAX_PARALLEL_TOOL_CALLS));
    await runHeadlessRuntime(create, store, config, opts, cwd, task, out);
    return await out.finish();
  } catch (error) {
    return out.fail(failure(error));
  }
}
