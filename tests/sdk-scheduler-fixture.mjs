import { App } from '../dist/ts/app.js';
import { serveSDK } from '../dist/ts/sdk.js';
import { loadSDKConfig } from '../dist/ts/sdk-model-catalog.js';
import { maxParallelToolCalls } from '../dist/ts/sdk-tool-scheduler.js';
import { Journal } from '../dist/ts/store.js';
import { Registry } from '../dist/ts/tools.js';

const toolURL = new URL(process.env.DSH_TEST_TOOL_URL);
if (toolURL.protocol !== 'http:' || toolURL.hostname !== '127.0.0.1' || !toolURL.port) {
  throw new Error('invalid_fixture_url');
}
let bSettled = false;

function fixtureTool(name, concurrencySafe) {
  return {
    definition: { type: 'function', function: {
      name, description: 'Run a loopback scheduler fixture', parameters: {
        type: 'object', properties: { id: { type: 'string' } }, required: ['id'], additionalProperties: false,
      },
    } },
    concurrencySafe,
    run: () => undefined,
    async runContext(args, signal) {
      if (Object.keys(args).length !== 1 || typeof args.id !== 'string' || !/^[a-z][a-z0-9-]{0,15}$/.test(args.id)) return undefined;
      const id = args.id;
      let notice;
      const onAbort = () => {
        notice = fetch(new URL(`/abort/${id}`, toolURL)).then(response => response.arrayBuffer()).catch(() => {});
      };
      signal.addEventListener('abort', onAbort, { once: true });
      try {
        const response = await fetch(new URL(`/run/${id}`, toolURL));
        const text = await response.text();
        if (id === 'b') bSettled = true;
        return response.ok ? text : undefined;
      } finally {
        signal.removeEventListener('abort', onAbort);
        await notice;
      }
    },
  };
}

const dynamic = fixtureTool('fixture_dynamic', () => {
  if (bSettled) return true;
  void fetch(new URL('/classify/c', toolURL)).then(response => response.arrayBuffer()).catch(() => {});
  return false;
});
const registry = new Registry('', [fixtureTool('fixture_parallel', true), fixtureTool('fixture_exclusive'), dynamic]);
const journal = new Journal(process.env.DSH_STORE);
const limit = maxParallelToolCalls(process.env.DSH_MAX_PARALLEL_TOOL_CALLS);
const config = await loadSDKConfig([]);
await serveSDK(model => new App(model, registry, 4, 'demo', journal, process.env.DSH_AUDIT === '1', limit),
  journal.root, config);
