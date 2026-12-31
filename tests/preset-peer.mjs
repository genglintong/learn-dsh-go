import { readFile } from 'node:fs/promises';
import assert from 'node:assert/strict';
import { parse } from 'yaml';
import { component } from './official-component.mjs';
const [port, method] = process.argv.slice(2);
const get = (name) => component(process.env.DSH_TEST_AUTH_ROOT, name);
const f = JSON.parse(await readFile(new URL('./fixtures/presets.json', import.meta.url), 'utf8'));
let close;
const original = async () => {
  const [
    { Context },
    { default: Loader },
    { default: Group },
    { default: LLM },
    { default: Sessions },
    { default: Projections },
    { default: Prompt },
    { default: Tools },
    Native,
    { default: Agents },
    { default: Loop },
    { default: Registry, entryListProblem, agentPresetProjectionDefinition: projection },
  ] = await Promise.all(
    [
      'cordis',
      'cordis-plugin-loader',
      'cordis-plugin-group',
      'dsh-llm',
      'dsh-session',
      'dsh-session-projection',
      'dsh-system-prompt',
      'dsh-tools',
      'dsh-tool-registry-native',
      'dsh-agent',
      'dsh-agent-loop',
      'dsh-agent-preset-registry',
    ].map(get)
  );
  const ctx = new Context();

  close = () => ctx.fiber.dispose();
  ctx.baseUrl = new URL('./', import.meta.url).href;
  await ctx.plugin(Loader);
  ctx.loader.builtins.group = Group;
  await ctx.plugin(LLM);
  await ctx.plugin(Sessions);
  await ctx.plugin(Projections);
  await ctx.plugin(Prompt, { personaPrefix: '' });
  await ctx.plugin(Tools);
  await ctx.plugin(Native);
  await ctx.plugin(Agents);
  await ctx.plugin(Loop, { agents: [] });
  await ctx.plugin(Registry, { default: 'store' });
  const r = ctx.agentPresets;

  ctx.loader.builtins.merch = {
    name: 'merch',
    inject: ['tools', 'systemPrompt'],
    apply(c, opts) {
      const name = opts.tool;
      c.effect(() =>
        c.tools.register({
          name,
          description: 'teaching',
          parameters: { type: 'object', properties: {} },
          output: { schema: { type: 'string' }, render: () => [] },
          execute: async () => name,
        })
      );
      c.effect(() => c.systemPrompt.section({ name: 'teaching:' + name, order: 3, text: name }));
    },
  };

  return {
    r,
    projection,
    problem: entryListProblem,
    join: async (id, preset, parent) => {
      const handle = await ctx.agents.create({
        sessionId: id,
        setup: async (c) => {
          if (parent) r.composeFrom(c, parent.agent.ctx);
          else await r.mount(c, preset);
        },
      });
      const { agent } = handle;
      return {
        agent,
        tools: () => ctx.tools.getAll(agent).map((t) => t.name),
        choose: (name) => r.select(agent, name),
        selected: () => r.presetForSession(agent.session),
        length: () => agent.session.log.length,
        turn: () => agent.session.append('turn/start', { turn: 1 }),
        close: () => handle.dispose(),
      };
    },
    root: () => ctx.tools.getAll().map((t) => t.name),
  };
};
const course = async () => {
  const { Registry, entryListProblem, projection, displayText, flatten } = await import('../dist/ts/preset.js');
  const r = new Registry(
    { default: 'store' },
    { 'cordis:merch': { start: (config) => ({ tools: [config.tool], sections: ['teaching:' + config.tool] }) } }
  );
  close = () => r.close();
  return {
    r,
    projection,
    problem: entryListProblem,
    displayText,
    flatten,
    join: async (id, preset, parent) => {
      const binding = parent ? parent.agent.composeFrom() : r.mount(preset);
      let started = false;
      const events = [];
      return {
        agent: binding,
        tools: () => binding.tools(),
        choose: (name) =>
          binding.select(
            name,
            () => started,
            (value) => events.push(value)
          ),
        selected: () => binding.selected(),
        length: () => events.length,
        turn: () => {
          started = true;
        },
        close: () => binding.close(),
      };
    },
    root: () => [],
  };
};
const eq = assert.deepEqual;
try {
  const { r, join, projection, problem, root, displayText, flatten } = await (port === 'Original'
    ? original()
    : course());
  const rows = async () => (await r.remoteExportList()).presets;
  const all = () => r.inspectCompositions().map((v) => v.id);
  const scenarios = {
    async Shape() {
      for (const [item, want] of f.invalid) eq(problem(item), want);
      eq(problem(f.mixed.plugins), undefined);
      await assert.rejects(() => r.register({ id: '  ', plugins: [] }));
      await r.register(f.base);
      await assert.rejects(() => r.register(f.base));
    },
    async Roster() {
      await r.register(f.base);
      await r.register(f.alt);
      await r.register(f.mixed);
      eq(
        (await rows()).map((v) => [v.id, v.isDefault]),
        [
          ['gift', false],
          ['store', true],
          ['mixed', false],
        ]
      );
      eq(await r.resolve(), { id: 'store' });
      eq(await r.resolve('gift'), { id: 'gift' });
      const doc = await r.readDocument('store');
      eq([doc.agentPreset, doc.name, doc.description], ['store', 'Store', 'Browse shelves']);
      eq(parse(doc.content), f.base.plugins);
      await assert.rejects(() => r.readDocument('missing'), { code: 'agent-preset/not-found' });
    },
    async Invalid() {
      await r.register(f.base);
      await r.register(f.broken);
      const bad = await r.resolve('bad');
      eq(bad.broken, 'row 1 row 1 names no plugin (a "name" string is required)');
      eq((await rows()).find((v) => v.id === 'bad').broken, bad.broken);
      await assert.rejects(() => r.acquireScope('bad'), { code: 'agent-preset/invalid' });
      await assert.rejects(() => r.resolve('none'), { code: 'agent-preset/not-found' });
      eq((await r.compositionInventory()).find((v) => v.id === 'bad').rows, []);
      eq(all(), ['store']);
    },
    async Scope() {
      await r.register(f.base);
      await r.register(f.alt);
      const a = await join('first'),
        b = await join('second', 'gift'),
        child = await join('child', null, a);
      eq([a.tools(), b.tools(), child.tools(), root()], [['stock'], ['toy'], ['stock'], []]);
      eq(all().length, 2);
      await a.choose('gift');
      eq([a.tools(), child.tools()], [['toy'], ['stock']]);
      await a.close();
      await child.close();
      await b.close();
    },
    async Renew() {
      const off = await r.register(f.base);
      const first = await join('first');
      await off();
      eq(await rows(), []);
      eq(all(), ['store']);
      const child = await join('child', null, first);
      const off2 = await r.register(f.renew);
      await off();
      const fresh = await join('fresh');
      eq([first.tools(), child.tools(), fresh.tools()], [['stock'], ['stock'], ['price']]);
      eq(all().length, 2);
      await first.choose('store');
      eq(first.tools(), ['price']);
      eq(all().length, 2);
      await child.close();
      eq(all().length, 1);
      await off2();
      await first.close();
      await fresh.close();
      eq(all().length, 0);
    },
    async Lease() {
      const off = await r.register(f.base);
      const a = await r.acquireScope(),
        b = await r.acquireScope('store');
      assert.equal(a.key, b.key);
      await off();
      eq(all().length, 1);
      await a[Symbol.asyncDispose]();
      await a[Symbol.asyncDispose]();
      eq(all().length, 1);
      await b[Symbol.asyncDispose]();
      eq(all().length, 0);
    },
    async Select() {
      await r.register(f.base);
      await r.register(f.alt);
      const a = await join('first');
      eq(a.selected(), null);
      eq(await a.choose('store'), 'store');
      await a.choose('store');
      eq(a.length(), 1);
      await a.choose('gift');
      eq(a.selected(), 'gift');
      eq(a.length(), 2);
      a.turn();
      await assert.rejects(() => a.choose('store'), { code: 'agent-preset/locked' });
      eq(a.tools(), ['toy']);
      await a.close();
    },
    async Queue() {
      await r.register(f.base);
      await r.register(f.alt);
      const a = await join('first');
      const outcomes = await Promise.allSettled([a.choose('missing'), a.choose('gift'), a.choose('store')]);
      eq(
        outcomes.map((r) => r.status),
        ['rejected', 'fulfilled', 'fulfilled']
      );
      eq(outcomes[0].reason.code, 'agent-preset/not-found');
      eq(a.tools(), ['stock']);
      eq(a.selected(), 'store');
      eq(a.length(), 2);
      await a.close();
    },
    async Projection() {
      eq(projection.key, 'agentPreset');
      eq(projection.stateVersion, 1);
      eq(projection.init({}), null);
      let state = projection.init({ agentPreset: 'store' });
      eq(state, 'store');
      for (const event of f.events) state = projection.apply(state, event);
      eq(state, 'gift');
      eq(projection.wire.view(state), state);
    },
    async Inventory() {
      await r.register(f.mixed);
      const a = await join('one', 'mixed');
      eq(a.tools(), ['card']);
      const list = await r.compositionInventory();
      eq(list[0].rows, f.views);
      eq(
        r.inspectCompositions()[0].modules.map((x) => x.moduleName),
        ['cordis:merch']
      );
      eq(r.inspectCompositions()[0].leakedServices, []);
      await a.close();
    },
    async Services() {
      let disposed = 0;
      const Registry = r.constructor;
      const other = new Registry(
        {},
        {
          maker: {
            start: () => ({
              services: { price: 3 },
              close: () => {
                disposed++;
              },
            }),
          },
          use: { requires: ['price'], start: (_, services) => ({ tools: ['item' + services.price] }) },
        }
      );
      await assert.rejects(() => other.resolve(), { code: 'agent-preset/no-default' });
      await other.register({ id: 'incomplete', plugins: [{ name: 'use' }] });
      assert.ok((await other.resolve('incomplete')).broken);
      const off = await other.register({
        id: 'complete',
        plugins: [{ name: 'use' }, { name: 'maker', isolate: { price: true } }],
      });
      const scope = other.mount('complete');
      eq(scope.tools(), ['item3']);
      eq(scope.service('price'), 3);
      await off();
      eq(disposed, 0);
      await scope.close();
      eq(disposed, 1);
      await other.register({ id: 'leak', plugins: [{ name: 'maker' }] });
      assert.ok((await other.resolve('leak')).broken);
      eq(disposed, 2);
      await other.close();
    },
    async Display() {
      eq(
        displayText({ id: 'minimal' }, (k) => k),
        { name: 'presetMinimalName', description: 'presetMinimalDescription' }
      );
      eq(
        displayText({ id: 'minimal', name: 'Shop' }, (k) => k),
        { name: 'Shop' }
      );
      eq(
        displayText({ id: 'local', description: 'Description' }, (k) => k),
        { name: 'local', description: 'Description' }
      );
    },
    async Conditional() {
      const group = structuredClone(f.mixed.plugins);
      group[0].disabled = { __jsExpr: 'platform' };
      eq(
        flatten(group).map((v) => v.enabled),
        ['conditional', false]
      );
      group[0].disabled = true;
      eq(
        flatten(group).map((v) => v.enabled),
        [false, false]
      );
    },
  };
  await scenarios[method]();
  console.log('ok');
} finally {
  await close?.();
}
