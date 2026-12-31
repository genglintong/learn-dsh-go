import { spawn, type ChildProcessWithoutNullStreams } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { readFile } from 'node:fs/promises';
import { Failure } from './errors.js';
import { sdkChildEnvironment } from './sdk-bash-processes.js';
import type { SDKHostRequests } from './sdk-host-questions.js';
import type { ApprovalPolicy } from './sdk-permissions.js';
import { object, type Fields } from './sdk-timeline.js';
import { toolDetails, type SDKToolGate, type SDKToolReviewer, type ToolCall, type ToolResult } from './tools.js';

type HookPoint = 'PreToolUse' | 'PostToolUse' | 'UserPromptSubmit' | 'SessionStart' | 'Stop' | 'SubagentStart' | 'SubagentStop';
type HookScope = { turn: number; sessionId: string; directory: () => Promise<string>;
  event: (type: string, data: Fields) => Promise<unknown> };
type Hook = { command: string; timeoutMs: number; matcher?: RegExp; pattern?: string };
type HookOutput = { decision: string; reason?: string; additionalContext?: string; exitCode?: number; stderr: string };
type ApprovalOutcome = 'allowed-once' | 'rejected' | 'cancelled' | 'unavailable';
export type SDKApprovalConfig = {
  policy?: 'ask' | 'never';
  bashLocal?: boolean;
  hooks?: Partial<Record<HookPoint, Hook[]>>;
  projectDir?: string;
  stderrLimit?: number;
};

export async function insertApprovalPlugin(config: SDKApprovalConfig, id: string, fields: Fields): Promise<void> {
  const invalid = () => new Failure('invalid_config');
  if (id === 'approval') {
    const policy = Object.hasOwn(fields, 'policy') ? fields.policy : 'ask';
    if (Object.keys(fields).some(key => key !== 'policy') || (policy !== 'ask' && policy !== 'never')) throw invalid();
    config.policy = policy;
    return;
  }
  if (id === 'bash-local') {
    if (Object.keys(fields).length) throw invalid();
    config.bashLocal = true;
    return;
  }
  if (id !== 'hooks-claude-code') throw invalid();
  const { configPath, pluginRoot, projectDir, defaultTimeoutMs, stderrSummaryMaxChars } = fields;
  if (typeof configPath !== 'string' || !configPath
    || Object.keys(fields).some(key => !['configPath', 'pluginRoot', 'projectDir', 'defaultTimeoutMs', 'stderrSummaryMaxChars'].includes(key))
    || (pluginRoot !== undefined && typeof pluginRoot !== 'string')
    || (projectDir !== undefined && typeof projectDir !== 'string')) throw invalid();
  for (const number of [defaultTimeoutMs, stderrSummaryMaxChars]) {
    if (number !== undefined && (typeof number !== 'number' || !Number.isInteger(number) || number < 1 || number > 0x7fffffff)) throw invalid();
  }
  config.projectDir = projectDir;
  config.stderrLimit = typeof stderrSummaryMaxChars === 'number' ? stderrSummaryMaxChars : 500;
  const timeout = typeof defaultTimeoutMs === 'number' ? Math.min(600_000, defaultTimeoutMs) : 600_000;
  try {
    const raw: unknown = JSON.parse(await readFile(configPath, 'utf8'));
    config.hooks = {
      PreToolUse: readHooks(raw, 'PreToolUse', timeout, pluginRoot, projectDir),
      PostToolUse: readHooks(raw, 'PostToolUse', timeout, pluginRoot, projectDir),
      UserPromptSubmit: readHooks(raw, 'UserPromptSubmit', timeout, pluginRoot, projectDir),
      SessionStart: readHooks(raw, 'SessionStart', timeout, pluginRoot, projectDir),
      Stop: readHooks(raw, 'Stop', timeout, pluginRoot, projectDir),
      SubagentStart: readHooks(raw, 'SubagentStart', timeout, pluginRoot, projectDir),
      SubagentStop: readHooks(raw, 'SubagentStop', timeout, pluginRoot, projectDir),
    };
  } catch {
    // The upstream bridge registers no hooks on an unreadable or malformed file.
    config.hooks = {};
  }
}

