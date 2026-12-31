import { isIP } from 'node:net';
import { object, type Fields } from './sdk-timeline.js';

export function validServer(name: unknown): name is string {
  return typeof name === 'string' && /^[a-zA-Z0-9_-]{1,32}$/.test(name);
}
export const mcpSection = (name: unknown): name is `mcp:${string}` | 'mcp-resource-servers' =>
  typeof name === 'string' && (name === 'mcp-resource-servers' || /^mcp:[A-Za-z0-9_-]{1,32}(:tools)?$/.test(name));
const invalid = (): never => {
  throw new Error('invalid MCP configuration');
};
function limit(n: unknown, defaultValue: number) {
  if (n === undefined) return defaultValue;
  if (typeof n !== 'number' || !Number.isInteger(n) || n < 1 || n > 2147483647) return invalid();
  return n;
}
function bool(value: unknown, def: boolean) {
  if (value === undefined) return def;
  return typeof value === 'boolean' ? value : invalid();
}
const privateField = /auth|cookie|secret|token|password|key/i;
function pairs(value: unknown, headers = false) {
  const result: Record<string, string> = Object.create(null);
  if (value === undefined) return result;
  if (!object(value)) return invalid();
  for (const [key, raw] of Object.entries(value)) {
    if (
      typeof raw !== 'string' ||
      (headers
        ? !/^[a-zA-Z0-9_-]+$/.test(key) ||
          /^(?:mcp-|(?:host|accept|connection|transfer-encoding|content-type|content-length)$)/i.test(key)
        : !/^[a-zA-Z_][a-zA-Z0-9_]*$/.test(key))
    )
      return invalid();
    const ref = /^\$\{env:([a-zA-Z_][a-zA-Z0-9_]*)\}$/.exec(raw);
    const resolved = ref ? process.env[ref[1]] || invalid() : privateField.test(key) ? invalid() : raw;
    if (/[\0\r\n]/.test(resolved)) return invalid();
    result[key] = resolved;
  }
  return result;
}

export type MCPConfig = ReturnType<typeof mcpConfig>;
export function mcpConfig(f: Fields, existing: { name: string }[] = []) {
  const { serverName: name, transport, toolLoading = 'eager', reconnect: r = {} } = f;
  if (
    !validServer(name) ||
    existing.some((s) => s.name === name) ||
    (toolLoading !== 'eager' && toolLoading !== 'on-demand') ||
    !object(r) ||
    Object.keys(r).some((k) => !['enabled', 'initialDelayMs', 'maxDelayMs', 'maxAttempts'].includes(k))
  )
    return invalid();
  const allowed = [
    'transport',
    'serverName',
    'toolLoading',
    'reconnect',
    'catalogDescriptionMaxLength',
    'maxInstructionBytes',
    'toolCallTimeoutMs',
    'closeTimeoutMs',
    'startupTimeoutMs',
    'failOnStartupError',
  ];
  let url = '',
    command = '',
    args: string[] = [],
    cwd: string | undefined;
  if (transport === 'stdio') {
    allowed.push('command', 'args', 'env', 'cwd');
    if (
      typeof f.command !== 'string' ||
      !f.command.trim() ||
      (f.args !== undefined && (!Array.isArray(f.args) || f.args.some((x) => typeof x !== 'string'))) ||
      (f.cwd !== undefined && typeof f.cwd !== 'string')
    )
      return invalid();
    command = f.command;
    args = (f.args as string[]) ?? [];
    cwd = f.cwd || undefined;
  } else if (transport === 'streamable-http') {
    allowed.push('url', 'headers');
    if (typeof f.url !== 'string') return invalid();
    const addr = new URL(f.url);
    const loopback =
      addr.hostname === 'localhost' ||
      addr.hostname === '[::1]' ||
      (isIP(addr.hostname) === 4 && addr.hostname.startsWith('127.'));
    if (
      addr.username ||
      addr.password ||
      addr.hash ||
      (addr.protocol !== 'https:' && !(addr.protocol === 'http:' && loopback))
    )
      return invalid();
    url = addr.href;
  } else return invalid();
  if (Object.keys(f).some((k) => !allowed.includes(k))) return invalid();
  const env = pairs(f.env),
    headers = pairs(f.headers, true);
  const redactions = Object.entries({ ...env, ...headers })
    .filter(([k, v]) => v && (privateField.test(k) || v.length >= 6))
    .map(([, v]) => v)
    .sort((a, b) => b.length - a.length);
  const retry = {
    enabled: bool(r.enabled, true),
    initial: limit(r.initialDelayMs, 500),
    max: limit(r.maxDelayMs, 30000),
    attempts: limit(r.maxAttempts, 10),
  };
  const summary = limit(f.catalogDescriptionMaxLength, 160);
  if (summary < 4 || retry.initial > retry.max) return invalid();
  return {
    name,
    command,
    args,
    cwd,
    url,
    env,
    headers,
    timeout: limit(f.toolCallTimeoutMs, 60000),
    close: limit(f.closeTimeoutMs, 5000),
    startup: limit(f.startupTimeoutMs, 60000),
    byteLimit: limit(f.maxInstructionBytes, 32768),
    summary,
    lazy: toolLoading === 'on-demand',
    fail: bool(f.failOnStartupError, false),
    retry,
    clean: (s: string) => redactions.reduce((out, value) => out.replaceAll(value, '[redacted]'), s),
  };
}
