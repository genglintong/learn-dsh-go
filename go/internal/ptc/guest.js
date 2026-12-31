// Runs entirely in QuickJS. No Go object or callback crosses this boundary.
// The host pulls JSON requests and decides which registered tools may run.
(() => {
  'use strict';
  const parse = JSON.parse,
    encode = JSON.stringify;
  const displays = new WeakMap(),
    images = new WeakMap(),
    state = new Map();
  let active;
  const define = (k, value) =>
    Object.defineProperty(globalThis, k, { value, writable: false, configurable: false });
  for (const k of [
    'std',
    'os',
    'bjson',
    'scriptArgs',
    'loadScript',
    'setTimeout',
    'clearTimeout',
    'print',
    'eval',
    'Function',
    'require',
    'process',
    'module',
  ]) {
    try {
      define(k, undefined);
    } catch {
      if (globalThis[k] !== undefined) throw Error('unexpected host binding');
    }
  }
  for (const fn of [function () {}, async function () {}, function* () {}, async function* () {}]) {
    Object.defineProperty(Object.getPrototypeOf(fn), 'constructor', {
      value: undefined,
      configurable: false,
      writable: false,
    });
  }
  class ToolCallError extends Error {
    constructor(toolName, message) {
      super(message);
      this.name = 'ToolCallError';
      this.toolName = toolName;
    }
  }
  class Image {
    constructor(ref) {
      Object.assign(this, ref);
      Object.freeze(this);
    }
  }
  define('ToolCallError', ToolCallError);
  define('Image', Image);

  function show(v, depth, stack) {
    if (typeof v === 'string')
      return depth
        ? "'" +
            v
              .replace(/\\/g, '\\\\')
              .replace(/'/g, "\\'")
              .replace(/\n/g, '\\n')
              .replace(/\r/g, '\\r')
              .replace(/\t/g, '\\t') +
            "'"
        : v;
    if (typeof v === 'bigint') return String(v) + 'n';
    if (typeof v === 'function') return '[Function' + (v.name ? ': ' + v.name : ' (anonymous)') + ']';
    if (v === null || typeof v !== 'object') return Object.is(v, -0) ? '-0' : String(v);
    if (displays.has(v)) return displays.get(v);
    if (stack.has(v)) return '[Circular]';
    if (depth > 4) return Array.isArray(v) ? '[Array]' : '[Object]';
    stack.add(v);
    const arr = Array.isArray(v),
      fields = [];
    const keys = Object.keys(v);
    for (const k of keys.slice(0, 100)) {
      const desc = Object.getOwnPropertyDescriptor(v, k);
      const name = arr ? '' : (/^[a-zA-Z_$][\w$]*$/.test(k) ? k : show(k, 1, stack)) + ': ';
      fields.push(name + (desc.get ? '[Getter]' : show(desc.value, depth + 1, stack)));
    }
    if (keys.length > 100) fields.push('... ' + (keys.length - 100) + ' more items');
    stack.delete(v);
    const inner = fields.length ? ' ' + fields.join(', ') + ' ' : '';
    return arr ? '[' + inner + ']' : '{' + inner + '}';
  }
  function inspect(...values) {
    const job = active;
    if (!job || job.done || job.truncated) return;
    let line = '';
    function text(s) {
      if (!s || job.truncated) return;
      if (job.size + s.length > job.limit) {
        s = s.slice(0, job.limit - job.size);
        job.truncated = true;
      }
      job.size += s.length;
      if (s) job.output.push({ text: s });
    }
    for (const v of values) {
      if (images.has(v)) {
        if (line) text(line + '\n');
        line = '';
        job.output.push({ image: images.get(v) });
      } else line += (line ? ' ' : '') + show(v, 0, new Set());
    }
    if (line || !values.length) text(line + '\n');
  }
  define('inspect', inspect);
  define('console', Object.freeze({ log: inspect, info: inspect, warn: inspect, error: inspect, debug: inspect }));

  function snapshot(v, depth, parents) {
    if (
      (typeof v === 'number' && Number.isFinite(v) && !Object.is(v, -0)) ||
      v === null ||
      typeof v === 'string' ||
      typeof v === 'boolean'
    )
      return v;
    if (typeof v !== 'object' || parents.has(v) || depth > 128) throw Error('unsupported argument');
    const arr = Array.isArray(v);
    if (!arr && Object.getPrototypeOf(v) !== Object.prototype && Object.getPrototypeOf(v) !== null)
      throw Error('not plain data');
    const next = arr ? [] : Object.create(null);
    parents.add(v);
    const keys = Object.keys(v);
    if ((arr && keys.length !== v.length) || Object.getOwnPropertySymbols(v).length)
      throw Error('incomplete value');
    for (const key of keys) {
      const d = Object.getOwnPropertyDescriptor(v, key);
      if (!d || !('value' in d)) throw Error('accessor');
      next[key] = snapshot(d.value, depth + 1, parents);
    }
    parents.delete(v);
    return next;
  }
  function bind(name) {
    return async (args) => {
      const job = active;
      if (!job || job.done) throw new ToolCallError(name, 'program is over');
      if (job.pending.size >= job.cap) throw new ToolCallError(name, 'too many pending calls');
      let value;
      try {
        value = snapshot(args, 0, new Set());
      } catch {
        throw new ToolCallError(name, 'binding arguments must be lossless JSON');
      }
      return new Promise((resolve, reject) => {
        const id = ++job.next;
        job.pending.set(id, { name, resolve, reject });
        job.queue.push({ id, name, args: value });
      });
    };
  }
  Object.defineProperty(globalThis, 'tools', {
    get() {
      return active?.tools;
    },
    configurable: false,
  });
  function finish(job, err) {
    job.done = true;
    if (err !== undefined) job.error = err;
    for (const [key, read] of job.bindings) {
      try {
        state.set(key, read());
      } catch {} // still in the temporal dead zone
    }
    job.bindings.clear();
  }
  return Object.freeze({
    start(fn, payload) {
      const { names, keys, limit, cap } = parse(payload);
      const tools = Object.create(null);
      for (const name of names) tools[name] = bind(name);
      const job = (active = {
        queue: [],
        pending: new Map(),
        bindings: new Map(),
        next: 0,
        done: false,
        size: 0,
        limit,
        cap,
        output: [],
        tools: Object.freeze(tools),
      });
      const copy = keys.map((k) => state.get(k));
      fn(
        (key, fn) => {
          if (typeof key === 'string' && typeof fn === 'function') job.bindings.set(key, fn);
        },
        ...copy
      ).then(
        () => finish(job),
        (err) => finish(job, String(err) || 'exception')
      );
    },
    poll() {
      const { done, error, queue, output, truncated } = active;
      const data = encode({ done, error, queue, output, truncated, keys: done ? [...state.keys()] : undefined });
      active.queue = [];
      active.output = [];
      return data;
    },
    settle(payload) {
      for (const reply of parse(payload)) {
        const p = active.pending.get(reply.id);
        if (!p) continue;
        active.pending.delete(reply.id);
        if (reply.error) {
          p.reject(new ToolCallError(p.name, reply.error));
          continue;
        }
        let value = reply.value;
        if (reply.image) {
          value = new Image(value);
          images.set(value, reply.image);
        } else if (value && typeof value === 'object' && reply.display !== undefined)
          displays.set(value, reply.display);
        p.resolve(value);
      }
    },
    stop() {
      active.pending.clear();
      active.queue.length = 0;
      finish(active);
    },
    release() {
      active = undefined;
    },
  });
})();
