import { object, type Fields, type SDKEventRow } from './sdk-timeline.js';
import { toolDetails, type ToolResult } from './tools.js';
import { invalidArgs } from './tool-input.js';

export type TeamConfig = { maxTasks: number; defaultEnabled: boolean; tools: boolean };
type Task = {
  id: string;
  revision: number;
  subject: string;
  description: string;
  status: 'pending' | 'in_progress' | 'completed' | 'deleted';
  blockedBy: string[];
  writeScopes: string[];
  ownerId?: string;
  ownerName?: string;
};
export type Actor = { id: string; name: string };
type Resolve = (value: string) => Actor | undefined;
type Publish = (type: string, data: Fields) => Promise<unknown>;

class BoardError extends Error {
  constructor(
    readonly code: string,
    message: string
  ) {
    super(message);
  }
}
function fail(code: string, message: string): never {
  throw new BoardError(code, message);
}
function transition(message: string): never {
  return fail('TEAM_TASK_INVALID_TRANSITION', message);
}
function text(value: string, label: string, max: number) {
  const clean = value.trim();
  if (!clean) fail('TEAM_INVALID_ARGUMENT', label + ' must be non-empty');
  if (clean.length > max) fail('TEAM_INVALID_ARGUMENT', label + ' exceeds ' + max + ' characters');
  return clean;
}
function scopes(values: string[]) {
  const result = new Set<string>();
  for (const raw of values) {
    const value = raw.replaceAll('\\', '/').replace(/^\.\//, '').replace(/\/+$/, '');
    if (/^[a-z]:/i.test(value) || value.split('/').some((part) => !part || part === '.' || part === '..'))
      fail('TEAM_INVALID_WRITE_SCOPE', 'invalid workspace-relative write scope ' + JSON.stringify(raw));
    result.add(value);
  }
  return [...result];
}
function validateGraph(tasks: Map<string, Task>) {
  for (const t of tasks.values()) {
    if (t.status === 'deleted') continue;
    const seen = new Set<string>();
    for (const id of t.blockedBy) {
      if (t.id === id) fail('TEAM_TASK_DEPENDENCY_CYCLE', 'team task "' + id + '" cannot block itself');
      if (seen.has(id)) fail('TEAM_INVALID_ARGUMENT', 'team task "' + t.id + '" repeats blocker "' + id + '"');
      seen.add(id);
      if (!tasks.has(id) || tasks.get(id)?.status === 'deleted')
        fail('TEAM_TASK_NOT_FOUND', 'blocker task "' + id + '" for "' + t.id + '" is missing or deleted');
    }
  }
  const active = new Set<string>(),
    done = new Set<string>();
  function walk(id: string) {
    if (active.has(id)) fail('TEAM_TASK_DEPENDENCY_CYCLE', 'task dependency cycle includes "' + id + '"');
    if (done.has(id)) return;
    const t = tasks.get(id)!;
    if (t.status === 'deleted') return;
    active.add(id);
    for (const dep of t.blockedBy) walk(dep);
    active.delete(id);
    done.add(id);
  }
  for (const id of tasks.keys()) walk(id);
}
const suffix = (s: string) => Number(/^task-(\d+)$/.exec(s)?.[1] ?? 0);
const nonempty = (v: unknown): v is string => typeof v === 'string' && v.length > 0;
const taskID = (v: unknown): v is string => nonempty(v) && Number.isSafeInteger(suffix(v));
function snapshot(value: unknown): value is Task {
  if (
    !object(value) ||
    !taskID(value.id) ||
    typeof value.revision !== 'number' ||
    !Number.isSafeInteger(value.revision) ||
    value.revision <= 0 ||
    typeof value.subject !== 'string' ||
    typeof value.description !== 'string' ||
    typeof value.status !== 'string' ||
    !['pending', 'in_progress', 'completed', 'deleted'].includes(value.status) ||
    !Array.isArray(value.blockedBy) ||
    !value.blockedBy.every(taskID) ||
    !Array.isArray(value.writeScopes) ||
    !value.writeScopes.every((x) => typeof x === 'string') ||
    ('ownerId' in value && !nonempty(value.ownerId)) ||
    ('ownerName' in value && (!nonempty(value.ownerName) || !nonempty(value.ownerId)))
  )
    return false;
  return Object.keys(value).every((k) =>
    [
      'id',
      'revision',
      'subject',
      'description',
      'status',
      'blockedBy',
      'writeScopes',
      'ownerId',
      'ownerName',
    ].includes(k)
  );
}

type Args = {
  subject?: string;
  description?: string;
  blocked_by?: string[];
  write_scopes?: string[];
  task_id?: string;
  action?: string;
  expected_revision?: number;
  owner?: string;
  unowned?: boolean;
  ready?: boolean;
  status?: string;
  cursor?: number;
  limit?: number;
};

// Keep insertion order stable across edits and tombstones. All operations
// below are serialized by the root, never by an individual member.
export class TeamBoard {
  private selected?: boolean;
  private failure?: string;
  private tasks = new Map<string, Task>();
  private next = 1;
  private constructor(
    private readonly id: string,
    private readonly config: TeamConfig
  ) {}
  get enabled() {
    return this.selected === true;
  }
  static async open(id: string, config: TeamConfig, rows: SDKEventRow[], resume: boolean, write: Publish) {
    const board = new TeamBoard(id, config);
    let start = 0;
    for (const [i, row] of rows.entries())
      if (row.event.type === 'session/end-seed' && row.event.data.inherited === true) start = i + 1;
    for (const { event } of rows.slice(start)) {
      if (event.type === 'team/mode') {
        if (typeof event.data.enabled !== 'boolean' || Object.keys(event.data).length !== 1)
          board.failure ??= 'persisted Agent Teams team/mode payload is invalid';
        else board.selected = event.data.enabled;
      }
      if (event.type === 'team/task' && !board.failure) {
        try {
          board.restore(event.data);
        } catch (e) {
          board.failure = e instanceof Error ? e.message : 'invalid task board';
        }
      }
    }
    if (!resume && board.selected === undefined && config.defaultEnabled) {
      await write('team/mode', { enabled: true });
      board.selected = true;
    }
    return board;
  }
  private restore(data: Fields) {
    const invalid = 'persisted Agent Teams team/task payload is invalid';
    if (
      !nonempty(data.teamId) ||
      typeof data.version !== 'number' ||
      !Number.isSafeInteger(data.version) ||
      data.version < 0
    )
      throw new Error(invalid);
    if (data.teamId !== this.id) return;
    if (data.version !== 2) throw new Error('unsupported Agent Teams event version ' + data.version);
    const task = data.task;
    if (Object.keys(data).length !== 3 || !snapshot(task)) throw new Error(invalid);
    const prior = this.tasks.get(task.id);
    if (task.revision !== (prior?.revision ?? 0) + 1)
      throw new Error(
        'team task "' + task.id + '" ' + (prior ? 'revision is not contiguous' : 'must begin at revision 1')
      );
    this.accept(this.candidate(task), task);
  }
  private candidate(t: Task) {
    const tasks = new Map(this.tasks);
    tasks.set(t.id, t);
    validateGraph(tasks);
    return tasks;
  }
  private accept(tasks: Map<string, Task>, t: Task) {
    this.tasks = tasks;
    this.selected ??= true;
    this.next = Math.max(this.next, Math.min(Number.MAX_SAFE_INTEGER, suffix(t.id) + 1));
  }
  private get(id: string) {
    return this.tasks.get(id) ?? fail('TEAM_TASK_NOT_FOUND', 'team task "' + id + '" not found');
  }
  private ready(t: Task) {
    return t.blockedBy.every((id) => this.tasks.get(id)?.status === 'completed');
  }
  private view(t: Task) {
    const warnings: string[] = [];
    if (t.status === 'pending' || t.status === 'in_progress')
      for (const other of this.tasks.values()) {
        if (t.id === other.id || other.status !== 'in_progress') continue;
        if (
          t.writeScopes.some((a) =>
            other.writeScopes.some((b) => a === b || a.startsWith(b + '/') || b.startsWith(a + '/'))
          )
        )
          warnings.push('write scopes overlap with ' + other.id);
      }
    return {
      id: t.id,
      revision: t.revision,
      subject: t.subject,
      description: t.description,
      status: t.status,
      blockedBy: t.blockedBy,
      writeScopes: t.writeScopes,
      ready: t.status === 'pending' && this.ready(t),
      writeScopeWarnings: warnings,
      ...(t.ownerId ? { owner: t.ownerName ?? t.ownerId } : {}),
    };
  }
  private list(args: Args, resolve: Resolve) {
    const { cursor = 0, limit = 50, status, unowned, ready, owner } = args;
    if (!Number.isSafeInteger(cursor) || cursor < 0)
      fail('INVALID_ARGS', 'cursor must be a non-negative safe integer');
    if (!Number.isSafeInteger(limit) || limit < 1 || limit > 100)
      fail('INVALID_ARGS', 'limit must be an integer from 1 through 100');
    if (owner !== undefined && unowned !== undefined)
      fail('INVALID_ARGS', 'owner and unowned filters cannot be combined');
    const id = owner === undefined ? undefined : (resolve(owner)?.id ?? owner);
    const filtered = [...this.tasks.values()].filter(
      (t) =>
        t.status !== 'deleted' &&
        (status === undefined || status === t.status) &&
        (id === undefined || id === t.ownerId) &&
        (unowned === undefined || unowned === (t.ownerId === undefined)) &&
        (ready === undefined || ready === (t.status === 'pending' && this.ready(t)))
    );
    const end = cursor + limit;
    return {
      tasks: filtered.slice(cursor, end).map((t) => this.view(t)),
      ...(end < filtered.length ? { nextCursor: end } : {}),
    };
  }
  private deps(ids: string[], self?: string) {
    const seen = new Set<string>();
    for (const id of ids) {
      if (id === self) fail('TEAM_TASK_DEPENDENCY_CYCLE', 'a team task cannot block itself');
      if (seen.has(id)) fail('TEAM_INVALID_ARGUMENT', 'duplicate blocker "' + id + '"');
      const task = this.tasks.get(id);
      if (!task || task.status === 'deleted') fail('TEAM_TASK_NOT_FOUND', 'blocker task "' + id + '" not found');
      seen.add(id);
    }
    return [...seen];
  }
  private create(args: Args): Task {
    if ([...this.tasks.values()].filter((t) => t.status !== 'deleted').length >= this.config.maxTasks)
      fail('TEAM_TASK_LIMIT', 'Team task limit ' + this.config.maxTasks + ' reached');
    const id = 'task-' + this.next;
    if (this.tasks.has(id)) fail('TEAM_TASK_LIMIT', 'Team task id space exhausted');
    return {
      id,
      revision: 1,
      subject: text(args.subject!, 'subject', 200),
      description: text(args.description!, 'description', 16384),
      status: 'pending',
      blockedBy: this.deps(args.blocked_by ?? []),
      writeScopes: scopes(args.write_scopes ?? []),
    };
  }
  private update(actor: Actor, args: Args, resolve: Resolve): Task {
    const t = this.get(args.task_id!),
      label = 'team task "' + t.id + '"';
    if (t.revision !== args.expected_revision)
      fail(
        'TEAM_TASK_STALE_REVISION',
        'stale ' + label + ' revision ' + args.expected_revision + '; current revision is ' + t.revision
      );
    if (t.status === 'deleted') fail('TEAM_TASK_DELETED', label + ' is deleted');
    const lead = actor.id === this.id;
    if (!lead && actor.id !== t.ownerId && args.action !== 'claim' && args.action !== 'reassign')
      fail('TEAM_TASK_UNAUTHORIZED', 'task mutation requires its owner or Team Lead');
    const next = { ...t, revision: t.revision + 1 };
    const assign = (member?: Actor) => {
      delete next.ownerId;
      delete next.ownerName;
      next.status = member ? 'in_progress' : 'pending';
      if (member) {
        next.ownerId = member.id;
        if (member.id !== member.name) next.ownerName = member.name;
      }
    };
    switch (args.action) {
      case 'claim':
        if (t.ownerId && t.ownerId !== actor.id)
          fail('TEAM_TASK_ALREADY_CLAIMED', label + ' is owned by another member');
        if (t.status !== 'pending')
          fail('TEAM_TASK_BLOCKED', label + ' is ' + t.status + '; claim requires pending');
        if (!this.ready(t))
          fail('TEAM_TASK_BLOCKED', label + ' has unfinished dependencies; complete them before claiming');
        assign(actor);
        break;
      case 'release':
        if (t.status !== 'in_progress') transition('only an in-progress task can be released');
        assign();
        break;
      case 'edit':
        if (args.subject === undefined && args.description === undefined && args.write_scopes === undefined)
          fail('TEAM_INVALID_ARGUMENT', 'task edit requires subject, description, or write_scopes');
        if (args.subject !== undefined) next.subject = text(args.subject, 'subject', 200);
        if (args.description !== undefined) next.description = text(args.description, 'description', 16384);
        if (args.write_scopes !== undefined) next.writeScopes = scopes(args.write_scopes);
        break;
      case 'set_dependencies':
        if (args.blocked_by === undefined) fail('TEAM_INVALID_ARGUMENT', 'set_dependencies requires blocked_by');
        next.blockedBy = this.deps(args.blocked_by, t.id);
        break;
      case 'complete':
        if (t.status !== 'in_progress') transition('only an in-progress task can complete');
        next.status = 'completed';
        break;
      case 'reopen':
        if (t.status !== 'completed') transition('only a completed task can reopen');
        assign();
        break;
      case 'reassign': {
        if (!lead) fail('TEAM_LEAD_REQUIRED', 'only the Team Lead can reassign tasks');
        if (t.status !== 'pending' && t.status !== 'in_progress')
          transition('only a pending or in-progress task can be reassigned');
        if (args.owner === undefined) {
          assign();
          break;
        }
        if (!this.ready(t)) fail('TEAM_TASK_BLOCKED', label + ' is blocked');
        const who = resolve(args.owner);
        if (!who)
          fail(
            'TEAM_MEMBER_NOT_FOUND',
            'agent "' + args.owner + '" is not a continuable descendant of this task board\'s root'
          );
        assign(who);
        break;
      }
      case 'delete': {
        const other = [...this.tasks.values()].find(
          (d) => d.status !== 'deleted' && d.id !== t.id && d.blockedBy.includes(t.id)
        );
        if (other) fail('TEAM_TASK_HAS_DEPENDENTS', label + ' still blocks "' + other.id + '"');
        next.status = 'deleted';
        break;
      }
      default:
        fail('TEAM_INVALID_ARGUMENT', 'unsupported task action ' + String(args.action));
    }
    return next;
  }
  async run(
    actor: Actor,
    op: string,
    args: Args,
    resolve: Resolve,
    signal: AbortSignal,
    write: Publish
  ): Promise<ToolResult> {
    if (signal.aborted) return { code: 'ABORTED', text: 'Error: tool call aborted' };
    try {
      if (this.failure) fail('TEAM_STATE_CORRUPT', this.failure);
      if (!this.enabled) fail('TEAM_DISABLED', 'enable Agent Teams for this Session before using the task board');
      if (op === 'team_task_get') return { text: JSON.stringify(this.view(this.get(args.task_id!))) };
      if (op === 'team_task_list') return { text: JSON.stringify(this.list(args, resolve)) };
      const task = op === 'team_task_create' ? this.create(args) : this.update(actor, args, resolve);
      const next = this.candidate(task);
      try {
        await write('team/task', { version: 2, teamId: this.id, task });
      } catch {
        fail(
          'TEAM_TASK_PERSISTENCE_UNCONFIRMED',
          'task "' + task.id + '" revision ' + task.revision + ' could not be saved; read the task before retrying'
        );
      }
      this.accept(next, task);
      return { text: JSON.stringify(this.view(task)) };
    } catch (e) {
      if (!(e instanceof BoardError)) throw e;
      if (e.code === 'INVALID_ARGS') return invalidArgs(e.message);
      return { code: e.code, text: 'Error: ' + e.message, [toolDetails]: { errorName: 'TeamError' } };
    }
  }
}
