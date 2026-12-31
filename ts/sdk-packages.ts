import { isAbsolute, join } from 'node:path';
import { lstatSync, realpathSync, statSync } from 'node:fs';
import type { PackageOptions, Progress } from './plugin-package-runner.js';
import type { Change } from './plugin-profile.js';
import { packageName, safeEntry } from './plugin-inventory.js';
import { validatePluginVersionExemption } from './plugin-compatibility.js';
import { Failure } from './errors.js';
import type { Fields } from './sdk-timeline.js';

const bad = () => new Failure('gateway/bad-request');
export function publicInstall(r: Change) {
  const result = { ...r, target: r.bundle && packageName(r.bundle) ? r.bundle : '' };
  if (!result.target) delete result.bundle;
  if (result.version)
    try {
      validatePluginVersionExemption('pkg@' + result.version, '1.0.0');
    } catch {
      delete result.version;
    }
  return result;
}
export class LocalArchives {
  readonly config: PackageOptions = {};
  private root?: string;
  private progress: Progress[] = [];
  constructor(dir: string) {
    const { DSH_LESSON_PNPM_NODE: command, DSH_LESSON_PNPM_SCRIPT: program } = process.env;
    if (!command && !program) return;
    if (!command || !program || ![command, program].every((v) => isAbsolute(v) && statSync(v).isFile()))
      throw new Failure('invalid_config');
    this.root = realpathSync(dir);
    this.config = {
      packageManager: {
        command,
        args: [program, '--config.offline=true', '--config.ignore-scripts=true', '--config.ignore-pnpmfile=true'],
      },
      fallbackRegistries: [],
      progress: (e) => {
        if (this.progress.length >= 128) this.progress.shift();
        this.progress.push(e);
      },
    };
  }
  get enabled() {
    return this.root !== undefined;
  }
  file(spec: unknown) {
    if (
      !this.root ||
      typeof spec !== 'string' ||
      !/^[a-z0-9][a-z0-9._-]{0,159}\.(tgz|tar\.gz)$/.test(spec) ||
      /[\r\n]/.test(spec)
    )
      throw bad();
    const path = join(this.root, spec);
    if (!lstatSync(path, { throwIfNoEntry: false })?.isFile()) throw bad();
    return path;
  }
  async request(m: import('./plugin-profile.js').Manager, method: string, params: Fields) {
    if (!this.enabled) throw new Failure('unknown DeepSeek Harness SDK runtime method: ' + method);
    for (const [key, value] of Object.entries(params))
      if (!['spec', 'requestId', 'enabled'].includes(key) || value == null) throw bad();
    const { spec, requestId, enabled } = params;
    if (requestId !== undefined && (typeof requestId !== 'string' || (requestId !== '' && !safeEntry(requestId))))
      throw bad();
    if ((enabled !== undefined && typeof enabled !== 'boolean') || (spec !== undefined && typeof spec !== 'string'))
      throw bad();
    switch (method) {
      case 'pluginManager/progress':
        return [...this.progress];
      case 'pluginManager/inspect':
        return await m.inspect(this.file(spec));
      case 'pluginManager/installBundle':
        return publicInstall(await m.installBundle(this.file(spec), { requestId, enabled }));
      case 'pluginManager/waitForInstall': {
        if (!requestId) throw bad();
        const r = await m.waitForInstall(requestId);
        return r ? publicInstall(r) : null;
      }
      case 'pluginManager/cancelInstall':
        if (!requestId) throw bad();
        return await m.cancelInstall(requestId);
      default:
        throw bad();
    }
  }
}
