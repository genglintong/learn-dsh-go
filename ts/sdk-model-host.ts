import { registryID, registryName, type PresetPlan } from './sdk-presets.js';
import { ModelSettings } from './sdk-settings.js';
import { isAbsolute } from 'node:path';
import { AgentDefaultModel, ConfigEditor, defaultID, selection, type Selection } from './profile.js';
import { Failure } from './errors.js';
import type { SDKDeepSeekConfig } from './sdk-model-catalog.js';
import { AccountProvider, member } from './account-provider.js';
import { OfficialProvider, officialProvider } from './official-provider.js';
import type { Catalog } from './discovery.js';
import { modelAccess } from './credentials.js';
import { readSDKControls } from './sdk-request-header.js';

const unavailable = () => new Failure('session/model-unavailable');

function imageCatalog(catalog: Catalog) {
  return new Map(
    catalog.resolution.map((m) => [
      m.id,
      {
        contextWindow: m.contextWindow,
        images: m.inputModalities.includes('image')
          ? {
              pixelBudget: m.imagePixelBudget === 'low' ? 512 ** 2 : m.imagePixelBudget,
              targetBytes: m.imageTargetBytes,
            }
          : undefined,
      },
    ])
  );
}

// Each provider owns a separate credential source, catalog and image policy.
export async function prepareProvider(
  deepSeek: SDKDeepSeekConfig,
  provider: string,
  signal: AbortSignal,
  model?: string
) {
  if (provider === member) {
    if (!deepSeek.accountConfig) throw new Failure('unsupported_provider');
    const account = (deepSeek.account ??= await AccountProvider.fromEnvironment(deepSeek.accountConfig));
    const { signed, catalog } = await account.catalog(signal);
    const refusal = model && catalog.refusals.get(model);
    if (signed && refusal) throw new Failure(refusal);
    deepSeek.accountModels = catalog;
    deepSeek.accountImages = imageCatalog(catalog);
    return account;
  }
  if (provider === officialProvider) {
    const { key } = modelAccess(deepSeek.apiKeyEnv);
    const route = (deepSeek.official ??= new OfficialProvider(
      process.env.DEEPSEEK_BASE_URL ?? '',
      deepSeek.options,
      key
    ));
    const { catalog, listed } = await route.catalog(signal);
    const refusal = model && catalog.refusals.get(model);
    if (refusal) throw new Failure(refusal);
    deepSeek.officialModels = catalog;
    if (deepSeek.options.explicit || listed) deepSeek.catalog = imageCatalog(catalog);
    return route;
  }
  throw unavailable();
}
export class ModelHost {
  private readonly saves = new Set<Promise<void>>();
  private readonly opening = new Map<string, Promise<AccountProvider | OfficialProvider>>();
  readonly defaults: AgentDefaultModel;
  readonly settings: ModelSettings;
  implicit = false;
  effortOverride?: string;
  private constructor(
    private editor: ConfigEditor,
    private config: SDKDeepSeekConfig,
    private signal: AbortSignal,
    plan?: PresetPlan
  ) {
    this.defaults = new AgentDefaultModel(editor);
    this.settings = new ModelSettings(editor, !!plan);
  }
  static async open(dir: string, config: SDKDeepSeekConfig, signal: AbortSignal, plan?: PresetPlan) {
    if (!isAbsolute(dir)) throw new Failure('invalid_config');
    try {
      const editor = await ConfigEditor.open({
        dir,
        bundle: [
          {
            id: defaultID,
            name: '@deepseek-ai/dsh-agent-default-model',
            config: { provider: officialProvider, model: 'deepseek-flash' },
          },
          ...(plan ? [{ id: registryID, name: registryName, config: plan.defaults ?? {} }] : []),
        ],
        validate: (row) => {
          if (row.id === defaultID) selection(row.config as Record<string, unknown>);
        },
      });
      return new ModelHost(editor, config, signal, plan);
    } catch {
      throw new Failure('invalid_config');
    }
  }
  selectedPreset() {
    const cfg = this.editor.find(registryID)?.options.config as Record<string, unknown> | undefined;
    return typeof cfg?.selectedDefault === 'string' ? cfg.selectedDefault : undefined;
  }
  save(next: Selection) {
    const task = this.defaults.saveSelection(next).catch(() => {
      process.stderr.write('session/default-save-failed\n');
    });
    this.saves.add(task);
    void task.then(() => this.saves.delete(task));
  }
  async close() {
    await Promise.all(this.saves);
    this.settings.close();
    await this.editor.close();
  }
  async directory(name: string) {
    const live =
      name === member ? this.config.account : name === officialProvider ? this.config.official : undefined;
    let opening = this.opening.get(name);
    if (!opening) {
      if (live) return live;
      opening = prepareProvider(this.config, name, this.signal);
      this.opening.set(name, opening);
    }
    try {
      return await opening;
    } finally {
      if (this.opening.get(name) === opening) this.opening.delete(name);
    }
  }
  async initializeDefaultModel() {
    if (modelAccess(this.config.apiKeyEnv).failure !== 'MISSING_CREDENTIAL') return;
    const view = await this.choices();
    const models = view.groups.find((g) => g.id === member)?.models ?? [];
    if (!models.length) throw new Failure('session/provider-models-unavailable');
    const saved = this.defaults.currentSelection();
    if (saved.provider === member && models.some((m) => m.id === saved.model)) return;
    const first = models[0];
    try {
      await this.defaults.saveSelection({
        provider: member,
        model: first.id,
        reasoningEffort: first.reasoning.defaultEffort,
      });
    } catch {
      throw new Failure('session/default-save-failed');
    }
  }

  async choices() {
    const groups = [],
      failures = [];
    for (const id of [officialProvider, member]) {
      if (id === member && !this.config.accountConfig) continue;
      const name = id === member ? 'DeepSeek Account' : 'DeepSeek API';
      try {
        const source = await this.directory(id);
        const rows = await source.list(this.signal);
        if (!rows.length) continue;
        const efforts = (source.options.thinking === 'disabled' ? ['off'] : ['off', 'low', 'high', 'max']).map(
          (id) => ({ id, name: id[0].toUpperCase() + id.slice(1) })
        );
        const models = rows.map(({ id, name, description, badge, defaultReasoningEffort }) => ({
          id,
          name,
          description,
          badge,
          reasoning: { efforts, defaultEffort: defaultReasoningEffort },
        }));
        groups.push({ id, name, models });
      } catch {
        failures.push({ id, name, message: 'directory_unavailable' });
      }
    }
    return {
      default: this.defaults.currentSelection(),
      routableProviders: groups.map((g) => g.id),
      groups,
      failures,
    };
  }
  initial(previous?: Selection) {
    const next = this.defaults.currentSelection();
    if (this.effortOverride) next.reasoningEffort = this.effortOverride;
    return previous ?? next;
  }
  async bind(input: Record<string, unknown>, requireListed: boolean) {
    try {
      const next = selection(input);
      const { provider, model } = next;
      if (provider !== member && provider !== officialProvider) throw unavailable();
      const source = await this.directory(provider);
      if (requireListed && !(await source.list(this.signal)).some((entry) => entry.id === model))
        throw unavailable();
      const controls = readSDKControls(next, provider, model, source.options.thinking === 'disabled');
      return { next, provider, model, controls };
    } catch {
      throw unavailable();
    }
  }
}
