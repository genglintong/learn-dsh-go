import { createHash } from 'node:crypto';
import { setTimeout as delay } from 'node:timers/promises';
import { object, type Fields } from './sdk-timeline.js';
import type { MCPConfig } from './mcp-config.js';
import { Connection, invalidResult, ProtocolError } from './mcp-wire.js';
import { mcpSpecs } from './mcp-schema.js';
import { failure, invalidTool, projectTool, renderResource, requestFailure, validator } from './mcp-results.js';
import { toolDetails, type Tool, type ToolResult } from './tools.js';
import { checkedTool, invalidArgs } from './tool-input.js';

export function publicName(server: string, raw: string) {
  const original = 'mcp__' + server + '__' + raw;
  const normal = original.replace(/[^a-zA-Z0-9_-]/g, '_');
  if (normal === original && normal.length <= 64) return normal;
  return (
    normal.slice(0, 51) +
    '_' +
    createHash('sha256')
      .update(server + '\0' + raw)
      .digest('hex')
      .slice(0, 12)
  );
}
type Entry = {
  raw: string;
  name: string;
  description: string;
  schema: Fields;
  check: ReturnType<typeof validator>;
};
type Generation = { conn: Connection; offers: Map<string, Entry> };

class Server {
  active?: Generation;
  private readonly loaded = new Map<string, Set<string>>();
  private attempts = 0;
  private work?: Promise<void>;
  private first?: Promise<void>;
  private readonly life = new AbortController();
  constructor(readonly cfg: MCPConfig) {}
  start() {
    return (this.first ??= this.connect());
  }
  private async connect() {
    const { cfg } = this;
    const signal = AbortSignal.any([this.life.signal, AbortSignal.timeout(cfg.startup)]);
    let conn: Connection | undefined;
    try {
      conn = new Connection(cfg);
      await conn.initialize(signal);
      const gen = await this.discover(conn, signal);
      this.publish(gen);
      this.work = this.monitor(conn);
    } catch {
      await conn?.close();
      this.work = this.retry();
    }
  }
  private async retry() {
    const { retry } = this.cfg;
    if (!retry.enabled || this.attempts >= retry.attempts || this.life.signal.aborted) return;
    const wait = Math.min(retry.max, retry.initial * 2 ** this.attempts++);
    try {
      await delay(wait, undefined, { signal: this.life.signal });
    } catch {
      return;
    }
    if (!this.life.signal.aborted) await this.connect();
  }
  private readonly replacements = new WeakMap<Connection, Promise<Generation | undefined>>();
  private async monitor(conn: Connection) {
    let settle!: (gen: Generation | undefined) => void;
    this.replacements.set(
      conn,
      new Promise((resolve) => {
        settle = resolve;
      })
    );
    const since = Date.now();
    const stop = AbortSignal.any([this.life.signal, conn.disconnected]);
    let pending = false,
      refreshing: Promise<void> | undefined;
    const refresh = async () => {
      while (pending && !stop.aborted) {
        pending = false;
        try {
          const next = await this.discover(conn, AbortSignal.any([stop, AbortSignal.timeout(this.cfg.timeout)]));
          if (!stop.aborted) this.publish(next);
        } catch {
          /* Keep the previous, complete generation. */
        }
      }
    };
    conn.onChange(() => {
      pending = true;
      if (!refreshing)
        refreshing = refresh().finally(() => {
          refreshing = undefined;
        });
    });
    if (!stop.aborted)
      await new Promise<void>((resolve) => stop.addEventListener('abort', () => resolve(), { once: true }));
    this.active = undefined;
    await conn.close();
    await refreshing;
    if (Date.now() - since >= this.cfg.retry.max) this.attempts = 0;
    if (!this.life.signal.aborted) await this.retry();
    settle(this.active);
  }
  private publish(gen: Generation) {
    // A disconnect alone preserves selections. A successful listing without
    // the name retires it, so a future tool of that name needs a fresh load.
    for (const loaded of this.loaded.values()) {
      for (const raw of loaded) if (!gen.offers.has(raw)) loaded.delete(raw);
    }
    this.active = gen;
  }
  async close() {
    this.life.abort();
    await this.first;
    await this.work;
  }
  forget(id: string) {
    this.loaded.delete(id);
  }
  private async discover(conn: Connection, signal: AbortSignal): Promise<Generation> {
    const offers = new Map<string, Entry>(),
      names = new Set<string>();
    if (conn.capabilities.tools === undefined) return { conn, offers };
    const tools = (await conn.pages('tools/list', 'tools', {}, signal)).tools as unknown[];
    for (const tool of tools) {
      if (
        !object(tool) ||
        typeof tool.name !== 'string' ||
        !tool.name ||
        !object(tool.inputSchema) ||
        tool.inputSchema.type !== 'object'
      )
        throw invalidResult();
      const raw = tool.name,
        name = publicName(this.cfg.name, raw);
      if (names.has(name)) throw invalidResult();
      names.add(name);
      if (this.cfg.lazy && raw === 'load_tools') continue;
      offers.set(raw, {
        raw,
        name,
        description: typeof tool.description === 'string' ? tool.description : '',
        schema: tool.inputSchema,
        check: validator(tool.outputSchema),
      });
    }
    return { conn, offers };
  }
  tools(id: string): Tool[] {
    const gen = this.active;
    if (!gen) return [];
    const tools: Tool[] = this.cfg.lazy ? [this.loader(id)] : [];
    for (const entry of gen.offers.values()) {
      const { raw, name, description, schema } = entry;
      if (this.cfg.lazy && !this.loaded.get(id)?.has(raw)) continue;
      tools.push({
        definition: { type: 'function', function: { name, description, parameters: schema } },
        current: () => this.active === gen && (!this.cfg.lazy || this.loaded.get(id)?.has(raw) === true),
        run: () => undefined,
        runContext: (input, signal) => this.send(gen, entry, input, signal, true),
      });
    }
    return tools;
  }

