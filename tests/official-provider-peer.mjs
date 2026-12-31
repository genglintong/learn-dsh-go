import { readFile } from 'node:fs/promises';
import { randomBytes } from 'node:crypto';
import assert from 'node:assert/strict';
import { component } from './official-component.mjs';
const fixture = JSON.parse(await readFile(new URL('./fixtures/official-models.json', import.meta.url), 'utf8'));
const name = 'deepseek-official';
const original = process.argv[2] === 'Original';
const root = process.env.DSH_TEST_AUTH_ROOT;
// This process has no live upstream. Even an unexpected target is intercepted.
const sample = randomBytes(22).toString('base64url');
let scenario, reads, valid;
globalThis.fetch = async (input, init) => {
  const req = new Request(input, init);
  reads++;
  valid &&=
    req.url === 'https://api.deepseek.com/models' &&
    req.method === 'GET' &&
    req.redirect === 'error' &&
    req.headers.get('x-api-key') === sample &&
    !req.headers.get('authorization') &&
    !req.headers.get('x-dsh-auth-token');
  if (scenario.mode === 'offline') return new Response('', { status: 503 });
  return Response.json(fixture.models);
};
const [cordis, runtime, auth, plugin, protocol] = original
  ? await Promise.all(
      ['cordis', 'dsh-llm', 'dsh-deepseek-auth', 'dsh-llm-deepseek-api-key', 'dsh-llm-deepseek'].map((key) =>
        component(root, key)
      )
    )
  : [null, null, null, await import('../dist/ts/official-provider.js'), await import('../dist/ts/discovery.js')];
for (const tc of fixture.cases) {
  scenario = tc;
  reads = 0;
  valid = true;
  if (tc.mode === 'absent') delete process.env.DEEPSEEK_API_KEY;
  else process.env.DEEPSEEK_API_KEY = sample;
  const base = tc.base ?? 'https://api.deepseek.com/anthropic';
  const options = { maxTokens: 2048 };
  if (tc.copyBuiltin || tc.reordered) {
    options.models = structuredClone(protocol.resolveAdapterOptions({}).models);
    if (tc.reordered) options.models.reverse();
  } else if (tc.models) options.models = tc.models;
  let close, rows, info;
  try {
    if (original) {
      const ctx = new cordis.Context();
      close = () => ctx.fiber.dispose();
      await ctx.plugin(runtime.LlmRuntime);
      await ctx.plugin(auth.default);
      await ctx.plugin(plugin, { baseURL: base, ...options });
      rows = await ctx.llm.listModels(name);
      if (tc.mode === 'listed' || tc.name === 'handwritten') info = await ctx.llm.resolveModelInfo(name, tc.ids[0]);
    } else {
      const provider = plugin.OfficialProvider.fromEnvironment(base, plugin.officialOptions(options));
      close = () => provider.close();
      rows = await provider.list();
      info = rows[0];
    }
    assert.deepEqual(
      rows.map((m) => m.id),
      tc.ids,
      tc.name
    );
    assert.equal(reads, tc.reads, tc.name);
    assert.equal(valid, true, tc.name);
    if (tc.mode === 'listed' || tc.name === 'handwritten') {
      const local = tc.name === 'handwritten';
      assert.equal(info.context.contextWindow, local ? 4096 : 24000, tc.name);
      assert.equal(info.defaultMaxTokens, local ? 1024 : 2048, tc.name);
      assert.equal(info.toolUpdate, 'in-history', tc.name);
      assert.equal(info.systemPromptUpdate, 'in-history', tc.name);
    }
  } finally {
    await close?.();
  }
}
console.log('ok');
