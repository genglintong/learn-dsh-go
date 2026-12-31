import { randomUUID } from 'node:crypto';
import {
  addressEntries,
  Inventory,
  errorCode,
  Refusal,
  invalid,
  optionalFile,
  packageName,
  patchFile,
  type ProfileOptions,
} from './plugin-inventory.js';
import { composeEntries, flatten, config, type Fields } from './profile-document.js';
import { parseInstallSpec } from './plugin-spec.js';
import {
  compatibilityFile,
  readProfileCompatibility,
  readProfileVersionExemptions,
  setProfileVersionExemption,
  validatePluginVersionExemption,
} from './plugin-compatibility.js';
import { writerLock } from './pid-lock.js';
import { publish } from './atomic-write.js';
export * from './plugin-compatibility.js';
import { PackageOperations, type InstallOptions, type UpdateOptions } from './plugin-package-operations.js';
import type { LookupOptions } from './plugin-package-lookup.js';
import type { Receipt } from './plugin-package-runner.js';
export type Target = { stage: string; target: string; enabled?: boolean };
type Identity = { target: string | null; version?: string };
export type Change = Target &
  Receipt & {
    changed: boolean;
    application: string;
    restartReason?: string;
    error?: { code: string };
    warnings?: string[];
  };
type Mutation = (r: Change) => Promise<void>;
import { LiveProfile, type HotOptions } from './plugin-hot.js';

