import { splitHeadless } from './headless-args.js';
import { Failure } from './errors.js';

export type Mode =
  | 'run'
  | 'plugin'
  | 'plugin-help'
  | '--dump-config'
  | '--dump-default-config'
  | '--dump-config-schema'
  | 'help'
  | 'version';
export type Launch = { name: string; from?: string; mode: Mode; patches: string[]; args: string[] };
const legacy = new Set(['run', 'replay', 'rpc', 'attempts', 'delegate', 'fork', 'fork-seed', 'usage']);
export function handles(args: string[]) {
  return !legacy.has(args[0]);
}

function validateDump(req: Launch, modes: Set<Mode>) {
  if (modes.size === 0) return;
  if (modes.size > 1)
    throw new Failure(
      '--dump-config, --dump-default-config, and --dump-config-schema are mutually exclusive'
    );
  if (req.args.length) throw new Failure('config dumps take no app arguments');
  if (modes.has('--dump-default-config') && req.patches.length)
    throw new Failure('--dump-default-config prints the bundle layers and takes no --patch');
  req.mode = [...modes][0];
}

// Leave the full suffix for the application, including its own --help.
export function parseLauncher(argv: string[]): Launch {
  if (argv[0] === 'plugin') return parsePlugin(argv.slice(1));
  const tail = splitHeadless(argv);
  const args = tail ?? (argv.length && !argv[0].startsWith('-') ? ['--profile', ...argv] : argv);
  const request: Launch = { name: tail ? 'headless' : '', mode: 'run', patches: [], args: [] };
  const modes = new Set<Mode>();
  let selected = tail !== undefined;
  for (let i = 0; i < args.length; i++) {
    const word = args[i];
    if (word === '-V' || word === '--version') return { ...request, mode: 'version' };
    if (word === '--dump-config' || word === '--dump-default-config' || word === '--dump-config-schema') {
      modes.add(word);
      continue;
    }
    const at = word.indexOf('='),
      flag = at < 0 ? word : word.slice(0, at);
    if (!['--profile', '--from-default-profile', '--patch'].includes(flag)) {
      request.args = args.slice(i);
      break;
    }
    const value = at < 0 ? args[++i] : word.slice(at + 1);
    if (value === undefined) throw new Failure(flag + ' requires an argument');
    if (flag === '--profile') {
      if (selected) throw new Failure('select a profile only once');
      selected = true;
      request.name = value;
    } else if (flag === '--patch') {
      if (!value) throw new Failure('--patch needs a path');
      request.patches.push(value);
    } else {
      if (!value) throw new Failure('--from-default-profile needs a name');
      request.from = value;
    }
  }
  if (!selected) {
    if (request.args.some((x) => x === '--help' || x === '-h')) return { ...request, mode: 'help' };
    throw new Failure('--profile <name> is required');
  }
  if (!request.name) throw new Failure('--profile needs a name');
  if (request.name.toLowerCase() === 'desktop')
    throw new Failure('desktop is managed exclusively by the Electron application');
  validateDump(request, modes);
  return request;
}
function parsePlugin(args: string[]): Launch {
  const r: Launch = { name: '', mode: 'plugin', args: [], patches: [] };
  for (let i = 0; i < args.length; i++) {
    const word = args[i];
    if (word === '-h' || word === '--help') return { ...r, mode: 'plugin-help' };
    if (word !== '--profile' && !word.startsWith('--profile=')) {
      r.args = args.slice(i);
      break;
    }
    const value = word === '--profile' ? args[++i] : word.slice('--profile='.length);
    if (!value || r.name || value.toLowerCase() === 'desktop') throw new Failure('invalid plugin profile');
    r.name = value;
  }
  if (!r.name || !r.args.length) throw new Failure('plugin requires --profile <name> and a command');
  return r;
}
