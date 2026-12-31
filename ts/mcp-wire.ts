import { privateName } from './credentials.js';
import { spawn, type ChildProcess } from 'node:child_process';
import { object, type Fields } from './sdk-timeline.js';
import type { MCPConfig } from './mcp-config.js';

export class ProtocolError extends Error {
  constructor(
    message: string,
    readonly code = 'MCP_REQUEST_FAILED'
  ) {
    super(message);
  }
}
const closed = () => new ProtocolError('connection closed', 'MCP_CONNECTION_CLOSED');
export const invalidResult = () => new ProtocolError('invalid response', 'MCP_INVALID_RESULT');
const MAX = 16 << 20;
const current = '2026-07-28',
  legacy = '2025-11-25';
const info = { name: 'dsh-mcp-client', version: '0.0.1' };
const meta = {
  'io.modelcontextprotocol/protocolVersion': current,
  'io.modelcontextprotocol/clientInfo': info,
  'io.modelcontextprotocol/clientCapabilities': {},
};
type Message = { jsonrpc: '2.0'; id?: number; method: string; params: Fields };
type Pending = { resolve: (x: Fields) => void; reject: (err: Error) => void };
function unpack(msg: Fields, id: number) {
  if (msg.jsonrpc !== '2.0' || msg.id !== id || 'error' in msg === 'result' in msg) throw invalidResult();
  if (object(msg.error) && typeof msg.error.message === 'string' && Number.isInteger(msg.error.code))
    throw new ProtocolError('JSON-RPC error ' + msg.error.code + ': ' + msg.error.message);
  if (!object(msg.result)) throw invalidResult();
  return msg.result;
}
function parse(line: string): Fields {
  try {
    const msg: unknown = JSON.parse(line);
    if (object(msg)) return msg;
  } catch {}
  throw invalidResult();
}
function environment(extra: Record<string, string>) {
  const result: Record<string, string> = {};
  const allow = ['HOME', 'PATH', 'SHELL', 'LANG', 'TERM', 'USER', 'TMPDIR'];
  if (process.platform === 'win32')
    allow.push(
      'APPDATA',
      'LOCALAPPDATA',
      'PROGRAMFILES',
      'SYSTEMROOT',
      'TEMP',
      'TMP',
      'USERPROFILE',
      'PATHEXT',
      'WINDIR'
    );
  for (const key of allow) {
    const value = process.env[key];
    if (!privateName(key) && value !== undefined && !value.startsWith('()')) result[key] = value;
  }
  return { ...result, ...extra };
}

