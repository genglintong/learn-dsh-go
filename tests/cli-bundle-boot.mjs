import assert from 'node:assert/strict';
import test from 'node:test';
import { messagesAnswer, messagesToolCalls } from './sdk-messages-fixture.mjs';
import { inertArchive } from './plugin-archive.mjs';
import { manager } from './cli-plugin.mjs';
import { mkdir, readFile, readdir, writeFile } from 'node:fs/promises';
import { dirname, join } from 'node:path';

const base = '@deepseek-ai/dsh-base';
const headless = '@deepseek-ai/dsh-headless';
const minimal = '@deepseek-ai/dsh-sdk-minimal';
const files = ['read', 'read_image', 'edit', 'write', 'apply_patch'];
const storage = (id, codec) =>
  "- id: " + id + "\n  config:\n    root: !!js dshHomePath('sessions')\n    compression: " + codec + "\n";

async function assertLog(home, sessionId, name) {
  const entries = await readdir(join(home, 'sessions'), { recursive: true });
  const matches = entries.map(path => path.split(/[\\/]/)).filter(parts =>
    parts.at(-2) === sessionId && parts.at(-1).startsWith('session.v4.jsonl'));
  assert.deepEqual(matches.map(parts => parts.at(-1)), [name]);
}

const pick = name => [{ id: 'tool-fs', config: {
  read: false, readImage: false, edit: false, write: false, applyPatch: false, [name]: true,
} }];

async function put(path, data) {
  await mkdir(dirname(path), { recursive: true });
  await writeFile(path, typeof data === 'string' ? data : JSON.stringify(data));
}

async function prepare(home, list, name = 'shop') {
  const dir = join(home, 'profiles', name);
  const manifest = join(dir, 'package.json');
  const dependencies = Object.fromEntries(list.filter(n => !n.startsWith('@deepseek-ai/')).map(n => [n, '1.0.0']));
  const data = { name, private: true, dependencies, dsh: { profile: { bundles: list } } };
  await put(manifest, data);
  return {
    dir,
    async bundle(name, layers, extra = {}) {
      const root = join(dir, 'node_modules', name);
      const paths = layers.map((_, i) => i === 0 ? 'first.yml' : 'nested/' + i + '.yml');
      await put(join(root, 'package.json'), {
        name, version: '1.0.0', dsh: { bundle: { patch: paths } }, ...extra,
      });
      await Promise.all(layers.map((layer, i) => put(join(root, paths[i]), layer)));
    },
    async unchanged() {
      assert.deepEqual(JSON.parse(await readFile(manifest, 'utf8')), data);
    },
  };
}

const ask = ({run, patch}, name = 'shop', extra = []) =>
  run([name, '--patch', patch, ...extra, '--json', 'quote'], { bare: true });

