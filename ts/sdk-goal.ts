import { randomUUID } from 'node:crypto';
import type { UserMessage } from './sdk-recover.js';
import { object, type Fields } from './sdk-timeline.js';
import { Failure } from './errors.js';
import { definition, toolAborted, toolDetails, type Tool, type ToolResult } from './tools.js';

export type SDKGoalConfig = { maxRounds: number; blockedAfter: number; query?: boolean; driver?: boolean; tools?: boolean };
export type GoalSource = { kind: 'goal'; goalId: string; revision: number; round: number };

export function goalGuidance(blockedAfter: number): string {
  return 'create_goal may infer goal intent from a direct human request in any language. '
    + 'After session resume or fork, an active goal is disarmed: when '
    + 'a human asks to continue or resume in any wording or language, use update_goal action '
    + 'resume to rearm it. Mark complete only when the objective is actually achieved. Mark '
    + 'blocked only after the same blocking condition persists for at least ' + blockedAfter + ' '
    + 'consecutive goal rounds, and report that concrete condition in blocked_reason; difficulty, uncertainty, '
    + 'or useful remaining work is not blocked.';
}
type Phase = 'active' | 'paused' | 'blocked' | 'complete';
type Ref = { id: string; revision: number };
type BlockReason = { code: string; message: string };
type Goal = Ref & { objective: string; phase: Phase; maxGoalRounds: number; blockedReason?: BlockReason };
type Commit = (data: Fields) => Promise<unknown>;
type Outcome = { kind: 'success' | 'error'; text: string };
type GoalQuery = { commandId: string; goalId?: string; inputId?: string; turnReason: string; response: string;
  outcome?: 'completed' | 'aborted' | 'error'; stopped?: boolean };
const usage = 'Usage: /goal [<objective>|clear|edit <objective>|pause|resume]';
const invalid = 'The goal command is not valid for the current state. Run /goal to view available commands.';
export const goalAttachmentError = 'Attachments only accompany a goal objective: /goal <objective> or /goal edit <objective>.';
const positive = (value: unknown): value is number => typeof value === 'number' && Number.isSafeInteger(value) && value > 0;
const nonnegative = (value: unknown): value is number => value === 0 || positive(value);
const corrupt = (): never => { throw new Failure('session_corrupt'); };

export function goalAction(args: string): { action: string; text: string } {
  const text = args.trim(), control = text.toLowerCase();
  if (!text) return { action: 'show', text: '' };
  if (['clear', 'pause', 'resume'].includes(control)) return { action: control, text: '' };
  if (control === 'edit') return { action: 'invalid-edit', text: '' };
  if (/^edit(?=\s)/iu.test(text)) return { action: 'edit', text: text.slice(4).trim() };
  return { action: 'create', text };
}

export const validGoalSource = (source: Fields): source is GoalSource => source.kind === 'goal'
  && Object.keys(source).length === 4 && typeof source.goalId === 'string' && !!source.goalId
  && positive(source.revision) && positive(source.round);

export class SDKGoal {
  goal?: Goal;
  rounds = 0;
  private createdAt = 0;
  private updatedAt = 0;
  private readonly seen = new Set<string>();
  armed = false;
  private queries: GoalQuery[] = [];
  readonly deferred = new Map<string, UserMessage>();

