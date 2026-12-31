import assert from 'node:assert/strict';
import test from 'node:test';
import { execFile } from 'node:child_process';
import {
  mkdir,
  mkdtemp,
  readFile,
  realpath,
  rm,
  symlink,
  writeFile,
  access,
  readdir,
} from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { parse } from 'yaml';
import Ajv2020 from 'ajv/dist/2020.js';

const minimal = '@deepseek-ai/dsh-sdk-minimal';
const tag = { tag: 'tag:yaml.org,2002:js', resolve: (value) => ({ __jsExpr: value }) };
const rows = (text) => parse(text, { customTags: [tag] }) ?? [];
const missing = (path) => assert.rejects(access(path), { code: 'ENOENT' });
const readJSON = async (file) => JSON.parse(await readFile(file, 'utf8'));
const templates = {
  'sdk-minimal': [37, 0],
  headless: [104, 1],
  sdk: [124, 1],
  acp: [104, 1],
  web: [221, 1],
};

export async function inHome(t, [language, bin, base], check) {
  const root = await realpath(await mkdtemp(join(tmpdir(), 'dsh-launcher-')));
  const home = join(root, 'dsh'),
    cwd = join(root, 'work');
  const dir = (name) => join(home, 'profiles', name);
  const put = async (file, data) => {
    await mkdir(resolve(file, '..'), { recursive: true });
    await writeFile(file, typeof data === 'string' ? data : JSON.stringify(data));
  };
  const custom = async (name, bundles = []) =>
    put(join(dir(name), 'package.json'), { name, private: true, dsh: { profile: { bundles } } });
  const run = (args, extra = {}, input = '', [target, command, params] = [language, bin, base]) =>
    new Promise((done, reject) => {
      const child = execFile(
        resolve(command),
        [...params.map((p) => resolve(p)), ...args],
        {
          cwd,
          timeout: target === 'Original' ? 25000 : 5000,
          maxBuffer: 4 << 20,
          signal: t.signal,
          env: {
            HOME: root,
            PATH: process.env.PATH,
            DSH_HOME: home,
            DSH_AGENTS_HOME: join(root, 'agents'),
            DSH_TELEMETRY_DISABLED: '1',
            TMPDIR: root,
            TEMP: root,
            TMP: root,
            ...extra,
          },
        },
        (e, out, err) => {
          if (e && (!Number.isInteger(e.code) || e.signal || e.killed))
            return reject(new Error('launcher did not exit normally'));
          done({ code: e?.code ?? 0, out, err });
        }
      );
      child.stdin.on('error', () => {});
      child.stdin.end(input);
    });
  try {
    await mkdir(cwd);
    await check({ run, home, dir, cwd, custom, put, root });
    await missing(join(home, 'sessions'));
  } finally {
    await rm(root, { recursive: true, force: true });
  }
}

