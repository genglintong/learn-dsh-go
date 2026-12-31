import { createRequire } from 'node:module';
import { Failure } from './errors.js';
import { type Dict, object } from './account-platform.js';
export { ModelListingCache, requestModelListing } from './model-listing-cache.js';
const version = createRequire(import.meta.url)('semver') as {
  valid: (v: string) => string | null;
  gte: (x: string, y: string) => boolean;
};
export const product = 'deepseek-harness';
export const clientVersion = '0.2.3-alpha.3';
export type Modality = 'text' | 'image';
export type CatalogModel = {
  id: string;
  name?: string;
  description?: string;
  contextWindow?: number;
  maxTokens?: number;
  inputModalities: Modality[];
  imageTargetBytes?: number;
  imagePixelBudget?: number | 'low';
  systemPromptUpdate?: 'in-history';
  toolUpdate?: 'in-history' | 'addition-only';
};
type Override = Partial<Omit<CatalogModel, 'id'>>;
type Badge = { text: string | Record<string, string>; tone: string };
type Facts = { inputs: Modality[]; context?: number; limit?: number; prompt?: unknown; tools?: unknown };
type Entry = { id: string; name?: string; facts?: Facts; minimum?: string | false; badge?: Badge | false };
export type ModelListing = { entries: Entry[]; skipped: number };
export type Catalog = {
  offered: CatalogModel[];
  resolution: CatalogModel[];
  badges: Map<string, Badge>;
  refusals: Map<string, string>;
  overrideErrors: string[];
};
export class DirectoryError extends Failure {
  constructor(readonly code: string) {
    super(code);
  }
}
const unsupported = 'MODEL_UNSUPPORTED';
const invalid = () => new DirectoryError('INVALID_RESPONSE');
const malformed = () => new DirectoryError('invalid_config');
export function modelListingURL(baseURL: string) {
  let u: URL;
  try {
    u = new URL(baseURL);
  } catch {
    throw malformed();
  }
  if (!['https:', 'http:'].includes(u.protocol) || u.username || u.password) throw malformed();
  return u.origin + '/models';
}
export function resolveAdapterOptions({ models }: { models?: CatalogModel[] } = {}) {
  const defaults: CatalogModel[] = [
    {
      id: 'deepseek-flash',
      name: 'DeepSeek-V4.1-Flash',
      contextWindow: 1048576,
      inputModalities: ['text', 'image'],
      imageTargetBytes: 2097152,
      systemPromptUpdate: 'in-history',
      toolUpdate: 'addition-only',
    },
    {
      id: 'deepseek-v4-pro',
      name: 'DeepSeek-V4-Pro',
      description:
        'Stronger agentic coding, knowledge, and difficult reasoning; suited to complex or quality-critical tasks at higher cost.',
      contextWindow: 1048576,
      inputModalities: ['text'],
    },
  ];
  return { models: models?.map((m) => layer(m, {})) ?? defaults };
}
const positive = (v: unknown): v is number => typeof v === 'number' && Number.isSafeInteger(v) && v > 0;
function inputs(value: unknown): Modality[] {
  if (value === undefined) return ['text'];
  if (!Array.isArray(value)) return [];
  const allowed = value.filter((v): v is Modality => v === 'text' || v === 'image');
  return [...new Set(allowed)];
}
function facts(row: Dict): Facts | undefined {
  const support = row.api_capabilities;
  if (!object(support) || !object(support.anthropic_messages)) return;
  if (!inputs(row.output_modalities).includes('text')) return;
  const accepted = inputs(row.input_modalities);
  const context = row.context_window,
    limit = row.max_output_tokens;
  if (
    !accepted.length ||
    (context !== undefined && !positive(context)) ||
    (limit !== undefined && !positive(limit))
  )
    return;
  const { system_prompt_update: prompt, tool_update: tools } = support.anthropic_messages;
  return { inputs: accepted, context, limit, prompt, tools };
}
function required(raw: unknown): string | false | undefined {
  if (raw === undefined) return;
  if (!object(raw)) return false;
  const own = raw[product];
  if (own === undefined) return;
  if (!object(own)) return false;
  const v = own.min_version;
  if (v === undefined) return;
  return typeof v === 'string' && v.length ? v : false;
}
const segments = new Intl.Segmenter('en', { granularity: 'grapheme' });
function short(text: unknown) {
  if (typeof text !== 'string' || /[\p{Cc}\p{Zl}\p{Zp}\p{Bidi_Control}]/u.test(text)) return;
  const trimmed = text.trim();
  if (!/[^\p{White_Space}\p{Default_Ignorable_Code_Point}]/u.test(trimmed)) return;
  let length = 0;
  for (const _ of segments.segment(trimmed)) {
    if (++length > 12) return;
  }
  return trimmed;
}
function readBadge(row: Dict): Badge | false | undefined {
  let current = row;
  for (const name of ['client_metadata', product, 'badge']) {
    const next = current[name];
    if (next == null) return;
    if (!object(next)) return false;
    current = next;
  }
  const tone =
    typeof current.tone === 'string' && ['info', 'success', 'warning'].includes(current.tone)
      ? current.tone
      : 'neutral';
  if (typeof current.text === 'string') {
    const text = short(current.text);
    return text ? { text, tone } : false;
  }
  if (!object(current.text)) return false;
  const translations: Record<string, string> = {};
  for (const [language, value] of Object.entries(current.text)) {
    const text = short(value);
    if (!/^[a-z]{2,8}(?:-[a-z0-9]{1,8})*$/.test(language) || !text) return false;
    translations[language] = text;
  }
  return translations.en ? { text: translations, tone } : false;
}
export function parseModelListing(body: unknown): ModelListing {
  if (!object(body) || !Array.isArray(body.data)) throw invalid();
  const entries: Entry[] = [],
    ids = new Set<string>();
  for (const raw of body.data) {
    if (!object(raw) || typeof raw.id !== 'string' || !raw.id || ids.has(raw.id)) continue;
    ids.add(raw.id);
    entries.push({
      id: raw.id,
      name: typeof raw.name === 'string' && raw.name ? raw.name : undefined,
      facts: facts(raw),
      minimum: required(raw.client_requirements),
      badge: readBadge(raw),
    });
  }
  if (!entries.length) throw invalid();
  return { entries, skipped: body.data.length - entries.length };
}
function layer(m: CatalogModel, over: Override): CatalogModel {
  const next = { ...m, ...over };
  next.inputModalities = [...(next.inputModalities ?? ['text'])];
  if (
    !next.id ||
    !next.inputModalities.length ||
    inputs(next.inputModalities).length !== next.inputModalities.length
  )
    throw malformed();
  if (next.inputModalities.includes('image')) {
    if (next.imageTargetBytes === undefined) next.imageTargetBytes = 2097152;
    if (!positive(next.imageTargetBytes) || next.imageTargetBytes > 32 << 20) throw malformed();
    if (next.imagePixelBudget !== undefined && next.imagePixelBudget !== 'low' && !positive(next.imagePixelBudget))
      throw malformed();
  } else {
    if (over.imageTargetBytes !== undefined || over.imagePixelBudget !== undefined) throw malformed();
    delete next.imageTargetBytes;
    delete next.imagePixelBudget;
  }
  if (
    (next.contextWindow !== undefined && !positive(next.contextWindow)) ||
    (next.maxTokens !== undefined && !positive(next.maxTokens))
  )
    throw malformed();
  if (
    (next.name !== undefined && (typeof next.name !== 'string' || !next.name)) ||
    (next.description !== undefined && typeof next.description !== 'string')
  )
    throw malformed();
  if (
    (next.systemPromptUpdate !== undefined && next.systemPromptUpdate !== 'in-history') ||
    (next.toolUpdate !== undefined && next.toolUpdate !== 'in-history' && next.toolUpdate !== 'addition-only')
  )
    throw malformed();
  return next;
}
export function parseOverrides(raw: unknown): Record<string, Override> {
  if (!object(raw)) throw malformed();
  const options: Record<string, Override> = Object.create(null);
  for (const [id, v] of Object.entries(raw)) {
    if (
      !id ||
      !object(v) ||
      Object.keys(v).some(
        (k) =>
          ![
            'inputModalities',
            'imageTargetBytes',
            'imagePixelBudget',
            'name',
            'description',
            'contextWindow',
            'maxTokens',
            'systemPromptUpdate',
            'toolUpdate',
          ].includes(k)
      )
    )
      throw malformed();
    const item = structuredClone(v);
    if (item.inputModalities !== undefined) {
      if (!Array.isArray(item.inputModalities)) throw malformed();
      if (!item.inputModalities.length) delete item.inputModalities;
    }
    layer({ id, inputModalities: ['text', 'image'] }, item);
    options[id] = item;
  }
  return options;
}
export function parseModels(raw: unknown): CatalogModel[] {
  if (!Array.isArray(raw)) throw malformed();
  const seen = new Set<string>();
  return raw.map((row) => {
    if (!object(row)) throw malformed();
    const { id, ...fields } = row;
    if (typeof id !== 'string' || !id || seen.has(id)) throw malformed();
    seen.add(id);
    if (Array.isArray(fields.inputModalities) && !fields.inputModalities.length) throw malformed();
    const validated = parseOverrides({ [id]: fields });
    return layer({ id, inputModalities: ['text'] }, validated[id]);
  });
}