function readHooks(raw: unknown, point: HookPoint, timeout: number, pluginRoot?: string, projectDir?: string): Hook[] {
  if (!object(raw)) return [];
  const groups = (object(raw.hooks) ? raw.hooks : raw)[point];
  if (!Array.isArray(groups)) return [];
  const hooks: Hook[] = [];
  for (const group of groups) {
    if (!object(group) || !Array.isArray(group.hooks)) continue;
    const matched: Hook[] = [];
    for (const entry of group.hooks) {
      if (!object(entry) || typeof entry.command !== 'string') continue;
      const type = typeof entry.type === 'string' ? entry.type : 'command';
      if (type !== 'command') continue;
      let command = entry.command;
      if (pluginRoot !== undefined) command = command.replaceAll('${CLAUDE_PLUGIN_ROOT}', () => pluginRoot);
      if (projectDir !== undefined) command = command.replaceAll('${CLAUDE_PROJECT_DIR}', () => projectDir);
      const seconds = typeof entry.timeout === 'number' && entry.timeout > 0 ? entry.timeout : undefined;
      matched.push({ command, timeoutMs: seconds === undefined ? timeout : Math.max(1, Math.min(600_000, seconds * 1000)) });
    }
    if (matched.length && typeof group.matcher === 'string') {
      const pattern = group.matcher;
      const matcher = pattern && pattern !== '*' ? new RegExp(pattern) : undefined;
      for (const hook of matched) Object.assign(hook, { pattern, matcher });
    }
    hooks.push(...matched);
  }
  return hooks;
}

function parseHookOutput(point: HookPoint, exitCode: number | undefined, stdout: string, stderr: string): HookOutput {
  const output: HookOutput = { decision: 'pass', stderr: stderr.trim(), exitCode };
  if (exitCode === 2) return { ...output, decision: 'block', reason: output.stderr };
  if (exitCode !== 0) return output;
  let parsed: unknown;
  try { parsed = JSON.parse(stdout); } catch { return output; }
  if (!object(parsed)) return output;
  if (parsed.decision === 'approve' || parsed.decision === 'block') output.decision = parsed.decision;
  else if (parsed.continue === false) output.decision = 'stop';
  if (typeof parsed.reason === 'string') output.reason = parsed.reason;
  const specific = parsed.hookSpecificOutput;
  if (object(specific) && specific.hookEventName === point) {
    if (typeof specific.additionalContext === 'string') output.additionalContext = specific.additionalContext;
    const decision = specific.permissionDecision;
    if (decision === 'allow' || decision === 'ask' || decision === 'deny') output.decision = decision;
    if (typeof specific.permissionDecisionReason === 'string') output.reason = specific.permissionDecisionReason;
  }
  return output;
}

