import { isDeepStrictEqual } from 'node:util';
import type { SDKHistoryInput } from './app.js';
import { assistantReplay, type AssistantReplay, type ReplayIndex } from './assistant-replay.js';
import { promptText, readSDKUserContent, readUserContent, type SDKContentBlock, type UserContentBlock } from './attachments.js';
import { TaskSnapshot, validTaskSource, type TaskSource } from './sdk-todo.js';
import { validRepeatSource, type RepeatSource } from './sdk-repetition.js';
import { packagePattern } from './plugin-spec.js';
import { isSkill, type SkillSource } from './sdk-skills.js';

import { isInstruction, type InstructionSource } from './sdk-instructions.js';
import { Failure } from './errors.js';
import { unsupportedSDKContent, type Message } from './runtime.js';
import { directorySection, initialDirectory, validDirectory } from './sdk-directory.js';
import { validChildSource, type ChildSource } from './sdk-spawn.js';
import { SDKGoal, validGoalSource, type GoalSource } from './sdk-goal.js';
import { foldPermission, type PermissionState } from './sdk-permissions.js';
import { SDKPlan, planNotice } from './sdk-plan.js';
import { projectRequestEvent, projectModelSelection, type RequestState } from './sdk-request-header.js';
import { restoreRetry, type RetryProgress } from './sdk-retry.js';
import { readSystemEvent } from './sdk-system-prompt.js';
import { readDeveloper, SDKToolHistory } from './sdk-tool-history.js';
import { object, rowEvents, sdkMessageID, type Fields, type SDKEvent, type SDKEventRow } from './sdk-timeline.js';
import { interruptedTool, interruptedToolID, matchesToolResult, pendingCall, readSDKAssistant, readSDKToolResult, stepTools, toolResult,
  type PendingCall } from './sdk-tools.js';
import type { Record } from './store.js';

type PluginReferenceSource = { kind: 'plugin-reference'; form: 'recall'; version: 1; packages: {packageName:string;label:string}[] };
export function isPluginReference(source: Fields): source is PluginReferenceSource {
  if (source.kind !== 'plugin-reference' || source.form !== 'recall' || source.version !== 1 ||
      !Array.isArray(source.packages) || !source.packages.length || source.packages.length > 8) return false;
  const names = new Set<string>();
  for (const ref of source.packages) {
    if (!object(ref) || typeof ref.label !== 'string' || typeof ref.packageName !== 'string' ||
        !packagePattern.test(ref.packageName) || names.has(ref.packageName)) return false;
    names.add(ref.packageName);
  }
  return true;
}

export type UserMessage = {
  id: string;
  role: 'user';
  content: SDKContentBlock[];
  source: PluginReferenceSource | TaskSource | RepeatSource | SkillSource | InstructionSource | { kind: 'user'; clientTimeZone?: string } | { kind: 'working-directory' | 'user-approval' | 'hooks-claude-code' } |
    GoalSource | ChildSource | { kind: 'schedule' } | { kind: 'tool-goal' | 'plan-mode' | 'tool-jobs'; form: 'notice'; summary: string } |
    { kind: 'time-context'; form: 'snapshot'; sections: {name:string;text:string}[] } | { kind: 'runtime-context'; form: 'snapshot'; sections: { name: string; text: string }[] } |
    { kind: 'compact-checkpoint'; compactionId: string; sourceCommandId?: string };
};
export type Job = { message: UserMessage };
type OpenTurn = {
  turn: number;
  step: number;
  stepActive: boolean;
  claim?: Job;
  // All removals since the last step/start, in event order.
  pending?: Job[];
  partialStep?: true;
  allowHookInput?: boolean;
  steered?: true;
  answered: boolean;
  retry?: RetryProgress;
  tools: PendingCall[];
  history?: SDKHistoryInput;
  replay?: (AssistantReplay | undefined)[];
  notices?: UserMessage[];
  planNarration?: boolean;
  beforePrompt?: Message[];
};
type Repair = { type: string; data: Fields; time?: number; sourceEventSeq?: number };