  fold(data: Fields, armed = false): void {
    const { operation, goal, roundsStarted, createdAt, updatedAt, cleared, clearedAt } = data;
    const current = this.goal;
    if (data.kind !== 'goal/change' || data.version !== 1) return corrupt();
    if (operation === 'clear') {
      if (!current || !object(cleared) || cleared.id !== current.id || cleared.revision !== current.revision+1
        || !nonnegative(clearedAt) || clearedAt < this.updatedAt || goal !== undefined) return corrupt();
      this.setOutcome(current.id, 'aborted');
      this.goal = undefined;
      this.rounds = 0;
      this.armed = false;
      return;
    }
    if (!object(goal) || typeof goal.id !== 'string' || !goal.id || !positive(goal.revision)
      || typeof goal.objective !== 'string' || !goal.objective || goal.objective.trim() !== goal.objective
      || !positive(goal.maxGoalRounds) || !nonnegative(roundsStarted) || !nonnegative(createdAt) || !nonnegative(updatedAt)
      || updatedAt < createdAt || (goal.phase === 'blocked') !== object(goal.blockedReason)
      || cleared !== undefined || clearedAt !== undefined) return corrupt();
    const next = goal as Goal;
    if (operation === 'create') {
      if (next.revision !== 1 || next.phase !== 'active' || roundsStarted !== 0 || this.seen.has(next.id)
        || current && current.phase !== 'complete') return corrupt();
      this.seen.add(next.id);
    } else {
      if (!current || next.id !== current.id || next.revision !== current.revision + 1 || roundsStarted !== this.rounds
        || createdAt !== this.createdAt || updatedAt < this.updatedAt
        || operation !== 'edit' && (next.objective !== current.objective || next.maxGoalRounds !== current.maxGoalRounds)) return corrupt();
      const phase = current.phase;
      const valid = operation === 'edit' && next.phase === phase && phase !== 'complete'
        || operation === 'pause' && phase === 'active' && next.phase === 'paused'
        || operation === 'resume' && phase !== 'complete' && next.phase === 'active' && roundsStarted < next.maxGoalRounds
        || operation === 'complete' && phase !== 'complete' && next.phase === 'complete'
        || operation === 'block' && phase === 'active' && next.phase === 'blocked';
      if (!valid) return corrupt();
    }
    this.goal = next;
    this.rounds = roundsStarted;
    this.createdAt = createdAt;
    this.updatedAt = updatedAt;
    this.armed = armed;
    if (next.phase === 'paused') this.setOutcome(next.id, 'aborted');
    if (next.phase === 'complete') this.setOutcome(next.id, 'completed');
    if (next.phase === 'blocked') this.setOutcome(next.id, 'error');
  }

  watch(commandId: string, followsGoal: boolean, inputId?: string): void {
    const goalId = followsGoal ? this.goal?.id : undefined;
    if (followsGoal ? !goalId : !inputId) return corrupt();
    this.queries.push({ commandId, goalId, inputId, turnReason: 'completed', response: '' });
  }

  private setOutcome(id: string, outcome: GoalQuery['outcome']): void {
    for (const query of this.queries) if (query.goalId === id) query.outcome ??= outcome;
  }

  endTurn(settledInput: string | undefined, reason: string, response: string | undefined, disarm: boolean): void {
    if (settledInput) this.settleInput(settledInput);
    for (const query of this.queries) {
      query.turnReason = reason;
      if (response !== undefined) query.response = response;
      if (disarm && this.armed && this.goal?.phase === 'active' && query.goalId === this.goal.id) query.stopped = true;
    }
    if (disarm) this.armed = false;
  }

  settleInput(inputId: string): void {
    for (const query of this.queries) if (query.inputId === inputId) query.inputId = undefined;
  }

  completedQueries() {
    const settled = [];
    const pending: GoalQuery[] = [];
    for (const query of this.queries) {
      const { commandId, goalId, inputId, outcome, turnReason, response, stopped } = query;
      if (inputId) pending.push(query);
      else if (!goalId || outcome) settled.push({ commandId, finishReason: !goalId || outcome === 'completed' ? turnReason : outcome,
        finalResponse: response });
      else if (stopped) settled.push({ commandId, finishReason: 'error',
        finalResponse: response || 'Goal execution stopped before reaching a terminal state.' });
      else pending.push(query);
    }
    this.queries = pending;
    return settled;
  }

  accepts(source: GoalSource): boolean {
    const goal = this.goal;
    return !!goal && goal.phase === 'active' && goal.id === source.goalId && goal.revision === source.revision
      && source.round === this.rounds + 1 && this.rounds < goal.maxGoalRounds;
  }

  private async commit(event: Commit, change: Fields, armed: boolean): Promise<void> {
    const data = { kind: 'goal/change', version: 1, ...change };
    await event(data);
    this.fold(data, armed);
  }

  private async create(event: Commit, objective: string, maxGoalRounds: number) {
    const now = Date.now();
    const goal: Goal = { id: 'goal-' + randomUUID(), revision: 1, objective, phase: 'active', maxGoalRounds };
    await this.commit(event, { operation: 'create', goal, roundsStarted: 0, createdAt: now, updatedAt: now }, true);
  }

  private change(event: Commit, operation: string, goal: Goal, armed: boolean) {
    const next = { ...goal, revision: goal.revision + 1 };
    return this.commit(event, { operation, goal: next, roundsStarted: this.rounds, createdAt: this.createdAt,
      updatedAt: Math.max(Date.now(), this.updatedAt) }, armed);
  }

