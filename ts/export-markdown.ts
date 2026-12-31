import { field, list, text, type Raw } from './query-projection.js';

type User = { kind: 'user'; body: string };
type Reply = { kind: 'reply'; body: string; calls: boolean };
type Tool = {
  kind: 'tool';
  name: string;
  input: string;
  result?: { body: string; failed: boolean; reason: string };
};
type Block = User | Reply | Tool;

const normalize = (body: string) => body.replace(/\r\n?/gu, '\n');
const escapeTags = (body: string) => body.replace(/<(\/?(?:summary|details))(?=[\s/>])/giu, '&lt;$1');
function trimLines(body: string) {
  const lines = normalize(body).split('\n');
  let i = 0,
    j = lines.length;
  while (i < j && !lines[i].trim()) ++i;
  while (j > i && !lines[j - 1].trim()) --j;
  return lines.slice(i, j).join('\n');
}

export function protect(body: string, nested: boolean) {
  const rows = body.split('\n');
  let active = '';
  for (let i = 0; i < rows.length; ++i) {
    const raw = rows[i].replace(/^ {0,3}/u, '');
    if (/^(?: {4}|\t)/u.test(rows[i])) continue;
    if (active) {
      const end = raw.trimEnd();
      if (end.startsWith(active) && end === active[0].repeat(end.length)) active = '';
      continue;
    }
    const start = /^(`{3,}|~{3,})(.*)$/u.exec(raw);
    if (start && !(start[1].startsWith('`') && start[2].includes('`'))) {
      active = start[1];
    } else if (nested) rows[i] = escapeTags(rows[i]);
  }
  if (active) rows.push(active);
  return rows.join('\n');
}

function fence(s: string, language = '', trim = true) {
  let size = 3;
  for (const [run] of s.matchAll(/`+/gu)) size = Math.max(size, run.length + 1);
  const delimiter = '`'.repeat(size);
  return [delimiter + language, trim ? s.replace(/\n+$/u, '') : s, delimiter].join('\n');
}

function content(v: unknown) {
  const words: string[] = [];
  for (const item of list(v)) {
    const block = field(item);
    if (block.type === 'text' && text(block.text)) words.push(text(block.text));
    if (block.type === 'image' || block.type === 'file') {
      const ref = field(block.attachment);
      const name = text(ref.name).replace(/\s+/gu, ' ').trim().replaceAll(']', '\\]') || 'attachment';
      words.push(
        (block.type === 'image' ? '[Image: ' : '[File: ') +
          name +
          ' (' +
          (block.type === 'image' ? String(ref.width) + '×' + String(ref.height) + ', ' : '') +
          String(ref.bytes) +
          ' bytes)]'
      );
    }
  }
  return words.join('\n\n');
}

function turns(events: Raw[]) {
  const groups: Block[][] = [];
  const calls = new Map<string, Tool>();
  let group: Block[] = [];
  const finish = () => {
    if (group.length) groups.push(group);
    group = [];
    calls.clear();
  };
  for (const event of events) {
    const data = event.data,
      msg = field(data.message),
      append = event.surfaceOp === 'append';
    switch (event.type) {
      case 'turn/start':
      case 'turn/end':
        finish();
        break;
      case 'user/message': {
        if (!append || field(data.source).kind !== 'user') break;
        const body = content(data.content);
        if (body) group.push({ kind: 'user', body });
        break;
      }
      case 'assistant/message': {
        if (!append) break;
        const body = trimLines(content(msg.content));
        if (body)
          group.push({ kind: 'reply', body, calls: list(msg.content).some((b) => field(b).type === 'tool-call') });
        break;
      }
      case 'tool/call': {
        const tool: Tool = { kind: 'tool', name: text(data.name), input: text(data.arguments) };
        group.push(tool);
        calls.set(text(data.callId), tool);
        break;
      }
      case 'tool/result': {
        if (!append) break;
        const id = text(msg.toolCallId);
        let tool = calls.get(id);
        if (!tool) {
          tool = { kind: 'tool', name: 'unknown', input: '' };
          calls.set(id, tool);
          group.push(tool);
        }
        tool.result = {
          body: content(msg.content),
          failed: msg.isError === true,
          reason: text(field(data.error).reason),
        };
        break;
      }
    }
  }
  finish();
  return groups;
}
function asJson(s: string) {
  try {
    return JSON.stringify(JSON.parse(s), null, 2);
  } catch {
    return s;
  }
}
function details(b: Tool | Reply) {
  if (b.kind === 'reply') return '**Assistant**\n\n' + protect(b.body, true);
  let body = '(no result recorded)';
  const result = b.result;
  if (result) {
    const chunks: string[] = [];
    if (result.reason) chunks.push('Error: ' + escapeTags(result.reason));
    if (result.body) chunks.push(fence(result.body));
    body = chunks.join('\n\n') || '(no output)';
  }
  return [
    '**Tool: `' + escapeTags(b.name) + '`**',
    b.input ? fence(asJson(b.input), 'json') : '(no arguments)',
    result?.failed ? '**Result (error)**' : '**Result**',
    body,
  ].join('\n\n');
}
export function markdown(events: Raw[], source = '') {
  const title = normalize(text(events.findLast((e) => e.type === 'session/title')?.data.title))
    .replaceAll('\n', ' ')
    .trim();
  const parts = ['# ' + (title || 'Untitled Session')];
  if (source) parts.push('Session file:\n\n' + fence(source, 'text', false));
  for (const group of turns(events)) {
    const earlier: string[] = [];
    const flush = () => {
      if (!earlier.length) return;
      const summary = String(earlier.length) + ' previous message' + (earlier.length === 1 ? '' : 's');
      parts.push('<details><summary>' + summary + '</summary>\n\n' + earlier.join('\n\n') + '\n\n</details>');
      earlier.length = 0;
    };
    for (const [i, b] of group.entries()) {
      if (b.kind === 'user') {
        flush();
        parts.push(
          normalize(b.body)
            .replace(/\n+$/u, '')
            .split('\n')
            .map((row) => (row ? '> ' + row : '>'))
            .join('\n')
        );
      } else if (b.kind === 'reply' && !b.calls && i === group.length - 1) {
        flush();
        parts.push(protect(b.body, false));
      } else earlier.push(details(b));
    }
    flush();
  }
  return parts.join('\n\n').trimEnd() + '\n';
}