export function nextTurnSplice(start: number, removed: number, ...inserted: UserMessage[]): Fields {
  return { target: 'next-turn', start, ...(removed ? { removedCount: removed } : {}), inserted };
}

export const nextStepSplice = (start: number, removed: number, ...inserted: UserMessage[]): Fields =>
  ({ ...nextTurnSplice(start, removed, ...inserted), target: 'next-step' });

export function userModelMessage(message: UserMessage): Message {
  const projected: UserContentBlock[] = [];
  const groupedText: string[] = [];
  let unsupported: string | undefined;
  for (const block of message.content) {
    if (block.type === 'text' && typeof block.text === 'string') {
      projected.push({ type: 'text', text: block.text });
      groupedText.push(block.text);
    } else if (block.type === 'image') {
      const image = readUserContent({ type: 'image', attachment: block.attachment });
      if (image) projected.push(image);
    } else if (block.type === 'tool-addition' || block.type === 'tool-removal') {
      unsupported = 'tool-change blocks outside developer messages';
    } else if (block.type !== 'reasoning' && block.type !== 'tool-call') {
      unsupported ??= `user/tool-result content ${block.type}`;
    }
  }
  const result: Message = { role: 'user', content: groupedText.join('') };
  if (unsupported !== undefined) result[unsupportedSDKContent] = unsupported;
  if (projected.some(block => block.type === 'image')) result.user_content_blocks = projected;
  else if (groupedText.length > 1) result.user_text_blocks = groupedText;
  return result;
}

export const contextMessage = (message: UserMessage): Message => ({ ...userModelMessage(message), sdk_context: true });

function corrupt(): never {
  throw new Failure('session_corrupt');
}

const legacyMessageID = /^legacy-message:[\s\S]+:[0-9]+$/;

export function readUser(value: unknown): UserMessage {
  if (!object(value) || typeof value.id !== 'string' || (!sdkMessageID.test(value.id) && !legacyMessageID.test(value.id)) ||
      value.role !== 'user' || !object(value.source) || !Array.isArray(value.content)) {
    return corrupt();
  }
  const { source } = value;
  if (source.kind === 'user' && Object.values(source).every(item => item == null || typeof item === 'string')) {
    const content = value.content.map((block: unknown) => readSDKUserContent(block) ?? corrupt());
    return { id: value.id, role: 'user', content, source: { kind: 'user', ...source } };
  }
  const content = value.content.map((block: unknown) => readUserContent(block) ?? corrupt());
  if (content.some(block => block.type === 'image') || !promptText(content).trim()) return corrupt();
  if (source.kind==='schedule'&&Object.keys(source).length===1)return {id:value.id,role:'user',content,source:{kind:'schedule'}};
  if (source.kind === 'working-directory' || source.kind === 'user-approval' || source.kind === 'hooks-claude-code') {
    return { id: value.id, role: 'user', content, source: { kind: source.kind } };
  }
  if (content.length === 1 && (validTaskSource(source, promptText(content)) || validRepeatSource(source))) {
    return { id: value.id, role: 'user', content, source };
  }
  if (isPluginReference(source) || isSkill(source) || isInstruction(source) || validGoalSource(source) || validChildSource(source)) return { id: value.id, role: 'user', content, source };
  if ((source.kind === 'tool-goal' || source.kind === 'plan-mode' || source.kind === 'tool-jobs') && source.form === 'notice' && typeof source.summary === 'string' && source.summary) {
    return { id: value.id, role: 'user', content, source: { kind: source.kind, form: 'notice', summary: source.summary } };
  }
  if (source.kind === 'compact-checkpoint' && typeof source.compactionId === 'string' &&
      (source.sourceCommandId === undefined || typeof source.sourceCommandId === 'string' && source.sourceCommandId)) {
    const { kind, compactionId, sourceCommandId } = source;
    return { id: value.id, role: 'user', content, source: { kind, compactionId, sourceCommandId } };
  }
  if ((source.kind === 'runtime-context'||source.kind==='time-context') && source.form === 'snapshot' && Array.isArray(source.sections)) {
    const sections = source.sections.map(section => {
      if (!object(section) || Object.keys(section).length !== 2 || typeof section.name !== 'string' || typeof section.text !== 'string') return corrupt();
      return { name: section.name, text: section.text };
    });
    if(source.kind==='time-context' && (sections.length!==1||sections[0].name!=='time-context'||!sections[0].text||content.length!==1||promptText(content)!=='<system-reminder>\n'+sections[0].text+'\n</system-reminder>'))return corrupt();
    return { id: value.id, role: 'user', content, source: { kind: source.kind, form: 'snapshot', sections } };
  }
  return corrupt();
}

