import { randomBytes, randomUUID, createHash, timingSafeEqual } from 'node:crypto';
import { arch, platform } from 'node:os';
import { setTimeout as wait } from 'node:timers/promises';
import type { IncomingMessage, ServerResponse } from 'node:http';
import { AuthorizationService, type AuthorizationSession } from './authorization.js';
import { EnvironmentCredentials } from './credentials.js';
import { protectAccess, AuthError, type AccountSource } from './deepseek-auth.js';
import {
  Platform,
  type Options,
  type Client,
  header,
  official,
  local,
  locale,
  loginOrigin,
  protocol,
  object,
} from './account-platform.js';
import { profile, balance, notice, notifications, type Profile } from './account-details.js';

const key = 'deepseek-account-platform/default',
  deviceKey = 'deepseek-account-platform/device';
const active = new Set(['initializing', 'waiting-browser', 'exchanging', 'committing']);
const random = () => randomBytes(32).toString('base64url');
const valid = (v: unknown): v is string => typeof v === 'string' && /^[\x21-\x7e]+$/.test(v);
const storage = () => new AuthError('storage');
type View = { id: string; phase: string; authorizeUrl?: string; expiresAt?: number; errorCode?: string };
type Snapshot = { token: string; value: Profile };
type Login = {
  client: Client;
  origin: string;
  source: 'desktop' | 'web';
  view: View;
  state: string;
  controller: AbortController;
  done: Promise<void>;
  worker?: Promise<void>;
  accept?: (code: string) => void;
  claimed: boolean;
  completion?: string;
  initial?: Snapshot;
};
type Change = 'snapshot' | 'identity' | 'credentials-changed' | 'session-expired';
function compare(a: string, b: string) {
  const x = Buffer.from(a),
    y = Buffer.from(b);
  return x.length === y.length && timingSafeEqual(x, y);
}
export const signOutReason = 'deepseek-account/signed-out';

