import { realpathSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import { createInterface } from 'node:readline';

const price = { uri: 'shop://items/pencil', name: 'pencil', mimeType: 'text/plain', description: 'Price in cents' };
const terms = { uri: 'shop://items/terms', name: 'terms', mimeType: 'text/plain' };
const catalog = [
  {
    name: 'lookup',
    description: 'Give the cost of a pencil.',
    inputSchema: {
      type: 'object',
      properties: { quantity: { type: 'integer', description: 'Number of pencils' } },
      required: ['quantity'],
      additionalProperties: false,
    },
  },
  {
    name: 'label.price',
    description: 'Print the display label.',
    inputSchema: { type: 'object', properties: {}, additionalProperties: false },
  },
];
export function createShop(flags = []) {
  const options = new Set(flags);
  let labels = 0;
  let releaseLabel;
  let ready = false,
    changed = false;
  const text = (value) => ({ type: 'text', text: value });
  return function respond(request, notify = () => {}) {
    const { id, method, params = {} } = request;
    if (method === 'notifications/initialized') ready = true;
    if (id === undefined) return;
    const accept = (result) => ({
      jsonrpc: '2.0',
      id,
      result: options.has('modern')
        ? {
            resultType: 'complete',
            ...(method === 'tools/call' ? {} : { ttlMs: 0, cacheScope: 'private' }),
            ...result,
          }
        : result,
    });
    const refuse = (code, message) => ({ jsonrpc: '2.0', id, error: { code, message } });
    if (method === 'server/discover' && options.has('modern')) {
      ready = true;
      return accept({
        supportedVersions: ['2026-07-28'],
        capabilities: { tools: {}, resources: {} },
        instructions: 'Prices are denominated in cents.',
      });
    }
    if (method === 'server/discover' && options.has('old-discovery')) return accept({ capabilities: {} });
    if (!options.has('modern') && !ready && method !== 'initialize') return refuse(-32001, 'initialize first');
    switch (method) {
      case 'initialize':
        return accept({
          protocolVersion: params.protocolVersion,
          serverInfo: { name: 'pencil-counter', version: '1' },
          capabilities: {
            ...(!options.has('no-tools') ? { tools: { listChanged: true } } : {}),
            ...(!options.has('no-resources') ? { resources: {} } : {}),
          },
          instructions: 'Prices are denominated in cents.',
        });
      case 'ping':
        return accept({});
      case 'tools/list': {
        let tools = changed ? catalog.slice(1) : catalog;
        if (options.has('paged'))
          return accept(
            params.cursor ? { tools: tools.slice(1) } : { tools: tools.slice(0, 1), nextCursor: 'more' }
          );
        if (options.has('schema'))
          tools = [
            {
              ...tools[0],
              outputSchema: { type: 'object', properties: { total: { type: 'integer' } }, required: ['total'] },
            },
            ...tools.slice(1),
          ];
        return accept({ tools });
      }
      case 'resources/list':
        if (options.has('stuck')) return accept({ resources: [price], nextCursor: 'same' });
        if (options.has('endless'))
          return accept({ resources: [price], nextCursor: String(Number(params.cursor ?? 0) + 1) });
        if (!params.cursor) return accept({ resources: [price], nextCursor: 'page2' });
        if (params.cursor === 'page2') return accept({ resources: [terms] });
        return refuse(-32602, 'unknown cursor');
      case 'resources/templates/list':
        return accept({
          resourceTemplates: [{ name: 'item', uriTemplate: 'shop://items/{name}', mimeType: 'text/plain' }],
        });
      case 'resources/read':
        if (params.uri === price.uri)
          return accept({
            contents: [
              { uri: price.uri, mimeType: 'text/plain', text: 'price=7' },
              { uri: price.uri, mimeType: 'application/octet-stream', blob: 'AAECAwQFBgcICQ==' },
            ],
          });
        if (params.uri === terms.uri) return accept({ contents: [{ uri: terms.uri, text: 'sample terms' }] });
        return refuse(-32002, 'item is missing');
      case 'tools/call': {
        if (params.name === 'label.price') {
          // The first call has entered its body. Its reply is held until a
          // second call arrives on the same connection after republication.
          if (options.has('hold-label') && !changed) {
            changed = true;
            const pending = accept({ content: [text('label #' + ++labels)] });
            releaseLabel = () => notify(pending);
            notify({ jsonrpc: '2.0', method: 'notifications/tools/list_changed' });
            return;
          }
          if (releaseLabel) {
            releaseLabel();
            releaseLabel = undefined;
          }
          if (changed && options.has('restore')) {
            changed = false;
            notify({ jsonrpc: '2.0', method: 'notifications/tools/list_changed' });
          }
          if (options.has('count-labels')) return accept({ content: [text('label #' + ++labels)] });
          return accept({ content: [text('pencil'), text('7 cents')] });
        }
        if (params.name !== 'lookup') return refuse(-32601, 'unsupported tool');
        const n = params.arguments?.quantity;
        if (options.has('isolation')) {
          const isolated = !process.env.DEEPSEEK_API_KEY && !process.env.DSH_STORE;
          return accept({
            content: [
              text(
                !isolated
                  ? 'unexpected credential or store'
                  : process.env.DEEPSEEK_BASE_URL
                    ? 'endpoint only'
                    : 'isolated'
              ),
            ],
          });
        }
        if (options.has('no-reply') && n === 1) return;
        if (options.has('mixed'))
          return accept({
            content: [
              text('before'),
              { type: 'resource_link', name: 'terms', uri: terms.uri },
              { type: 'audio', mimeType: 'audio/wav', data: 'AAECAwQFBgcICQ==' },
              { type: 'resource', resource: { uri: price.uri, text: 'private example body' } },
              text('after'),
            ],
          });
        if (options.has('change') && n === 1) {
          changed = true;
          notify({ jsonrpc: '2.0', method: 'notifications/tools/list_changed' });
        }
        if (n === -2) return refuse(-32602, 'bad quantity');
        if (n === -1) return accept({ content: [] });
        if (n === 0) return accept({ isError: true, content: [text('quantity must be positive')] });
        return accept({
          content: [text('amount=' + n * 7)],
          ...(options.has('schema') && n !== 9 ? { structuredContent: { total: n === 8 ? 'bad' : n * 7 } } : {}),
        });
      }
      default:
        return refuse(-32601, 'unsupported method');
    }
  };
}
if (process.argv[1] && import.meta.url === pathToFileURL(realpathSync(process.argv[1])).href) {
  const respond = createShop(process.argv.slice(2));
  const send = (message) => process.stdout.write(JSON.stringify(message) + '\n');
  const lines = createInterface({ input: process.stdin, crlfDelay: Infinity });
  for await (const line of lines) {
    if (!line.trim()) continue;
    const response = respond(JSON.parse(line), send);
    if (response) send(response);
  }
}