function readJob(value: unknown): Job {
  const message = readUser(value);
  if (message.source.kind !== 'user' && message.source.kind !== 'schedule' && message.source.kind !== 'goal' && message.source.kind !== 'tool-jobs' && !validChildSource(message.source)) return corrupt();
  return { message };
}

class Projection {
  queue: Job[] = [];
  readonly history: SDKHistoryInput[] = [];
  readonly replay: ReplayIndex = new Map();
  readonly requestState: RequestState = { toolHistory: new SDKToolHistory() };
  readonly permissions: PermissionState = {};
  readonly tasks = new TaskSnapshot();
  readonly goal = new SDKGoal();
  readonly plan = new SDKPlan();
  turn = 0;
  private open?: OpenTurn;
  private interrupted?: Job[];
  private readonly byID = new Map<string, Record>();
  private readonly admitted = new Set<string>();
  private returningSchedule?: UserMessage;
  private lastInput = 0;
  readonly directory;

  constructor(private readonly records: Record[], origin: string, private readonly native: boolean, private readonly child: boolean, private readonly descriptorSeq?: number) {
    this.directory = initialDirectory(origin);
    for (const record of records) {
      if (!record.sdkMessageId) continue;
      if (this.byID.has(record.sdkMessageId)) corrupt();
      this.byID.set(record.sdkMessageId, record);
    }
  }

  apply(row: SDKEventRow): void {
    for (const event of rowEvents(row)) {
      if (event.type !== 'agent/inbox/spliced') this.returningSchedule = undefined;
      if (event === row.user) this.addUser(event.data, row.afterRevision);
      else if (row.event.type === 'compaction/prune' && event.type === 'tool/result') continue; // Validated by the surface fold.
      else this.applyEvent(event);
    }
    const missingPrompt = !row.user && row.event.type === 'step/start' && this.open?.step === 1;
    if (!this.native && (missingPrompt || this.open?.stepActive && this.open.notices?.length)) corrupt();
  }

