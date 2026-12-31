import { readFileSync } from 'node:fs';
import { lstat, realpath, stat as readStat } from 'node:fs/promises';
import { resolve } from 'node:path';
import { appDefinition } from './app-spec.js';
import { gateError } from './sdk-approval.js';
import { object, type Fields } from './sdk-timeline.js';
import { toolDetails, type Tool, type ToolDefinition } from './tools.js';
import { getDshRuntimeVersion } from './plugin-compatibility.js';

import { check } from './workflow-structured.js';
import { invalidArgs } from './tool-input.js';
class CatalogMiss extends Error {}

const read = (file: string) => JSON.parse(readFileSync(new URL('../../go/' + file, import.meta.url), 'utf8'));
const directory = read('internal/appspec/directory.json') as {
  providers: { id: string; methods: { name: string; inputSchema: Fields }[] }[];
};
type API = {
  TYPE_API: { name: string; declaration: string }[];
  SERVICE_API: { key: string; summary: string; description: string; methods: { signature: string }[] }[];
  EVENT_API: {
    name: string;
    summary: string;
    description: string;
    mode: string;
    signature: string;
    parameters: unknown[];
  }[];
};
let api: API | undefined;
let declarations: Record<string, Fields> | undefined;

function closure(types: API['TYPE_API'], seeds: string[]) {
  const lookup = new Map(types.map((entry) => [entry.name, entry.declaration]));
  const used = new Set<string>();
  for (let i = 0; i < seeds.length; i++) {
    for (const key of seeds[i].match(/\w+/g) ?? []) {
      if (used.has(key) || !lookup.has(key)) continue;
      used.add(key);
      seeds.push(lookup.get(key)!);
    }
  }
  return types.filter((entry) => used.has(entry.name));
}

function service({ SERVICE_API: rows, TYPE_API: types }: API, key: unknown) {
  if (key === undefined)
    return {
      mode: 'catalog',
      services: rows.map((r) => ({
        key: r.key,
        description: r.summary,
        methods: r.methods.map((m) => ({ signature: m.signature })),
      })),
    };
  const entry = rows.find((r) => r.key === key);
  if (!entry) throw new CatalogMiss('no catalogued Service named "' + key + '"');
  const name = entry.key;
  const expression = /^[a-zA-Z_$][a-zA-Z0-9_$]*$/.test(name) ? 'ctx.' + name : 'ctx[' + JSON.stringify(name) + ']';
  const access = {
    optional: { expression: 'ctx.get(' + JSON.stringify(name) + ')', requiresUndefinedCheck: true },
    hardDependency: { inject: [name], expression },
  };
  return {
    mode: 'service',
    service: { key: name, description: entry.description, access, methods: entry.methods },
    referencedTypes: closure(
      types,
      entry.methods.map((m) => m.signature)
    ),
  };
}

function event({ EVENT_API: rows, TYPE_API: types }: API, key: unknown) {
  if (key === undefined)
    return {
      mode: 'catalog',
      events: rows.map((e) => ({ name: e.name, description: e.summary, mode: e.mode, signature: e.signature })),
    };
  const item = rows.find((e) => e.name === key);
  if (!item) throw new CatalogMiss('no catalogued Event named "' + key + '"');
  const { name, description, mode, signature, parameters } = item;
  return {
    mode: 'event',
    event: { name, description, mode, signature, parameters },
    referencedTypes: closure(types, [signature]),
  };
}

class InspectError extends Error {
  constructor(
    readonly code: string,
    message: string
  ) {
    super(message);
  }
}

function inactive(row: Fields) {
  if (row.id === 'session-telemetry-otel' && process.env.DSH_TELEMETRY_DISABLED) return true;
  if (!object(row.disabled)) return row.disabled === true;
  switch (row.disabled.__jsExpr) {
    case "process.platform === 'win32'":
      return process.platform === 'win32';
    case "process.platform !== 'win32'":
      return process.platform !== 'win32';
    case '!process.env.DSH_PRIMARY_RUNTIME':
      return !process.env.DSH_PRIMARY_RUNTIME;
    default:
      return false;
  }
}

