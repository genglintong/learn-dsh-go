import { component } from './official-component.mjs';
import { realpath, writeFile, mkdir } from 'node:fs/promises';
import { join } from 'node:path';
const [port, method] = process.argv.slice(2);
const original = port === 'Original';
const get = (name) => component(process.env.DSH_TEST_AUTH_ROOT, name);
const boot = original ? await get('dsh-app-boot') : await import('../dist/ts/plugin-profile.js');
const home = await realpath(process.cwd());
const dir = join(home, 'profile'),
  anchor = join(home, 'package.json'),
  path = join(dir, 'cordis.patch.yml');
const data = async (file, value) => {
  await mkdir(join(file, '..'), { recursive: true });
  await writeFile(file, typeof value === 'string' ? value : JSON.stringify(value));
};
const bundle = async (id, rows) => {
  const pkg = join(id === 'core' && blank ? home : dir, 'node_modules', id);
  await data(join(pkg, 'package.json'), {
    name: id,
    version: '1.0.0',
    dsh: { bundle: { patch: './cordis.patch.yml' } },
  });
  await data(join(pkg, 'cordis.patch.yml'), [{ insert: rows }]);
  // Only the original host loads this fixed no-op test module.
  await data(join(pkg, 'plugin.mjs'), 'export function apply(){}');
};
let owner,
  m,
  blank = false;
const events = [];
const progress = [];
const setup = async (opts = {}) => {
  const record = (e) => {
    progress.push(e);
    opts.notify?.(e);
  };
  blank = !!opts.blank;
  await data(anchor, { name: 'demo', dependencies: blank ? { core: '1.0.0' } : {} });
  await data(join(dir, 'package.json'), {
    name: 'dsh-profile-test',
    private: true,
    dependencies: blank ? {} : { extra: '1.0.0' },
    dsh: { profile: { bundles: blank ? ['core'] : ['core', 'extra'] } },
  });
  await data(path, '# basket\n[]\n');
  await bundle('core', [
    { id: 'manager', name: 'cordis:manager', ...(opts.config ? { config: opts.config } : {}) },
  ]);
  if (!blank) await bundle('extra', opts.hot?.local ? [] : [{ id: 'managed', name: './plugin.mjs' }]);
  await data(join(dir, 'cordis.yml'), []);
  if (opts.hot) {
    await data(
      opts.hot.local ? join(dir, 'plugin.mjs') : join(dir, 'node_modules', 'extra', 'plugin.mjs'),
      opts.hot.source
    );
    if (opts.hot.second) await data(join(dir, 'second.mjs'), opts.hot.second);
    await data(path, [
      {
        insert: [
          ...(opts.hot.local ? [{ id: 'managed', name: './plugin.mjs' }] : []),
          ...(opts.hot.second ? [{ id: 'sibling', name: './second.mjs' }] : []),
          { id: 'timer', name: 'cordis:timer' },
          { id: 'hmr', name: 'cordis:hmr', config: { root: [], ignored: [], debounce: 0 } },
        ],
      },
    ]);
  }
  if (!original) {
    m = await boot.openManager({
      dir,
      anchor,
      ownerEntryId: 'include:manager',
      report: (e) => events.push(e),
      progress: record,
      ...opts.config,
      ...opts.port,
      packageManager: opts.packageManager,
    });
    return;
  }
  const pm = await get('dsh-plugin-manager');
  const Timer = opts.hot ? (await get('cordis-plugin-timer')).default : undefined;
  const Hmr = opts.hot ? (await get('dsh-hmr')).default : undefined;
  let ready;
  const profile = {
    name: 'test',
    startedBundles: boot.loadProfileDirectory('test', dir, anchor).layers.map((l) => l.packageName),
    dir,
    patchPath: path,
    installAnchor: anchor,
    cwd: home,
    home,
    overlayPaths: [],
    packageManager: opts.packageManager,
  };
  const ctx = await boot.boot('test', join(dir, 'cordis.yml'), boot.readProfilePatches('test', profile), (c) => {
    owner = c;
    c.provide('appReady', {
      onReady: (f) => {
        if (opts.hot) ready = f;
        else f();
        return () => {};
      },
    });
    c.provide('profileContext', profile);
    c.loader.builtins.manager = pm.PluginManager;
    if (opts.hot) {
      c.loader.builtins.timer = Timer;
      c.loader.builtins.hmr = Hmr;
      c.provide('reloadTrace', opts.hot.trace);
    }
  });
  ctx.on('plugin-manager/operation', (e) => {
    events.push(e);
  });
  ctx.on('plugin-manager/install-state', record);
  ctx.on('plugin-manager/update-state', record);
  if (opts.hot) {
    await ctx.loader.await();
    ready?.();
  }
  m = ctx.pluginManager;
};

const close = async () => {
  await owner?.fiber.dispose();
  if (!original) await m?.close();
};
export { boot, owner, port, method, home, dir, path, data, setup, m, events, progress, close };