  private applyEvent(event: SDKEvent): void {
    this.tasks.apply(event);
    switch (event.type) {
      case 'todo/write':
        if (!this.open?.stepActive || !this.open.answered) corrupt();
        break;
      case 'agent/inbox/spliced':
        this.splice(event.data);
        break;
      case 'goal/change':
        this.goal.fold(event.data);
        break;
      case 'plan/mode':
        this.plan.fold(event.data);
        if (this.open && !this.open.stepActive) this.open.planNarration = this.plan.active;
        break;
      case 'assistant/message':
      case 'assistant/attempt':
      case 'tool/call':
      case 'tool/result':
        this.stepMessage(event);
        break;
      case 'request/header':
      case 'request/context':
        if (!this.open?.stepActive || this.open.answered) return corrupt();
        projectRequestEvent(this.requestState, event);
        if (event.type === 'request/header') this.requestState.seriesPending = undefined;
        break;
      case 'agent-preset/selected':
        if (!this.native || typeof event.data.agentPreset !== 'string' || !event.data.agentPreset) return corrupt();
        return;
      case 'model/selection':
        if (!this.native) return corrupt();
        projectModelSelection(this.requestState, event);
        break;
      case 'llm/retry':
      case 'llm/retry-started': {
        const open = this.open;
        if (!open?.stepActive || open.answered || event.data.turn !== open.turn || event.data.step !== open.step) return corrupt();
        open.retry = restoreRetry(event, open.retry);
        break;
      }
      case 'system/message': {
        const { turn, step } = readSystemEvent(event);
        if (!this.open?.stepActive || this.open.answered || turn !== this.open.turn || step !== this.open.step) return corrupt();
        break;
      }
      case 'developer/message': {
        const entry = readDeveloper(event);
        if (!this.open?.stepActive || this.open.answered || entry.turn !== this.open.turn || entry.step !== this.open.step) return corrupt();
        this.requestState.toolHistory.admit(event, entry);
        break;
      }
      case 'workspace-root/change':
        if (!validDirectory(event.data.cwd)) return corrupt();
        this.directory.current = event.data.cwd;
        break;
      case 'permission/preset':
      case 'sandbox/mode':
      case 'approval/policy':
        foldPermission(this.permissions, event, this.child);
        break;
      case 'user/message':
        if (object(event.surfaceOp)) {
          if (event.sourceEventSeqs?.includes(this.directory.reportedSeq ?? 0)) {
            this.directory.reported = undefined;
            this.directory.reportedSeq = undefined;
          }
        } else if (this.native && this.open?.step === 1 && this.open.claim?.message.id === event.data.id) {
          this.addUser(event.data, 0);
        } else this.addContext(event);
        break;
      case 'subagent/descriptor':
        if (!this.child || this.descriptorSeq === undefined || event.seq > this.descriptorSeq) return corrupt();
        break;
      case 'session/end-seed':
        if (event.data.inherited === true) {
          if (this.child && this.descriptorSeq !== undefined && this.descriptorSeq > event.seq) {
            this.queue = [];
            this.directory.notices = [];
            this.directory.current = this.directory.origin;
            this.directory.identityStale = !!this.directory.reported;
            for (const key of Object.keys(this.permissions)) delete this.permissions[key as keyof PermissionState];
          }
          this.interrupted = undefined;
          if (this.open) this.open.pending = undefined;
        }
        break;
      // Program subcalls are durable evidence only. Replaying them would
      // duplicate effects and inject a second tool result into history.
      case 'tool/ptc-dispatch-start':
      case 'tool/ptc-dispatch':
      case 'tool-workflow/run-start':
      case 'tool-workflow/run-end':
      case 'tool-workflow/agent-start':
      case 'tool-workflow/agent-end':
      case 'feedback/record':
      case 'command/run':
      case 'command/done':
      case 'compaction/summary':
      case 'session-log-deepseek/delivery-accepted':
      case 'session/title':
      case 'session/title-llm-request':
      case 'job/registered':
      case 'job/settled':
      case 'team/task':
      case 'team/mode':
      case 'team/member':
      case 'team/message/queued':
      case 'team/message/delivered':
      case 'subagent/catalog':
      case 'image/offload':
        break;
      case 'hook/invoked':
      case 'hook/result': {
        const { turn, point } = event.data;
        const open = this.open;
        if (!open || open.turn !== turn) return corrupt();
        if (point === 'UserPromptSubmit') {
          if (open.stepActive) return corrupt();
          if (event.type === 'hook/result') open.allowHookInput = true;
        } else if (point === 'Stop') {
          if (open.stepActive || !open.step) return corrupt();
        } else if ((point !== 'PreToolUse' && point !== 'PostToolUse') || !open.stepActive || !open.answered) return corrupt();
        break;
      }
      case 'deliverables/presented': {
        const {turn,callId,files}=event.data;
        if (!this.open?.stepActive || this.open.turn!==turn || !Array.isArray(files) || !files.length ||
          files.some(f=>!object(f)||typeof f.path!=='string'||!f.path)) return corrupt();
        const tool=pendingCall(this.open.tools,callId);
        if (tool.started===undefined || tool.call.function.name!=='present') return corrupt();
        break;
      }
      case 'approval/asked':
      case 'approval/decided':
        if (!this.open?.stepActive || !this.open.answered) return corrupt();
        break;
      case 'compaction/prune':
        if (!this.open || this.open.answered) return corrupt();
        this.requestState.seriesPending = true;
        break;
      case 'compaction/start':
      case 'compaction/end': {
        const { turn } = event.data;
        if (turn !== null && (!this.open || this.open.answered || turn !== this.open.turn)) return corrupt();
        break;
      }
      default:
        if (!this.native || !event.ignorable) this.lifecycle(event);
    }
  }

