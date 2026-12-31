import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { tmpdir } from 'node:os';
import { spawnSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';
import semver from 'semver';
import { registerComponent } from './register-component.mjs';
export function registerPluginProfile() {
  registerComponent({
    pkg: 'plugin',
    peer: 'plugin-profile',
    title: 'plugin profile',
    prefix: 'PluginProfile',
    methods: [
      'Platform',
      'Range',
      'Requirements',
      'Exempt',
      'Records',
      'Toggle',
      'Preserve',
      'Inherited',
      'Protected',
      'Rows',
      'Select',
      'Version',
      'Removal',
      'Operation',
    ],
    extra: ['Boundary', 'Snapshot'],
  });
}

// Keep the Go parser independent of Node. The differential test passes
// only synthetic version tuples, never a registry address or a package.
test('SDK plugin profile validates npm prerelease ranges against the Go matcher', { timeout: 30000 }, async () => {
  const root = await mkdtemp(join(tmpdir(), 'dsh-version-matrix-'));
  try {
    const tuples = [];
    const runtime = [];
    for (let i = 0; i < 3; i++)
      for (let j = 0; j < 3; j++)
        for (let k = 0; k < 4; k++)
          for (const suffix of ['', '-alpha.1']) runtime.push([i, j, k].join('.') + suffix);
    for (const input of [
      '0',
      '0.1',
      '0.0.1',
      '0.0.1-rc',
      '0.1.1',
      '0.2.0-rc.0',
      '1',
      '1.0',
      '1.*.x',
      '1.0.2',
      '1.2.1-alpha',
      '1.2.*',
      '1.2.3+build',
      '*',
      'x',
    ]) {
      for (const operator of ['=', '>', '<', '>=', '<=', '^', '~', '~>', '']) {
        const range = operator + input;
        for (const v of runtime) tuples.push([v, range, semver.satisfies(v, range, { includePrerelease: true })]);
      }
    }
    assert.equal(tuples.length, 9720);
    const path = join(root, 'matrix.json');
    await writeFile(path, JSON.stringify(tuples));
    const result = spawnSync('go', ['test', './internal/plugin', '-count=1', '-run', '^TestRangeMatrix$', '-v'], {
      cwd: fileURLToPath(new URL('../go/', import.meta.url)),
      env: { ...process.env, DSH_TEST_RANGE_MATRIX: path },
      timeout: 25000,
      encoding: 'utf8',
    });
    assert.equal(result.status, 0);
    assert.ok(result.stdout.includes('--- PASS: TestRangeMatrix '));
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});