export class DeepSeekAccount implements AccountSource {
  #platform: Platform;
  #embedded?: string;
  #store: EnvironmentCredentials;
  #service: AuthorizationService;
  #own: boolean;
  #login?: Login;
  #serial: Promise<unknown> = Promise.resolve();
  #closing = new AbortController();
  #details = new AbortController();
  #revoked = new AbortController();
  #background = new Set<Promise<unknown>>();
  #reports = new Set<() => boolean>();
  #listeners = new Set<(kind: Change) => void>();
  #detach: () => void;
  #unsubscribe: () => void;
  #cache?: Snapshot;
  #removing = false;
  private constructor(
    options: Options,
    store: EnvironmentCredentials,
    service: AuthorizationService,
    own: boolean
  ) {
    this.#embedded = options.embeddedPageDist;
    this.#platform = new Platform(options);
    this.#store = store;
    this.#service = service;
    this.#own = own;
    this.#detach = service.registerFlow({
      key,
      label: 'DeepSeek',
      methods: [{ id: 'browser', label: 'DeepSeek' }],
      run: (session) => {
        const login = this.#login;
        if (!login || login.worker || login.controller.signal.aborted) return Promise.reject(protocol());
        login.worker = this.#exchange(login, session);
        return login.worker;
      },
    });
    this.#unsubscribe = store.subscribe((k) => {
      if (k !== key) return;
      this.#cache = undefined;
      this.#details.abort();
      this.#details = new AbortController();
      this.#changed('credentials-changed');
    });
  }
  static async open(
    options: Options = {},
    host?: { store: EnvironmentCredentials; service: AuthorizationService }
  ) {
    const store = host?.store ?? new EnvironmentCredentials();
    const account = new DeepSeekAccount(options, store, host?.service ?? new AuthorizationService(store), !host);
    try {
      const current = await account.#grant();
      if (current && current.issuer !== account.#platform.platform) await store.deleteRecord(key);
      return account;
    } catch (e) {
      await account.close();
      throw e;
    }
  }
  async #grant() {
    const r = await this.#store.readRecord(key);
    if (!r) return;
    if (
      r.kind !== 'grant' ||
      !object(r.payload) ||
      r.payload.version !== 1 ||
      !valid(r.payload.token) ||
      typeof r.payload.issuer !== 'string'
    )
      throw storage();
    try {
      new URL(r.payload.issuer);
    } catch {
      throw storage();
    }
    return { token: r.payload.token, issuer: r.payload.issuer };
  }
  #exclusive<T>(task: () => Promise<T>): Promise<T> {
    const result = this.#serial.then(task, task);
    this.#serial = result.then(
      () => {},
      () => {}
    );
    return result;
  }
  #track(task: Promise<unknown>) {
    this.#background.add(task);
    const done = () => {
      this.#background.delete(task);
    };
    task.then(done, done);
  }
  #changed(kind: Change) {
    for (const notify of this.#listeners) notify(kind);
  }
  async getState() {
    const stored = await this.#grant(),
      view = this.#login?.view;
    return {
      status: stored ? 'credential-stored' : 'signed-out',
      attempt: !view || (!stored && view.phase === 'succeeded') ? null : { ...view },
      links: { usageUrl: this.#platform.platform + '/usage', topUpUrl: this.#platform.platform + '/top_up' },
    };
  }
  startSignIn(client: Client, callbackOrigin: string, source: 'web' | 'desktop') {
    return this.#exclusive(async () => {
      const origin = loginOrigin(callbackOrigin);
      if (this.#closing.signal.aborted || !['web', 'desktop'].includes(source)) throw protocol();
      const previous = this.#login;
      if (previous && active.has(previous.view.phase)) return this.getState();
      await previous?.done;
      const login: Login = {
        origin,
        source,
        client: { ...client },
        state: random(),
        controller: new AbortController(),
        view: { id: randomUUID(), phase: 'initializing' },
        done: Promise.resolve(),
        claimed: false,
      };
      this.#login = login;
      login.done = this.#authorize(login);
      this.#changed('snapshot');
      return this.getState();
    });
  }
  async #authorize(login: Login) {
    let phase = 'succeeded';
    try {
      const result = await this.#service.begin({
        key,
        signal: login.controller.signal,
        interaction: {
          notify: () => {},
          prompt: async () => {
            throw protocol();
          },
        },
      });
      if (result.status !== 'authorized') phase = 'cancelled';
    } catch (e) {
      login.view.errorCode = e instanceof AuthError ? e.code : 'protocol';
      phase = login.view.errorCode === 'expired' ? 'expired' : 'failed';
    }
    await login.worker?.catch(() => {});
    if (phase !== 'succeeded') {
      delete login.completion;
      delete login.initial;
    }
    login.state = '';
    this.#phase(login, phase);
  }
  #phase(login: Login, phase: string, authorizeUrl?: string) {
    delete login.view.authorizeUrl;
    login.view.phase = phase;
    if (authorizeUrl) login.view.authorizeUrl = authorizeUrl;
    this.#changed('snapshot');
  }
  async #cancel(id?: string) {
    const login = this.#login;
    if (!login || (id !== undefined && login.view.id !== id)) return;
    if (login.view.phase !== 'committing') login.controller.abort();
    await login.done;
  }
  cancelSignIn(id: string) {
    return this.#exclusive(async () => {
      await this.#cancel(id);
      return this.getState();
    });
  }
  async #exchange(a: Login, session: AuthorizationSession) {
    const verifier = random();
    const redirect_uri = a.origin + '/oauth/callback';
    const start = Date.now();
    const timeout = new AbortController();
    const signal = AbortSignal.any([session.signal, timeout.signal]);
    let timer = setTimeout(() => timeout.abort(), this.#platform.attemptMs);
    let authorization: string | undefined;
    try {
      const init = await this.#platform.request(signal, a.client, 'POST', '/auth-api/v0/dsh/auth_init', undefined, {
        code_challenge: createHash('sha256').update(verifier).digest('base64url'),
        code_challenge_method: 'S256',
        state: a.state,
        redirect_uri,
        locale: locale(a.client),
        login_source: a.source,
      });
      if (
        !object(init) ||
        typeof init.authorize_url !== 'string' ||
        typeof init.authorize_id !== 'string' ||
        !init.authorize_id ||
        typeof init.expires_in !== 'number' ||
        !(init.expires_in > 0)
      )
        throw protocol();
      const browser = this.#platform.browser(init.authorize_url, '/dsh/authorize');
      authorization = init.authorize_id;
      signal.throwIfAborted();
      a.view.expiresAt = Math.min(start + this.#platform.attemptMs, Date.now() + 1000 * init.expires_in);
      clearTimeout(timer);
      const remaining = a.view.expiresAt - Date.now();
      if (remaining <= 0) {
        timeout.abort();
        signal.throwIfAborted();
      }
      timer = setTimeout(() => timeout.abort(), remaining);
      this.#phase(a, 'waiting-browser', browser);
      const code = await new Promise<string>((resolve, reject) => {
        const stop = () => reject(protocol());
        signal.addEventListener('abort', stop, { once: true });
        a.accept = (v) => {
          signal.removeEventListener('abort', stop);
          resolve(v);
        };
      });
      signal.throwIfAborted();
      this.#phase(a, 'exchanging');
      const device = await this.#store.modifyRecord(deviceKey, async (current) =>
        current ? undefined : { kind: 'grant', payload: { id: randomUUID() } }
      );
      if (
        device?.kind !== 'grant' ||
        !object(device.payload) ||
        typeof device.payload.id !== 'string' ||
        !/^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/i.test(device.payload.id)
      )
        throw storage();
      const deviceID = device.payload.id;
      const result = await this.#platform.request(
        signal,
        a.client,
        'POST',
        '/auth-api/v0/dsh/auth_exchange',
        undefined,
        {
          code,
          code_verifier: verifier,
          redirect_uri,
          device_id: deviceID,
          device_model: platform() + '-' + arch(),
          os_version: platform(),
        }
      );
      if (!object(result) || !valid(result.token) || typeof result.authorized_url !== 'string') throw protocol();
      const completion = new URL(this.#platform.browser(result.authorized_url, '/dsh/authorized'));
      completion.searchParams.set('login_source', a.source);
      a.completion = completion.href;
      if (Date.now() >= a.view.expiresAt) timeout.abort();
      signal.throwIfAborted();
      if (result.user != null) {
        try {
          a.initial = { token: result.token, value: profile(result.user) };
        } catch {
          /* Optional preview. */
        }
      }
      this.#phase(a, 'committing');
      clearTimeout(timer);
      try {
        await session.commit({
          kind: 'grant',
          payload: { token: result.token, issuer: this.#platform.platform, version: 1 },
        });
      } catch {
        throw storage();
      }
    } catch (e) {
      if (timeout.signal.aborted) throw new AuthError('expired');
      throw e;
    } finally {
      delete a.accept;
      clearTimeout(timer);
      if (authorization && signal.aborted && !this.#closing.signal.aborted) {
        this.#track(
          this.#platform.request(
            this.#closing.signal,
            a.client,
            'POST',
            '/auth-api/v0/dsh/auth_cancel',
            undefined,
            { authorize_id: authorization, code_verifier: verifier }
          )
        );
      }
    }
  }
  async callback(req: IncomingMessage, res: ServerResponse): Promise<boolean> {
    const a = this.#login;
    if (!a || !active.has(a.view.phase)) return false;
    let u: URL;
    try {
      if (loginOrigin('http://' + req.headers.host) !== a.origin) return false;
      u = new URL(req.url ?? '/', a.origin);
    } catch {
      return false;
    }
    if (u.origin !== new URL(a.origin).origin || u.username || u.password || u.pathname !== '/oauth/callback')
      return false;
    res.setHeader('cache-control', 'no-store');
    const state = u.searchParams.getAll('state'),
      code = u.searchParams.getAll('code');
    if (
      req.method !== 'GET' ||
      state.length !== 1 ||
      code.length !== 1 ||
      !code[0] ||
      !compare(state[0], a.state)
    ) {
      res.writeHead(400).end();
      return true;
    }
    if (a.claimed || !a.accept || a.controller.signal.aborted || a.view.phase !== 'waiting-browser') {
      res.writeHead(410).end();
      return true;
    }
    a.claimed = true;
    a.accept(code[0]);
    await a.done;
    const phase: string = a.view.phase;
    if (phase === 'succeeded' && a.completion) res.writeHead(302, { location: a.completion }).end();
    else if (phase === 'failed' && a.source === 'web') {
      const nonce = random();
      const message =
        locale(a.client) === 'zh_CN'
          ? '登录失败，请关闭此标签页并在原页面重试。'
          : 'Sign-in failed. Close this tab and try again.';
      res
        .writeHead(200, {
          'content-type': 'text/html; charset=utf-8',
          'referrer-policy': 'no-referrer',
          'content-security-policy': "default-src 'none'; script-src 'nonce-" + nonce + "'; frame-ancestors 'none'",
        })
        .end(
          '<!doctype html><meta charset=utf-8><p>' +
            message +
            '</p><script nonce="' +
            nonce +
            '">window.close()</script>'
        );
    } else res.writeHead(204).end();
    return true;
  }

  async #capture() {
    const signal = this.#details.signal;
    if (this.#closing.signal.aborted || this.#removing) return;
    const g = await this.#grant();
    if (!g || signal.aborted || this.#removing || this.#closing.signal.aborted) return;
    if (g.issuer !== this.#platform.platform) throw protocol();
    return { ...g, signal };
  }
  async getPlatformSession() {
    const g = await this.#capture();
    if (!g || g.signal.aborted) return null;
    const uid = this.#cache?.token === g.token ? this.#cache.value.id || null : null;
    return Object.defineProperties(
      {},
      {
        origin: { value: this.#platform.platform },
        userId: { value: uid },
        embeddedPageDist: { value: this.#embedded },
        requestHeaders: { value: this.#platform.deployment() },
        apply: {
          value: (target: string, headers: Headers) => {
            let u;
            try {
              u = new URL(target);
            } catch {
              throw protocol();
            }
            if (
              g.signal.aborted ||
              u.origin !== this.#platform.platform ||
              u.username ||
              u.password ||
              !['http:', 'https:'].includes(u.protocol)
            )
              throw protocol();
            for (const [k, v] of Object.entries(this.#platform.deployment())) headers.set(k, v);
            headers.set(header, g.token);
          },
        },
      }
    ) as {
      origin: string;
      userId: string | null;
      embeddedPageDist?: string;
      requestHeaders: Record<string, string>;
      apply: (url: string, headers: Headers) => void;
    };
  }
  async getDeviceIdentity() {
    const [device, session] = await Promise.all([this.#store.readRecord(deviceKey), this.getPlatformSession()]);
    const id = device?.kind === 'grant' && object(device.payload) ? device.payload.id : null;
    const validID = typeof id === 'string' && /^[a-f0-9]{8}-(?:[a-f0-9]{4}-){3}[a-f0-9]{12}$/i.test(id);
    return Object.defineProperties(
      {},
      {
        deviceId: { value: validID ? id : undefined },
        userId: { value: session?.userId ?? undefined },
        osVersion: { value: platform() },
      }
    ) as { deviceId?: string; userId?: string; osVersion: string };
  }

  async resolveRequestCredential(url: string) {
    let u;
    try {
      u = new URL(url);
    } catch {
      return;
    }
    if (
      u.username ||
      u.password ||
      u.origin !== this.#platform.inference ||
      !['http:', 'https:'].includes(u.protocol)
    )
      return;
    const revoked = this.#revoked.signal;
    const g = await this.#capture();
    if (
      !g ||
      g.token.startsWith('dsh_mock_') ||
      (this.#platform.inference === official && local(new URL(g.issuer)))
    )
      return;
    return protectAccess({
      headers: { [header]: g.token },
      revoked,
      reject: async () => {
        try {
          await this.#remove(undefined, g);
        } catch {
          /* retain the original rejection */
        }
      },
    });
  }
  async #revoke(client: Client, token: string) {
    const signal = this.#closing.signal;
    for (let n = 0; n <= this.#platform.retries && !signal.aborted; n++) {
      if (n > 0) {
        try {
          await wait(this.#platform.delay * 2 ** (n - 1), undefined, { signal });
        } catch {
          return;
        }
      }
      try {
        await this.#platform.request(signal, client, 'POST', '/auth-api/v0/users/logout', token);
        return;
      } catch {
        /* The local record was already removed. */
      }
    }
  }
  #remove(client?: Client, target?: { signal: AbortSignal; token: string }) {
    return this.#exclusive(async () => {
      if (this.#closing.signal.aborted) throw protocol();
      if (target && target.signal.aborted) return this.getState();
      this.#removing = true;
      try {
        await this.#cancel();
        const g = await this.#grant();
        if (target && (target.signal.aborted || target.token !== g?.token)) return this.getState();
        if (g) {
          if (g.issuer !== this.#platform.platform) throw protocol();
          await this.#store.deleteRecord(key);
          if (client) this.#track(this.#revoke(client, g.token));
        }
        this.#login = undefined;
        const old = this.#revoked;
        this.#revoked = new AbortController();
        if (target) this.#changed('session-expired');
        old.abort(signOutReason);
        this.#changed('snapshot');
        return this.getState();
      } finally {
        this.#removing = false;
      }
    });
  }
  signOut(client: Client) {
    return this.#remove({ ...client });
  }
  async #read<T>(client: Client, path: string, parse: (v: unknown) => T, body?: unknown) {
    const g = await this.#capture();
    if (!g) return null;
    try {
      const payload = await this.#platform.request(
        g.signal,
        client,
        body === undefined ? 'GET' : 'POST',
        path,
        g.token,
        body
      );
      if (g.signal.aborted) return null;
      return parse(payload);
    } catch (e) {
      if (g.signal.aborted) return null;
      if (e instanceof AuthError && e.code === 'unauthorized') {
        await this.#remove(undefined, g);
        return null;
      }
      throw e;
    }
  }
  async getProfile(client: Client) {
    const g = await this.#capture();
    if (!g) return null;
    let value: Profile | null;
    if (this.#login?.initial?.token === g.token) {
      value = this.#login.initial.value;
      delete this.#login.initial;
    } else {
      try {
        value = await this.#read(client, '/auth-api/v0/users/current', profile);
      } catch {
        if (g.signal.aborted) return null;
        if (this.#cache?.token !== g.token) return { status: 'failed' as const };
        value = this.#cache.value;
      }
    }
    if (g.signal.aborted || !value) return null;
    const old = this.#cache?.value.id || null;
    this.#cache = { token: g.token, value };
    if (old !== (value.id || null)) this.#changed('identity');
    return { status: 'ready' as const, value: { ...value } };
  }
  async getBalance(client: Client) {
    try {
      return await this.#read(client, '/api/v0/users/get_user_summary', balance);
    } catch {
      return { status: 'failed' as const };
    }
  }
  getNotifications(client: Client) {
    return this.#read(client, '/api/v0/users/notifications/list', notifications);
  }
  getNotificationContent(id: string, client: Client) {
    return this.#read(client, '/api/v0/users/notifications/content?id=' + encodeURIComponent(id), (raw) => {
      const n = notice(raw);
      if (n.id !== id) throw protocol();
      return n;
    });
  }
  async reportNotificationEvent(id: string, event: 'displayed' | 'cta_clicked' | 'dismissed', client: Client) {
    if (!['displayed', 'cta_clicked', 'dismissed'].includes(event)) throw protocol();
    return !!(await this.#read(
      client,
      '/api/v0/users/notifications/events',
      (v) => {
        if (!object(v) || typeof v.acked !== 'boolean') throw protocol();
        return true;
      },
      { notification_id: id, type: event }
    ));
  }
  bindTask(parent: AbortSignal) {
    const signal = AbortSignal.any([parent, this.#revoked.signal]);
    const detach = this.registerRunningTaskReport(() => !signal.aborted);
    return { signal, detach };
  }
  registerRunningTaskReport(report: () => boolean) {
    if (!this.#closing.signal.aborted) this.#reports.add(report);
    return () => {
      this.#reports.delete(report);
    };
  }
  hasRunningAccountTasks() {
    return [...this.#reports].some((fn) => fn());
  }
  async *watchExpiry(abort: AbortSignal) {
    const signal = AbortSignal.any([abort, this.#closing.signal]);
    let count = 0,
      resolve: (() => void) | undefined;
    const wake = () => resolve?.();
    const listener = (kind: Change) => {
      if (kind === 'session-expired') {
        count++;
        wake();
      }
    };
    signal.addEventListener('abort', wake, { once: true });
    this.#listeners.add(listener);
    try {
      while (!signal.aborted) {
        if (count) {
          count--;
          yield 'session-expired' as const;
        } else
          await new Promise<void>((ok) => {
            resolve = ok;
          });
      }
    } finally {
      this.#listeners.delete(listener);
      signal.removeEventListener('abort', wake);
    }
  }
  watchState(signal: AbortSignal) {
    return this.watch(signal);
  }
  async *watch(abort: AbortSignal, identity = false) {
    const signal = AbortSignal.any([abort, this.#closing.signal]);
    let pending: 'snapshot' | 'credentials-changed' | undefined = 'snapshot',
      resolve: (() => void) | undefined;
    const wake = () => resolve?.();
    const listener = (kind: Change) => {
      if (kind === 'session-expired' || (kind === 'identity' && !identity)) return;
      if (kind === 'credentials-changed') pending = kind;
      else pending ??= 'snapshot';
      wake();
    };
    signal.addEventListener('abort', wake, { once: true });
    this.#listeners.add(listener);
    try {
      while (!signal.aborted) {
        if (!pending) {
          await new Promise<void>((ok) => {
            resolve = ok;
          });
          continue;
        }
        const type: 'snapshot' | 'credentials-changed' = pending;
        pending = undefined;
        const epoch = this.#details.signal;
        const state = await this.getState();
        if (!signal.aborted && !epoch.aborted) yield { type, state };
      }
    } finally {
      this.#listeners.delete(listener);
      signal.removeEventListener('abort', wake);
    }
  }
  close() {
    return this.#exclusive(async () => {
      if (this.#closing.signal.aborted) return;
      this.#closing.abort();
      this.#revoked.abort();
      await this.#cancel();
      this.#detach();
      this.#unsubscribe();
      this.#details.abort();
      this.#cache = undefined;
      this.#login = undefined;
      this.#listeners.clear();
      this.#reports.clear();
      await Promise.allSettled(this.#background);
      if (this.#own) await this.#store.close();
    });
  }
}
