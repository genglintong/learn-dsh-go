import { Failure } from './errors.js';
import { Manager, validatePluginVersionExemption } from './plugin-profile.js';
import { safeEntry, packageName } from './plugin-inventory.js';
import { expandPluginReferenceMessages } from './plugin-reference.js';
import { object, type Fields } from './sdk-timeline.js';
import { isPluginReference, type UserMessage } from './sdk-recover.js';

import { LocalArchives } from './sdk-packages.js';
export class SDKPlugins {
  readonly archives: LocalArchives;
  readonly manager: Manager;
  private events: Fields[] = [];
  constructor(dir: string) {
    try {
      this.archives = new LocalArchives(dir);
      this.manager = new Manager({
        ...this.archives.config,
        dir,
        ownerEntryId: 'include:manager',
        report: (event) => {
          if (event.reason === 'plugin' && typeof event.target === 'string' && !safeEntry(event.target))
            event.target = null;
          if (this.events.length >= 128) this.events.shift();
          this.events.push(event);
        },
      });
    } catch {
      throw new Failure('invalid_config');
    }
  }
  close() {
    return this.manager.close();
  }
  async recall(
    cwd: string,
    inputs: UserMessage[],
    id: () => string,
    signal: AbortSignal
  ): Promise<UserMessage | undefined> {
    const out = await expandPluginReferenceMessages(cwd, inputs, signal, this.manager.referenceReader());
    if (out.length === inputs.length) return;
    const { source, content } = out.at(-1)!;
    if (
      !object(source) ||
      !isPluginReference(source) ||
      !Array.isArray(content) ||
      content[0]?.type !== 'text' ||
      typeof content[0].text !== 'string'
    )
      throw new Failure('plugin-manager/unavailable');
    return { id: id(), role: 'user', source, content: [{ type: 'text', text: content[0].text }] };
  }
  async request(method: string, params: Fields): Promise<Fields | readonly object[] | null> {
    const m = this.manager;
    const bad = () => new Failure('gateway/bad-request');
    const string = (v: unknown) => {
      if (typeof v !== 'string' || !v) throw bad();
      return v;
    };
    const flag = (v: unknown) => {
      if (typeof v !== 'boolean') throw bad();
      return v;
    };
    try {
      let r;
      switch (method) {
        case 'pluginManager/installBundle':
        case 'pluginManager/inspect':
        case 'pluginManager/waitForInstall':
        case 'pluginManager/cancelInstall':
        case 'pluginManager/progress':
          return await this.archives.request(m, method, params);
        case 'pluginManager/listPlugins':
          return await m.listPublicPlugins();
        case 'pluginManager/listBundles':
          return await m.listPublicBundles();
        case 'pluginManager/listVersionExemptions':
          return m.listVersionExemptions();
        case 'pluginManager/operations':
          return [...this.events];
        case 'pluginManager/removeBundle':
          r = await m.removeBundle(string(params.name));
          break;
        case 'pluginManager/setPluginEnabled':
          r = await m.setPluginEnabled(string(params.entryId), flag(params.enabled));
          break;
        case 'pluginManager/setBundleEnabled':
          r = await m.setBundleEnabled(string(params.name), flag(params.enabled));
          break;
        case 'pluginManager/setVersionExemption':
          r = await m.setVersionExemption(
            string(params.packageVersion),
            string(params.runtimeVersion),
            flag(params.enabled),
            params.acceptRisk === undefined ? false : flag(params.acceptRisk)
          );
          break;
        default:
          throw bad();
      }
      return publicPluginChange(r);
    } catch (e) {
      if (
        e instanceof Failure &&
        (e.message === 'gateway/bad-request' ||
          e.message.startsWith('unknown DeepSeek Harness SDK runtime method: '))
      )
        throw e;
      throw new Failure('plugin-manager/unavailable');
    }
  }
}

export function publicPluginChange(r: import('./plugin-profile.js').Change) {
  if (r.error?.code === 'unknown-plugin') r.target = '';
  else if (!safeEntry(r.target) && !packageName(r.target)) {
    try {
      validatePluginVersionExemption(r.target, '1.0.0');
    } catch {
      r.target = '';
    }
  }
  return r;
}
