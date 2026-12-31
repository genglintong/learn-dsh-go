import { randomUUID } from 'node:crypto';
import { isAbsolute, resolve } from 'node:path';
import { realpath } from 'node:fs/promises';
import { createInterface } from 'node:readline';
import type { App } from './app.js';
import type { Model } from './runtime.js';
import { activateACP } from './sdk.js';
import type { SDKRuntimeConfig } from './sdk-model-catalog.js';
import { object, type Fields } from './sdk-timeline.js';
import { nativeHeaders, resolveNativeSessionStorage, type NativeHeader } from './sdk-native-timeline.js';
import { ProtocolError, content, servers, string, invalid } from './acp-input.js';

export type Activation = {
  id: string;
  cwd: string;
  resume: boolean;
  servers: ReturnType<typeof servers>;
  notify(update: Fields): Promise<void>;
  permission(callID: string, signal: AbortSignal): Promise<string>;
};
export type Agent = {
  options(): Promise<Fields[]>;
  select(key: string, value: string): Promise<void>;
  prompt(input: Fields[], signal: AbortSignal): Promise<string>;
  close(): Promise<void>;
};
type Live = { agent: Agent; pending?: { request: unknown; controller: AbortController; done: Promise<void> } };
type Position = Pick<NativeHeader, 'id' | 'createdAt'>;
const compare = (a: Position, b: Position) => b.createdAt - a.createdAt || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0);
const cursor = (h: Position) => Buffer.from(JSON.stringify([h.createdAt, h.id])).toString('base64url');
function position(value: unknown): Position {
  const token = string(value);
  try {
    const parts = JSON.parse(Buffer.from(token, 'base64url').toString());
    if (
      Array.isArray(parts) &&
      parts.length === 2 &&
      Number.isSafeInteger(parts[0]) &&
      parts[0] >= 0 &&
      typeof parts[1] === 'string' &&
      parts[1]
    ) {
      const key = { createdAt: parts[0], id: parts[1] };
      if (cursor(key) === token) return key;
    }
  } catch {
    /* unknown cursor */
  }
  invalid('session/list cursor is invalid');
}
function directory(v: unknown) {
  const name = string(v);
  if (!isAbsolute(name)) invalid('cwd must be an absolute path: ' + name);
  return name;
}
async function same(a: string, b: string) {
  try {
    const [left, right] = await Promise.all([realpath(a), realpath(b)]);
    return left === right;
  } catch {
    return resolve(a) === resolve(b);
  }
}
function write(frame: Fields): Promise<void> {
  return new Promise((resolve, reject) =>
    process.stdout.write(JSON.stringify({ jsonrpc: '2.0', ...frame }) + '\n', (e) => (e ? reject(e) : resolve()))
  );
}

