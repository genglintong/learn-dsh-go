const base = 'https://api.deepseek.com/v1/tools';
export const webPlugins = ['web', 'web-fetch-http', 'web-search-deepseek', 'web-deepseek-api', 'tool-web'];
const keys: Record<string, readonly string[]> = {
  web: ['searchProvider', 'fetchProvider'],
  'web-fetch-http': ['timeoutMs', 'maxResponseBytes', 'maxBodyChars', 'maxRedirects', 'userAgent'],
  'web-search-deepseek': ['baseURL', 'apiKeyEnv', 'model', 'apiVersion', 'maxTokens', 'maxUses'],
  'web-deepseek-api': [
    'searchBaseURL',
    'fetchBaseURL',
    'searchApiKeyEnv',
    'fetchApiKeyEnv',
    'count',
    'searchRequestsPerSecond',
    'sendOriginalQuestion',
    'searchBilling',
    'fetchBilling',
  ],
  'tool-web': [
    'search',
    'fetch',
    'searchMaxResults',
    'searchMaxQueries',
    'searchSummaryMaxChars',
    'fetchTimeoutMs',
    'searchTimeoutMs',
    'fetchMaxOutputChars',
  ],
};
export class WebConfig {
  plugins = new Set<string>();
  searchProvider = process.env.DSH_WEB_SEARCH_PROVIDER || '';
  fetchProvider = process.env.DSH_WEB_FETCH_PROVIDER || '';
  timeoutMs = 30000;
  maxResponseBytes = 5000000;
  maxBodyChars = 100000;
  maxRedirects = 5;
  userAgent = 'deepseek-harness/0.0.1 (+https://github.com/deepseek-ai)';
  baseURL = process.env.DEEPSEEK_SEARCH_BASE_URL || 'https://api.deepseek.com/anthropic/v1';
  apiKeyEnv = 'DEEPSEEK_API_KEY';
  model = 'deepseek-v4-flash';
  apiVersion = '2023-06-01';
  maxTokens = 4096;
  maxUses = 5;
  searchBaseURL = base;
  fetchBaseURL = base;
  searchApiKeyEnv = 'DEEPSEEK_API_KEY';
  fetchApiKeyEnv = 'DEEPSEEK_API_KEY';
  count = 10;
  searchRequestsPerSecond = 5;
  sendOriginalQuestion = true;
  fetch = true;
  search = true;
  searchMaxResults = 10;
  searchMaxQueries = 10;
  searchSummaryMaxChars = 800;
  fetchTimeoutMs = 30000;
  searchTimeoutMs = 30000;
  fetchMaxOutputChars = 200000;
  patch(id: string, fields: Record<string, unknown>) {
    const invalid = () => new Error('invalid web configuration');
    for (const [key, value] of Object.entries(fields)) {
      if (!keys[id]?.includes(key)) throw invalid();
      if (key.endsWith('Billing')) {
        if (value !== 'api-key' && value !== 'auto') throw invalid();
        continue;
      }
      if (typeof this[key as keyof this] !== typeof value) throw invalid();
      if (typeof value === 'string' && (!value.trim() || /[\0\r\n]/.test(value))) throw invalid();
      if (
        typeof value === 'number' &&
        (!Number.isInteger(value) ||
          value < 0 ||
          value > 2147483647 ||
          (value === 0 && key !== 'maxRedirects') ||
          (key === 'count' && value > 50))
      )
        throw invalid();
      Object.assign(this, { [key]: value });
    }
    this.plugins.add(id);
  }
}
