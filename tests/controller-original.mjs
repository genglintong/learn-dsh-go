import assert from 'node:assert/strict';
import { component } from './official-component.mjs';
const get = (name) => component(process.env.DSH_TEST_AUTH_ROOT, name);
// Use the installed controller and its real command assembly. The fixture
// stops after command registration, before file-upload or history services.
const { SessionController: C } = await get('dsh-api-session-controller');
let chosen = { provider: 'deepseek-official', model: 'store-fast', reasoningEffort: 'off' },
  configured = false,
  fail = false;
const company = 'deepseek-account',
  api = 'deepseek-official';
const offers = { [company]: ['store-chat', 'shop'], [api]: [] },
  trace = [];
const nop = () => {},
  boundary = Error('fixture');
const ctx = {
  typert: { resources: { register: nop }, lookups: { configure: nop }, contexts: { configureHost: nop } },
  effect() {
    throw boundary;
  },
  logger: {
    warn() {
      trace.push('warning');
    },
  },
  agentDefaultModel: {
    currentSelection: () => chosen,
    saveSelection: async (v) => {
      trace.push('save');
      if (fail) throw Error('storage failed');
      chosen = v;
    },
  },
  get(n) {
    return this[n];
  },
  credentials: { describe: async () => ({ configured }) },
  settings: { describe: () => [{ ns: 'model', value: { api: { apiKeyEnv: 'KEY_NAME' } } }] },
  llm: {
    listConfigurableProviders: () => [{ provider: api, settingsNs: 'model', settingsPath: ['api'] }],
    listProviders: () => [api, company].map((id) => ({ id, name: id })),
    listModels: async (provider) => offers[provider].map((id) => ({ id, name: id })),
    resolveModelInfo: async () => ({ reasoning: { efforts: [{ id: 'low', name: 'Low' }], defaultEffort: 'low' } }),
    isModelInCatalog: async (provider, id) => offers[provider]?.includes(id) ?? false,
    resolveCallConfig: async (v) => {
      trace.push('resolve');
      if (v.reasoningEffort === 'unknown') throw Error('unavailable');
    },
  },
};
const ctrl = Object.create(C.prototype, { ctx: { value: ctx } });
const init = Object.getOwnPropertySymbols(C.prototype).find((x) => x.description === 'cordis.init');
try {
  await ctrl[init]();
} catch (e) {
  if (e !== boundary) throw e;
}
const host = {
  model: {
    select(v) {
      trace.push('select');
    },
  },
};
ctrl.agents.resolveAgent = async () => ({ agent: host });
const pick = { provider: company, model: 'store-chat', reasoningEffort: 'low' };
const login = () => ctrl.initializeDefaultModel();
const bad = (code) => (error) => error.code === code;
configured = true;
await login();
assert.deepEqual(trace, []);
configured = false;
const result = await ctrl.modelCatalog();
assert.deepEqual(result.routableProviders, [company]);
assert.equal(result.groups[0].models[0].reasoning.defaultEffort, 'low');
await login();
assert.deepEqual(chosen, pick);
chosen = { ...pick, model: 'shop', reasoningEffort: 'off' };
await login();
assert.deepEqual(trace, ['save']);
assert.equal(chosen.reasoningEffort, 'off');
offers[company] = [];
await assert.rejects(login(), bad('session/provider-models-unavailable'));
offers[company] = [pick.model];
trace.length = 0;
const command = (params) => ctrl.selectModel({ sessionId: 'basket', ...params });
await assert.rejects(command({ ...pick, model: 'bad' }), bad('session/model-unavailable'));
assert.deepEqual(trace, []);
await assert.rejects(command({ ...pick, reasoningEffort: 'unknown' }), bad('session/model-unavailable'));
assert.deepEqual(trace, ['resolve']);
fail = true;
trace.length = 0;
assert.deepEqual(await command(pick), { selected: pick });
assert.deepEqual(trace, ['resolve', 'select', 'save', 'warning']);
assert.equal(chosen.model, 'shop');
offers[api] = undefined;
const isolated = await ctrl.modelCatalog();
assert.deepEqual(
  isolated.failures.map((f) => f.id),
  [api]
);
assert.deepEqual(isolated.routableProviders, [company]);
console.log('ok');
