import { definition, type Tool, type ToolDefinition } from './tools.js';
import type { Message } from './runtime.js';

const fileName = /^[A-Za-z0-9_][A-Za-z0-9_.-]{0,79}$/;
const maxBytes = 64 << 10;
const fail = (code: string) => ({ text: code, code });
const envelope = (name: string, body: string) =>
  `<path>${name}</path>\n<type>file</type>\n<content>\n${body}\n</content>`;

// Per run, no host paths. The single-threaded handlers finish before yielding.
export function workbenchTools(): Tool[] {
  const files = new Map([['price.go', 'package price\n\nfunc Total(q int) int { return q + 7 }\n']]);
  const str = { type: 'string' };
  const number = { type: 'integer', minimum: 1 };
  const tool = (name: string, description: string, fields: Record<string, unknown>, required: string[],
    run: (path: string, args: Record<string, unknown>) => ReturnType<Tool['run']>): Tool => {
    const properties = { ...fields, file_path: { type: 'string', pattern: fileName.source } };
    return {
      definition: definition(name, description, properties, ['file_path', ...required]),
      run(args) {
        const path = args.file_path;
        if (typeof path !== 'string' || !fileName.test(path) || Object.keys(args).some(k => !Object.hasOwn(properties, k))) return;
        return run(path, args);
      },
    };
  };
  return [
    tool('read', 'Read numbered lines from an in-memory file',
      { offset: number, limit: { ...number, maximum: 2000 } }, [], (path, { offset = 1, limit = 2000 }) => {
        if (typeof offset !== 'number' || !Number.isInteger(offset) || offset < 1 || offset > maxBytes + 1 ||
          typeof limit !== 'number' || !Number.isInteger(limit) || limit < 1 || limit > 2000) return;
        const text = files.get(path);
        if (text === undefined) return fail('file_not_found');
        const lines = text ? text.replace(/\n$/, '').split('\n') : [];
        if (offset > Math.max(1, lines.length)) return fail('offset_out_of_range');
        const end = Math.min(offset - 1 + limit, lines.length);
        const body = lines.slice(offset - 1, end).map((s, i) => `${i + offset}: ${s.replace(/\r$/, '')}`).join('\n');
        const footer = end < lines.length
          ? `(Showing lines ${offset}-${end} of ${lines.length}. Use offset=${end + 1} to continue.)`
          : `(End of file - total ${lines.length} lines)`;
        return envelope(path, (body ? body + '\n\n' : '') + footer);
      }),
    tool('write', 'Create or replace an in-memory file', { content: str }, ['content'], (path, { content }) => {
      if (typeof content !== 'string') return;
      if (Buffer.byteLength(content) > maxBytes) return fail('file_too_large');
      const exists = files.has(path);
      if (!exists && files.size >= 32) return fail('file_limit');
      files.set(path, content.replaceAll('\r\n', '\n'));
      return envelope(path, exists ? 'Updated file' : 'Created file');
    }),
    tool('edit', 'Replace a unique literal in an in-memory file',
      { old_string: str, new_string: str, replace_all: { type: 'boolean' } }, ['old_string', 'new_string'],
      (path, { old_string: old, new_string: next, replace_all: all = false }) => {
        if (typeof old !== 'string' || !old || typeof next !== 'string' || old === next || typeof all !== 'boolean') return;
        const text = files.get(path);
        if (text === undefined) return fail('file_not_found');
        const needle = old.replaceAll('\r\n', '\n');
        const replacement = next.replaceAll('\r\n', '\n');
        const parts = text.split(needle);
        const count = parts.length - 1;
        if (count === 0) return fail('no_match');
        if (count > 1 && !all) return fail('ambiguous_match');
        if (Buffer.byteLength(text) + count * (Buffer.byteLength(replacement) - Buffer.byteLength(needle)) > maxBytes) {
          return fail('file_too_large');
        }
        files.set(path, parts.join(replacement));
        return all ? `The file ${path} has been updated. All occurrences were successfully replaced.`
          : `The file ${path} has been updated successfully.`;
      }),
  ];
}

export function repairStep(messages: readonly Message[], tools: readonly ToolDefinition[]): Message | undefined {
  if (messages.findLast(m => m.role === 'user')?.content !== 'fix total' || !tools.some(t => t.function.name === 'edit')) return;
  const last = messages.at(-1)!;
  const ask = (id: string, name: string, args = {}): Message => ({
    role: 'assistant', content: '', tool_calls: [{ id, type: 'function',
      function: { name, arguments: JSON.stringify({ file_path: 'price.go', ...args }) } }],
  });
  if (last.role === 'user') return ask('inspect', 'read');
  if (last.role === 'tool' && !last.is_error) {
    if (last.tool_call_id === 'inspect' && last.content.includes('return q + 7')) {
      return ask('patch', 'edit', { old_string: 'return q + 7', new_string: 'return q * 7' });
    }
    if (last.tool_call_id === 'patch') return ask('verify', 'read');
    if (last.tool_call_id === 'verify' && last.content.includes('return q * 7')) {
      return { role: 'assistant', content: 'verified: return q * 7' };
    }
  }
  return { role: 'assistant', content: 'repair incomplete' };
}
