import { usingMessages } from './account-provider.js';
import { isDeepStrictEqual } from 'node:util';
import { Failure } from './errors.js';
import type { GenerationControls } from './runtime.js';
import { object, type Fields, type SDKEvent } from './sdk-timeline.js';
import type { ToolDefinition } from './tools.js';
import type { SDKToolHistory } from './sdk-tool-history.js';

type RequestConfig = GenerationControls & { provider: string; model: string };
export type RequestHeader = {
  config: RequestConfig;
  adapterDefaults?: { maxTokens?: true; reasoningEffort?: true };
  tools?: ToolDefinition['function'][];
};
export type RequestContext = { provider: string; model: string; contextWindow?: number; systemPromptUpdate?: 'in-history' };
export type SDKModelSelection = { provider: string; model: string; reasoningEffort?: string };
export type RequestState = { header?: RequestHeader; pendingModel?: SDKModelSelection; context?: RequestContext; emitted?: true;
  seriesPending?: true; toolHistory: SDKToolHistory };
type Reason = 'initial' | 'resume' | 'change' | 'series';

const safePositive = (value: unknown): value is number => typeof value === 'number' && Number.isSafeInteger(value) && value > 0;
const supportedEffort = (value: unknown): value is string =>
  typeof value === 'string' && ['off', 'low', 'high', 'max'].includes(value);

export function readSDKControls(params: Fields, provider: string, model: string, disabled = false): GenerationControls {
  const controls: GenerationControls = {};
  if (Object.hasOwn(params, 'maxTokens')) {
    if (!safePositive(params.maxTokens)) throw new Failure('initialize maxTokens must be a positive safe integer');
    controls.maxTokens = params.maxTokens;
  }
  if (Object.hasOwn(params, 'reasoningEffort')) {
    const effort = params.reasoningEffort;
    if (typeof effort !== 'string' || !effort) throw new Failure('initialize reasoningEffort must be a non-empty string');
    if (!usingMessages(provider) || !supportedEffort(effort) || (disabled && effort !== 'off')) {
      throw new Failure(`provider ${JSON.stringify(provider)} model ${JSON.stringify(model)} does not support reasoning effort ${JSON.stringify(effort)}`);
    }
    controls.reasoningEffort = effort;
  }
  return controls;
}

export function sdkRequestContext(provider: string, model: string, catalogWindow?: number): RequestContext {
  if (!usingMessages(provider)) return { provider, model };
  let contextWindow = Number(process.env.DSH_CONTEXT_WINDOW ?? 1_000_000);
  if (!safePositive(contextWindow)) throw new Failure('invalid_config');
  if (model === 'deepseek-flash' || model === 'deepseek-v4-pro') contextWindow = 1_048_576;
  return { provider, model, contextWindow: catalogWindow ?? contextWindow,
    ...(model === 'deepseek-flash' ? { systemPromptUpdate: 'in-history' } : {}) };
}

function headerSelection(header?: RequestHeader): SDKModelSelection | undefined {
  if (!header) return;
  const { provider, model, reasoningEffort } = header.config;
  return { provider, model, ...(reasoningEffort && !header.adapterDefaults?.reasoningEffort ? { reasoningEffort } : {}) };
}

export function currentModelSelection(state: RequestState): SDKModelSelection | undefined {
  return state.pendingModel ?? headerSelection(state.header);
}

export function acceptHeader(state: RequestState, header: RequestHeader): void {
  state.header = header;
  if (isDeepStrictEqual(state.pendingModel, headerSelection(header))) state.pendingModel = undefined;
}

export function resumeControls(controls: GenerationControls, context: RequestContext, last?: SDKModelSelection): GenerationControls {
  if (controls.reasoningEffort === undefined && last?.reasoningEffort && last.provider === context.provider && last.model === context.model) {
    return { ...controls, reasoningEffort: last.reasoningEffort };
  }
  return controls;
}

export function requestHeader(context: RequestContext, selected: GenerationControls, definitions: readonly ToolDefinition[], defaultMaxTokens = 256_000, defaultEffort = 'high'): RequestHeader {
  const { provider, model } = context;
  const config: RequestConfig = { provider, model, ...selected };
  const header: RequestHeader = { config };
  if (usingMessages(provider)) {
    const defaults: NonNullable<RequestHeader['adapterDefaults']> = {};
    if (config.reasoningEffort === undefined) {
      config.reasoningEffort = defaultEffort;
      defaults.reasoningEffort = true;
    }
    if (config.maxTokens === undefined) {
      config.maxTokens = defaultMaxTokens;
      defaults.maxTokens = true;
    }
    if (defaults.maxTokens || defaults.reasoningEffort) header.adapterDefaults = defaults;
  }
  if (definitions.length) header.tools = definitions.map(tool => tool.function);
  return header;
}

