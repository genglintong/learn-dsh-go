import { defaultReference, isCredentialRefName, normalizeApiKey, type Resolver } from './credentials.js';
export class AuthError extends Error {
  constructor(readonly code: string) {
    super(code);
  }
}
// Callers can read headers for a single request. Accidental logging and
// serialization must not include them, even for an environment deployment.
export function protectAccess<T extends { headers: Readonly<Record<string, string>> }>(value: T): T {
  return Object.defineProperties(value, {
    headers: { enumerable: false, writable: false, value: Object.freeze(value.headers) },
    toJSON: { value: () => ({}) },
    [Symbol.for('nodejs.util.inspect.custom')]: { value: () => '[authorization]' },
  });
}

type Kind = 'account' | 'api-key';
type Header = 'authorization' | 'x-api-key';
export type Connection = { baseURL: string; reference?: string };
type Deployment = { route: string; connection: () => Connection };
export type AuthRequest = {
  consumer: string;
  route?: string;
  accepts: readonly Kind[];
  billing?: Kind | 'auto';
  apiKeyHeaders?: readonly Header[];
  destination: { url: string } | { path: string };
  connections?: Partial<Record<Kind, Connection>>;
};
type AccountAccess = {
  headers: Readonly<Record<string, string>>;
  revoked: AbortSignal;
  reject: () => Promise<void>;
};
export type AccountSource = { resolveRequestCredential: (url: string) => Promise<AccountAccess | undefined> };
export type Authorization = {
  kind: Kind;
  endpoint: string;
  reference?: string;
  headers: Readonly<Record<string, string>>;
  revoked?: AbortSignal;
  reject?: () => Promise<void>;
};
type Candidate =
  | {
      kind: Kind;
      endpoint: string;
      reference?: string;
      configured: () => Promise<boolean>;
      resolve: (signal?: AbortSignal) => Promise<Authorization | undefined>;
    }
  | { kind: Kind; unresolved: 'connection' | 'deployment' };
function checkedURL(value: string) {
  const url = new URL(value);
  if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password)
    throw new AuthError('UNRESOLVED_CONNECTION');
  return url;
}
export class DeepSeekAuth {
  #connections = new Map<Kind, Deployment>();
  constructor(
    private credentials: Resolver,
    private account?: AccountSource,
    private environment = (name: string) => process.env[name]
  ) {}
  connect(kind: Kind, route: string, connection: () => Connection) {
    if (this.#connections.has(kind)) throw new AuthError('DUPLICATE_CONNECTION');
    const slot = { route, connection };
    this.#connections.set(kind, slot);
    return () => {
      if (this.#connections.get(kind) === slot) this.#connections.delete(kind);
    };
  }
  routeKind(route?: string) {
    for (const [kind, d] of this.#connections) if (d.route === route) return kind;
  }
  private order(q: AuthRequest): Kind[] {
    if (q.billing && q.billing !== 'auto') return [q.billing];
    switch (this.routeKind(q.route)) {
      case 'api-key':
        return ['api-key'];
      case 'account':
        return ['account', 'api-key'];
      default:
        return ['api-key', 'account'];
    }
  }
  candidates(q: AuthRequest): Candidate[] {
    const choices: Candidate[] = [];
    for (const kind of this.order(q)) {
      if (!q.accepts.includes(kind)) continue;
      let connection: Connection | undefined;
      try {
        connection = q.connections?.[kind] ?? this.#connections.get(kind)?.connection();
      } catch {
        choices.push({ kind, unresolved: 'connection' });
        continue;
      }
      if (!connection) {
        const baseURL = (kind === 'account' && this.environment('DEEPSEEK_BASE_URL')) || 'https://api.deepseek.com';
        try {
          checkedURL(baseURL);
        } catch {
          choices.push({ kind, unresolved: 'deployment' });
          continue;
        }
        connection = { baseURL };
      }
      let endpoint: string;
      try {
        const origin = checkedURL(connection.baseURL).origin;
        if ('path' in q.destination) {
          if (!q.destination.path.startsWith('/')) continue;
          endpoint = origin + q.destination.path;
        } else endpoint = q.destination.url;
        if (checkedURL(endpoint).origin !== origin) continue;
      } catch {
        choices.push({ kind, unresolved: 'connection' });
        continue;
      }
      if (kind === 'account') {
        const lookup = () => this.account?.resolveRequestCredential(endpoint);
        choices.push({
          kind,
          endpoint,
          configured: async () => !!(await lookup()),
          resolve: async (signal) => {
            signal?.throwIfAborted();
            const access = await lookup();
            if (!access) return;
            return protectAccess({
              kind,
              endpoint,
              headers: { ...access.headers },
              revoked: access.revoked,
              reject: () => access.reject(),
            });
          },
        });
        continue;
      }
      const reference = connection.reference ?? defaultReference;
      if (!isCredentialRefName(reference)) {
        choices.push({ kind, unresolved: 'connection' });
        continue;
      }
      choices.push({
        kind,
        endpoint,
        reference,
        configured: async () => (await this.credentials.describe(reference)).configured,
        resolve: async (signal) => {
          signal?.throwIfAborted();
          const current = await this.credentials.resolve(reference);
          if (current === undefined) return;
          const value = normalizeApiKey(current.value);
          if (!value) throw new AuthError('INVALID_CREDENTIAL');
          const headers: Record<string, string> = {};
          for (const name of q.apiKeyHeaders ?? ['authorization'])
            headers[name] = name === 'authorization' ? 'Bearer ' + value : value;
          return protectAccess({ kind, endpoint, headers, reference });
        },
      });
    }
    return choices;
  }
  async authorize(request: AuthRequest, signal?: AbortSignal) {
    for (const option of this.candidates(request)) {
      if ('unresolved' in option) throw new AuthError('UNRESOLVED_CONNECTION');
      const auth = await option.resolve(signal);
      if (auth) return auth;
    }
  }
}