function publicSchema(node: unknown): unknown {
  if (Array.isArray(node)) return node.map(publicSchema);
  if (!object(node)) return node;
  const result: Fields = {};
  for (const [key, child] of Object.entries(node)) {
    if (key === 'default' && object(child) && child.$dshDefault) continue;
    result[key] = publicSchema(child);
  }
  return result;
}

let loaderExpression: Fields | undefined;

function describe(entry: { id: string; name: string; status: string }, decl: Fields | undefined) {
  if (entry.status !== 'schema' || !decl || !object(decl.schema)) return entry;
  const schema = publicSchema(decl.schema) as Fields;
  schema.$schema = 'https://json-schema.org/draft/2020-12/schema';
  schema.$defs = {
    loaderExpression: (loaderExpression ??= read('profiles/catalog/structure.json').definitions.loaderExpression),
  };
  const limitations = Array.isArray(decl.notes) ? decl.notes.map((n) => n.message) : [];
  return { ...entry, acceptsMissing: limitations.length ? 'unknown' : decl.required !== true, limitations, schema };
}

function configs(input: Fields, rows: Fields[]) {
  const offset = input.offset ?? 0,
    limit = input.limit ?? 25;
  if (typeof offset !== 'number' || !Number.isInteger(offset) || offset < 0)
    throw new InspectError('INVALID_ARGS', 'offset must be a non-negative integer');
  if (typeof limit !== 'number' || !Number.isInteger(limit) || limit < 1 || limit > 100)
    throw new InspectError('INVALID_ARGS', 'limit must be an integer from 1 to 100');
  for (const key of ['entry', 'name'])
    if (input[key] === '') throw new InspectError('INVALID_ARGS', key + ' must be a non-empty string');
  const schemas = (declarations ??= read('profiles/catalog/declarations.json') as Record<string, Fields>);
  const entries = [{ id: 'include', patchId: 'include', name: 'cordis:include', status: 'tree' }];
  for (const row of rows) {
    const { id, name } = row;
    if (typeof id !== 'string' || typeof name !== 'string') continue;
    entries.push({
      id: 'include:' + id,
      patchId: id,
      name,
      status: row.group === true ? 'tree' : inactive(row) ? 'inactive' : schemas[name]?.schema ? 'schema' : 'absent',
    });
  }
  if (input.entry !== undefined) {
    const found = entries.find((e) => e.id === input.entry);
    if (!found) throw new InspectError('INSPECT_TARGET_NOT_FOUND', 'unknown entry id ' + JSON.stringify(input.entry));
    return describe(found, schemas[found.name]);
  }
  const visible = entries.filter((e) => input.name === undefined || input.name === e.name);
  return {
    entries: visible.slice(offset, offset + limit),
    total: visible.length,
    nextOffset: offset + limit < visible.length ? offset + limit : null,
  };
}