  private async send(
    gen: Generation,
    entry: Entry,
    input: Fields,
    parent: AbortSignal,
    canRetry: boolean
  ): Promise<ToolResult> {
    const { raw, check } = entry;
    if (check === false) return invalidTool(raw, 'its output schema cannot be compiled');
    try {
      const result = await gen.conn.call(
        'tools/call',
        { name: raw, arguments: input },
        AbortSignal.any([parent, AbortSignal.timeout(this.cfg.timeout)])
      );
      return projectTool(this.cfg, raw, result, check);
    } catch (err) {
      if (canRetry && err instanceof ProtocolError && err.code === 'MCP_SERVER_UNAVAILABLE' && !parent.aborted) {
        const signal = AbortSignal.any([parent, AbortSignal.timeout(this.cfg.timeout)]);
        const next = await Promise.race([
          this.replacements.get(gen.conn),
          new Promise<undefined>((resolve) =>
            signal.addEventListener('abort', () => resolve(undefined), { once: true })
          ),
        ]);
        const tool = next?.offers.get(raw);
        if (next && tool && !signal.aborted) return this.send(next, tool, input, parent, false);
      }
      return requestFailure(this.cfg, 'tool "' + raw + '"', err);
    }
  }

  async resource(name: string, input: Fields, parent: AbortSignal): Promise<ToolResult> {
    const gen = this.active;
    if (!gen) return failure('MCP server disconnected', 'MCP_SERVER_UNAVAILABLE');
    const { conn } = gen;
    const signal = AbortSignal.any([parent, AbortSignal.timeout(this.cfg.timeout)]);
    const templates = name === 'list_mcp_resource_templates';
    const method =
      name === 'read_mcp_resource' ? 'resources/read' : templates ? 'resources/templates/list' : 'resources/list';
    try {
      if (method === 'resources/read') {
        const result = await conn.call(method, { uri: input.uri }, signal);
        if (!Array.isArray(result.contents)) throw invalidResult();
        return renderResource(this.cfg.name, result);
      }
      const key = templates ? 'resourceTemplates' : 'resources';
      const data =
        conn.capabilities.resources === undefined
          ? { [key]: [] }
          : await conn.pages(method, key, input.cursor === undefined ? {} : { cursor: input.cursor }, signal);
      return renderResource(this.cfg.name, data);
    } catch (err) {
      return requestFailure(this.cfg, method, err);
    }
  }

