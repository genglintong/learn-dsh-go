import { parentPort } from 'node:worker_threads';
import { getQuickJS } from 'quickjs-emscripten';
import { orchestration } from './workflow-guest.js';

// Exactly one workflow per worker, with a synchronous work budget enforced
// by the parent. Waiting for another child does not keep a CPU timer running.
const parent = parentPort!;
const engine = await getQuickJS();
const runtime = engine.newRuntime();
runtime.setMemoryLimit(64 << 20);
runtime.setMaxStackSize(512 << 10);
const ctx = runtime.newContext();
const transfer = ctx.unwrapResult(ctx.evalCode(orchestration, 'workflow.js'));
function move(input: unknown) {
  const data = ctx.newString(JSON.stringify(input));
  try {
    return ctx.unwrapResult(ctx.callFunction(transfer, ctx.undefined, data));
  } finally {
    data.dispose();
  }
}
parent.on('message', (msg) => {
  try {
    move(msg).dispose();
    ctx.unwrapResult(runtime.executePendingJobs());
    const packet = move(nullRequest);
    try {
      const bytes = ctx.getString(packet);
      if (Buffer.byteLength(bytes) > 64 << 20) throw Error('workload exceeds the message budget');
      parent.postMessage(JSON.parse(bytes));
    } finally {
      packet.dispose();
    }
  } catch {
    parent.postMessage({ error: 'workflow environment unavailable' });
  }
});
const nullRequest = {};
parent.postMessage({ ready: true });