export class Manager extends Inventory {
  private hot?: LiveProfile;
  async enableHotReload(options: HotOptions) {
    if (this.closed || this.opts.reconcile || this.hot) throw invalid();
    const hot = new LiveProfile(
      this,
      options,
      (live) => {
        this.live = structuredClone(live);
      },
      (id) => {
        for (const item of this.live) if (item.id === id) item.fiberPhase = 'inactive';
      }
    );
    this.hot = hot;
    try {
      await hot.start();
      this.opts = {
        ...this.opts,
        reconcile: async (rows, required) => {
          const state = await hot.apply(rows, required);
          return { ...state, restartReason: state.restartReason ?? state.pending[0]?.reason };
        },
      };
    } catch (error) {
      await hot.close();
      this.hot = undefined;
      throw error;
    }
  }
  replaceSources(files: string[]) {
    if (!this.hot || this.closed) return Promise.reject(invalid());
    return this.hot.replaceSources(files);
  }
  refreshProfile(required: string[] = []) {
    if (!this.hot || this.closed) return Promise.reject(invalid());
    return this.hot.refresh(required);
  }
  moduleActive(name: string) {
    return !this.closed && this.live.some((v) => v.moduleName === name && v.enabled && v.fiberPhase === 'active');
  }
  private readonly packages = new PackageOperations(this, (name) => this.listing(name)[0], this.opts, {
    change: (reason, req, action) => this.change(reason, req, action),
    select: (name, state) => this.selectBundle(name, state),
    reload: (result, ids) => this.reload(result, ids),
    remove: (name) => this.removeBundle(name),
  });
  override async close() {
    this.packages.lifetime.abort();
    super.close();
    await this.hot?.close();
  }
  registries() {
    return this.packages.registries();
  }
  inspect(spec: string, options?: LookupOptions, signal?: AbortSignal) {
    return this.packages.inspect(spec, options, signal);
  }
  listVersions(name: string, options?: LookupOptions, signal?: AbortSignal) {
    return this.packages.listVersions(name, options, signal);
  }
  installBundle(spec: string, options?: InstallOptions) {
    return this.packages.installBundle(spec, options);
  }
  waitForInstall(id: string) {
    return this.packages.waitForInstall(id);
  }
  cancelInstall(id: string) {
    return this.packages.cancelInstall(id);
  }
  updateBundle(name: string, v: string, options?: UpdateOptions) {
    return this.packages.updateBundle(name, v, options);
  }
  private state() {
    return ['package.json', patchFile, 'pnpm-workspace.yaml', compatibilityFile].map(
      (n) => optionalFile(this.file(n)) ?? ''
    );
  }
  private identify(reason: string, target: string): Identity {
    if (reason === 'plugin')
      return { target: target.length <= 256 && this.live.some((v) => v.entryId === target) ? target : null };
    if (reason === 'install') {
      try {
        const item = parseInstallSpec(target);
        if (item.kind === 'registry') return { target: item.name };
      } catch {}
      return { target: null };
    }
    if (!packageName(target)) return { target: null };
    try {
      const v = this.resolve(target).info.version;
      if (typeof v === 'string') {
        validatePluginVersionExemption(target + '@' + v, v);
        return { target, version: v };
      }
    } catch {}
    return { target };
  }
  private emit(event: Fields) {
    try {
      this.opts.report?.({ ...event, time: new Date().toISOString() });
    } catch {
      /* diagnostic sinks cannot change the operation */
    }
  }
  protected async change(reason: string, request: Target, operation: Mutation, identity?: Identity) {
    const run = () => this.transaction(reason, request, operation, identity);
    return this.hot ? this.hot.queue.runExclusive(run) : run();
  }
  private async transaction(reason: string, request: Target, operation: Mutation, identity?: Identity) {
    const start = { ...request, reason, id: randomUUID(), ...(identity ?? this.identify(reason, request.target)) };
    this.emit({ ...start, phase: 'started' });
    let r: Change;
    try {
      const release = await writerLock(
        this.file('package.json.lock'),
        new AbortController().signal,
        'FILE_LOCK_TIMEOUT'
      );
      try {
        if (this.closed) throw invalid();
        const before = this.state();
        r = { ...request, application: 'applied', changed: false };
        if (!this.opts.reconcile) {
          r.application = 'restart-required';
          r.restartReason = 'no-hmr';
        }
        try {
          await operation(r);
        } catch (e) {
          r.application = 'failed';
          r.error = { code: errorCode(e) };
        }
        if (r.application === 'applied' && r.restartReason) r.application = 'restart-required';
        if (r.application !== 'restart-required') delete r.restartReason;
        r.changed = this.state().some((v, i) => v !== before[i]);
      } finally {
        await release();
      }
    } catch (e) {
      this.emit({ ...start, phase: 'unknown' });
      throw e;
    }
    this.emit({
      ...start,
      phase: 'settled',
      ...(r.bundle && packageName(r.bundle)
        ? { target: r.bundle, ...(r.version ? { version: r.version } : {}) }
        : {}),
      stage: r.stage,
      application: r.application,
      changed: r.changed,
      ...(r.error ? { errorCode: r.error.code } : {}),
      ...(r.restartReason ? { restartReason: r.restartReason } : {}),
    });
    return r;
  }
  protected async reload(r: Change, required: string[] = []) {
    const s = this.snapshot();
    r.warnings = [];
    if (!this.opts.reconcile) return;
    const state = await this.opts.reconcile(s.rows, required);
    if (state.live) this.live = structuredClone(state.live);
    if (state.warnings) r.warnings = [...state.warnings];
    if (state.restartReason) r.restartReason = state.restartReason;
  }
  setPluginEnabled(id: string, enabled: boolean) {
    return this.change('plugin', { stage: 'enable', target: id, enabled }, async (r) => {
      const { rows, patch, base } = this.snapshot();
      const entry = addressEntries(this.live, rows, this.opts.ownerEntryId).find((x) => x.entryId === id);
      if (!entry) throw new Refusal('unknown-plugin');
      if ('readOnlyReason' in entry) throw new Refusal(entry.readOnlyReason);
      if (!entry.patchId) throw invalid();
      if (patch.switchPlugin(base, entry.patchId, entry.moduleName, enabled))
        await publish(this.file(patchFile), patch.render());
      await this.reload(r, enabled ? [entry.patchId] : []);
      if (this.opts.reconcile && this.live.find((x) => x.entryId === id)?.enabled !== enabled)
        r.application = 'overridden';
    });
  }
  protected async selectBundle(name: string, enabled: boolean) {
    const { raw, selected } = this.profile(),
      present = selected.includes(name);
    let ids: string[] = [];
    if (enabled || !present) {
      const item = this.resolve(name);
      if (item.definition.patch === undefined) throw new Refusal('not-bundle');
      if (enabled) {
        this.readiness(item, readProfileVersionExemptions(this.dir));
        const patches = this.patches(item);
        ids = flatten(composeEntries([patches])).flatMap((r) => (r.id ? [r.id] : []));
        if (this.protects(patches)) this.guards.add(name);
      }
    } else {
      let protect = this.guards.has(name);
      try {
        protect ||= this.protects(this.patches(this.resolve(name)));
      } catch {
        /* a missing optional layer can be deselected */
      }
      if (protect) throw new Refusal('management-required');
    }
    if (present === enabled) return ids;
    const dsh = config(raw.dsh);
    const bundles = enabled ? [...selected, name] : selected.filter((v) => v !== name);
    raw.dsh = { ...dsh, profile: { ...config(dsh.profile), bundles } };
    await publish(this.file('package.json'), JSON.stringify(raw, null, 2) + '\n');
    return ids;
  }
  setBundleEnabled(name: string, enabled: boolean) {
    return this.change('bundle', { stage: 'enable', target: name, enabled }, async (r) => {
      const ids = await this.selectBundle(name, enabled);
      await this.reload(r, ids);
    });
  }
  listVersionExemptions() {
    const { exemptions, warnings } = readProfileCompatibility(this.dir);
    return { exemptions, warnings };
  }
  setVersionExemption(key: string, runtime: string, enabled: boolean, risk = false) {
    let id: Identity = { target: null };
    try {
      validatePluginVersionExemption(key, runtime);
      const index = key.lastIndexOf('@');
      id = { target: key.slice(0, index), version: key.slice(index + 1) };
    } catch {}
    return this.change(
      'bundle',
      { stage: 'enable', target: key, enabled },
      async (r) => {
        await setProfileVersionExemption(this.dir, key, runtime, enabled, risk === true);
        await this.reload(r);
      },
      id
    );
  }
  removeBundle(name: string) {
    return this.change('remove', { stage: 'remove', target: name }, async (r) => {
      const item = this.listing(name)[0];
      if (!item?.removable) throw new Refusal('not-removable');
      if (
        !this.opts.reconcile &&
        (this.started.includes(name) || (!item.error && item.rows.some((row) => row.entryId)))
      )
        throw new Refusal('stop-profile');
      if (item.installed && !this.opts.remove && !this.opts.packageManager) throw invalid();
      if (item.enabled) {
        await this.selectBundle(name, false);
        await this.reload(r);
      }
      if (
        item.rows.some((row) =>
          this.live.some((e) => e.fiberPhase === 'active' && row.rowId === e.id && row.moduleName === e.moduleName)
        )
      )
        throw new Refusal('bundle-in-use');
      if (item.installed) {
        if (this.opts.remove) await this.opts.remove(name);
        else await this.packages.removePackage(name, r);
        await this.reload(r);
      }
    });
  }
}
export async function openManager(options: ProfileOptions) {
  return new Manager(options);
}