  private addUser(data: Fields, afterRevision: number): void {
    const job: Job = { message: readUser(data) };
    const open = this.open;
    if (!open || !isDeepStrictEqual(open.claim?.message, job.message) ||
        open.step !== 1 || !open.stepActive || afterRevision < this.lastInput || afterRevision > this.records.length) {
      return corrupt();
    }
    if (open.steered) {
      if (!isDeepStrictEqual(open.notices?.shift(), job.message)) return corrupt();
      open.steered = undefined;
    }
    this.lastInput = afterRevision;
    const { source } = job.message;
    if (source.kind === 'goal') {
      if (!this.goal.accepts(source)) return corrupt();
      this.goal.rounds++;
    }
    const committed = this.byID.get(job.message.id);
    if (committed) {
      const first = committed.messages.find(message => !message.sdk_context);
      const expected = userModelMessage(job.message);
      if (committed.revision !== afterRevision + 1 || first?.role !== 'user' || first.content !== expected.content ||
          !isDeepStrictEqual(first.user_content_blocks, expected.user_content_blocks)) corrupt();
      this.byID.delete(job.message.id);
      this.lastInput++;
      open.replay = [];
      this.replay.set(committed.revision, open.replay);
    } else {
      open.history = { afterRevision, messages: [...open.beforePrompt ?? [], userModelMessage(job.message)] };
    }
    open.beforePrompt = undefined;
    open.claim = undefined;
  }

  private splice(data: Fields): void {
    const { target, inserted } = data;
    const start = data.start ?? 0;
    const removed = data.removedCount ?? 0;
    if (!Array.isArray(inserted)) return corrupt();
    // Only the very next tail insertion may reuse an unclaimed schedule
    // identity. Keep the original value so a changed payload cannot return.
    const previous = this.returningSchedule;
    this.returningSchedule = undefined;
    if (data.outcome === 'canceled' && removed === 1 && !inserted.length &&
        typeof start === 'number' && Number.isSafeInteger(start) && start >= 0) {
      if (target === 'next-turn' && this.queue[start]?.message.source.kind === 'schedule') {
        this.returningSchedule = this.queue.splice(start, 1)[0].message;
        return;
      }
      if (target === 'next-step' && this.directory.notices[start]?.source.kind === 'schedule') {
        this.returningSchedule = this.directory.notices.splice(start, 1)[0];
        return;
      }
    }
    if (target === 'next-step') return this.spliceNotices(start, removed, inserted, data.outcome === 'canceled');
    if (target !== 'next-turn') return corrupt();
    if (data.outcome === 'canceled') {
      if (removed !== 1 || inserted.length || typeof start !== 'number' || !Number.isSafeInteger(start)
        || !['goal','tool-jobs'].includes(this.queue[start]?.message.source.kind)) return corrupt();
      this.queue.splice(start, 1);
      return;
    }
    if (data.outcome !== undefined) return corrupt();
    const open = this.open;
    if (removed === 1 && start === 0 && inserted.length === 0 && this.queue.length > 0 &&
        open?.step === 0 && (!open.claim || open.steered)) {
      const job = this.queue.shift()!;
      open.claim = job;
      open.steered = undefined;
      (open.pending ??= []).push(job);
      return;
    }
    if (removed !== 0 || !inserted.length) return corrupt();

    // A return is a prepend of the complete, unchanged batch. A new
    // admission still has to pass the normal single-message checks.
    const matches = (jobs?: Job[]) => jobs && start === 0 && jobs.length === inserted.length &&
      jobs.every((job, index) => isDeepStrictEqual(job.message, readUser(inserted[index])));
    if (open?.pending && matches(open.pending)) {
      this.queue = open.pending.concat(this.queue);
      open.pending = open.notices = open.claim = open.steered = undefined;
      return;
    }
    if (this.interrupted && matches(this.interrupted)) {
      this.queue = this.interrupted.concat(this.queue);
      this.interrupted = undefined;
      return;
    }
    if (inserted.length !== 1) return corrupt();
    const job = readJob(inserted[0]);
    const { id } = job.message;
    if ((this.admitted.has(id) && !isDeepStrictEqual(previous, job.message)) ||
        start !== this.queue.length || this.interrupted) return corrupt();
    this.admitted.add(id);
    this.queue.push(job);
  }