  private render(title: string): string {
    const goal = this.goal!;
    const command = goal.phase === 'complete' ? '/goal <objective>, /goal clear'
      : this.armed ? '/goal edit <objective>, /goal pause, /goal clear' : '/goal edit <objective>, /goal resume, /goal clear';
    return [title, `Status: ${goal.phase}`, ...(goal.blockedReason ? [`Blocker: ${goal.blockedReason.code}: ${goal.blockedReason.message}`] : []),
      `Objective: ${goal.objective}`, `Rounds: ${this.rounds}/${goal.maxGoalRounds}`,
      `Activation: ${this.armed ? 'armed' : 'disarmed'}`, '', `Commands: ${command}`].join('\n');
  }

  async command(args: string, config: SDKGoalConfig, event: Commit): Promise<{ outcome: Outcome; drive?: boolean; cancel?: boolean }> {
    let { action, text } = goalAction(args);
    const goal = this.goal;
    const outcome = (kind: Outcome['kind'], text: string) => ({ outcome: { kind, text } });
    if (action === 'show') return outcome('success', goal ? this.render('Goal') : 'No goal is currently set.\n' + usage);
    if (action === 'invalid-edit') return outcome('error', 'Goal editing requires a replacement objective.\n' + usage);
    if (action === 'clear' && !goal) return outcome('success', 'No goal to clear.');
    if (action !== 'create' && !goal) return outcome('error', `No goal is currently set; /goal ${action} requires one. ${usage}`);
    if (action === 'create' && goal && goal.phase !== 'complete') {
      return outcome('error', `A goal is already ${goal.phase}. Use /goal edit <objective> to change it or /goal clear before replacing it.`);
    }
    if (action === 'edit' && goal?.phase === 'complete') action = 'create';
    if (action === 'create') {
      await this.create(event, text, config.maxRounds);
      return { ...outcome('success', this.render('Goal created')), drive: true };
    }
    if (!goal) return corrupt();
    if (action === 'pause' && goal.phase !== 'active'
      || action === 'resume' && (goal.phase === 'complete' || this.armed || this.rounds >= goal.maxGoalRounds)) return outcome('error', invalid);
    if (action === 'clear') {
      await this.commit(event, { operation: 'clear', cleared: { id: goal.id, revision: goal.revision + 1 },
        clearedAt: Math.max(Date.now(), this.updatedAt) }, false);
      return outcome('success', 'Goal cleared.');
    }
    if (action === 'edit') {
      await this.change(event, 'edit', { ...goal, objective: text }, this.armed);
      return outcome('success', this.render('Goal updated'));
    }
    const pause = action === 'pause';
    await this.change(event, action, { ...goal, phase: pause ? 'paused' : 'active', blockedReason: undefined }, !pause);
    return { ...outcome('success', this.render(pause ? 'Goal paused' : 'Goal resumed')), drive: !pause, cancel: pause };
  }

  async prepareRound(id: () => string, event: Commit): Promise<UserMessage | undefined> {
    const goal = this.goal;
    if (!this.armed || !goal) return;
    if (this.rounds >= goal.maxGoalRounds) {
      await this.change(event, 'block', { ...goal, phase: 'blocked',
        blockedReason: { code: 'round-limit', message: `Goal reached its configured limit of ${goal.maxGoalRounds} rounds.` } }, false);
      return;
    }
    const round = this.rounds + 1;
    const text = `<goal_round>\nObjective: ${JSON.stringify(goal.objective)}\nRound: ${round}/${goal.maxGoalRounds}\n\n`
      + 'Continue working toward the objective in this same session. Treat the current workspace, tool results, and durable session state as authoritative; inspect them instead of assuming earlier narration is still current. Make concrete progress and verify the result. Before claiming completion, gather evidence that the whole objective is achieved, read the current goal, and mark it complete. If work remains, leave the goal active for the next round. Follow the configured goal-tool policy before reporting a blocker.\n</goal_round>';
    return { id: id(), role: 'user', content: [{ type: 'text', text }], source: { kind: 'goal', goalId: goal.id, revision: goal.revision, round } };
  }

  private value(): ToolResult {
    const goal = this.goal;
    if (!goal) return { text: '{"goal":null}' };
    const { id, revision, objective, phase, maxGoalRounds, blockedReason } = goal;
    return { text: JSON.stringify({ goal: { id, revision, objective, phase, roundsStarted: this.rounds, maxGoalRounds,
      ...(blockedReason ? { blockedReason } : {}) }, activation: this.armed ? 'armed' : 'disarmed' }) };
  }

