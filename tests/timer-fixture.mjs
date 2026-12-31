import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import vm from 'node:vm';

// Use identical ticks for both implementations. The shell tests keep real clocks.
function manualClock() {
  let now = 0,
    serial = 0;
  const timers = new Map();
  const add =
    (loop) =>
    (task, delay, ...args) => {
      const id = ++serial;
      timers.set(id, { id, at: now + delay, every: loop ? delay : 0, run: () => task(...args) });
      return id;
    };
  const clear = (id) => timers.delete(id);
  return {
    now: () => now,
    setTimeout: add(false),
    setInterval: add(true),
    clearTimeout: clear,
    clearInterval: clear,
    pending: () => timers.size,
    tick(delta) {
      const end = now + delta;
      for (;;) {
        const timer = [...timers.values()].sort((a, b) => a.at - b.at || a.id - b.id)[0];
        if (!timer || timer.at > end) break;
        now = timer.at;
        if (timer.every) timer.at += timer.every;
        else timers.delete(timer.id);
        timer.run();
      }
      now = end;
    },
  };
}

// Exercise the pinned TimerService with the two scope operations it uses.
// This checks timer behavior, not the loader or its plugin lifecycle.
async function reference(root, clock) {
  const { default: ts } = await import('typescript');
  const source = execFileSync(
    'git',
    ['-C', root, 'show', '841f76d3c51966375ebed9b25512ebce4ac02079:vendor/timer/src/index.ts'],
    { encoding: 'utf8' }
  );
  const effects = new Set();
  const ctx = {
    mixin() {},
    effect(start) {
      const end = start();
      const stop = () => {
        if (effects.delete(stop)) end();
      };
      effects.add(stop);
      return stop;
    },
  };
  const sandbox = {
    ...clock,
    Date: { now: clock.now },
    Promise,
    exports: {},
    require: (id) => {
      assert.equal(id, '@deepseek-ai/cordis');
      return {
        Service: class {
          constructor(ctx) {
            this.ctx = ctx;
          }
        },
      };
    },
  };
  const compiled = ts.transpileModule(source, {
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022 },
  });
  vm.runInNewContext(compiled.outputText, sandbox, { timeout: 2000 });
  const timers = new sandbox.exports.TimerService(ctx);
  return {
    timers,
    dispose: () => {
      for (const end of [...effects]) end();
    },
  };
}

export async function registerTimerContracts(test, root) {
  const title = 'chapter 10 SDK timers ' + (root ? 'Original ' : 'TypeScript ');
  const setup = async () => {
    const clock = manualClock();
    if (root) return { ...(await reference(root, clock)), clock };
    const { TimerScope } = await import('../dist/ts/timer.js');
    const timers = new TimerScope(clock);
    return { clock, timers, dispose: () => timers.dispose() };
  };
  test(title + 'stops callbacks and rejects a pending wait when the scope ends', async () => {
    const { clock, timers, dispose } = await setup();
    const seen = [];
    const stop = timers.interval(() => seen.push(clock.now()), 5);
    const drop = timers.timeout(() => seen.push('lost'), 7);
    timers.timeout(() => seen.push('once'), 6);
    drop();
    drop();
    const pass = timers.timeout(8);
    clock.tick(11);
    await pass;
    stop();
    assert.deepEqual(seen, [5, 'once', 10]);
    const waiting = assert.rejects(timers.timeout(12), /Context has been disposed/);
    timers.setInterval(() => seen.push('late'), 2);
    timers.setTimeout(() => seen.push('late'), 1);
    dispose();
    dispose();
    clock.tick(100);
    await waiting;
    assert.equal(clock.pending(), 0);
    assert.equal(seen.length, 3);
  });
  test(title + 'drops idle ticks and releases one queued reader per interval', async () => {
    const { clock, timers, dispose } = await setup();
    const it = timers.interval(10);
    clock.tick(32);
    const trace = [];
    const next = (n) => it.next().then((item) => trace.push([n, item.done, clock.now()]));
    const a = next(1),
      b = next(2);
    clock.tick(7);
    await Promise.resolve();
    assert.deepEqual(trace, []);
    clock.tick(1);
    await a;
    assert.deepEqual(trace, [[1, false, 40]]);
    clock.tick(10);
    await b;
    assert.deepEqual(trace.at(-1), [2, false, 50]);
    const last = it.next();
    await it.return('finished');
    assert.equal((await last).value, 'finished');
    assert.equal((await it.next()).done, true);
    const canceled = timers.interval(2);
    const pending = assert.rejects(canceled.next(), /Context has been disposed/);
    dispose();
    await pending;
    await assert.rejects(canceled.next(), /Context has been disposed/);
    assert.equal(clock.pending(), 0);
  });
  test(title + 'uses the latest value for debounce and trailing throttle', async () => {
    const { clock, timers, dispose } = await setup();
    const seen = [];
    const make = (name) => (x) => seen.push([name, x, clock.now()]);
    const d = timers.debounce(make('debounce'), 10);
    const t = timers.throttle(make('both'), 10);
    const h = timers.throttle(make('first'), 10, true);
    for (const m of ['A', 'B', 'C']) {
      d(m);
      t(m);
      h(m);
      clock.tick(3);
    }
    assert.deepEqual(seen, [
      ['both', 'A', 0],
      ['first', 'A', 0],
    ]);
    clock.tick(7);
    assert.deepEqual(seen.slice(2), [
      ['both', 'C', 10],
      ['debounce', 'C', 16],
    ]);
    d('D');
    t('D');
    d.dispose();
    d('E');
    dispose();
    clock.tick(100);
    assert.equal(seen.length, 4);
    assert.equal(clock.pending(), 0);
  });
}
