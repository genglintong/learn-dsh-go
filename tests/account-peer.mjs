import { createServer } from 'node:http';
import { once } from 'node:events';
import { createInterface } from 'node:readline';
import { component } from './official-component.mjs';
const platformOrigin = process.env.DSH_TEST_ACCOUNT_URL;
const harnessOrigin = process.env.DSH_TEST_NOTICE_URL;
if (![platformOrigin, harnessOrigin].every((u) => /^http:\/\/127\.0\.0\.1:\d+$/.test(u)))
  throw new Error('loopback required');
const options = {
  platformOrigin,
  harnessOrigin,
  inferenceOrigin: platformOrigin,
  desktopPlatform: 'darwin',
  allowLoopbackHttp: true,
  logoutRetryDelayMs: 10,
  logoutMaxRetries: 2,
};
const client = { locale: 'zh-Hans', version: '1.2.3', timezoneOffsetSeconds: 28800 };
async function original() {
  const [{ Context }, cr, az, web, ac] = await Promise.all(
    ['cordis', 'dsh-credentials', 'dsh-authorization', 'dsh-host-webserver', 'dsh-deepseek-account'].map((name) =>
      component(process.env.DSH_TEST_AUTH_ROOT, name)
    )
  );
  class Memory extends cr.CredentialProvider {
    records = new Map();
    async readRecord(k) {
      return this.records.get(k);
    }
    async describeRecord(k) {
      return { configured: this.records.has(k), writable: true };
    }
    async modifyRecord(k, fn) {
      const next = await fn(this.records.get(k));
      if (next) {
        this.records.set(k, next);
        this.notifyRecordUpdated(k);
      }
      return this.records.get(k);
    }
    async deleteRecord(k) {
      if (this.records.delete(k)) this.notifyRecordUpdated(k);
    }
  }
  const ctx = new Context();
  await ctx.plugin(web.default, { host: '127.0.0.1', port: 0 });
  await ctx.plugin(Memory);
  await ctx.plugin(az.default);
  await ctx.plugin(ac.default, options);
  return {
    account: ctx.deepseekAccount,
    origin: 'http://127.0.0.1:' + ctx.webServer.port,
    dispose: () => ctx.fiber.dispose(),
  };
}
async function local() {
  const { DeepSeekAccount } = await import('../dist/ts/account.js');
  const account = await DeepSeekAccount.open(options);
  const server = createServer(async (req, res) => {
    if (!(await account.callback(req, res))) res.writeHead(404).end();
  });
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  return {
    account,
    origin: 'http://127.0.0.1:' + server.address().port,
    async dispose() {
      server.close();
      server.closeAllConnections();
      await account.close();
    },
  };
}
const { account, origin, dispose } = await (process.argv[2] === 'Original' ? original : local)();
let access, stream, expiry, late;
const abort = new AbortController();
async function command(name) {
  switch (name) {
    case 'watch': {
      stream = account.watchState(abort.signal);
      const first = await stream.next();
      expiry = account.watchExpiry(abort.signal).next();
      const off = account.registerRunningTaskReport(() => true);
      const busy = account.hasRunningAccountTasks();
      off();
      off();
      return (
        first.value?.type === 'snapshot' &&
        first.value.state.status === 'signed-out' &&
        busy &&
        !account.hasRunningAccountTasks()
      );
    }
    case 'observer': {
      const next = await stream.next();
      return next.value?.type === 'credentials-changed' && next.value.state.status === 'credential-stored';
    }
    case 'expiry-event':
      return (await expiry).value === 'session-expired';
    case 'identity': {
      const identity = await account.getDeviceIdentity();
      const s = await account.getPlatformSession();
      return (
        !!identity?.deviceId &&
        !!identity.osVersion &&
        !identity.userId &&
        s?.origin === platformOrigin &&
        !s.userId &&
        !s.requestHeaders['x-client-version']
      );
    }
    case 'read-later':
      late = account.getBalance(client);
      return true;
    case 'dropped':
      return (await late) === null;
    case 'state': {
      const { status, attempt } = await account.getState();
      return { status, phase: attempt?.phase, error: attempt?.errorCode };
    }
    case 'origin': {
      for (const bad of [
        'http://127.0.0.1',
        'http://localhost:0',
        origin + '/other',
        'https://localhost:1234',
        'http://example.invalid:5000',
      ]) {
        try {
          await account.startSignIn(client, bad, 'web');
          return false;
        } catch {}
      }
      return true;
    }
    case 'missing':
      return (await account.getProfile(client)) === null && (await account.getBalance(client)) === null;
    case 'start':
      await account.startSignIn(client, origin, 'web');
      return true;
    case 'duplicate': {
      const a = (await account.getState()).attempt;
      const b = (await account.startSignIn(client, origin, 'web')).attempt;
      await account.cancelSignIn('other');
      return (
        b.id === a.id &&
        b.authorizeUrl === platformOrigin + '/dsh/authorize?ok=1' &&
        b.phase === 'waiting-browser' &&
        (await account.getState()).attempt.id === a.id
      );
    }
    case 'cancel':
      await account.cancelSignIn((await account.getState()).attempt.id);
      return true;
    case 'access': {
      access = await account.resolveRequestCredential(platformOrigin + '/v1/messages');
      return (
        Boolean(access?.headers?.['x-dsh-auth-token']) &&
        !access.revoked.aborted &&
        !(await account.resolveRequestCredential(harnessOrigin + '/v1/messages'))
      );
    }
    case 'profile': {
      const p = await account.getProfile(client);
      if (p === null) return 'none';
      return p.status !== 'ready'
        ? 'failed'
        : p.value.contact === 'first'
          ? 'initial'
          : p.value.contact === 'fallback'
            ? 'live'
            : 'other';
    }
    case 'balance': {
      const b = await account.getBalance(client);
      return b === null
        ? 'none'
        : b.status === 'failed'
          ? 'failed'
          : b.value[0].balance === '1.00000000000000001' && b.bonusWallets[0].balance === '-.5e-2'
            ? 'exact'
            : 'other';
    }
    case 'notices': {
      const batch = await account.getNotifications(client);
      const n = await account.getNotificationContent('n +&?', client);
      return (
        batch.nextPollAfterSeconds === 0.5 &&
        batch.notifications.length === 1 &&
        n.actions.length === 2 &&
        n.data.count === 1 &&
        (await account.reportNotificationEvent(n.id, 'dismissed', client))
      );
    }
    case 'wrong-id':
      try {
        await account.getNotificationContent('n +&?', client);
        return false;
      } catch (e) {
        return e.code === 'protocol';
      }
    case 'limit':
      try {
        await account.getNotifications(client);
        return false;
      } catch (e) {
        return e.code === 'protocol';
      }
    case 'reject-old':
      await access.reject();
      return true;
    case 'signout':
      await Promise.all([account.signOut(client), account.signOut(client)]); // falls through
    case 'expired':
      return (
        access.revoked.aborted &&
        (await account.getState()).status === 'signed-out' &&
        !(await account.resolveRequestCredential(platformOrigin + '/v1/messages'))
      );
    default:
      throw new Error('unknown operation');
  }
}
try {
  for await (const line of createInterface({ input: process.stdin }))
    process.stdout.write(JSON.stringify(await command(line)) + '\n');
} finally {
  abort.abort();
  await stream?.return();
  await dispose();
}
