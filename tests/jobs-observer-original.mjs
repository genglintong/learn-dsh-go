import { component } from './official-component.mjs';
import { observeScenario } from './job-observer-scenario.mjs';
const get = (name) => component(process.env.DSH_TEST_JOBS_ROOT, name);
const [{ Context }, { default: Store }, { default: LocalJobs }] = await Promise.all(
  ['cordis', 'dsh-session', 'dsh-jobs-local'].map(get)
);
const ctx = new Context(),
  effects = [];
try {
  effects.push(await ctx.plugin(Store));
  const agents = new Map(['A', 'B'].map((id) => [id, { id, ctx, session: ctx.sessions.create(id) }]));
  ctx.provide('agents');
  ctx.set('agents', agents);
  effects.push(await ctx.plugin(LocalJobs, { retainBytes: 8, settledRetainBytes: 4 }));
  const jobs = ctx.jobs,
    detach = jobs.attachController('lesson');
  try {
    await observeScenario(
      {
        subscribe: (...args) => jobs.events.subscribe(...args),
        readAt: (...args) => jobs.readAt(...args),
        remove: (...args) => jobs.remove(...args),
        wait: (id, owner) => jobs.wait(id, 1000, owner),
        consume: (...args) => jobs.read(...args),
        shutdown: () => effects.pop().dispose(),
        kill: (...args) => jobs.kill(...args),
        open(owner) {
          let handle, finish;
          const id = jobs.start({
            owner,
            kind: 'workflow',
            label: 'sum',
            run(h) {
              handle = h;
              h.updateProgress('opening');
              h.append('a', { channel: 'log' });
              return {
                done: new Promise((r) => (finish = r)),
                cancel() {
                  finish({ status: 'killed' });
                },
              };
            },
          });
          return { id, handle, finish };
        },
      },
      process.argv[2]
    );
  } finally {
    detach();
  }
} finally {
  for (const e of effects.reverse()) await e.dispose();
}
