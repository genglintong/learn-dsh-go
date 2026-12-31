import { handles } from './launcher-args.js';
import { launch, type Start } from './launcher.js';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { homedir, tmpdir } from 'node:os';
import { join } from 'node:path';
import { App } from './app.js';
import { DeepSeek } from './deepseek.js';
import { serve } from './rpc.js';
import { sdkSessionBreakdown, sdkSessionPressure, sdkSessionUsage, sdkTurnUsage } from './sdk-usage.js';
import { configuredDshHome } from './deepseek-upload-index.js';
import { maxParallelToolCalls } from './sdk-tool-scheduler.js';
import { configuredTools } from './extensions.js';
import { Failure } from './errors.js';
import { maxRounds, scripted, type Model } from './runtime.js';
import { Journal } from './store.js';
import { Registry } from './tools.js';

function appFactory(store = process.env.DSH_STORE, sdkToolLimit?: number): (model: Model) => App {
  const limit = maxRounds(process.env.DSH_MAX_ROUNDS);
  const profile = process.env.DSH_PROFILE ?? '';
  const registry = new Registry(profile, configuredTools(process.env.DSH_EXTENSIONS), sdkToolLimit === undefined || profile !== '');
  const session = process.env.DSH_SESSION || 'demo';
  const journal = store ? new Journal(store) : undefined;
  const audit = process.env.DSH_AUDIT || '0';
  if ((audit !== '0' && audit !== '1') || (audit === '1' && !journal)) throw new Failure('invalid_config');
  return model => new App(model, registry, limit, session, journal, audit === '1', sdkToolLimit);
}

function legacyModel(): Model {
  const provider = process.env.DSH_PROVIDER || 'scripted';
  switch (provider) {
    case 'scripted': return scripted;
    case 'deepseek':
    case 'chat-completions':
      return new DeepSeek(process.env.DSH_BASE_URL ?? '', process.env.DSH_MODEL ?? '', process.env.DEEPSEEK_API_KEY ?? '', provider);
    default: throw new Failure('invalid_config');
  }
}

function sdkStoreRoot(): string | undefined {
  const home = configuredDshHome();
  return process.env.DSH_STORE || (home ? join(home, 'lesson-sdk') : undefined);
}

async function sdkMode(start: Start): Promise<void> {
  const controller = start.runtime === 'lesson-controller';
  const [{ serveSDK }, { loadSDKConfig }] = await Promise.all([import('./sdk.js'), import('./sdk-model-catalog.js')]);
  let base: string | undefined;
  if (start.runtime === 'acp' || start.runtime === 'sdk') {
    if (!configuredDshHome()) process.env.DSH_HOME = join(homedir(), '.dsh-lesson');
    base = await readFile(new URL('../../go/profiles/headless.yml', import.meta.url), 'utf8');
    if (process.platform === 'win32')
      base = base.replaceAll('tool-bash', 'tool-pwsh').replaceAll('bash-sandbox', 'pwsh-sandbox');
  }
  const config = await loadSDKConfig(start.paths, base, start.changes, start.runtime);
  config.profileDir=start.dir;
  config.entries=start.entries;
  if ((controller || config.subagents) && (!process.env.DSH_HOME?.trim() || process.env.DSH_STORE)) throw new Failure('invalid_config');
  config.controller = controller;
  const sdkToolLimit = maxParallelToolCalls(process.env.DSH_MAX_PARALLEL_TOOL_CALLS);
  const store = sdkStoreRoot();
  if (store && start.runtime === 'acp') {
    const { serveACP } = await import('./acp.js');
    return serveACP(appFactory(store, sdkToolLimit), store, config);
  }
  if (store) return serveSDK(appFactory(store, sdkToolLimit), store, config);

  const temporary = await mkdtemp(join(tmpdir(), 'dsh-lesson-sdk-'));
  try {
    await serveSDK(appFactory(temporary, sdkToolLimit), temporary, config);
  } finally {
    await rm(temporary, { recursive: true, force: true });
  }
}

