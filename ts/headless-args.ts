import { isAbsolute } from 'node:path';
import { stdin } from 'node:process';
import { Failure } from './errors.js';
import type { ApprovalPolicy } from './sdk-permissions.js';

export const help = `Usage: dsh --profile headless [options] [task...]

Answer one task and exit. Send the answer to stdout and diagnostics to stderr.
Join task words with spaces. Pass - or omit the task to read stdin.

  --json                       emit one JSON object per line
  --session-id <id>            continue a saved session in its original directory
  --permission-mode <preset>   read-only, workspace-write or danger-full-access
  --approval-policy <policy>   ask or never, applied after the permission preset
  --add-dir <path>             additional absolute writable root (repeatable)
  -h, --help                   show this help

  dsh headless --json "check stock"
  dsh --profile headless --patch ./extra.yml -
`;
export const required = 'a task is required, for example: dsh --profile headless "run the tests"';
export type HeadlessOptions = {
  task?: string;
  sessionId?: string;
  approval?: ApprovalPolicy;
  permission?: string;
  roots: string[];
  patches: string[];
  json: boolean;
  help?: boolean;
};
export function splitHeadless(args: string[]) {
  if (args[0] === 'headless' || args[0] === '--profile=headless') return args.slice(1);
  if (args[0] === '--profile' && args[1] === 'headless') return args.slice(2);
}
const options = new Map([
  ['--session-id', 'id'],
  ['--permission-mode', 'preset'],
  ['--approval-policy', 'policy'],
  ['--add-dir', 'path'],
  ['--patch', 'path'],
]);
export function jsonRequested(args: string[]) {
  for (let i = 0; i < args.length; i++) {
    if (args[i] === '--') return false;
    if (args[i] === '--json') return true;
    if (options.has(args[i])) i++;
  }
  return false;
}
export function parseHeadless(args: string[], tty: boolean): HeadlessOptions {
  const out: HeadlessOptions = { roots: [], patches: [], json: jsonRequested(args) };
  let app = false;
  const words: string[] = [];
  for (let i = 0; i < args.length; i++) {
    const arg = args[i];
    if (arg === '--') {
      words.push(...args.slice(i + 1));
      break;
    }
    if (arg === '--help' || arg === '-h') return { ...out, help: true };
    if (arg === '--json') {
      app = true;
      out.json = true;
      continue;
    }
    if (arg === '-' || !arg.startsWith('-')) {
      app = true;
      words.push(arg);
      continue;
    }
    const at = arg.indexOf('='),
      key = at < 0 ? arg : arg.slice(0, at),
      param = options.get(key);
    if (!param || (key === '--patch' && app)) throw new Failure('unknown option');
    const value = at < 0 ? args[++i] : arg.slice(at + 1);
    if (value === undefined) throw new Failure("option '" + key + ' <' + param + ">' argument missing");
    if (key === '--patch') {
      if (!value) throw new Failure('--patch needs a path');
      out.patches.push(value);
      continue;
    }
    app = true;
    switch (key) {
      case '--session-id':
        if (!value.trim()) throw new Failure('--session-id requires a non-empty session id');
        out.sessionId = value;
        break;
      case '--permission-mode':
        if (!value.trim()) throw new Failure('--permission-mode requires a non-empty preset name');
        out.permission = value.trim();
        break;
      case '--approval-policy':
        if (value !== 'ask' && value !== 'never')
          throw new Failure('invalid approval policy. Allowed choices are ask, never.');
        out.approval = value;
        break;
      case '--add-dir':
        if (!isAbsolute(value) || value.includes('\0'))
          throw new Failure('--add-dir requires an absolute directory path in the execution environment');
        if (!out.roots.includes(value)) out.roots.push(value);
        break;
    }
  }
  if (words.length > 1 && words.includes('-')) throw new Failure('`-` must be the only task argument');
  const joined = words.join(' ');
  if (!joined.trim() && (words.length || tty)) throw new Failure(required);
  if (words.length && joined !== '-') out.task = joined;
  return out;
}
export async function readTask(task?: string) {
  if (task !== undefined) return task;
  stdin.setEncoding('utf8');
  let text = '';
  for await (const part of stdin) text += part;
  if (!text.trim()) throw new Failure(required);
  return text;
}
