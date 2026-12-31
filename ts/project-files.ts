import { Failure } from './errors.js';
import { filePermissions } from './app-spec.js';
import { definition, toolAborted, toolDetails, type Tool, type ToolResult } from './tools.js';
import { chunks, denied, projectGrant, type ProjectAccess, publish, readOriginal, sameVersion, stale, target, tooBig, tooLarge,
  type Info, type ProjectStore, type Target } from './project-disk.js';
import { envelope, FileError, readWindow, type ReadLimits } from './project-window.js';
import { runPatch, patchDescription, patchInput } from './project-patch.js';
import { hunks } from './project-diff.js';

export type ProjectConfig = ReadLimits & { read: boolean; readImage: boolean; write: boolean; edit: boolean; applyPatch: boolean };

export function fileConfig(fields: Record<string, unknown>): ProjectConfig {
  const base: ProjectConfig = { read: true, readImage: true, write: true, edit: true, applyPatch: true,
    readLimit: 2000, readMaxLineLength: 2000, readMaxBytes: 50 << 10, readStreamMinSize: 10 << 20 };
  for (const [key, value] of Object.entries(fields)) {
    if (!Object.hasOwn(base, key) || typeof value !== typeof base[key as keyof ProjectConfig] ||
        typeof value === 'number' && (!Number.isSafeInteger(value) || value < 1)) throw new Failure('invalid_config');
  }
  const c = { ...base, ...fields };
  if (!Object.hasOwn(fields, 'applyPatch')) c.applyPatch = c.edit;
  return c;
}

const fail = (code: string, message: string): ToolResult => ({
  code, text: 'Error: ' + message, [toolDetails]: { errorName: code === 'INVALID_ARGS' ? 'ToolArgsError' : code === 'PATCH_SYNTAX' ? 'PatchToolError' : 'FsError', omitErrorReason: true },
});
const invalid = (message: string) => new FileError('INVALID_ARGS', 'invalid arguments: ' + message);
function positive(value: unknown, name: string) {
  if (typeof value !== 'number' || !Number.isSafeInteger(value) || value < 1) throw invalid(name + ' must be a positive integer');
  return value;
}

type Args = Record<string, unknown>;
type Access = () => ProjectAccess;
type Permit = (name:string,callId:string,args:Args,signal:AbortSignal,current:Access)=>Promise<ToolResult|ProjectAccess>;
const lf = (s: string) => s.replaceAll('\r\n', '\n');

function editText(path: string, before: string, old: string, next: string, all: boolean) {
  let count = 0, from = 0;
  while ((from = before.indexOf(old, from)) !== -1) { from += old.length; count++; }
  if (!count) throw new FileError('FS_EDIT_NOT_FOUND', 'old_string was not found in "' + path + '"');
  if (count > 1 && !all) {
    throw new FileError('FS_AMBIGUOUS_EDIT', 'old_string matched ' + count + ' times in "' + path +
      '"; provide a more specific old_string or set replace_all to true');
  }
  const growth = Buffer.byteLength(next) - Buffer.byteLength(old);
  if (Buffer.byteLength(before) + growth * count > tooBig) throw tooLarge();
  // A function replacement keeps $&, $1 and friends literal.
  return before.replaceAll(old, () => next);
}

export class ProjectFiles {
  private readonly observed = new Map<string, Info>();

  tools(store: ProjectStore, cfg: ProjectConfig, guarded: boolean, access: Access, didWrite?: (path: string) => void,
    archiveDir?: (file: string) => Promise<string | undefined>, permit?:Permit) {
    const tools: Tool[] = [];
    const add = (name: 'read' | 'write' | 'edit' | 'apply_patch', description: string, props: Args, required: string[]) => {
      if (permit && name!=='read') Object.assign(props,filePermissions());
      const spec = definition(name, description, props, required);
      delete spec.function.parameters.additionalProperties;
      tools.push({
        definition: spec, run: () => undefined, concurrencySafe: name === 'read' ? true : undefined,
        runContext: async (args, signal, callId) => {
          try {
            signal.throwIfAborted();
            for (const k of Object.keys(args)) if (!Object.hasOwn(props, k)) throw invalid('unexpected argument ' + k);
            let current=access;
            if (name!=='read'&&permit) {
              const grant=await permit(name,callId,args,signal,access);
              if ('text' in grant) return grant;
              signal.throwIfAborted();
              current=()=>grant;
            }
            if (name === 'apply_patch') {
              const input = args.input;
              if (typeof input !== 'string') throw invalid('input must be a string');
              return await store.mutate(() => runPatch(input, current(), guarded ? this.observed : undefined, signal));
            }
            const file = args.file_path;
            if (typeof file !== 'string' || !file.trim()) throw invalid('file_path must be a non-empty string');
            if (name === 'read') {
              const archive = await archiveDir?.(file);
              const grant = projectGrant(archive ? {cwd:archive, readOnly:true} : access(),file);
              return await this.read(args, grant.path, grant.cwd, cfg, guarded, signal);
            }
            return await store.mutate(() => this.modify(args, file, name, current, guarded, signal, didWrite));
          } catch (err) {
            if (signal.aborted) return toolAborted;
            if (err instanceof FileError) return fail(err.code, err.message);
            return fail('FS_IO', 'filesystem operation failed');
          }
        },
      });
    };
    const string = (description: string) => ({ type: 'string', description });
    if (cfg.read) add('read', 'Read a UTF-8 text file and return line-numbered content.', {
      file_path: string('Path to read, resolved by the filesystem backend.'),
      offset: { type: 'number', description: '1-based first line to return. Defaults to 1.' },
      limit: { type: 'number', description: 'Maximum number of lines to return. Defaults to ' + cfg.readLimit + '.' },
    }, ['file_path']);
    if (cfg.write) add('write', 'Create or fully replace a UTF-8 text file.', {
      file_path: string('Path to write, resolved by the filesystem backend. Provide `file_path` before `content` in the arguments.'),
      content: string('Full UTF-8 text content to write.'),
    }, ['file_path', 'content']);
    if (cfg.edit) add('edit', 'Edit an existing UTF-8 text file by replacing literal text.', {
      file_path: string('Path to edit, resolved by the filesystem backend. Provide `file_path` before `old_string` and `new_string` in the arguments.'),
      old_string: string('Literal text to replace.'),
      new_string: string('Literal replacement text. Use an empty string to delete the match.'),
      replace_all: { type: 'boolean', description: 'Replace all matches. Defaults to false; when false, old_string must appear exactly once.' },
    }, ['file_path', 'old_string', 'new_string']);
    if (cfg.applyPatch) add('apply_patch', patchDescription, { input: string(patchInput) }, ['input']);
    return tools;
  }