async function cli(args: string[]): Promise<number> {
  if (handles(args)) {
    return launch(args, configuredDshHome(), async (start) => {
      if (start.runtime === 'headless') {
        const { runHeadless } = await import('./headless.js');
        return runHeadless(start, appFactory);
      }
      try {
        if (start.args.length || process.env.DSH_EXTENSIONS?.split(',').includes('workbench')) throw new Failure('invalid_config');
        await sdkMode(start);
        return 0;
      } catch (e) {
        process.stderr.write((e instanceof Failure ? e.message : 'internal_error') + '\n');
        return 1;
      }
    });
  }
  const delegated = args.length === 2 && args[0] === 'delegate';
  const nativeFork = args[0] === 'fork';
  const fork = args.length === 1 && args[0] === 'fork-seed';
  const rpc = args.length === 1 && args[0] === 'rpc';
  const command = args.length === 2 && ['run', 'replay', 'attempts', 'usage'].includes(args[0]);
  const usageProjection = args.length === 3 && args[0] === 'usage' && ['--session', '--pressure', '--breakdown'].includes(args[1]);
  if (!delegated && !nativeFork && !fork && !rpc && !command && !usageProjection) {
    process.stderr.write('usage: dsh run <prompt> | replay <session> | attempts <session> | usage [--session|--pressure|--breakdown] <session> | rpc | delegate <prompt> | fork-seed | fork [--zstd] <parent> <child> [boundary] | --profile <sdk-minimal|sdk|acp|lesson-controller> [--patch <file>]\n');
    return 2;
  }
  try {
    if (delegated) {
      const profile = process.env.DSH_PROFILE;
      if ((profile && profile !== 'default') || process.env.DSH_EXTENSIONS || process.env.DSH_STORE ||
          (process.env.DSH_AUDIT && process.env.DSH_AUDIT !== '0')) throw new Failure('invalid_config');
      const { delegate, scriptedLead } = await import('./delegate.js');
      const worker = legacyModel();
      const result = await delegate(worker === scripted ? scriptedLead : worker, worker, args[1], maxRounds(process.env.DSH_MAX_ROUNDS));
      process.stdout.write(JSON.stringify(result) + '\n');
      return 0;
    }
    if (nativeFork) {
      const { forkNative } = await import('./sdk-native-fork.js');
      process.stdout.write(JSON.stringify(await forkNative(args.slice(1))) + '\n');
      return 0;
    }
    if (fork) {
      const { readForkSeed } = await import('./fork.js');
      process.stdout.write(JSON.stringify(await readForkSeed()) + '\n');
      return 0;
    }
    if (args[0] !== 'run' && process.env.DSH_EXTENSIONS?.split(',').includes('workbench')) throw new Failure('invalid_config');
    if (args[0] === 'usage') {
      const root = sdkStoreRoot();
      let usage;
      if (!usageProjection) usage = await sdkTurnUsage(root, args[1]);
      else if (args[1] === '--pressure') usage = await sdkSessionPressure(root, args[2]);
      else if (args[1] === '--breakdown') usage = await sdkSessionBreakdown(root, args[2]);
      else usage = await sdkSessionUsage(root, args[2]);
      process.stdout.write(JSON.stringify(usage) + '\n');
      return 0;
    }
    const app = appFactory()(legacyModel());
    if (rpc) {
      await serve(app);
      return 0;
    }
    const [action, value] = args;
    const result = action === 'run' ? await app.run(value) :
      action === 'replay' ? await app.replay(value) : await app.attempts(value);
    process.stdout.write(JSON.stringify(result) + '\n');
    return 0;
  } catch (error) {
    process.stderr.write((error instanceof Failure ? error.message : 'internal_error') + '\n');
    return 1;
  }
}

process.exitCode = await cli(process.argv.slice(2));