  private spliceNotices(start: unknown, removed: unknown, inserted: unknown[], canceled: boolean): void {
    const directory = this.directory;
    if (canceled && removed === 1 && inserted.length === 0 && typeof start === 'number' && Number.isSafeInteger(start)
        && directory.notices[start]?.source.kind === 'tool-jobs') {
      directory.notices.splice(start,1);
      return;
    }
    if (removed !== 0) {
      if (start !== 0 || inserted.length || this.open?.notices?.length ||
          typeof removed !== 'number' || !Number.isSafeInteger(removed) || removed < 0 || removed > directory.notices.length) return corrupt();
      const claimed = directory.notices.splice(0, removed);
      const open = this.open;
      if (open && (open.stepActive || this.native)) {
        open.notices = claimed;
        if (!open.stepActive && !canceled) {
          open.pending = (open.pending ?? []).concat(claimed.map(message => ({ message })));
        }
        if (open.step === (open.stepActive ? 1 : 0) && !open.claim) {
          const message = claimed.find(message => message.source.kind === 'user' || validChildSource(message.source));
          if (message) {
            open.claim = { message };
            open.steered = true;
          }
        }
      }
      return;
    }
    if (start === 0 && inserted.length === 1 && object(inserted[0]) && isInstruction(inserted[0].source)) {
      const message = readUser(inserted[0]);
      if (this.admitted.has(message.id)) return corrupt();
      this.admitted.add(message.id);
      directory.notices.unshift(message);
      return;
    }
    if (start !== directory.notices.length || inserted.length !== 1) return corrupt();
    const message = readUser(inserted[0]);
    if (!isNextStepNotice(message) || this.admitted.has(message.id)) return corrupt();
    this.admitted.add(message.id);
    directory.notices.push(message);
  }