export async function serveACP(create: (model: Model) => App, store: string, config: SDKRuntimeConfig) {
  const settings = config.acp!;
  if (settings.provider === 'deepseek-official')
    settings.images =
      config.deepSeek.options.models.find((m) => m.id === settings.model)?.inputModalities.includes('image') === true;
  const storage = resolveNativeSessionStorage(config.sessions);
  const live = new Map<string, Live>();
  const decisions = new Map<string, (outcome: string) => void>();
  let images = false;
  async function permission(sessionId: string, toolCallId: string, signal: AbortSignal) {
    if (signal.aborted) return 'cancelled';
    const id = randomUUID();
    let settle!: (outcome: string) => void;
    const decision = new Promise<string>((r) => {
      settle = r;
    });
    const abort = () => settle('cancelled');
    signal.addEventListener('abort', abort, { once: true });
    decisions.set(id, settle);
    try {
      await write({
        id,
        method: 'session/request_permission',
        params: {
          sessionId,
          toolCall: { toolCallId },
          options: [
            { optionId: 'allow-once', name: 'Allow once', kind: 'allow_once' },
            { optionId: 'reject-once', name: 'Reject', kind: 'reject_once' },
          ],
        },
      });
      return await decision;
    } finally {
      signal.removeEventListener('abort', abort);
      decisions.delete(id);
    }
  }
  async function list(p: Fields) {
    const cwd = p.cwd == null ? undefined : directory(p.cwd);
    const after = p.cursor == null ? undefined : position(p.cursor);
    const sessions: Fields[] = [];
    let last: NativeHeader | undefined;
    for (const h of (await nativeHeaders(storage)).sort(compare)) {
      if (
        !isAbsolute(h.cwd) ||
        h.origin === 'subagent' ||
        live.has(h.id) ||
        (cwd && !(await same(cwd, h.cwd))) ||
        (after && compare(h, after) <= 0)
      )
        continue;
      if (sessions.length === settings.sessionListPageSize) return { sessions, nextCursor: cursor(last!) };
      sessions.push({ sessionId: h.id, cwd: h.cwd });
      last = h;
    }
    return { sessions };
  }
  async function open(p: Fields, resume: boolean) {
    const fleet = resume ? (p.mcpServers ?? []) : p.mcpServers;
    if (!Array.isArray(fleet)) invalid();
    const path = directory(p.cwd);
    if (p.additionalDirectories != null) {
      if (!Array.isArray(p.additionalDirectories)) invalid();
      if (p.additionalDirectories.length) invalid('additionalDirectories is not supported');
    }
    const id = resume ? string(p.sessionId) : randomUUID();
    if (resume) {
      if (live.has(id)) invalid('session is already active: ' + id);
      const h = (await nativeHeaders(storage)).find((h) => h.id === id && h.origin !== 'subagent');
      if (!h) invalid('session is not resumable: ' + id);
      if (!(await same(h.cwd, path))) invalid('session cwd does not match: ' + path);
    }
    const cwd = await realpath(path).catch(() => resolve(path));
    const agent = await activateACP(create, store, config, {
      id,
      cwd,
      resume,
      servers: servers(fleet, cwd),
      notify: (update) => write({ method: 'session/update', params: { sessionId: id, update } }),
      permission: (call, signal) => permission(id, call, signal),
    });
    try {
      const configOptions = await agent.options();
      live.set(id, { agent });
      return resume ? { configOptions } : { sessionId: id, configOptions };
    } catch (e) {
      await agent.close();
      throw e;
    }
  }
  async function close(r: Live) {
    r.pending?.controller.abort();
    await r.pending?.done;
    await r.agent.close();
  }
  function failure(id: unknown, e: unknown) {
    const { code, message } = e instanceof ProtocolError ? e : new ProtocolError(-32603, 'Internal error');
    return write({ id, error: { code, message } });
  }
  async function dispatch(id: unknown, method: string, p: Fields): Promise<Fields | undefined> {
    switch (method) {
      case 'initialize':
        if (!Number.isInteger(p.protocolVersion) || Number(p.protocolVersion) < 0) invalid();
        images = settings.images;
        return {
          protocolVersion: 1,
          agentInfo: { name: 'deepseek-harness-acp', version: '0.0.1' },
          authMethods: [],
          agentCapabilities: {
            mcpCapabilities: { http: true },
            promptCapabilities: { image: images, audio: false, embeddedContext: false },
            sessionCapabilities: { close: {}, list: {}, resume: {} },
          },
        };
      case 'authenticate':
        string(p.methodId);
        return {};
      case 'session/list':
        return list(p);
      case 'session/new':
      case 'session/resume':
        return open(p, method === 'session/resume');
      case 'session/close':
      case 'session/set_config_option':
      case 'session/prompt': {
        const key = string(p.sessionId),
          r = live.get(key);
        if (!r) invalid('unknown session: ' + key);
        if (method === 'session/close') {
          try {
            await close(r);
          } finally {
            live.delete(key);
          }
          return {};
        }
        if (method === 'session/set_config_option') {
          const name = string(p.configId);
          if (typeof p.value !== 'string') invalid(name + ' requires a select value');
          await r.agent.select(name, p.value);
          return { configOptions: await r.agent.options() };
        }
        if (r.pending) invalid('a prompt is already in flight for this session');
        const input = content(p.prompt, images);
        const controller = new AbortController();
        const done = r.agent
          .prompt(input, controller.signal)
          .then(
            (stopReason) => write({ id, result: { stopReason: controller.signal.aborted ? 'cancelled' : stopReason } }),
            (e) => (controller.signal.aborted ? write({ id, result: { stopReason: 'cancelled' } }) : failure(id, e))
          )
          .finally(() => {
            r.pending = undefined;
          });
        r.pending = { controller, done, request: id };
        return;
      }
      default:
        throw new ProtocolError(-32601, '"Method not found": ' + method);
    }
  }
  const reader = createInterface({ input: process.stdin, crlfDelay: Infinity });
  try {
    for await (const line of reader) {
      let frame: unknown;
      try {
        frame = JSON.parse(line);
      } catch {
        continue;
      }
      if (!object(frame)) continue;
      const { id, method, params, result } = frame;
      if (typeof method !== 'string') {
        if (typeof id === 'string') {
          const out = object(result) && object(result.outcome) ? result.outcome : undefined;
          decisions.get(id)?.(
            out?.outcome === 'cancelled'
              ? 'cancelled'
              : out?.outcome === 'selected' && out.optionId === 'allow-once'
                ? 'allowed-once'
                : 'rejected'
          );
        }
        continue;
      }
      const p = object(params) ? params : {};
      if (id == null) {
        if (method === 'session/cancel' && typeof p.sessionId === 'string')
          live.get(p.sessionId)?.pending?.controller.abort();
        if (method === '$/cancel_request' || method === '$/cancelRequest')
          for (const r of live.values())
            if (r.pending && r.pending.request === p.requestId) r.pending.controller.abort();
        continue;
      }
      try {
        const reply = await dispatch(id, method, p);
        if (reply !== undefined) await write({ id, result: reply });
      } catch (e) {
        await failure(id, e);
      }
    }
  } finally {
    for (const r of live.values()) r.pending?.controller.abort();
    await Promise.allSettled([...live.values()].map(close));
  }
}
