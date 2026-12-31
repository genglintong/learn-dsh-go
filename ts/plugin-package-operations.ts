import { createRequire } from 'node:module';
import { writerLock } from './pid-lock.js';
import { approveBuilds, recordPendingBuilds } from './plugin-builds.js';
import {
  type Inventory,
  type ProfileOptions,
  type Listing,
  Refusal,
  invalid,
  errorCode,
} from './plugin-inventory.js';
import { evaluatePluginCompatibility, readProfileVersionExemptions } from './plugin-compatibility.js';
import { type Registry, type Spec, parseInstallSpec, pinnedGitOrigin, attributeFailure } from './plugin-spec.js';
import { updateRefusal } from './plugin-versions.js';
import type { Change, Target } from './plugin-profile.js';
import { registryArgs } from './plugin-package-runner.js';
import { registrySelection, type LookupOptions } from './plugin-package-lookup.js';
import { PackageVerifier, type Identity } from './plugin-package-verify.js';

const semver = createRequire(import.meta.url)('semver') as {
  gt: (a: string, b: string) => boolean;
  valid: (v: string) => string | null;
};
export type InstallOptions = LookupOptions & {
  signal?: AbortSignal;
  requestId?: string;
  enabled?: boolean;
  saveExact?: boolean;
  approvedBuilds?: string[];
  expected?: Identity;
};
export type UpdateOptions = LookupOptions & { requestId?: string; spec?: string; approvedBuilds?: string[] };
type Control = { abort: AbortController; applying: boolean; result: Promise<Change> };
type Ports = {
  change: (reason: string, request: Target, action: (r: Change) => Promise<void>) => Promise<Change>;
  select: (name: string, on: boolean) => Promise<string[]>;
  reload: (r: Change, required?: string[]) => Promise<void>;
  remove: (name: string) => Promise<Change>;
};
const failure = (stage: string, target: string, e: unknown): Change => ({
  stage,
  target,
  changed: false,
  application: 'failed',
  error: { code: errorCode(e) },
});
const unsuccessful = (r: Change) => r.application === 'failed' || r.application === 'cancelled';
export class PackageOperations extends PackageVerifier {
  private installs = new Map<string, Control>();
  constructor(
    store: Inventory,
    peek: (name: string) => Listing | undefined,
    readonly opts: ProfileOptions,
    private host: Ports
  ) {
    super(store, peek, opts);
  }
  async removePackage(name: string, r: Change) {
    const registry = this.installedFrom.has(name) ? this.installedFrom.get(name) : this.config.registry;
    const { result } = await this.run(
      ['remove', name, ...(registry ? ['--config.registry=' + registry] : [])],
      true
    );
    r.packageResult = result;
    if (result.kind) throw invalid();
    this.installedFrom.delete(name);
  }
  async waitForInstall(id: string) {
    const c = this.installs.get(id);
    return c ? structuredClone(await c.result) : null;
  }
  async cancelInstall(id: string) {
    const c = this.installs.get(id);
    if (!c) return { status: 'not-running' };
    if (c.applying) return { status: 'too-late' };
    if (!c.abort.signal.aborted) {
      this.emit({ requestId: id, phase: 'cancelling' });
      c.abort.abort();
    }
    await c.result.catch(() => {});
    return { status: 'cancelled' };
  }
  installBundle(input: string, opts: InstallOptions = {}) {
    const id = opts.requestId;
    if (id && this.installs.has(id)) return Promise.resolve(failure('install', input, new Refusal('invalid-spec')));
    const abort = new AbortController();
    const control: Control = {
      abort,
      applying: false,
      result: Promise.resolve().then(() =>
        this.host.change(
          'install',
          { stage: 'install', target: input, enabled: opts.enabled !== false },
          async (r) => {
            const signal = AbortSignal.any([this.lifetime.signal, abort.signal, ...(opts.signal ? [opts.signal] : [])]);
            if (signal.aborted) {
              r.application = 'cancelled';
              return;
            }
            if (!this.executable) throw invalid();
            const spec = parseInstallSpec(input);
            if (input.trim() !== input || input.startsWith('-')) throw new Refusal('invalid-spec');
            const before = this.store.profile();
            let known = spec.kind === 'registry' ? spec.name : undefined;
            if (spec.kind === 'path') {
              const name = this.localData(spec.path).name;
              if (typeof name === 'string') known = name;
            }
            if (spec.kind === 'tarball' && spec.path) this.path(spec.path);
            if (known && this.opts.reconcile && Object.hasOwn(before.dependencies, known))
              throw new Refusal('already-installed');
            if (opts.approvedBuilds) {
              await approveBuilds(this.dir, opts.approvedBuilds);
              r.approvedBuilds = [...opts.approvedBuilds];
            }
            const files = this.backup();
            let name: string,
              release: string | undefined,
              source: Registry = null;
            try {
              const prior = this.direct(before);
              if (spec.kind === 'git' && this.opts.checkOrigin) {
                try {
                  await this.opts.checkOrigin(spec, signal);
                } catch {
                  r.failedAt = 'spec-host';
                  throw invalid();
                }
              }
              const plan = await this.plan(opts.registry, signal);
              r.registries = [];
              for (const [i, registry] of plan.entries()) {
                if (i) await this.restore(files);
                signal.throwIfAborted();
                r.registries.push(registry);
                source = registry;
                if (id)
                  this.emit({
                    requestId: id,
                    phase: 'installing',
                    attempt: { registry, index: i + 1, total: plan.length },
                  });
                await this.preflight(spec, registry, signal);
                const args = [
                  'add',
                  spec.spec,
                  ...(opts.saveExact ? ['--save-exact'] : []),
                  ...registryArgs(registry),
                ];
                const { result, log } = await this.run(args, true, signal);
                r.packageResult = result;
                delete r.failedAt;
                signal.throwIfAborted();
                if (!result.kind) break;
                if (!result.timedOut) {
                  const at = attributeFailure(result.kind, log, spec);
                  if (at !== 'other') r.failedAt = at;
                  if (at === 'registry' && i + 1 < plan.length) continue;
                }
                try {
                  r.pendingBuilds = await recordPendingBuilds(this.dir, log);
                } catch {}
                throw invalid();
              }
              if (!r.packageResult || r.packageResult.kind) throw invalid();
              const after = this.store.profile();
              try {
                this.verify(prior, after, opts.expected);
              } catch (e) {
                r.packageResult.exitCode = 1;
                await this.repair(files, r);
                throw e;
              }
              name = this.installedName(before, after, known);
              const item = this.store.resolve(name);
              if (item.definition.patch === undefined) throw new Refusal('not-bundle');
              const problem = evaluatePluginCompatibility(item.info, readProfileVersionExemptions(this.dir));
              if (problem && !problem.exempted) throw new Refusal('incompatible-version');
              this.store.patches(item);
              if (typeof item.info.version === 'string') release = item.info.version;
              signal.throwIfAborted();
            } catch (e) {
              try {
                await this.restore(files);
              } catch {
                r.repair = 'failed';
                throw invalid();
              }
              if (signal.aborted) {
                r.application = 'cancelled';
                return;
              }
              throw e;
            }
            control.applying = true;
            this.installedFrom.set(name, source);
            if (id) this.emit({ requestId: id, phase: 'applying' });
            r.target = r.bundle = name;
            if (release) r.version = release;
            r.stage = 'enable';
            const ids = opts.enabled === false ? [] : await this.host.select(name, true);
            if (!this.opts.reconcile && Object.hasOwn(before.dependencies, name)) return;
            await this.host.reload(r, ids);
          }
        )
      ),
    };
    if (id) this.installs.set(id, control);
    return control.result.finally(() => {
      if (id) this.installs.delete(id);
    });
  }
  async updateBundle(name: string, to: string, opts: UpdateOptions = {}) {
    const announce = (step: string) => {
      if (opts.requestId) this.emit({ requestId: opts.requestId, step });
    };
    announce('checking');
    const item = this.peek(name);
    const target = updateRefusal(item, name);
    const from = typeof target === 'string' ? '' : target.installed;
    const refused = (error: unknown) => ({ from, to, step: 'check', result: failure('install', name, error) });
    if (!this.executable || typeof target === 'string' || !semver.valid(to) || !semver.gt(to, from))
      return refused(new Refusal('invalid-spec'));
    let spec = name + '@' + to;
    const saveExact = target.kind === 'registry';
    const enabled = item?.enabled;
    const oldRegistry = this.installedFrom.get(name);
    let registry = registrySelection(name, opts, this.installedFrom);
    try {
      if (target.kind === 'git') {
        if (!opts.spec || pinnedGitOrigin(opts.spec) !== target.origin) throw new Refusal('invalid-spec');
        spec = opts.spec;
        if (this.opts.reconcile) await this.opts.checkOrigin?.(parseInstallSpec(spec), this.lifetime.signal);
      } else {
        if (opts.spec !== undefined) throw new Refusal('invalid-spec');
        const plan = await this.plan(registry);
        const answer = await this.fetchVersion(
          name,
          { version: to, tags: [], prerelease: false },
          plan,
          readProfileVersionExemptions(this.dir)
        );
        if (!answer.version) throw invalid();
        if (!answer.version.bundle) throw new Refusal('not-bundle');
        if (answer.version.incompatible) throw new Refusal('incompatible-version');
        registry = answer.reply.registry;
      }
      if (opts.approvedBuilds) {
        const release = await writerLock(
          this.store.file('package.json.lock'),
          this.lifetime.signal,
          'FILE_LOCK_TIMEOUT'
        );
        try {
          await approveBuilds(this.dir, opts.approvedBuilds);
        } finally {
          await release();
        }
      }
    } catch (e) {
      return refused(e);
    }
    const remove = () => this.host.remove(name).catch((e) => failure('remove', name, e));
    if (this.opts.reconcile) {
      announce('removing');
      const r = await remove();
      if (unsuccessful(r)) return { from, to, step: 'remove', result: r };
    }
    announce('installing');
    const result = await this.installBundle(spec, {
      requestId: opts.requestId,
      saveExact,
      enabled,
      registry,
      expected: { name, version: to },
    }).catch((e) => failure('install', spec, e));
    if (opts.approvedBuilds) result.approvedBuilds = [...opts.approvedBuilds];
    if (!this.opts.reconcile || !unsuccessful(result)) return { from, to, step: 'install', result };
    announce('restoring');
    if (result.stage === 'enable') await remove();
    const previous = target.kind === 'git' ? target.source : name + '@' + from;
    const restore = await this.installBundle(previous, { saveExact, enabled, registry: oldRegistry }).catch((e) =>
      failure('install', previous, e)
    );
    return { from, to, step: 'install', result, restore };
  }
}
