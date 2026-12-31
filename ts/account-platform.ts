import { AuthError } from './deepseek-auth.js';
export const header = 'x-dsh-auth-token';
export const official = 'https://api.deepseek.com';
export type Client = { version: string; locale: string; timezoneOffsetSeconds: number };
export type Options = {
  embeddedPageDist?: string;
  platformOrigin?: string;
  harnessOrigin?: string;
  inferenceOrigin?: string;
  allowLoopbackHttp?: boolean;
  rewriteBrowserOrigin?: boolean;
  desktopPlatform?: 'win32' | 'darwin' | null;
  logoutMaxRetries?: number;
  logoutRetryDelayMs?: number;
  attemptTimeoutMs?: number;
  requestTimeoutMs?: number;
  balanceTimeoutMs?: number;
  requestHeaders?: Record<string, string>;
  accountRequestHeaders?: Record<string, string>;
};
export type Dict = Record<string, unknown>;
export const object = (v: unknown): v is Dict => v !== null && typeof v === 'object' && !Array.isArray(v);
export const protocol = () => new AuthError('protocol');
export function locale(client: Client) {
  return client.locale.toLowerCase().split(/[-_]/)[0] === 'zh' ? 'zh_CN' : 'en_US';
}
export function local(u: URL) {
  return ['localhost', '127.0.0.1', '[::1]'].includes(u.hostname);
}
function safeURL(raw: string) {
  let u;
  try {
    u = new URL(raw);
  } catch {
    throw protocol();
  }
  if (
    u.username ||
    u.password ||
    !['http:', 'https:'].includes(u.protocol) ||
    /[\\#\r\n\t]/.test(raw) ||
    u.port === '0'
  )
    throw protocol();
  return u;
}
function origin(raw: string, allow = false) {
  const u = safeURL(raw);
  if ((u.protocol !== 'https:' && !(allow && local(u))) || u.pathname !== '/' || raw.includes('?'))
    throw protocol();
  return u.origin;
}
export function loginOrigin(raw: string) {
  const m = /^http:\/\/(localhost|127\.0\.0\.1|\[::1\]):(\d+)\/?$/i.exec(raw);
  if (!m || +m[2] < 1 || +m[2] > 65535) throw protocol();
  return 'http://' + m[1].toLowerCase() + ':' + Number(m[2]);
}
function checked(values: Record<string, string> = {}) {
  const out = new Headers();
  for (const [k, v] of Object.entries(values)) {
    if (
      out.has(k) ||
      [
        'authorization',
        header,
        'host',
        'content-length',
        'transfer-encoding',
        'connection',
        'content-type',
      ].includes(k.toLowerCase())
    )
      throw protocol();
    try {
      out.set(k, v);
    } catch {
      throw protocol();
    }
  }
  return out;
}
function bounded(n: number, min: number, max: number) {
  if (!Number.isInteger(n) || n < min || n > max) throw protocol();
  return n;
}
function merge(base: string, override: string) {
  const parts = new Map<string, string>();
  for (const v of (base + ';' + override).split(';')) {
    const sep = v.indexOf('=');
    if (sep < 1) continue;
    parts.set(v.slice(0, sep).trim(), v.slice(sep + 1).trim());
  }
  return [...parts].map(([k, v]) => k + '=' + v).join('; ');
}
export class Platform {
  readonly platform: string;
  readonly harness: string;
  readonly inference: string;
  readonly attemptMs: number;
  readonly retries: number;
  readonly delay: number;
  #rewrite: boolean;
  #common: Headers;
  #details: Headers;
  #desktop: string;
  #timeout: number;
  #balance: number;
  constructor(options: Options) {
    const allow = options.allowLoopbackHttp;
    this.platform = origin(options.platformOrigin ?? 'https://platform.deepseek.com', allow);
    this.harness = origin(options.harnessOrigin ?? 'https://harness.deepseek.com', allow);
    this.inference = origin(options.inferenceOrigin ?? official, allow);
    this.#rewrite = options.rewriteBrowserOrigin ?? false;
    this.#desktop =
      options.desktopPlatform === 'darwin'
        ? 'desktop-mac'
        : options.desktopPlatform === 'win32'
          ? 'desktop-win'
          : 'web';
    this.attemptMs = bounded(options.attemptTimeoutMs ?? 600000, 1, 3600000);
    this.retries = bounded(options.logoutMaxRetries ?? 5, 0, 5);
    this.delay = bounded(options.logoutRetryDelayMs ?? 1000, 1, 60000);
    this.#timeout = bounded(options.requestTimeoutMs ?? 30000, 1, 120000);
    this.#balance = bounded(options.balanceTimeoutMs ?? 30000, 1, 120000);
    this.#common = checked(options.requestHeaders);
    this.#details = new Headers(this.#common);
    for (const [k, v] of checked(options.accountRequestHeaders)) {
      this.#details.set(k, k === 'cookie' ? merge(this.#common.get(k) ?? '', v) : v);
    }
  }
  deployment() {
    return Object.fromEntries(this.#details);
  }
  browser(raw: string, path: string) {
    const u = safeURL(raw);
    if (u.pathname !== path || (u.origin !== this.platform && !(this.#rewrite && u.protocol === 'https:')))
      throw protocol();
    return this.platform + u.pathname + u.search;
  }
  async request(
    signal: AbortSignal,
    c: Client,
    method: 'POST' | 'GET',
    path: string,
    token?: string,
    body?: unknown
  ): Promise<unknown> {
    if (!path.startsWith('/') || path.startsWith('//')) throw protocol();
    const headers = new Headers(token && path !== '/auth-api/v0/users/logout' ? this.#details : this.#common);
    const timeout = path === '/api/v0/users/get_user_summary' ? this.#balance : this.#timeout;
    const target = path.startsWith('/api/v0/users/notifications/') ? this.harness : this.platform;
    let response: Response;
    try {
      headers.set('x-client-locale', locale(c));
      headers.set('x-client-version', c.version);
      headers.set('x-client-timezone-offset', String(c.timezoneOffsetSeconds));
      headers.set('x-client-platform', this.#desktop);
      headers.set('x-client-bundle-id', '');
      if (token) headers.set(header, token);
      if (body !== undefined) headers.set('content-type', 'application/json');
      response = await fetch(target + path, {
        signal: AbortSignal.any([signal, AbortSignal.timeout(timeout)]),
        redirect: 'error',
        method,
        headers,
        body: JSON.stringify(body),
      });
    } catch {
      throw new AuthError('no-response');
    }
    if (!response.ok || !response.body) {
      await response.body?.cancel().catch(() => {});
      throw new AuthError(response.status === 401 && token ? 'unauthorized' : 'network');
    }
    const stream = response.body.getReader(),
      chunks: Uint8Array[] = [];
    let count = 0;
    try {
      for (;;) {
        const piece = await stream.read();
        if (piece.done) break;
        count += piece.value.byteLength;
        if (count > 65536) throw protocol();
        chunks.push(piece.value);
      }
      const raw: unknown = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(Buffer.concat(chunks)));
      if (!object(raw)) throw protocol();
      if (raw.code === 40003 && token) throw new AuthError('unauthorized');
      if (raw.code !== 0 || !object(raw.data) || raw.data.biz_code !== 0) throw protocol();
      return raw.data.biz_data;
    } catch (e) {
      if (e instanceof AuthError) throw e;
      throw protocol();
    } finally {
      await stream.cancel().catch(() => {});
      stream.releaseLock();
    }
  }
}
