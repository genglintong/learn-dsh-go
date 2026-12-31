import { createHash } from 'node:crypto';
import { validateHeaderName, validateHeaderValue } from 'node:http';
import { isAbsolute } from 'node:path';
import { mcpConfig, type MCPConfig } from './mcp-config.js';
import { object, type Fields } from './sdk-timeline.js';
import type { Selection } from './profile.js';

export class ProtocolError extends Error {
  constructor(
    readonly code: number,
    message: string
  ) {
    super(message);
  }
}
export function invalid(reason = ''): never {
  throw new ProtocolError(-32602, 'Invalid params' + (reason ? ': ' + reason : ''));
}
export function internal(reason: string): never {
  throw new ProtocolError(-32603, 'Internal error: ' + reason);
}
export function string(v: unknown): string {
  return typeof v === 'string' ? v : invalid();
}
export type ACPConfig = Selection & { sessionListPageSize: number; images: boolean };

function pairs(list: unknown, key: string, http: boolean): Record<string, string> {
  if (!Array.isArray(list)) invalid();
  const out: Record<string, string> = Object.create(null);
  const seen = new Set<string>();
  for (const row of list) {
    if (!object(row)) invalid();
    const name = string(row.name),
      value = string(row.value);
    if (http) {
      try {
        validateHeaderName(name);
        validateHeaderValue(name, value);
      } catch {
        invalid(key + ' contains an invalid header entry');
      }
    } else if (!name || /[=\0]/.test(name) || value.includes('\0'))
      invalid(key + ' contains an invalid environment entry');
    const identity = http ? name.toLowerCase() : name;
    if (seen.has(identity)) invalid(key + ' contains duplicate name: ' + name);
    seen.add(identity);
    out[name] = value;
  }
  return out;
}

function namespace(name: string) {
  if (!name.trim() || /[\x00-\x1f\x7f]/.test(name)) invalid('mcpServers contains an invalid server name');
  if (/^[A-Za-z0-9_-]{1,32}$/.test(name)) return name;
  const slug =
    name
      .normalize('NFKD')
      .replace(/[^A-Za-z0-9_-]+/g, '_')
      .replace(/^_+|_+$/g, '') || 'server';
  return slug.slice(0, 20) + '_' + createHash('sha256').update(name).digest('hex').slice(0, 8);
}

// Validate all entries before the host starts its first subprocess. The
// client supplied literals, not names to look up in process.env.
export function servers(rows: unknown[], cwd: string) {
  const configs: MCPConfig[] = [];
  for (const [i, row] of rows.entries()) {
    if (!object(row)) invalid();
    const key = 'mcpServers[' + i + ']';
    const serverName = namespace(string(row.name));
    if (configs.some((c) => c.name === serverName))
      invalid('mcpServers contains duplicate normalized name: ' + serverName);
    const base = { serverName, failOnStartupError: true };
    let options: Fields, entries: Record<string, string>;
    if (row.type === undefined) {
      const command = string(row.command);
      if (!Array.isArray(row.args) || row.args.some((a) => typeof a !== 'string')) invalid();
      if (!isAbsolute(command)) invalid(key + '.command must be an absolute path');
      entries = pairs(row.env, key + '.env', false);
      options = { ...base, transport: 'stdio', command, args: row.args, cwd };
    } else if (row.type === 'http') {
      const url = string(row.url);
      if (!URL.canParse(url) || !['http:', 'https:'].includes(new URL(url).protocol))
        invalid(key + '.url must be an absolute HTTP(S) URL');
      entries = pairs(row.headers, key + '.headers', true);
      options = { ...base, transport: 'streamable-http', url };
    } else if (row.type === 'sse') invalid(key + ' transport sse is not supported');
    else invalid();
    try {
      const config = mcpConfig(options, configs);
      if (row.type === 'http') config.headers = entries;
      else config.env = entries;
      configs.push(config);
    } catch {
      invalid(key + ' is invalid');
    }
  }
  return configs;
}

export function content(rows: unknown, images: boolean): Fields[] {
  if (!Array.isArray(rows)) invalid();
  const items: Fields[] = [];
  let buffer = '',
    nonempty = false;
  const flush = () => {
    if (buffer) items.push({ type: 'text', text: buffer });
    nonempty ||= !!buffer.trim();
    buffer = '';
  };
  for (const row of rows) {
    if (!object(row)) invalid();
    switch (row.type) {
      case 'text':
        buffer += string(row.text);
        break;
      case 'resource_link':
        buffer +=
          '\n[resource_link name=' +
          JSON.stringify(string(row.name)) +
          ' uri=' +
          JSON.stringify(string(row.uri)) +
          ']\n';
        break;
      case 'image': {
        const mimeType = string(row.mimeType),
          data = string(row.data);
        if (!images) invalid('inline image prompts were not advertised by this connection');
        if (!['image/png', 'image/jpeg', 'image/webp', 'image/gif'].includes(mimeType))
          invalid('image mimeType must be image/png, image/jpeg, image/webp, or image/gif');
        if (Buffer.from(data, 'base64').toString('base64') !== data) invalid('image data must be canonical base64');
        flush();
        items.push({ type: 'image', mimeType, data });
        nonempty = true;
        break;
      }
      case 'audio':
        invalid('audio prompt content is not supported');
      case 'resource':
        invalid('embedded resource prompt content is not supported');
      default:
        invalid();
    }
  }
  flush();
  if (!nonempty) invalid('empty prompt');
  return items;
}

const levels = [
  { value: 'off', name: 'Off', description: 'Use for simple tasks that do not need reasoning.' },
  { value: 'low', name: 'Low', description: 'Prefer for routine or latency-sensitive tasks.' },
  { value: 'high', name: 'High', description: 'The default balance for most tasks.' },
  { value: 'max', name: 'Max', description: 'Reserve for the hardest quality-first tasks.' },
];
export function choices(current: Selection, models: readonly Fields[], off: boolean) {
  const { provider, model } = current;
  const pair = (id: unknown) => JSON.stringify([provider, id]);
  const list = models.some((m) => m.id === model) ? models : [{ id: model, name: model }, ...models];
  const options = list.map((m) => ({ value: pair(m.id), name: m.name, description: m.description }));
  const group = {
    group: provider,
    name: provider === 'deepseek-official' ? 'DeepSeek API' : 'DeepSeek Account',
    options,
  };
  const efforts = off ? levels.slice(0, 1) : levels;
  return {
    options: [
      { id: 'model', name: 'Model', category: 'model', type: 'select', currentValue: pair(model), options: [group] },
      {
        id: 'reasoning_effort',
        name: 'Reasoning effort',
        category: 'thought_level',
        type: 'select',
        currentValue: off ? 'off' : (current.reasoningEffort ?? 'high'),
        options: efforts,
      },
    ],
    selected(key: string, value: string): Selection {
      if (key === 'model') {
        const row = list.find((m) => pair(m.id) === value);
        if (!row) invalid('unknown model option: ' + value);
        return { provider, model: string(row.id) };
      }
      if (key !== 'reasoning_effort') invalid('unknown session config option: ' + key);
      if (!efforts.some((e) => e.value === value))
        invalid('unknown reasoning effort for ' + provider + '/' + model + ': ' + value);
      return { provider, model, reasoningEffort: value };
    },
  };
}
