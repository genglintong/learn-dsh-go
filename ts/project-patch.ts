import { unlink } from 'node:fs/promises';
import { toolDetails, type ToolResult } from './tools.js';
import { FileError } from './project-window.js';
import { denied, projectGrant, type ProjectAccess, publish, readOriginal, sameVersion, stale, target, tooBig, tooLarge,
  type Info, type Target } from './project-disk.js';
import { hunks } from './project-diff.js';
import { parseBatch, patchText, type Operation } from './project-patch-text.js';

// Model-facing tool strings follow the upstream descriptions. See THIRD_PARTY.md.
export const patchDescription = 'Create, update, delete, or move UTF-8 text files with one patch; prefer it over multiple edit calls when a change spans several files or separated regions.';
export const patchInput = 'Patch text: start with *** Begin Patch and end with *** End Patch. Use *** Add File: path with + lines; *** Update File: path, optionally followed by *** Move to: path, with @@ or @@ context and space-prefixed context, + added, or - removed lines; *** End of File anchors the last hunk to the file end. Use *** Delete File: path to delete. Paths are relative to the Session working directory.';
export const patchGuidance = 'Prefer apply_patch over separate edit calls for changes across files or separated regions. Give every hunk enough surrounding context lines to match one place in the current file. The whole patch is checked first (syntax, hunk matching, missing files) and a rejected patch changes nothing; once applying starts, operations run in order, stop at the first failure, and are not rolled back, so re-read affected files before retrying when needed.';

const lf = (s: string) => s.replaceAll('\r\n', '\n');
const diffCap = 10 << 20;
type Proposal = { value: string; crlf: boolean };
type Ready = Operation & { body: string };
type Problem = { index: number; op: Operation; error: FileError };

const problem = (err: unknown) => err instanceof FileError ? err : new FileError('FS_IO', 'filesystem operation failed');
function label(i: number, op: Operation) {
  return '- operation ' + (i + 1) + ' (' + op.kind + ' ' + op.path;
}
function refuse(failures: Problem[]): never {
  const text = failures.map(({ index, op, error }) => label(index, op) + ', patch line ' + op.line + '): ' + error.message);
  throw new FileError(failures[0].error.code, 'Patch rejected before any change (' + failures.length + ' problems):\n' + text.join('\n'));
}

function completed(batch: Ready[]) {
  const chunks: string[][] = [[], [], []];
  for (const op of batch) {
    if (op.kind === 'add') chunks[0].push('A ' + op.path);
    else if (op.kind === 'delete') chunks[2].push('D ' + op.path);
    else chunks[1].push('M ' + (op.dest ?? op.path));
  }
  return chunks.flat();
}

function stopped(batch: Ready[], i: number, partial: boolean, error: FileError) {
  const op = batch[i];
  const lines = ['Patch stopped after ' + i + ' of ' + batch.length + ' operations.'];
  if (i) lines.push('Completed:', ...completed(batch.slice(0, i)));
  const dest = op.dest ? ' -> ' + op.dest : '';
  lines.push('Failed:', label(i, op) + dest + ', patch line ' + op.line + '): ' + error.message);
  if (partial) lines.push('  destination ' + op.dest + ' was written; source ' + op.path + ' remains');
  if (i + 1 < batch.length) lines.push('Not executed:');
  for (let j = i + 1; j < batch.length; j++) lines.push(label(j, batch[j]) + ')');
  return lines;
}

