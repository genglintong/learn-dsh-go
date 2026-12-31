// Orchestration only. The host pulls an immutable JSON request when agent()
// needs a new child. A script cannot see the control object or a host callback.
(() => {
  const AsyncBody = Object.getPrototypeOf(async () => {}).constructor;
  const define = (name, value) =>
    Object.defineProperty(globalThis, name, { value, configurable: false, writable: false });
  const stringify = JSON.stringify,
    parse = JSON.parse;
  for (const name of [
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
      define(name, undefined);
    } catch {
      if (globalThis[name] !== undefined) throw Error('unexpected host binding');
    }
  }
  for (const fn of [function () {}, async function () {}, function* () {}, async function* () {}]) {
    Object.defineProperty(Object.getPrototypeOf(fn), 'constructor', {
      value: undefined,
      writable: false,
      configurable: false,
    });
  }
  const faults = new WeakMap(),
    awaiting = new Map();
  const fault = (code, message) => {
    const e = new Error(message);
    e.name = 'WorkflowError';
    faults.set(e, code);
    return e;
  };
  const invalid = (m) => fault('INVALID_ARGUMENT', m);
  const describe = (e) => {
    try {
      return String(e);
    } catch {
      return 'unknown error';
    }
  };

  // Copy inside the guest so no live object, getter or prototype crosses over.
  function plain(v, path, active = new Set()) {
    if (
      v === null ||
      typeof v === 'boolean' ||
      typeof v === 'string' ||
      (typeof v === 'number' && Number.isFinite(v))
    )
      return v;
    if (typeof v !== 'object') throw Error(path + ' is not plain JSON data');
    if (active.has(v)) throw Error(path + ' has a circular reference');
    if (Object.getOwnPropertySymbols(v).length) throw Error(path + ' has symbol properties');
    active.add(v);
    try {
      if (Array.isArray(v)) {
        if (v.length !== Object.keys(v).length) throw Error(path + ' must be dense');
        const a = [];
        for (let i = 0; i < v.length; i++) {
          if (!Object.hasOwn(v, i)) throw Error(path + ' must be dense');
          a.push(plain(v[i], path + '[' + i + ']', active));
        }
        return a;
      }
      const proto = Object.getPrototypeOf(v);
      if (proto !== null && proto !== Object.prototype) throw Error(path + ' has an exotic prototype');
      const dst = Object.create(null);
      for (const k of Object.keys(v)) dst[k] = plain(v[k], path + '.' + k, active);
      return dst;
    } finally {
      active.delete(v);
    }
  }
  const hooks = new Set(['label', 'phase', 'schema', 'provider', 'model']);
  function settings(v) {
    if (v === undefined) return Object.create(null);
    let copy;
    try {
      copy = plain(v, 'agent() options');
    } catch (e) {
      throw invalid(describe(e));
    }
    if (!copy || Array.isArray(copy) || typeof copy !== 'object')
      throw invalid('agent() options must be an object');
    for (const k of Object.keys(copy)) {
      if (!hooks.has(k)) {
        const how = ['agentType', 'isolation', 'effort'].includes(k)
          ? 'deferred and not supported by this engine'
          : 'not recognized';
        throw fault(
          'UNSUPPORTED_OPTION',
          'agent() option "' + k + '" is ' + how + ' (supported: label, phase, schema, provider, model)'
        );
      }
      if (k !== 'schema' && typeof copy[k] !== 'string')
        throw invalid('agent() option "' + k + '" must be a string');
    }
    if (Object.hasOwn(copy, 'schema') && (!copy.schema || copy.schema.type !== 'object'))
      throw fault('UNSUPPORTED_SCHEMA', 'agent() schema must be object-rooted');
    return copy;
  }
  let script,
    limits,
    current,
    final,
    count = 0;
  const requests = [],
    progress = [];
  async function ask(prompt, opts) {
    if (typeof prompt !== 'string' || !prompt.length) throw invalid('agent() requires a non-empty prompt string');
    const options = settings(opts);
    const seq = ++count;
    const title = prompt.split('\n', 1)[0];
    const label = options.label ?? (title.length > 48 ? title.slice(0, 47) + '…' : title);
    return new Promise((resolve, reject) => {
      awaiting.set(seq, { resolve, reject });
      requests.push({
        seq,
        prompt,
        label,
        phase: options.phase ?? current,
        provider: options.provider,
        model: options.model,
        schema: options.schema,
      });
    });
  }
  function checkItems(items, name) {
    if (!Array.isArray(items)) throw invalid(name + ' requires an array');
    if (items.length > limits.items)
      throw fault(
        'ITEM_CAP',
        name + ' received ' + items.length + ' items — over the per-call cap (' + limits.items + ')'
      );
  }
  async function item(work) {
    try {
      return await work();
    } catch (e) {
      if (faults.has(e)) throw e;
      return null;
    }
  }
  async function parallel(tasks) {
    checkItems(tasks, 'parallel()');
    tasks.forEach((fn, i) => {
      if (typeof fn !== 'function') throw invalid('parallel() item ' + i + ' is not a function');
    });
    return Promise.all(tasks.map((fn) => item(fn)));
  }
  async function pipeline(items, ...steps) {
    checkItems(items, 'pipeline()');
    if (!steps.length) throw invalid('pipeline() requires at least one stage function');
    steps.forEach((step, i) => {
      if (typeof step !== 'function') throw invalid('pipeline() stage ' + i + ' is not a function');
    });
    return Promise.all(
      items.map((original, i) =>
        item(async () => {
          let acc = original;
          for (const step of steps) acc = await step(acc, original, i);
          return acc;
        })
      )
    );
  }
  const contain =
    (fn) =>
    (...args) => {
      const pending = fn(...args);
      pending.catch(() => {});
      return pending;
    };
  define('agent', contain(ask));
  define('pipeline', contain(pipeline));
  define('parallel', contain(parallel));
  define('phase', (title) => {
    if (typeof title !== 'string' || !title.length) throw invalid('phase() requires a non-empty title string');
    current = title;
    progress.push({ phase: true, text: title });
  });
  define('log', (text) => {
    if (typeof text !== 'string') throw invalid('log() requires a message string');
    progress.push({ text });
  });

  return {
    prepare(raw) {
      const config = parse(raw);
      limits = config;
      define('args', config.args);
      script = new AsyncBody(config.script);
    },
    start() {
      const failure = (e) => {
        final = { code: faults.get(e) ?? 'RUN_FAILED', error: describe(e) };
      };
      script().then((v) => {
        try {
          const value = v === undefined ? null : plain(v, 'workflow result');
          final = { rendered: stringify(value, null, 2) };
        } catch (e) {
          failure(
            fault('RESULT_UNSERIALIZABLE', "the workflow's return value is not plain JSON data — " + describe(e))
          );
        }
      }, failure);
    },
    reply(raw) {
      const r = parse(raw);
      const pair = awaiting.get(r.seq);
      awaiting.delete(r.seq);
      if (r.code) pair.reject(fault(r.code, r.error));
      else pair.resolve(r.value);
    },
    take() {
      return stringify({ count, final, requests: requests.splice(0), progress: progress.splice(0) });
    },
  };
})();