  private async read(args: Args, file: string, cwd: string, cfg: ProjectConfig, guarded: boolean, signal: AbortSignal): Promise<ToolResult> {
    const offset = args.offset === undefined ? 1 : positive(args.offset, 'offset');
    const limit = args.limit === undefined ? cfg.readLimit : positive(args.limit, 'limit');
    if (limit > cfg.readLimit) throw invalid('limit must be less than or equal to ' + cfg.readLimit);
    const t = await target(cwd, file);
    if (!t.info) {
      if (guarded) this.observed.set(t.path, undefined);
      throw new FileError('FS_NOT_FOUND', 'cannot read "' + t.path + '": not found');
    }
    if (!t.info.isFile()) throw new FileError('FS_NOT_REGULAR_FILE', 'cannot read "' + t.path + '": not a regular file');
    const { text, meta } = await readWindow(t.path, chunks(t, signal, cfg.readStreamMinSize), offset, limit, cfg);
    if (guarded) this.observed.set(t.path, t.info);
    return { text, [toolDetails]: { meta } };
  }

  private check(t: Target, verb: string, guarded: boolean) {
    const prior = guarded && this.observed.get(t.path);
    if (guarded) {
      if (!prior) {
        if (verb !== 'write' && this.observed.has(t.path)) throw new FileError('FS_NOT_FOUND', 'cannot ' + verb + ' "' + t.path + '": not found');
        if (verb !== 'write' || t.info) throw new FileError('FS_NOT_OBSERVED', 'cannot modify "' + t.path + '": file has not been read — read the file, then retry');
      } else if (!sameVersion(t.info, prior)) throw stale(verb, t.path, !t.info);
    }
    if (!t.info && verb !== 'write') throw stale(verb, t.path, true);
    if (t.info && !t.info.isFile()) throw new FileError('FS_NOT_REGULAR_FILE', 'cannot ' + verb + ' "' + t.path + '": not a regular file');
  }

  private async modify(args: Args, file: string, verb: string, access: Access, guarded: boolean, signal: AbortSignal, didWrite?: (path: string) => void): Promise<ToolResult> {
    const editing = verb === 'edit';
    const input = editing ? args.new_string : args.content;
    const old = editing ? args.old_string : '';
    if (typeof old !== 'string' || editing && !old) throw invalid('old_string must be a non-empty string');
    if (typeof input !== 'string') throw invalid((editing ? 'new_string' : 'content') + ' must be a string');
    if (editing && input === old) throw invalid('old_string and new_string must differ');
    if (editing && args.replace_all !== undefined && typeof args.replace_all !== 'boolean') throw invalid('replace_all must be a boolean');
    if (Buffer.byteLength(input) > tooBig) throw tooLarge();
    signal.throwIfAborted();
    const current = access();
    if (current.readOnly) throw denied();
    const grant = projectGrant(current,file);
    const t = await target(grant.cwd,grant.path);
    this.check(t, verb, guarded);
    let before: string | undefined, after = lf(input), body = input;
    if (editing) {
      const raw = await readOriginal(t, signal, tooBig, verb);
      before = lf(raw);
      after = editText(t.path, before, lf(old), after, args.replace_all === true);
      const sample = raw.slice(0, 4096);
      const crlf = (sample.match(/\r\n/g)?.length ?? 0) * 2 > (sample.match(/\n/g)?.length ?? 0);
      body = crlf ? after.replaceAll('\n', '\r\n') : after;
      if (Buffer.byteLength(body) > tooBig) throw tooLarge();
    } else if (t.info && Buffer.byteLength(input) < 10 << 20) {
      before = await readOriginal(t, signal, (10 << 20) - 1, verb).then(lf).catch(() => undefined);
    }
    const meta = { path: t.path, diffs: before === undefined ? [] : hunks(t.path, before, after),
      ...(!editing ? { operation: t.info ? 'update' : 'create' } : {}) };
    const text = editing ? 'The file ' + t.path + (args.replace_all ? ' has been updated. All occurrences were successfully replaced.' : ' has been updated successfully.')
      : envelope(t.path, t.info ? 'Updated file' : 'Created file');
    const written = await publish(t, body, signal, verb);
    if (guarded) this.observed.set(t.path, written);
    didWrite?.(t.path);
    return { text, [toolDetails]: { meta } };
  }
}