export function registerLauncher(ports) {
  for (const profile of Object.keys(templates)) {
    test(
      'CLI launcher compare complete ' + profile + ' declarations with the same working directory',
      { timeout: ports.length === 3 ? 45000 : 10000 },
      (t) =>
        inHome(t, ports[0], async ({ run, dir, home, put }) => {
          await put(
            join(dir(profile), 'cordis.patch.yml'),
            '- id: tool-fs\n  config: {read: true, write: false}\n'
          );
          await put(join(home, 'cordis.patch.yml'), '- id: tool-fs\n  config: {readImage: true}\n');
          for (const mode of ['--dump-config', '--dump-config-schema']) {
            let baseline;
            for (const port of ports) {
              const { out, err, code } = await run([profile, mode], {}, '', port);
              const view = {
                code,
                err,
                origins: out.split('\n').filter((line) => line.startsWith('# == ')),
                data: mode === '--dump-config' ? rows(out) : JSON.parse(out),
              };
              assert.ok(view.data);
              if (baseline) compareFields(baseline, view, profile + ' ' + port[0] + ' ' + mode);
              else baseline = view;
            }
          }
        })
    );
  }
  for (const port of ports) {
    const language = port[0];
    const scenario = (title, check) =>
      test(
        'CLI launcher ' + language + ' ' + title,
        { timeout: language === 'Original' ? 60000 : 10000 },
        (t) => inHome(t, port, check)
      );
    scenario('initializes the profile before rejecting a malformed application overlay',
      async ({ run, dir, put, cwd, home }) => {
        const file = join(cwd, 'broken.yml');
        await put(file, '[');
        const result = await run(['--profile', 'sdk-minimal', '--patch', file]);
        assert.equal(result.code, 1);
        assert.deepEqual((await readdir(dir('sdk-minimal'))).sort(),
          ['cordis.patch.yml', 'cordis.yml', 'package.json', 'pnpm-workspace.yaml']);
        assert.deepEqual((await readJSON(join(dir('sdk-minimal'), 'package.json'))).dsh.profile.bundles,
          ['@deepseek-ai/dsh-sdk-minimal']);
        assert.equal(await readFile(file, 'utf8'), '[');
        await missing(join(home, 'storages'));
        await missing(join(home, 'sessions'));
      });
    for (const [name, [count, code]] of Object.entries(templates)) {
      scenario(name + ' shipped rows and schema', async ({ run, dir }) => {
        const raw = await run(['--dump-default-config', '--profile=' + name]);
        assert.equal(raw.code, 0);
        const actual = rows(raw.out);
        assert.equal(actual.length, count);
        assert.equal(raw.err, '');
        assert.ok(raw.out.startsWith('# == @deepseek-ai/dsh-'));
        assert.ok(raw.out.includes('!!js'));
        const storageID = name === 'sdk-minimal' ? 'sessions' : 'session-persistence-jsonl';
        assert.equal(actual.find((x) => x.id === storageID).config.root.__jsExpr, "dshHomePath('sessions')");
        assert.deepEqual(rows(await readFile(join(dir(name), 'cordis.yml'), 'utf8')), []);
        const schema = await run([name, '--dump-config-schema']);
        assert.equal(schema.code, code);
        const doc = JSON.parse(schema.out),
          info = doc['x-cordis'];
        assert.equal(info.complete, !code);
        assert.equal(info.profile, name);
        assert.equal(info.patchSchema, '#/$defs/patchList');
        assert.deepEqual(
          info.entries.map(({ id, name }) => ({ id, name })),
          actual.map(({ id, name }) => ({ id, name }))
        );
        assert.ok(
          info.entries.every(
            (e, i) => e.path === '/' + i && Object.hasOwn(doc.$defs, e.configRef.split('/').pop())
          )
        );
        assert.equal(
          info.entries.filter((e) => e.status === 'partial').length,
          [0, 1, 2, 1, 5][Object.keys(templates).indexOf(name)]
        );
        assert.equal(schema.err.includes('warning'), !!code);
      });
    }
    scenario(
      'priority, groups, symbolic values and origins',
      async ({ run, cwd, home, dir, custom, put }) => {
        await custom('shop');
        const local = join(dir('shop'), 'cordis.patch.yml'),
          common = join(home, 'cordis.patch.yml');
        const one = join(cwd, 'first.yml'),
          two = join(cwd, 'last.yml');
        await put(
          local,
          `- insert:
    - id: shop
      name: cordis:group
      group: true
      config:
        - id: price
          name: ./tools/quote here.js
          config: {unit: 7, old: true}
    - id: info
      name: note
      config: {x: !!js "process.env.LAUNCH_TEST_VALUE"}
`
        );
        await put(common, '- id: price\n  config: {unit: 9}\n- id: no-row\n  disabled: true\n');
        await put(one, '- id: price\n  config: {unit: 9}\n');
        await put(
          two,
          '- id: price\n  config: {unit: 12}\n- id: shop\n  insert: [{id: count, name: ../count.js}]\n- id: count\n  disabled: true\n'
        );
        const response = await run(
          ['--patch=first.yml', '--profile', 'shop', '--patch', 'last.yml', '--dump-config'],
          { LAUNCH_TEST_VALUE: 'must-stay-symbolic' }
        );
        assert.equal(response.code, 0);
        assert.ok(!response.out.includes('must-stay-symbolic'));
        const [shop, info] = rows(response.out);
        assert.deepEqual(shop.config[0].config, { unit: 12 });
        assert.equal(shop.config[0].name, pathToFileURL(join(dir('shop'), 'tools/quote here.js')).href);
        assert.equal(shop.config[1].name, pathToFileURL(resolve(cwd, '../count.js')).href);
        assert.equal(shop.config[1].disabled, true);
        assert.deepEqual(info.config.x, { __jsExpr: 'process.env.LAUNCH_TEST_VALUE' });
        assert.deepEqual(
          response.out.split('\n').filter((x) => x.startsWith('# == ')),
          ['# == ' + local + ', patched by ' + common + ', ' + two, '# == ' + local]
        );
        assert.equal(response.err.split('not found').length, 2);
        assert.equal(response.err.includes(common), true);
      }
    );
    scenario('default ignores invalid layers, required overlay fails', async ({ run, dir, home, put }) => {
      const path = join(dir('sdk-minimal'), 'cordis.patch.yml');
      await put(path, '- id: [broken');
      await put(join(home, 'cordis.patch.yml'), 'not-a-list');
      const bad = await run(['sdk-minimal', '--dump-config']);
      assert.equal(bad.code, 1);
      assert.equal(bad.out, '');
      const clean = await run(['sdk-minimal', '--dump-default-config']);
      assert.equal(clean.code, 0);
      assert.equal(rows(clean.out).length, 37);
      assert.equal(await readFile(path, 'utf8'), '- id: [broken');
      await put(path, '[]');
      assert.equal((await run(['sdk-minimal', '--dump-config'])).code, 1);
      await put(join(home, 'cordis.patch.yml'), '[]');
      assert.equal((await run(['sdk-minimal', '--dump-config', '--patch', 'absent.yml'])).code, 1);
    });
    scenario('fresh template, no inherited patch, disk round trip', async ({ run, dir, custom, put }) => {
      await custom('rescue');
      const previous = join(dir('rescue'), 'previous');
      await put(previous, 'old');
      await put(join(dir('sdk-minimal'), 'cordis.patch.yml'), 'broken: [');
      const cloned = await run(['rescue', '--from-default-profile=sdk-minimal', '--dump-config']);
      assert.equal(cloned.code, 0);
      await missing(previous);
      assert.deepEqual((await readJSON(join(dir('rescue'), 'package.json'))).dsh.profile, {
        bundles: [minimal],
      });
      const patch = join(dir('rescue'), 'cordis.patch.yml');
      await put(patch, '- id: sessions\n  config: {compression: zstd}\n');
      const saved = await run(['--profile=rescue', '--dump-config']);
      assert.equal(rows(saved.out).find((row) => row.id === 'sessions').config.compression, 'zstd');
      assert.equal((await run(['rescue', '--from-default-profile', 'no-template', '--dump-config'])).code, 1);
      assert.ok((await readFile(patch, 'utf8')).includes('zstd'));
    });
    for (const [label, args] of Object.entries({
      duplicate: ['sdk', '--profile=sdk'],
      incompatible: ['sdk', '--dump-config', '--dump-config-schema'],
      defaultOverlay: ['sdk', '--dump-default-config', '--patch=x'],
      application: ['sdk', '--dump-config', '--help'],
      emptyOverlay: ['sdk', '--patch=', '--dump-config'],
      reserved: ['DeSkToP', '--dump-config'],
      replaceShipped: ['SDK', '--from-default-profile', 'acp', '--dump-config'],
      unsafe: ['../lost', '--dump-config'],
      missing: ['unlisted', '--dump-config'],
      noSelector: ['--patch', 'file', 'headless', '--dump-config'],
    }))
      scenario('reject ' + label + ' before boot', async ({ run, home }) => {
        const r = await run(args);
        assert.equal(r.code, 1);
        assert.equal(r.out, '');
        assert.ok(r.err.length > 0);
        await missing(join(home, 'profiles', 'sdk', 'cordis.yml'));
      });
    scenario('help and version exit before initialization', async ({ run, home }) => {
      for (const option of ['--version', '-V']) {
        const v = await run([option]);
        assert.equal(v.code, 0);
        assert.equal(v.out.trim(), '0.2.3-alpha.3');
      }
      const usage = await run(['--help']);
      assert.equal(usage.code, 0);
      assert.match(usage.out, /--dump-config-schema/);
      assert.match(usage.out, /--from-default-profile/);
      await missing(join(home, 'profiles'));
    });
    scenario('bundle order, migration and unavailable layers', async ({ custom, dir, put, run }) => {
      const base = '@deepseek-ai/dsh-base',
        web = '@deepseek-ai/dsh-web-app',
        headless = '@deepseek-ai/dsh-headless';
      await custom('headless', [base, web, headless]);
      const migrated = await run(['headless', '--dump-default-config']);
      assert.equal(migrated.code, 0);
      const list = async (name) => (await readJSON(join(dir(name), 'package.json'))).dsh.profile.bundles;
      assert.deepEqual(await list('headless'), [base, headless]);
      const customOrder = [headless, web, base];
      await custom('headless', customOrder);
      assert.equal((await run(['headless', '--dump-default-config'])).code, 0);
      assert.deepEqual(await list('headless'), customOrder);
      await custom('shop', [
        'price-bundle',
        '@deepseek-ai/dsh-personalized-recommendations',
        'gone-bundle',
        'closed-bundle',
      ]);
      const root = join(dir('shop'), 'node_modules', 'price-bundle');
      await put(join(root, 'package.json'), {
        name: 'price-bundle',
        version: '1.0.0',
        dsh: { bundle: { patch: ['first.yml', 'nested/second.yml'] } },
      });
      await put(
        join(root, 'first.yml'),
        '- insert: [{id: price, name: "@deepseek-ai/dsh-sdk-app", config: {profile: list}}]\n'
      );
      await put(
        join(root, 'nested', 'second.yml'),
        '- id: price\n  config: {profile: retail}\n- insert: [{id: delivery, name: ./delivery.js}]\n'
      );
      const rejected = join(dir('shop'), 'node_modules', 'closed-bundle');
      await put(join(rejected, 'package.json'), {
        name: 'closed-bundle',
        version: '1.0.0',
        dsh: { bundle: { patch: 'hidden.yml', platforms: ['aix'] } },
      });
      await put(join(rejected, 'hidden.yml'), '- insert: [{id: surprise, name: unexpected}]\n');
      await put(join(dir('shop'), 'cordis.patch.yml'), '- id: price\n  disabled: true\n');
      const out = await run(['shop', '--dump-default-config']);
      assert.equal(out.code, 0);
      assert.deepEqual(await list('shop'), ['price-bundle', 'gone-bundle', 'closed-bundle']);
      assert.ok(out.err.length > 0);
      assert.deepEqual(rows(out.out), [
        { id: 'price', name: '@deepseek-ai/dsh-sdk-app', config: { profile: 'retail' } },
        { id: 'delivery', name: pathToFileURL(join(root, 'nested', 'delivery.js')).href },
      ]);
      assert.deepEqual(
        out.out.split('\n').filter((s) => s.startsWith('# == ')),
        ['# == price-bundle']
      );
      const effective = await run(['shop', '--dump-config']);
      assert.equal(rows(effective.out)[0].disabled, true);
      await put(join(root, 'nested', 'second.yml'), '[');
      const broken = await run(['shop', '--dump-default-config']);
      assert.equal(broken.code, 0);
      assert.deepEqual(rows(broken.out), []);
    });
    scenario(
      'reset loader root, ignore stale children and retain siblings',
      async ({ custom, dir, put, run, cwd }) => {
        await custom('basket');
        const loader = join(dir('basket'), 'cordis.yml'),
          patch = join(dir('basket'), 'cordis.patch.yml');
        await put(loader, '- {id: stale, name: expired}\n');
        await put(
          patch,
          '- insert: [{id: items, name: "cordis:group", group: true, config: [{id: abc, name: apple}]}, {id: back, name: bag}]\n'
        );
        const mutation =
          '- id: items\n  config: [{id: xyz, name: pear}]\n- id: abc\n  disabled: true\n- id: xyz\n  disabled: true\n- id: back\n  name: gift\n  disabled: true\n';
        await put(join(cwd, 'edit.yml'), mutation);
        const result = await run(['basket', '--dump-config', '--patch', 'edit.yml']);
        assert.equal(result.code, 0);
        assert.deepEqual(rows(result.out), [
          {
            id: 'items',
            name: 'cordis:group',
            group: true,
            config: [{ id: 'xyz', name: 'pear', disabled: true }],
          },
          { id: 'back', name: 'bag' },
        ]);
        assert.equal(await readFile(join(cwd, 'edit.yml'), 'utf8'), mutation);
        assert.deepEqual(rows(await readFile(loader, 'utf8')), []);
        assert.ok(result.err.includes('mismatch'));
        const missing = await run([
          'basket',
          '--patch',
          'edit.yml',
          '--patch',
          'not-here.yml',
          '--dump-config',
        ]);
        assert.equal(missing.code, 1);
        assert.equal(missing.out, '');
      }
    );
    scenario('validate entry and patch schemas with real consumers', async ({ custom, put, dir, run }) => {
      await custom('types');
      const server = '@deepseek-ai/dsh-sdk-jsonrpc-server',
        app = '@deepseek-ai/dsh-sdk-app';
      await put(
        join(dir('types'), 'cordis.patch.yml'),
        JSON.stringify([
          {
            insert: [
              { id: 'x', name: app },
              { id: 'x', name: server },
              { name: 'cordis:include', disabled: true },
              { name: '@deepseek-ai/dsh-session-persistence-jsonl', disabled: true },
            ],
          },
        ])
      );
      const result = await run(['types', '--dump-config-schema']);
      assert.equal(result.code, 0);
      const doc = JSON.parse(result.out);
      const ajv = new Ajv2020({ strict: false, validateFormats: false });
      const validate = ajv.compile(doc);
      assert.ok(
        validate([
          { name: server, config: { startupWaitMs: 0 } },
          { name: 'cordis:include', disabled: true },
        ])
      );
      assert.ok(!validate([{ name: server, config: { startupWaitMs: -1 } }]));
      assert.ok(!validate([{ name: 'cordis:group', group: true, disabled: true }]));
      assert.ok(!validate([{ name: '@deepseek-ai/dsh-session-persistence-jsonl' }]));
      assert.ok(validate([{ name: '@deepseek-ai/dsh-session-persistence-jsonl', disabled: true }]));
      const patches = ajv.compile({ $defs: doc.$defs, $ref: doc['x-cordis'].patchSchema });
      assert.ok(patches([{ id: 'x', config: { startupWaitMs: 10 } }]));
      assert.ok(!patches([{ id: 'x', config: { startupWaitMs: -1 } }]));
      assert.ok(!patches([{ id: 'x', name: server, config: { startupWaitMs: 1.5 } }]));
      assert.ok(patches([{ id: 'x', name: app, config: { startupWaitMs: -1 } }]));
      assert.ok(patches([{ id: 'x', insert: [{ name: app }] }]));
    });
    scenario(
      'include recursion stack permits siblings and local patches',
      async ({ custom, put, dir, run }) => {
        await custom('stack');
        const root = dir('stack'),
          inc = (path) => ({ name: 'cordis:include', config: { path } });
        const initial = inc('sub/leaf.json');
        initial.config.patches = [{ id: 'line', disabled: true }];
        await put(join(root, 'cordis.patch.yml'), [
          { insert: [initial, inc('sub/leaf.json'), { name: 'cordis:include', disabled: true }] },
        ]);
        await put(join(root, 'sub', 'leaf.json'), [{ id: 'line', name: '@deepseek-ai/dsh-sdk-app' }]);
        const first = await run(['stack', '--dump-config-schema']);
        assert.equal(first.code, 0);
        assert.deepEqual(
          JSON.parse(first.out)['x-cordis'].entries.map((x) => x.path),
          ['/0', '/0/include/0', '/1', '/1/include/0', '/2']
        );
        await put(join(root, 'sub', 'leaf.json'), [inc('loop.yml')]);
        await put(join(root, 'sub', 'loop.yml'), '- name: cordis:include\n  config: {path: leaf.json}\n');
        const next = await run(['stack', '--dump-config-schema']);
        assert.equal(next.code, 1);
        const info = JSON.parse(next.out)['x-cordis'];
        assert.ok(!info.complete);
        assert.ok(info.diagnostics.some((n) => n.level === 'error' && n.path?.startsWith('/0/include/0')));
        assert.ok(info.entries.some((x) => x.path === '/2'));
      }
    );
    scenario(
      'unknown declaration leaves a usable document and an error',
      async ({ custom, put, dir, run }) => {
        await custom('unknown');
        await put(join(dir('unknown'), 'cordis.patch.yml'), [
          {
            insert: [
              { id: 'a', name: 'cordis:no-such-plugin' },
              { id: 'b', name: '@deepseek-ai/dsh-sdk-app' },
            ],
          },
        ]);
        const schema = await run(['unknown', '--dump-config-schema']);
        assert.equal(schema.code, 1);
        const info = JSON.parse(schema.out)['x-cordis'];
        assert.equal(info.complete, false);
        assert.deepEqual(
          info.entries.map((x) => x.status),
          ['error', 'schema']
        );
        assert.equal(info.entries[0].configRef, '#/$defs/unknownConfig');
        assert.ok(info.diagnostics.some((n) => n.level === 'error' && n.path === '/0'));
        assert.ok(schema.err.includes('[/0]'));
      }
    );
    scenario(
      'invalid final ID clears the previous target instead of reviving it',
      async ({ custom, dir, run, put }) => {
        await custom('identity');
        await put(join(dir('identity'), 'cordis.patch.yml'), [
          {
            insert: [
              { id: 'x', name: '@deepseek-ai/dsh-sdk-app' },
              { id: 'y', name: '@deepseek-ai/dsh-sdk-jsonrpc-server' },
              { id: 'x', name: 7 },
              {
                id: 'z',
                name: 'cordis:group',
                group: false,
                config: [{ id: 'hidden', name: '@deepseek-ai/dsh-sdk-app' }],
              },
            ],
          },
        ]);
        const result = await run(['identity', '--dump-config-schema']);
        assert.equal(result.code, 1);
        const schema = JSON.parse(result.out);
        assert.equal(schema['x-cordis'].entries.length, 5);
        assert.deepEqual(
          schema.$defs.patch.allOf.slice(1).map((r) => r.if.properties.id.const),
          ['y', 'z']
        );
      }
    );
    scenario(
      'diagnose malformed children without pretending a partial include succeeded',
      async ({ custom, dir, run, put }) => {
        await custom('badchild');
        await put(join(dir('badchild'), 'cordis.patch.yml'), [
          {
            insert: [
              { id: 'inside', name: 'cordis:include', config: { path: 'part.yml' } },
              { id: 'sibling', name: '@deepseek-ai/dsh-sdk-app' },
            ],
          },
        ]);
        await put(
          join(dir('badchild'), 'part.yml'),
          '- name: cordis:group\n  group: true\n  config: [invalid]\n'
        );
        const result = await run(['badchild', '--dump-config-schema']);
        assert.equal(result.code, 1);
        const info = JSON.parse(result.out)['x-cordis'];
        assert.deepEqual(
          info.entries.map((e) => e.id),
          ['inside', 'sibling']
        );
        assert.equal(info.diagnostics[0]?.path, '/0');
      }
    );
    if (language !== 'Original') {
      scenario(
        'protect user files and do not import arbitrary code during inspection',
        async ({ custom, put, dir, home, run, cwd }) => {
          await custom('safe');
          const root = dir('safe'),
            cfg = join(root, 'cordis.patch.yml');
          const sentinel = 'example-user-content',
            marker = join(root, 'imported');
          await put(
            join(root, 'side.mjs'),
            "import {writeFileSync} from 'node:fs'; writeFileSync(new URL('imported',import.meta.url),'mounted');"
          );
          await put(cfg, [
            {
              insert: [
                {
                  id: 'entry',
                  name: './side.mjs',
                  config: {
                    nested: [{ api_key: sentinel, Authorization: sentinel, 'client-secret': sentinel }],
                  },
                },
              ],
            },
          ]);
          const dumped = await run(['safe', '--dump-config']);
          assert.equal(dumped.code, 0);
          assert.ok(dumped.out.includes('[redacted]'));
          assert.ok(!dumped.out.includes(sentinel));
          assert.ok((await readFile(cfg, 'utf8')).includes(sentinel));
          const schema = await run(['safe', '--dump-config-schema']);
          assert.equal(schema.code, 1);
          assert.ok(![schema.out, schema.err].join('').includes(sentinel));
          await missing(marker);
          await put(cfg, '- insert: [\n' + sentinel + '\n');
          const broken = await run(['safe', '--dump-config']);
          assert.equal(broken.code, 1);
          assert.equal(broken.out, '');
          assert.ok(!broken.err.includes(sentinel));
          await put(join(cwd, 'outside.yml'), '- name: "@deepseek-ai/dsh-sdk-app"\n');
          await symlink(cwd, join(root, 'outside'), 'dir');
          for (const path of [
            'outside/outside.yml',
            join(cwd, 'outside.yml'),
            '../../missing.yml',
            'data:text/plain,[]',
          ]) {
            await put(cfg, [{ insert: [{ name: 'cordis:include', config: { path, initial: [] } }] }]);
            const response = await run(['safe', '--dump-config-schema']);
            assert.equal(response.code, 1);
            assert.equal(JSON.parse(response.out)['x-cordis'].entries.length, 1);
          }
          await symlink(cwd, dir('linked'), 'dir');
          const replace = await run(['linked', '--from-default-profile=sdk-minimal', '--dump-config']);
          assert.equal(replace.code, 1);
          assert.equal(await realpath(dir('linked')), cwd);
          await missing(join(cwd, 'package.json'));
          await missing(join(home, 'sessions'));
        }
      );
      scenario(
        'no control characters, special files or symlinks as input layers',
        async ({ custom, put, dir, run, home, cwd }) => {
          await custom('tight');
          await put(join(cwd, 'real.yml'), '[]\n');
          await symlink(join(cwd, 'real.yml'), join(dir('tight'), 'cordis.patch.yml'));
          assert.equal((await run(['tight', '--dump-config'])).code, 1);
          assert.equal((await run(['tight', '--dump-default-config'])).code, 0);
          await put(join(cwd, 'large.yml'), '#' + ' '.repeat(4 << 20) + '\n[]');
          await custom('local');
          for (const path of ['.', 'large.yml', 'line\nbreak.yml']) {
            const bad = await run(['local', '--dump-config', '--patch', path]);
            assert.equal(bad.code, 1);
            assert.equal(bad.out, '');
          }
          const invalidHome = join(home, 'bad\nfolder');
          assert.equal((await run(['sdk-minimal', '--dump-config'], { DSH_HOME: invalidHome })).code, 1);
          await missing(invalidHome);
        }
      );
      scenario('concurrent profile creation keeps the source patch', async ({ dir, put, run }) => {
        const target = dir('sdk-minimal'),
          source = join(target, 'cordis.patch.yml');
        await put(source, '- id: sessions\n  config: {compression: zstd}\n');
        const results = await Promise.all(
          Array.from({ length: 3 }, () => run(['sdk-minimal', '--dump-config']))
        );
        assert.ok(
          results.every(
            (x) => x.code === 0 && rows(x.out).find((r) => r.id === 'sessions').config.compression === 'zstd'
          )
        );
        const names = await readdir(resolve(target, '..'));
        assert.deepEqual(names, ['sdk-minimal']);
      });
    }
    scenario('include children have a separate patch index', async ({ custom, put, run, dir }) => {
      await custom('quote');
      await put(
        join(dir('quote'), 'cordis.patch.yml'),
        `- insert:
    - {id: line, name: '@deepseek-ai/dsh-sdk-app'}
    - id: basket
      name: cordis:group
      group: true
      config:
        - id: view
          name: cordis:include
          config:
            path: nested.yml
            initial: [{id: line, name: '@deepseek-ai/dsh-sdk-jsonrpc-server'}]
            patches: [{insert: [{id: inner, name: '@deepseek-ai/dsh-sdk-app'}]}]
    - {id: copy, name: '@deepseek-ai/dsh-sdk-app'}
`
      );
      const res = await run(['quote', '--dump-config-schema']);
      assert.equal(res.code, 0);
      const doc = JSON.parse(res.out),
        list = doc['x-cordis'].entries;
      assert.deepEqual(
        list.map((x) => x.path),
        ['/0', '/1', '/1/config/0', '/1/config/0/include/0', '/1/config/0/include/1', '/2']
      );
      assert.equal(list[0].configRef, list[4].configRef);
      assert.notEqual(list[0].configRef, list[3].configRef);
      const rules = doc.$defs.patch.allOf.slice(1);
      assert.deepEqual(
        rules.map((x) => x.if.properties.id.const),
        ['line', 'basket', 'view', 'copy']
      );
      assert.equal(rules[0].then.properties.config.$ref, list[0].configRef);
      await missing(join(dir('quote'), 'nested.yml'));
    });
  }
}

// Never print a complete document or fixture on failure. A field location
// is sufficient to reproduce a difference, including an extra key.
function compareFields(a, b, where) {
  if (Object.is(a, b)) return;
  if (!a || !b || typeof a !== 'object' || typeof b !== 'object' || Array.isArray(a) !== Array.isArray(b))
    assert.fail('value differs at ' + where);
  for (const k of new Set([...Object.keys(a), ...Object.keys(b)])) {
    assert.ok(Object.hasOwn(a, k) && Object.hasOwn(b, k), 'key differs at ' + where + '/' + k);
    compareFields(a[k], b[k], where + '/' + k);
  }
}
