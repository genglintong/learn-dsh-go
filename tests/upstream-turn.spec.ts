// Run this file inside the upstream git archive. The two tool bodies and the
// model are fixtures. The driver, scoped registry, session and projection are DSH.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { expect, it } from 'vitest';
import { Context } from '@deepseek-ai/cordis';
import AgentRegistry from '@deepseek-ai/dsh-agent';
import AgentLoop from '@deepseek-ai/dsh-agent-loop';
import { brandString } from '@deepseek-ai/dsh-brand';
import LlmRuntime, { createUserMessage, type StreamChunk, type ToolCallId } from '@deepseek-ai/dsh-llm';
import SessionStore, { type SessionId } from '@deepseek-ai/dsh-session';
import SessionProjectionRegistry from '@deepseek-ai/dsh-session-projection';
import SystemPrompt from '@deepseek-ai/dsh-system-prompt';
import * as NativeTools from '@deepseek-ai/dsh-tool-registry-native';
import { defineContentToolFixture } from '@deepseek-ai/dsh-tool-testkit';
import ToolRuntime from '@deepseek-ai/dsh-tools';
import { MockAdapter, textResponse } from './packages/core/agent-loop/tests/mock-adapter.ts';

type Example = {
  upstream: string;
  prompt: string;
  calls: { id: string; name: string; args: object }[];
  cases: {
    profile: string; visible: string[]; entered: string[];
    replies: { id: string; original: string; originalCode?: string }[];
  }[];
};
const sample: Example = JSON.parse(readFileSync(join(process.env.DSH_LESSON_ROOT!, 'tests/fixtures/turn.json'), 'utf8'));

function firstAnswer(): StreamChunk[] {
  const stream: StreamChunk[] = [];
  for (const [index, call] of sample.calls.entries()) {
    const id = brandString<ToolCallId>(call.id);
    const block = { type: 'tool-call' as const, id, name: call.name, arguments: JSON.stringify(call.args) };
    stream.push({ type: 'block-start', index, blockType: 'tool-call' }, { type: 'block-end', index, block });
  }
  return [...stream, { type: 'finish', reason: { kind: 'tool-calls' } }];
}

for (const row of sample.cases) {
  it('tracks two calls through the original loop, tool scope and next request · ' + row.profile, async () => {
    expect(sample.upstream).toBe(process.env.DSH_COMPARE_COMMIT);
    const adapter = new MockAdapter([firstAnswer(), textResponse('done')]);
    const ctx = new Context();
    await ctx.plugin(LlmRuntime);
    await ctx.plugin(SessionStore);
    await ctx.plugin(SessionProjectionRegistry);
    await ctx.plugin(SystemPrompt);
    await ctx.plugin(ToolRuntime);
    await ctx.plugin(NativeTools);
    await ctx.plugin(AgentRegistry);
    await ctx.plugin(AgentLoop, { agents: [] });
    ctx.llm.registerAdapter(['mock'], adapter);

    const entered: string[] = [];
    // Both definitions exist in the parent scope, even when one is masked.
    ctx.tools.register(defineContentToolFixture({
      name: 'catalog_total', description: 'Unit price is 7', parameters: { quantity: { type: 'number' } },
      async execute(args) {
        entered.push('catalog_total');
        return [{ type: 'text', text: 'total:' + Number(args.quantity) * 7 }];
      },
    }));
    ctx.tools.register(defineContentToolFixture({
      name: 'catalog_status', description: 'Check the catalog', parameters: {},
      async execute() {
        entered.push('catalog_status');
        return [{ type: 'text', text: 'catalog:ok' }];
      },
    }));

    const agent = await ctx.agentLoop.create(brandString<SessionId>('shop'), { provider: 'mock', model: 'mock' });
    if (row.profile === 'status-only') agent.ctx.tools.restrict({ deny: ['catalog_total'] });
    const idle = new Promise<void>(resolve => {
      const off = ctx.on('agent/status', ({ agent: current, status }) => {
        if (current === agent && status === 'idle') { off(); resolve(); }
      });
    });
    agent.followup(createUserMessage({ content: [{ type: 'text', text: sample.prompt }], source: { kind: 'user' } }));
    await idle;

    expect(adapter.requests).toHaveLength(2);
    for (const request of adapter.requests) expect(request.tools?.map(t => t.name)).toEqual(row.visible);
    const [first, second] = adapter.requests.map(r => r.messages.filter(m => m.role !== 'system'));
    expect(first).toMatchObject([{ role: 'user', content: [{ type: 'text', text: sample.prompt }] }]);
    expect(second).toMatchObject([
      ...first!,
      { role: 'assistant', content: sample.calls.map(c => ({
        type: 'tool-call', id: c.id, name: c.name, arguments: JSON.stringify(c.args),
      })) },
      ...row.replies.map(r => ({
        role: 'tool', toolCallId: r.id, isError: !!r.originalCode, content: [{ type: 'text', text: r.original }],
      })),
    ]);
    expect(entered).toEqual(row.entered);
    const events = agent.session.snapshotEvents();
    expect(events.filter(e => e.type === 'tool/call').map(e => e.data.callId)).toEqual(sample.calls.map(c => c.id));
    expect(events.filter(e => e.type === 'tool/result').map(e => [e.data.message.toolCallId, e.data.error?.code]))
      .toEqual(row.replies.map(r => [r.id, r.originalCode]));
    expect(events.filter(e => e.type === 'step/start')).toHaveLength(2);
    expect(events.filter(e => e.type === 'turn/end')).toHaveLength(1);
  });
}
