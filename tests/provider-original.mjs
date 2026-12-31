import { imageID, png } from './image-fixtures.mjs';
import { component } from './official-component.mjs';
import { createInterface } from 'node:readline';
const [{ Context }, runtime, auth, provider] = await Promise.all(
  ['cordis', 'dsh-llm', 'dsh-deepseek-auth', 'dsh-llm-deepseek-account'].map((name) =>
    component(process.env.DSH_TEST_AUTH_ROOT, name)
  )
);
const baseURL = process.env.DSH_ACCOUNT_BASE_URL;
if (!/^http:\/\/127\.0\.0\.1:\d+\/anthropic$/.test(baseURL)) throw new Error('require loopback');
const name = 'deepseek-account';
const ctx = new Context();
const revoked = new AbortController();
let access = process.env.DSH_ACCOUNT_ACCESS_TOKEN;
try {
  await ctx.plugin(runtime.LlmRuntime);
  const data = Buffer.from(png, 'base64');
  const ref = { attachmentId: imageID(png), mediaType: 'image/png', width: 1, height: 1, bytes: data.length };
  ctx.provide('attachments', {
    imageHostPath: () => undefined,
    async readImageRequest(attachment) {
      return { ...ref, attachment, data, variantId: imageID(png), depth: 'uchar', space: 'srgb', hasAlpha: true };
    },
  });
  let report;
  ctx.provide('deepseekAccount', {
    registerRunningTaskReport(fn) {
      report = fn;
      return () => {
        report = undefined;
      };
    },
    async resolveRequestCredential(dest) {
      if (!access || new URL(dest).origin !== new URL(baseURL).origin) return;
      return {
        headers: { 'x-dsh-auth-token': access },
        revoked: revoked.signal,
        reject: async () => {
          access = undefined;
          revoked.abort();
        },
      };
    },
  });
  const interrupted = [];
  const agents = [
    ['running', name],
    ['idle', name],
    ['running', 'deepseek-official'],
    ['running', null],
  ].map(([status, provider], i) => ({
    status,
    session: { requestContext: () => (provider ? { provider } : undefined) },
    cancel: (reason, options) => interrupted.push([i, reason, options]),
  }));
  ctx.provide('agents', { list: () => agents });
  await ctx.plugin(auth.default);
  await ctx.plugin(provider, {
    baseURL,
    modelOverrides: { 'store-chat': { contextWindow: 12000, description: 'Shop prices' } },
  });
  async function act(id) {
    if (id === 'tasks') {
      const busy = report?.();
      ctx.emit('deepseek-account/signed-out');
      agents[0].status = 'idle';
      return [busy, report?.(), interrupted];
    }
    if (id === 'models') return (await ctx.llm.listModels(name)).map((m) => m.id);
    if (id === 'description')
      return (await ctx.llm.listModels(name)).find((m) => m.id === 'store-chat')?.description;
    if (id === 'info') {
      const m = await ctx.llm.resolveModelInfo(name, 'store-chat');
      return [m.context.contextWindow, m.defaultMaxTokens, m.inputModalities];
    }
    try {
      const messages =
        id === 'image' ? [{ role: 'user', content: [1, 2].map(() => ({ type: 'image', attachment: ref })) }] : [];
      if (id === 'image') id = 'deepseek-flash';
      const options = {};
      const count = ['add', 'drop', 'again'].indexOf(id) + 1;
      if (count) {
        id = 'store-chat';
        const schema = (name) => ({ name, description: 'price', parameters: { type: 'object', properties: {} } });
        const base = schema('catalog_status'),
          extra = schema('catalog_total');
        options.tools = count === 2 ? [base] : [base, extra];
        options.toolHistory = { tools: [base], updates: [] };
        messages.push({ role: 'system', content: [{ type: 'text', text: 'first store rule' }] });
        for (let i = 0; i < count; i++) {
          const messageId = 'u' + i;
          messages.push(
            { role: 'user', content: [{ type: 'text', text: 'basket price' }] },
            ...(i === 0 ? [{ role: 'system', content: [{ type: 'text', text: 'second store rule' }] }] : []),
            {
              role: 'developer',
              id: messageId,
              source: { kind: 'tool-registry' },
              content: [{ type: i === 1 ? 'tool-removal' : 'tool-addition', toolName: extra.name }],
            }
          );
          options.toolHistory.updates.push({ messageId, additions: i === 1 ? [] : [extra] });
          if (i + 1 < count)
            messages.push({
              role: 'assistant',
              id: 'a' + i,
              source: { kind: 'model', provider: name, model: id },
              content: [{ type: 'text', text: 'done' }],
            });
        }
      }
      const assembler = new runtime.BlockAssembler();
      for await (const chunk of ctx.llm.stream({ provider: name, model: id, messages, ...options }))
        assembler.push(chunk);
      return assembler.finish?.failure?.code ?? 'ok';
    } catch (e) {
      return e?.code ?? 'error';
    }
  }
  for await (const line of createInterface({ input: process.stdin }))
    process.stdout.write(JSON.stringify(await act(line)) + '\n');
} finally {
  await ctx.fiber.dispose();
}