export async function runPatch(input: string, access: ProjectAccess,
  observed: Map<string, Info> | undefined, signal: AbortSignal): Promise<ToolResult> {
  signal.throwIfAborted();
  const versions = new Map<string, Info>();
  const shadow = new Map<string, Proposal | undefined>();
  let remaining = 64 << 20;
  async function inspect(path: string, verb: string, read: boolean) {
    const missing = () => new FileError('FS_NOT_FOUND', 'cannot ' + verb + ' "' + path + '": not found');
    if (shadow.has(path)) {
      const proposal = shadow.get(path);
      if (!proposal && verb !== 'write') throw missing();
      return proposal;
    }
    const t = await target(projectGrant(access,path).cwd,path);
    if (versions.has(path) && !sameVersion(versions.get(path), t.info)) throw stale(verb, path, !t.info);
    versions.set(path, t.info);
    if (observed) {
      const prior = observed.get(path);
      if (!prior && ((!observed.has(path) && verb !== 'write') || t.info)) {
        throw new FileError('FS_NOT_OBSERVED', 'cannot modify "' + path + '": file has not been read — read the file, then retry');
      }
      if (prior && !sameVersion(prior, t.info) && (verb === 'write' || t.info)) {
        throw new FileError('FS_STALE_VERSION', 'cannot ' + verb + ' "' + path + '": file changed since it was read');
      }
    }
    if (!t.info && verb !== 'write') throw missing();
    if (t.info && !t.info.isFile()) throw new FileError('FS_NOT_REGULAR_FILE', 'cannot modify "' + path + '": not a regular file');
    if (!read) return undefined;
    const text = await readOriginal(t, signal, tooBig, 'patch'), sample = text.slice(0, 4096);
    const crlf = (sample.match(/\r\n/g)?.length ?? 0) * 2 > (sample.match(/\n/g)?.length ?? 0);
    return { value: lf(text), crlf };
  }

  async function simulate(op: Operation): Promise<Ready> {
    if (access.readOnly) throw denied();
    op.path = projectGrant(access,op.path).path;
    if (op.dest) op.dest = projectGrant(access,op.dest).path;
    if (op.path === op.dest) throw new FileError('FS_SAME_TARGET', 'cannot move "' + op.path + '" to itself');
    const verb = op.kind === 'add' ? 'write' : op.kind === 'update' ? 'edit' : op.kind;
    const source = await inspect(op.path, verb, op.kind === 'move' || op.kind === 'update');
    if (op.kind === 'delete') {
      shadow.set(op.path, undefined);
      return { ...op, body: '' };
    }
    if (op.dest) await inspect(op.dest, 'write', false);
    const value = op.kind === 'add' ? op.added.map(s => s + '\n').join('') : patchText(source!.value, op);
    const crlf = op.kind !== 'add' && !!source?.crlf;
    const body = crlf ? value.replaceAll('\n', '\r\n') : value;
    const size = Buffer.byteLength(body);
    if (size > Math.min(tooBig, remaining)) throw tooLarge();
    remaining -= size;
    if (op.dest) shadow.set(op.path, undefined);
    shadow.set(op.dest ?? op.path, { value, crlf });
    return { ...op, body };
  }

  const batch: Ready[] = [], problems: Problem[] = [];
  for (const [index, op] of parseBatch(input).entries()) {
    signal.throwIfAborted();
    try { batch.push(await simulate(op)); }
    catch (e) { problems.push({ index, op, error: problem(e) }); }
  }
  signal.throwIfAborted();
  if (problems.length) refuse(problems);

  const diffs: ReturnType<typeof hunks> = [];
  function report(lines: string[], stopped: boolean): ToolResult {
    return { text: lines.join('\n'), [toolDetails]: { meta: { diffs, stopped } } };
  }
  async function live(path: string) {
    const t = await target(projectGrant(access,path).cwd,path);
    if (!versions.has(path) || !sameVersion(versions.get(path), t.info)) throw stale('patch', path, !t.info);
    return t;
  }
  function record(path: string, info: Info) {
    versions.set(path, info);
    observed?.set(path, info);
  }
  function basis(t: Target, cap = diffCap - 1) {
    if (!t.info) return undefined;
    return readOriginal(t, signal, cap, 'patch').then(lf).catch(() => undefined);
  }

  if (!batch.length) return report(['Success. No operations in patch.'], false);
  for (const [i, op] of batch.entries()) {
    let moved = false;
    try {
      signal.throwIfAborted();
      const source = await live(op.path);
      const removed = op.kind === 'move' || op.kind === 'delete' ? await basis(source) : undefined;
      if (op.kind !== 'delete') {
        const dest = op.dest ? await live(op.dest) : source;
        const before = op.kind === 'update' ? await basis(dest, tooBig)
          : Buffer.byteLength(op.body) < diffCap ? await basis(dest) : undefined;
        const written = await publish(dest, op.body, signal, 'patch', source.info);
        record(dest.path, written);
        moved = op.kind === 'move';
        if (before !== undefined) diffs.push(...hunks(dest.path, before, lf(op.body)));
      }
      if (op.kind === 'delete' || moved) {
        await live(op.path);
        if (!moved) signal.throwIfAborted();
        await unlink(op.path);
        record(op.path, undefined);
        if (removed !== undefined) diffs.push({ path: op.path, oldText: removed, newText: '' });
      }
    } catch (e) {
      const error = problem(e);
      if (!i && !moved) refuse([{ index: i, op, error }]);
      return report(stopped(batch, i, moved, error), true);
    }
  }
  return report(['Success. Updated the following files:', ...completed(batch)], false);
}