export class Connection {
  private readonly child?: ChildProcess;
  private readonly pending = new Map<number, Pending>();
  private readonly ended = new AbortController();
  private version = '';
  private scope = '';
  private next = 0;
  private finished?: Promise<void>;
  private exiting?: Promise<void>;
  private dirty = false;
  private refresh?: () => void;
  capabilities: Fields = {};
  instructions = '';
  get disconnected() {
    return this.ended.signal;
  }
  constructor(private readonly cfg: MCPConfig) {
    if (cfg.url) return;
    const child = (this.child = spawn(cfg.command, cfg.args, {
      cwd: cfg.cwd,
      env: environment(cfg.env),
      stdio: ['pipe', 'pipe', 'ignore'],
      windowsHide: true,
    }));
    this.exiting = new Promise((resolve) =>
      child.once('close', () => {
        this.ended.abort();
        resolve();
      })
    );
    child.on('error', () => this.ended.abort());
    child.stdin.on('error', () => this.ended.abort());
    child.stdout.on('error', () => this.ended.abort());
    let buffered = '';
    child.stdout.setEncoding('utf8');
    child.stdout.on('data', (chunk: string) => {
      buffered += chunk;
      for (;;) {
        const end = buffered.indexOf('\n');
        if (end > MAX || (end < 0 && buffered.length > MAX)) {
          child.kill('SIGKILL');
          return;
        }
        if (end < 0) break;
        const line = buffered.slice(0, end);
        buffered = buffered.slice(end + 1);
        try {
          this.receive(parse(line));
        } catch {
          /* A non-JSON diagnostic cannot complete a pending call. */
        }
      }
    });
  }
  onChange(refresh: () => void) {
    this.refresh = refresh;
    if (this.dirty) {
      this.dirty = false;
      refresh();
    }
  }
  private send(value: unknown) {
    if (this.child?.stdin?.writable) this.child.stdin.write(JSON.stringify(value) + '\n');
  }
  private receive(msg: Fields) {
    if (msg.jsonrpc !== '2.0') return;
    if (typeof msg.method === 'string') {
      if (msg.id !== undefined) {
        this.send({
          jsonrpc: '2.0',
          id: msg.id,
          ...(msg.method === 'ping' ? { result: {} } : { error: { code: -32601, message: 'Method not found' } }),
        });
      } else if (msg.method === 'notifications/tools/list_changed') {
        if (this.refresh) this.refresh();
        else this.dirty = true;
      }
      return;
    }
    if (typeof msg.id !== 'number') return;
    const p = this.pending.get(msg.id);
    if (!p) return;
    try {
      p.resolve(unpack(msg, msg.id));
    } catch (error) {
      p.reject(error instanceof ProtocolError ? error : invalidResult());
    }
  }
  private async stdio(msg: Message, signal: AbortSignal) {
    const id = msg.id;
    if (!this.child?.stdin?.writable) throw closed();
    if (id === undefined) {
      this.send(msg);
      return {};
    }
    return new Promise<Fields>((resolve, reject) => {
      const finish = () => {
        this.pending.delete(id);
        signal.removeEventListener('abort', abort);
      };
      const abort = () => {
        finish();
        this.send({ jsonrpc: '2.0', method: 'notifications/cancelled', params: { requestId: id } });
        reject(closed());
      };
      signal.addEventListener('abort', abort, { once: true });
      this.pending.set(id, {
        resolve: (value) => {
          finish();
          resolve(value);
        },
        reject: (error) => {
          finish();
          reject(error);
        },
      });
      this.send(msg);
    });
  }
  private async exchange(msg: Message, parent: AbortSignal): Promise<Fields> {
    const signal = AbortSignal.any([parent, this.disconnected]);
    signal.throwIfAborted();
    try {
      return await (this.child ? this.stdio(msg, signal) : this.http(msg, signal));
    } catch (err) {
      if (parent.aborted) throw parent.reason;
      throw err instanceof ProtocolError ? err : closed();
    }
  }
  async call(method: string, params: Fields, signal: AbortSignal) {
    const modern = this.version === current;
    const result = await this.exchange(
      {
        jsonrpc: '2.0',
        id: ++this.next,
        method,
        params: modern && !this.child ? { ...params, _meta: meta } : params,
      },
      signal
    );
    if (modern) {
      if (result.resultType !== 'complete') throw invalidResult();
      if (
        method !== 'tools/call' &&
        (!Number.isInteger(result.ttlMs) ||
          Number(result.ttlMs) < 0 ||
          !['public', 'private'].includes(String(result.cacheScope)))
      )
        throw invalidResult();
      delete result.resultType;
    }
    return result;
  }
  async initialize(signal: AbortSignal) {
    let result: Fields | undefined;
    try {
      result = await this.call('server/discover', { _meta: meta }, signal);
    } catch (err) {
      if (
        !(err instanceof ProtocolError) ||
        err.code !== 'MCP_REQUEST_FAILED' ||
        !/^JSON-RPC error|^discovery unsupported/.test(err.message)
      )
        throw err;
    }
    if (result && Array.isArray(result.supportedVersions) && result.supportedVersions.includes(current))
      this.version = current;
    else {
      result = await this.call(
        'initialize',
        { protocolVersion: legacy, clientInfo: info, capabilities: {} },
        signal
      );
      if (
        typeof result.protocolVersion !== 'string' ||
        ![legacy, '2025-06-18', '2025-03-26', '2024-11-05'].includes(result.protocolVersion)
      )
        throw invalidResult();
      this.version = result.protocolVersion;
      await this.exchange({ jsonrpc: '2.0', method: 'notifications/initialized', params: {} }, signal);
    }
    if (!object(result.capabilities)) throw invalidResult();
    this.capabilities = result.capabilities;
    const text = typeof result.instructions === 'string' ? result.instructions.trimEnd() : '';
    this.instructions = text ? '### MCP server: ' + this.cfg.name + '\n\n' + text : '';
    if (Buffer.byteLength(this.instructions) > this.cfg.byteLimit) throw invalidResult();
  }
  async pages(method: string, key: string, params: Fields, signal: AbortSignal) {
    const rows: unknown[] = [];
    let first: Fields | undefined, previous: unknown[] | undefined;
    for (let n = 0; n < 64; n++) {
      const page = await this.call(method, params, signal);
      first ??= page;
      const items = page[key];
      if (!Array.isArray(items)) throw invalidResult();
      const repeated =
        previous !== undefined &&
        typeof page.nextCursor === 'string' &&
        params.cursor === page.nextCursor &&
        JSON.stringify(items) === JSON.stringify(previous);
      if (!repeated) for (const item of items) rows.push(item);
      if (repeated || typeof page.nextCursor !== 'string') {
        delete first.nextCursor;
        first[key] = rows;
        return first;
      }
      previous = items;
      params = { cursor: page.nextCursor };
    }
    throw new ProtocolError(
      'LIST_PAGINATION_EXCEEDED: ' + method + ': exceeded listMaxPages (64); server pagination did not terminate'
    );
  }
  private headers() {
    return {
      ...this.cfg.headers,
      ...(this.scope ? { 'Mcp-Session-Id': this.scope } : {}),
      ...(this.version ? { 'Mcp-Protocol-Version': this.version } : {}),
    };
  }
  private async http(msg: Message, signal: AbortSignal): Promise<Fields> {
    const modern = msg.method === 'server/discover' || this.version === current;
    const headers: Record<string, string> = {
      ...this.headers(),
      'content-type': 'application/json',
      accept: 'application/json, text/event-stream',
    };
    if (modern) {
      headers['Mcp-Protocol-Version'] = current;
      headers['Mcp-Method'] = msg.method;
      if (typeof msg.params.uri === 'string') headers['Mcp-Name'] = msg.params.uri;
      if (typeof msg.params.name === 'string') headers['Mcp-Name'] = msg.params.name;
    }
    const res = await fetch(this.cfg.url, {
      method: 'POST',
      headers,
      body: JSON.stringify(msg),
      redirect: 'manual',
      signal,
    });
    try {
      if (!res.ok) {
        if (msg.method === 'server/discover' && [400, 404, 405].includes(res.status))
          throw new ProtocolError('discovery unsupported');
        let expired = res.status === 404;
        if (this.scope && res.status === 400 && res.body) {
          const reader = res.body.getReader();
          try {
            let text = '';
            while (text.length < 4096) {
              const { value, done } = await reader.read();
              if (done) break;
              text += new TextDecoder().decode(value.subarray(0, 4096 - text.length));
            }
            expired = /session|not initialized/i.test(text);
          } finally {
            reader.releaseLock();
          }
        }
        if (this.scope && expired) {
          this.ended.abort();
          throw new ProtocolError('MCP session expired', 'MCP_SERVER_UNAVAILABLE');
        }
        throw new ProtocolError('HTTP request failed: ' + res.status);
      }
      if (msg.method === 'initialize') this.scope = res.headers.get('mcp-session-id') ?? '';
      if (msg.id === undefined) return {};
      if (!res.body) throw invalidResult();
      return await this.readBody(
        res.body,
        msg.id,
        res.headers.get('content-type')?.toLowerCase().startsWith('text/event-stream') ?? false
      );
    } finally {
      await res.body?.cancel().catch(() => {});
    }
  }
  private async readBody(body: ReadableStream<Uint8Array>, id: number, events: boolean): Promise<Fields> {
    const reader = body.getReader(),
      decoder = new TextDecoder();
    let pending = '',
      event = '';
    try {
      for (;;) {
        const { done, value } = await reader.read();
        if (done) break;
        pending += decoder.decode(value, { stream: true });
        if (pending.length + event.length > MAX) throw invalidResult();
        if (!events) continue;
        for (;;) {
          const end = pending.indexOf('\n');
          if (end < 0) break;
          const line = pending.slice(0, end).replace(/\r$/, '');
          pending = pending.slice(end + 1);
          if (line.startsWith('data:')) event += line.slice(5).replace(/^ /, '') + '\n';
          if (!line && event) {
            const msg = parse(event);
            event = '';
            if (msg.method) this.receive(msg);
            else if (msg.id === id) return unpack(msg, id);
          }
        }
      }
      if (events) throw closed();
      return unpack(parse(pending + decoder.decode()), id);
    } finally {
      reader.releaseLock();
    }
  }
  close() {
    return (this.finished ??= this.stop());
  }
  private async stop() {
    this.ended.abort();
    if (this.child) {
      const timer = setTimeout(() => this.child?.kill('SIGKILL'), this.cfg.close);
      try {
        this.child.stdin?.end();
        await this.exiting;
      } finally {
        clearTimeout(timer);
      }
    } else if (this.scope) {
      try {
        const res = await fetch(this.cfg.url, {
          method: 'DELETE',
          headers: this.headers(),
          redirect: 'manual',
          signal: AbortSignal.timeout(this.cfg.close),
        });
        await res.body?.cancel();
      } catch {
        /* Shutdown cannot use remote text as a diagnostic. */
      }
    }
  }
}