export function registerBundleBoot(port, runCase, successful, fixture) {
  function selected(result, expected) {
    successful(result);
    assert.equal(result.requests.length, 1);
    const names = result.requests[0].tools.map(tool => tool.name);
    assert.deepEqual(names.filter(name => files.includes(name)).sort(), expected);
  }

  runCase('bundle boot orders files before the next package and user patches', async (box) => {
    const { home, root } = box;
    const shop = await prepare(home, [base, headless, 'lesson-list', 'lesson-stock']);
    await shop.bundle('lesson-list', [pick('write')]);
    await shop.bundle('lesson-stock', [pick('edit'), pick('read')]);
    selected(await ask(box), ['read']);
    await put(join(shop.dir, 'cordis.patch.yml'), pick('readImage'));
    selected(await ask(box), ['read_image']);
    const last = join(root, 'final.yml');
    await put(last, pick('edit'));
    selected(await ask(box, 'shop', ['--patch', last]), ['edit']);
    await shop.unchanged();
  });

  runCase('bundle boot keeps the position of an early patch and checks the target name', async (box) => {
    const shop = await prepare(box.home, ['lesson-before', base, 'lesson-during', headless, 'lesson-wrong']);
    await shop.bundle('lesson-before', [pick('write')]);
    await shop.bundle('lesson-during', [
      [{ ...pick('readImage')[0], name: '@deepseek-ai/dsh-tool-fs' }],
    ]);
    await shop.bundle('lesson-wrong', [[{ ...pick('edit')[0], name: 'different-tool' }]]);
    selected(await ask(box), ['read_image']);
    await shop.bundle('lesson-during', [[]]);
    selected(await ask(box), [...files].sort());
    await shop.unchanged();
  });

  runCase('bundle boot keeps a disabled tool hidden until a later layer enables it', async (box) => {
    const shop = await prepare(box.home, [base, headless, 'lesson-lock']);
    await shop.bundle('lesson-lock', [[{ ...pick('read')[0], disabled: true }]]);
    await put(join(shop.dir, 'cordis.patch.yml'), pick('write'));
    selected(await ask(box), []);
    await put(join(box.home, 'cordis.patch.yml'), [{ id: 'tool-fs', disabled: false }]);
    selected(await ask(box), ['write']);
  });

  runCase('bundle boot replaces the whole file config and lets apply_patch follow edit', async (box) => {
    const shop = await prepare(box.home, [base, headless, 'lesson-flags']);
    await shop.bundle('lesson-flags', [pick('read')]);
    const overlay = join(shop.dir, 'cordis.patch.yml');
    await put(overlay, [{ id: 'tool-fs', config: { edit: false } }]);
    selected(await ask(box), ['read', 'read_image', 'write']);
    await put(overlay, [{ id: 'tool-fs', config: {} }]);
    selected(await ask(box), [...files].sort());
    await put(overlay, [{ id: 'tool-fs', config: { edit: false, applyPatch: true } }]);
    selected(await ask(box), ['apply_patch', 'read', 'read_image', 'write']);
  });

  let attempted = false;
  runCase('bundle boot rejects a forged write call after the file tools are disabled', async (box) => {
    const shop = await prepare(box.home, [base, headless, 'lesson-lock']);
    await shop.bundle('lesson-lock', [[{ id: 'tool-fs', disabled: true }]]);
    const result = await ask(box, 'shop', ['--permission-mode', 'workspace-write', '--approval-policy', 'never']);
    const rows = successful(result);
    assert.equal(result.requests.length, 2);
    assert.ok(result.requests[0].tools.every(t => t.name !== 'write'));
    assert.deepEqual(rows.filter(x => x.type === 'tool_result').map(x => x.status), ['error']);
    const reply = result.requests[1].messages.at(-1).content.find(b => b.type === 'tool_result');
    assert.equal(reply?.is_error, true);
    assert.ok(reply.content[0].text.includes('unknown tool "write"'));
    await assert.rejects(readFile(join(box.cwd, 'attempt.txt')), { code: 'ENOENT' });
  }, (_, response) => {
    if (attempted) return messagesAnswer(response, 'done');
    attempted = true;
    return messagesToolCalls(response, [{
      type: 'tool_use', id: 'attempt', name: 'write', input: { file_path: 'attempt.txt', content: 'unexpected' },
    }]);
  });

  if (process.env.DSH_TEST_PNPM_NODE && process.env.DSH_TEST_PNPM_SCRIPT) {
    test('CLI headless ' + port[0] + ' bundle boot real offline pnpm changes tools until removal',
      { timeout: port[0] === 'Original' ? 55000 : 18000 }, t => fixture(t, port, async (box) => {
        const dir = name => join(box.home, 'profiles', name);
        const membership = async () => JSON.parse(await readFile(join(dir('shop'), 'package.json'), 'utf8')).dsh.profile.bundles;
        const init = await box.run(['shop', '--from-default-profile=headless', '--dump-default-config'], { bare: true, noKey: true });
        assert.equal(init.code, 0);
        await inertArchive(box.root, JSON.stringify(pick('read')));
        const env = await manager({ root: box.root, dir, put }, true);
        const manage = (...args) => box.run(['plugin', '--profile', 'shop', ...args], { bare: true, noKey: true, env });
        assert.equal((await manage('add', '../stock.tgz')).code, 0);
        assert.deepEqual(await membership(), [base, headless, 'stock']);
        selected(await ask(box), ['read']);
        assert.equal((await manage('remove', 'stock')).code, 0);
        assert.deepEqual(await membership(), [base, headless]);
        selected(await ask(box), [...files].sort());
      }));
  }

  if (port[0] !== 'Original') {
    runCase('bundle boot refuses a new plugin, an expression or an unsupported application', async (box) => {
      const shop = await prepare(box.home, [base, headless, 'lesson-change']);
      for (const [kind, source] of Object.entries({
        insertion: [{ insert: [{ id: 'lesson-extra', name: './other.js' }] }],
        expression: '- id: tool-fs\n  config:\n    read: !!js process.env.UNUSED\n',
        storage: [{ id: 'session-persistence-jsonl', config: { root: '/another-session-root' } }],
        dynamic: storage('session-persistence-jsonl', 'none').replace("dshHomePath('sessions')", 'process.env.UNUSED'),
      })) {
        await shop.bundle('lesson-change', [source]);
        const result = await ask(box);
        assert.equal(result.code, 1, kind);
        assert.equal(result.requests.length, 0);
      }
      await prepare(box.home, [base, headless, '@deepseek-ai/dsh-web-app']);
      const result = await ask(box);
      assert.equal(result.code, 1);
      assert.equal(result.requests.length, 0);
    });
  }

  runCase('bundle boot uses the headless storage ID for an uncompressed archive', async (box) => {
    const shop = await prepare(box.home, [base, headless, 'lesson-codec']);
    await shop.bundle('lesson-codec', [storage('session-persistence-jsonl', 'none')]);
    const [first] = successful(await ask(box));
    await assertLog(box.home, first.sessionId, 'session.v4.jsonl');
  });

  runCase('bundle boot skips a whole unreadable package and keeps the previous one', async (box) => {
    const shop = await prepare(box.home, [base, headless, 'lesson-valid', 'lesson-torn', 'lesson-absent', 'lesson-newer']);
    await shop.bundle('lesson-valid', [pick('readImage')]);
    await shop.bundle('lesson-torn', [pick('write'), '[']);
    await shop.bundle('lesson-newer', [pick('edit')], { engines: { dsh: '>=14' } });
    const a = await ask(box);
    selected(a, ['read_image']);
    assert.ok(a.stderr.length > 0);
    await shop.bundle('lesson-torn', [pick('write'), pick('read')]);
    selected(await ask(box), ['read']);
    await shop.unchanged();
  });

  runCase('bundle boot follows a version exemption across three separate starts', async (box) => {
    const shop = await prepare(box.home, [base, headless, 'lesson-stock', 'lesson-sale']);
    await shop.bundle('lesson-stock', [pick('read')]);
    await shop.bundle('lesson-sale', [pick('edit')], { engines: { dsh: '>=14' } });
    const rule = (verb, ...flags) => box.run(['plugin', '--profile', 'shop', verb,
      'lesson-sale@1.0.0', '--dsh-version', '0.2.3-alpha.3', ...flags], { bare: true });
    selected(await ask(box), ['read']);
    assert.equal((await rule('allow-version', '--accept-risk')).code, 0);
    selected(await ask(box), ['edit']);
    assert.equal((await rule('revoke-version')).code, 0);
    selected(await ask(box), ['read']);
    await shop.unchanged();
  });
}

// withProject starts the actual SDK executable and observes both the tool
// result and the follow-up request, independently of the CLI event stream.
export async function sdkBundleRead(t, port, withProject, read) {
  let shop;
  await withProject(t, port, async (root) => {
    shop = await prepare(join(root, 'home'), [minimal, 'lesson-price'], 'sdk-minimal');
    await shop.bundle('lesson-price', [pick('read'), storage('sessions', 'zstd')]);
    return '';
  }, async ({ workspace, requests, batch, shutdown, root }) => {
    const price = join(workspace, 'price.txt');
    await writeFile(price, 'stock 3, unit 12\n');
    const [r] = await batch([read('read-stock', price)]);
    assert.ok(!r.message.isError);
    assert.ok(r.message.content[0].text.includes('stock 3, unit 12'));
    assert.deepEqual(requests[0].body.tools.map(t => t.name).filter(name => files.includes(name)), ['read']);
    await shutdown();
    await assertLog(join(root, 'home'), 'files', 'session.v4.jsonl.zstd');
    await shop.unchanged();
  });
}
