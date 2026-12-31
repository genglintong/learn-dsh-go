import { createHash } from 'node:crypto';
import { link, lstat, unlink } from 'node:fs/promises';
import { isAbsolute, join } from 'node:path';
import { parse } from 'yaml';
import { Failure } from './errors.js';
import { readSmallFile } from './pid-lock.js';
import { ConfigEditor } from './profile.js';
import { fields, config, type Fields } from './profile-document.js';
import {
  cloneData,
  plain,
  project,
  redactSecrets,
  form,
  resolve,
  wire,
  reject,
  own,
  type Schema,
  type Secret,
} from './settings-schema.js';
import { applyPathOp, merge, permitted, strip, type Op } from './settings-path.js';
export { redactSecrets, type Schema, type Op };

type Descriptor = {
  ns: string;
  autoGenerate: boolean;
  schema: ReturnType<typeof wire>;
  revision: number;
  applies: 'live';
  value: Fields;
  base: Fields;
  user: Fields;
  secrets: Secret[];
};
type Registration = { schema: Schema; uid: number; policy?: { auto: boolean } };
type Version = { signature?: string; number: number; auto: boolean };
type Change = (current: Fields, base: Fields, schema: Schema) => Fields;
type Listener = (ns: string, revision: number) => void;
class Conflict extends Error {
  readonly code = 'SETTINGS_CONFLICT';
  constructor(
    readonly expected: number,
    readonly actual: number
  ) {
    super('SETTINGS_CONFLICT');
  }
}
export class SettingsForms {
  private readonly plugins = new Map<string, Registration>();
  private readonly revisions = new Map<string, Version>();
  private readonly listeners = new Set<Listener>();
  private uid = 0;
  private closed = false;
  constructor(private editor: ConfigEditor) {}
  get documentPath() {
    return this.editor.documentPath;
  }
  register(ns: string, schema: Schema) {
    if (!ns || this.closed || this.plugins.has(ns) || schema.type !== 'object') throw reject();
    const entry = { schema: structuredClone(schema), uid: ++this.uid };
    this.plugins.set(ns, entry);
    return () => {
      if (this.plugins.get(ns) === entry) this.plugins.delete(ns);
    };
  }
  configure(ns: string, auto: boolean) {
    const entry = this.plugins.get(ns);
    if (this.closed || !entry || entry.policy) throw reject();
    const policy = { auto };
    entry.policy = policy;
    return () => {
      if (entry.policy === policy) delete entry.policy;
    };
  }
  onUpdated(fn: Listener) {
    if (!this.closed) this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  }
  close() {
    this.closed = true;
    this.plugins.clear();
    this.listeners.clear();
  }
  async reload() {
    await this.editor.reload();
    this.describe();
  }
  describe() {
    const result: Descriptor[] = [];
    if (this.closed) return result;
    const active = new Set<string>();
    const events: [string, number][] = [];
    for (const {
      entry: { options },
      inherited,
      override,
    } of this.editor.configuration()) {
      const ns = options.id!,
        plugin = this.plugins.get(ns);
      if (!plugin || options.disabled) continue;
      const schema = form(plugin.schema);
      if (!schema) continue;
      const raw = config(options.config);
      let effective: unknown, initial: unknown;
      try {
        effective = resolve(plugin.schema, raw);
      } catch {
        continue;
      }
      try {
        initial = resolve(plugin.schema, inherited);
      } catch {
        initial = inherited;
      }
      const current = redactSecrets(schema, project(schema, effective));
      const base = redactSecrets(schema, project(schema, initial));
      const user = redactSecrets(schema, project(schema, override));
      const signature = createHash('sha256')
        .update(JSON.stringify([plugin.uid, plugin.schema, raw]))
        .digest('hex');
      const auto = plugin.policy?.auto ?? true;
      const old = this.revisions.get(ns);
      const changed = old?.signature !== signature;
      const revision = old ? old.number + Number(changed) : 0;
      if (changed || old?.auto !== auto) events.push([ns, revision]);
      active.add(ns);
      this.revisions.set(ns, { signature, auto, number: revision });
      result.push({
        ns,
        autoGenerate: auto,
        schema: wire(schema),
        revision,
        applies: 'live',
        value: config(current.value),
        base: config(base.value),
        user: config(user.value),
        secrets: current.secrets,
      });
    }
    for (const [ns, version] of this.revisions) {
      if (!active.has(ns) && version.signature !== undefined) {
        delete version.signature;
        events.push([ns, ++version.number]);
      }
    }
    for (const [ns, revision] of events) for (const handle of this.listeners) handle(ns, revision);
    return result;
  }
  async update(ns: string, patch: Fields, expected?: number) {
    const input = plain(patch);
    await this.write(ns, (current) => merge(current, input), expected);
  }
  async replace(ns: string, section: Fields, expected?: number) {
    const input = plain(section);
    await this.write(ns, (_, base) => merge(base, input), expected);
  }
  async mutate(ns: string, ops: Op[], expected?: number) {
    if (!Array.isArray(ops)) throw reject();
    const input = cloneData(ops) as Op[];
    await this.write(
      ns,
      (current, base, schema) => input.reduce((acc, op) => applyPathOp(schema, acc, base, op), current),
      expected
    );
  }
  private async write(ns: string, apply: Change, expected?: number) {
    const plugin = this.plugins.get(ns),
      entry = this.editor.find(ns);
    if (!plugin || !entry) throw reject();
    const schema = form(plugin.schema);
    if (!schema) throw reject();
    await this.editor.edit(entry, (raw, inherited) => {
      const view = this.describe().find((d) => d.ns === ns);
      if (!view || this.plugins.get(ns) !== plugin) throw reject();
      if (expected !== undefined && view.revision !== expected) throw new Conflict(expected, view.revision);
      const next = plain(apply(config(project(schema, raw)), config(project(schema, inherited)), plugin.schema));
      if (!permitted(plugin.schema, next)) throw reject();
      const result = merge(strip(plugin.schema, raw), next);
      resolve(plugin.schema, result);
      return result;
    });
    this.describe();
  }
  async importLegacy(home: string) {
    const result = { applied: 0, skipped: 0 };
    if (!isAbsolute(home)) throw reject();
    const path = join(home, 'settings.yaml');
    let sections: Fields;
    try {
      const raw = await readSmallFile(path, 4 << 20);
      if (raw === undefined) return result;
      sections = plain(parse(raw, { maxAliasCount: 0, logLevel: 'silent' }) ?? {});
      const info = await lstat(path);
      if (!info.isFile()) throw reject();
      await link(path, path + '.imported');
      const claimed = await lstat(path);
      if (info.dev !== claimed.dev || info.ino !== claimed.ino) throw reject();
      await unlink(path);
    } catch {
      throw reject();
    }
    const names: Record<string, string> = {
      'ui-developer-tools': 'ui-settings',
      'ui-onboarding': 'ui-settings-general',
      shell: process.platform === 'win32' ? 'pwsh-sandbox' : 'bash-sandbox',
    };
    for (const [key, value] of Object.entries(sections)) {
      try {
        await this.update(own(names, key) ?? key, plain(value));
        result.applied++;
      } catch {
        result.skipped++;
      }
    }
    return result;
  }
}

