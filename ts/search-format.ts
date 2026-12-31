import { isAbsolute, relative, sep } from 'node:path';
import { toolDetails, type ToolResult } from './tools.js';

export type SearchOptions = {
  sampleOverCapGlobResults: boolean;
  globMaxResults: number;
  grepMaxMatches: number;
  grepMaxLineBytes: number;
  searchMetaMaxBytes: number;
  rawOutputMaxBytes: number;
  graceMs: number;
  stderrMaxBytes: number;
  timeoutMs: number;
};
export function searchError(code: string, msg: string, errorName = 'SearchError'): ToolResult {
  return { code, text: 'Error: ' + msg, [toolDetails]: { errorName, omitErrorReason: true } };
}
function display(path: string, cwd: string): string {
  if (!isAbsolute(path)) return path;
  const rel = relative(cwd, path);
  return rel === '..' || rel.startsWith('..' + sep) || isAbsolute(rel) ? path : rel || '.';
}
// The metadata budget applies to full paths or whole file groups. It is
// independent of the model-facing page. Keep the first group even if too big.
function card(kind: 'paths' | 'matches', items: unknown[], total: number, cut: boolean, limit: number) {
  const key = kind === 'paths' ? 'paths' : 'files';
  const meta = { shape: kind, [key]: items, truncated: cut, total };
  const len = (x: unknown) => Buffer.byteLength(JSON.stringify(x));
  if (len(meta) <= limit) return meta;
  const compact = { ...meta, truncated: true, [key]: [] };
  let size = len(compact);
  let count = 0;
  for (const item of items) {
    size += len(item) + (count === 0 ? 0 : 1);
    if (count > 0 && size > limit) break;
    count++;
  }
  return { ...compact, [key]: items.slice(0, count) };
}
function firstSegment(path: string, root: string) {
  if (root === '.' && path.startsWith('.' + sep)) path = path.slice(2);
  else {
    while (root.endsWith(sep)) root = root.slice(0, -1);
    if (path === root) return '';
    if (path.startsWith(root + sep)) path = path.slice(root.length + 1);
  }
  let i = 0;
  while (path[i] === sep) i++;
  const end = path.indexOf(sep, i);
  return path.slice(i, end === -1 ? undefined : end);
}
function sample(paths: string[], root: string, limit: number) {
  type Group = { paths: string[]; n: number };
  const groups = new Map<string, Group>();
  for (const path of paths) {
    const key = firstSegment(path, root);
    let group = groups.get(key);
    if (!group) groups.set(key, (group = { paths: [], n: 0 }));
    group.paths.push(path);
  }
  let active = [...groups.values()];
  while (limit > 0 && active.length) {
    const left: Group[] = [];
    for (const g of active) {
      if (limit === 0) break;
      limit--;
      g.n++;
      if (g.n < g.paths.length) left.push(g);
    }
    active = left;
  }
  const chosen = [...groups.values()].filter((g) => g.n);
  return { paths: chosen.flatMap((g) => g.paths.slice(0, g.n)), shown: chosen.length, groups: groups.size };
}
export function globResult(
  raw: string,
  cwd: string,
  base: string | undefined,
  config: SearchOptions,
  savePage = false
): ToolResult {
  const paths = raw
    .split('\n')
    .filter(Boolean)
    .map((p) => display(p, cwd));
  const total = paths.length;
  const cut = total > config.globMaxResults;
  let page = paths.slice(0, config.globMaxResults),
    basis = '.';
  if (cut && config.sampleOverCapGlobResults) {
    const s = sample(paths, display(base ?? '.', cwd), config.globMaxResults);
    page = s.paths;
    if (s.groups !== total) {
      basis =
        ', sampled across ' +
        s.shown +
        ' of the ' +
        s.groups +
        ' top-level entries this pattern matched instead of taken in modification-time order.';
      if (s.shown < s.groups) basis += ' Narrow path to inspect a specific subtree.';
    }
  }
  const text = total === 0 ? 'No files found' : page.join('\n');
  const result: ToolResult = {
    text,
    [toolDetails]: { meta: card('paths', page, total, cut, config.searchMetaMaxBytes) },
  };
  if (cut) {
    const prefix = text + '\n\n(Showing ' + page.length + ' of ' + total + ' paths' + basis + ' ';
    result.text = prefix + 'The complete result could not be saved; narrow pattern or path to see more.)';
    if (savePage)
      result[toolDetails]!.page = {
        name: 'glob-results.txt',
        full: () => paths.join('\n'),
        withLocator: (path, hint) => prefix + 'Full sorted result stored at: ' + path + '. ' + hint + ')',
      };
  }
  return result;
}
type Line = { lineNumber: number; line: string };
type File = { path: string; matches: Line[] };
function preview(line: string, cap: number) {
  const bytes = Buffer.from(line);
  if (bytes.length <= cap) return line;
  while (cap > 0 && (bytes[cap] & 0xc0) === 0x80) cap--;
  return bytes.toString('utf8', 0, cap) + ' (line truncated)';
}
function lines(files: File[]) {
  return files
    .map((f) => [f.path, ...f.matches.map((m) => 'Line ' + m.lineNumber + ': ' + m.line)].join('\n'))
    .join('\n\n');
}
export function grepResult(raw: string, cwd: string, config: SearchOptions, savePage = false): ToolResult {
  const bad = (reason: string) =>
    searchError('SEARCH_FAILED', 'grep received malformed ripgrep --json output (' + reason + ')');
  const groups = new Map<string, File>();
  const all = new Map<string, File>();
  function add(dest: Map<string, File>, path: string, line: Line) {
    let group = dest.get(path);
    if (!group) dest.set(path, (group = { path, matches: [] }));
    group.matches.push(line);
  }
  let count = 0;
  for (const record of raw.split('\n')) {
    if (!record) continue;
    let value;
    try {
      value = JSON.parse(record);
    } catch {
      return bad('a line is not JSON');
    }
    if (!value || typeof value !== 'object') return bad('a record is not an object');
    if (value.type !== 'match') continue;
    const data = value.data;
    if (!data || typeof data !== 'object') return bad('a match record has no data');
    if (typeof data.path?.text !== 'string') return bad('a match record has no path text');
    if (typeof data.line_number !== 'number') return bad('a match record has no line number');
    if (!data.lines || typeof data.lines !== 'object') return bad('a match record has no line content');
    const original =
      typeof data.lines.text === 'string'
        ? data.lines.text.replace(/\r?\n$/, '')
        : typeof data.lines.bytes === 'string'
          ? '(line is not valid UTF-8)'
          : undefined;
    if (original === undefined) return bad('a match record has neither line text nor bytes');
    if (++count > config.grepMaxMatches && !savePage) continue;
    const path = display(data.path.text, cwd);
    const line = { lineNumber: data.line_number, line: preview(original, config.grepMaxLineBytes) };
    if (count <= config.grepMaxMatches) add(groups, path, line);
    if (savePage) add(all, path, line);
  }
  const files = [...groups.values()],
    cut = count > config.grepMaxMatches;
  const title = cut
    ? 'Found ' + config.grepMaxMatches + ' of ' + count + ' matches'
    : count === 1
      ? 'Found 1 match'
      : 'Found ' + count + ' matches';
  const text = count ? title + '\n\n' + lines(files) : 'No matches found';
  const result: ToolResult = {
    text,
    [toolDetails]: { meta: card('matches', files, count, cut, config.searchMetaMaxBytes) },
  };
  if (cut) {
    result.text += '\n\n(The complete result could not be saved; narrow pattern, path, or include to see more.)';
    if (savePage)
      result[toolDetails]!.page = {
        name: 'grep-results.txt',
        full: () => 'Found ' + count + ' matches\n\n' + lines([...all.values()]),
        withLocator: (path, hint) => text + '\n\n(Full grep result stored at: ' + path + '. ' + hint + ')',
      };
  }
  return result;
}