export function headerReason(state: RequestState, header: RequestHeader): Reason | undefined {
  if (!state.header) return 'initial';
  if (!state.emitted) return 'resume';
  if (!isDeepStrictEqual(state.header, header)) return 'change';
  if (state.seriesPending) return 'series';
}

const only = (record: Fields, keys: string[]) => Object.keys(record).every(key => keys.includes(key));
const corrupt = (): never => { throw new Failure('session_corrupt'); };

export function projectModelSelection(state: RequestState, event: SDKEvent): void {
  const { data } = event;
  if (event.surfaceOp || event.sourceEventSeqs?.length || !only(data, ['provider', 'model', 'reasoningEffort']) ||
      typeof data.provider !== 'string' || !data.provider || typeof data.model !== 'string' || !data.model ||
      (Object.hasOwn(data, 'reasoningEffort') && (typeof data.reasoningEffort !== 'string' || !data.reasoningEffort))) return corrupt();
  state.pendingModel = data as SDKModelSelection;
}

function validHeader(header: unknown): header is RequestHeader {
  if (!object(header) || !only(header, ['config', 'adapterDefaults', 'tools']) || !object(header.config)) return false;
  const { config, adapterDefaults, tools } = header;
  if (!only(config, ['provider', 'model', 'maxTokens', 'reasoningEffort']) ||
      typeof config.provider !== 'string' || !config.provider ||
      typeof config.model !== 'string' || !config.model ||
      (Object.hasOwn(config, 'maxTokens') && !safePositive(config.maxTokens)) ||
      (Object.hasOwn(config, 'reasoningEffort') && !supportedEffort(config.reasoningEffort))) return false;
  if (adapterDefaults !== undefined &&
      (!object(adapterDefaults) || !only(adapterDefaults, ['reasoningEffort', 'maxTokens']) ||
       !Object.keys(adapterDefaults).length ||
       (Object.hasOwn(adapterDefaults, 'maxTokens') && (adapterDefaults.maxTokens !== true || config.maxTokens === undefined)) ||
       (Object.hasOwn(adapterDefaults, 'reasoningEffort') && (adapterDefaults.reasoningEffort !== true || config.reasoningEffort === undefined)))) return false;
  if (tools === undefined) return true;
  const names = new Set<string>();
  return Array.isArray(tools) && tools.length > 0 && tools.every(tool => {
    if (!object(tool) || !only(tool, ['name', 'description', 'parameters']) ||
        typeof tool.name !== 'string' || !tool.name || names.has(tool.name) ||
        typeof tool.description !== 'string' || !object(tool.parameters)) return false;
    names.add(tool.name);
    return true;
  });
}

export function projectRequestEvent(state: RequestState, event: SDKEvent): void {
  if (event.surfaceOp || event.sourceEventSeqs?.length) return corrupt();
  if (event.type === 'request/context') {
    const data = event.data;
    if (!state.header || !only(data, ['provider', 'model', 'contextWindow', 'systemPromptUpdate']) ||
        data.provider !== state.header.config.provider || data.model !== state.header.config.model ||
        (Object.hasOwn(data, 'contextWindow') && !safePositive(data.contextWindow)) ||
        (Object.hasOwn(data, 'systemPromptUpdate') && data.systemPromptUpdate !== 'in-history') ||
        isDeepStrictEqual(state.context, data)) return corrupt();
    state.context = data as RequestContext;
    return;
  }
  const { header, reason, startsSeries } = event.data;
  if (!only(event.data, ['header', 'reason', 'startsSeries']) || !validHeader(header) ||
      (Object.hasOwn(event.data, 'startsSeries') && (startsSeries !== true || reason === 'series'))) return corrupt();
  switch (reason) {
    case 'initial':
      if (state.header) return corrupt();
      break;
    case 'resume':
    case 'change':
    case 'series':
      if (!state.header) return corrupt();
      if (reason === 'series' && !isDeepStrictEqual(state.header, header) ||
          reason === 'change' && isDeepStrictEqual(state.header, header)) return corrupt();
      break;
    default:
      return corrupt();
  }
  acceptHeader(state, header);
  state.toolHistory.header(event.seq, header.tools ?? [], reason === 'series' || startsSeries === true);
}
