import { request as plain, type IncomingMessage } from 'node:http';
import { request as secure } from 'node:https';
import { setTimeout as delay } from 'node:timers/promises';
import type { WebConfig } from './web-config.js';
export class WebError extends Error {
  constructor(
    readonly code: string,
    message: string
  ) {
    super(message);
    this.name = 'WebError';
  }
}
export interface Page {
  url: string;
  statusCode: number;
  html: boolean;
  truncated: boolean;
  body: string;
}
const invalid = () => new WebError('WEB_INVALID_URL', 'invalid URL');
export function parseURL(input: string) {
  if (input.length > 2048) throw new WebError('WEB_INVALID_URL', 'URL exceeds the maximum length of 2048');
  let u: URL;
  try {
    u = new URL(input);
  } catch {
    throw invalid();
  }
  if (!['https:', 'http:'].includes(u.protocol))
    throw new WebError(
      'WEB_INVALID_URL',
      'unsupported URL scheme "' + u.protocol + '" (only http and https are allowed)'
    );
  if (u.username || u.password) throw new WebError('WEB_BLOCKED_URL', 'credentials in URLs are not allowed');
  return u;
}
function allowURL(u: URL, api: boolean) {
  const key = api ? 'DSH_WEB_API_ORIGINS' : 'DSH_WEB_ALLOWED_ORIGINS';
  const allowed = (process.env[key] || '').split(',').some((raw) => {
    try {
      const a = parseURL(raw);
      return a.origin === u.origin && a.pathname === '/' && !a.search && !a.hash;
    } catch {
      return false;
    }
  });
  if (
    !allowed ||
    (api &&
      ((u.protocol !== 'https:' && !/^127(?:\.\d+){3}$/.test(u.hostname) && u.hostname !== '[::1]') ||
        u.search ||
        u.hash))
  )
    throw new WebError(
      'WEB_BLOCKED_URL',
      api ? 'the host has not allowed this provider origin' : 'the host has not allowed this web origin'
    );
}
function send(
  u: URL,
  headers: Record<string, string>,
  signal: AbortSignal,
  body?: string
): Promise<IncomingMessage> {
  return new Promise((resolve, reject) => {
    const req = (u.protocol === 'https:' ? secure : plain)(
      u,
      { headers, method: body === undefined ? 'GET' : 'POST', signal, maxHeaderSize: 65536, agent: false },
      resolve
    );
    req.once('error', reject);
    req.end(body);
  });
}
async function capped(response: IncomingMessage, limit: number) {
  const chunks: Buffer[] = [];
  let size = 0,
    truncated = false;
  for await (const chunk of response) {
    const data = Buffer.from(chunk),
      left = limit - size;
    chunks.push(data.subarray(0, left));
    size += Math.min(left, data.length);
    if (data.length > left) {
      truncated = true;
      break;
    }
  }
  return { data: Buffer.concat(chunks, size), truncated };
}
const network: Record<string, [string, string]> = {
  ECONNREFUSED: ['CONNECTION_REFUSED', 'the server refused the connection'],
  ECONNRESET: ['CONNECTION_INTERRUPTED', 'the connection was interrupted'],
  ETIMEDOUT: ['CONNECTION_TIMEOUT', 'the connection timed out'],
  ENOTFOUND: ['DNS_FAILED', 'hostname lookup failed'],
  EAI_AGAIN: ['DNS_FAILED', 'hostname lookup failed'],
  ENETUNREACH: ['NETWORK_UNREACHABLE', 'the network is unreachable'],
  EHOSTUNREACH: ['NETWORK_UNREACHABLE', 'the network is unreachable'],
};
function networkError(error: unknown) {
  const code = (error as NodeJS.ErrnoException)?.code || '';
  const kind =
    network[code] ??
    (/CERT|SELF_SIGNED/.test(code)
      ? ['CERTIFICATE_INVALID', 'invalid certificate']
      : ['NETWORK_ERROR', 'the network request failed']);
  return new WebError('WEB_FETCH_' + kind[0], 'web fetch failed: ' + kind[1]);
}
const typeError = (what: string, raw: string) => {
  const safe = /^[a-zA-Z0-9_.:/+ -]{1,90}$/.test(raw) ? raw : 'unknown';
  return new WebError('WEB_UNSUPPORTED_CONTENT_TYPE', 'unsupported ' + what + ' "' + safe + '"');
};
export function clip(s: string, n: number): string {
  if (s.length <= n) return s;
  return s.slice(0, Math.max(0, n - (/[\uD800-\uDBFF]/.test(s.charAt(n - 1)) ? 1 : 0)));
}
async function read(config: WebConfig, response: IncomingMessage, url: string): Promise<Page> {
  const statusCode = response.statusCode!;
  if (statusCode < 200 || statusCode >= 300)
    return { url, statusCode, html: false, truncated: false, body: '[HTTP error body omitted.]' };
  const type = response.headers['content-type'] || '';
  const mime = type.split(';')[0].trim().toLowerCase();
  const html = mime === 'text/html' || mime === 'application/xhtml+xml';
  if (
    !html &&
    !mime.startsWith('text/') &&
    !['application/json', 'application/xml'].includes(mime) &&
    !/\+(json|xml)$/.test(mime)
  )
    throw typeError('content type', mime);
  const label = /;\s*charset\s*=\s*"?([^";]+)/i.exec(type)?.[1].trim().toLowerCase() || 'utf-8';
  let decoder: TextDecoder;
  try {
    decoder = new TextDecoder(label);
  } catch {
    if (
      !label.split(/[\s,]+/).some((s) => {
        try {
          return new TextDecoder(s).encoding === 'utf-8';
        } catch {
          return false;
        }
      })
    )
      throw typeError('charset', label);
    decoder = new TextDecoder('utf-8', { fatal: true });
  }
  if (Number(response.headers['content-length']) > config.maxResponseBytes)
    throw new WebError(
      'WEB_FETCH_TOO_LARGE',
      'response exceeds the maximum of ' + config.maxResponseBytes + ' bytes'
    );
  const { data, truncated } = await capped(response, config.maxResponseBytes);
  let raw: string;
  try {
    raw = decoder.decode(data, { stream: decoder.fatal && truncated });
  } catch {
    throw new WebError(
      'WEB_UNSUPPORTED_CONTENT_TYPE',
      'response body is not valid UTF-8 for the malformed charset declaration'
    );
  }
  const body = clip(raw, config.maxBodyChars);
  return { url, statusCode, html, truncated: truncated || raw !== body, body };
}
export async function get(config: WebConfig, input: string, signal: AbortSignal) {
  let target = parseURL(input);
  const controller = new AbortController(),
    live = AbortSignal.any([controller.signal, signal]);
  const timer = setTimeout(() => controller.abort(), config.timeoutMs);
  try {
    for (let count = 0; ; count++) {
      allowURL(target, false);
      const response = await send(
        target,
        {
          'user-agent': config.userAgent,
          accept: 'text/html,application/xhtml+xml,text/*;q=0.9,application/json;q=0.8',
        },
        live
      );
      try {
        const status = response.statusCode!;
        if (![301, 302, 303, 307, 308].includes(status)) return await read(config, response, target.href);
        if (count >= config.maxRedirects)
          throw new WebError(
            'WEB_REDIRECT_BLOCKED',
            'exceeded the maximum of ' + config.maxRedirects + ' redirects'
          );
        const location = response.headers.location;
        if (!location)
          throw new WebError(
            'WEB_PROVIDER_ERROR',
            'redirect response (HTTP ' + status + ') without a Location header'
          );
        let next: URL;
        try {
          next = new URL(location, target);
        } catch {
          throw new WebError('WEB_REDIRECT_BLOCKED', 'invalid redirect target');
        }
        next = parseURL(next.href);
        if (next.origin !== target.origin)
          throw new WebError(
            'WEB_REDIRECT_BLOCKED',
            'cross-origin redirect to ' +
              next.origin +
              ' is not followed automatically; retry against that URL directly'
          );
        target = next;
      } finally {
        response.destroy();
      }
    }
  } catch (error) {
    if (signal.aborted) throw new WebError('WEB_ABORTED', 'web fetch aborted');
    if (live.aborted) throw new WebError('WEB_FETCH_TIMEOUT', 'web fetch timed out');
    if (error instanceof WebError) throw error;
    throw networkError(error);
  } finally {
    clearTimeout(timer);
  }
}

