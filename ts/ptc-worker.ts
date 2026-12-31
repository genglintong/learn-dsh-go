// Each worker owns exactly one QuickJS heap. The parent can terminate a
// CPU-bound program even if the guest never yields a microtask.
import { parentPort, workerData } from 'node:worker_threads';
import { getQuickJS, type QuickJSHandle } from 'quickjs-emscripten';
import { guest } from './ptc-guest.js';
import { compile } from './ptc-compile.js';
import type { ProgramConfig } from './ptc-config.js';

const port = parentPort!;
const config = workerData as ProgramConfig;
const engine = await getQuickJS();
const runtime = engine.newRuntime();
runtime.setMemoryLimit(Math.min(256, Math.max(8, config.maxOldGenerationSizeMb)) * (1 << 20));
runtime.setMaxStackSize(512 << 10);
const vm = runtime.newContext();
const bridge = vm.unwrapResult(vm.evalCode(guest, 'guest.js'));
let previous: string[] = [],
  allowed: string[] = [];
function apply(name: string, params: QuickJSHandle[] = []) {
  const fn = vm.getProp(bridge, name);
  try {
    return vm.unwrapResult(vm.callFunction(fn, bridge, ...params));
  } finally {
    fn.dispose();
  }
}
function run(name: string, data: unknown, fn?: QuickJSHandle) {
  const payload = vm.newString(JSON.stringify(data));
  try {
    apply(name, fn ? [fn, payload] : [payload]).dispose();
  } finally {
    payload.dispose();
  }
  vm.unwrapResult(runtime.executePendingJobs());
  const state = apply('next');
  try {
    const wire = vm.getString(state);
    if (Buffer.byteLength(wire) > config.maxMessageBytes) throw Error('control message too large');
    const frame = JSON.parse(wire);
    if (frame.finished) {
      const admissible=new Set(allowed);
      if (
        !Array.isArray(frame.keys) ||
        frame.keys.some((key: unknown) => typeof key !== 'string' || !admissible.delete(key))
      )
        throw Error('invalid state');
      previous = frame.keys;
    }
    port.postMessage(frame);
  } finally {
    state.dispose();
  }
}
port.on('message', (msg) => {
  try {
    if (msg.kind === 'stop') {
      run('stop', null);
      return;
    }
    if (msg.kind === 'replies') {
      run('accept', msg.values);
      return;
    }
    let configSource;
    try {
      configSource = compile(msg.code, config, previous);
    } catch {
      port.postMessage({
        failure: 'SyntaxError: invalid program or unsupported TypeScript syntax',
        out: [],
        requests: [],
        finished: true,
      });
      return;
    }
    const { inherit, body, names } = configSource;
    allowed = names;
    const fn = vm.unwrapResult(vm.evalCode(body, 'program.js'));
    try {
      run(
        'begin',
        { inherit, tools: msg.tools, space: config.maxOutputBytes + 1, cap: config.maxPendingCalls },
        fn
      );
    } finally {
      fn.dispose();
    }
  } catch {
    port.postMessage({ broken: true });
  }
});
