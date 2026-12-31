import { realpathSync, unlinkSync } from 'node:fs';
import { join } from 'node:path';
import { publish } from './atomic-write.js';
import { config, type Fields } from './profile-document.js';
import {
  type Inventory,
  optionalFile,
  Refusal,
  invalid,
  inside,
  packageName,
  declaredRows,
} from './plugin-inventory.js';
import type { Registry, Spec } from './plugin-spec.js';
import { readProfileVersionExemptions, evaluatePluginCompatibility } from './plugin-compatibility.js';
import { readManifest } from './plugin-versions.js';
import type { Receipt } from './plugin-package-runner.js';
import { PackageLookup, lastObject } from './plugin-package-lookup.js';

export type Identity = { name: string; version: string };
export type Profile = ReturnType<Inventory['profile']>;
type Backup = Map<string, string | undefined>;
type Snapshot = Map<string, { raw: string; spec: string; dir: string }>;
export class PackageVerifier extends PackageLookup {
  backup() {
    const out: Backup = new Map();
    for (const name of ['package.json', 'pnpm-lock.yaml']) out.set(name, optionalFile(this.store.file(name)));
    if (out.get('package.json') === undefined) throw invalid();
    return out;
  }
  async restore(backup: Backup) {
    const errors: unknown[] = [];
    for (const [name, data] of backup) {
      const file = this.store.file(name);
      try {
        if (optionalFile(file) === data) continue;
        if (data === undefined) unlinkSync(file);
        else await publish(file, data);
      } catch (e) {
        errors.push(e);
      }
    }
    if (errors.length) throw invalid();
  }
  async repair(backup: Backup, r: Receipt) {
    r.repair = 'failed';
    try {
      await this.restore(backup);
      const arg = backup.get('pnpm-lock.yaml') === undefined ? '--config.lockfile=false' : '--frozen-lockfile';
      const { result } = await this.run(
        ['install', arg],
        true,
        AbortSignal.timeout(Math.min(120000, this.config.idle))
      );
      if (!result.kind) r.repair = 'restored';
    } catch {}
  }
  async preflight(spec: Spec, registry: Registry, signal: AbortSignal) {
    let obj: Fields | undefined;
    if (spec.kind === 'path') obj = this.localData(spec.path);
    if (spec.kind === 'registry') {
      const reply = await this.ask(spec, ['name', 'version', 'engines', 'peerDependencies'], [registry], signal);
      obj = lastObject(reply.answer);
    }
    if (!obj) return;
    let problem;
    try {
      problem = evaluatePluginCompatibility(obj, readProfileVersionExemptions(this.dir));
    } catch {
      return;
    }
    if (problem && !problem.exempted) throw new Refusal('incompatible-version');
  }
  direct(profile: Profile) {
    const out: Snapshot = new Map();
    const all = {
      ...config(profile.raw.devDependencies),
      ...profile.dependencies,
      ...config(profile.raw.optionalDependencies),
    };
    for (const [name, spec] of Object.entries(all)) {
      if (!packageName(name) || typeof spec !== 'string' || !spec) throw invalid();
      let dir: string;
      try {
        dir = realpathSync(this.store.file(join('node_modules', name)));
      } catch (e) {
        if ((e as NodeJS.ErrnoException).code === 'ENOENT') continue;
        throw invalid();
      }
      if (!inside(this.dir, dir)) this.path(dir);
      const raw = optionalFile(join(dir, 'package.json'));
      if (raw !== undefined) out.set(name, { raw, spec, dir });
    }
    return out;
  }
  verify(before: Snapshot, after: Profile, want?: Identity) {
    const files = this.direct(after),
      exempt = readProfileVersionExemptions(this.dir);
    if (want && !files.has(want.name)) throw new Refusal('unexpected-package');
    const compatible = (info: Fields) => {
      const issue = evaluatePluginCompatibility(info, exempt);
      if (issue && !issue.exempted) throw new Refusal('incompatible-version');
    };
    for (const [name, entry] of files) {
      const prev = before.get(name);
      const same = prev?.spec === entry.spec && prev.raw === entry.raw;
      if (want && name !== want.name && !same) throw new Refusal('unexpected-package');
      if (same && want?.name !== name) continue;
      const { dir, raw } = entry;
      const info: Fields = JSON.parse(raw),
        definition = config(config(info.dsh).bundle);
      if (want && want.name === name) {
        if (info.name !== name || info.version !== want.version) throw new Refusal('unexpected-package');
        if (definition.patch === undefined) throw new Refusal('not-bundle');
      }
      compatible(info);
      if (config(info.dsh).bundle === undefined) continue;
      const { rows } = declaredRows(this.store.patches({ dir, info, definition }), []);
      const seen = new Set<string>();
      for (const row of rows) {
        const id = row.moduleName;
        if (id.startsWith('.') || id.startsWith('/') || id.includes(':')) continue;
        const part = id
          .split('/')
          .slice(0, id.startsWith('@') ? 2 : 1)
          .join('/');
        if (!packageName(part) || seen.has(part)) continue;
        seen.add(part);
        for (const root of [dir, this.dir]) {
          let sub: string;
          try {
            sub = realpathSync(join(root, 'node_modules', part));
          } catch (e) {
            if ((e as NodeJS.ErrnoException).code === 'ENOENT') continue;
            throw invalid();
          }
          if (!inside(this.dir, sub)) throw invalid();
          const file = realpathSync(join(sub, 'package.json'));
          if (!inside(sub, file)) throw invalid();
          compatible(readManifest(file));
          break;
        }
      }
    }
  }
  installedName(before: Profile, after: Profile, known?: string) {
    const result = Object.keys(after.dependencies).filter((k) => after.dependencies[k] !== before.dependencies[k]);
    if (!result.length && known && Object.hasOwn(after.dependencies, known)) return known;
    if (result.length !== 1) throw new Refusal('ambiguous-install');
    return result[0];
  }
}