export const invalidBody = () => new WebError('WEB_PROVIDER_ERROR', 'DeepSeek returned an invalid response body');
export class ProviderClient {
  private readonly starts: number[] = [];
  constructor(private readonly config: WebConfig) {}
  private async reserve(signal: AbortSignal) {
    for (;;) {
      signal.throwIfAborted();
      const now = performance.now();
      while (this.starts.length && this.starts[0] < now - 1000) this.starts.shift();
      if (this.starts.length < this.config.searchRequestsPerSecond) {
        this.starts.push(now);
        return;
      }
      await delay(this.starts[0] + 1001 - now, undefined, { signal });
    }
  }
  async post(
    base: string,
    suffix: string,
    ref: string,
    body: object,
    signal: AbortSignal
  ): Promise<Record<string, unknown>> {
    const target = parseURL(base.replace(/\/+$/, '') + suffix);
    allowURL(target, true);
    if (ref !== 'DEEPSEEK_API_KEY' && !/^DSH_WEB_[A-Za-z0-9_]+_API_KEY$/.test(ref))
      throw new WebError('WEB_PROVIDER_MISCONFIGURED', 'invalid web credential reference');
    const value = process.env[ref];
    if (!value) throw new WebError('WEB_PROVIDER_CREDENTIAL_MISSING', 'no web provider credential is available');
    const headers: Record<string, string> = {
      'content-type': 'application/json',
      accept: 'application/json',
      authorization: 'Bearer ' + value,
    };
    if (suffix === '/messages') {
      headers['anthropic-version'] = this.config.apiVersion;
      headers['x-api-key'] = value;
    }
    try {
      if (suffix === '/search') await this.reserve(signal);
      const response = await send(target, headers, signal, JSON.stringify(body));
      try {
        const status = response.statusCode!;
        if (status < 200 || status >= 300)
          throw new WebError('WEB_PROVIDER_ERROR', 'DeepSeek API error (HTTP ' + status + ')');
        const { data, truncated } = await capped(response, 8 << 20);
        if (truncated) throw invalidBody();
        let decoded: unknown;
        try {
          decoded = JSON.parse(data.toString());
        } catch {
          throw invalidBody();
        }
        if (!decoded || typeof decoded !== 'object' || Array.isArray(decoded)) throw invalidBody();
        return decoded as Record<string, unknown>;
      } finally {
        response.destroy();
      }
    } catch (error) {
      if (signal.aborted) throw new WebError('WEB_ABORTED', 'web search aborted');
      if (error instanceof WebError) throw error;
      throw new WebError('WEB_PROVIDER_ERROR', 'DeepSeek web request failed');
    }
  }
}