function gate(entry: Entry, known: boolean, client: string) {
  if (entry.minimum === undefined) return known ? undefined : unsupported;
  if (!entry.minimum || !version.valid(entry.minimum) || !version.valid(client)) return unsupported;
  if (!version.gte(client, entry.minimum)) return 'CLIENT_UPGRADE_REQUIRED';
}
function applyFacts(base: CatalogModel, entry: Entry, facts: Facts, limit: number) {
  const m = layer(base, { inputModalities: facts.inputs });
  if (entry.name) m.name = entry.name;
  if (facts.limit) m.maxTokens = Math.min(facts.limit, limit);
  if (facts.context) m.contextWindow = facts.context;
  if (facts.prompt === 'in-history') m.systemPromptUpdate = 'in-history';
  else if (facts.prompt != null) delete m.systemPromptUpdate;
  if (facts.tools === 'in-history' || facts.tools === 'addition-only') m.toolUpdate = facts.tools;
  else if (facts.tools != null) delete m.toolUpdate;
  return m;
}
type CatalogInput = {
  listing?: Entry[];
  supported: CatalogModel[];
  routeMaxTokens: number;
  clientVersion: string;
  overrides: Record<string, Override>;
};
export function resolveListedCatalog(input: CatalogInput): Catalog {
  const { listing, supported, overrides } = input;
  const base = new Map(supported.map((m) => [m.id, m]));
  const seen = new Set<string>(),
    offered = new Map<string, CatalogModel>();
  const refusals = new Map<string, string>(),
    badges = new Map<string, Badge>(),
    overrideErrors: string[] = [];
  function configure(m: CatalogModel) {
    if (!Object.hasOwn(overrides, m.id)) return m;
    try {
      return layer(m, overrides[m.id]);
    } catch {
      overrideErrors.push(m.id);
      return m;
    }
  }
  if (listing) {
    for (const entry of listing) {
      const id = entry.id;
      seen.add(id);
      const prior = base.get(id);
      const reason = gate(entry, !!prior, input.clientVersion);
      if (reason || !entry.facts) {
        refusals.set(id, reason ?? unsupported);
        continue;
      }
      const model = applyFacts(
        prior ?? { id, inputModalities: ['text'] },
        entry,
        entry.facts,
        input.routeMaxTokens
      );
      offered.set(id, configure(model));
      if (entry.badge) badges.set(id, entry.badge);
    }
    for (const id of Object.keys(overrides)) if (!seen.has(id) && !base.has(id)) overrideErrors.push(id);
  } else for (const m of supported) offered.set(m.id, configure(m));
  const resolution = [...offered.values(), ...supported.filter((m) => !offered.has(m.id)).map(configure)];
  return { offered: [...offered.values()], resolution, badges, refusals, overrideErrors };
}
export function refuseListedModel(_model: string, reason?: string) {
  if (reason) throw new DirectoryError(reason);
}
