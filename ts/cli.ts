import { Failure, maxRounds, run, scripted } from './runtime.js';

async function cli(args: string[]): Promise<number> {
  if (args.length !== 2 || args[0] !== 'run') {
    process.stderr.write('usage: dsh run <prompt>\n');
    return 2;
  }
  try {
    process.stdout.write(JSON.stringify(await run(scripted, args[1], maxRounds(process.env.DSH_MAX_ROUNDS))) + '\n');
    return 0;
  } catch (error) {
    process.stderr.write((error instanceof Failure ? error.message : 'internal_error') + '\n');
    return 1;
  }
}

process.exitCode = await cli(process.argv.slice(2));