function runHook(point: HookPoint, hook: Hook, cwd: string, projectDir: string, payload: string, signal: AbortSignal): Promise<HookOutput> {
  if (signal.aborted) return Promise.resolve(parseHookOutput(point, undefined, '', ''));
  const env = sdkChildEnvironment();
  return new Promise(resolve => {
    const grouped = process.platform !== 'win32';
    let child: ChildProcessWithoutNullStreams;
    try {
      child = spawn('bash', ['-c', hook.command], { cwd, detached: grouped,
        env: { ...env, CLAUDE_PROJECT_DIR: projectDir, NO_COLOR: '1', TERM: 'dumb', PAGER: 'cat', GIT_PAGER: 'cat', DSH_SHELL: '1' },
        stdio: ['pipe', 'pipe', 'pipe'] });
    } catch {
      resolve(parseHookOutput(point, undefined, '', ''));
      return;
    }
    const stdout = Buffer.alloc(64_000), stderr = Buffer.alloc(64_000);
    let outputBytes = 0, errorBytes = 0;
    child.stdout.on('data', (chunk: Buffer) => { outputBytes += chunk.copy(stdout, outputBytes); });
    child.stderr.on('data', (chunk: Buffer) => { errorBytes += chunk.copy(stderr, errorBytes); });
    child.stdin.on('error', () => {});
    child.stdin.end(payload + '\n');
    let drain: ReturnType<typeof setTimeout> | undefined;
    const stop = () => {
      if (drain !== undefined) return;
      try {
        if (grouped && child.pid) process.kill(-child.pid, 'SIGKILL');
        else child.kill('SIGKILL');
      } catch { /* The process group can exit before cancellation. */ }
      drain = setTimeout(() => {
        child.stdout.destroy();
        child.stderr.destroy();
      }, 1000);
    };
    const timer = setTimeout(stop, hook.timeoutMs);
    signal.addEventListener('abort', stop, { once: true });
    child.on('error', () => {}); // The close event also settles spawn failures.
    child.on('close', code => {
      clearTimeout(timer);
      clearTimeout(drain);
      signal.removeEventListener('abort', stop);
      resolve(parseHookOutput(point, code !== null && code >= 0 ? code : undefined,
        stdout.toString('utf8', 0, outputBytes), stderr.toString('utf8', 0, errorBytes)));
    });
  });
}

export const gateError = (name: string, code: string, message: string): ToolResult =>
  ({ text: 'Error: ' + message, code, [toolDetails]: { errorName: name, omitErrorReason: true } });

export class SDKApproval {
  private handlerId = 0;
  private readonly lifecycle = new Set<Promise<void>>();

  track(task: Promise<void>) {
    this.lifecycle.add(task);
    const finish = () => this.lifecycle.delete(task);
    void task.then(finish, finish);
  }

  async drain(): Promise<void> {
    await Promise.allSettled(this.lifecycle);
  }

  constructor(private readonly config: SDKApprovalConfig, private readonly host: SDKHostRequests) {}

  enabled(point: HookPoint): boolean {
    return !!(this.config.bashLocal && this.config.hooks?.[point]?.length);
  }

  async runPoint(scope: HookScope, point: HookPoint, name: string, input: Fields, signal: AbortSignal) {
    const config = this.config;
    if (!this.enabled(point)) return;
    const { turn, sessionId, directory, event } = scope;
    const matches = (config.hooks?.[point] ?? []).filter(hook => hook.matcher?.test(name) ?? true);
    if (!matches.length || signal.aborted) return;
    const cwd = await directory();
    const payload = JSON.stringify({ session_id: sessionId, transcript_path: '', hook_event_name: point,
      cwd, ...input });
    const context: string[] = [];
    let rank = 0;
    let reasons: string[] = [];
    for (const hook of matches) {
      if (signal.aborted) return;
      const handlerId = `claude-code:${point}:${++this.handlerId}`;
      if (turn) await event('hook/invoked', { turn, point, handlerId, dialect: 'claude-code',
        ...(hook.pattern === undefined ? {} : { matcher: hook.pattern }) });
      const start = performance.now();
      const output = await runHook(point, hook, cwd, config.projectDir ?? cwd, payload, signal);
      if (output.additionalContext) context.push(output.additionalContext);
      const limit = config.stderrLimit ?? 500;
      const stderrSummary = output.stderr.length > limit ? output.stderr.slice(0, limit) + '…' : output.stderr;
      if (turn) await event('hook/result', { turn, point, handlerId, decision: output.decision, durationMs: performance.now() - start,
        ...(output.exitCode === undefined ? {} : { exitCode: output.exitCode }), ...(stderrSummary ? { stderrSummary } : {}) });
      const next = output.decision === 'deny' || output.decision === 'block' ? 2 : output.decision === 'ask' ? 1 : 0;
      if (next > 0 && next >= rank) {
        if (next > rank) reasons = [];
        rank = next;
        if (output.reason) reasons.push(output.reason);
      }
    }
    if (signal.aborted) return;
    const reason = reasons.join('\n\n');
    return { rank, reason, context };
  }

