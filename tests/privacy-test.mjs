import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync, spawnSync } from 'node:child_process';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { inspect } from './privacy.mjs';

test('release checks reject local files without reading the developer home', () => {
  for (const path of ['.env', '.env.local', 'local/.credentials.yaml', '.credentials.yml', 'state/.credentials.yaml.bak', 'auth/.credentials.yaml.lock', '.dsh/data', 'trace.har', 'local/.dsh-export-temp', 'dsh-session-alpha.md', 'attachments-missing.txt', 'data/run.zip', 'media/sha256:' + '0'.repeat(64) + '.png', 'files/aa/' + 'a'.repeat(64) + '/unit.txt', 'cache.db-wal', 'search.sqlite-journal', 'search.sqlite3-shm', 'cache/storages/cart.json', 'session_projcache/sessions/a.json', 'data/session_projcache.json', 'prices/b.json.bak.200001010000', 'prices/c.json.deleting', 'go/_deep121/a.go', 'go/_deep07/a.go', 'keys/a.pem', 'data/session.v4.jsonl.zstd']) {
    assert.equal(inspect(path, Buffer.alloc(0)), 'local-artifact');
  }
  assert.equal(inspect('go/main.go', Buffer.from('package main')), undefined);
});

test('release checks classify strongly shaped synthetic fields', () => {
  const kind = value => inspect('example.md', Buffer.from(value));
  assert.equal(kind(['https:', '', 'demo' + ':' + 'example' + '@' + 'example.invalid'].join('/')), 'url-credentials');
  assert.equal(kind('ghp' + '_' + 'z'.repeat(23)), 'credential');
  assert.equal(kind(['', 'Users', 'fixture', 'code'].join('/')), 'home-path');
  assert.equal(kind('learner' + '@' + 'fixture.test'), 'mail');
  assert.equal(kind('demo' + '@' + 'example.invalid'), undefined);
  assert.equal(kind(Buffer.from([0])), 'binary-review');
});

test('release checks reject captured browser and platform authorization data', () => {
  for (const name of ['app/credentials.yaml', 'test/.credentials.json', 'my/credentials.yml.older', 'capture/cookies.txt', 'cache/storageState.json']) {
    assert.equal(inspect(name, Buffer.alloc(0)), 'local-artifact');
  }
  const example = 'a'.repeat(33);
  const kind = s => inspect('example.md', Buffer.from(s));
  for (const key of ['x-dsh-auth-token', 'X-API-Key', 'code_verifier', 'authorize_id', 'device_id', 'access_token', 'refresh_token']) {
    assert.equal(kind(JSON.stringify({ [key]: example })), 'account-secret');
    assert.equal(kind(key + ': ' + example), 'account-secret');
  }
  for (const name of ['DSH_ACCOUNT_ACCESS_TOKEN', 'DEEPSEEK_API_KEY','DSH_MODEL_SHOP_API_KEY']) {
    assert.equal(kind(name+'='+example),'account-secret');
    assert.equal(kind(JSON.stringify({[name]:example})),'account-secret');
    assert.equal(kind('Use '+name+' from the host'),undefined);
  }
  assert.equal(kind('DEEPSEEK_API_KEY=synthetic-fixture'),undefined);
  assert.equal(kind('DEEPSEEK_API_KEY=synthetic-fixture'+'-'+example),'account-secret');
  assert.equal(kind('DSH_ACCOUNT_ACCESS_TOKEN: '+example),'account-secret');
  for (const query of ['state', 'code']) {
    assert.equal(kind('/oauth/callback?' + query + '=' + example), 'account-secret');
    assert.equal(kind('/oauth/callback?a=1&' + query + '=' + example), 'account-secret');
  }
  assert.equal(kind('/dsh/authorize?authorize_id=' + example), 'account-secret');
  assert.equal(kind(JSON.stringify({ token: example, version: 1, issuer: 'https://example.invalid' })), 'account-secret');
  assert.equal(kind('/api/v0/users/notifications/list'), undefined);
  assert.equal(kind(['','Users','notifications','file.go'].join('/')), 'home-path');
  assert.equal(kind('/api/v0/users/notifications/content ' + ['', 'Users', 'demo', 'core'].join('/')), 'home-path');
  assert.equal(kind('request.Header.Set("x-dsh-auth-token", value)'), undefined);
  assert.equal(kind('/oauth/callback?code=bad'), undefined);
});

test('PNG review catches metadata and trailing bytes', () => {
  const mark = Buffer.from('89504e470d0a1a0a', 'hex');
  const chunk = name => Buffer.concat([Buffer.alloc(4), Buffer.from(name), Buffer.alloc(4)]);
  assert.equal(inspect('screen.png', Buffer.concat([mark, chunk('tEXt')])), 'image-metadata');
  assert.equal(inspect('screen.png', Buffer.concat([mark, chunk('IEND'), Buffer.alloc(1)])), 'image-tail');
});

test('history review catches files only reachable by a lesson tag and hides their content', t => {
  const cwd = mkdtempSync(join(tmpdir(), 'course-history-'));
  t.after(() => rmSync(cwd, { recursive: true, force: true }));
  const env = { PATH: process.env.PATH, HOME: cwd, GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_GLOBAL: '/dev/null' };
  const git = (...args) => execFileSync('git', args, { cwd, env, stdio: 'pipe' });
  const check = (...args) => spawnSync(process.execPath, [resolve('tests/privacy.mjs'), ...args],
    { cwd, env, encoding: 'utf8' });
  git('init', '-q', '-b', 'main');
  git('config', 'user.name', 'Test Contributor');
  git('config', 'user.email', 'author' + '@' + 'example.invalid');
  writeFileSync(join(cwd, 'guide.md'), 'Read this first');
  git('add', 'guide.md');
  git('commit', '-qm', 'Start');
  git('switch', '-qc', 'exercise');
  const marker = 'learner' + '@' + 'private.test';
  writeFileSync(join(cwd, 'guide.md'), marker);
  git('commit', '-qam', 'Exercise');
  git('tag', 'lesson-00');
  git('switch', '-q', 'main');
  git('branch', '-D', 'exercise');
  assert.equal(check().status, 0);
  const old = check('--history');
  assert.equal(old.status, 1);
  assert.match(old.stderr, /mail/);
  assert.equal((old.stderr + old.stdout).includes(marker), false);
  git('tag', '-d', 'lesson-00');
  assert.equal(check('--history').status, 0);

  git('tag', '-a', 'notes', '-m', marker);
  const annotated = check('--history');
  assert.equal(annotated.status, 1);
  assert.equal((annotated.stderr + annotated.stdout).includes(marker), false);
  git('tag', '-d', 'notes');
  git('commit', '--allow-empty', '-qm', marker);
  assert.equal(check('--history').status, 1);
});

test('the reviewed public port fixture contains no user info, query or fragment', () => {
  const suite = JSON.parse(readFileSync(new URL('./fixtures/official-models.json', import.meta.url)));
  const entry = suite.cases.find(x => x.name === 'port');
  assert.ok(entry?.base && URL.canParse(entry.base));
  const url = new URL(entry.base);
  assert.ok(url.protocol === 'https:' && url.hostname === 'api.deepseek.com');
  assert.ok(url.port === '9443' && url.pathname === '/anthropic');
  assert.ok(!url.username && !url.password && !url.search && !url.hash);
});