function inspect(query: unknown, tools: () => ToolDefinition['function'][], rows: Fields[]) {
  if (query === undefined) return directory;
  if (!object(query)) throw new InspectError('INVALID_ARGS', 'invalid inspect query');
  const { provider, platform, method } = query;
  const registration = directory.providers.find((p) => p.id === provider);
  if (!registration || platform !== 'host')
    throw new InspectError(
      'INSPECT_PROVIDER_NOT_FOUND',
      (platform === 'client' ? 'Client' : 'Host') + ' Cordis inspect provider "' + provider + '" is not registered'
    );
  const selected = registration.methods.find((m) => m.name === method);
  if (!selected)
    throw new InspectError(
      'INSPECT_METHOD_NOT_FOUND',
      'Cordis inspect provider "' + provider + '" has no method "' + method + '"'
    );
  const prefix = 'Host Cordis inspect ' + provider + '.' + method;
  const input = query.input ?? {};
  const problem = check(selected.inputSchema, input, 'input');
  if (problem || !object(input))
    throw new InspectError('INSPECT_INVALID_INPUT', prefix + ' rejected input: ' + problem);
  let data: unknown;
  try {
    switch (provider) {
      case 'Runtime':
        data = { version: getDshRuntimeVersion() };
        break;
      case 'Tool':
        data = { tools: tools() };
        break;
      case 'Config':
        data = configs(input, rows);
        break;
      case 'Service':
        data = service((api ??= read('internal/appspec/api.json')), input.service);
        break;
      case 'Event':
        data = event((api ??= read('internal/appspec/api.json')), input.event);
        break;
    }
  } catch (e) {
    if (e instanceof InspectError) throw e;
    // Never project a path from an I/O failure into the tool result.
    const detail = e instanceof CatalogMiss ? e.message : 'query unavailable';
    throw new InspectError('INSPECT_FAILED', prefix + ' failed: ' + detail);
  }
  return { platform, provider, method, data };
}

export function inspectTool(tools: () => ToolDefinition['function'][], rows: Fields[]): Tool {
  const definition = appDefinition('cordis_inspect');
  return {
    definition,
    concurrencySafe: true,
    run: (args) => {
      const problem = check(definition.function.parameters, args);
      if (problem) return invalidArgs(problem);
      try {
        return JSON.stringify(inspect(args.query, tools, rows), null, 2);
      } catch (error) {
        if (!(error instanceof InspectError)) return gateError('InspectError', 'INSPECT_FAILED', 'query unavailable');
        return error.code === 'INVALID_ARGS'
          ? invalidArgs(error.message)
          : gateError('InspectError', error.code, error.message);
      }
    },
  };
}

export function presentTool(directory: () => string, maxFiles: number): Tool {
  const definition = appDefinition('present');
  return {
    definition,
    run: () => undefined,
    runContext: async (args, signal) => {
      const problem = check(definition.function.parameters, args);
      if (problem) return invalidArgs(problem);
      const { files } = args;
      const invalid = invalidArgs;
      if (!Array.isArray(files) || !files.length || files.length > maxFiles)
        return invalid('present accepts 1 to ' + maxFiles + ' files');
      const cwd = directory(),
        presented = [];
      for (const file of files) {
        signal.throwIfAborted();
        if (!object(file) || typeof file.path !== 'string' || !file.path.trim())
          return invalid('present requires a non-empty file path');
        if (file.description !== undefined && typeof file.description !== 'string')
          return invalid('description must be a string');
        const path = resolve(cwd, file.path);
        const stat = await lstat(path).catch(() => undefined);
        if (!stat)
          return gateError(
            'FsError',
            'FS_NOT_FOUND',
            'Cannot present ' + file.path + ': file not found. Check the path, create the file if needed, and retry.'
          );
        if (!stat.isFile())
          return gateError('FsError', 'FS_NOT_REGULAR_FILE', 'Cannot present ' + file.path + ': not a regular file');
        const target = await realpath(path).catch(() => undefined);
        const after = target && (await readStat(target).catch(() => undefined));
        if (!target || !after)
          return gateError(
            'FsError',
            'FS_NOT_FOUND',
            'Cannot present ' + file.path + ': file not found. Check the path, create the file if needed, and retry.'
          );
        if (!after.isFile() || stat.dev !== after.dev || stat.ino !== after.ino)
          return gateError('FsError', 'FS_NOT_REGULAR_FILE', 'Cannot present ' + file.path + ': not a regular file');
        presented.push({ path: target, description: file.description });
      }
      signal.throwIfAborted();
      return {
        text: presented.map((file) => 'Presented ' + file.path).join('\n'),
        [toolDetails]: { meta: { presented } },
      };
    },
  };
}
