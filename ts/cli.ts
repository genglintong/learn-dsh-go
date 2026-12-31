import { mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { App } from './app.js';
import { DeepSeek } from './deepseek.js';
import { serve } from './rpc.js';
import { serveSDK } from './sdk.js';
import { configuredTools } from './extensions.js';
import { Failure } from './errors.js';
import { maxRounds, scripted, type Model } from './runtime.js';
import { Journal } from './store.js';
import { Registry } from './tools.js';

function appFactory(store = process.env.DSH_STORE): (model: Model) => App {
  const limit = maxRounds(process.env.DSH_MAX_ROUNDS);
  const registry = new Registry(process.env.DSH_PROFILE, configuredTools(process.env.DSH_EXTENSIONS));
  const session = process.env.DSH_SESSION || 'demo';
  const journal = store ? new Journal(store) : undefined;
  const audit = process.env.DSH_AUDIT || '0';
  if ((audit !== '0' && audit !== '1') || (audit === '1' && !journal)) throw new Failure('invalid_config');
  return model => new App(model, registry, limit, session, journal, audit === '1');
}

function legacyModel(): Model {
  switch (process.env.DSH_PROVIDER || 'scripted') {
    case 'scripted': return scripted;
    case 'deepseek':
      return new DeepSeek(process.env.DSH_BASE_URL ?? '', process.env.DSH_MODEL ?? '', process.env.DEEPSEEK_API_KEY ?? '');
    default: throw new Failure('invalid_config');
  }
}

async function sdkMode(): Promise<void> {
  const home = process.env.DSH_HOME;
  const store = process.env.DSH_STORE || (home ? join(home, 'lesson-sdk') : undefined);
  if (store) return serveSDK(appFactory(store));

  const temporary = await mkdtemp(join(tmpdir(), 'dsh-lesson-sdk-'));
  try {
    await serveSDK(appFactory(temporary));
  } finally {
    await rm(temporary, { recursive: true, force: true });
  }
}

async function cli(args: string[]): Promise<number> {
  const rpc = args.length === 1 && args[0] === 'rpc';
  const sdk = args.length === 2 && args[0] === '--profile' && args[1] === 'sdk-minimal';
  const command = args.length === 2 && ['run', 'replay', 'attempts'].includes(args[0]);
  if (!rpc && !sdk && !command) {
    process.stderr.write('usage: dsh run <prompt> | replay <session> | attempts <session> | rpc | --profile sdk-minimal\n');
    return 2;
  }
  try {
    if (sdk) {
      await sdkMode();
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