  private addContext(event: SDKEvent): void {
    const open = this.open;
    if (!open?.stepActive || event.surfaceOp !== 'append') return corrupt();
    const user = readUser(event.data);
    if (this.native && user.source.kind === 'user' && legacyMessageID.test(user.id) &&
        !open.claim && !open.notices?.length && !open.answered) {
      if (this.admitted.has(user.id)) return corrupt();
      this.admitted.add(user.id);
      open.history ??= { afterRevision: 0, messages: [] };
      open.history.messages.push(userModelMessage(user));
      return;
    }
    if (user.source.kind==='time-context'||user.source.kind === 'plugin-reference' || user.source.kind === 'todo-reminder' || user.source.kind === 'skill-catalog' || user.source.kind === 'skill-invocation') {
      if (open.claim || open.answered || open.notices?.length || this.admitted.has(user.id)) return corrupt();
      this.admitted.add(user.id);
    } else if (isNextStepNotice(user)) {
      const next = open.notices?.[0];
      if (user.source.kind === 'agent-instructions' && !next) {
        if (open.claim || open.answered || this.admitted.has(user.id)) return corrupt();
        this.admitted.add(user.id);
      } else if (user.source.kind === 'hooks-claude-code' && !next && open.allowHookInput) {
        if (open.claim || open.answered || this.admitted.has(user.id)) return corrupt();
        open.allowHookInput = false;
        this.admitted.add(user.id);
      } else if (user.source.kind === 'plan-mode' && next?.id !== user.id) {
        if (open.claim || open.planNarration === undefined || this.admitted.has(user.id)
          || !isDeepStrictEqual(user, planNotice(user.id, open.planNarration))) return corrupt();
        open.planNarration = undefined;
        this.admitted.add(user.id);
      } else if (!isDeepStrictEqual(open.notices?.shift(), user)) return corrupt();
    } else if (user.source.kind === 'runtime-context') {
      const { reported, current } = this.directory;
      const { sections } = user.source;
      const section = directorySection(current);
      if (sections.length < 1 || sections.length > 4 || open.claim ||
          sections[0].name !== section.name || sections[0].text !== section.text) return corrupt();
      const policy = [];
      let prev = 0;
      for (const item of sections.slice(1)) {
        const rank = item.name === 'sandbox:policy' ? 1 : item.name === 'approval:policy' ? 2 :
          ['subagent:identity','subagent:delegation'].includes(item.name) ? 3 : 0;
        if (!item.text || rank <= prev) return corrupt();
        if (rank < 3) policy.push(item);
        prev = rank;
      }
      const key = policy.length ? JSON.stringify(policy) : undefined;
      if (reported === current && !this.directory.identityStale && this.directory.policy === key) return corrupt();
      this.directory.policy = key;
      this.directory.reported = current;
      this.directory.identityStale = false;
      this.directory.reportedSeq = event.seq;
    } else return corrupt();
    const message = contextMessage(user);
    if (open.claim) (open.beforePrompt ??= []).push(message);
    else open.history?.messages.push(message);
  }

  private lifecycle({ type, data }: SDKEvent): void {
    const { turn, step } = data;
    if (typeof turn !== 'number' || !Number.isSafeInteger(turn) || turn <= 0) return corrupt();
    if (type === 'turn/start' && !this.open && !this.interrupted &&
        (turn === this.turn + 1 || (this.turn === 0 && turn <= this.records.length + 1))) {
      this.turn = turn;
      this.open = { turn, step: 0, stepActive: false, answered: false, tools: [] };
      return;
    }
    const open = this.open;
    if (!open || open.turn !== turn) return corrupt();
    switch (type) {
      case 'step/start':
        if (open.stepActive || open.partialStep || step !== open.step + 1) return corrupt();
        open.pending = undefined;
        open.step = step;
        open.stepActive = true;
        return;
      case 'step/end':
        if (!open.stepActive || step !== open.step || open.tools.some(tool => !tool.settled)) return corrupt();
        if (this.native && open.notices?.length) {
          // A durable step/start can precede some or all user/message
          // events. Only an interrupted close may account for that gap.
          if (open.answered) return corrupt();
          open.partialStep = true;
        }
        open.stepActive = false;
        open.allowHookInput = false;
        open.answered = false;
        open.retry = undefined;
        open.tools = [];
        open.planNarration = undefined;
        return;
      case 'turn/end': {
        const { reason } = data;
        if (open.stepActive || !object(reason) || typeof reason.kind !== 'string' || !reason.kind) return corrupt();
        if (reason.kind === 'interrupted') this.interrupted = open.pending;
        else if (open.partialStep) return corrupt();
        this.finish(open);
        return;
      }
      default:
        return corrupt();
    }
  }