  handlers(scope: HookScope, approvalRequests: boolean, sessionPolicy: () => ApprovalPolicy | undefined):
    { beforeTool?: SDKToolGate; afterTool?: SDKToolReviewer } {
    const config = this.config;
    if (!config.bashLocal || !config.hooks) return {};
    const { event, sessionId } = scope;
    const evaluate = (point: HookPoint, call: ToolCall, args: Fields, signal: AbortSignal, response?: string) =>
      this.runPoint(scope, point, call.function.name, { tool_name: call.function.name, tool_input: args, tool_use_id: call.id,
        ...(response !== undefined ? { tool_response: response } : {}) }, signal);
    const beforeTool: SDKToolGate = async (call, args, signal) => {
      const decision = await evaluate('PreToolUse', call, args, signal);
      if (!decision) return;
      const { rank, reason } = decision;
      if (rank === 2) return gateError('HookError', 'HOOK_DENIED', reason || 'blocked by PreToolUse hook');
      if (rank === 1) return this.ask({ sessionId, toolName: call.function.name, callId: call.id, ...(reason ? { reason } : {}) },
        approvalRequests, sessionPolicy() ?? config.policy, signal, event);
    };
    const afterTool: SDKToolReviewer = async (call, response, signal) => {
      let args: unknown;
      try { args = JSON.parse(call.function.arguments || '{}'); } catch { return; }
      if (!object(args)) return;
      const decision = await evaluate('PostToolUse', call, args, signal, response);
      if (!decision) return;
      const { rank, reason, context } = decision;
      // Do not leak successful output, diffs or activation data on a block.
      if (rank !== 2) return { context };
      return { context, replacement: { text: reason || 'blocked by PostToolUse hook', code: 'HOOK_BLOCKED',
        [toolDetails]: { errorName: 'HookError', omitErrorReason: true } } };
    };
    return { ...(config.hooks.PreToolUse?.length ? { beforeTool } : {}),
      ...(config.hooks.PostToolUse?.length ? { afterTool } : {}) };
  }

  async ask(params: { sessionId: string; toolName: string; callId: string; reason?: string }, enabled: boolean, policy: ApprovalPolicy | undefined,
    signal: AbortSignal, event: (type: string, data: Fields) => Promise<unknown>): Promise<ToolResult | undefined> {
    const { sessionId, ...audit } = params;
    const tool = JSON.stringify(audit.toolName);
    if (!policy) return gateError('ApprovalError', 'APPROVAL_UNAVAILABLE', audit.reason ?? `tool ${tool} requires approval (not yet supported)`);
    const id = randomUUID();
    await event('approval/asked', { id, ...audit });
    let outcome: ApprovalOutcome = 'unavailable';
    if (signal.aborted) outcome = 'cancelled';
    else if (policy === 'never') outcome = 'rejected';
    else if (enabled) {
      try {
        const answer = await this.host.request('approval/request', { sessionId, ...audit }, signal);
        const value = object(answer) ? answer.outcome : undefined;
        if (value === 'allowed-once' || value === 'rejected' || value === 'cancelled') outcome = value;
      } catch { /* Missing or closed host leaves approval unavailable. */ }
    }
    await event('approval/decided', { id, outcome });
    if (outcome === 'allowed-once' || signal.aborted && outcome === 'cancelled') return;
    if (outcome === 'rejected') return gateError('ApprovalError', 'APPROVAL_REJECTED', `the user rejected tool ${tool}`);
    if (outcome === 'cancelled') return gateError('ApprovalError', 'APPROVAL_CANCELLED', `approval for tool ${tool} was cancelled`);
    return gateError('ApprovalError', 'APPROVAL_UNAVAILABLE', `tool ${tool} requires approval, but no approval channel is available`);
  }
}
