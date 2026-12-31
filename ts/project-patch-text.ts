// Independent implementation of DSH's patch text interface. The upstream
// grammar is based on Codex. See THIRD_PARTY.md and licenses/fs-patch.txt.
import { FileError } from './project-window.js';
import { tooBig, tooLarge } from './project-disk.js';

export type Region = { line: number; anchor?: string; before: string[]; after: string[]; tail?: boolean };
export type Operation = { line: number; kind: 'add' | 'delete' | 'update' | 'move'; path: string; dest?: string; added: string[]; regions: Region[] };

const blank = /\p{White_Space}/u;
function strip(s: string, both = true) {
  let i = 0, j = s.length;
  if (both) while (i < j && blank.test(s[i])) i++;
  while (j > i && blank.test(s[j - 1])) j--;
  return s.slice(i, j);
}

function invalid(line: number, reason: string): never {
  throw new FileError('PATCH_SYNTAX', 'Invalid patch at line ' + line + ': ' + reason);
}

function nonempty(h: Region | undefined, at: number) {
  if (h && !(h.before.length || h.after.length)) invalid(at, 'Update hunk must contain context, added, or removed lines');
}

function update(op: Operation, raw: string, line: number) {
  let h = op.regions.at(-1);
  const s = strip(raw, false);
  const marker = s === '@@' || s.startsWith('@@ ');
  if (h?.tail && !marker) {
    if (!s) return;
    invalid(line, "Expected '@@' after '*** End of File'");
  }
  if (!h && !op.dest && s.startsWith('*** Move to: ')) {
    op.dest = s.slice('*** Move to: '.length);
    op.kind = 'move';
    return;
  }
  if (marker || s === '*** End of File') {
    nonempty(h, line);
    if (marker) op.regions.push({ line, anchor: s.slice(3) || undefined, before: [], after: [] });
    else if (h) h.tail = true;
    return;
  }
  if (raw && !' +-'.includes(raw[0])) invalid(line, "Expected a context (' '), added ('+'), removed ('-') line, or '@@'");
  if (!h) {
    h = { line, before: [], after: [] };
    op.regions.push(h);
  }
  if (raw[0] !== '+') h.before.push(raw.slice(1));
  if (raw[0] !== '-') h.after.push(raw.slice(1));
}

export function parseBatch(text: string): Operation[] {
  if (Buffer.byteLength(text) > tooBig || text.split('\n', 250002).length > 250001) throw tooLarge();
  let at = text.match(/^\p{White_Space}*/u)![0].split('\n').length;
  let rows = strip(text).split(/\r?\n/);
  if (rows.length > 3 && ['<<EOF', '<<"EOF"', "<<'EOF'"].includes(rows[0]) && rows.at(-1)!.endsWith('EOF')) {
    rows = rows.slice(1, -1);
    at++;
  }
  if (strip(rows[0]) !== '*** Begin Patch') invalid(at, "Expected '*** Begin Patch'");
  if (strip(rows.at(-1)!) !== '*** End Patch') invalid(at + rows.length - 1, "Expected '*** End Patch'");
  const ops: Operation[] = [];
  let closed = false;
  for (let i = 1; i < rows.length; i++) {
    const line = i + at, last = i === rows.length - 1;
    const raw = last ? rows[i] : rows[i].replace(/\r$/, '');
    const op = ops.at(-1);
    const updating = op?.kind === 'update' || op?.kind === 'move';
    const header = strip(raw, !updating || last);
    const start = /^\*\*\* (Add|Delete|Update) File: ([\s\S]+)$/.exec(header);
    if (closed && !last) {
      if (strip(raw)) invalid(line, "Unexpected content after '*** End Patch'");
    } else if (start || header === '*** End Patch') {
      if (updating) {
        if (!op.regions.length) invalid(op.line, "Update for '" + op.path + "' requires at least one hunk");
        nonempty(op.regions.at(-1), line);
      }
      if (!start) { closed = true; continue; }
      if (ops.length >= 512) throw tooLarge();
      const kind = start[1] === 'Add' ? 'add' : start[1] === 'Delete' ? 'delete' : 'update';
      ops.push({ kind, line, path: start[2], added: [], regions: [] });
    } else if (!op && header.startsWith('*** Environment ID:')) {
      invalid(line, 'Environment ID headers are unsupported; the caller selects the filesystem provider');
    } else if (op?.kind === 'add' && raw.startsWith('+')) op.added.push(raw.slice(1));
    else if (updating) update(op, raw, line);
    else invalid(line, 'Expected an Add File, Delete File, or Update File header; added content must start with +');
  }
  return ops;
}

