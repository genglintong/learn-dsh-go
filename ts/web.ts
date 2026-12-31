import { toolDetails, type Tool, type ToolResult } from './tools.js';
import { checkedTool, invalidArgs } from './tool-input.js';
import type { WebConfig } from './web-config.js';
import { webSpecs, searchPolicy, fetchPolicy } from './web-schema.js';
import { get, parseURL, clip, ProviderClient, WebError, invalidBody, type Page } from './web-http.js';
import { search, invalidQuery, notice } from './web-search.js';
const footer = '\n\n(Content truncated. Fetch a more specific URL or section for the full text.)';
async function render(page: Page, limit: number): Promise<ToolResult> {
  const content = clip(page.body, limit);
  const prefix =
    'Fetched ' +
    page.url +
    ' (HTTP ' +
    page.statusCode +
    ')\n\n' +
    notice +
    '\n\n' +
    (page.html ? (await import('./web-html.js')).convert(content) : content);
  const truncated = page.truncated || content !== page.body || prefix.length > limit;
  const output = truncated
    ? limit >= footer.length
      ? clip(prefix, limit - footer.length) + footer
      : clip(prefix + footer, limit)
    : prefix;
  return { text: output, [toolDetails]: { meta: { url: page.url, statusCode: page.statusCode, truncated } } };
}

async function guarded(fn: () => Promise<ToolResult>): Promise<ToolResult> {
  try {
    return await fn();
  } catch (e) {
    const error = e instanceof WebError ? e : invalidBody();
    return {
      text: 'Error: ' + error.message,
      code: error.code,
      [toolDetails]: { errorName: 'WebError', omitErrorReason: true },
    };
  }
}

export class WebService {
  private client: ProviderClient;
  constructor(private readonly config: WebConfig) {
    this.client = new ProviderClient(config);
  }
  private get active() {
    return (
      this.config.plugins.has('web') &&
      this.config.plugins.has('tool-web') &&
      process.env.DSH_PROFILE !== 'status-only'
    );
  }
  sections() {
    if (!this.active) return {};
    return {
      ...(this.config.search ? { 'tool:web_search': searchPolicy } : {}),
      ...(this.config.fetch ? { 'tool:web_fetch': fetchPolicy } : {}),
    };
  }
  private resolve(isSearch: boolean, route: string) {
    const c = this.config;
    const id = isSearch ? c.searchProvider : c.fetchProvider;
    const preferred = isSearch
      ? ['deepseek-official', 'deepseek-account'].includes(route)
        ? 'deepseek-official'
        : 'deepseek-search-api'
      : undefined;
    const available: string[] = [];
    if (isSearch && c.plugins.has('web-search-deepseek')) available.push('deepseek-official');
    if (c.plugins.has('web-deepseek-api')) available.push(isSearch ? 'deepseek-search-api' : 'deepseek-fetch-api');
    if (!isSearch && c.plugins.has('web-fetch-http')) available.push('http');
    if (id) {
      if (available.includes(id)) return id;
      throw new WebError(
        'WEB_PROVIDER_CONFIGURED_MISSING',
        'configured web provider "' + id + '" is not registered'
      );
    }
    if (preferred && available.includes(preferred)) return preferred;
    if (!available.length) throw new WebError('WEB_PROVIDER_UNAVAILABLE', 'no usable web provider is registered');
    if (available.length !== 1)
      throw new WebError(
        'WEB_PROVIDER_AMBIGUOUS',
        'multiple usable web providers are registered (' + available.join(', ') + '); configure one explicitly'
      );
    return available[0];
  }
  tools(route: string, question: string): Tool[] {
    if (!this.active) return [];
    const c = this.config;
    const tools: Tool[] = [];
    for (const spec of webSpecs) {
      if (spec.name === 'web_fetch') {
        if (!c.fetch) continue;
        const tool = checkedTool(spec, ({ url }, signal) =>
          guarded(async () => {
            const target = url as string;
            if (!target.trim()) return invalidArgs('url must be a non-empty string');
            if (this.resolve(false, route) === 'http')
              return render(await get(c, target, signal), c.fetchMaxOutputChars);
            parseURL(target);
            const r = await this.client.post(c.fetchBaseURL, '/fetch', c.fetchApiKeyEnv, { url: target }, signal);
            if (typeof r.content !== 'string') throw invalidBody();
            return render(
              { url: target, statusCode: 200, html: false, body: r.content, truncated: false },
              c.fetchMaxOutputChars
            );
          })
        );
        tool.timeoutMs = c.fetchTimeoutMs;
        tools.push(tool);
      } else if (c.search) {
        const description = '1–' + c.searchMaxQueries + ' search queries; their results are merged.';
        const tool = checkedTool(
          { ...spec, properties: { queries: { ...spec.properties.queries, description } } },
          ({ queries }, signal) =>
            guarded(async () => {
              const args = queries as string[];
              const problem = invalidQuery(args, c.searchMaxQueries);
              if (problem) return invalidArgs(problem);
              return search(c, this.client, this.resolve(true, route), args, question, signal);
            })
        );
        tool.timeoutMs = c.searchTimeoutMs;
        tools.push(tool);
      }
    }
    return tools;
  }
}
