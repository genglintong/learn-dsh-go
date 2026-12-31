import assert from 'node:assert/strict';
import test from 'node:test';
import { readFile } from 'node:fs/promises';
import { createServer } from 'node:http';
import { resolve } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';

export function registerMCPContracts({ projectPorts, projectDeadline, withProject, projectCall, projectText, projectApproval }) {
  // MCP uses a real child or a loopback server. The model has no direct access to either.
  const mcpShop = resolve('examples/mcp-server.mjs');
  const shopPatch = (options = {}, flags = [], id = 'shop') =>
    '- insert:\n    - id: mcp-' +
    id +
    '\n      name: "@deepseek-ai/dsh-mcp-client"\n      config: ' +
    JSON.stringify({
      serverName: id,
      failOnStartupError: true,
      ...(options.transport ? {} : { transport: 'stdio', command: process.execPath, args: [mcpShop, ...flags] }),
      ...options,
    }) +
    '\n';
  const shopLoader = 'mcp__shop__load_tools',
    shopLookup = 'mcp__shop__lookup',
    shopLabel = 'mcp__shop__label_price_c0a67b5e8457';
  const shopResource = 'list_mcp_resources',
    shopTemplate = 'list_mcp_resource_templates',
    shopRead = 'read_mcp_resource';
  const shopNames = (r) => r.body.tools.map((t) => t.name).filter((name) => name.includes('mcp'));
  const shopSystem = (events) =>
    events()
      .filter((e) => e.type === 'system/message')
      .flatMap((e) => {
        const { content, source } = e.data.message;
        return source.sections
          .filter((s) => s.name.startsWith('mcp'))
          .map((s) => [s.name, s.order, content[s.contentIndex].text]);
      });
  const shopServers = [
    'mcp-resource-servers',
    3100,
    '## MCP resource servers\n\nUse list_mcp_resources, list_mcp_resource_templates, or read_mcp_resource with one of these names as the server argument: ["shop"].',
  ];
  const shopIntro = ['mcp:shop', 3100, '### MCP server: shop\n\nPrices are denominated in cents.'];
  const shopCatalog = [
    'mcp:shop:tools',
    3100,
    '### On-demand tools from MCP server shop\n\nThese tools are not in your tool list. Before calling one, load it with mcp__shop__load_tools.\n\n- label.price: Print the display label.\n- lookup: Give the cost of a pencil.',
  ];
  const shopLoad = (id, ...tools) => projectCall(id, shopLoader, { tools });
  const shopCost = (id, quantity) => projectCall(id, shopLookup, { quantity });
  const shopValues = (rows) =>
    rows.map((r) => [projectText(r), !!r.message.isError, r.error?.code ?? '', r.error?.name ?? '']);
  const shopError = (message, code = 'MCP_REQUEST_FAILED', name = 'McpToolError') => [
    'Error: ' + message,
    true,
    code,
    name,
  ];
  const shopUnknown = shopError('unknown tool "' + shopLookup + '"', 'UNKNOWN_TOOL', 'ToolNotFoundError');
  const shopOK = (text) => [text, false, '', ''];
  const shopPrice = {
    name: 'pencil',
    uri: 'shop://items/pencil',
    description: 'Price in cents',
    mimeType: 'text/plain',
  };
  const shopTerms = { name: 'terms', uri: 'shop://items/terms', mimeType: 'text/plain' };
  const shopRendered = (value) => shopOK('MCP server: shop\n' + JSON.stringify(value));
  const label = (id) => projectCall(id, shopLabel, {});
  const labelUnknown = shopError('unknown tool "' + shopLabel + '"', 'UNKNOWN_TOOL', 'ToolNotFoundError');
  async function publishNewListing({ batch, requests }, first) {
    assert.ok(shopNames(first).includes(shopLookup));
    assert.ok(shopNames(first).includes(shopLabel));
    assert.deepEqual(shopValues(await batch([shopCost('renew', 1)], 'observer')), [shopOK('amount=7')]);
    // The notification alone does not prove publication. Use another turn
    // until the old listing actually disappears from a model request.
    for (let i = 0; i < 10 && shopNames(requests.at(-1)).includes(shopLookup); i++) {
      await delay(30);
      await batch([projectCall('probe' + i, shopResource, { server: 'shop' })], 'observer');
    }
    assert.ok(!shopNames(requests.at(-1)).includes(shopLookup), 'listing was never published');
    const exact = (r) => r.body.tools.find((tool) => tool.name === shopLabel);
    assert.deepEqual(exact(requests.at(-1)), exact(first));
  }

  for (const port of projectPorts) {
    const checkMCP = (what, patch, run) =>
      test('SDK mcp ' + port[0] + ' ' + what, projectDeadline(port), async (t) =>
        withProject(t, port, patch, run, { modelSteps: 5 })
      );
    checkMCP(
      'native profiles reject missing tools with the SDK error class before dispatch',
      '- id: persistent-bash\n  disabled: false\n',
      async ({ batch, shutdown }) => {
        assert.deepEqual(shopValues(await batch([projectCall('unregistered', 'unregistered', {})])), [
          shopError('unknown tool "unregistered"', 'UNKNOWN_TOOL', 'ToolNotFoundError'),
        ]);
        await shutdown();
      }
    );

    checkMCP(
      'applies a runnable patch with relative arguments from the project root',
      async () => readFile('examples/mcp.patch.yml', 'utf8'),
      async ({ batch, shutdown }) => {
        assert.deepEqual(shopValues(await batch([shopCost('sample', 2)])), [shopOK('amount=14')]);
        await shutdown();
      }
    );
    checkMCP(
      'withdraws resource tools independently of the client namespace',
      shopPatch() + '- id: mcp-resources\n  disabled: true\n',
      async ({ batch, requests, events, shutdown }) => {
        const rows = await batch([shopCost('ok', 2), projectCall('off', shopResource, { server: 'shop' })]);
        assert.deepEqual(shopNames(requests[0]), [shopLabel, shopLookup]);
        assert.deepEqual(shopSystem(events), [shopIntro]);
        assert.deepEqual(shopValues(rows), [
          shopOK('amount=14'),
          shopError('unknown tool "' + shopResource + '"', 'UNKNOWN_TOOL', 'ToolNotFoundError'),
        ]);
        await shutdown();
      }
    );
    checkMCP(
      'sorts two independent server namespaces and isolates their loaded names',
      shopPatch({ toolLoading: 'on-demand' }, [], 'zulu') + shopPatch({ toolLoading: 'on-demand' }),
      async ({ invoke, events, requests, shutdown }) => {
        const rows = await invoke([
          [shopLoad('enable', 'lookup')],
          [shopCost('yes', 4), projectCall('no', 'mcp__zulu__lookup', { quantity: 4 })],
        ]);
        assert.deepEqual(shopValues(rows), [
          shopOK('Loaded: ' + shopLookup + '.'),
          shopOK('amount=28'),
          shopError('unknown tool "mcp__zulu__lookup"', 'UNKNOWN_TOOL', 'ToolNotFoundError'),
        ]);
        const sections = shopSystem(events);
        assert.deepEqual(
          sections.map((s) => s[0]),
          ['mcp-resource-servers', 'mcp:shop', 'mcp:shop:tools', 'mcp:zulu', 'mcp:zulu:tools']
        );
        assert.ok(sections[0][2].endsWith('["shop","zulu"].'));
        assert.ok(!shopNames(requests.at(-1)).includes('mcp__zulu__lookup'));
        await shutdown();
      }
    );
    checkMCP(
      'keeps model credentials out of the child, records the endpoint inheritance difference',
      shopPatch({}, ['isolation']),
      async ({ batch, shutdown }) => {
        assert.deepEqual(shopValues(await batch([shopCost('check', 1)])), [
          shopOK(port[0] === 'Original' ? 'endpoint only' : 'isolated'),
        ]);
        await shutdown();
      }
    );
    checkMCP(
      'projects resource links and diagnostics in order without raw audio or embedded resources',
      shopPatch({}, ['mixed']),
      async ({ batch, requests, events, shutdown }) => {
        assert.deepEqual(shopValues(await batch([shopCost('mixed', 1)])), [
          shopOK(
            'before\nResource link: terms (shop://items/terms)\n[audio result unsupported: audio/wav; raw audio data remains available to programmatic callers]\n[embedded resource unsupported; raw resource data remains available to programmatic callers]\nafter'
          ),
        ]);
        for (const marker of ['AAECAwQFBgcICQ==', 'private example body'])
          assert.ok(!JSON.stringify([requests, events()]).includes(marker));
        await shutdown();
      }
    );
    checkMCP(
      'times out only the stalled call and leaves the next call usable',
      shopPatch({ toolCallTimeoutMs: 160 }, ['no-reply']),
      async ({ batch, shutdown }) => {
        const rows = await batch([shopCost('stall', 1), shopCost('next', 2)]);
        assert.deepEqual(shopValues([rows[0]]), [
          shopError('MCP tool "lookup" failed: REQUEST_TIMEOUT: Request timed out', 'MCP_TIMEOUT'),
        ]);
        assert.deepEqual(shopValues(rows.slice(1)), [shopOK('amount=14')]);
        await shutdown();
      }
    );

    for (const [scenario, expected] of [
      ['modern', shopRendered({ ttlMs: 0, cacheScope: 'private', resources: [shopPrice, shopTerms] })],
      ['old-discovery', shopRendered({ resources: [shopPrice, shopTerms] })],
      ['stuck', shopRendered({ resources: [shopPrice] })],
      [
        'endless',
        shopError(
          'MCP resources/list failed: LIST_PAGINATION_EXCEEDED: resources/list: exceeded listMaxPages (64); server pagination did not terminate'
        ),
      ],
    ]) {
      checkMCP(
        'handles pagination and discovery for ' + scenario,
        shopPatch({}, [scenario]),
        async ({ batch, shutdown }) => {
          const rows = await batch([projectCall('all', shopResource, { server: 'shop' }), shopCost('next', 3)]);
          assert.deepEqual(shopValues(rows), [expected, shopOK('amount=21')]);
          await shutdown();
        }
      );
    }

    checkMCP(
      'starts stdio, publishes remote schemas and maps calls back to raw names',
      shopPatch({}, ['paged']),
      async ({ batch, requests, events, shutdown }) => {
        const out = await batch([
          shopCost('cost', 3),
          projectCall('label', shopLabel, {}),
          shopCost('zero', 0),
          shopCost('error', -2),
        ]);
        assert.deepEqual(shopNames(requests[0]), [shopTemplate, shopResource, shopLabel, shopLookup, shopRead]);
        const fn = requests[0].body.tools.find((t) => t.name === shopLookup);
        assert.equal(fn.description, 'Give the cost of a pencil.');
        assert.deepEqual(fn.input_schema, {
          type: 'object',
          properties: { quantity: { type: 'integer', description: 'Number of pencils' } },
          required: ['quantity'],
          additionalProperties: false,
        });
        assert.deepEqual(shopSystem(events), [shopServers, shopIntro]);
        assert.deepEqual(shopValues(out), [
          shopOK('amount=21'),
          shopOK('pencil\n7 cents'),
          shopError('quantity must be positive', 'MCP_TOOL_ERROR'),
          shopError('MCP tool "lookup" failed: JSON-RPC error -32602: bad quantity'),
        ]);
        await shutdown();
      }
    );
    checkMCP(
      'collects resource pages from a chosen cursor, reads templates and hides binary data on the model wire',
      shopPatch({}, ['no-tools']),
      async ({ batch, requests, events, shutdown }) => {
        const server = 'shop';
        const out = await batch([
          projectCall('all', shopResource, { server }),
          projectCall('next', shopResource, { server, cursor: 'page2' }),
          projectCall('templates', shopTemplate, { server }),
          projectCall('item', shopRead, { server, uri: shopPrice.uri }),
        ]);
        assert.deepEqual(shopNames(requests[0]), [shopTemplate, shopResource, shopRead]);
        assert.deepEqual(shopSystem(events), [shopServers, shopIntro]);
        assert.deepEqual(shopValues(out), [
          shopRendered({ resources: [shopPrice, shopTerms] }),
          shopRendered({ resources: [shopTerms] }),
          shopRendered({
            resourceTemplates: [{ name: 'item', uriTemplate: 'shop://items/{name}', mimeType: 'text/plain' }],
          }),
          shopRendered({
            contents: [
              { uri: shopPrice.uri, mimeType: 'text/plain', text: 'price=7' },
              {
                uri: shopPrice.uri,
                mimeType: 'application/octet-stream',
                blob: '[binary resource: 16 base64 characters; available to programmatic callers]',
              },
            ],
          }),
        ]);
        assert.ok(!JSON.stringify([requests, events()]).includes('AAECAwQFBgcICQ=='));
        await shutdown();
      }
    );
    checkMCP(
      'distinguishes a local argument error from a remote JSON-RPC failure',
      shopPatch(),
      async ({ batch, shutdown }) => {
        const server = 'shop';
        const out = await batch([
          projectCall('absent', shopResource, {}),
          projectCall('unknown', shopTemplate, { server: 'other' }),
          projectCall('uri', shopRead, { server }),
          projectCall('broken', shopRead, { server, uri: 'shop://missing' }),
          projectCall('cursor', shopResource, { server, cursor: 'page3' }),
        ]);
        const bad = (why) => shopError('invalid arguments: ' + why, 'INVALID_ARGS', 'ToolArgsError');
        assert.deepEqual(shopValues(out), [
          bad('missing required property "server"'),
          bad('server: MCP resource server "other" is unavailable in this agent\'s scope'),
          bad('missing required property "uri"'),
          shopError('MCP resources/read failed: JSON-RPC error -32002: item is missing'),
          shopError('MCP resources/list failed: JSON-RPC error -32602: unknown cursor'),
        ]);
        assert.ok(out.every((r) => !r.error?.reason));
        await shutdown();
      }
    );
    checkMCP(
      'an unadvertised resource list is empty while a URI can still be read',
      shopPatch({}, ['no-resources']),
      async ({ batch, shutdown }) => {
        const server = 'shop';
        const rows = await batch([
          projectCall('all', shopResource, { server }),
          projectCall('templates', shopTemplate, { server }),
          projectCall('terms', shopRead, { server, uri: shopTerms.uri }),
        ]);
        assert.deepEqual(shopValues(rows), [
          shopRendered({ resources: [] }),
          shopRendered({ resourceTemplates: [] }),
          shopRendered({ contents: [{ uri: shopTerms.uri, text: 'sample terms' }] }),
        ]);
        await shutdown();
      }
    );
    checkMCP(
      'load validates the entire list before mutation and the current batch stays frozen',
      shopPatch({ toolLoading: 'on-demand' }),
      async ({ invoke, batch, requests, events, shutdown }) => {
        const rows = await invoke([
          [shopLoad('bad', 'lookup', 'other')],
          [shopCost('before', 2)],
          [shopLoad('add', 'lookup', 'lookup'), shopCost('same', 3)],
          [shopCost('after', 4)],
        ]);
        assert.deepEqual(shopValues(rows), [
          shopError('MCP server shop does not offer "other"; use names from its on-demand tool list', '', ''),
          shopUnknown,
          shopOK('Loaded: ' + shopLookup + '.'),
          shopUnknown,
          shopOK('amount=28'),
        ]);
        assert.deepEqual(
          requests.map((r) => shopNames(r).includes(shopLookup)),
          [false, false, false, true, true]
        );
        assert.deepEqual(shopSystem(events), [shopServers, shopIntro, shopCatalog]);
        const again = await batch([
          shopLoad('load', 'lookup', 'label.price'),
          shopLoad('empty'),
          projectCall('wrong', shopLoader, { tools: [1] }),
        ]);
        assert.deepEqual(shopValues(again), [
          shopOK('Loaded: ' + shopLabel + '.\nAlready loaded: ' + shopLookup + '.'),
          shopError(shopLoader + ' requires at least one tool name', '', ''),
          shopError('invalid arguments: "tools[0]" must be a string', 'INVALID_ARGS', 'ToolArgsError'),
        ]);
        assert.deepEqual(shopValues(await batch([shopCost('other', 1)], 'another')), [shopUnknown]);
        await shutdown();
      }
    );
    checkMCP(
      'validates successful structured output independently of the text and the error flag',
      shopPatch({}, ['schema']),
      async ({ batch, shutdown }) => {
        const rows = await batch([
          shopCost('ok', 1),
          shopCost('wrong', 8),
          shopCost('missing', 9),
          shopCost('failed', 0),
        ]);
        const invalid = (why) =>
          shopError('Tool "lookup" returned an invalid MCP result: ' + why, 'MCP_INVALID_RESULT');
        assert.deepEqual(shopValues(rows), [
          shopOK('amount=7'),
          invalid('structured content does not match the output schema: data/total must be integer'),
          invalid('the tool has an output schema but returned no structured content'),
          shopError('quantity must be positive', 'MCP_TOOL_ERROR'),
        ]);
        await shutdown();
      }
    );
    checkMCP(
      'refreshes the tool list without dropping unrelated calls or duplicating system guidance',
      shopPatch({}, ['change']),
      async ({ batch, events, requests, shutdown }) => {
        assert.deepEqual(shopValues(await batch([shopCost('empty', -1), shopCost('renew', 1)])), [
          shopOK('(lookup returned no model-visible content)'),
          shopOK('amount=7'),
        ]);
        let after;
        for (let i = 0; i < 10; i++) {
          await delay(30);
          const rows = await batch([projectCall('label' + i, shopLabel, {})]);
          assert.deepEqual(shopValues(rows), [shopOK('pencil\n7 cents')]);
          if (!shopNames(requests.at(-1)).includes(shopLookup)) {
            after = shopNames(requests.at(-1));
            break;
          }
        }
        assert.deepEqual(after, [shopTemplate, shopResource, shopLabel, shopRead]);
        assert.deepEqual(shopSystem(events), [shopServers, shopIntro]);
        assert.deepEqual(shopValues(await batch([shopCost('withdrawn', 3)])), [shopUnknown]);
        await shutdown();
      }
    );

    test('SDK mcp ' + port[0] + ' checks the exact offered definition when a listing changes before the model replies',
      projectDeadline(port), async (t) => {
        // Two sessions share one shop. Hold the first response, never the
        // event loop, and wait for the second session to observe publication.
        const sent = Promise.withResolvers();
        const resume = Promise.withResolvers();
        await withProject(t, port, shopPatch({}, ['change', 'count-labels']) + shopPatch({}, [], 'backup'),
          async ({ invoke, batch, requests, shutdown }) => {
            const unaffected = projectCall('other-shop', 'mcp__backup__lookup', { quantity: 3 });
            const old = invoke([shopCost('old-cost', 3), label('old-label'), unaffected], 'old');
            let results;
            try {
              const first = await Promise.race([sent.promise, old.then(() => assert.fail('missing model request'))]);
              await publishNewListing({ batch, requests }, first);
            } finally {
              resume.resolve();
              results = await old;
            }
            assert.deepEqual(shopValues(results), [shopUnknown, labelUnknown, shopOK('amount=21')]);
            const reply = requests.at(-1).body.messages.at(-1).content.filter(b => b.type === 'tool_result');
            assert.deepEqual(reply.map(b => [b.tool_use_id, !!b.is_error]), [
              ['old-cost', true], ['old-label', true], ['other-shop', false],
            ]);
            assert.deepEqual(shopValues(await batch([label('fresh')], 'old')), [shopOK('label #1')]);
            await shutdown();
          }, {
            modelSteps: 5,
            async beforeProjectCalls(calls, body) {
              if (calls[0]?.id !== 'old-cost') return;
              sent.resolve({ body });
              await resume.promise;
            },
          });
      });

    if (port[0] !== 'Original' || process.env.DSH_TEST_APPROVAL_HOOK) {
      test('SDK mcp ' + port[0] + ' lets pre-execution policy deny stale and unknown names without running a tool',
        projectDeadline(port), async (t) => {
          const sent = Promise.withResolvers();
          const resume = Promise.withResolvers();
          const patch = async (root) => (await projectApproval(root, port, true, {
            matcher: '^(' + shopLabel + '|not_registered)$', decision: 'deny',
          })) + shopPatch({}, ['change', 'count-labels']);
          await withProject(t, port, patch, async ({ invoke, batch, events, requests, shutdown }) => {
            const old = invoke([label('old-label'), projectCall('absent', 'not_registered', {})], 'old');
            let results;
            try {
              const first = await Promise.race([sent.promise, old.then(() => assert.fail('missing model request'))]);
              await publishNewListing({ batch, requests }, first);
            } finally {
              resume.resolve();
              results = await old;
            }
            assert.deepEqual(results.map(r => r.error?.code), ['HOOK_DENIED', 'HOOK_DENIED']);
            assert.deepEqual(events('old').filter(e => e.type === 'hook/result').map(e => e.data.decision),
              ['deny', 'deny']);
            await shutdown();
          }, {
            modelSteps: 5,
            async beforeProjectCalls(calls, body) {
              if (calls[0]?.id !== 'old-label') return;
              sent.resolve({ body });
              await resume.promise;
            },
          });
        });
      test('SDK mcp ' + port[0] + ' checks the exact offered definition a second time after approval',
        projectDeadline(port), async (t) => {
          const patch = async (root) => (await projectApproval(root, port, true, { matcher: '^' + shopLabel + '$' })) +
            shopPatch({}, ['change', 'count-labels']);
          await withProject(t, port, patch, async ({ sdk, batch, invoke, requests, events, shutdown }) => {
            async function approve(id, whileWaiting) {
              const mark = sdk.frames.length;
              const pending = invoke([label(id)]);
              const early = pending.then(() => assert.fail('label completed before approval'));
              const signal = AbortSignal.any([t.signal, AbortSignal.timeout(5000)]);
              let ask;
              while (!(ask = sdk.frames.slice(mark).find(m => m.method === 'approval/request'))) {
                await Promise.race([delay(10, undefined, { signal }), early]);
              }
              try {
                assert.equal(ask.params.callId, id);
                if (whileWaiting) await whileWaiting();
              } finally {
                sdk.reply(ask.id, { result: { outcome: 'allowed-once' } });
              }
              return shopValues(await pending);
            }
            const old = await approve('review', () => publishNewListing({ batch, requests }, requests[0]));
            assert.deepEqual(old, [labelUnknown]);
            assert.deepEqual(await approve('fresh'), [shopOK('label #1')]);
            assert.equal(events().filter(e => e.type === 'approval/decided').length, 2);
            await shutdown();
          }, { modelSteps: 5, approvalRequests: true });
        });
    }

    checkMCP(
      'finishes a body already dispatched while its MCP definition is replaced',
      shopPatch({}, ['hold-label', 'count-labels']),
      async ({ invoke, requests, shutdown }) => {
        let done = false;
        const pending = invoke([label('started')], 'old').finally(() => { done = true; });
        try {
          // Only the first label request can trigger this change. Wait for
          // the new listing and prove the original body is still running.
          let published = false;
          for (let i = 0; i < 12 && !published; i++) {
            await invoke([projectCall('observe' + i, shopResource, { server: 'shop' })], 'observer');
            published = !shopNames(requests.at(-1)).includes(shopLookup);
            if (!published) await delay(30);
          }
          assert.ok(published, 'waiting for a full new listing');
          assert.equal(done, false);
          assert.deepEqual(shopValues(await invoke([label('release')], 'observer')), [shopOK('label #2')]);
          assert.deepEqual(shopValues(await pending), [shopOK('label #1')]);
        } finally {
          await shutdown();
          await pending;
        }
      }
    );
    checkMCP(
      'forgets a withdrawn on-demand name in every session before the name returns',
      shopPatch({ toolLoading: 'on-demand' }, ['change', 'restore']),
      async ({ batch, requests, shutdown }) => {
        for (const id of ['first', 'second']) {
          const rows = await batch([shopLoad('open-' + id, 'lookup', 'label.price')], id);
          assert.deepEqual(shopValues(rows), [shopOK('Loaded: ' + shopLookup + ', ' + shopLabel + '.')]);
        }
        assert.deepEqual(shopValues(await batch([shopCost('renew', 1)], 'first')), [shopOK('amount=7')]);
        for (let i = 0; i < 10 && shopNames(requests.at(-1)).includes(shopLookup); i++) {
          await delay(30);
          await batch([projectCall('wait' + i, shopResource, { server: 'shop' })], 'first');
        }
        assert.ok(!shopNames(requests.at(-1)).includes(shopLookup), 'missing withdrawal');
        assert.ok(shopNames(requests.at(-1)).includes(shopLabel), 'surviving name was lost');
        assert.deepEqual(shopValues(await batch([label('restore')], 'first')), [shopOK('pencil\n7 cents')]);
        for (const id of ['first', 'second']) {
          let added;
          for (let i = 0; i < 10; i++) {
            const [result] = await batch([shopLoad('restore-' + id + i, 'lookup')], id);
            if (!result.message.isError) {
              added = result;
              break;
            }
            assert.match(projectText(result), /does not offer "lookup"/);
            await delay(30);
          }
          assert.ok(added, 'listing did not return');
          assert.deepEqual(shopValues([added]), [shopOK('Loaded: ' + shopLookup + '.')]);
          assert.deepEqual(shopValues(await batch([shopCost('after-' + id, 3)], id)), [shopOK('amount=21')]);
        }
        await shutdown();
      }
    );
    checkMCP(
      'excess instructions publish no partial server or tools',
      shopPatch({ maxInstructionBytes: 9 }),
      async ({ batch, requests, events, shutdown }) => {
        assert.deepEqual(shopValues(await batch([shopCost('cost', 1)])), [shopUnknown]);
        assert.deepEqual(shopNames(requests[0]), []);
        assert.deepEqual(shopSystem(events), []);
        await shutdown();
      }
    );
    for (const target of projectPorts) {
      checkMCP(
        'to ' + target[0] + ' reopens V4 tool results without restoring a loaded capability',
        shopPatch({ toolLoading: 'on-demand' }),
        async ({ invoke, shutdown, open, requests }) => {
          assert.deepEqual(shopValues(await invoke([[shopLoad('load', 'lookup')], [shopCost('initial', 2)]])), [
            shopOK('Loaded: ' + shopLookup + '.'),
            shopOK('amount=14'),
          ]);
          await shutdown();
          const cold = await open(target);
          try {
            await cold.resume();
            const result = await cold.invoke([
              [shopCost('notyet', 1)],
              [shopLoad('again', 'lookup')],
              [shopCost('ready', 3)],
            ]);
            assert.deepEqual(shopValues(result), [
              shopUnknown,
              shopOK('Loaded: ' + shopLookup + '.'),
              shopOK('amount=21'),
            ]);
            assert.ok(JSON.stringify(requests.at(-1).body.messages).includes('amount=14'));
            await cold.shutdown();
          } finally {
            await cold.sdk.close();
          }
        }
      );
    }
  }

  for (const port of projectPorts)
    for (const [modern, streaming] of [
      [false, false],
      [false, true],
      [true, false],
      [true, true],
    ]) {
      test(
        'SDK mcp ' +
          port[0] +
          ' performs Streamable HTTP ' +
          (modern ? 'modern ' : 'legacy ') +
          (streaming ? 'SSE' : 'JSON') +
          ' with scoped requests and negotiated version',
        projectDeadline(port),
        async (t) => {
          const { createShop } = await import('../examples/mcp-server.mjs');
          const serve = createShop(modern ? ['modern'] : []),
            methods = [];
          let version = '',
            wrongScope = false;
          const server = createServer(async (req, res) => {
            if (req.method === 'GET') {
              res.writeHead(405);
              res.end();
              return;
            }
            if (req.method === 'DELETE') {
              res.writeHead(204);
              res.end();
              return;
            }
            if (req.method !== 'POST') {
              res.writeHead(404);
              res.end();
              return;
            }
            let buf = '';
            for await (const chunk of req) buf += chunk;
            const data = JSON.parse(buf);
            methods.push(data.method);
            if (modern) {
              if (
                req.headers['mcp-protocol-version'] !== '2026-07-28' ||
                req.headers['mcp-method'] !== data.method ||
                req.headers['mcp-session-id'] !== undefined ||
                data.params?._meta?.['io.modelcontextprotocol/protocolVersion'] !== '2026-07-28'
              )
                wrongScope = true;
              if (data.method === 'tools/call' && req.headers['mcp-name'] !== 'lookup') wrongScope = true;
              if (data.method === 'resources/read' && req.headers['mcp-name'] !== shopTerms.uri) wrongScope = true;
            } else if (data.method === 'server/discover') {
              if (req.headers['mcp-protocol-version'] !== '2026-07-28' || req.headers['mcp-method'] !== data.method)
                wrongScope = true;
            } else if (data.method === 'initialize') {
              version = data.params.protocolVersion;
              res.setHeader('Mcp-Session-Id', 'example-scope');
            } else if (
              req.headers['mcp-session-id'] !== 'example-scope' ||
              req.headers['mcp-protocol-version'] !== version
            )
              wrongScope = true;
            const reply = serve(data);
            if (!reply) {
              res.writeHead(202);
              res.end();
              return;
            }
            if (streaming) {
              res.writeHead(200, { 'content-type': 'text/event-stream' });
              res.write(': opening\r\n\r\nevent: message\r\nda');
              res.end('ta: ' + JSON.stringify(reply) + '\r\n\r\n');
            } else {
              res.writeHead(200, { 'content-type': 'application/json' });
              res.end(JSON.stringify(reply));
            }
          });
          await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
          try {
            await withProject(
              t,
              port,
              shopPatch({
                transport: 'streamable-http',
                url: 'http://127.0.0.1:' + server.address().port + '/mcp',
              }),
              async ({ batch, shutdown }) => {
                const rows = await batch([
                  shopCost('qty', 2),
                  projectCall('terms', shopRead, { server: 'shop', uri: shopTerms.uri }),
                ]);
                assert.deepEqual(shopValues(rows), [
                  shopOK('amount=14'),
                  shopRendered({
                    ...(modern ? { ttlMs: 0, cacheScope: 'private' } : {}),
                    contents: [{ uri: shopTerms.uri, text: 'sample terms' }],
                  }),
                ]);
                if (modern) assert.deepEqual(methods.slice(0, 2), ['server/discover', 'tools/list']);
                else {
                  assert.deepEqual(methods.slice(0, 4), [
                    'server/discover',
                    'initialize',
                    'notifications/initialized',
                    'tools/list',
                  ]);
                  assert.equal(version, '2025-11-25');
                }
                assert.equal(wrongScope, false);
                await shutdown();
              }
            );
          } finally {
            server.closeAllConnections();
            await new Promise((resolve) => server.close(resolve));
          }
        }
      );
    }

  for (const port of projectPorts)
    for (const scenario of ['expired tool', 'expired resource', 'ambiguous failure', 'invalid session']) {
      test('SDK mcp ' + port[0] + ' reconnect policy for ' + scenario, projectDeadline(port), async (t) => {
        const { createShop } = await import('../examples/mcp-server.mjs');
        let serve,
          starts = 0,
          attempts = 0,
          executed = 0;
        const method = scenario === 'expired resource' ? 'resources/read' : 'tools/call';
        const server = createServer(async (req, res) => {
          if (req.method !== 'POST') {
            res.writeHead(req.method === 'DELETE' ? 204 : 405);
            res.end();
            return;
          }
          let buf = '';
          for await (const chunk of req) buf += chunk;
          const msg = JSON.parse(buf);
          if (msg.method === 'server/discover') {
            serve = createShop();
          }
          if (msg.method === 'initialize') {
            starts++;
            res.setHeader('Mcp-Session-Id', 'example-scope-' + starts);
          }
          if (msg.method === method) {
            attempts++;
            if (attempts === 1) {
              const status = scenario === 'ambiguous failure' ? 503 : scenario === 'invalid session' ? 400 : 404;
              res.writeHead(status, { 'content-type': 'text/plain' });
              res.end(status === 400 ? 'session not initialized' : 'request refused');
              return;
            }
            executed++;
          }
          const reply = serve(msg);
          if (!reply) {
            res.writeHead(202);
            res.end();
            return;
          }
          res.writeHead(200, { 'content-type': 'application/json' });
          res.end(JSON.stringify(reply));
        });
        await new Promise((resolve) => server.listen(0, '127.0.0.1', resolve));
        try {
          const patch = shopPatch({
            transport: 'streamable-http',
            url: 'http://127.0.0.1:' + server.address().port + '/mcp',
            reconnect: { initialDelayMs: 20, maxDelayMs: 100, maxAttempts: 2 },
          });
          await withProject(t, port, patch, async ({ batch, shutdown }) => {
            const call =
              scenario === 'expired resource'
                ? projectCall('one', shopRead, { server: 'shop', uri: shopTerms.uri })
                : shopCost('one', 2);
            const rows = await batch([call]);
            if (scenario === 'expired resource' || scenario === 'ambiguous failure') {
              assert.equal(rows[0].message.isError, true);
              assert.equal(attempts, 1);
              assert.equal(executed, 0);
              if (scenario === 'expired resource') {
                assert.equal(rows[0].error?.code, 'MCP_SERVER_UNAVAILABLE');
                for (let i = 0; i < 30 && starts < 2; i++) await delay(20);
                assert.equal(starts, 2);
              } else {
                assert.equal(starts, 1);
              }
            } else {
              assert.deepEqual(shopValues(rows), [shopOK('amount=14')]);
              assert.deepEqual([starts, attempts, executed], [2, 2, 1]);
            }
            await shutdown();
          });
        } finally {
          server.closeAllConnections();
          await new Promise((resolve) => server.close(resolve));
        }
      });
    }
}