  catalog() {
    const { name, summary } = this.cfg;
    const gen = this.active;
    if (!this.cfg.lazy || !gen?.offers.size) return '';
    const rows = [...gen.offers.keys()].sort().map((raw) => {
      let text = gen.offers.get(raw)!.description.trim().split('\n', 1)[0].replace(/\s+/g, ' ').trim();
      if (text.length > summary) text = text.slice(0, summary - 3).replace(/[\ud800-\udbff]$/, '') + '...';
      return '- ' + raw + (text ? ': ' + text : '');
    });
    return (
      '### On-demand tools from MCP server ' +
      name +
      '\n\nThese tools are not in your tool list. Before calling one, load it with ' +
      publicName(name, 'load_tools') +
      '.\n\n' +
      rows.join('\n')
    );
  }

  private loader(id: string) {
    const server = this.cfg.name,
      name = publicName(server, 'load_tools');
    return checkedTool(
      {
        name,
        description:
          'Add tools from MCP server ' +
          server +
          ' to your tool list. The system prompt lists them under "On-demand tools from MCP server ' +
          server +
          '"',
        properties: {
          tools: {
            type: 'array',
            description: 'Tool names exactly as that list shows them.',
            items: { type: 'string' },
          },
        },
        required: ['tools'],
      },
      async (args) => {
        const requested = args.tools as string[];
        const reject = (why: string): ToolResult => ({ text: 'Error: ' + why, [toolDetails]: { isError: true } });
        if (!requested.length) return reject(name + ' requires at least one tool name');
        if (!this.active) return failure('MCP server disconnected', 'MCP_SERVER_UNAVAILABLE');
        const { offers } = this.active;
        const unknown = requested.filter((raw) => !offers.has(raw)).map((raw) => '"' + raw + '"');
        if (unknown.length)
          return reject(
            'MCP server ' +
              server +
              ' does not offer ' +
              unknown.join(', ') +
              '; use names from its on-demand tool list'
          );
        const present = this.loaded.get(id) ?? new Set<string>(),
          added: string[] = [],
          already: string[] = [];
        for (const raw of new Set(requested)) {
          const tool = offers.get(raw)!;
          if (present.has(raw)) already.push(tool.name);
          else {
            present.add(raw);
            added.push(tool.name);
          }
        }
        this.loaded.set(id, present);
        return {
          text: [
            added.length ? 'Loaded: ' + added.join(', ') + '.' : '',
            already.length ? 'Already loaded: ' + already.join(', ') + '.' : '',
          ]
            .filter(Boolean)
            .join('\n'),
        };
      }
    );
  }
}
export class MCPHost {
  private readonly servers: Server[];
  constructor(
    configs: MCPConfig[],
    private readonly resources: boolean
  ) {
    this.servers = configs.map((c) => new Server(c)).sort((a, b) => (a.cfg.name < b.cfg.name ? -1 : 1));
  }
  async start() {
    await Promise.all(this.servers.map((s) => s.start()));
  }
  requiredReady() {
    return this.servers.every(s => !s.cfg.fail || !!s.active);
  }
  async close() {
    await Promise.all(this.servers.map((s) => s.close()));
  }
  forget(id: string) {
    for (const s of this.servers) s.forget(id);
  }
  tools(id: string) {
    const active = new Map(this.servers.filter((s) => s.active).map((s) => [s.cfg.name, s]));
    if (!active.size) return [];
    const out = this.servers.flatMap((s) => s.tools(id));
    if (!this.resources) return out;
    for (const spec of mcpSpecs)
      out.push(
        checkedTool(spec, async (args, signal) => {
          const server = active.get(String(args.server));
          if (!server)
            return invalidArgs(
              'server: MCP resource server "' + args.server + '" is unavailable in this agent\'s scope'
            );
          return server.resource(spec.name, args, signal);
        })
      );
    return out;
  }
  sections() {
    const out: Record<string, string> = {},
      names: string[] = [];
    for (const s of this.servers) {
      if (!s.active) continue;
      const { name } = s.cfg;
      names.push(name);
      const instruction = s.active.conn.instructions;
      if (instruction) out['mcp:' + name] = instruction;
      const catalog = s.catalog();
      if (catalog) out['mcp:' + name + ':tools'] = catalog;
    }
    if (this.resources && names.length)
      out['mcp-resource-servers'] =
        '## MCP resource servers\n\nUse list_mcp_resources, list_mcp_resource_templates, or read_mcp_resource with one of these names as the server argument: ' +
        JSON.stringify(names) +
        '.';
    return out;
  }
}