export class RemoteError extends Failure {
  constructor(
    readonly code: string,
    readonly details: Fields = {}
  ) {
    super(code);
  }
}
export class SettingsController {
  constructor(
    private forms: SettingsForms,
    public openTextFile?: (path: string, signal: AbortSignal) => Promise<void>
  ) {}
  describe() {
    return { writable: true, hasDocument: true, namespaces: this.forms.describe() };
  }
  update(ns: string, patch: Fields, expected?: number) {
    return this.write(ns, () => this.forms.update(ns, patch, expected));
  }
  replace(ns: string, section: Fields, expected?: number) {
    return this.write(ns, () => this.forms.replace(ns, section, expected));
  }
  mutate(ns: string, ops: Op[], expected?: number) {
    return this.write(ns, () => this.forms.mutate(ns, ops, expected));
  }
  private async write(ns: string, save: () => Promise<void>) {
    if (typeof ns !== 'string' || !ns) throw new RemoteError('gateway/bad-request');
    try {
      await save();
    } catch (e) {
      if (e instanceof Conflict)
        throw new RemoteError('settings/conflict', { ns, expected: e.expected, actual: e.actual });
      throw new RemoteError('settings/rejected', { ns });
    }
    const view = this.forms.describe().find((v) => v.ns === ns);
    if (!view) throw new RemoteError('gateway/internal');
    return view;
  }
  async openSettingsDocument(signal: AbortSignal) {
    if (signal.aborted) throw new RemoteError('gateway/cancelled');
    if (!this.openTextFile) throw new RemoteError('gateway/internal');
    try {
      await this.openTextFile(this.forms.documentPath, signal);
      return { opened: true };
    } catch {
      throw new RemoteError(signal.aborted ? 'gateway/cancelled' : 'gateway/internal');
    }
  }
}
