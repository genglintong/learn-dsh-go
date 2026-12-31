import { component } from './official-component.mjs';
import { definitions, checkpointScenario } from './projection-scenario.mjs';

const [{ Context }, sessions, projections, storage, json, domain, cache] = await Promise.all(
  [
    'cordis',
    'dsh-session',
    'dsh-session-projection',
    'dsh-storage',
    'dsh-storage-json',
    'dsh-storage-domain',
    'dsh-session-projection-cache',
  ].map((n) => component(process.env.DSH_TEST_STORAGE_ROOT, n))
);
const ctx = new Context(),
  effects = [];
try {
  for (const [plugin, config] of [
    [sessions.default],
    [projections.default],
    [storage.default],
    [json, { root: process.cwd() }],
    [domain, { backend: 'json' }],
    [cache.default, { writeEveryEvents: 200, writeIntervalMs: 5000 }],
  ])
    effects.push(await ctx.plugin(plugin, config));
  const c = ctx.sessionProjectionCache,
    r = ctx.sessionProjections;
  for (const def of definitions) await r.register(def);
  const table = ctx.storageDomain.get('session_projcache').table('sessions');
  await checkpointScenario({
    put: (id, row) => table.put(id, row),
    view: (...args) => c.cachedSnapshot(...args),
    predecessor: (...args) => c.cachedPredecessorTitle(...args),
    restore: (...args) => r.restore(...args),
    floor: (rows) => r.restoreFloor(rows),
    hydrate: (header, inheritedEventCount, events) =>
      c.hydratePrepared({ header, id: header.id, inheritedEventCount }, events),
    cold: (...args) => c.coldSnapshot(...args),
  });
} finally {
  for (const handle of effects.reverse()) await handle.dispose();
}