  tools(config: SDKGoalConfig, source: UserMessage['source'] | undefined, event: Commit, id: () => string,
    serialize: (run: () => Promise<ToolResult>) => Promise<ToolResult>): Tool[] {
    const text = (description: string) => ({ type: 'string', description });
    const number = (description: string) => ({ type: 'number', description });
    const tool = (name: string, description: string, props: Fields, required?: string[]): Tool => {
      const schema = definition(name, description, props, required);
      delete schema.function.parameters.additionalProperties;
      return { definition: schema, run: () => undefined,
        runContext: (args, signal, callId) => serialize(() => signal.aborted ? Promise.resolve(toolAborted)
          : this.invoke(name, args, callId, source, config, event, id)) };
    };
    return [
      tool('get_goal', 'Read the current session goal, including the id and revision that update_goal requires.', {}),
      tool('create_goal', 'Create a persisted goal that keeps this session working across automatic continuation rounds. Use it when the direct human request is a long-running objective, even if the user did not say "goal"; not for single-turn work.',
        { objective: text('The concrete completion objective inferred from the direct human request.'),
          max_goal_rounds: number('Optional positive safe-integer limit on automatic continuation rounds.') }, ['objective']),
      tool('update_goal', 'Update the current goal.', {
        goal_id: text('Exact id returned by get_goal.'), revision: number('Exact positive revision returned by get_goal.'),
        action: { type: 'string', enum: ['edit', 'pause', 'resume', 'complete', 'blocked'],
          description: 'edit, pause, and resume require a direct top-level human request. complete and blocked are also allowed during an automatic continuation of this goal; blocked is rejected before the configured minimum round count.' },
        objective: text('Replacement objective; valid only with action edit.'), max_goal_rounds: number('Replacement cap; valid only with action edit.'),
        blocked_reason: text('Required only with action blocked: the concrete condition that persisted across rounds and blocks progress.'),
      }, ['goal_id', 'revision', 'action']),
    ];
  }

