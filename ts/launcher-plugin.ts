import { mkdir } from 'node:fs/promises';
import { join, resolve } from 'node:path';
import { Failure } from './errors.js';
import { writerLock } from './pid-lock.js';
import type { Launch } from './launcher-args.js';
import { ensurePluginProfile, lockProfile, profilePath } from './launcher-profile.js';
import { readProfileCompatibility, setProfileVersionExemption } from './plugin-compatibility.js';

export const pluginUsage = `Usage: dsh plugin --profile <name> <command> [args...]

  version-exemptions
  allow-version <package@version> --dsh-version <exact> --accept-risk
  revoke-version <package@version> --dsh-version <exact>

Other commands run local pnpm in this profile. Use trusted packages only.
`;
type VersionRequest =
  | { action: 'version-exemptions' }
  | { action: 'allow-version' | 'revoke-version'; key: string; runtime: string; risk: boolean };
const invalid = () => new Failure('invalid version exemption');

function parseVersion([action, ...args]: string[]): VersionRequest | undefined {
  if (action === 'version-exemptions') {
    if (args.length) throw invalid();
    return { action };
  }
  if (action !== 'allow-version' && action !== 'revoke-version') return;
  let key: string | undefined,
    runtime: string | undefined,
    risk = false;
  for (let i = 0; i < args.length; i++) {
    const word = args[i];
    if (word === '--accept-risk' && action === 'allow-version' && !risk) risk = true;
    else if (word === '--dsh-version' && runtime === undefined) runtime = args[++i];
    else if (word.startsWith('--dsh-version=') && runtime === undefined)
      runtime = word.slice('--dsh-version='.length);
    else if (!word.startsWith('-') && key === undefined) key = word;
    else throw invalid();
  }
  if (!key || !runtime) throw invalid();
  return { action, key, runtime, risk };
}

function readRules(dir: string) {
  const state = readProfileCompatibility(dir);
  for (const _ of state.warnings) process.stderr.write('dsh: warning: invalid version exemption\n');
  return state.exemptions;
}

async function applyVersion(dir: string, v: VersionRequest) {
  if (v.action === 'version-exemptions') {
    process.stdout.write(JSON.stringify(readRules(dir), null, 2) + '\n');
    return 0;
  }
  const allow = v.action === 'allow-version';
  if (allow)
    process.stderr.write(
      'dsh: warning: incompatible plugins can corrupt data. Approval applies only to these exact versions.\n'
    );
  try {
    await setProfileVersionExemption(dir, v.key, v.runtime, allow, v.risk);
  } catch {
    throw invalid();
  }
  process.stdout.write(
    'dsh: ' + (allow ? 'allowed' : 'revoked') + ' ' + v.key + ' for DSH ' + v.runtime + '\n'
  );
  return 0;
}

export async function manage(home: string, req: Launch) {
  const version = parseVersion(req.args);
  const dir = profilePath(resolve(home), req.name);
  const unlock = await lockProfile(home, dir);
  try {
    await mkdir(dir, { recursive: true, mode: 0o700 });
    const release = await writerLock(
      join(dir, 'package.json.lock'),
      new AbortController().signal,
      'invalid_config'
    );
    try {
      await ensurePluginProfile(dir, req.name);
      if (version) return await applyVersion(dir, version);
      readRules(dir);
      const { runProfileCommand } = await import('./plugin-cli.js');
      return await runProfileCommand(dir, process.cwd(), req.args);
    } finally {
      await release();
    }
  } finally {
    await unlock();
  }
}
