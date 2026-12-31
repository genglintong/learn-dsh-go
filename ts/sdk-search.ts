import { Failure } from './errors.js';
import { target } from './project-disk.js';
import { globResult, grepResult, searchError, type SearchOptions } from './search-format.js';
import { runSearch } from './search-run.js';
import { type Tool } from './tools.js';

// Pinned model guidance and tool wording, see THIRD_PARTY.md.
export const globGuidance = 'Use the glob tool — not shell find — to discover files by path pattern.';
export const grepGuidance =
  'Use the grep tool — not shell grep or rg — to search file contents. Use read on a matched file when you need surrounding context.';
type Kind = 'glob' | 'grep';
type Args = Record<string, unknown>;
type Input = { pattern: string; path?: string; include?: string };
export function searchConfig(f: Args): SearchOptions {
  const invalid = () => new Failure('invalid_config');
  if (typeof f.sampleOverCapGlobResults !== 'boolean') throw invalid();
  const limits = {
    globMaxResults: 100,
    grepMaxMatches: 250,
    grepMaxLineBytes: 2000,
    searchMetaMaxBytes: 65536,
    rawOutputMaxBytes: 20_000_000,
    graceMs: 3000,
    stderrMaxBytes: 65536,
    timeoutMs: 30000,
  };
  for (const [key, value] of Object.entries(f)) {
    if (key === 'sampleOverCapGlobResults') continue;
    if (
      !Object.hasOwn(limits, key) ||
      typeof value !== 'number' ||
      !Number.isInteger(value) ||
      value < 1 ||
      value > 2147483647
    )
      throw invalid();
    limits[key as keyof typeof limits] = value;
  }
  return { sampleOverCapGlobResults: f.sampleOverCapGlobResults, ...limits };
}
function parse(kind: Kind, args: Args): Input | string {
  if (!Object.hasOwn(args, 'pattern')) return 'missing required property "pattern"';
  const { pattern, path } = args;
  const include = kind === 'grep' && args.include !== '' ? args.include : undefined;
  if (typeof pattern !== 'string') return '"pattern" must be a string';
  if (path !== undefined && typeof path !== 'string') return '"path" must be a string';
  if (include !== undefined && typeof include !== 'string') return '"include" must be a string';
  if (!(kind === 'glob' ? pattern.trim() : pattern)) return 'pattern must be a non-empty string';
  if (path !== undefined && !path.trim()) return 'path must be a non-empty string when given';
  if (include !== undefined) {
    if (!include.trim()) return 'include must be a non-empty glob when given';
    if (include.startsWith('!'))
      return 'include must be a positive glob filter; negated patterns ("!…") are not supported';
    let depth = 0;
    for (const ch of include) {
      if (ch === '{') depth++;
      else if (ch === '}') depth = Math.max(0, depth - 1);
      else if (ch === ',' && !depth)
        return 'include must be one glob, not a comma-separated list (use {a,b} alternation instead)';
    }
  }
  return { pattern, path, include };
}
const vcs = ['.git', '.svn', '.hg', '.bzr', '.jj', '.sl'];
function command(kind: Kind, { pattern, path, include }: Input) {
  const args = ['--no-config'];
  if (kind === 'glob') {
    args.push('--files');
    const dirs = pattern.split('/').slice(0, -1);
    if (
      !path &&
      dirs.length &&
      dirs.every((d) => /^[\w .-]+$/.test(d) && d !== '.' && d !== '..' && !vcs.includes(d))
    ) {
      const filter = '--glob={' + [...new Set(dirs)].join(',') + '}/';
      if (filter.length + '--glob=!**'.length + 2 <= 8192) args.push('--glob=!**', filter);
    }
    args.push('--glob=' + pattern, '--sort=modified', '--no-ignore', '--hidden');
    for (const name of vcs) args.push('--glob=!**/' + name, '--glob=!**/' + name + '/**');
  } else {
    args.push('--json', '--regexp=' + pattern);
    if (include) args.push('--glob=' + include);
  }
  if (path) args.push('--', path);
  return args;
}
function schema(name: Kind, c: SearchOptions) {
  const str = (description: string) => ({ type: 'string', description });
  const over = c.sampleOverCapGlobResults ? 'is sampled across top-level entries' : 'keeps the first paths';
  const description =
    name === 'glob'
      ? 'Find files, not directories, whose paths match a glob pattern, including hidden and ignored files. Returns up to ' +
        c.globMaxResults +
        ' paths in modification-time order; a larger result ' +
        over +
        ' and reports where the complete list was saved.'
      : 'Search file contents with a ripgrep regular expression. Returns matching lines with line numbers, grouped by file. Returns up to ' +
        c.grepMaxMatches +
        ' matches; a larger result reports where the complete match list was saved.';
  const properties =
    name === 'glob'
      ? {
          pattern: str(
            'Glob pattern to match file paths against (e.g. "**/*.ts", "src/**/*.test.js"). A pattern with no "/" matches the basename at any depth, so "*" and "*.ts" both search the whole tree; include a separator to anchor the depth.'
          ),
          path: str(
            'Directory to search in. Defaults to the session workspace; a relative path resolves against it.'
          ),
        }
      : {
          pattern: str('Regular expression to search for (ripgrep syntax).'),
          path: str(
            'File or directory to search. Defaults to the session workspace; a relative path resolves against it.'
          ),
          include: str(
            'One glob filter for which files to search (e.g. "*.ts", "*.{js,jsx}"). Not a list; negation is not supported.'
          ),
        };
  return {
    type: 'function' as const,
    function: { name, description, parameters: { type: 'object', properties, required: ['pattern'] } },
  };
}
export function searchTools(
  config: SearchOptions,
  current: () => string,
  archiveDir?: (file: string) => Promise<string | undefined>
): Tool[] {
  return (['glob', 'grep'] as const).map((name) => ({
    definition: schema(name, config),
    timeoutMs: config.timeoutMs,
    concurrencySafe: true,
    run: () => undefined,
    runContext: async (args, signal) => {
      const input = parse(name, args);
      if (typeof input === 'string')
        return searchError('INVALID_ARGS', 'invalid arguments: ' + input, 'ToolArgsError');
      const cwd = current();
      try {
        const external = name === 'grep' && input.path ? await archiveDir?.(input.path) : undefined;
        const t = await target(external ?? cwd, input.path ?? '.');
        if (t.info && !t.info.isDirectory() && !t.info.isFile()) throw new Error('not searchable');
      } catch {
        return searchError('FS_PERMISSION_DENIED', 'file access is outside the allowed project scope', 'FsError');
      }
      const result = await runSearch(name, command(name, input), cwd, config, signal);
      if (typeof result !== 'string') return result;
      return name === 'glob'
        ? globResult(result, cwd, input.path, config, !!archiveDir)
        : grepResult(result, cwd, config, !!archiveDir);
    },
  }));
}