  private async invoke(name: string, args: Fields, callId: string, source: UserMessage['source'] | undefined,
    config: SDKGoalConfig, event: Commit, id: () => string): Promise<ToolResult> {
    if (name === 'get_goal') return this.value();
    const failure = (errorName: string, code: string, message: string): ToolResult =>
      ({ text: 'Error: ' + message, code, [toolDetails]: { errorName, omitErrorReason: true } });
    const harness = (code: string, message: string) => failure('HarnessError', code, message);
    const domain = (code: string, message: string) => failure('GoalError', code, message);
    const bad = (message: string) => failure('ToolArgsError', 'INVALID_ARGS', 'invalid arguments: ' + message);
    const noHuman = () => harness('GOAL_TOOL_AUTHORITY_REQUIRED', 'this goal operation requires a direct human turn on a top-level agent');
    const goal = this.goal, direct = source?.kind === 'user';
    const objective = typeof args.objective === 'string' ? args.objective.trim() : '';
    const cap = args.max_goal_rounds;
    if (name === 'create_goal') {
      if (!Object.hasOwn(args, 'objective')) return bad('missing required property "objective"');
      if (!direct) return noHuman();
      if (goal && goal.phase !== 'complete') return domain('GOAL_ALREADY_EXISTS', `goal "${goal.id}" already exists with phase "${goal.phase}"`);
      if (!objective) return domain('GOAL_INVALID_OBJECTIVE', 'goal objective must be non-empty');
      if (Object.hasOwn(args, 'max_goal_rounds') && !positive(cap)) return domain('GOAL_INVALID_MAX_ROUNDS', 'maxGoalRounds must be a positive safe integer');
      await this.create(event, objective, positive(cap) ? cap : config.maxRounds);
      return this.value();
    }
    for (const field of ['goal_id', 'revision', 'action']) {
      if (!Object.hasOwn(args, field)) return bad(`missing required property "${field}"`);
    }
    const { goal_id: goalId, revision, action } = args;
    if (typeof goalId !== 'string' || !goalId || goalId.trim() !== goalId || !positive(revision)) {
      return harness('GOAL_TOOL_INVALID_UPDATE', 'goal_id must be non-empty and revision must be a positive safe integer');
    }
    if (action !== 'edit' && action !== 'pause' && action !== 'resume' && action !== 'complete' && action !== 'blocked') {
      return bad('"action" must be one of the allowed values');
    }
    const terminalAction = action === 'complete' || action === 'blocked';
    const auto = goal && source?.kind === 'goal' && source.goalId === goal.id && source.revision === goal.revision
      && source.round === this.rounds;
    if (!direct) {
      if (!terminalAction) return noHuman();
      if (!auto) return harness('GOAL_TOOL_AUTHORITY_REQUIRED', 'complete and blocked require a direct human turn or the current goal round');
    }
    const reason = typeof args.blocked_reason === 'string' ? args.blocked_reason.trim() : '';
    if (action === 'blocked') {
      if (!reason) return harness('GOAL_TOOL_INVALID_UPDATE', 'blocked_reason is required with action blocked');
      if (auto && this.rounds < config.blockedAfter) return harness('GOAL_TOOL_BLOCK_THRESHOLD',
        `blocked requires at least ${config.blockedAfter} consecutive goal rounds; current round is ${this.rounds}`
      );
    }
    if (!goal) return domain('GOAL_NOT_FOUND', 'no current goal');
    if (goal.id !== goalId || goal.revision !== revision) {
      return domain('GOAL_STALE_REVISION', `stale goal ref "${goalId}" revision ${revision}; current is "${goal.id}" revision ${goal.revision}`);
    }
    const next = { ...goal };
    let armed = this.armed, operation: string = action;
    switch (action) {
      case 'edit':
        if (goal.phase === 'complete') return domain('GOAL_INVALID_TRANSITION', invalid);
        if (objective) next.objective = objective;
        if (cap !== undefined && cap !== 0 && !positive(cap)) return domain('GOAL_INVALID_MAX_ROUNDS', 'maxGoalRounds must be a positive safe integer');
        if (positive(cap)) next.maxGoalRounds = cap;
        if (!objective && !positive(cap)) return domain('GOAL_INVALID_EDIT', 'goal edit requires objective and/or maxGoalRounds');
        break;
      case 'pause':
        if (goal.phase !== 'active') return domain('GOAL_INVALID_TRANSITION', invalid);
        next.phase = 'paused';
        armed = false;
        break;
      case 'resume':
        if (goal.phase === 'paused') return harness('GOAL_TOOL_RESUME_PAUSED', 'the model cannot resume a paused goal; the user must resume it');
        if (goal.phase === 'complete' || this.armed || this.rounds >= goal.maxGoalRounds) return domain('GOAL_INVALID_TRANSITION', invalid);
        next.phase = 'active';
        delete next.blockedReason;
        armed = true;
        break;
      case 'complete':
        if (goal.phase === 'complete') return domain('GOAL_INVALID_TRANSITION', invalid);
        next.phase = 'complete';
        delete next.blockedReason;
        armed = false;
        break;
      case 'blocked':
        if (goal.phase !== 'active') return domain('GOAL_INVALID_TRANSITION', invalid);
        next.phase = 'blocked';
        next.blockedReason = { code: 'model-reported', message: reason };
        operation = 'block';
        armed = false;
        break;
    }
    // Undefined entries may be serialized away, but the live fold sees them too.
    if (next.blockedReason === undefined) delete next.blockedReason;
    await this.change(event, operation, next, armed);
    if (auto && terminalAction) this.deferred.set(callId,
      { id: id(), role: 'user', content: [{ type: 'text', text: wrapup(next) }],
        source: { kind: 'tool-goal', form: 'notice', summary: `${action}: ${next.objective}` } });
    return this.value();
  }
}

function wrapup(goal: Goal): string {
  const grounding = 'Report only what earlier rounds and tool results in this session actually establish; when a detail is not in the session, say so instead of inventing it. ';
  const ending = "Address the user directly. Do not call any more tools in this run; further work waits for the user's next instruction.\n";
  const heading = `Objective: ${JSON.stringify(goal.objective)}\n`;
  return goal.blockedReason
    ? `<goal_blocked>\n${heading}Blocked: ${JSON.stringify(goal.blockedReason.message)}\n`
      + 'The goal is marked blocked and this autonomous run is ending. Write the closing message to the user now: state what has been completed so far, describe the concrete blocking condition and what you tried, and say exactly what you need from the user to continue. '
      + grounding + ending + '</goal_blocked>'
    : `<goal_complete>\n${heading}`
      + 'The goal is marked complete and this autonomous run is ending. Write the closing message to the user now: state the outcome, summarize what was done and how it was verified, and point to the concrete results (files, commits, or other artifacts). '
      + grounding + 'Note anything the user should review or do next. ' + ending + '</goal_complete>';
}
