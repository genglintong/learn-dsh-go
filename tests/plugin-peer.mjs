import assert from 'node:assert/strict';
import { mkdir, readFile, writeFile, stat, realpath } from 'node:fs/promises';
import { join } from 'node:path';
import { parse } from 'yaml';
import { componentInternals } from './official-component.mjs';
const [port, method] = process.argv.slice(2);
const f = JSON.parse(await readFile(new URL('./fixtures/plugin.json', import.meta.url), 'utf8'));
const m =
  port === 'Original'
    ? await componentInternals(process.env.DSH_TEST_AUTH_ROOT, 'dsh-plugin-manager', [
        'dependencySpec',
        'normalizeRegistry',
        'registryPlan',
        'attributeFailure',
        'newerVersions',
        'versionFacts',
        'officialBundleInstallTarget',
        'parsePluginMentions',
        'nextPluginMention',
        'expandPluginReferenceMessages',
        'blockedBuildNames',
        'recordPendingBuilds',
        'approveBuilds',
        'uniqueReferences',
        'writePluginEnabled',
        'flatten',
        'inspectionOf',
        'updateRefusal',
      ])
    : await import('../dist/ts/plugin.js');
const eq = assert.deepEqual,
  dir = await realpath(process.cwd());
const announce = (text) => ({ source: { kind: 'user' }, content: [{ type: 'text', text }] });
const inventory = {
  entries: [{ entryId: 'live', enabled: true, fiberPhase: 'active', config: { note: 'sample-memo' } }],
};
const reader = (bundles) => ({
  profile: { dir, patchPath: join(dir, 'cordis.patch.yml') },
  bundleDir: () => join(dir, 'fruit'),
  listBundles: async () => bundles,
  readInventory: async () => inventory,
});
const bundle = {
  name: 'fruit',
  meta: { title: 'fruit <market>' },
  version: '1.0.0',
  availability: 'profile',
  installed: true,
  enabled: true,
  rows: Array.from({ length: 15 }, (_, i) => ({
    rowId: String(i),
    moduleName: 'stock',
    entryId: i ? 'missing' : 'live',
    config: { note: 'sample-memo' },
  })),
};
const policy = join(dir, 'pnpm-workspace.yaml');
const policyView = async () => parse(await readFile(policy, 'utf8'));
const recall = (messages, r) => m.expandPluginReferenceMessages(dir, messages, new AbortController().signal, r);
function decode(msg) {
  const text = msg.content[0].text;
  assert.ok(text.includes('untrusted'));
  assert.ok(!text.includes('sample-memo'));
  return JSON.parse(text.split('<referenced-plugins>')[1].split('</referenced-plugins>')[0]);
}
const scenarios = {
  Spec() {
    for (const row of f.specs) eq(m.parseInstallSpec(' ' + row.spec + ' '), row);
    for (const value of f.invalid) assert.throws(() => m.parseInstallSpec(value));
  },
  Origins() {
    for (const [spec, expected] of f.origins) eq(m.pinnedGitOrigin(spec) ?? '', expected);
  },
  Dependencies() {
    for (const [name, recorded, actual, expected] of f.dependencies)
      eq(m.dependencySpec(name, recorded, '/demo/profile', actual), expected);
  },
  Route() {
    for (const [requested, resolved, registry, fallbackRegistries, expected] of f.routes)
      eq(m.registryPlan(requested, { registry, resolved, fallbackRegistries }), expected);
    eq(m.normalizeRegistry('HTTPS://REGISTRY.EXAMPLE.ORG:443/store'), 'https://registry.example.org/store/');
    assert.throws(() => m.normalizeRegistry('file:///tmp/market'));
    const cfg = {
      registry: 'https://primary.example.org',
      resolved: null,
      fallbackRegistries: ['https://mirror.example.org/'],
    };
    eq(m.registryPlan(undefined, cfg), ['https://primary.example.org/', 'https://mirror.example.org/']);
    eq(m.registryPlan(null, cfg), [null]);
  },
  Fault() {
    for (const [log, kind] of f.failure) eq(m.classifyInstallFailure({ log }), kind);
    eq(m.classifyInstallFailure({ cause: { code: 'ENOENT' }, log: 'E404' }), 'pnpm-missing');
    eq(m.classifyInstallFailure({ timedOut: true, cause: { code: 'ENOENT' }, log: 'E404' }), 'timeout');
    for (const [kind, log, expected] of f.blame)
      eq(m.attributeFailure(kind, log, m.parseInstallSpec('https://git.example.org/a/b')), expected);
    eq(m.attributeFailure('timeout', 'fatal: host', m.parseInstallSpec('store')), 'registry');
  },
  Releases() {
    eq(m.newerVersions(f.releases, '1.0.0'), f.newer);
    eq(m.newerVersions({ versions: '2.0.1' }, '2.0.0'), [{ version: '2.0.1', prerelease: false, tags: [] }]);
    assert.throws(() => m.newerVersions({}, '1.0.0'));
  },
  Facts() {
    const info = { name: 'shop', version: '1.2.0', engines: { node: '>=22' }, peerDependencies: { x: '*' } };
    eq(m.versionFacts({ ...info, dsh: { bundle: {} }, deprecated: 'moved', note: 'extra' }, 'x', '2'), {
      manifest: info,
      bundle: true,
      deprecated: 'moved',
    });
    eq(m.versionFacts(null, 'box', '2'), { manifest: { name: 'box', version: '2' }, bundle: false });
    eq(m.inspectionOf('path', { ...info, dsh: { bundle: {} }, description: '' }, null), {
      status: 'accepted',
      kind: 'path',
      name: 'shop',
      version: '1.2.0',
      bundle: true,
      registry: null,
    });
    const installed = {
      name: 'shop',
      version: '1.2.0',
      installed: true,
      official: false,
      source: 'shop@1.2.0',
      availability: 'profile',
    };
    const plan = m.updateRefusal(installed, 'shop');
    eq(plan.kind, 'registry');
    for (const patch of [
      { source: 'shop@npm:alias' },
      { official: true },
      { readOnlyReason: 'self' },
      { source: 'github:market/shop#latest' },
      { installed: false },
    ]) {
      assert.equal(typeof m.updateRefusal({ ...installed, ...patch }, 'shop'), 'string');
    }
  },
  async Target() {
    const anchor = join(dir, 'apps', 'cli', 'package.json'),
      pkg = join(dir, 'packages', 'shelf', 'apple');
    await mkdir(join(dir, 'apps', 'cli'), { recursive: true });
    await mkdir(pkg, { recursive: true });
    await writeFile(anchor, JSON.stringify({ name: 'cli', dependencies: {} }));
    eq(m.officialBundleInstallTarget('apple', anchor, '1.0.0'), { spec: 'apple@1.0.0', version: '1.0.0' });
    await writeFile(anchor, JSON.stringify({ name: '@deepseek-ai/dsh', dependencies: { example: 'workspace:*' } }));
    assert.throws(() => m.officialBundleInstallTarget('apple', anchor, '1.0.0'));
    await writeFile(join(dir, 'package.json'), JSON.stringify({ name: '@deepseek-ai/dsh-root' }));
    await writeFile(
      join(pkg, 'package.json'),
      JSON.stringify({
        name: 'apple',
        version: '1.0.0',
        main: 'index.js',
        dsh: { bundle: { patch: ['a.yml', 'b.yml'] } },
      })
    );
    await writeFile(join(pkg, 'index.js'), '');
    await writeFile(join(pkg, 'a.yml'), '[]');
    assert.throws(() => m.officialBundleInstallTarget('apple', anchor, '1.0.0'));
    await writeFile(join(pkg, 'b.yml'), '[]');
    eq(m.officialBundleInstallTarget('apple', anchor, '1.0.0'), { spec: 'link:' + pkg, version: '1.0.0' });
    assert.throws(() => m.officialBundleInstallTarget('apple', anchor, '2.0.0'));
  },
  Mention() {
    eq(m.parsePluginMentions(f.mention), f.parsed);
    const first = m.nextPluginMention(f.mention);
    eq(first.start, 3);
    eq(f.mention.slice(first.start, first.end).endsWith('stock)'), true);
    eq(m.nextPluginMention(f.mention, first.end).packageName, 'fruit');
    eq(m.uniqueReferences([announce(f.mention), announce(f.mention)]), f.parsed.slice(0, 2));
  },
  async Recall() {
    await mkdir(join(dir, 'fruit'));
    await writeFile(join(dir, 'fruit', 'README.md'), '# Fruit');
    const rows = await recall([announce(f.mention)], reader([bundle]));
    eq(rows.length, 2);
    const message = rows[1];
    eq(message.source, { kind: 'plugin-reference', form: 'recall', version: 1, packages: f.parsed.slice(0, 2) });
    const payload = decode(message);
    eq(payload.plugins[0].error, 'not a bundle in this profile');
    const item = payload.plugins[1];
    eq([item.rowCount, item.rows.length, item.rowsTruncated], [15, 12, true]);
    eq(item.rows[0], { rowId: '0', moduleName: 'stock', enabled: true, fiberPhase: 'active' });
    eq(item.rows[1], { rowId: '1', moduleName: 'stock' });
    eq(item.insideWorkspace, true);
    assert.ok(message.content[0].text.includes('\\u003cmarket>'));
  },
  async Limit() {
    const msg = announce(Array.from({ length: 11 }, (_, i) => '@[fruit](dsh-plugin:fruit-' + i + ')').join(' '));
    const offline = {
      ...reader([]),
      listBundles: async (names) => {
        eq(names.length, 8);
        throw new Error('internal');
      },
      readInventory: async () => {
        throw new Error('internal');
      },
    };
    const out = await recall([msg], offline);
    eq(out[1].source.packages.length, 8);
    eq(decode(out[1]).plugins[0].error, 'the profile bundle list could not be read');
    assert.ok(out[1].content[0].text.includes('omitted 3 '));
    eq((await recall([{ ...msg, source: { kind: 'plugin-reference' } }], offline)).length, 1);
    await assert.rejects(() => m.expandPluginReferenceMessages(dir, [msg], AbortSignal.abort(), offline));
  },
  async Builds() {
    eq(m.blockedBuildNames(f.block), f.pending);
    eq(await m.recordPendingBuilds(dir, f.block), f.pending);
    eq(await m.recordPendingBuilds(dir, f.block), f.pending);
    eq((await stat(policy)).mode & 0o777, 0o600);
    await m.approveBuilds(dir, ['apple']);
    const fields = await policyView();
    eq(fields.allowBuilds.apple, true);
    eq(fields.allowBuilds['@shop/price'], 'set this to true or false');
  },
  async Stale() {
    await writeFile(policy, 'allowBuilds:\n  apple: false\n  pear: true\n  mango: set this to true or false\n');
    eq(await m.recordPendingBuilds(dir, 'Ignored build scripts: apple, pear, kiwi'), ['mango', 'kiwi']);
    const before = await readFile(policy, 'utf8');
    await assert.rejects(() => m.approveBuilds(dir, ['mango', 'apple']));
    eq(await readFile(policy, 'utf8'), before);
    await m.approveBuilds(dir, []);
    eq(await readFile(policy, 'utf8'), before);
  },
  async Policy() {
    for (const raw of [
      'allowBuilds: [a]',
      'allowBuilds:\n  extra: &box true\n  apple: *box',
      'allowBuilds: {x: true, x: false}',
    ]) {
      await writeFile(policy, raw);
      await assert.rejects(() => m.recordPendingBuilds(dir, f.block));
      eq(await readFile(policy, 'utf8'), raw);
    }
  },
  async Safety() {
    assert.throws(() => m.normalizeRegistry('https://example.org/?data=invalid'));
    eq(m.blockedBuildNames('Ignored build scripts: *, mystery?, apple'), ['apple']);
    const text = JSON.stringify(decode((await recall([announce(f.mention)], reader([bundle])))[1]));
    assert.ok(!text.includes(dir));
    assert.ok(!text.includes('sample-memo'));
  },
};
try {
  await scenarios[method]();
  console.log('ok');
} catch (e) {
  console.error(
    e?.code ?? e?.name,
    e?.stack
      ?.split('\n')
      .filter((v) => v.includes('peer.mjs:'))
      .map((v) => v.match(/peer.mjs:\d+/)?.[0] ?? '')
      .join(' ')
  );
  process.exitCode = 1;
}
