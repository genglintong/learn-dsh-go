import assert from 'node:assert/strict';

// The same observations on the real command service and both lesson controllers.
// Only synthetic text is admitted. No anonymous identifiers leave the reference process.
export async function commandScenario({ list, execute, record, events }) {
  const catalog = await list();
  const names = ['compact', 'export', 'feedback', 'goal'];
  assert.deepEqual(
    catalog.filter((d) => names.includes(d.name)),
    [
      {
        definitionId: '@deepseek-ai/dsh-command-compact',
        name: 'compact',
        description: 'Compact older conversation history',
      },
      {
        definitionId: '@deepseek-ai/dsh-session-log-export',
        name: 'export',
        description: 'Download this Session log as a ZIP archive',
      },
      {
        definitionId: '@deepseek-ai/dsh-command-feedback',
        name: 'feedback',
        description: 'Record feedback about this session',
        input: { hint: '<text>' },
      },
      {
        definitionId: '@deepseek-ai/dsh-command-goal',
        name: 'goal',
        description: 'Set or view the goal for a long-running task',
        input: { hint: '[<objective>|clear|edit <objective>|pause|resume]', attachments: true },
      },
    ]
  );
  const logs = () => events().filter((e) => ['command/run', 'command/done', 'feedback/record'].includes(e.type));
  for (const line of [' /goal', '/目标', '/GOAL', '/goal\u00a0edit', '/export:dir', '/unlisted', '/', 'hello']) {
    assert.equal(await execute(line), null);
  }
  assert.equal(logs().length, 0);
  const ids = new Set();
  for (const [line, kind, text, image] of [
    [
      '/goal',
      'success',
      'No goal is currently set.\nUsage: /goal [<objective>|clear|edit <objective>|pause|resume]',
    ],
    ['/compact', 'success', 'No compactable history yet.'],
    ['/compact \tmore\n', 'error', 'Usage: /compact (no arguments)'],
    ['/export \r\n', 'success', 'Session log download requested.'],
    ['/export ./price.zip', 'error', 'The Web /export command does not accept a path.'],
    ['/export', 'error', '/export does not accept attachments', true],
    ['/feedback  \t', 'error', 'Feedback text is required. Usage: /feedback <text>'],
    ['/feedback \tprice 42\n', 'error', '/feedback does not accept attachments', true],
    ['/feedback \tprice 42\n', 'success', 'Feedback recorded.'],
  ]) {
    const before = logs().length;
    const { commandId, result } = await execute(line, image ? [{ type: 'image' }] : []);
    assert.match(commandId, /^cmd-[0-9a-f]{8}-[0-9]+$/);
    assert.equal(ids.has(commandId), false);
    ids.add(commandId);
    assert.deepEqual(result, { kind, text });
    const name = line.slice(1).split(/\s/)[0];
    const delta = logs()
      .slice(before)
      .map(({ type, data }) => [type, data]);
    assert.deepEqual(delta, [
      [
        'command/run',
        {
          commandId,
          name,
          ...(name === 'feedback' ? {} : { args: line.slice(name.length + 1) }),
          source: { kind: 'user' },
        },
      ],
      ...(name === 'feedback' && kind === 'success' ? [['feedback/record', { text: 'price 42' }]] : []),
      ['command/done', { commandId, kind, text }],
    ]);
  }
  const before = logs().length;
  assert.deepEqual(await record({ sessionId: 'missing', text: 'not admitted' }), {
    ok: false,
    error: { code: 'session-not-found', sessionId: 'missing' },
  });
  for (const entry of [
    { text: '   ' },
    { category: 'instruction-following' },
    { text: '  units? ', category: 'task-result' },
  ]) {
    assert.deepEqual(await record({ sessionId: 'files', ...entry }), { ok: true, value: { recorded: true } });
  }
  assert.deepEqual(
    logs()
      .slice(before)
      .map(({ type, data }) => [type, data]),
    [
      ['feedback/record', {}],
      ['feedback/record', { category: 'instruction-following' }],
      ['feedback/record', { text: 'units?', category: 'task-result' }],
    ]
  );
  assert.ok(!events().some((e) => e.type === 'turn/start' || e.type === 'user/message'));
}
