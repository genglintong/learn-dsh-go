import type { Fields, SDKEvent, SDKTimeline } from './sdk-timeline.js';
import type { RequestExtensions } from './runtime.js';

export const deliveryAccepted = 'session-log-deepseek/delivery-accepted';
export const logPlugin = 'session-log-deepseek';
export const packagePlugin = 'plugin-package-inventory-deepseek';
const group = '@deepseek-ai/dsh-';
const profile =
  'agent agent-loop attachment-local compaction-basic compaction-image-offload deepseek-auth deepseek-llm-api-extensions fs-local jobs-local llm llm-deepseek-api-key llm-retry mcp-resources plugin-package-inventory-deepseek sandbox-local sandbox-policy sdk-app sdk-jsonrpc-server session session-checkpoint-policy session-log-deepseek session-persistence-jsonl session-projection session-title subprocess-local system-prompt terminal terminal-bash token-meter tool-bash-persistent tool-fs tool-registry-native tools working-directory';

function allowed(endpoint: string, hosts: string | undefined) {
  if (!hosts) return false;
  try {
    const u = new URL(endpoint);
    if (u.username || u.password || !['https:', 'http:'].includes(u.protocol)) return false;
    return hosts.split(',').some((host) => host.trim().toLowerCase() === u.origin.toLowerCase());
  } catch {
    return false;
  }
}

// Names denote the pinned profile's module interfaces. No local paths,
// private package discovery, or version claims about the teaching runtime.
export class DeliveryConfig {
  readonly logOrigins = process.env.DSH_LOG_ALLOWED_ORIGINS;
  readonly packageOrigins = process.env.DSH_PACKAGES_ALLOWED_ORIGINS;
  maxBytes = 8 * 1024 * 1024;
  private logEnabled = true;
  private packagesEnabled = true;
  private modules = new Map<string, string>(profile.split(' ').map((name) => [name, group + name]));
  constructor() {
    this.modules.set('timer', '@deepseek-ai/cordis-plugin-timer');
  }
  add(id: string, name: string) {
    this.modules.set(id, name);
  }
  disable(id: string, disabled: boolean) {
    if (id === 'persistent-bash') id = 'tool-bash-persistent';
    if (disabled) this.modules.delete(id);
    else this.modules.set(id, group + id);
  }
  configure(id: string, entry: Fields) {
    const invalid = () => new Error('invalid delivery configuration');
    if (Object.keys(entry).length !== 2) throw invalid();
    if (typeof entry.disabled === 'boolean') {
      this.disable(id, entry.disabled);
      return;
    }
    const config = entry.config;
    if (!config || typeof config !== 'object' || Array.isArray(config)) throw invalid();
    for (const [key, value] of Object.entries(config)) {
      if (key === 'enabled' && typeof value === 'boolean') {
        if (id === logPlugin) this.logEnabled = value;
        else this.packagesEnabled = value;
      } else if (
        id === logPlugin &&
        key === 'maxBytes' &&
        typeof value === 'number' &&
        Number.isSafeInteger(value) &&
        value > 0
      ) {
        this.maxBytes = value;
      } else throw invalid();
    }
  }
  logs(endpoint: string) {
    return this.logEnabled && this.modules.has(logPlugin) && allowed(endpoint, this.logOrigins);
  }
  list(endpoint: string) {
    if (!this.packagesEnabled || !this.modules.has(packagePlugin) || !allowed(endpoint, this.packageOrigins))
      return;
    return { version: 1, packages: [...new Set(this.modules.values())].sort().map((name) => ({ name })) };
  }
}

function headerOf(raw: Fields, seedLength: number) {
  const header: Fields = {};
  for (const key of [
    'version',
    'id',
    'createdAt',
    'cwd',
    'parentSession',
    'origin',
    'agentPreset',
    'delegationDepth',
  ]) {
    if (raw[key] !== undefined && !(key === 'delegationDepth' && raw[key] === 0)) header[key] = raw[key];
  }
  if (raw.isSeeded === true) header.seedLength = seedLength;
  return header;
}

type Entry = { event: SDKEvent; bytes: number };
export class SessionDelivery {
  private start = 0;
  private pending: Entry[] = [];
  private broken = false;
  private seedLength = 0;
  private collect: boolean;

  constructor(
    private readonly config: DeliveryConfig,
    private readonly timeline: SDKTimeline,
    private readonly id: string
  ) {
    this.collect =
      timeline.native && config.logs(process.env.DEEPSEEK_BASE_URL || 'https://api.deepseek.com/anthropic');
  }
  observe(internal: SDKEvent) {
    if (!this.collect || this.broken) return;
    try {
      const event = this.timeline.external(internal);
      if (event.seq !== this.start + this.pending.length) return this.block();
      if (event.type === 'session/end-seed' && event.data.inherited === true) this.seedLength = event.seq;
      if (event.type === deliveryAccepted) {
        const { sessionId, sessionFormatVersion = 0, throughSeq } = event.data;
        if (
          typeof sessionFormatVersion !== 'number' ||
          !Number.isSafeInteger(sessionFormatVersion) ||
          sessionFormatVersion < 0 ||
          Object.is(sessionFormatVersion, -0)
        )
          return this.block();
        if (sessionFormatVersion === 4) {
          if (
            typeof sessionId !== 'string' ||
            !sessionId ||
            typeof throughSeq !== 'number' ||
            !Number.isSafeInteger(throughSeq) ||
            throughSeq < 0 ||
            throughSeq >= event.seq ||
            Object.is(throughSeq, -0)
          )
            return this.block();
          if (sessionId === this.id && throughSeq >= this.start) {
            this.pending = this.pending.slice(throughSeq - this.start + 1);
            this.start = throughSeq + 1;
          }
        }
      }
      this.pending.push({ event, bytes: Buffer.byteLength(JSON.stringify(event)) });
    } catch {
      this.block();
    }
  }
  private block() {
    this.broken = true;
    this.pending = [];
  }
  private prefix() {
    if (this.broken || !this.timeline.deliveryHeader || !this.pending.length) return;
    const events: SDKEvent[] = [];
    const field = {
      version: 1,
      sessionFormatVersion: 4,
      session: headerOf(this.timeline.deliveryHeader, this.seedLength),
      afterSeq: this.start - 1,
      throughSeq: 0,
      events,
    };
    let bytes = Buffer.byteLength(JSON.stringify(field)) - 1;
    for (const { event, bytes: size } of this.pending) {
      bytes += size + (events.length ? 1 : 0);
      if (bytes + String(event.seq).length > this.config.maxBytes) break;
      field.throughSeq = event.seq;
      events.push(event);
    }
    if (events.length) return field;
  }
  prepare(endpoint: string, accept: (seq: number) => Promise<void>): ReturnType<RequestExtensions> {
    if (!this.timeline.native) return {};
    const fields: Fields = {};
    const packages = this.config.list(endpoint);
    if (packages) fields.dsh_plugin_packages = packages;
    if (!this.config.logs(endpoint)) return { fields };
    const parent = this.timeline.childOf;
    const field = this.prefix();
    if (!field) return { fields, parent };
    fields.dsh_session_log = field;
    return { fields, parent, accept: () => accept(field.throughSeq) };
  }
}
