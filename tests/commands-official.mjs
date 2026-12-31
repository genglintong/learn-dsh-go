import { component } from './official-component.mjs';
import { commandScenario } from './commands-scenario.mjs';
import assert from 'node:assert/strict';
const get = (name) => component(process.env.DSH_TEST_COMMAND_ROOT, name);
const [{ Context }, { default: Store }, { default: Commands }, Feedback, Compact, Goal, Download] =
  await Promise.all(
    [
      'cordis',
      'dsh-session',
      'dsh-commands',
      'dsh-command-feedback',
      'dsh-command-compact',
      'dsh-command-goal',
      'dsh-session-log-export',
    ].map(get)
  );
const ctx = new Context();
const installed = [];
try {
  installed.push(await ctx.plugin(Store), await ctx.plugin(Commands));
  const session = ctx.sessions.create('files');
  const agent = { id: session.id, session };
  // Use real command definitions. Only their backends are empty in this fixture.
  for (const [name, service] of Object.entries({
    compaction: { compactNow: async () => null },
    connection: {
      fetch: {
        register() {
          return () => {};
        },
      },
    },
    goals: { get: () => undefined },
  })) {
    ctx.provide(name);
    ctx.set(name, service);
  }
  for (const factory of [Compact, Goal, Download, Feedback]) installed.push(await ctx.plugin(factory));
  const redacted = (value) => {
    if (!value?.text?.startsWith('Feedback recorded for session ')) return value;
    assert.ok(value.text.includes('\nAnonymous user: '));
    return { ...value, text: 'Feedback recorded.' };
  };
  const cancelled = AbortSignal.abort(new Error('cancelled'));
  await assert.rejects(ctx.commands.execute(agent, '/goal', [], cancelled), /cancelled/);
  await commandScenario({
    list: () => ctx.commands.list(agent),
    execute: async (line, attachments = []) => {
      const value = await ctx.commands.execute(agent, line, attachments, new AbortController().signal);
      return value ? { ...value, result: redacted(value.result) } : null;
    },
    record: (params) => ctx.sessionFeedback.record(params),
    events: () => session.snapshotEvents().map(({ type, data }) => ({ type, data: redacted(data) })),
  });
  const { createScope } = await get('dsh-scope');
  let scope;
  installed.push(
    await ctx.plugin(
      Object.assign(
        (inner) => {
          scope = createScope(inner, agent);
        },
        { inject: ['commands'] }
      )
    )
  );
  scope.ctx.commands.register({
    name: 'goal',
    description: 'local',
    handler: () => ({ kind: 'success', text: 'local' }),
  });
  assert.equal(ctx.commands.list(agent).find((row) => row.name === 'goal').definitionId, undefined);
  assert.equal(
    ctx.commands.list({ id: 'other' }).find((row) => row.name === 'goal').definitionId,
    '@deepseek-ai/dsh-command-goal'
  );
  assert.equal((await ctx.commands.execute(agent, '/goal', [], new AbortController().signal)).result.text, 'local');
  await scope.dispose();
  assert.equal(
    ctx.commands.list(agent).find((row) => row.name === 'goal').definitionId,
    '@deepseek-ai/dsh-command-goal'
  );
  await installed.pop().dispose();
  await installed.pop().dispose();
  assert.ok(!ctx.commands.list(agent).some((d) => d.name === 'feedback'));
} finally {
  for (const effect of installed.reverse()) await effect.dispose();
}
