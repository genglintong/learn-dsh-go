import { realpathSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { fields, type Fields } from './profile-document.js';
import { inside, invalid, manifest, packageName, type ProfileFiles, type Listing } from './plugin-inventory.js';
import { type Registry, type Spec, parseInstallSpec, registryPlan, attributeFailure } from './plugin-spec.js';
import { inspectionOf, versionFacts, readManifest, updateRefusal, newerVersions } from './plugin-versions.js';
import { readProfileVersionExemptions, evaluatePluginCompatibility } from './plugin-compatibility.js';
import { PackageRunner, registryArgs } from './plugin-package-runner.js';

type Attempt = { registry: Registry; problem?: string };
export type RegistryReply = { registry: Registry; answer?: unknown; attempts: Attempt[]; problem?: string };
export type LookupOptions = { registry?: Registry };
export type Release = ReturnType<typeof newerVersions>[number];
type Version = Release & {
  bundle: boolean;
  deprecated?: string;
  incompatible?: ReturnType<typeof evaluatePluginCompatibility>;
};
export const viewFields = ['name', 'version', 'engines', 'peerDependencies', 'deprecated', 'dsh'];
export const lastObject = (answer: unknown) => {
  const value = Array.isArray(answer) ? answer.at(-1) : answer;
  return fields(value) ? value : undefined;
};
export const registrySelection = (name: string, options: LookupOptions, known: Map<string, Registry>) =>
  options.registry === undefined ? known.get(name) : options.registry;

export class PackageLookup extends PackageRunner {
  readonly installedFrom = new Map<string, Registry>();
  constructor(
    readonly store: ProfileFiles,
    readonly peek: (name: string) => Listing | undefined,
    opts: ConstructorParameters<typeof PackageRunner>[1]
  ) {
    super(store.dir, opts);
  }
  async plan(request: Registry | undefined, signal?: AbortSignal) {
    return registryPlan(request, await this.registries(signal));
  }
  async ask(spec: Spec, columns: string[], plan: Registry[], signal?: AbortSignal): Promise<RegistryReply> {
    const attempts: Attempt[] = [];
    for (const registry of plan) {
      const { result, log, stdout } = await this.run(
        ['view', spec.spec, ...columns, '--json', ...registryArgs(registry), '--config.fetch-retries=0'],
        false,
        signal
      );
      if (!result.kind && !result.truncated) {
        try {
          const answer = JSON.parse(stdout.replace(/\u001b\[[0-9;]*[A-Za-z]/g, '').trim() || 'null');
          attempts.push({ registry });
          return { answer, registry, attempts };
        } catch {}
      }
      const kind = result.kind ?? 'unknown';
      const problem = ['network', 'timeout'].includes(kind)
        ? 'network'
        : ['not-found', 'no-matching-version'].includes(kind)
          ? 'not-found'
          : 'unknown';
      attempts.push({ registry, problem });
      if (attributeFailure(kind, log, spec) !== 'registry') break;
    }
    const last = attempts.at(-1);
    return { problem: last?.problem ?? 'unknown', registry: last?.registry ?? null, attempts };
  }
  known(name: string) {
    const { selected, dependencies } = this.store.profile();
    return (
      selected.includes(name) ||
      Object.hasOwn(dependencies, name) ||
      !!(this.store.anchor && Object.hasOwn(manifest(this.store.anchor).dependencies, name))
    );
  }
  path(file: string) {
    const real = realpathSync(file);
    if (!inside(this.options.localRoot ?? this.dir, real)) throw invalid();
    return real;
  }
  localData(path: string) {
    const root = this.path(path);
    const read = realpathSync(join(root, 'package.json'));
    if (!inside(root, read)) throw invalid();
    return readManifest(read);
  }
  async inspect(input: string, options: LookupOptions = {}, signal?: AbortSignal): Promise<Fields> {
    const refuse = (problem: string, asked?: Attempt[]) => ({
      status: 'refused',
      problem,
      ...(asked ? { registries: asked.map((a) => a.registry) } : {}),
    });
    let spec: Spec;
    try {
      spec = parseInstallSpec(input);
    } catch {
      return refuse('invalid-spec');
    }
    const plan = await this.plan(options.registry, signal),
      registry = plan[0];
    if (spec.kind === 'git' || spec.kind === 'tarball') {
      if (spec.kind === 'tarball' && spec.path) {
        try {
          if (!statSync(this.path(spec.path)).isFile()) throw invalid();
        } catch {
          return refuse('not-a-package');
        }
      }
      return {
        status: 'accepted',
        kind: spec.kind,
        bundle: null,
        registry,
        ...(spec.host ? { host: spec.host } : {}),
      };
    }
    if (spec.kind === 'path') {
      let info: Fields;
      try {
        info = this.localData(spec.path);
      } catch {
        return refuse('not-a-package');
      }
      if (!packageName(info.name)) return refuse('not-a-package');
      if (this.known(info.name)) return refuse('already-installed');
      const r = inspectionOf('path', info, registry);
      return r.bundle ? r : refuse('not-a-bundle');
    }
    if (this.known(spec.name)) return refuse('already-installed');
    const reply = await this.ask(spec, ['name', 'version', 'description', 'dsh'], plan, signal);
    if (reply.problem) return refuse(reply.problem, reply.attempts);
    const info = lastObject(reply.answer);
    if (!info) return refuse('unknown', reply.attempts);
    const r = inspectionOf('registry', info, reply.registry);
    return r.bundle ? { name: spec.name, ...r } : refuse('not-a-bundle', reply.attempts);
  }
  async fetchVersion(
    name: string,
    pub: Release,
    plan: Registry[],
    exempt: Record<string, string[]>,
    signal?: AbortSignal
  ): Promise<{ version?: Version; reply: RegistryReply }> {
    const spec: Spec = { kind: 'registry', name, spec: name + '@' + pub.version };
    const reply = await this.ask(spec, viewFields, plan, signal);
    if (reply.problem) return { reply };
    const facts = versionFacts(lastObject(reply.answer), name, pub.version);
    try {
      if (facts.manifest.name !== name || facts.manifest.version !== pub.version) throw invalid();
      const issue = evaluatePluginCompatibility(facts.manifest, exempt);
      return {
        reply,
        version: {
          ...pub,
          bundle: facts.bundle,
          ...(facts.deprecated ? { deprecated: facts.deprecated } : {}),
          ...(issue && !issue.exempted ? { incompatible: issue } : {}),
        },
      };
    } catch {
      return { reply: { ...reply, problem: 'unknown' } };
    }
  }
  async listVersions(name: string, options: LookupOptions = {}, signal?: AbortSignal): Promise<Fields> {
    const refuse = (problem: string, attempts: Attempt[] = []) => ({ status: 'refused', problem, attempts });
    const target = updateRefusal(this.peek(name), name);
    if (typeof target === 'string' || target.kind !== 'registry') return refuse('not-updatable');
    const plan = await this.plan(registrySelection(name, options, this.installedFrom), signal);
    const list = await this.ask(
      { kind: 'registry', spec: name, name },
      ['versions', 'time', 'dist-tags'],
      plan,
      signal
    );
    if (list.problem) return refuse(list.problem, list.attempts);
    let newer: Release[];
    try {
      newer = newerVersions(list.answer, target.installed);
    } catch {
      return refuse('unknown', list.attempts);
    }
    const top = newer.slice(0, this.config.limit);
    const versions: Version[] = new Array(top.length);
    const exemptions = readProfileVersionExemptions(this.dir);
    let next = 0,
      refusal: Fields | undefined;
    const worker = async () => {
      while (!refusal && next < top.length) {
        const i = next++;
        const found = await this.fetchVersion(name, top[i], [list.registry], exemptions, signal);
        if (found.version) versions[i] = found.version;
        else
          refusal ??= refuse(found.reply.problem ?? 'unknown', [
            ...list.attempts.slice(0, -1),
            ...found.reply.attempts,
          ]);
      }
    };
    const settled = await Promise.allSettled(
      Array.from({ length: Math.min(top.length, this.config.concurrency) }, worker)
    );
    for (const result of settled) if (result.status === 'rejected') throw result.reason;
    return (
      refusal ?? {
        status: 'listed',
        installed: target.installed,
        registry: list.registry,
        attempts: list.attempts,
        versions,
        omitted: newer.length - top.length,
      }
    );
  }
}
