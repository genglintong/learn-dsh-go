import { component } from './official-component.mjs';
import { checkRoutes, checkFlows } from './auth-scenario.mjs';
const load = (name) => component(process.env.DSH_TEST_AUTH_ROOT, name);
const [{ Context }, cr, auth, az] = await Promise.all(
  ['cordis', 'dsh-credentials', 'dsh-deepseek-auth', 'dsh-authorization'].map(load)
);
class Memory extends cr.CredentialProvider {
  data = new Map();
  async readRecord(k) {
    return this.data.get(k);
  }
  async describeRecord(k) {
    return { configured: this.data.has(k), writable: true };
  }
  async modifyRecord(k, fn) {
    const current = this.data.get(k);
    const next = await fn(current);
    if (!next) return current;
    await this.block?.();
    this.data.set(k, next);
    this.notifyRecordUpdated(k);
    return next;
  }
  async deleteRecord(k) {
    if (this.data.delete(k)) this.notifyRecordUpdated(k);
  }
}
const ctx = new Context(),
  account = {};
ctx.provide('deepseekAccount', account);
try {
  await ctx.plugin(Memory);
  await ctx.plugin(auth.default);
  await ctx.plugin(az.default);
  if (process.argv[2] === 'routes')
    await checkRoutes({
      router: ctx.deepseekAuth,
      credentials: ctx.credentials,
      account,
      valid: cr.isCredentialRefName,
      parse: cr.parseCredentialKey,
    });
  else
    await checkFlows({
      service: ctx.authorization,
      store: ctx.credentials,
      subscribe: (cb) => ctx.on('authorization/settled', cb),
      decline: () => new az.AuthorizationDeclinedError(),
    });
  console.log('ok');
} finally {
  await ctx.fiber.dispose();
}
