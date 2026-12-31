import { App } from './app.js';
import { DeepSeek } from './deepseek.js';
import { serve } from './rpc.js';
import { configuredTools } from './extensions.js';
import { Failure } from './errors.js';
import { maxRounds, scripted } from './runtime.js';
import { Journal } from './store.js';
import { Registry } from './tools.js';

function boot(): App {
  const limit = maxRounds(process.env.DSH_MAX_ROUNDS);
  const registry = new Registry(process.env.DSH_PROFILE, configuredTools(process.env.DSH_EXTENSIONS));
  const session = process.env.DSH_SESSION || 'demo';
  const journal = process.env.DSH_STORE ? new Journal(process.env.DSH_STORE) : undefined;
  let model = scripted;
  switch (process.env.DSH_PROVIDER || 'scripted') {
    case 'scripted': break;
    case 'deepseek':
      model = new DeepSeek(process.env.DSH_BASE_URL ?? '', process.env.DSH_MODEL ?? '', process.env.DEEPSEEK_API_KEY ?? '');
      break;
    default: throw new Failure('invalid_config');
  }
  const audit = process.env.DSH_AUDIT || '0';
  if ((audit !== '0' && audit !== '1') || (audit === '1' && !journal)) throw new Failure('invalid_config');
  return new App(model, registry, limit, session, journal, audit === '1');
}

async function cli(args: string[]): Promise<number> {
  const rpc = args.length === 1 && args[0] === 'rpc';
  const command = args.length === 2 && ['run', 'replay', 'attempts'].includes(args[0]);
  if (!rpc && !command) {
    process.stderr.write('usage: dsh run <prompt> | replay <session> | attempts <session> | rpc\n');
    return 2;
  }
  try {
    const app = boot();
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
