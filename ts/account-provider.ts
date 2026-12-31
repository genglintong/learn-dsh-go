import { providerOptions, publicRows } from './provider-options.js';

import { DeepSeekAccount } from './account.js';
import { AuthorizationService } from './authorization.js';
import { EnvironmentCredentials } from './credentials.js';
import { header, official, local } from './account-platform.js';
import { Failure, ProviderFailure } from './errors.js';
import {
  clientVersion,
  resolveAdapterOptions,
  resolveListedCatalog,
  parseOverrides,
  modelListingURL,
  ModelListingCache,
  type CatalogModel,
  type Catalog,
} from './discovery.js';
import type { ListingSettings } from './model-listing-cache.js';

export const member = 'deepseek-account';
export const signInRequired = 'ACCOUNT_SIGN_IN_REQUIRED';
export const usingMessages = (provider: unknown) => provider === 'deepseek-official' || provider === member;
const invalid = () => new Failure('invalid_config');
export function accountOptions(fields: Record<string, unknown>) {
  const { modelOverrides, ...common } = fields;
  if (modelOverrides === null) throw invalid();
  return { ...providerOptions(common, 100), modelOverrides: parseOverrides(modelOverrides ?? {}) };
}
export type AccountOptions = ReturnType<typeof accountOptions>;

function checked(raw: string) {
  let url;
  try {
    url = new URL(raw);
  } catch {
    throw invalid();
  }
  if (
    url.username ||
    url.password ||
    url.port === '0' ||
    /[?#\\\r\n\t]/.test(raw) ||
    (url.protocol !== 'https:' && !(url.protocol === 'http:' && local(url)))
  )
    throw invalid();
  return url.href.replace(/\/+$/, '');
}
export class AccountProvider {
  readonly #directory: ModelListingCache;
  readonly #settings: ListingSettings;
  readonly base: string;
  #store?: EnvironmentCredentials;
  constructor(
    private readonly service: DeepSeekAccount,
    base: string,
    readonly options: AccountOptions
  ) {
    this.base = checked(base);
    this.#settings = {
      url: modelListingURL(this.base),
      timeoutMs: options.modelsTimeoutMs,
      maxAgeMs: options.modelsMaxAgeMs,
    };
    this.#directory = new ModelListingCache({
      settings: () => this.#settings,
      credential: async (url) => (await service.resolveRequestCredential(url))?.headers,
    });
  }
  static async fromEnvironment(options: AccountOptions) {
    const base = checked(process.env.DSH_ACCOUNT_BASE_URL || official + '/anthropic');
    const origin = new URL(base).origin;
    const issuer = origin === official ? 'https://platform.deepseek.com' : origin;
    const token = process.env.DSH_ACCOUNT_ACCESS_TOKEN?.trim();
    if (token && !/^[\x21-\x7e]+$/.test(token)) throw invalid();
    const store = new EnvironmentCredentials(() => undefined);
    if (token)
      await store.modifyRecord('deepseek-account-platform/default', async () => ({
        kind: 'grant',
        payload: { version: 1, token, issuer },
      }));
    const host = await DeepSeekAccount.open(
      { platformOrigin: issuer, inferenceOrigin: origin, allowLoopbackHttp: true },
      { store, service: new AuthorizationService(store) }
    );
    const provider = new AccountProvider(host, base, options);
    provider.#store = store;
    return provider;
  }
  bindTask(parent: AbortSignal) {
    return this.service.bindTask(parent);
  }
  async catalog(signal?: AbortSignal) {
    const view = await this.#directory.view(this.#settings, signal);
    const catalog = resolveListedCatalog({
      listing: view.listing?.entries,
      supported: resolveAdapterOptions().models,
      overrides: this.options.modelOverrides,
      routeMaxTokens: this.options.maxTokens,
      clientVersion,
    });
    return { catalog, signed: view.authenticated };
  }
  async prepare(model: string, endpoint: string, signal?: AbortSignal) {
    const { catalog, signed } = await this.catalog(signal);
    if (!signed) throw new ProviderFailure(signInRequired, signInRequired);
    const refusal = catalog.refusals.get(model);
    if (refusal) throw new ProviderFailure(refusal, refusal);
    const access = await this.service.resolveRequestCredential(endpoint);
    if (!access || access.revoked.aborted || new URL(endpoint).origin !== new URL(this.base).origin)
      throw new ProviderFailure(signInRequired, signInRequired);
    return { access, value: access.headers[header], policy: selectedModel(catalog, model) };
  }
  async list(signal?: AbortSignal) {
    const { signed, catalog } = await this.catalog(signal);
    if (!signed) return [];
    return publicRows(member, catalog, this.options);
  }
  async close() {
    await this.#directory.dispose();
    if (this.#store) {
      await this.service.close();
      await this.#store.close();
    }
  }
}
export function selectedModel(catalog: Catalog, id: string): CatalogModel {
  return catalog.resolution.find((m) => m.id === id) ?? { id, name: id, inputModalities: ['text'] };
}
