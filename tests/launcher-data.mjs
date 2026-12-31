// Refresh only declarative input. No finished profile, generated rule, credential,
// machine path or initialized application is consumed by either implementation.
import { execFileSync, spawnSync } from 'node:child_process';
import { mkdtempSync, mkdirSync, realpathSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { resolve, join } from 'node:path';
import { tmpdir } from 'node:os';
import assert from 'node:assert/strict';

const pin = '841f76d3c51966375ebed9b25512ebce4ac02079';
const [source, option] = process.argv.slice(2);
const bin = process.env.DSH_TEST_PROJECT_BIN;
if (!bin || !source || (option && option !== '--write'))
  throw new Error('set DSH_TEST_PROJECT_BIN and supply the pinned DSH Git directory [--write]');
const peer = resolve(bin),
  node = process.env.DSH_TEST_PROJECT_NODE || process.execPath;
const root = realpathSync(mkdtempSync(join(tmpdir(), 'dsh-declarations-')));
const read = (path) => execFileSync('git', ['-C', source, 'show', pin + ':' + path], { encoding: 'utf8' });
const assets = new Map();
try {
  for (const name of ['base', 'sdk-minimal', 'headless', 'sdk-app', 'acp-app', 'web-app']) {
    const prefix = 'packages/bundle/' + name + '/';
    const manifest = JSON.parse(read(prefix + 'package.json'));
    assert.equal(manifest.name, '@deepseek-ai/dsh-' + name);
    assert.equal(manifest.version, '0.2.3-alpha.3');
    const yaml = []
      .concat(manifest.dsh.bundle.patch)
      .map((path) => read(prefix + path.replace(/^\.\//, '')))
      .join('\n');
    assets.set(name + '.yml', yaml);
  }
  const env = {
    PATH: process.env.PATH,
    HOME: root,
    DSH_HOME: join(root, 'home'),
    DSH_AGENTS_HOME: join(root, 'agents'),
    DSH_TELEMETRY_DISABLED: '1',
  };
  const invoke = (...args) =>
    spawnSync(node, [peer, ...args], {
      env,
      cwd: root,
      encoding: 'utf8',
      maxBuffer: 8 << 20,
      timeout: 45000,
    });
  assert.equal(invoke('--version').stdout.trim(), '0.2.3-alpha.3');
  const plugins = new Map();
  for (const profile of ['sdk-minimal', 'headless', 'sdk', 'acp', 'web']) {
    const result = invoke(profile, '--dump-config-schema');
    assert.equal(result.status, profile === 'sdk-minimal' ? 0 : 1);
    const doc = JSON.parse(result.stdout, (key, value) => {
        if (key === 'default' && value === root) return { $dshDefault: 'cwd' };
        if (key === 'default' && value === join(env.DSH_HOME, 'office-kit', 'outputs'))
          return { $dshDefault: 'office' };
        return value;
      }),
      defs = doc.$defs,
      meta = doc['x-cordis'];
    if (!assets.has('structure.json')) {
      // Only the invariant JSON-Schema vocabulary, never the per-profile entry/patch rules.
      const { $schema, description, $comment } = doc;
      const vocabulary = {
        $schema,
        description,
        $comment,
        entryDescription: defs.entry.description,
        definitions: Object.fromEntries(
          [
            'loaderExpression',
            'entryMetadata',
            'entryList',
            'patchList',
            'unknownConfig',
            'includeConfig',
            'includePatch',
          ].map((k) => [k, defs[k]])
        ),
      };
      assets.set('structure.json', JSON.stringify(vocabulary, null, 2) + '\n');
    }
    const required = new Set(
      defs.entry.allOf
        .filter((rule) => rule.then?.else?.required?.includes('config'))
        .map((rule) => rule.if.properties.name.const)
    );
    for (const entry of meta.entries) {
      const key = entry.name;
      assert.ok(key.startsWith('@deepseek-ai/'));
      const declaration = {};
      if (entry.status !== 'absent') {
        assert.ok(['schema', 'partial'].includes(entry.status));
        declaration.schema = defs[entry.configRef.split('/').pop()];
        assert.ok(declaration.schema);
        if (required.has(key)) declaration.required = true;
      }
      const notes = meta.diagnostics
        .filter((d) => d.path === entry.path)
        .map(({ level, message }) => ({ level, message }));
      if (notes.length) declaration.notes = notes;
      if (plugins.has(key)) assert.deepEqual(declaration, plugins.get(key), key);
      plugins.set(key, declaration);
    }
  }
  // One declaration per line for small reviews. Empty objects mean no Config.
  const lines = [...plugins.keys()]
    .sort()
    .map((name) => '  ' + JSON.stringify(name) + ': ' + JSON.stringify(plugins.get(name)));
  assets.set('declarations.json', '{\n' + lines.join(',\n') + '\n}\n');
  for (const [file, data] of assets) {
    assert.ok(!data.includes(root) && !data.includes(process.cwd()), file + ' has a local path');
    const path = join('go/profiles/catalog', file);
    if (option === '--write') {
      mkdirSync('go/profiles/catalog', { recursive: true });
      writeFileSync(path, data);
    }
    assert.ok(readFileSync(path, 'utf8') === data, file + ' drifted');
  }
  console.log('Checked six bundles and %d plugin declarations against the pinned release.', plugins.size);
} finally {
  rmSync(root, { recursive: true, force: true });
}
