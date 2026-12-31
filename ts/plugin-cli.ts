import { accessSync, constants, realpathSync, statSync } from 'node:fs';
import { delimiter, extname, isAbsolute, join, resolve } from 'node:path';
import { publish } from './atomic-write.js';
import { shippedBundles } from './launcher-profile.js';
import { config } from './profile-document.js';
import { ProfileFiles, errorCode, installationRoots } from './plugin-inventory.js';
import { assertBundlePlatform } from './plugin-compatibility.js';
import { normalizeRegistry, parseInstallSpec, type Registry } from './plugin-spec.js';
import { PackageVerifier, type Profile } from './plugin-package-verify.js';
import type { Receipt } from './plugin-package-runner.js';

// Host-only lookup. Never take a command string from an SDK or model.
function cliOptions() {
  for (const path of (process.env.PATH ?? '').split(delimiter)) {
    if (!isAbsolute(path)) continue;
    const cmd = join(path, process.platform === 'win32' ? 'pnpm.exe' : 'pnpm');
    try {
      accessSync(cmd, constants.X_OK);
      if (!statSync(cmd).isFile()) continue;
      const resolved = realpathSync(cmd);
      if (['.cjs', '.mjs', '.js'].includes(extname(resolved)))
        return { command: process.execPath, args: [resolved] };
      return { command: cmd };
    } catch {
      continue;
    }
  }
}
function anchorPathSpec(word: string, cwd: string) {
  const match = /^(file:|link:)?(\.{1,2}(?:[/\\].*)?)$/u.exec(word);
  return match ? (match[1] ?? '') + resolve(cwd, match[2]) : word;
}
function namedSpecs(args: string[]) {
  const words = args.filter((a) => !a.startsWith('-'));
  return ['add', 'install', 'i'].includes(words[0]) ? words.slice(1) : [];
}
async function preflightCLI(manager: PackageVerifier, argv: string[]) {
  let registry: Registry = null;
  const offline = argv.some((a) => ['--offline', '--offline=true', '--config.offline=true'].includes(a));
  for (const arg of argv)
    if (arg.startsWith('--registry=')) registry = normalizeRegistry(arg.slice('--registry='.length));
  for (const word of namedSpecs(argv)) {
    try {
      const spec = parseInstallSpec(word);
      if (offline && spec.kind === 'registry') continue;
      await manager.preflight(spec, registry, manager.lifetime.signal);
    } catch (e) {
      if (errorCode(e) === 'incompatible-version') {
        process.stderr.write('dsh: incompatible version, nothing was installed\n');
        throw e;
      }
    }
  }
}

function reconcileSelection(
  before: Profile,
  after: Profile,
  inspect: (name: string, added: boolean) => boolean
) {
  const old = new Set(Object.keys(before.dependencies)),
    deps = new Set(Object.keys(after.dependencies));
  const next = after.selected.filter(
    (name) => (!old.has(name) && !deps.has(name)) || (deps.has(name) && inspect(name, false))
  );
  const plain: string[] = [];
  for (const name of deps) {
    if (old.has(name)) continue;
    if (!inspect(name, true)) plain.push(name);
    else if (!next.includes(name)) next.push(name);
  }
  return { next, plain };
}

async function activateCLI(store: ProfileFiles, before: Profile, after: Profile) {
  const { next, plain } = reconcileSelection(before, after, (name, added) => {
    if (shippedBundles.has(name)) return true;
    const item = store.resolve(name);
    if (item.definition.patch === undefined) return false;
    if (added) {
      assertBundlePlatform(item.definition.platforms, process.platform);
      store.patches(item);
    }
    return true;
  });
  for (const name of plain)
    process.stderr.write('dsh: warning: ' + name + ' installed as a plain dependency\n');
  if (next.length === after.selected.length && next.every((name, i) => name === after.selected[i])) return;
  const dsh = config(after.raw.dsh);
  after.raw.dsh = { ...dsh, profile: { ...config(dsh.profile), bundles: next } };
  await publish(store.file('package.json'), JSON.stringify(after.raw, null, 2) + '\n');
}

async function forwardCLI(manager: PackageVerifier, cwd: string, args: string[]) {
  manager.checkPrevious();
  const before = manager.store.profile(),
    backup = manager.backup(),
    files = manager.direct(before);
  const argv = args.map((word) => anchorPathSpec(word, cwd));
  await preflightCLI(manager, argv);
  const { result } = await manager.run(argv, true, undefined, (part, stream) => process[stream].write(part));
  if (result.exitCode === 127) process.stderr.write('dsh: pnpm could not start\n');
  if (result.kind || result.timedOut || result.exitCode !== 0) return Math.max(1, result.exitCode);
  let after: Profile;
  try {
    after = manager.store.profile();
    manager.verify(files, after);
  } catch {
    const receipt: Receipt = {};
    await manager.repair(backup, receipt);
    process.stderr.write(
      receipt.repair === 'restored'
        ? 'dsh: installation rejected, profile files and packages restored\n'
        : 'dsh: installation rejected, repair incomplete. Check the manifest and reinstall.\n'
    );
    return 1;
  }
  try {
    await activateCLI(manager.store, before, after);
  } catch {
    process.stderr.write('dsh: activation failed, dependencies retained and bundle selection unchanged\n');
    return 1;
  }
  return 0;
}

// The launcher holds both the replacement lock and the package.json lock.
export async function runProfileCommand(dir: string, cwd: string, args: string[]) {
  const packageManager = cliOptions();
  if (!packageManager) {
    process.stderr.write('dsh: pnpm was not found on PATH\n');
    return 127;
  }
  const anchor = process.env.DSH_LESSON_INSTALL_ANCHOR;
  installationRoots(anchor);
  const manager = new PackageVerifier(new ProfileFiles({ dir, anchor }), () => undefined, {
    packageManager,
    localRoot: cwd,
  });
  try {
    return await forwardCLI(manager, cwd, args);
  } catch {
    process.stderr.write('dsh: plugin command failed\n');
    return 1;
  } finally {
    manager.lifetime.abort();
  }
}