  private stepMessage(event: SDKEvent): void {
    const { type, data } = event;
    const open = this.open;
    if (!open?.stepActive || open.retry?.waiting || open.turn !== data.turn || open.step !== data.step) return corrupt();
    let message: Message;
    if (type === 'assistant/attempt') {
      if (open.answered || event.surfaceOp || event.sourceEventSeqs?.length || !Array.isArray(data.stream)) return corrupt();
      return;
    } else if (type === 'assistant/message') {
      if (open.answered || event.surfaceOp !== 'append') return corrupt();
      message = readSDKAssistant(data);
      open.replay?.push(assistantReplay(message));
      open.answered = true;
      open.tools = stepTools(message);
    } else if (type === 'tool/call') {
      const tool = pendingCall(open.tools, data.callId);
      if (tool.started !== undefined || tool.call.function.name !== data.name ||
          tool.call.function.arguments !== (data.arguments ?? '')) return corrupt();
      tool.started = event.seq;
      return;
    } else {
      message = readSDKToolResult(data);
      const tool = pendingCall(open.tools, message.tool_call_id);
      const source = event.sourceEventSeqs ?? [];
      if (event.surfaceOp !== 'append' || !matchesToolResult(tool, data.error, source)) {
        return corrupt();
      }
      tool.settled = true;
    }
    open.history?.messages.push(message);
  }

  private finish(open: OpenTurn): void {
    if (open.history) this.history.push(open.history);
    this.open = undefined;
  }

  repair(last: SDKEvent | undefined): Repair[] {
    if (this.byID.size > 0) return corrupt();
    if (this.turn === 0) this.turn = this.records.length;
    const repairs: Repair[] = [];
    if (this.open) {
      const { turn, step, stepActive, pending, tools, history } = this.open;
      const time = last?.time;
      if (stepActive) {
        for (const tool of tools) {
          if (tool.settled) continue;
          const { message, error } = interruptedTool(tool);
          const id = interruptedToolID(tool.call.id, (last?.seq ?? 0) + repairs.length + 1);
          repairs.push({
            type: 'tool/result', data: toolResult({ turn, step }, id, message, error), time, sourceEventSeq: tool.started,
          });
          history?.messages.push(message);
        }
        repairs.push({ type: 'step/end', data: { turn, step }, time });
      }
      repairs.push({ type: 'turn/end', data: { turn, reason: { kind: 'interrupted' } }, time });
      this.interrupted = pending;
      this.finish(this.open);
    }
    if (this.interrupted) {
      repairs.push({ type: 'agent/inbox/spliced', data: nextTurnSplice(0, 0, ...this.interrupted.map(job => job.message)) });
      this.queue = this.interrupted.concat(this.queue);
    }
    return repairs;
  }
}

export function restoreSDKSession(rows: SDKEventRow[], records: Record[], origin: string, native = false, child = false, descriptorSeq?: number) {
  const projection = new Projection(records, origin, native, child, descriptorSeq);
  for (const row of rows) projection.apply(row);
  const tail = rows.at(-1);
  const last = tail && rowEvents(tail).at(-1);
  const repairs = projection.repair(last);
  return {
    seq: last?.seq ?? 0,
    turn: projection.turn, queue: projection.queue, history: projection.history, replay: projection.replay,
    directory: projection.directory, requestState: projection.requestState, permissions: projection.permissions,
    goal: projection.goal, plan: projection.plan, tasks: projection.tasks, repairs,
  };
}

function isNextStepNotice({ source }: UserMessage): boolean {
  return source.kind === 'schedule' || source.kind === 'repeat-tool-reminder' || source.kind === 'agent-instructions' || source.kind === 'working-directory' || source.kind === 'user-approval' || source.kind === 'hooks-claude-code' || source.kind === 'tool-goal'
    || source.kind === 'plan-mode' || source.kind === 'tool-jobs' || source.kind === 'user' || validChildSource(source);
}
