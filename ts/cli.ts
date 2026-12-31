import { App } from './app.js';
import { DeepSeek } from './deepseek.js';
import { Failure } from './errors.js';
import { maxRounds, scripted } from './runtime.js';
import { Journal } from './store.js';
import { Registry } from './tools.js';

function boot(): App {
  const limit = maxRounds(process.env.DSH_MAX_ROUNDS);
  const registry = new Registry(process.env.DSH_PROFILE);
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
  return new App(model, registry, limit, session, journal);
}

async function cli(args: string[]): Promise<number> {
  if (args.length !== 2 || (args[0] !== 'run' && args[0] !== 'replay')) {
    process.stderr.write('usage: dsh run <prompt> | replay <session>\n');
    return 2;
  }
  try {
    const app = boot();
    const result = args[0] === 'run' ? await app.run(args[1]) : await app.replay(args[1]);
    process.stdout.write(JSON.stringify(result) + '\n');
    return 0;
  } catch (error) {
    process.stderr.write((error instanceof Failure ? error.message : 'internal_error') + '\n');
    return 1;
  }
}

process.exitCode = await cli(process.argv.slice(2));
