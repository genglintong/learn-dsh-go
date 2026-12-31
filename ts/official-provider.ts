import { isDeepStrictEqual } from 'node:util';
import { Failure, ProviderFailure } from './errors.js';
import { defaultReference, modelRefAllowed, normalizeApiKey } from './credentials.js';
import {
  modelListingURL,
  ModelListingCache,
  clientVersion,
  resolveListedCatalog,
  resolveAdapterOptions,
  parseModels,
  type CatalogModel,
} from './discovery.js';
import type { ListingSettings } from './model-listing-cache.js';
import { providerOptions, publicRows } from './provider-options.js';

export const officialProvider = 'deepseek-official';
const api = 'https://api.deepseek.com';
const invalid = () => new Failure('invalid_config');
export function officialOptions(fields: Record<string, unknown> = {}) {
  const { models, ...protocol } = fields;
  const explicit = Object.hasOwn(fields, 'models');
  try {
    return {
      ...providerOptions(protocol),
      explicit,
      customWindow: Object.hasOwn(fields, 'defaultContextWindow'),
      models: explicit ? parseModels(models) : resolveAdapterOptions().models,
    };
  } catch {
    throw invalid();
  }
}
export type OfficialOptions = ReturnType<typeof officialOptions>;
export function followsPublicListing(base: string, models: CatalogModel[]) {
  return modelListingURL(base) === api + '/models' && isDeepStrictEqual(models, resolveAdapterOptions().models);
}
export class OfficialProvider {
  readonly #directory?: ModelListingCache;
  readonly #settings?: ListingSettings;
  readonly #signed: boolean;
  constructor(
    base: string,
    readonly options: OfficialOptions,
    key?: string
  ) {
    base ||= api + '/anthropic';
    if (/[?#\\]/.test(base) || !/^https?:\/\/[^@/?#\\]+(?:\/|$)/i.test(base)) throw invalid();
    this.#signed = !!key;
    if (!followsPublicListing(base, options.models)) return;
    this.#settings = { url: api + '/models', timeoutMs: options.modelsTimeoutMs, maxAgeMs: options.modelsMaxAgeMs };
    this.#directory = new ModelListingCache({
      settings: () => this.#settings,
      credential: async (url) => {
        if (url !== api + '/models') throw invalid();
        return key ? { 'x-api-key': key } : undefined;
      },
    });
  }
  static fromEnvironment(base: string, options: OfficialOptions, ref = defaultReference) {
    if (!modelRefAllowed(ref)) throw invalid();
    return new OfficialProvider(base, options, normalizeApiKey(process.env[ref] ?? ''));
  }
  async catalog(signal?: AbortSignal) {
    const view = this.#directory && this.#settings ? await this.#directory.view(this.#settings, signal) : undefined;
    const catalog = resolveListedCatalog({
      listing: view?.listing?.entries,
      supported: this.options.models,
      overrides: {},
      routeMaxTokens: this.options.maxTokens,
      clientVersion,
    });
    return { catalog, signed: view?.authenticated ?? this.#signed, listed: !!view?.listing };
  }
  async list(signal?: AbortSignal) {
    const { catalog, signed } = await this.catalog(signal);
    return signed ? publicRows(officialProvider, catalog, this.options) : [];
  }
  async policy(id: string, signal?: AbortSignal): Promise<CatalogModel> {
    const { catalog } = await this.catalog(signal);
    const reason = catalog.refusals.get(id);
    if (reason) throw new ProviderFailure(reason, reason);
    return catalog.resolution.find((m) => m.id === id) ?? { id, name: id, inputModalities: ['text'] };
  }
  async close() {
    await this.#directory?.dispose();
  }
}
