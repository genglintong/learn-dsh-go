import { maxRounds, run, scripted } from './runtime.js';
import { Failure } from './errors.js';
import { Registry } from './tools.js';

async function cli(args: string[]): Promise<number> {
  if (args.length !== 2 || args[0] !== 'run') {
    process.stderr.write('usage: dsh run <prompt>\n');
    return 2;
  }
  try {
    const limit = maxRounds(process.env.DSH_MAX_ROUNDS);
    const registry = new Registry(process.env.DSH_PROFILE);
    process.stdout.write(JSON.stringify(await run(scripted, registry, args[1], limit)) + '\n');
    return 0;
  } catch (error) {
    process.stderr.write((error instanceof Failure ? error.message : 'internal_error') + '\n');
    return 1;
  }
}

process.exitCode = await cli(process.argv.slice(2));
