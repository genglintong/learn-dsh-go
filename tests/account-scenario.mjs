import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import { createHash, randomBytes } from 'node:crypto';
import { setTimeout as delay } from 'node:timers/promises';
import { once } from 'node:events';

async function waitUntil(fn, label) {
  const end = Date.now() + 4000;
  do {
    if (await fn()) return;
    await delay(8);
  } while (Date.now() < end);
  throw new Error('account did not reach ' + label);
}
const opaque = () => randomBytes(32).toString('base64url');
const challenge = (v) => createHash('sha256').update(v).digest('base64url');
const data = (value) => ({ code: 0, data: { biz_code: 0, biz_data: value } });
const freshProfile = () => ({ email: '', mobile_number: 'fallback', mobile: 'first', id_profile: { name: null } });
const notification = {
  id: 'n +&?',
  created_at: '2026-01-02T03:04:05+08:00',
  display_until: null,
  title: '',
  body: '',
  actions: [
    { label: '', style: 'primary', target: { type: 'app_route', name: 'account' } },
    { label: '', style: 'secondary', target: { type: 'dismiss' } },
  ],
  data: { count: 1 },
};
async function serve(run) {
  const server = createServer(async (req, res) => {
    try {
      let raw = '';
      for await (const chunk of req) raw += chunk;
      const payload = await run(req, res, raw ? JSON.parse(raw) : undefined);
      if (!res.writableEnded) res.end(JSON.stringify(payload));
    } catch {
      res.writeHead(500).end();
    }
  });
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  return {
    origin: 'http://127.0.0.1:' + server.address().port,
    close() {
      server.close();
      server.closeAllConnections();
    },
  };
}
// Every process sees the same loopback traffic. No real browser session, account
// data or authentication material crosses the peer's stdout boundary.
export async function exerciseAccount(connect) {
  let init,
    code,
    grant,
    device,
    authorization,
    mode = '',
    release,
    unblockBalance,
    logouts = 0,
    profileReads = 0,
    cancels = 0,
    exchanges = 0,
    events = 0;
  const failures = [];
  const check = (condition, field) => {
    if (!condition) failures.push(field);
  };
  const accepted = new Set();
  const platform = await serve(async (req, res, body) => {
    const path = req.url;
    const h = req.headers;
    check(!h.authorization && !h['x-api-key'], 'exclusive headers');
    check(
      h['x-client-locale'] === 'zh_CN' &&
        h['x-client-platform'] === 'desktop-mac' &&
        h['x-client-version'] === '1.2.3' &&
        h['x-client-timezone-offset'] === '28800',
      'client headers'
    );
    if (path.startsWith('/auth-api/v0/dsh/')) {
      check(req.method === 'POST' && !h['x-dsh-auth-token'], 'method and privacy');
      if (path.endsWith('/auth_init')) {
        code = opaque();
        authorization = opaque();
        init = body;
        check(
          body.locale === 'zh_CN' &&
            body.login_source === 'web' &&
            body.code_challenge_method === 'S256' &&
            /^[\w-]{43}$/.test(body.code_challenge) &&
            /^[\w-]{43}$/.test(body.state) &&
            /^http:\/\/127\.0\.0\.1:[0-9]+\/oauth\/callback$/.test(body.redirect_uri),
          'initialization'
        );
        if (mode === 'redirect') {
          res.writeHead(302, { location: platform.origin + '/unexpected' }).end();
          return;
        }
        if (mode === 'huge') return data({ padding: 'x'.repeat(65537) });
        if (mode === 'denied') return { code: 0, data: { biz_code: 1, biz_data: {} } };
        if (mode === 'offline') {
          res.writeHead(503).end();
          return;
        }
        return data({
          authorize_url: (mode === 'foreign' ? harness.origin : platform.origin) + '/dsh/authorize?ok=1',
          authorize_id: authorization,
          expires_in: mode === 'short' ? 0.14 : 60,
        });
      }
      check(challenge(body.code_verifier) === init.code_challenge, 'verifier');
      if (path.endsWith('/auth_cancel')) {
        check(body.authorize_id === authorization, 'cancel attempt');
        cancels++;
        return data({});
      }
      if (path.endsWith('/auth_exchange')) {
        exchanges++;
        check(
          body.code === code && body.redirect_uri === init.redirect_uri && body.device_model && body.os_version,
          'exchange'
        );
        device ??= body.device_id;
        check(device === body.device_id && /^[\da-f-]{36}$/.test(device), 'stable device');
        if (mode === 'hold')
          await new Promise((done) => {
            release = done;
          });
        grant = opaque();
        accepted.add(grant);
        return data({
          token: grant,
          user: freshProfile(),
          authorized_url: platform.origin + (mode === 'bad-success' ? '/other' : '/dsh/authorized?done=1'),
        });
      }
    }
    const logout = path === '/auth-api/v0/users/logout';
    check(logout ? accepted.has(h['x-dsh-auth-token']) : h['x-dsh-auth-token'] === grant, 'current platform grant');
    if (logout) {
      check(req.method === 'POST' && !body, 'logout method');
      if (++logouts === 1) {
        res.writeHead(503).end();
        return;
      }
      return data({});
    }
    check(req.method === 'GET', 'read method');
    if (path === '/auth-api/v0/users/current') {
      profileReads++;
      if (mode === 'broken') return data({ email: 42 });
      if (mode === 'unauthorized') {
        res.writeHead(401).end();
        return;
      }
      return data({ ...freshProfile(), mobile: '' });
    }
    if (path === '/api/v0/users/get_user_summary') {
      if (mode === 'delay-balance')
        await new Promise((resolve) => {
          unblockBalance = resolve;
        });
      if (mode === 'expired') return { code: 40003 };
      return data({
        normal_wallets: [{ currency: 'USD', balance: mode === 'broken' ? 'NaN' : '1.00000000000000001' }],
        bonus_wallets: [{ currency: 'CNY', balance: '-.5e-2' }],
      });
    }
    failures.push('unknown platform path');
    return data({});
  });
  const harness = await serve(async (req, res, body) => {
    check(req.headers['x-dsh-auth-token'] === grant && !req.headers.authorization, 'current harness grant');
    const url = new URL(req.url, harness.origin);
    if (url.pathname === '/api/v0/users/notifications/list') {
      return data({
        notifications: [
          {},
          notification,
          { ...notification, actions: [{ label: '', style: 'primary', target: { type: 'open_url' } }] },
        ],
        next_poll_after: mode === 'huge' ? 2147484 : 0.5,
      });
    }
    if (url.pathname === '/api/v0/users/notifications/content') {
      check(url.searchParams.get('id') === notification.id, 'content escaping');
      return data(mode === 'wrong-id' ? { ...notification, id: 'wrong' } : notification);
    }
    if (req.method === 'POST' && url.pathname === '/api/v0/users/notifications/events') {
      check(body.type === 'dismissed' && body.notification_id === notification.id, 'event shape');
      events++;
      return data({ acked: false });
    }
    failures.push('unknown harness path');
    return data({});
  });
  let peer, closed;
  try {
    peer = await connect(platform.origin, harness.origin);
    const ask = peer.ask;
    const phase = async (expected) => waitUntil(async () => (await ask('state')).phase === expected, expected);
    const start = async (which = '', expected = 'waiting-browser') => {
      mode = which;
      await ask('start');
      await phase(expected);
    };
    const callback = async (suffix = '', method = 'GET', want = 400) => {
      const saved = init;
      const r = await fetch(saved.redirect_uri + '?state=' + saved.state + '&code=' + code + suffix, {
        method,
        redirect: 'manual',
      });
      await r.body?.cancel();
      assert.equal(r.status, want);
      assert.equal(r.headers.get('cache-control'), 'no-store');
      if (want === 302)
        assert.ok(r.headers.get('location') === platform.origin + '/dsh/authorized?done=1&login_source=web');
    };
    const login = async () => {
      await start();
      await callback('', 'GET', 302);
      await phase('succeeded');
    };
    assert.equal((await ask('state')).status, 'signed-out');
    assert.equal(await ask('watch'), true);
    assert.equal(await ask('origin'), true);
    assert.equal(await ask('missing'), true);
    for (const [kind, reason] of [
      ['foreign', 'protocol'],
      ['huge', 'protocol'],
      ['denied', 'protocol'],
      ['offline', 'network'],
      ['redirect', 'no-response'],
    ]) {
      await start(kind, 'failed');
      assert.equal((await ask('state')).error, reason, kind);
    }
    await start('short', 'expired');
    await waitUntil(() => cancels === 1, 'expiry cleanup');
    await start();
    assert.equal(await ask('duplicate'), true);
    await ask('cancel');
    await phase('cancelled');
    await waitUntil(() => cancels === 2, 'cancellation');
    await start('bad-success');
    await callback('', 'GET', 200);
    await phase('failed');
    assert.equal((await ask('state')).status, 'signed-out');
    await start('hold');
    await callback('&state=other');
    await callback('&code=other');
    await callback('', 'POST');
    const wrong = await fetch(init.redirect_uri + '?state=bad&code=bad');
    await wrong.body?.cancel();
    assert.equal(wrong.status, 400);
    const finish = callback('', 'GET', 302);
    await waitUntil(() => !!release, 'pending exchange');
    await phase('exchanging');
    await callback('', 'GET', 410);
    release();
    await finish;
    await phase('succeeded');
    assert.equal(exchanges, 2);
    assert.equal((await ask('state')).status, 'credential-stored');
    assert.equal(await ask('access'), true);
    assert.equal(await ask('profile'), 'initial');
    assert.equal(profileReads, 0);
    assert.equal(await ask('observer'), true);
    assert.equal(await ask('identity'), true);
    assert.equal(await ask('profile'), 'live');
    assert.equal(profileReads, 1);
    mode = 'broken';
    assert.equal(await ask('profile'), 'live');
    assert.equal(profileReads, 2);
    assert.equal(await ask('balance'), 'failed');
    mode = '';
    assert.equal(await ask('balance'), 'exact');
    assert.equal(await ask('notices'), true);
    assert.equal(events, 1);
    mode = 'wrong-id';
    assert.equal(await ask('wrong-id'), true);
    mode = 'huge';
    assert.equal(await ask('limit'), true);
    await login();
    await ask('reject-old');
    assert.equal((await ask('state')).status, 'credential-stored');
    assert.equal(await ask('access'), true);
    mode = 'delay-balance';
    assert.equal(await ask('read-later'), true);
    await waitUntil(() => !!unblockBalance, 'held balance');
    assert.equal(await ask('signout'), true);
    unblockBalance();
    assert.equal(await ask('dropped'), true);
    await waitUntil(() => logouts === 2, 'logout retry');
    await login();
    assert.equal(await ask('access'), true);
    await ask('reject-old');
    assert.equal(await ask('expired'), true);
    assert.equal(await ask('expiry-event'), true);
    await login();
    await ask('profile');
    mode = 'unauthorized';
    assert.equal(await ask('profile'), 'none');
    assert.equal((await ask('state')).status, 'signed-out');
    await login();
    mode = 'expired';
    assert.equal(await ask('balance'), 'none');
    assert.equal((await ask('state')).status, 'signed-out');
    assert.equal(logouts, 2);
    assert.deepEqual(failures, []);
  } finally {
    unblockBalance?.();
    release?.();
    platform.close();
    harness.close();
    closed = await peer?.close();
  }
  assert.ok(closed);
}