const passes = [
  (s: string) => s,
  (s: string) => strip(s, false),
  (s: string) => strip(s),
  (s: string) => strip(s).replace(/[\u2010-\u2015\u2212]/gu, '-').replace(/[\u2018-\u201b]/gu, "'")
    .replace(/[\u201c-\u201f]/gu, '"').replace(/[\u00a0\u2002-\u200a\u202f\u205f\u3000]/gu, ' '),
];

function locate(rows: string[], needle: string[], start: number, end = false) {
  if (!needle.length) return start;
  if (needle.length > rows.length) return -1;
  if (end) start = rows.length - needle.length;
  for (const convert of passes) {
    const want = needle.map(line => convert(line));
    const lengths = new Uint32Array(want.length);
    const step = (prefix: number, line: string) => {
      while (prefix && want[prefix] !== line) prefix = lengths[prefix - 1];
      return prefix + Number(want[prefix] === line);
    };
    for (let i = 1; i < want.length; i++) lengths[i] = step(lengths[i - 1], want[i]);
    let n = 0;
    for (let i = start; i < rows.length; i++) {
      n = step(n, convert(rows[i]));
      if (n === want.length) return i + 1 - n;
    }
  }
  return -1;
}

export function patchText(input: string, op: Operation) {
  if (op.regions.length > 4096 || input.split('\n', 500002).length > 500001) throw tooLarge();
  const rows = input.split('\n');
  if (rows.at(-1) === '') rows.pop();
  const edits: { at: number; count: number; next: string[] }[] = [];
  let cursor = 0;
  for (const h of op.regions) {
    function mismatch(stage: string, example: string): never {
      const chars = Array.from(example);
      const preview = chars.length > 80 ? chars.slice(0, 80).join('') + '…' : example;
      throw new FileError('FS_PATCH_MISMATCH', 'cannot patch "' + op.path + '": hunk at patch line ' +
        h.line + ' (' + stage + ') does not match — ' + preview);
    }
    if (h.anchor) {
      const found = locate(rows, [h.anchor], cursor);
      if (found < 0) mismatch('context', h.anchor);
      cursor = found + 1;
    }
    let old = h.before, next = h.after;
    if (!old.length) {
      edits.push({ at: rows.length - Number(rows.at(-1) === ''), count: 0, next });
      continue;
    }
    let pos = locate(rows, old, cursor, h.tail);
    if (pos < 0 && old.at(-1) === '') {
      old = old.slice(0, -1);
      if (next.at(-1) === '') next = next.slice(0, -1);
      pos = locate(rows, old, cursor, h.tail);
    }
    if (pos < 0) mismatch('oldLines', h.before[0]);
    edits.push({ at: pos, count: old.length, next });
    cursor = pos + old.length;
  }
  // Reverse order also preserves insertions at the same input position.
  for (const edit of edits.sort((a, b) => a.at - b.at).reverse()) {
    rows.splice(edit.at, edit.count);
    for (let i = 0; i < edit.next.length; i += 8192) rows.splice(edit.at + i, 0, ...edit.next.slice(i, i + 8192));
  }
  if (rows.at(-1) !== '') rows.push('');
  const text = rows.join('\n');
  if (Buffer.byteLength(text) > tooBig) throw tooLarge();
  return text;
}
