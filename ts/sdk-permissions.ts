import { realpathSync, statSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { relative } from 'node:path';
import { Failure } from './errors.js';
import { validDirectory } from './sdk-directory.js';
import { object, type Fields } from './sdk-timeline.js';
import { toolDetails, type ToolResult } from './tools.js';

export type SandboxMode = 'read-only' | 'workspace-write' | 'danger-full-access';
export type ApprovalPolicy = 'ask' | 'never';
type PermissionSpec = { sandbox: SandboxMode; approval: ApprovalPolicy };
export type PermissionState = Partial<PermissionSpec> & { preset?: string };
export type SDKPermissionConfig = {
  mode?: SandboxMode;
  additionalRoots?: readonly string[];
  defaultPreset?: string;
  presets?: ReadonlyMap<string, PermissionSpec>;
};

const isSandboxMode = (value: unknown): value is SandboxMode =>
  value === 'read-only' || value === 'workspace-write' || value === 'danger-full-access';
const isApprovalPolicy = (value: unknown): value is ApprovalPolicy => value === 'ask' || value === 'never';
const invalid = () => new Failure('invalid_config');

export function patchSandbox(config: SDKPermissionConfig, fields: Fields): void {
  const mode = Object.hasOwn(fields, 'mode') ? fields.mode : 'read-only';
  const roots = Object.hasOwn(fields, 'additionalWritableRoots') ? fields.additionalWritableRoots : [];
  if (!isSandboxMode(mode) || !Array.isArray(roots) || !roots.every(validDirectory)
    || (Object.hasOwn(fields, 'workspaceRoot') && !validDirectory(fields.workspaceRoot))
    || Object.keys(fields).some(key => !['mode', 'additionalWritableRoots', 'workspaceRoot'].includes(key))) throw invalid();
  config.mode = mode;
  config.additionalRoots = roots;
}

export function insertPresets(config: SDKPermissionConfig, fields: Fields): void {
  const { defaultPreset } = fields;
  if ((Object.hasOwn(fields, 'defaultPreset') && (typeof defaultPreset !== 'string' || !defaultPreset))
    || Object.keys(fields).some(key => key !== 'defaultPreset' && key !== 'presets')) throw invalid();
  const presets = new Map<string, PermissionSpec>();
  if (Object.hasOwn(fields, 'presets')) {
    if (!object(fields.presets)) throw invalid();
    for (const [key, spec] of Object.entries(fields.presets)) {
      if (!key || key === 'auto' || key === 'custom' || !object(spec)
        || !isSandboxMode(spec.sandbox) || !isApprovalPolicy(spec.approval)
        || Object.entries(spec).some(([name, value]) =>
          name !== 'sandbox' && name !== 'approval' && (typeof value !== 'string' || (name !== 'name' && name !== 'description')))) {
        throw invalid();
      }
      presets.set(key, { sandbox: spec.sandbox, approval: spec.approval });
    }
  } else {
    presets.set('workspace-write', { sandbox: 'workspace-write', approval: 'ask' });
    presets.set('danger-full-access', { sandbox: 'danger-full-access', approval: 'never' });
  }
  config.presets = presets;
  if (typeof defaultPreset === 'string') config.defaultPreset = defaultPreset;
}

export function currentPreset(config: SDKPermissionConfig, state: PermissionState) {
  const matches = (spec?: PermissionSpec) => spec?.sandbox === state.sandbox && spec?.approval === state.approval;
  if (state.preset && matches(config.presets?.get(state.preset))) return state.preset;
  for (const [name, spec] of config.presets ?? []) {
    if (matches(spec)) return name;
  }
}

export function approvalNoticeName(policy: ApprovalPolicy): string {
  return policy === 'never' ? 'never ask the user for approval' : 'ask the user for approval';
}

export function completePresetConfig(config: SDKPermissionConfig, policy: ApprovalPolicy): void {
  const match = currentPreset(config, { sandbox: config.mode ?? 'danger-full-access', approval: policy });
  config.defaultPreset ??= match;
  if (!config.defaultPreset || !config.presets?.has(config.defaultPreset)) throw invalid();
}

export function resolvePreset(config: SDKPermissionConfig, name: string): void {
  if (!config.presets) throw new Failure('session/resume permissionMode requires the permission-presets service');
  if (!config.presets.has(name)) {
    throw new Failure(`permission: unknown preset "${name}" (known: ${[...config.presets.keys()].join(', ')})`);
  }
}

type PermissionEvent = { type: string; data: Fields };

// Snapshot before the first await in child creation. Per-call decisions
// and custom preset names are never inherited as open-ended grants.
export function delegationSettings(config: SDKPermissionConfig, state: PermissionState,
  policy?: ApprovalPolicy): PermissionEvent[] {
  const facts: PermissionEvent[] = [];
  if (state.sandbox) facts.push({ type: 'sandbox/mode', data: { mode: state.sandbox, source: 'delegation' } });
  if (policy) facts.push({ type: 'approval/policy', data: { policy: 'never', source: 'delegation' } });
  const preset = currentPreset(config, state);
  if (preset === 'danger-full-access') facts.push({ type: 'permission/preset', data: { preset } });
  return facts;
}

export function foldPermission(state: PermissionState, { type, data }: PermissionEvent, child = false): void {
  const delegated = child && data.source === 'delegation' && Object.keys(data).length === 2 &&
    (type === 'sandbox/mode' || type === 'approval/policy' && data.policy === 'never');
  if (Object.keys(data).length === 1 || delegated) {
    if (type === 'permission/preset' && typeof data.preset === 'string' && data.preset) {
      state.preset = data.preset;
      return;
    }
    if (type === 'sandbox/mode' && isSandboxMode(data.mode)) {
      state.sandbox = data.mode;
      return;
    }
    if (type === 'approval/policy' && isApprovalPolicy(data.policy)) {
      state.approval = data.policy;
      return;
    }
  }
  throw new Failure('session_corrupt');
}

export function initializePermissions(config: SDKPermissionConfig, policy: ApprovalPolicy, state: PermissionState,
  materialized: boolean, override?: string): PermissionEvent[] {
  if (!config.presets) return [];
  const changes: PermissionEvent[] = [];
  const record = (type: string, data: Fields) => {
    const event = { type, data };
    foldPermission(state, event);
    changes.push(event);
  };
  const sandbox = config.mode ?? 'danger-full-access';
  const effective = () => ({ sandbox: state.sandbox ?? sandbox, approval: state.approval ?? policy, preset: state.preset });
  const selected = override ?? (materialized ? undefined : config.defaultPreset);
  if (selected) {
    const spec = config.presets.get(selected)!;
    const current = effective();
    if (!materialized || selected !== currentPreset(config, current)) record('permission/preset', { preset: selected });
    if (!materialized || spec.sandbox !== current.sandbox) record('sandbox/mode', { mode: spec.sandbox });
    if (!materialized || spec.approval !== current.approval) record('approval/policy', { policy: spec.approval });
  }
  const matching = currentPreset(config, effective());
  if (!state.preset && matching) record('permission/preset', { preset: matching });
  if (!state.sandbox) record('sandbox/mode', { mode: sandbox });
  if (!state.approval) record('approval/policy', { policy });
  return changes;
}

export class SDKSandboxError extends Error {
  constructor(readonly code: string, public override readonly name: string, message: string) { super(message); }

  result(): ToolResult {
    return { text: 'Error: ' + this.message, code: this.code, [toolDetails]: { errorName: this.name, omitErrorReason: true } };
  }
}

function sandboxUnavailable(mode: SandboxMode): SDKSandboxError {
  return new SDKSandboxError('SANDBOX_UNAVAILABLE', 'SandboxUnavailableError',
    `sandbox mode "${mode}" is requested but no sandbox backend is usable on this host; refusing to run the command unconfined. `
    + 'Install bubblewrap or run a Landlock-enforcing kernel (Linux), ensure sandbox-exec is usable (macOS), '
    + 'or ensure the ACL restricted-token runner can start (Windows) — otherwise switch the consumer to danger-full-access.');
}

export function sandboxCommand(cwd: string, mode: SandboxMode, extra: readonly string[], shell: string, args: readonly string[]):
  [string, ...string[]] {
  if (mode === 'danger-full-access') return [shell, ...args];
  if (process.platform !== 'darwin') throw sandboxUnavailable(mode);
  const forms = ['(version 1)', '(allow default)', '(deny file-write*)', '(allow file-write* (literal "/dev/null"))'];
  if (mode === 'workspace-write') {
    const roots = new Set([cwd]);
    for (const path of extra) {
      let physical: string;
      let detail: string;
      try {
        physical = realpathSync.native(path);
        detail = !statSync(physical).isDirectory() ? 'expected an existing directory'
          : relative(path, physical) !== ''
            ? `use the physical directory path ${JSON.stringify(physical)}; symlinked grants are not supported` : '';
      } catch {
        throw new SDKSandboxError('SANDBOX_INVALID_ROOT', 'SandboxInvalidRootError',
          `Invalid additional writable directory ${JSON.stringify(path)}: expected an existing physical directory`);
      }
      if (detail) throw new SDKSandboxError('SANDBOX_INVALID_ROOT', 'SandboxInvalidRootError',
        `Invalid additional writable directory ${JSON.stringify(path)}: ${detail}`);
      roots.add(physical);
    }
    for (const path of ['/tmp', tmpdir()]) {
      try {
        const physical = realpathSync.native(path);
        if (statSync(physical).isDirectory()) roots.add(physical);
      } catch { /* A missing temp root contributes no grant. */ }
    }
    const quoted = [...roots].map(path => '(subpath "' + path.replaceAll('\\', '\\\\').replaceAll('"', '\\"') + '")');
    forms.push('(allow file-write* ' + quoted.join(' ') + ')');
  }
  return ['/usr/bin/sandbox-exec', '-p', forms.join(' '), '--', shell, ...args];
}
