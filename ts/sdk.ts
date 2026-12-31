import {canonicalTimeZone} from './civiltime.js';
import { renderPolicy } from './headless-policy.js';
import { choices, internal, invalid } from './acp-input.js';
import { Updates } from './acp-updates.js';
import { inspectTool,presentTool } from './app-tools.js';
import { allowsSkill, desktopSections } from './app-rows.js';
import { RequestClock } from './sdk-clock.js';
import { OfficeService } from './office.js';
import { documentTools } from './office-input.js';
import { stock } from './app-spec.js';
import { ScheduleDriver, ScheduleStore, scheduleTools, type Ack } from './schedule.js';
import { selection } from './profile.js';
import type { Activation as ACPActivation, Agent } from './acp.js';
import type { HeadlessOptions } from './headless-args.js';
import type { RunOutput } from './headless-output.js';
import { officialProvider } from './official-provider.js';
import { SDKPlugins } from './sdk-plugins.js';
import { pluginTool } from './sdk-plugin-tool.js';
import { ModelHost, prepareProvider } from './sdk-model-host.js';

import { signOutReason } from './account.js';
import { member, selectedModel, usingMessages } from './account-provider.js';
import { modelAccess } from './credentials.js';
import { openProjectionCache } from './sdk-projection-cache.js';
import type { ProjectionCache } from './projection-cache.js';

import { childPath, depthOf, type DepthPolicy } from './sdk-tree.js';
import { SessionDelivery, deliveryAccepted, type DeliveryConfig } from './sdk-delivery.js';
import { titleProvider, titleSystem, parseTitle, TitleState, type TitleConfig } from './sdk-title.js';
import { ProgramOwner, untilCapture } from './ptc.js';
import type { WorkflowConfig } from './workflow-config.js';
import { workflowTool,type AgentRequest } from './workflow.js';
import { structuredPolicy } from './workflow-schema.js';
import { capture } from './workflow-structured.js';
import { declarations, type ProgramConfig } from './ptc-config.js';
import { ptcOnly } from './ptc-schema.js';
import { WebService } from './web.js';
import { mcpSection } from './mcp-config.js';
import { MCPHost } from './mcp.js';
import { SpillStore } from './spill-store.js';
import { formatTool } from './spill-policy.js';
import { randomUUID } from 'node:crypto';
import { setTimeout as delay } from 'node:timers/promises';
import { isDeepStrictEqual } from 'node:util';
import type { App, SDKHistoryInput } from './app.js';
import { assistantReplay, type AssistantReplay, type ReplayIndex } from './assistant-replay.js';
import { AssistantStreamFailure, providerFailure } from './assistant-stream.js';
import { maxRetries, retryDelay, retryPolicyKey } from './sdk-retry.js';
import { CommandRegistry, feedback, feedbackCategories, type ResolvedCommand } from './commands.js';
import { ImageStore, promptBlocks, queryInputBlocks } from './attachments.js';
import { configuredDshHome, filesHome } from './deepseek-upload-index.js';
import { Failure, ProviderFailure } from './errors.js';
import { completeWithImageOffload, ImageOffloadRequired } from './image-offload.js';
import { DeepSeekMessages } from './messages.js';
import { readImageTool } from './read-image.js';
import { restorePreset } from './sdk-presets.js';
import type { Registry as PresetRegistry } from './preset.js';
import { RemoteError as SettingsError } from './settings.js';
import { SDKPersistentBash, type SDKBashOptions } from './sdk-bash.js';
import { inputFrameBatches } from './rpc.js';
import { scripted, type GenerationControls, type Message, type Model, type SDKRequestInput, type SDKStepInput } from './runtime.js';
import { todoTool, type TaskSnapshot } from './sdk-todo.js';
import { RepeatChain } from './sdk-repetition.js';
import { searchTools, globGuidance, grepGuidance } from './sdk-search.js';

import { SDKSkills, type SkillHistory } from './sdk-skills.js';

import { InstructionReader, instructionPath, type InstructionSource } from './sdk-instructions.js';
import type { InstructionConfig } from './instruction-files.js';
import { buildSDKSurface, compactionStart, compactBusy, compactCut, compactFailed, compactInstruction, hasCompactionEvents, hasCompactionReplacement,
  prepareCheckpoint, requestTokenEstimator, type CommandOutcome, type CompactLifetime, type SurfaceNode } from './sdk-compact.js';
import { canonicalDirectory, directoryContext, loadOrigin, type DirectoryState } from './sdk-directory.js';
import { SDKGoal, goalAction, goalAttachmentError, type SDKGoalConfig } from './sdk-goal.js';
import { hasImageOffload, imageOffloadTargets } from './sdk-image-offload.js';
import { sdkSessionDirectory } from './sdk-lock.js';
import { patchGuidance } from './project-patch.js';
import { ProjectFiles, type ProjectConfig } from './project-files.js';
import { ProjectStore } from './project-disk.js';
import { sdkImagePolicy, type SDKDeepSeekConfig, type SDKRuntimeConfig } from './sdk-model-catalog.js';
import { SDKPlan, planActive, planInactive, planNotice, planPolicySection, planStatusSection,
  type SDKPlanConfig, type SDKPlanView } from './sdk-plan.js';
import { measurePressure, pressureBudget, readPressurePolicy, type PressurePolicy } from './sdk-pressure.js';
import { pruneToolResult, readToolPrunePolicy, type ToolPrunePolicy } from './sdk-prune.js';
import { contextMessage, nextStepSplice, nextTurnSplice, restoreSDKSession, userModelMessage,
  type Job, type UserMessage } from './sdk-recover.js';
import { acceptHeader, currentModelSelection, headerReason, readSDKControls, requestHeader, resumeControls, sdkRequestContext,
  type RequestContext, type RequestState } from './sdk-request-header.js';
import { readDeveloper, SDKToolHistory, toolChanges } from './sdk-tool-history.js';
import { Jobs, type JobHost } from './jobs.js';
import { pwshPolicy } from './pwsh-schema.js';
import { bashPolicy, jobsPolicy } from './jobs-schema.js';
import { TeamBoard, type TeamConfig } from './team-board.js';
import { teamPolicy, teamSpecs } from './team-schema.js';
import { checkedTool } from './tool-input.js';

import { checkDescriptor, completedTurnPrefix, delegationGuidance, controlIdentity, type ChildProvider, type ChildSeed } from './sdk-child-fork.js';
import { commitSystem, hasSystemEvents, nativeSystemHeadMissing, requestSystemMessage, sdkSystemSections, systemIntents,
  type SectionTexts, type SystemIntent, type SystemState } from './sdk-system-prompt.js';
import { SDKTimeline, object, rowEvents, type Fields, type SDKEvent, type SDKEventRow } from './sdk-timeline.js';
import { interruptedTool, interruptedToolID, pendingCall, readSDKAssistant, stepTools, toolResult, writeAssistantBlocks, writeAssistantReplay,
  type PendingCall, type StepBoundary, type ToolError, type ToolMessage } from './sdk-tools.js';
import { requireSession } from './store.js';
import { encodeNativeSegment, NativeCreationConflict, resolveNativeSessionStorage, type SDKSessionStorage } from './sdk-native-timeline.js';
import { activation, agentError, childInput, childNotice, childRelay, interruptTool, messageTool, SDKChildren, StepArrival, validChildSource,
  type ChildEntry, type ChildResult, type ChildTask } from './sdk-spawn.js';
import type { Activation } from './delegate.js';
import { toolAborted, toolDetails, toolSkipped, type Registry, type ToolDefinition, type ToolResult } from './tools.js';
import { SDKHostRequests } from './sdk-host-questions.js';
import { SDKApproval,gateError } from './sdk-approval.js';
import { join,parse as parsePath } from 'node:path';
import type { ProjectAccess } from './project-disk.js';
import { approvalNoticeName, currentPreset, delegationSettings, foldPermission, initializePermissions, resolvePreset,
  type ApprovalPolicy, type PermissionState, type SDKPermissionConfig } from './sdk-permissions.js';

type ID = string | number;
type Request = { id: ID; method: string; params: Fields };
type Provider = 'scripted' | 'deepseek-official' | typeof member;
type QueuedJob = Job & { receipt?: Promise<void> };
type TurnInput = QueuedJob & { stepCount: number; claimed?: UserMessage[]; steered?: true; plan: SDKPlanView };
type Route = {
  office?: OfficeService;
  desktop?: SDKRuntimeConfig['desktop'];
  scheduler?: ScheduleDriver;
  application?:string;
  entries?:Fields[];
  oneShot?: boolean;
  plugins?: SDKPlugins;
  team?: TeamConfig;
  files: ProjectStore;
  tasks?: SDKRuntimeConfig['tasks'];
  repeat?: SDKRuntimeConfig['repeat'];
  timed?: boolean;
  search?: SDKRuntimeConfig['search'];
  spills?: SpillStore;
  skills?: SDKSkills;
  instructions?: InstructionConfig;
  fileConfig?: ProjectConfig;
  observeFiles?: boolean;
  subagents?: boolean;
  depth: DepthPolicy;
  childProviders: ChildProvider[];
  childProvider?: ChildProvider;
  childControls?: { interrupt: boolean };
  childLimit: number;
  childQuery?: boolean;
  parent?: Session;
  childOf?: string;
  childName?: string;
  modelHost?: ModelHost;
  presets?: PresetRegistry;
  initialPreset?: string;
  app: App; provider: Provider; model: string; cwd: string; signal: AbortSignal; images: ImageStore;
  controls: GenerationControls; requestContext: RequestContext; systemSections: SectionTexts; pressure: PressurePolicy; pruner?: ToolPrunePolicy;
  deepSeek: SDKDeepSeekConfig;
  bash: SDKBashOptions;
  jobs: Jobs;
  titles: TitleConfig;
  delivery: DeliveryConfig;
  web: WebService;
  workflow: WorkflowConfig;
  program: ProgramConfig;
  mcp: MCPHost;
  hostRequests: SDKHostRequests;
  askUser?: boolean;
  questionTimeout?: number;
  approvalRequests: boolean;
  approval: SDKApproval;
  approvalPolicy?: ApprovalPolicy;
  permissions: SDKPermissionConfig;
  goals: SDKGoalConfig;
  plan: SDKPlanConfig;
  sessionStorage: SDKSessionStorage;
  checkpoints?: ProjectionCache;
  answerQuestions: boolean;
};
type Write = (value: Fields) => Promise<void>;

const utf8 = new TextDecoder('utf-8', { fatal: true, ignoreBOM: true });
const messageID = () => 'msg-' + randomUUID().replaceAll('-', '');
const reason = (error: unknown) => error instanceof Failure ? error.message : 'internal_error';

function readSDKFrame(line: Buffer): Fields | undefined {
  let value: unknown;
  try {
    value = JSON.parse(utf8.decode(line));
  } catch {
    return;
  }
  return object(value) ? value : undefined;
}

function result(write: Write, id: ID, data: Fields | readonly object[] | string | null): Promise<void> {
  return write({ jsonrpc: '2.0', id, result: data });
}

function sessionID(value: unknown, storage: SDKSessionStorage): string {
  if (typeof value !== 'string' || !value) throw new Failure('invalid_session');
  if (storage.root && encodeNativeSegment(value).length <= 255) return value;
  requireSession(value);
  return value;
}

type Member={ model?:string; child?:Session; signal:AbortSignal; schema?:Fields; captured?:Fields };
class Session {
  private officeActive=false;
  private readonly clock=new RequestClock();
  private member?:Member;
  private readonly program = new ProgramOwner();
  private get programsEnabled() {
    return this.hasPresetTool('run_code') && this.route.program.registry && process.env.DSH_PROFILE !== 'status-only';
  }
  private readonly files = new ProjectFiles();
  private readonly children = new SDKChildren<Session>();
  private jobWakes = 0;
  private readonly jobPending = new Set<string>();
  private readonly stepArrival = new StepArrival();
  private settled?: Promise<void>;
  private board?: TeamBoard;
  private childOpening?: { resume: boolean };
  private omitClosing = false;
  private childResult: ChildResult = { reason: 'error' };
  private readonly titles = new TitleState();
  private readonly delivery: SessionDelivery;
  private titleWork?: Promise<void>;
  private titleAbort?: AbortController;
  private seq = 0;
  private preview?: RunOutput;
  private turn = 0;
  private queue: QueuedJob[] = [];
  private history: SDKHistoryInput[] = [];
  private replay: ReplayIndex = new Map();
  private writes = Promise.resolve();
  private failure?: Failure;
  private work?: Promise<void>;
  private directoryOperation = Promise.resolve();
  private maintenance?: Promise<void>;
  private wakeAfterMaintenance = false;
  private compacted = false;
  private readonly guidance = new InstructionReader();
  private visibleRules?: InstructionSource[];
  private readonly chain = new RepeatChain();
  private skillHistory?: SkillHistory;
  private offloaded = false;
  private controls: GenerationControls = {};
  private nextChoice?: () => Model;
  private requests: RequestState = { toolHistory: new SDKToolHistory() };
  private system: SystemState = { recorded: false, sections: {} };
  private readonly bash: SDKPersistentBash;
  private turnCancellation?: AbortController;
  private promptSignal?: AbortSignal;
  private updates?: Updates;

  private constructor(
    private readonly id: string,
    private readonly route: Route,
    private readonly write: Write,
    private readonly timeline: SDKTimeline,
    private readonly directory: DirectoryState,
    private readonly permissions: PermissionState,
    private readonly goal: SDKGoal,
    private readonly plan: SDKPlan,
    private readonly tasks: TaskSnapshot,
  ) {
    this.bash = new SDKPersistentBash(route.bash, id);
    this.delivery = new SessionDelivery(route.delivery, timeline, id);
  }

  static async open(id: string, route: Route, write: Write, resume: boolean, permissionMode?: string, member?: ChildEntry, seed?: ChildSeed): Promise<Session> {
    route = { ...route };
    const root = route.app.storeRoot;
    if (!root) throw new Failure('store_disabled');
    const timeline = member && route.childOf
      ? await SDKTimeline.openChild(route.sessionStorage, id, route.childOf, member.createdAt)
      : await SDKTimeline.open(root, id, route.cwd, resume, route.sessionStorage);
    timeline.childOf = route.childOf;
    timeline.childDepth = depthOf(route.childName);
    try {
      if (route.presets && !resume && route.parent?.timeline.binding) {
        timeline.binding = route.parent.timeline.binding.composeFrom();
        timeline.initialPreset = timeline.binding.id;
      }
      if (seed) await timeline.publishSeed(seed.lines);
      const records = timeline.native ? [] : await route.app.replay(id);
      const rows = await timeline.read();
      if (route.application==='acp' && resume && !member && !route.childOf &&
          (!timeline.native || !timeline.origin || timeline.origin!==route.cwd))
        invalid('session cwd does not match: '+route.cwd);
      if (route.oneShot && resume && !member && !route.childOf) {
        if (!timeline.native) throw new Failure('headless requires a persisted Session');
        if (!timeline.origin) throw new Failure('session recorded no working directory, so it cannot be adopted');
        if (timeline.origin !== route.cwd) throw new Failure('session was recorded in another working directory');
        if (timeline.initialPreset || timeline.deliveryHeader?.agentPreset != null ||
            rows.some(row => row.event.type === 'agent-preset/selected'))
          throw new Failure('session has an agent preset this runner cannot compose');
      }
      if (route.presets && !timeline.binding) {
        const initial = timeline.deliveryHeader?.agentPreset;
        if (route.modelHost) route.presets.setDefault(route.modelHost.selectedPreset());
        timeline.binding = restorePreset(route.presets, typeof initial === 'string' ? initial : route.initialPreset, rows);
        timeline.initialPreset = typeof initial === 'string' ? initial : timeline.binding.id;
      }
      const descriptor = member || seed
        ? checkDescriptor(rows, member?.label ?? String(seed!.first.data.label), route.childProviders) : undefined;
      if (descriptor) route.childProvider = descriptor.provider;
      const compacted = hasCompactionReplacement(rows);
      const offloaded = hasImageOffload(rows);
      const surface = hasCompactionEvents(rows) || offloaded || hasSystemEvents(rows) ? buildSDKSurface(rows) : undefined;
      const interruptedCompaction = surface?.openCompaction !== undefined;
      const materialized = rows.length > 0 || records.length > 0;
      const origin = timeline.origin ?? await loadOrigin(sdkSessionDirectory(root, id), route.cwd, resume, materialized);
      const { seq, turn, queue, history, replay, directory, repairs, requestState, permissions, goal, plan, tasks } =
        restoreSDKSession(rows, records, origin, timeline.native, !!route.childOf, descriptor?.seq);
      await timeline.publishMigration();
      timeline.beginCache(route.checkpoints);
      const session = new Session(id, route, write, timeline, directory, permissions, goal, plan, tasks);
      if (route.subagents) {
        session.children.restore(descriptor ? rows.filter(row => row.event.seq > descriptor.seq) : rows);
        if (resume && !route.childOf && route.childQuery && timeline.native) {
          await session.children.discover(id,route.sessionStorage);
        }
      }
      session.seq = seq;
      if (timeline.native) for (const row of rows) for (const event of rowEvents(row)) {
        session.clock.observe(event);
        session.delivery.observe(event);
        if (!route.titles.disabled) session.titles.observe(event, false);
      }
      session.turn = turn;
      session.queue = queue;
      session.history = history;
      session.replay = replay;
      session.compacted = compacted;
      session.offloaded = offloaded;
      if (surface) session.system = surface.system;
      session.system.protectedHeadMissing = timeline.native && nativeSystemHeadMissing(rows);
      session.requests = requestState;
      session.officeActive=!!requestState.header?.tools?.some(t=>documentTools.includes(t.name));
      const previous = currentModelSelection(requestState);
      if (route.modelHost?.implicit && !route.childOf) {
        const choice = route.modelHost.initial(resume ? previous : undefined);
        const binding = await session.modelBinding(choice, false);
        Object.assign(route, binding.route);
      } else if (route.application==='acp' && !route.childOf && resume && previous) {
        const binding = await session.modelBinding(previous,false);
        Object.assign(route, binding.route);
      }
      session.controls = resume
        ? resumeControls(route.controls, route.requestContext, previous) : route.controls;
      const nativeResume = resume && timeline.native;
      for (const { type, data, time, sourceEventSeq } of repairs) {
        await session.event(type, data, false, time, sourceEventSeq);
      }
      const tail = rows.at(-1);
      if (nativeResume && (repairs.length || !tail || rowEvents(tail).at(-1)?.type !== 'session/end-seed')) {
        await session.event('session/end-seed', {}, false);
      }
      for (let index = queue.length - 1; index >= 0; index--) {
        if (queue[index].message.source.kind !== 'goal') continue;
        await session.event('agent/inbox/spliced', { ...nextTurnSplice(index, 1), outcome: 'canceled' }, false);
        queue.splice(index, 1);
      }
      if (interruptedCompaction && !nativeResume) await session.event('session/end-seed', {}, false);
      timeline.cacheCreated(rows);
      if (route.approvalPolicy && !route.childOf) {
        for (const event of initializePermissions(route.permissions, route.approvalPolicy, permissions, materialized, permissionMode)) {
          await session.event(event.type, event.data, route.application==='sdk');
        }
      }
      if (nativeResume) {
        const { provider, model } = route.requestContext;
        const { reasoningEffort } = session.controls;
        const selection = { provider, model, ...(reasoningEffort === undefined ? {} : { reasoningEffort }) };
        if (!isDeepStrictEqual(selection, previous)) {
          await session.event('model/selection', selection);
          requestState.pendingModel = selection;
        }
      }
      if (route.team && !route.childOf && timeline.native) {
        session.board = await TeamBoard.open(id, route.team, rows, resume, (type, data) => session.event(type, data));
      }
      if (!route.childOf) await session.onSessionStart(resume);
      else session.childOpening = { resume };
      return session;
    } catch (error) {
      await timeline.close();
      throw error;
    }
  }

  private async modelBinding(input: Fields, listed: boolean) {
    const { provider, model, next, controls } = this.route.modelHost
      ? await this.route.modelHost.bind(input, listed)
      : await this.bindLocal(input);
    const { deepSeek, images, app } = this.route;
    const adapter = configuredModel(provider, model, images, deepSeek);
    return { next, adapter, route: {
      provider, model, app: app.withModel(adapter), requestContext: routeContext(deepSeek, provider, model),
      controls: { ...this.route.controls, reasoningEffort: controls.reasoningEffort },
    }};
  }

  private adoptChoice() {
    const apply = this.nextChoice;
    this.nextChoice = undefined;
    return apply?.();
  }

  flushBlank() { return this.timeline.flushBlank(); }

  selectPreset(id: string) {
    return this.withDirectory(async () => {
      if (!this.timeline.binding) throw new Failure('session/not-found');
      return this.timeline.binding.select(id, () => this.turn > 0 || !!this.work || !!this.maintenance,
        agentPreset => this.event('agent-preset/selected', { agentPreset }));
    });
  }

  private hasPresetTool(name: string) {
    return !this.timeline.binding || this.timeline.binding.tools().includes(name);
  }

  private limitTools(registry: Registry) {
    return this.timeline.binding ? registry.restrict(this.timeline.binding.tools()) : registry;
  }

  private exposeTools(registry: Registry, turn: number) {
    const bindings = this.limitTools(registry);
    if (!this.programsEnabled) return bindings;
    return this.program.registry(bindings, this.route.program, {
      event: (name, data) => this.event(name, data),
      toolContext: texts => this.withDirectory(() => this.enqueueStepInput(this.hookMessage(texts))),
      ...this.route.approval.handlers(this.hookScope(turn), this.route.approvalRequests,
        () => this.route.approvalPolicy ? this.permissions.approval : undefined),
    });
  }

  private async bindLocal(input: Fields) {
    const next = selection(input);
    const {provider,model} = next;
    if (this.route.application!=='acp' || provider!==this.route.provider) throw new Failure('unsupported_provider');
    const opts = provider===member ? this.route.deepSeek.accountConfig : this.route.deepSeek.options;
    return {provider,model,next,controls:readSDKControls(next,provider,model,opts?.thinking==='disabled')};
  }

  private async localOptions() {
    const {provider,model,deepSeek,signal} = this.route;
    const current = currentModelSelection(this.requests) ?? {provider,model,reasoningEffort:this.controls.reasoningEffort};
    const source = provider===member ? deepSeek.account : deepSeek.official;
    const entries = await source?.list(signal).catch(()=>[]);
    return choices(current, entries ?? [], source?.options.thinking==='disabled');
  }

  async attachACP(a:ACPActivation,close:()=>Promise<void>):Promise<Agent> {
    await this.wait();
    await this.timeline.flushBlank();
    const updates = new Updates(a.notify,this.route.images);
    for (const row of await this.timeline.read()) for (const event of rowEvents(row)) updates.replay(event);
    this.updates=updates;
    return {
      options:async()=> (await this.localOptions()).options,
      select:async(key,value)=>{ await this.selectModel((await this.localOptions()).selected(key,value)); },
      prompt:async (blocks,signal)=>{
        const prepared = await this.route.images.prepare(promptBlocks(blocks));
        await this.route.images.publish(prepared.images);
        updates.begin();
        this.promptSignal=signal;
        try {
          await this.admit({id:1,method:'session/prompt',params:{}},
            {id:messageID(),role:'user',content:prepared.content,source:{kind:'user'}});
          await this.wait();
          return updates.finish(signal);
        } finally { this.promptSignal=undefined; }
      },
      close,
    };
  }

  selectModel(input: Fields) {
    return this.withDirectory(async () => {
      const { next, route, adapter } = await this.modelBinding(input, true);
      if (this.maintenance || this.route.childOf) throw new Failure('session/busy');
      if (!isDeepStrictEqual(currentModelSelection(this.requests), next)) {
        await this.event('model/selection', next);
        this.requests.pendingModel = next;
      }
      this.nextChoice = () => {
        Object.assign(this.route, route);
        this.controls = route.controls;
        return adapter;
      };
      if (!this.work) this.adoptChoice();
      this.route.modelHost?.save(next);
      return { selected: next };
    });
  }

  admit(request: Request, message: UserMessage): Promise<void> {
    return this.withDirectory(async () => {
      if (this.route.signal.aborted) throw new Failure('SDK server is shutting down');
      if (this.failure) throw this.failure;
      const admission = this.newEvent('agent/inbox/spliced', nextTurnSplice(this.queue.length, 0, message));
      const receipt = { ...(request.method === 'session/query' ? { kind: 'prompt' } : {}), messageId: message.id };
      try {
        await this.append({ event: admission }, true);
      } catch (error) {
        if (!(error instanceof NativeCreationConflict)) throw error;
        return this.rejectNativeCreation(request, admission, receipt, message, error);
      }
      this.queueAdmitted(message);
      await result(this.write, request.id, receipt);
    });
  }

  private queueAdmitted(message: UserMessage) {
    this.queue.push({ message });
    if (this.maintenance) this.wakeAfterMaintenance = true;
    this.kick();
  }

  scheduleNotice(text:string) {
    return this.withDirectory(()=>this.enqueueStepInput({id:messageID(),role:'user',content:[{type:'text',text}],source:{kind:'schedule'}}));
  }

  receiveSchedule(text: string): Promise<Ack> {
    return this.withDirectory(async()=>{
      this.route.signal.throwIfAborted();
      if(this.failure)throw this.failure;
      const message:UserMessage={id:messageID(),role:'user',content:[{type:'text',text}],source:{kind:'schedule'}};
      const admission=this.newEvent('agent/inbox/spliced',nextTurnSplice(this.queue.length,0,message));
      await this.append({event:admission},true);
      this.queueAdmitted(message);
      return {messageId:message.id,idle:this.wait()};
    });
  }

  // A receipt identifies a queued message, not a completed turn. An
  // already-running agent will drain it. Only wake an idle agent.
  resumeSchedule(id: string) {
    return this.withDirectory(async () => {
      this.route.signal.throwIfAborted();
      if (this.failure) throw this.failure;
      const turn = this.queue.findIndex(({ message }) => message.id === id && message.source.kind === 'schedule');
      const step = this.directory.notices.findIndex(message => message.id === id && message.source.kind === 'schedule');
      if (turn < 0 && step < 0) return;
      if (!this.work && !this.maintenance && !this.children.running.size) {
        const remove = turn >= 0 ? nextTurnSplice(turn, 1) : nextStepSplice(step, 1);
        await this.append({ event: this.newEvent('agent/inbox/spliced', { ...remove, outcome: 'canceled' }) }, true);
        const message = turn >= 0 ? this.queue.splice(turn, 1)[0].message : this.directory.notices.splice(step, 1)[0];
        await this.append({ event: this.newEvent('agent/inbox/spliced', nextTurnSplice(this.queue.length, 0, message)) }, true);
        this.queueAdmitted(message);
      }
      // Return a handle. Awaiting it here would deadlock the session writer.
      return { idle: this.wait() };
    });
  }

  private async rejectNativeCreation(request: Request, admission: SDKEvent, receipt: Fields,
    message: UserMessage, conflict: NativeCreationConflict): Promise<void> {
    const publish = (event: SDKEvent) => {
      this.timeline.bufferNativeEvent(event);
      return this.notify('session.event', { event: this.timeline.external(event) });
    };
    const failedTurn = async () => {
      await publish(admission);
      await result(this.write, request.id, receipt);
      await this.notify('session.status', { status: 'running' });
      const turn = ++this.turn;
      await publish(this.newEvent('turn/start', { turn }));
      await publish(this.newEvent('agent/inbox/spliced', nextTurnSplice(0, 1)));
      await publish(this.newEvent('agent/inbox/spliced', nextTurnSplice(0, 0, message)));
      await publish(this.newEvent('turn/end', { turn, reason: { kind: 'error', error: { code: 'UNKNOWN', message: conflict.message } } }));
      await this.notify('session.status', { status: 'idle' });
    };
    this.work = failedTurn();
    try { await this.work; } finally { this.work = undefined; }
  }

  private kick(): void {
    if (this.work || this.maintenance || this.failure || this.route.signal.aborted) return;
    const first = this.nextTurnInput();
    if (!first && !(this.route.goals.driver && this.goal.armed)) return;
    this.plan.open = first !== undefined;
    this.work = this.drain(first);
    void this.work.catch(() => {}); // Output failures also stop the reader.
  }

  private nextTurnInput(): TurnInput | undefined {
    const { notices } = this.directory;
    const stepCount = notices.length;
    const plan = this.plan.view();
    if (this.queue.length) return { ...this.queue[0], stepCount, plan };
    const message = notices.find(message => message.source.kind === 'user' || validChildSource(message.source));
    // Claim the reserved prefix together with the first step's journal input.
    if (message) return { message, stepCount, steered: true, plan };
  }

  async runOnce(opts: HeadlessOptions, task: string, out: RunOutput) {
    await this.wait();
    if (opts.approval && this.permissions.approval !== opts.approval) {
      await this.event('approval/policy', {policy:opts.approval}, false);
      this.permissions.approval = opts.approval;
    }
    // The wire uses zero-based seq. Do not replay any recovery output.
    await out.begin(this.route.cwd, this.seq);
    if (!out.json) this.preview = out;
    await this.admit({id:1,method:'session/prompt',params:{}},
      { id:messageID(), role:'user',content:[{type:'text', text:task}], source:{kind:'user'} });
    await this.wait();
  }

  async wait(): Promise<void> {
    // A child can wake an idle lead. Re-read both owners after every wait.
    while (this.work || this.maintenance || this.children.running.size) {
      await (this.work ?? this.maintenance ?? Promise.all(this.children.running));
    }
    if (this.failure) throw this.failure;
  }

  async close(): Promise<void> {
    await this.wait().catch(() => {});
    this.titleAbort?.abort();
    await this.titleWork;
    await this.program.close();
    this.route.mcp.forget(this.id);
    try {
      await this.bash.close();
    } finally {
      await this.directoryOperation;
      if (this.directory.notices.length) {
        await this.event('agent/inbox/spliced', nextStepSplice(0, this.directory.notices.length), false).catch(() => {});
      }
      await this.timeline.close();
    }
  }

  executeCompact(request: Request, commandId: string, args: string, hasAttachments: boolean): Promise<void> {
    const busy = Boolean(this.maintenance || this.work);
    const execute = async () => {
      await this.event('command/run', { commandId, name: 'compact', args, source: { kind: 'user' } });
      let outcome: CommandOutcome;
      if (hasAttachments) outcome = { kind: 'error', text: '/compact does not accept attachments' };
      else if (args.trim()) outcome = {kind:'error',text:'Usage: /compact (no arguments)'};
      else if (busy) outcome = { kind: 'error', text: compactBusy };
      else outcome = await this.compactHistory(commandId);
      await this.finishCommand(request, commandId, outcome);
    };
    const execution = execute();
    if (!busy) {
      const release = () => {
        this.maintenance = undefined;
        if (this.wakeAfterMaintenance) {
          this.wakeAfterMaintenance = false;
          this.kick();
        }
      };
      this.maintenance = execution.then(release, release);
    }
    return execution;
  }

  recordFeedback(text?: string, category?: string): Promise<SDKEvent> {
    return this.withDirectory(() => this.event('feedback/record',feedback(text,category)));
  }

  localCommand(request: Request, commandId: string, command: ResolvedCommand, attached: boolean): Promise<void> {
    return this.withDirectory(async () => {
      const { name, args, action, hideInput } = command;
      await this.event('command/run', {commandId, name, ...(hideInput ? {} : {args}), source: {kind:'user'}});
      const finish = (kind: CommandOutcome['kind'], text: string) => this.finishCommand(request,commandId,{kind,text});
      if (attached) return finish('error','/' + name + ' does not accept attachments');
      if (action === 'export') return args.trim()
        ? finish('error','The Web /export command does not accept a path.')
        : finish('success','Session log download requested.');
      if (action !== 'feedback') return finish('error','Unknown command handler.');
      if (!args.trim()) return finish('error','Feedback text is required. Usage: /feedback <text>');
      await this.event('feedback/record',feedback(args));
      return finish('success','Feedback recorded.');
    });
  }

  private async replyCommand(request: Request, commandId: string, outcome: CommandOutcome): Promise<void> {
    const reply = this.timeline.native && outcome.sourceEventSeq !== undefined
      ? { ...outcome, sourceEventSeq: outcome.sourceEventSeq - 1 } : outcome;
    const execution = {commandId, result:reply};
    await result(this.write, request.id, request.method === 'commands/execute' ? execution : {kind:'command',execution});
  }

  private async finishCommand(request: Request, commandId: string, outcome: CommandOutcome): Promise<void> {
    await this.event('command/done', { commandId, ...outcome });
    if (request.method === 'session/query') await this.notify('session.query.completed', {
      commandId, finishReason: outcome.kind === 'success' ? 'completed' : 'error', finalResponse: outcome.text,
    });
    await this.replyCommand(request,commandId,outcome);
  }

  beginInputCommand(commandId: string, name: 'goal' | 'plan', args: string): Promise<SDKEvent> {
    return this.withDirectory(() => this.recordInputCommand(commandId, name, args));
  }

  private recordInputCommand(commandId: string, name: 'goal' | 'plan', args: string): Promise<SDKEvent> {
    return this.event('command/run', { commandId, name, args, source: { kind: 'user' } });
  }

  abortInputCommand(commandId: string): Promise<never> {
    return this.withDirectory(() => this.abortInputCommandLocked(commandId));
  }

  private async abortInputCommandLocked(commandId: string): Promise<never> {
    const text = 'SDK server is shutting down';
    await this.event('command/done', { commandId, kind: 'error', text });
    throw new Failure(text);
  }

  executeGoal(request: Request, commandId: string, args: string, submitted: boolean,
    attachments: UserMessage['content'], error?: string): Promise<void> {
    return this.withDirectory(async () => {
      if (!submitted) await this.recordInputCommand(commandId, 'goal', args);
      if (this.route.signal.aborted) return this.abortInputCommandLocked(commandId);
      if (error) return this.finishCommand(request, commandId, { kind: 'error', text: error });
      if (attachments.length && !['create', 'edit'].includes(goalAction(args).action)) {
        return this.finishCommand(request, commandId, { kind: 'error', text: goalAttachmentError });
      }
      const { outcome, drive, cancel } = await this.goal.command(args, this.route.goals, data => this.event('goal/change', data));
      if (cancel && this.route.goals.driver) this.turnCancellation?.abort();
      let inputId: string | undefined;
      if (attachments.length && outcome.kind === 'success') {
        const message: UserMessage = { id: messageID(), role: 'user', source: { kind: 'user' },
          content: [...attachments, { type: 'text', text: 'Reference attachments for the goal objective.' }] };
        await this.enqueueSDKWork(message);
        inputId = message.id;
      }
      if (drive || inputId) {
        await this.event('command/done', { commandId, ...outcome });
        if (request.method === 'session/query') this.goal.watch(commandId, !!drive, inputId);
        await this.replyCommand(request,commandId,outcome);
      } else await this.finishCommand(request, commandId, outcome);
      if (!this.work) await this.finishGoalQueries();
      if (this.maintenance) this.wakeAfterMaintenance = true;
      this.kick();
    });
  }

  executePlan(request: Request, commandId: string, args: string, submitted: boolean,
    attachments: UserMessage['content'], error?: string): Promise<void> {
    return this.withDirectory(async () => {
      if (!submitted) await this.recordInputCommand(commandId, 'plan', args);
      if (this.route.signal.aborted) return this.abortInputCommandLocked(commandId);
      if (error) return this.finishCommand(request, commandId, { kind: 'error', text: error });
      const text = args.trim(), active = text !== 'off';
      if (!active && attachments.length) {
        return this.finishCommand(request, commandId, { kind: 'error', text: 'Attachments cannot accompany /plan off.' });
      }
      const status = await this.plan.select(active, async selected => {
        await this.commitPlan(selected);
        await this.enqueueStepInput(planNotice(messageID(), selected));
      });
      const response = active
        ? status === 'committed' ? 'Plan mode on. Use /plan off to leave.'
          : 'Entering plan mode (applies from the next step). Use /plan off to leave.'
        : status === 'committed' ? 'Plan mode off.'
          : status === 'cancelled' ? 'Plan mode entry cancelled.'
            : this.plan.active ? 'Leaving plan mode (applies from the next step).' : 'Plan mode is already inactive.';
      const outcome = { kind: 'success', text: response } as const;
      if (!active || !text && !attachments.length) return this.finishCommand(request, commandId, outcome);
      const message: UserMessage = { id: messageID(), role: 'user', source: { kind: 'user' },
        content: [...attachments, ...(text ? [{ type: 'text' as const, text }] : [])] };
      await this.enqueueStepInput(message);
      await this.event('command/done', { commandId, ...outcome });
      if (request.method === 'session/query') this.goal.watch(commandId, false, message.id);
      await this.replyCommand(request,commandId,outcome);
      if (this.maintenance) this.wakeAfterMaintenance = true;
      this.kick();
    });
  }

  private async commitPlan(active: boolean): Promise<void> {
    await this.event('plan/mode', { active });
    this.plan.fold({ active });
  }

  private async enqueueStepInput(message: UserMessage): Promise<void> {
    await this.event('agent/inbox/spliced', nextStepSplice(this.directory.notices.length, 0, message));
    this.directory.notices.push(message);
    this.stepArrival.notify();
  }

  private async enqueueSDKWork(message: UserMessage): Promise<void> {
    const written = this.event('agent/inbox/spliced', nextTurnSplice(this.queue.length, 0, message));
    this.queue.push({ message, receipt: written.then(() => {}) });
    await written;
  }

  private finishGoalQueries(): Promise<void[]> {
    return Promise.all(this.goal.completedQueries().map(completion => this.notify('session.query.completed', completion)));
  }

  executePermission(request: Request, commandId: string, args: string, hasAttachments: boolean): Promise<void> {
    return this.withDirectory(async () => {
      await this.event('command/run', { commandId, name: 'permission', args, source: { kind: 'user' } });
      if (hasAttachments) {
        return this.finishCommand(request, commandId, { kind: 'error', text: '/permission does not accept attachments' });
      }
      const name = args.trim();
      const config = this.route.permissions;
      const state = this.permissions;
      const sandbox = state.sandbox ?? config.mode ?? 'danger-full-access';
      const approval = state.approval ?? this.route.approvalPolicy ?? 'ask';
      const current = currentPreset(config, {sandbox, approval, preset:state.preset});
      const names = [...(config.presets?.keys() ?? [])].join(', ');
      if (!name) return this.finishCommand(request, commandId, {
        kind:'success', text:'current preset ' + (current ?? '') + ' (available: ' + names + ')',
      });
      const spec = config.presets?.get(name);
      if (!spec) return this.finishCommand(request, commandId, {
        kind:'error', text:'unknown preset "' + name + '" (available: ' + names + ')',
      });
      if (name !== current) {
        await this.event('permission/preset', { preset: name });
        state.preset = name;
      }
      if (spec.sandbox !== sandbox) {
        if (this.bash.hasActivity()) {
          const text = `cannot change sandbox mode from "${sandbox}" to "${spec.sandbox}" while persistent terminal sessions are open or being created; wait for creation to settle and close them first`;
          await this.event('command/done', { commandId, kind: 'error', text });
          throw new Failure(text);
        }
        await this.event('sandbox/mode', { mode: spec.sandbox });
        state.sandbox = spec.sandbox;
      }
      if (spec.approval !== approval) {
        const text = `The user changed the approval policy from "${approvalNoticeName(approval)}" to "${approvalNoticeName(spec.approval)}".`;
        const notices = this.directory.notices;
        const notice: UserMessage = { id: messageID(), role: 'user', content: [{ type: 'text', text }], source: { kind: 'user-approval' } };
        await this.append({
          event: this.newEvent('approval/policy', { policy: spec.approval }),
          afterUser: [this.newEvent('agent/inbox/spliced', nextStepSplice(notices.length, 0, notice))],
        }, true);
        state.approval = spec.approval;
        notices.push(notice);
        this.stepArrival.notify();
      }
      return this.finishCommand(request, commandId, { kind: 'success', text: 'preset ' + name });
    });
  }

  private async readSurface() {
    return buildSDKSurface(await this.readSurfaceRows());
  }

  private async readSurfaceRows() {
    await this.writes;
    return this.timeline.read(false);
  }

  private async replayRecords() {
    return this.timeline.native ? [] : this.route.app.replay(this.id);
  }

  private async projectedMessages(): Promise<Message[]> {
    const { nodes } = await this.readSurface();
    const messages: Message[] = [];
    let index = 0;
    for (const record of await this.replayRecords()) {
      if (record.sdkMessageId) continue;
      while (index < nodes.length && nodes[index].afterRevision < record.revision) messages.push(nodes[index++].message);
      messages.push(...record.messages);
    }
    for (; index < nodes.length; index++) messages.push(nodes[index].message);
    return messages;
  }

  private async pruneResults(nodes: SurfaceNode[]): Promise<boolean> {
    const policy = this.route.pruner;
    if (!policy) return false;
    let changed = false;
    for (const node of nodes) {
      this.route.signal.throwIfAborted();
      if (!node.toolResult) continue;
      const data = pruneToolResult(node.toolResult, policy);
      if (!data) continue;
      const seq = node.seq;
      const prune = this.newEvent('compaction/prune', {
        shadowedRange: { start: seq, end: seq }, shadowedSeqs: [seq], shadowedTokenCount: node.structuralTokens,
      });
      const replacement = this.newEvent('tool/result', data, Date.now(), seq);
      replacement.surfaceOp = { op: 'replace', startSeq: seq, endSeq: seq };
      await this.append({ event: prune, afterUser: [replacement] }, true);
      this.compacted = true;
      this.visibleRules = undefined;
      this.skillHistory = undefined;
      this.requests.seriesPending = true;
      changed = true;
    }
    return changed;
  }

  private jobHost(): JobHost {
    return {
      id: this.id,
      directory: () => this.withDirectory(async () => ({
        cwd: this.directory.current, mode: this.permissions.sandbox ?? this.route.permissions.mode ?? 'danger-full-access',
        roots: this.route.permissions.additionalRoots ?? [],
      })),
      record: (type, data) => this.event(type, data),
      approve: (callId, reason, signal) => this.route.approval.ask({sessionId:this.id, toolName:this.route.jobs.config.power?'pwsh':'bash', callId, reason},
        this.route.approvalRequests, this.route.approvalPolicy ? this.permissions.approval ?? this.route.approvalPolicy : undefined,
        signal, (type, data) => this.event(type,data)),
      onInput: release => {
        const check = () => { if (this.directory.notices.some(m => m.source.kind === 'user')) release(); };
        const off = this.stepArrival.subscribe(check);
        check();
        return off;
      },
      deliver: (text, summary) => this.withDirectory(async () => {
        if (this.route.signal.aborted) return undefined;
        const message: UserMessage = {id:messageID(), role:'user', content:[{type:'text',text}],source:{kind:'tool-jobs',form:'notice',summary}};
        const cfg=this.route.jobs.config;
        if(cfg.completionDelivery==='wakeup'&&!this.work&&!this.maintenance&&(!cfg.maxConsecutiveWakes||this.jobWakes<cfg.maxConsecutiveWakes)){
          await this.enqueueSDKWork(message);
          this.jobWakes++;
          this.kick();
        } else await this.enqueueStepInput(message);
        this.jobPending.add(message.id);
        return message.id;
      }),
      withdraw: id => this.withDirectory(async () => {
        const index = this.directory.notices.findIndex(m => m.id === id && m.source.kind === 'tool-jobs');
        const pending = this.jobPending.delete(id);
        if (index < 0) return pending;
        await this.event('agent/inbox/spliced',{...nextStepSplice(index,1),outcome:'canceled'});
        this.directory.notices.splice(index,1);
        return true;
      }),
    };
  }

  private imageTool() {
    const { images, provider, model, deepSeek } = this.route;
    return readImageTool(images, model, usingMessages(provider) && sdkImagePolicy(routeCatalog(deepSeek, provider), model) !== undefined,
      () => this.directory.current);
  }

  private sessionTools(source?: UserMessage['source'], question = '') {
    const root = this.route.parent ?? this;
    const controls = this.route.childControls && this.timeline.native && process.env.DSH_PROFILE !== 'status-only'
      ? [root.children.list(root.id, !!this.route.childQuery, this.route.childLimit, () => !!root.work, session => !!session.work),
        this.stepArrival.tool(() => this.directory.notices.length > 0),
        messageTool((address, text, signal) => this.sendMessage(address, text, signal))] : [];
    if (controls.length && this.route.childControls?.interrupt) controls.push(interruptTool(address => this.interruptAgent(address)));
    const board = root.board;
    if (board?.enabled && this.route.team?.tools && process.env.DSH_PROFILE !== 'status-only') {
      for (const spec of teamSpecs) {
        controls.push(checkedTool(spec, (args, signal) => root.withDirectory(async () => {
          if (root !== this && root.children.live.get(this.id) !== this) return agentError('UNAUTHORIZED', 'inactive sender');
          const resolve = (address: string) => {
            if (address === 'lead' || address === root.id) return { id: root.id, name: 'lead' };
            const member = root.children.catalog.find(m => m.name === address || m.id === address);
            if (member?.mode === 'continuable') return { id: member.id, name: member.name };
          };
          return board.run({ id: this.id, name: this.route.childName ?? 'lead' }, spec.name, args,
            resolve, signal, (type, data) => root.event(type, data));
        })));
      }
    }
    if (root === this && this.route.plugins && !this.route.desktop?.disabled.has('tool-plugin-manager') && (this.route.application==='sdk'||process.env.DSH_LESSON_PLUGIN_TOOL === '1') && process.env.DSH_PROFILE !== 'status-only' &&
        (process.env.DSH_LESSON_HMR !== '1' || this.route.plugins.manager.moduleActive('@deepseek-ai/dsh-plugin-manager/tools'))) {
      controls.push(pluginTool(this.route.plugins,
        () => (this.permissions.sandbox ?? this.route.permissions.mode ?? 'danger-full-access') === 'danger-full-access',
        (callId, reason, signal) => this.route.approval.ask({sessionId:this.id, toolName:'plugin_manager', callId, reason},
          this.route.approvalRequests, this.route.approvalPolicy ? this.permissions.approval ?? this.route.approvalPolicy : undefined,
          signal, (type, data) => this.event(type,data))));
    }
    controls.push(...this.route.web.tools(this.route.provider, question));
    if (this.route.desktop && process.env.DSH_PROFILE !== 'status-only') {
      const {disabled, maxFiles} = this.route.desktop;
      if (!disabled.has('present')) controls.push(presentTool(()=>this.directory.current, maxFiles));
      if (!disabled.has('tool-cordis') && !disabled.has('cordis-host-runner')) {
        controls.push(inspectTool(()=>this.requests.header?.tools??[], this.route.entries??[]));
      }
      if (this.route.scheduler && !disabled.has('tool-schedule')) {
        controls.push(...scheduleTools(this.route.scheduler,this.id,()=>this.directory.current,!!this.route.childOf));
      }
    }
    const archive = this.route.spills;
    const archiveDir = archive ? (file: string) => archive.readDirectory(this.id, file) : undefined;
    if (this.route.search && process.env.DSH_PROFILE !== 'status-only') {
      controls.push(...searchTools(this.route.search, () => this.directory.current, archiveDir));
    }
    if (this.route.tasks && this.hasPresetTool('todo_write')) {
      controls.push(todoTool(this.route.tasks, todos => this.event('todo/write', {todos})));
    }
    if (this.route.skills) {
      controls.push(this.route.skills.tool(() => this.directory.current));
    }
    if (this.route.subagents && this.timeline.native && process.env.DSH_PROFILE !== 'status-only') {
      if (this.route.workflow.enabled) controls.push(workflowTool(this.route.workflow,{
        nested:this.programsEnabled,
        jobs:this.route.jobs,host:this.jobHost(),shutdown:this.route.signal,
        event:(kind,data)=>this.event(kind,data),
        start:(name,req,signal)=>this.startMember(name,req,signal),
      }));
      if (this.member?.schema) controls.push(capture(this.member.schema));
      for (const provider of this.route.childProviders) {
        controls.push(this.children.tool(provider, (task, name, publish, signal) =>
          root.withDirectory(() => this === root
            ? this.spawnChild(task, name, publish, signal, provider)
            : this.withDirectory(() => this.spawnChild(task, name, publish, signal, provider)))));
      }
    }
    // Each child owns its directory and file observations.
    const cfg = this.route.fileConfig;
    if (this.route.childOf && (!cfg || process.env.DSH_PROFILE === 'status-only')) return controls;
    const image = this.imageTool();
    const tools = cfg && !cfg.readImage ? controls : [image, ...controls];
    if (cfg) tools.push(...this.files.tools(this.route.files, cfg, !!this.route.observeFiles, () => ({
      cwd: this.directory.current, readOnly: this.readOnlyPath(), additional: this.route.permissions.additionalRoots,
    }), path => this.route.skills?.observe(path), archiveDir,
      this.route.oneShot||this.route.application==='acp'||this.route.application==='sdk'?this.permitFile.bind(this):undefined));
    if (this.route.childOf) {
      if (!process.env.DSH_PROFILE) delete image.definition.function.parameters.additionalProperties;
      return tools;
    }
    if (!process.env.DSH_PROFILE) {
      delete image.definition.function.parameters.additionalProperties;
      tools.push(...this.route.jobs.tools(this.jobHost()));
      if (!this.route.jobs.config.disabledPersistent) tools.unshift(this.bash.tool(() => this.withDirectory(async () => ({
        cwd: this.directory.current, mode: this.permissions.sandbox ?? this.route.permissions.mode ?? 'danger-full-access',
      })), this.route.permissions.additionalRoots ?? []));
    }
    if (this.route.askUser) tools.push(this.route.hostRequests.tool(this.id, this.route.answerQuestions, this.route.questionTimeout));
    if (this.route.goals.tools) tools.push(...this.goal.tools(this.route.goals, source,
      data => this.event('goal/change', data), messageID, operation => this.withDirectory(operation)));
    return tools;
  }

  private async startMember(name:string,req:AgentRequest,signal:AbortSignal){
    const root=this.route.parent??this;
    if (req.model!==undefined && !req.model.trim() || req.provider!==undefined && req.provider!==this.route.provider)
      throw new Failure('provider_transport');
    const reservation=this.children.reserveAutoName();
    if (typeof reservation==='string') throw new Failure('subagent_start_failed');
    const entry:Member={signal,schema:req.schema,model:req.model};
    const task={name:undefined,prompt:req.prompt,description:name+' child '+req.seq};
    const launch=()=>this.spawnChild(task,reservation.name,()=>reservation.finish(true),signal,'spawn',entry);
    try {
      await root.withDirectory(()=>root===this ? launch() : this.withDirectory(launch));
    } finally {reservation.finish(false)}
    const child=entry.child;
    if (!child?.settled) throw new Failure('subagent_start_failed');
    const result=child.settled.then(()=>{
      const end=child.childResult;
      const completed=end.reason==='completed' && (!entry.schema || entry.captured!==undefined);
      return {completed,value:entry.schema ? entry.captured : end.answer??''};
    });
    return {id:child.id,result};
  }

  private async spawnChild(task: ChildTask, name: string, publish: () => void, signal: AbortSignal, provider: ChildProvider, member?:Member) {
    if (signal.aborted) throw new Failure('ABORTED');
    const root = this.route.parent ?? this;
    const depth = depthOf(this.route.childName) + 1;
    const maxDepth = this.route.depth[provider] ?? this.route.depth.shared ?? 1;
    if (maxDepth >= 0 && depth > maxDepth) return agentError('DEPTH_EXCEEDED', 'subagent depth ' + depth + ' exceeds maxDepth ' + maxDepth);
    const path = childPath(this.route.childName, name);
    if (root !== this && root.children.live.get(this.id) !== this) return agentError('UNAUTHORIZED', 'inactive sender');
    if (root.children.live.size >= this.route.childLimit) {
      return { code: 'ACTIVATION_LIMIT_REACHED', [toolDetails]: { errorName: 'SubagentError' },
        text: 'Error: subagent limit reached (active child limit: ' + this.route.childLimit + '); wait for an existing child to finish or complete this work with the current agents' };
    }
    const delegated = delegationSettings(this.route.permissions, this.permissions, this.route.approvalPolicy);
    const id = randomUUID();
    const prefix = provider === 'fork' ? completedTurnPrefix(await this.committedForkSource(),
      this.route.sessionStorage.compression === 'zstd', task.description) : undefined;
    const model=member?.model??this.route.model;
    const adapter=model===this.route.model?undefined:configuredModel(this.route.provider,model,this.route.images,this.route.deepSeek);
    const requestContext=adapter?routeContext(this.route.deepSeek,this.route.provider,model):this.route.requestContext;
    const child = await Session.open(id, {
      ...this.route, model, requestContext, app: this.route.app.withoutTools(adapter), cwd: this.directory.current, childOf: this.id, childName: path, parent: root, childProvider: provider,
    }, this.write, false, undefined, undefined, prefix);
    let started = false;
    try {
      if (!child.timeline.native || !child.timeline.createdAt) throw new Failure('invalid_session');
      const descriptor = { version: 3, mode: 'continuable', label: task.description };
      const first = prefix?.first ?? await child.event('subagent/descriptor', { ...descriptor, provider }, false);
      const selected = await child.event('model/selection', { provider: this.route.provider, model }, false);
      const seed = [first, selected];
      for (const fact of delegated) {
        seed.push(await child.event(fact.type, fact.data, false));
        foldPermission(child.permissions, fact, true);
      }
      const message = childInput(messageID(), this.id, task.prompt, this.route.childName);
      const input = await child.event('agent/inbox/spliced', nextTurnSplice(0, 0, message), false);
      const catalog = await this.event('subagent/catalog', { ...descriptor, childId: id,
        childCreatedAt: child.timeline.createdAt, name }, false);
      publish();
      root.children.catalog.push({ id, owner: this.id, createdAt: child.timeline.createdAt, name: path, label: task.description, mode: descriptor.mode });
      await this.write({ jsonrpc: '2.0', method: 'subagent.started', params: { parentSessionId: this.id, childSessionId: id } });
      for (const event of seed) await child.notify('session.event', { event: child.timeline.external(event) });
      await this.notify('session.event', { event: this.timeline.external(catalog) });
      await child.notify('session.event', { event: child.timeline.external(input) });
      child.queue.push({ message });
      if(member){child.member=member;member.child=child}
      root.activateChild(child, path);
      started = true;
      return activation(path);
    } finally {
      if (!started) { root.children.live.delete(id); await child.close(); }
    }
  }

  private async permitFile(toolName:string,callId:string,args:Fields,signal:AbortSignal,current:()=>ProjectAccess) {
    const access=current();
    const {sandbox_permissions:mode,justification:why}=args;
    const fail=(code:string,message:string)=>gateError('SandboxEscalationError','SANDBOX_ESCALATION_'+code,message);
    if (mode!==undefined && mode!=='workspace-write' && mode!=='danger-full-access'||why!==undefined && typeof why!=='string')
      return fail('INVALID_ARGUMENT','invalid escalation: invalid permission or justification');
    if (mode===undefined) {
      if (why?.trim()) return fail('INVALID_ARGUMENT','invalid escalation: justification is only valid together with sandbox_permissions');
      return access;
    }
    const standing=this.permissions.sandbox??this.route.permissions.mode;
    if (standing===mode) return access;
    if (!why?.trim()) return fail('INVALID_ARGUMENT','invalid escalation: sandbox_permissions requires a justification');
    if (standing==='danger-full-access') return access;
    const reply=await this.route.approval.ask({sessionId:this.id,toolName,callId,reason:why},
      this.route.approvalRequests,this.route.approvalPolicy?this.permissions.approval??this.route.approvalPolicy:undefined,
      signal,(type,data)=>this.event(type,data));
    if (reply?.code==='APPROVAL_REJECTED')
      return fail('REJECTED','the user rejected escalating this operation to "'+mode+'"; it stays denied, so stop and explain instead of working around it');
    if (reply?.code==='APPROVAL_CANCELLED') return fail('CANCELLED','approval for escalating to "'+mode+'" was cancelled');
    if (reply) return fail('UNAVAILABLE','sandbox escalation to "'+mode+'" requires approval, but no approval channel is available');
    const next=current();
    if (next.cwd!==access.cwd || signal.aborted) return fail('CANCELLED','the workspace or turn changed while waiting for permission');
    if (this.route.parent?.readOnlyPath()) return next;
    return {...next,readOnly:false,additional:mode==='danger-full-access'?[...next.additional??[],parsePath(next.cwd).root]:next.additional};
  }

  private readOnlyPath(): boolean {
    const root = this.route.parent ?? this;
    let current: Session = this;
    while (current !== root) {
      if ((current.permissions.sandbox ?? current.route.permissions.mode) === 'read-only') return true;
      current = root.children.live.get(current.route.childOf!) ?? root;
    }
    return (root.permissions.sandbox ?? root.route.permissions.mode) === 'read-only';
  }

  private controlIdentity(): string | undefined {
    if (!this.route.childControls || !this.timeline.native) return;
    return controlIdentity(this.route.childName, (this.route.parent ?? this).board?.enabled);
  }

  private activateChild(child: Session, name: string) {
    this.children.live.set(child.id, child);
    child.kick();
    if (!child.work) throw new Failure('ABORTED');
    child.settled = this.finishChild(child, name);
    this.children.track(child.settled, () => { this.failure ??= new Failure('session_io'); });
  }

  private interruptAgent(address: string): ToolResult {
    const root = this.route.parent ?? this;
    if (address !== 'lead' && !this.route.childQuery) return agentError('SUBAGENT_CONTROL_QUERY_UNAVAILABLE',
      'listing subagents requires the sessionQuery service (load @deepseek-ai/dsh-session-query)');
    const entry = root.children.catalog.find(m => m.name === address || m.id === address);
    if (!entry && address.includes('/')) return agentError('AGENT_NAME_NOT_FOUND',
      'agent name ' + JSON.stringify(address) + ' was not found in this subagent tree; use list_agents to see the names');
    const id = address === 'lead' ? root.id : entry?.id ?? address;
    if (id === this.id) return agentError('UNAUTHORIZED', 'agent ' + JSON.stringify(id) + ' cannot interrupt itself');
    const child = root.children.live.get(id);
    if (child && this !== root && !child.route.childName?.startsWith(this.route.childName + '/')) return agentError('UNAUTHORIZED', 'subagent ' + JSON.stringify(id) +
      ' is not a live descendant of agent ' + JSON.stringify(this.id));
    child?.turnCancellation?.abort();
    return { text: 'interrupt requested for agent ' + address };
  }

  private async sendMessage(address: string, text: string, signal: AbortSignal): Promise<ToolResult> {
    const root = this.route.parent ?? this;
    const message = childRelay(messageID(), this.id, this.route.childName ?? 'lead', text);
    const accepted = { text: 'message delivered to agent ' + address };
    for (;;) {
      const result = await root.withDirectory(async (): Promise<ToolResult | { closing: Promise<void> }> => {
        if (signal.aborted || root.route.signal.aborted) return toolAborted;
        if (this !== root && root.children.live.get(this.id) !== this) return agentError('UNAUTHORIZED', 'inactive sender');
        if (address !== 'lead' && !this.route.childQuery) return agentError('SUBAGENT_CONTROL_QUERY_UNAVAILABLE',
          'listing subagents requires the sessionQuery service (load @deepseek-ai/dsh-session-query)');
        const self = agentError('UNAUTHORIZED', 'send_message requires another agent in the subagent tree');
        if (address === 'lead' || address === root.id) {
          if (root === this) return self;
          await root.enqueueStepInput(message);
          this.omitClosing = this.route.childOf === root.id;
          if (root.maintenance) root.wakeAfterMaintenance = true;
          root.kick();
          return accepted;
        }
        const member = root.children.catalog.find(m => m.name === address || m.id === address);
        if (!member) return address.includes('/')
          ? agentError('AGENT_NAME_NOT_FOUND', 'agent name ' + JSON.stringify(address) + ' was not found in this subagent tree; use list_agents to see the names')
          : agentError('NOT_RESUMABLE', 'subagent ' + JSON.stringify(address) + ' is unavailable');
        if (member.issue) return agentError('NOT_RESUMABLE', 'subagent ' + JSON.stringify(member.id) + ' is unavailable');
        if (member.id === this.id) return self;
        const child = root.children.live.get(member.id);
        if (!child) {
          const failure = await root.reopenChild(member, message, signal);
          if (!failure && this.route.childOf === member.id) this.omitClosing = true;
          return failure ?? accepted;
        }
        if (!child.work) return { closing: child.settled! };
        await child.withDirectory(async () => {
          await child.enqueueStepInput(message);
          child.kick();
        });
        if (this.route.childOf === member.id) this.omitClosing = true;
        return accepted;
      });
      if (!('closing' in result)) return result;
      // Settlement must be able to take the parent queue before we retry.
      await result.closing;
    }
  }

  private async reopenChild(entry: ChildEntry, message: UserMessage, signal: AbortSignal): Promise<ToolResult | undefined> {
    const { id, name } = entry;
    const unavailable = agentError('NOT_RESUMABLE', 'subagent ' + JSON.stringify(id) + ' is unavailable');
    if (entry.mode !== 'continuable' || !Number.isSafeInteger(entry.createdAt) || entry.createdAt < 1) return unavailable;
    if (this.children.live.size >= this.route.childLimit) return agentError('ACTIVATION_LIMIT_REACHED',
      'subagent limit reached (active child limit: ' + this.route.childLimit + '); wait for an existing child to finish or complete this work with the current agents');
    let child: Session | undefined;
    let started = false;
    try {
      child = await Session.open(id, {
        ...this.route, app: this.route.app.withoutTools(), cwd: this.directory.current, childOf: entry.owner ?? this.id, childName: name,
        parent: this,
      }, this.write, true, undefined, entry);
      if (signal.aborted || this.route.signal.aborted) return toolAborted;
      const input = await child.event('agent/inbox/spliced', nextStepSplice(child.directory.notices.length, 0, message), false);
      child.directory.notices.push(message);
      await this.write({ jsonrpc: '2.0', method: 'subagent.started', params: { parentSessionId: entry.owner ?? this.id, childSessionId: id } });
      await child.notify('session.event', { event: child.timeline.external(input) });
      this.activateChild(child, name);
      started = true;
    } catch { return unavailable; }
    finally {
      if (!started && child) { this.children.live.delete(id); await child.close(); }
    }
  }

  private async finishChild(child: Session, name: string) {
    let result: ChildResult;
    try {
      try {
        do { await child.wait(); await this.directoryOperation; } while (child.work);
      } finally { await child.close(); }
      child.childHook('SubagentStop');
      result = child.childResult;
    } catch { result = { reason: 'error' }; }
    if (this.route.signal.aborted) return;
    // Serialize settlement with admission and turn claims. Keep the child
    // in the wait set through handoff to a potentially new lead drain.
    await this.withDirectory(async () => {
      if (this.route.signal.aborted) return;
      this.children.live.delete(child.id);
      const parent = child.route.childOf === this.id ? this : this.children.live.get(child.route.childOf!);
      if (parent && !child.member) {
        const notify = async () => {
          if (parent !== this && !parent.work) return;
          const notice = childNotice(messageID(), child.id, name, result, child.omitClosing);
          if (parent.work) await parent.enqueueStepInput(notice);
          else await parent.enqueueSDKWork(notice);
          if (parent.maintenance) parent.wakeAfterMaintenance = true;
          parent.kick();
        };
        if (parent === this) await notify();
        else await parent.withDirectory(notify);
      }
      await this.write({ jsonrpc: '2.0', method: 'subagent.finished', params: {
        parentSessionId: child.route.childOf, childSessionId: child.id, agentId: child.id, provider: child.route.childProvider,
        status: result.reason === 'completed' ? 'ok' : 'error', stopReason: result.reason,
        ...(result.answer ? { lastAssistantMessage: [{ type: 'text', text: result.answer }] } : {}),
      } });
    });
  }

  private async prepareRequest(tools: readonly ToolDefinition[], at: StepBoundary): Promise<SDKRequestInput> {
    if (this.route.signal.aborted) throw new Failure('provider_transport');
    const state = this.requests;
    const context = this.route.requestContext;
    const ds = this.route.deepSeek;
    const defaults = routeDefaults(ds,context.provider,context.model);
    const header = requestHeader(context, this.controls, tools, defaults.limit,defaults.effort);
    const reason = headerReason(state, header);
    let developer: Message | undefined;
    if (reason) {
      const event = this.newEvent('request/header', { header, reason, ...(state.seriesPending && reason !== 'series' ? { startsSeries: true } : {}) });
      const changes = state.header ? toolChanges(state.header.tools ?? [], header.tools ?? []) : [];
      const update = changes.length ? this.newEvent('developer/message', {
        ...at, ...(changes.some(change => change.type === 'tool-addition') ? { headerSeq: event.seq } : {}),
        message: { id: messageID(), role: 'developer', content: changes, source: { kind: 'tool-registry' } },
      }) : undefined;
      await this.append(update ? { event, afterUser: [update] } : { event }, true);
      acceptHeader(state, header);
      state.toolHistory.header(event.seq, header.tools ?? [], !!state.seriesPending);
      if (update) {
        const entry = readDeveloper(update);
        state.toolHistory.admit(update, entry);
        developer = entry.message;
      }
    }
    if (!isDeepStrictEqual(state.context, context)) {
      await this.event('request/context', context);
      state.context = context;
    }
    await this.ensureTitle(header.config);
    state.emitted = true;
    state.seriesPending = undefined;
    return { observe:this.preview?.stream, extensions: this.extensions, controls: header.config, toolHistory: state.toolHistory.snapshot(), developer };
  }

  private readonly extensions = (endpoint: string) => this.delivery.prepare(endpoint, async throughSeq => {
    if (!this.route.signal.aborted) {
      await this.event(deliveryAccepted, { sessionId: this.id, sessionFormatVersion: 4, throughSeq });
    }
  });

  private async ensureTitle(active: { provider: string; model: string }) {
    const { titles: config } = this.route;
    const first = this.titles.next(config);
    if (!first) return;
    const messageSeqs = [first.seq];
    if (first.title) await this.event('session/title', { title: first.title, messageSeqs, source: { kind: 'fallback' } });
    const previous = this.titles.current;
    const policy = config.llm;
    if (!policy || !first.input || this.route.childProvider) return;
    const route = { provider: policy.provider ?? active.provider, model: policy.model ?? active.model };
    if (!usingMessages(route.provider)) return;
    let model: Model;
    try {
      model = configuredModel(route.provider, route.model, this.route.images, this.route.deepSeek);
    } catch { return; }
    if (!(model instanceof DeepSeekMessages)) return;
    const system = titleSystem(policy);
    const message = { id: messageID(), role: 'user', source: { kind: 'dsh-session-title-llm' },
      content: [{ type: 'text', text: first.input }] };
    await this.event('session/title-llm-request', { titleProvider, messageSeqs, route, system, messages: [message],
      maxTokens: policy.maxOutputTokens, reasoningEffort: 'off' });
    this.titleAbort = new AbortController();
    const signal = AbortSignal.any([this.route.signal, this.titleAbort.signal, AbortSignal.timeout(policy.timeoutMs)]);
    this.titleWork = model.generateTitle(system, first.input, signal, policy.maxOutputTokens, policy.timeoutMs, this.id, this.extensions)
      .then(async answer => {
        if (answer.tool_calls?.length || answer.maxTokensReached) return;
        const blocks = answer.assistant_blocks ?? [];
        if (blocks.some(b => b.type === 'tool_use')) return;
        const title = parseTitle(blocks.filter(b => b.type === 'text').map(b => b.text).join(' '), config.maxTitleBytes);
        if (!title || signal.aborted || this.titles.current !== previous) return;
        await this.event('session/title', { title, messageSeqs, source: { kind: 'provider', provider: titleProvider, model: route } });
      }).catch(() => { /* The local title is already durable. Only append() may mark the session failed. */ });
  }

  private async recordImageOffload(count: number, summaryCut?: number): Promise<void> {
    const signal = this.route.signal;
    if (signal.aborted) throw new Failure('provider_transport');
    const { nodes } = await this.readSurface();
    if (summaryCut !== undefined && summaryCut > nodes.length) throw new Failure('session_corrupt');
    const targets = imageOffloadTargets(summaryCut === undefined ? nodes : nodes.slice(0, summaryCut), count);
    if (signal.aborted) throw new Failure('provider_transport');
    await this.event('image/offload', { targets });
    this.offloaded = true;
    this.requests.seriesPending = true;
  }

  private async compactHistory(owner: string | number, plan?: {
    surface: ReturnType<typeof buildSDKSurface>; cut: number;
  }): Promise<CommandOutcome> {
    const compactionId = randomUUID();
    const life: CompactLifetime = typeof owner === 'string'
      ? { compactionId, sourceCommandId: owner, turn: null }
      : { compactionId, turn: owner };
    let start: SDKEvent | undefined;
    try {
      const { nodes, openCompaction, answeredRoute } = plan?.surface ?? await this.readSurface();
      if (openCompaction) return { kind: 'error', text: compactBusy };
      const cut = plan?.cut ?? compactCut(nodes);
      if (!cut) return { kind: 'success', text: 'No compactable history yet.' };
      if ((await this.replayRecords()).some(record => !record.sdkMessageId)) throw new Failure('legacy_history');
      start = await this.event('compaction/start', life);
      const first = compactionStart(nodes);
      const prefix = nodes.slice(first, cut);
      const input: Message[] = [...nodes.slice(0, cut).map(node => node.message), { role: 'user', content: compactInstruction }];
      const last = answeredRoute?.provider && answeredRoute.model ? answeredRoute : this.requests.header?.config;
      const { provider, model } = last?.provider && last.model ? last : this.route;
      const alternate = provider !== this.route.provider || model !== this.route.model;
      if (provider !== this.route.provider && usingMessages(provider)) {
        await this.route.modelHost?.directory(provider);
      }
      const summaryRoute = alternate ? configuredModel(provider, model, this.route.images, this.route.deepSeek) : undefined;
      const previous = this.requests.header?.config;
      const effort = previous?.provider === provider && previous.model === model ? previous.reasoningEffort
        : usingMessages(provider) ? routeDefaults(this.route.deepSeek,provider,model).effort : undefined;
      const tools = [...this.sessionTools(), ...this.route.mcp.tools(this.id)];
      const answer = await completeWithImageOffload(input,
        () => this.route.app.summarize(input, this.route.signal, summaryRoute, {
          tools, controls: { reasoningEffort: effort }, toolHistory: this.requests.toolHistory.snapshot(), sessionId: this.id, extensions: this.extensions,
          active: this.requests.header
            ? (this.requests.header.tools ?? []).map(definition => ({ type: 'function', function: definition }))
            : this.timeline.binding ? this.exposeTools(this.route.app.bindings(tools), this.turn).definitions(true) : undefined,
        }),
        count => this.recordImageOffload(count, cut), this.route.signal);
      this.route.signal.throwIfAborted();
      const price = requestTokenEstimator(provider, this.route.images, sdkImagePolicy(routeCatalog(this.route.deepSeek, provider), model));
      const routeTokens = prefix.reduce((total, node, index) => total + price({ ...node, message: input[first + index] }), 0);
      const { data, checkpoint, replacement, seqs, tokens } = prepareCheckpoint(prefix, routeTokens, answer, life, messageID(), provider, model);
      const summary = this.newEvent('compaction/summary', data);
      const removed = this.newEvent('user/message', checkpoint);
      removed.surfaceOp = replacement;
      removed.sourceEventSeqs = [start.seq, summary.seq, ...seqs];
      await this.append({
        event: summary,
        afterUser: [removed, this.newEvent('compaction/end', life)],
      }, true);
      this.compacted = true;
      this.visibleRules = undefined;
      this.skillHistory = undefined;
      this.system.rebuild = true;
      this.requests.seriesPending = true;
      if (seqs.includes(this.directory.reportedSeq ?? 0)) {
        this.directory.reported = undefined;
        this.directory.reportedSeq = undefined;
      }
      return { kind: 'success', text: `Compacted ${seqs.length} history items (~${tokens} tokens).`, sourceEventSeq: summary.seq };
    } catch (error) {
      if (start) await this.event('compaction/end', { ...life, error: reason(error) });
      return { kind: 'error', text: this.route.signal.aborted ? 'Compaction cancelled.' : compactFailed };
    }
  }

  private async compactBeforeStep(turn: number): Promise<Message[] | undefined> {
    const previous = this.requests.header;
    const { provider, model, contextWindow } = this.route.requestContext;
    if (!previous || contextWindow === undefined) return;
    const switching = previous.config.provider !== provider || previous.config.model !== model;
    const header = switching ? {
      tools: previous.tools,
      config: { provider, model, ...this.controls, maxTokens: this.controls.maxTokens ??
        (previous.adapterDefaults?.maxTokens ? undefined : previous.config.maxTokens) ?? routeDefaults(this.route.deepSeek,provider,model).limit },
    } : previous;
    const unavailable = (detail: string) => {
      if (switching) throw new ProviderFailure('MODEL_SWITCH_COMPACTION_FAILED',
        `Cannot switch to ${provider}/${model}: context compaction failed: ${detail}. The previous request model is preserved.`);
    };
    const budget = pressureBudget(this.route.pressure, contextWindow, header.config.maxTokens ?? 0);
    if (!budget) {
      unavailable('invalid context budget');
      return;
    }
    let changed = false;
    let pruningChecked = false;
    const price = requestTokenEstimator(header.config.provider, this.route.images, sdkImagePolicy(routeCatalog(this.route.deepSeek, header.config.provider), header.config.model));
    for (let attempt = 0; ;) {
      const rows = await this.readSurfaceRows();
      const surface = buildSDKSurface(rows);
      if (measurePressure(rows, header, surface.nodes, price) < budget.threshold) break;
      if (!pruningChecked) {
        pruningChecked = true;
        if (await this.pruneResults(surface.nodes)) {
          changed = true;
          continue;
        }
      }
      if (attempt === 2) {
        unavailable('context still exceeds the threshold after two summaries');
        break;
      }
      const cut = compactCut(surface.nodes, budget.retain, price);
      if (!cut) {
        unavailable('no safe compaction range');
        break;
      }
      const result = await this.compactHistory(turn, { surface, cut });
      attempt++;
      this.route.signal.throwIfAborted();
      if (result.sourceEventSeq === undefined) {
        unavailable('summary did not produce a usable checkpoint');
        break;
      }
      changed = true;
    }
    this.route.signal.throwIfAborted();
    if (changed) return this.projectedMessages();
  }

  workingDirectory(path?: string): Promise<string> {
    return this.withDirectory(async () => {
      if (path === undefined) return this.ensureDirectory();
      if (!path) throw new Failure('working-directory: path must not be empty');
      const cwd = await canonicalDirectory(path, this.directory.current);
      if (!cwd) throw new Failure('working-directory: directory does not exist: ' + JSON.stringify(path));
      await this.changeDirectory(cwd, false);
      return cwd;
    });
  }

  private withDirectory<T>(operation: () => Promise<T>): Promise<T> {
    const pending = this.directoryOperation.then(operation);
    this.directoryOperation = pending.then(() => {}, () => {});
    return pending;
  }

  private async ensureDirectory(): Promise<string> {
    const { current, origin } = this.directory;
    if (await canonicalDirectory(current, origin)) return current;
    const restored = await canonicalDirectory(origin, origin);
    if (!restored) throw new Failure(`working-directory: directory does not exist: ${JSON.stringify(origin)}; the current working directory ${JSON.stringify(current)} is also unavailable`);
    await this.changeDirectory(restored, true);
    return restored;
  }

  private async changeDirectory(cwd: string, recovered: boolean): Promise<void> {
    const { current, notices } = this.directory;
    if (cwd === current) return;
    const from = JSON.stringify(current), to = JSON.stringify(cwd);
    const text = recovered
      ? `The working directory ${from} is unavailable. The working directory is now ${to}.`
      : `The working directory changed from ${from} to ${to}.`;
    const notice: UserMessage = {
      id: messageID(), role: 'user', content: [{ type: 'text', text }], source: { kind: 'working-directory' },
    };
    await this.append({
      event: this.newEvent('workspace-root/change', { cwd }),
      afterUser: [this.newEvent('agent/inbox/spliced', nextStepSplice(notices.length, 0, notice))],
    }, true);
    this.directory.current = cwd;
    notices.push(notice);
    this.stepArrival.notify();
  }

  private newEvent(type: string, data: Fields, time = Date.now(), sourceEventSeq?: number): SDKEvent {
    const event: SDKEvent = { seq: ++this.seq, time, type, data };
    if (type === 'user/message' || type === 'assistant/message' || type === 'tool/result' || type === 'system/message' || type === 'developer/message') event.surfaceOp = 'append';
    if (sourceEventSeq !== undefined) event.sourceEventSeqs = [sourceEventSeq];
    return event;
  }

  async committedForkSource(): Promise<Buffer> {
    await this.writes;
    if (this.failure) throw new Failure('session/fork-unavailable');
    return this.timeline.committedForkSource();
  }

  private async append(row: SDKEventRow, publish: boolean): Promise<void> {
    // Reserve sequence numbers before yielding and serialize the writes in that order.
    let conflict: NativeCreationConflict | undefined;
    this.writes = this.writes.then(() => this.timeline.append(row)).catch(error => {
      if (error instanceof NativeCreationConflict) {
        conflict = error;
        return;
      }
      this.failure ??= new Failure('session_io');
      throw this.failure;
    });
    await this.writes;
    if (conflict) throw conflict;
    if (this.timeline.native) for (const event of rowEvents(row)) {
      this.clock.observe(event);
      this.delivery.observe(event);
      if (!this.route.titles.disabled) this.titles.observe(event, true);
    }
    if (this.route.tasks) for (const event of rowEvents(row)) this.tasks.apply(event);
    if (this.jobPending.size || this.jobWakes) for (const event of rowEvents(row)) {
      if (event.type !== 'user/message') continue;
      const kind = (event.data.source as Fields | undefined)?.kind;
      if (kind === 'tool-jobs') this.jobPending.delete(event.data.id as string);
      if (kind === 'user') this.jobWakes = 0;
    }
    if (publish) {
      if (this.updates) {
        for (const event of rowEvents(row)) await this.updates.observe(event,this.route.requestContext.contextWindow);
        return;
      }
      await Promise.all(rowEvents(row).map(event => this.notify('session.event', { event: this.timeline.external(event) })));
    }
  }

  private async event(type: string, data: Fields, publish = true, time?: number, sourceEventSeq?: number): Promise<SDKEvent> {
    const event = this.newEvent(type, data, time, sourceEventSeq);
    await this.append({ event }, publish);
    return event;
  }

  private systemEvent(at: StepBoundary, { message, target }: SystemIntent): SDKEvent {
    const event = this.newEvent('system/message', { ...at, message });
    if (target !== undefined) {
      event.surfaceOp = { op: 'replace', startSeq: target, endSeq: target };
      event.sourceEventSeqs = [target];
    }
    return event;
  }

  private contextPolicy(cwd: string) {
    if (!this.route.oneShot && this.route.application!=='acp' && this.route.application!=='sdk') return;
    return renderPolicy(cwd, this.permissions.sandbox ?? this.route.permissions.mode ?? 'danger-full-access',
      this.permissions.approval ?? this.route.approvalPolicy ?? 'ask', this.route.permissions.additionalRoots ?? []);
  }

  private systemSections(plan = this.plan.view()): SectionTexts {
    const { section } = this.route.plan;
    const sections: SectionTexts = { ...this.route.systemSections, ...this.route.web.sections(), ...this.route.mcp.sections() };
    if (this.route.desktop) Object.assign(sections, desktopSections(this.route.desktop, stock.sections));
    if (this.route.application==='acp'||this.route.application==='sdk') {
      sections['harness:identity']='You are an AI agent powered by DeepSeek Harness.';
      sections['deployment:persona-prefix']='You are a coding agent powered by the '+this.route.model+' model.';
    }
    if (this.programsEnabled) {
      const tools = [...this.sessionTools(), ...this.route.mcp.tools(this.id)];
      if (section && plan.entered) tools.push(this.plan.reviewTool(this.route.plan,
        this.route.hostRequests, this.id, this.route.answerQuestions, operation => this.withDirectory(operation)));
      sections['tools:ptc-only'] = ptcOnly;
      sections['tools:sdk'] = declarations(this.limitTools(this.route.app.bindings(tools)).definitions(true));
    }
    const fs = this.route.fileConfig;
    if (fs && process.env.DSH_PROFILE !== 'status-only') {
      if (fs.read) sections['tool:read'] = 'Use the read tool — not shell commands like cat, sed, head, or tail — to inspect text files. Use offset and limit to read a line range or continue a large file.';
      if (fs.write) sections['tool:write'] = 'Read an existing file before overwriting it with write' + (fs.edit ? ' and prefer edit for targeted changes' : '') + '.';
      if (fs.applyPatch) sections['tool:apply_patch'] = patchGuidance;
      if (fs.edit) sections['tool:edit'] = 'Read a file before editing it unless you just created or edited it in this session.';
    }
    if (this.route.search && process.env.DSH_PROFILE !== 'status-only') {
      sections['tool:glob'] = globGuidance;
      sections['tool:grep'] = grepGuidance;
    }
    if(!this.route.childOf && !process.env.DSH_PROFILE) {
      if(this.route.jobs.config.independent){
        if(this.route.jobs.config.power) sections['tool:pwsh']=pwshPolicy;
        else sections['tool:bash']=bashPolicy;
      }
      if(this.route.jobs.config.controls)sections['tool:jobs']=jobsPolicy;
    }
    if ((this.route.parent ?? this).board?.enabled && this.route.team?.tools && process.env.DSH_PROFILE !== 'status-only') {
      sections['team:policy'] = teamPolicy;
    }
    if (this.route.workflow.enabled && this.timeline.native && process.env.DSH_PROFILE!=='status-only') {
      sections[`tool:${this.route.workflow.toolName}`]=this.route.workflow.description;
      if (this.member?.schema) sections['tool:structured_output']=structuredPolicy;
    }
    if (this.route.childProviders.length && this.timeline.native && process.env.DSH_PROFILE !== 'status-only') {
      sections['tool:subagent'] = delegationGuidance(this.route.childProviders, this.route.childLimit);
    }
    if (this.timeline.binding) {
      const preset = this.timeline.binding;
      for (const name of Object.keys(sections) as (keyof SectionTexts)[]) {
        if (name === 'tool:subagent') {
          const allowed = this.route.childProviders.filter(p => this.hasPresetTool(p === 'fork' ? 'subagent_fork' : 'subagent'));
          if (allowed.length) sections[name] = delegationGuidance(allowed, this.route.childLimit);
          else delete sections[name];
          continue;
        }
        if (mcpSection(name)) { delete sections[name]; continue; }
        const tool = name === 'tool:goal' ? 'get_goal' : name === 'tool:jobs' ? 'job_list'
          : name === 'team:policy' ? 'team_task_list' : name.startsWith('tool:') ? name.slice(5) : undefined;
        if (tool && !this.hasPresetTool(tool)) delete sections[name];
      }
      if (preset.sections().length) sections['deployment:persona-prefix'] = preset.sections().join('\n\n');
    }
    if (!section || !plan.entered) return sections;
    return { ...sections, [planPolicySection]: ('The following instructions apply only while plan mode is active.\n\n' + section).trim(),
      [planStatusSection]: plan.active ? planActive : planInactive };
  }

  private rebaseAfterCompaction(at: StepBoundary): Promise<Message[]> {
    return this.withDirectory(async () => {
      const cwd = await this.ensureDirectory();
      const reported = this.directory.reported;
      const { nodes } = await this.readSurface();
      const intents = systemIntents(this.system, this.systemSections(), messageID, nodes);
      const events = intents.map(intent => this.systemEvent(at, intent));
      const policy = this.contextPolicy(cwd);
      const snapshot = cwd === reported && !this.directory.identityStale && this.directory.policy === JSON.stringify(policy) ? undefined
        : this.newEvent('user/message', directoryContext(cwd, reported !== undefined, messageID(), this.controlIdentity(), policy));
      if (snapshot) events.push(snapshot);
      if (events.length) await this.append({ event: events[0], afterUser: events.slice(1) }, true);
      for (const intent of intents) commitSystem(this.system, intent.message);
      if (snapshot) {
        this.directory.reported = cwd;
        this.directory.identityStale = false;
        this.directory.policy = JSON.stringify(policy);
        this.directory.reportedSeq = snapshot.seq;
      }
      return (await this.readSurface()).nodes.map(node => node.message);
    });
  }

  private hookScope(turn: number) {
    return { turn, sessionId: this.id, directory: () => this.withDirectory(() => this.ensureDirectory()),
      event: (type: string, data: Fields) => this.event(type, data) };
  }

  private hookMessage(texts: string[]): UserMessage {
    return { id: messageID(), role: 'user', source: { kind: 'hooks-claude-code' }, content: texts.map(text => ({ type: 'text', text })) };
  }

  private async onSessionStart(resume: boolean) {
    const source = resume ? 'resume' : 'startup';
    const decision = await this.route.approval.runPoint(this.hookScope(0), 'SessionStart', source, { source }, this.route.signal);
    if (decision?.context.length) await this.enqueueStepInput(this.hookMessage(decision.context));
  }

  private childHook(point: 'SubagentStart' | 'SubagentStop') {
    const { approval, signal } = this.route;
    if (!approval.enabled(point) || signal.aborted) return;
    const type = 'general-purpose';
    const scope = { ...this.hookScope(0), directory: async () => this.directory.current };
    const run = approval.runPoint(scope, point, type, { agent_id: this.id, agent_type: type,
      ...(point === 'SubagentStop' ? { stop_hook_active: false } : {}) }, signal);
    approval.track(run.then(async result => {
      if (point !== 'SubagentStart' || !result?.context.length) return;
      await this.withDirectory(async () => {
        if (this.work && !signal.aborted) await this.enqueueStepInput(this.hookMessage(result.context));
      });
    }));
  }

  private async takeHookBatch(count: number) {
    if (!count) return [];
    if (count > this.directory.notices.length) throw new Failure('session_corrupt');
    await this.event('agent/inbox/spliced', nextStepSplice(0, count));
    const batch = this.directory.notices.splice(0, count);
    if (batch.some(m => m.source.kind === 'user')) this.jobWakes = 0;
    return batch;
  }

  private async proposeStep(at: StepBoundary, job: TurnInput, signal: AbortSignal) {
    if (!this.route.approval.enabled('UserPromptSubmit')) return;
    const accepted = at.step === 1 ? job.claimed! : await this.withDirectory(() => this.takeHookBatch(this.directory.notices.length));
    const messages = at.step === 1 && !job.steered ? [...accepted, job.message] : accepted;
    if (!messages.length) return { accepted };
    const prompt = messages.flatMap(m => m.content).flatMap(b => b.type === 'text' ? [b.text] : []).join('');
    const decision = await this.route.approval.runPoint(this.hookScope(at.turn), 'UserPromptSubmit', '', { prompt }, signal);
    signal.throwIfAborted();
    if (decision?.rank === 2) throw new Failure('hook_prompt_blocked');
    return { accepted, hint: decision?.context.length ? this.hookMessage(decision.context) : undefined };
  }

  private async instructionMessage(cwd: string, touched: string[], signal: AbortSignal) {
    const cfg = this.route.instructions;
    if (!cfg || cfg.maxBytes <= 0) return;
    this.visibleRules ??= (await this.readSurface()).nodes.flatMap(node => node.instructions ?? []);
    return this.guidance.compose(cfg, cwd, this.visibleRules, touched, messageID, signal);
  }

  private queueInstructions(touched: string[], signal: AbortSignal) {
    return this.withDirectory(async () => {
      if (this.directory.notices.some(m => m.source.kind === 'agent-instructions')) return;
      const message = await this.instructionMessage(this.directory.current, touched, signal);
      if (message) {
        await this.event('agent/inbox/spliced', nextStepSplice(0, 0, message));
        this.directory.notices.unshift(message);
        this.stepArrival.notify();
      }
    });
  }

  private startStep(at: StepBoundary, revision: number, job: TurnInput, signal: AbortSignal,
    proposal?: { accepted: UserMessage[]; hint?: UserMessage }): Promise<{ input: SDKStepInput; failure?: unknown }> {
    return this.withDirectory(async () => {
      signal.throwIfAborted();
      const { message } = job;
      const firstSteered = at.step === 1 && job.steered;
      const goalSource = message.source.kind === 'goal' ? message.source : undefined;
      if (goalSource && at.step === 1 && !this.goal.accepts(goalSource)) throw new Failure('goal_round_stale');
      let cwd: string | undefined;
      let failure: unknown;
      // A notice generated by assembly belongs to the following inbox claim.
      const claimed = at.step === 1 ? job.stepCount : this.directory.notices.length;
      const plan = at.step === 1 ? job.plan : this.plan.view();
      try { cwd = await this.ensureDirectory(); } catch (error) { failure = error; }
      const { notices, reported } = this.directory;
      const accepted = proposal?.accepted ?? (cwd || firstSteered ? notices.slice(0, claimed) : []);
      const intents = cwd ? systemIntents(this.system, this.systemSections(plan), messageID,
        this.system.rebuild ? (await this.readSurface()).nodes : undefined) : [];
      let narration: UserMessage | undefined;
      if (cwd && this.plan.pending) {
        const { active, narrate } = this.plan.pending;
        await this.commitPlan(active);
        if (narrate) narration = planNotice(messageID(), active);
      }
      const rules = cwd && this.route.instructions && !accepted.some(m=>m.source.kind === 'agent-instructions')
        ? await this.instructionMessage(cwd, [], signal) : undefined;
      let skillInputs: UserMessage[] = [];
      if (cwd && this.route.skills) {
        if (!this.skillHistory) {
          const { publishedCatalog, nodes } = await this.readSurface();
          this.skillHistory = { published: publishedCatalog, visible: nodes.findLast(n => n.catalog)?.catalog };
        }
        const inputs = at.step === 1 && !firstSteered ? [...accepted, message] : accepted;
        skillInputs = await this.route.skills.messages(cwd, inputs, this.skillHistory, messageID, signal);
      }
      const early = !proposal && accepted.length && this.timeline.native && (this.route.subagents || this.route.childOf || this.route.instructions || this.route.repeat);
      const event = early ? this.newEvent('agent/inbox/spliced', nextStepSplice(0, accepted.length)) : this.newEvent('step/start', at);
      const beforeUser: SDKEvent[] = early ? [this.newEvent('step/start', at)] : [];
      const systemInput: Message[] = [];
      const systemEdits: NonNullable<SDKStepInput['systemEdits']> = [];
      for (const intent of intents) {
        const { message, target } = intent;
        const change = this.systemEvent(at, intent);
        const projected = requestSystemMessage(message, change.seq);
        if (target === undefined) systemInput.push(projected);
        else systemEdits.push({ target, message: projected });
        beforeUser.push(change);
      }
      const afterUser: SDKEvent[] = [];
      const beforePrompt = [...systemInput];
      const afterPrompt: Message[] = [];
      let user: SDKEvent | undefined;
      if (accepted.length) this.omitClosing = false;
      if (!proposal && accepted.length && !early) beforeUser.push(this.newEvent('agent/inbox/spliced', nextStepSplice(0, accepted.length)));
      for (const notice of accepted) {
        const event = this.newEvent('user/message', notice);
        if (firstSteered && notice.id === message.id) user = event;
        else if (user) {
          afterUser.push(event);
          afterPrompt.push(contextMessage(notice));
        } else {
          beforeUser.push(event);
          beforePrompt.push(contextMessage(notice));
        }
      }
      if (at.step === 1 && !firstSteered) user = this.newEvent('user/message', message);
      if (rules) {
        afterUser.push(this.newEvent('user/message', rules));
        afterPrompt.push(contextMessage(rules));
      }
      const policy = cwd ? this.contextPolicy(cwd) : undefined;
      const snapshot = cwd && (cwd !== reported || this.directory.identityStale || this.directory.policy !== JSON.stringify(policy)) ? directoryContext(cwd, reported !== undefined, messageID(), this.controlIdentity(), policy) : undefined;
      const snapshotEvent = snapshot ? this.newEvent('user/message', snapshot) : undefined;
      if (snapshotEvent && snapshot) {
        afterUser.push(snapshotEvent);
        afterPrompt.push(contextMessage(snapshot));
      }
      if (cwd && this.route.plugins) {
        const inputs = at.step === 1 && !firstSteered ? [...accepted, message] : accepted;
        const ref = await this.route.plugins.recall(cwd, inputs, messageID, signal);
        if (ref) skillInputs.push(ref);
      }
      for (const entry of skillInputs) {
        afterUser.push(this.newEvent('user/message', entry));
        afterPrompt.push(contextMessage(entry));
      }
      if (narration) {
        afterUser.push(this.newEvent('user/message', narration));
        afterPrompt.push(contextMessage(narration));
      }
      if (proposal?.hint) {
        afterUser.push(this.newEvent('user/message', proposal.hint));
        afterPrompt.push(contextMessage(proposal.hint));
      }
      const reminder = cwd && !signal.aborted && this.hasPresetTool('todo_write') ? this.tasks.due(this.route.tasks) : undefined;
      if (reminder) {
        const notice: UserMessage = { id: messageID(), role: 'user', content: [{type:'text', text:reminder}],
          source: {kind:'todo-reminder', form:'snapshot', sections:[{name:'todo-reminder', text:reminder}]} };
        afterUser.push(this.newEvent('user/message', notice));
        afterPrompt.push(contextMessage(notice));
      }
      if(cwd&&this.route.desktop?.clock){
        const messages=at.step===1&&!firstSteered?[...accepted,message]:accepted;
        const reading=this.clock.sample(this.route.desktop,Date.now(),at.turn,at.step,messages,messageID);
        if(reading){
          afterUser.push(this.newEvent('user/message',reading));
          afterPrompt.push(contextMessage(reading));
        }
      }
      const row = { event, beforeUser, afterUser };
      await this.append(user ? { ...row, user, afterRevision: revision } : row, true);
      if (this.route.repeat && ((at.step === 1 && message.source.kind === 'user') ||
          accepted.some(m => m.source.kind === 'user'))) this.chain.reset();
      for (const { source } of skillInputs) {
        if (source.kind === 'skill-catalog') this.skillHistory = { published: true, visible: source };
      }
      if (rules?.source.kind === 'agent-instructions') this.visibleRules?.push(rules.source);
      for (const notice of accepted) {
        if (notice.source.kind === 'user') this.goal.settleInput(notice.id);
        if (notice.source.kind === 'agent-instructions') this.visibleRules?.push(notice.source);
      }
      if (user && goalSource) {
        this.goal.rounds++;
        this.requests.seriesPending = true;
      }
      for (const intent of intents) commitSystem(this.system, intent.message);
      if (systemEdits.length) this.requests.seriesPending = true;
      const input: SDKStepInput = { beforePrompt, systemEdits, afterPrompt };
      if (this.route.plan.section && plan.entered) input.tools = [this.plan.reviewTool(this.route.plan,
        this.route.hostRequests, this.id, this.route.answerQuestions, operation => this.withDirectory(operation))];
      // The base registry stays fixed for the turn. MCP tools are sampled once per step.
      const mcp = this.route.mcp.tools(this.id);
      if (mcp.length) input.tools = [...(input.tools ?? []), ...mcp];
      if(this.route.office&&this.officeActive&&process.env.DSH_PROFILE!=='status-only'){
        const {images,model,provider,deepSeek,office}=this.route;
        const tools=office.tools({owner:(this.route.parent??this).id,images,model,
          files:()=>({cwd:this.directory.current,additional:this.route.permissions.additionalRoots,readOnly:true}),
          acceptImages:usingMessages(provider)&&sdkImagePolicy(routeCatalog(deepSeek,provider),model)!==undefined});
        input.tools=[...(input.tools??[]),...tools];
      }
      if(skillInputs.some(({source})=>source.kind==='skill-invocation'&&source.name==='office'))this.officeActive=true;
      if (!proposal) this.directory.notices = notices.slice(accepted.length);
      if (cwd) {
        this.directory.reported = cwd;
        this.directory.identityStale = false;
        this.directory.policy = JSON.stringify(policy);
        if (snapshotEvent) this.directory.reportedSeq = snapshotEvent.seq;
      }
      return { input, failure };
    });
  }

  private notify(method: string, params: Fields): Promise<void> {
    if (this.route.signal.aborted) return Promise.resolve();
    return this.write({ jsonrpc: '2.0', method, params: { sessionId: this.id, ...params } });
  }

  private async drain(first?: TurnInput): Promise<void> {
    try {
      if (this.childOpening) {
        const { resume } = this.childOpening;
        this.childOpening = undefined;
        if (this.route.approval.enabled('SessionStart')) {
          await this.onSessionStart(resume);
          if (first) first.stepCount = this.directory.notices.length;
        }
        this.childHook('SubagentStart');
      }
      let running = false;
      while (!this.route.signal.aborted && !this.failure) {
        this.adoptChoice();
        let input = first ?? this.nextTurnInput();
        first = undefined;
        if (!input && this.route.goals.driver && this.goal.armed) {
          await this.withDirectory(async () => {
            if (this.nextTurnInput() || this.route.signal.aborted) return;
            const message = await this.goal.prepareRound(messageID, data => this.event('goal/change', data));
            if (message) await this.enqueueSDKWork(message);
          });
          input = this.nextTurnInput();
        }
        const job = input;
        if (!job) break;
        // Registering the job keeps the session busy. Its model can start only
        // once both admission notifications and the result are on stdout.
        await job.receipt;
        if (this.route.signal.aborted) break;
        if (!running) {
          running = true;
          await this.notify('session.status', { status: 'running' });
        }
        const turn = await this.withDirectory(async () => {
          const { source } = job.message;
          if (source.kind === 'goal' && (!this.goal.armed || !this.goal.accepts(source) || this.queue.length > 1)) {
            await this.event('agent/inbox/spliced', { ...nextTurnSplice(0, 1), outcome: 'canceled' });
            this.queue.shift();
            return;
          }
          const turn = ++this.turn;
          await this.event('turn/start', { turn });
          this.plan.open = true;
          if (this.route.approval.enabled('UserPromptSubmit')) job.claimed = await this.takeHookBatch(job.stepCount);
          if (!job.steered) {
            this.queue.shift();
            await this.event('agent/inbox/spliced', nextTurnSplice(0, 1));
          }
          if (job.message.source.kind === 'user') this.jobWakes = 0;
          this.turnCancellation = new AbortController();
          return turn;
        });
        if (turn === undefined) continue;
        const parent = AbortSignal.any([this.route.signal, this.turnCancellation!.signal,
          ...(this.promptSignal?[this.promptSignal]:[]), ...(this.member?[this.member.signal]:[])]);
        const task = this.route.provider === member ? this.route.deepSeek.account?.bindTask(parent) : undefined;
        const signal = task?.signal ?? parent;
        let keepGoing: boolean;
        try {
          keepGoing = await this.run(turn, job, signal) && signal.reason !== signOutReason;
        } finally {
          task?.detach();
          this.turnCancellation = undefined;
        }
        if (!this.nextTurnInput() && this.goal.armed) await this.finishGoalQueries();
        if (!keepGoing) break;
      }
    } finally {
      this.plan.open = false;
      this.adoptChoice();
      // Queue idle synchronously before clearing work so the next admission
      // and any wait response appear after this generation's idle frame.
      const idle = this.notify('session.status', { status: 'idle' });
      const finished = this.finishGoalQueries();
      this.work = undefined;
      await Promise.all([idle, finished]);
    }
  }

  private async run(turn: number, job: TurnInput, signal: AbortSignal): Promise<boolean> {
    let step = 0;
    const touched: string[] = [];
    const at = () => ({ turn, step });
    let tools: PendingCall[] = [];
    const history: Message[] = [];
    const replay: (AssistantReplay | undefined)[] = [];
    let terminal: Fields = { kind: 'completed' };
    let baseRevision: number | undefined;
    let input: SDKStepInput = { beforePrompt: [], afterPrompt: [] };
    let retryId: string | undefined;
    let retries = 0;
    let recoveredOverflow = false;
    let refusedSwitch = false;
    let response: string | undefined;
    const { source } = job.message;
    try {
      const archive = this.route.spills;
      if (archive) await archive.start();
      const compactedHistory = this.compacted || this.offloaded || this.system.recorded ? (await this.readSurface()).nodes.map(node => ({
        afterRevision: node.afterRevision, messages: [node.message],
      })) : undefined;
      const user = userModelMessage(job.message);
      const gates = this.route.approval.handlers(this.hookScope(turn), this.route.approvalRequests,
        () => this.route.approvalPolicy ? this.permissions.approval : undefined);
      if (this.member?.schema) gates.beforeTool = untilCapture(gates.beforeTool, () => this.member?.captured !== undefined);
      await this.route.app.runSDK(user.content, this.id, {
        messageId: job.message.id, history: this.history, replay: this.replay, compactedHistory, timelineOwnsHistory: this.timeline.native,
        exposeTools: registry => this.exposeTools(registry, turn),
        beforeModel: tools => this.prepareRequest(tools, at()),
        retryModel: async error => {
          if (!(error instanceof AssistantStreamFailure) || signal.aborted) return;
          if (error.failure instanceof ImageOffloadRequired) {
            await this.event('assistant/attempt', { ...at(), stream: error.stream });
            await this.recordImageOffload(error.failure.count);
            return { history: await this.projectedMessages() };
          }
          const failure = providerFailure(error.failure);
          if (failure.code === 'CONTEXT_WINDOW_EXCEEDED' && !recoveredOverflow) {
            recoveredOverflow = true;
            await this.event('assistant/attempt', { ...at(), stream: error.stream });
            const pruned = this.route.pruner ? await this.pruneResults((await this.readSurface()).nodes) : false;
            const result = await this.compactHistory(turn);
            signal.throwIfAborted();
            if (result.sourceEventSeq !== undefined) return { history: await this.rebaseAfterCompaction(at()) };
            if (pruned) return { history: await this.projectedMessages() };
            throw error.failure;
          }
          const retry = retries + 1;
          const delayMs = retryDelay(failure, retry);
          if (delayMs === undefined) return;
          retries = retry;
          retryId ??= randomUUID();
          await this.event('assistant/attempt', { ...at(), stream: error.stream });
          await this.event('llm/retry', { ...at(), retryId, retry, provider: this.route.provider, mode: 'normal',
            policyKey: retryPolicyKey, maxRetries, delayMs, failure });
          await delay(delayMs, undefined, { signal });
          signal.throwIfAborted();
          await this.event('llm/retry-started', { ...at(), retryId, retry });
          return {};
        },
        tools: this.sessionTools(source, source.kind === 'user' && process.env.DSH_WEB_SEND_QUESTION === '1'
          ? job.message.content.map(b => b.type === 'text' && typeof b.text === 'string' ? b.text : '').join('') : ''), timed: this.route.timed,
        formatTool: archive ? (call, result) => formatTool(archive, this.id, call, result, this.route.images,
          usingMessages(this.route.provider), sdkImagePolicy(routeCatalog(this.route.deepSeek, this.route.provider), this.route.model)) : undefined,
        ...gates,
        observeTool: !this.route.repeat ? undefined : async (call, code, failed) => {
          if (!this.route.repeat || (code && ['UNKNOWN_TOOL','unknown_tool','tool_denied','invalid_arguments','ABORTED_BEFORE_DISPATCH'].includes(code))) return;
          const note = this.chain.observe(this.route.repeat, call.function.name, call.function.arguments, failed);
          if (!note) return;
          await this.withDirectory(() => this.enqueueStepInput({ id:messageID(), role:'user',
            content:[{type:'text',text:note.text}], source:{kind:'repeat-tool-reminder', form:'notice', summary:note.summary} }));
        },
        toolContext: texts => this.withDirectory(() => this.enqueueStepInput(this.hookMessage(texts))),
        turnStopping: async lastRound => {
          if (!step || !this.route.approval.enabled('Stop')) return;
          await this.event('step/end', at());
          step = 0;
          const decision = await this.route.approval.runPoint(this.hookScope(turn), 'Stop', '', { stop_hook_active: false }, signal);
          if (decision?.rank === 2) {
            if (lastRound) throw new Failure('round_limit');
            const message = this.hookMessage([decision.reason || 'continue: blocked by Stop hook']);
            await this.withDirectory(() => this.enqueueStepInput(message));
          }
        },
        stepInput: () => input,
        pendingStepInput: async () => {
          await this.directoryOperation;
          return this.directory.notices.length > 0;
        },
        observe: async (event, revision) => {
          switch (event.type) {
            case 'model.request':
              if (step) await this.event('step/end', at());
              step = 0;
              if (touched.length) await this.queueInstructions(touched.splice(0), signal);
              retryId = undefined;
              retries = 0;
              recoveredOverflow = false;
              tools = [];
              const boundary = { turn, step: event.round! };
              const adapter = this.adoptChoice();
              const projected = await this.compactBeforeStep(turn);
              const proposal = await this.proposeStep(boundary, job, signal);
              const start = await this.startStep(boundary, revision, job, signal, proposal);
              step = boundary.step;
              input = start.input;
              input.model = adapter;
              input.history = projected;
              history.push(...input.beforePrompt);
              if (step === 1) {
                baseRevision = revision;
                input.prompt = user;
                history.push(user);
              }
              history.push(...input.afterPrompt);
              if (start.failure) throw start.failure;
              break;
            case 'tool.request': {
              this.omitClosing = false;
              const tool = pendingCall(tools, event.callId);
              if (tool.started !== undefined) throw new Failure('session_corrupt');
              const { id, function: { name, arguments: args } } = tool.call;
              const start = await this.event('tool/call', { ...at(), callId: id, name, arguments: args });
              tool.started = start.seq;
              return;
            }
            case 'tool.result': {
              const details = event[toolDetails];
              const tool = pendingCall(tools, event.callId);
              if (tool.started === undefined) throw new Failure('session_corrupt');
              const message: ToolMessage = { role: 'tool', content: event.text ?? '', tool_call_id: tool.call.id };
              if (event.code || details?.isError) message.is_error = true;
              if (details?.blocks) message.tool_content_blocks = details.blocks;
              const aborted = event.code === toolAborted.code || event.code === toolSkipped.code;
              const error = event.code ? {
                name: details?.errorName ?? (aborted ? 'AbortError' : 'ToolExecutionError'), code: event.code,
                ...(details?.errorName && !details.omitErrorReason ? { reason: message.content.replace(/^Error: /, '') } : {}),
              } : undefined;
              await this.recordToolResult(at(), tool, message, error, false, details?.path, details?.activation ?? details?.meta);
              if(this.member?.schema && !this.member.captured && !message.is_error && details?.concludeTurn && details.structured){
                this.member.captured=details.structured;
              }
              if (this.route.instructions && !message.is_error && !signal.aborted) {
                const path = instructionPath(tool.call.function.name, tool.call.function.arguments);
                if (path) touched.push(path);
              }
              const notice = this.goal.deferred.get(tool.call.id);
              if (notice) await this.withDirectory(async () => {
                this.goal.deferred.delete(tool.call.id);
                await this.event('agent/inbox/spliced', nextStepSplice(this.directory.notices.length, 0, notice));
                this.directory.notices.push(notice);
                this.stepArrival.notify();
              });
              history.push(message);
              return;
            }
          }
          signal.throwIfAborted();
        },
        assistant: async (_round, message) => {
          const persisted = await this.recordAssistant(at(), message);
          if (message.maxTokensReached) terminal = { kind: 'max-tokens' };
          response = message.content;
          replay.push(assistantReplay(persisted));
          tools = stepTools(message);
          history.push(persisted);
        },
      }, signal);
      if (baseRevision !== undefined) {
        if (this.timeline.native) this.history.push({ afterRevision: baseRevision, messages: history });
        else this.replay.set(baseRevision + 1, replay);
      }
    } catch (error) {
      refusedSwitch = error instanceof ProviderFailure && error.code === 'MODEL_SWITCH_COMPACTION_FAILED';
      if (baseRevision === undefined && source.kind !== 'goal' && !job.steered && (refusedSwitch || this.route.signal.aborted)) {
        const batch = [...job.claimed ?? [], job.message];
        const returned = this.event('agent/inbox/spliced', nextTurnSplice(0, 0, ...batch));
        this.queue.unshift(...batch.map(message => ({ message })));
        await returned;
      }
      if (error instanceof AssistantStreamFailure) {
        if (error.partial) {
          history.push(await this.recordAssistant(at(), { ...error.partial, stream: error.stream }, true));
          response = error.partial.content;
        }
        else await this.event('assistant/attempt', { ...at(), stream: error.stream });
      }
      if (baseRevision !== undefined) {
        for (const tool of tools) {
          if (tool.settled) continue;
          const { message, error } = interruptedTool(tool);
          await this.recordToolResult(at(), tool, message, error, true);
          history.push(message);
        }
        this.history.push({ afterRevision: baseRevision, messages: history });
      }
      const failure = error instanceof AssistantStreamFailure ? error.failure : error;
      terminal = this.route.signal.aborted
        ? { kind: 'aborted', reason: { kind: 'disposed' } }
        : signal.reason === signOutReason ? { kind: 'aborted', reason: {kind: 'hook', reason: signOutReason} }
        : signal.aborted ? { kind: 'aborted', reason: { kind: this.route.childOf ? 'parent' : 'user' } }
          : error instanceof Failure && error.message === 'hook_prompt_blocked' ? { kind: 'blocked' }
          : { kind: 'error', error: failure instanceof Error ? providerFailure(failure) : { code: 'UNKNOWN', message: reason(failure) } };
    }
    if (step) await this.event('step/end', at());
    await this.withDirectory(async () => {
      await this.event('turn/end', { turn, reason: terminal });
      this.plan.open = false;
      const requeued = baseRevision === undefined && (refusedSwitch || this.route.signal.aborted);
      if (this.route.childOf) {
        const reason = String(terminal.kind);
        this.childResult = { reason, answer: reason === 'completed' || reason === 'max-tokens' ? response : undefined };
      }
      this.goal.endTurn(requeued ? undefined : job.message.id, String(terminal.kind), response,
        !!this.route.goals.driver && (terminal.kind === 'max-tokens' || this.route.signal.aborted || refusedSwitch));
    });
    return !refusedSwitch && !(job.steered && baseRevision === undefined && terminal.kind !== 'completed');
  }

  private async recordAssistant(at: StepBoundary, message: Message, interrupted = false): Promise<Message> {
    const content = writeAssistantBlocks(message);
    const data = { ...at, stream: message.stream ?? [], message: {
      id: messageID(), role: 'assistant', content,
      source: { kind: 'model', provider: this.route.provider, model: this.route.model, replayState: writeAssistantReplay(message, content) },
    }, ...(message.usage ? { usage: message.usage } : {}), ...(interrupted ? { interrupted: true } : {}) };
    await this.event('assistant/message', data);
    return readSDKAssistant(data);
  }

  private async recordToolResult(
    at: StepBoundary, tool: PendingCall, message: ToolMessage, error?: ToolError, synthetic = false, path?: string, meta?: Activation | Record<string, unknown>,
  ): Promise<void> {
    const id = synthetic ? interruptedToolID(tool.call.id, this.seq + 1) : messageID();
    const data = toolResult(at, id, message, error, path);
    if(tool.call.function.name==='present'&&meta&&'presented' in meta) {
      if (!message.is_error && !error && !synthetic)
        await this.event('deliverables/presented',{turn:at.turn,callId:tool.call.id,files:meta.presented});
      meta=undefined;
    }
    if (meta) data.meta = meta;
    await this.event('tool/result', data, true, undefined, tool.started);
    if(tool.call.function.name==='skill'&&!error&&!message.is_error&&!synthetic){
      try{if(JSON.parse(tool.call.function.arguments).name==='office')this.officeActive=true;}catch{/* Invalid calls never activate a tool group. */}
    }
    tool.settled = true;
  }
}

function routeCatalog(config: SDKDeepSeekConfig, provider: string) {
  return provider === member ? config.accountImages : config.catalog;
}

function routeDefaults(config: SDKDeepSeekConfig, provider: string, model: string) {
  const source = provider === member ? config.accountModels : config.officialModels;
  const options = provider === member ? config.accountConfig : config.options;
  const selected = source && selectedModel(source, model);
  return { limit: selected?.maxTokens ?? options?.maxTokens ?? 256000, effort: options?.reasoningEffort ?? 'high' };
}

function routeContext(config: SDKDeepSeekConfig, provider: string, model: string) {
  const context = sdkRequestContext(provider, model);
  const source = provider === member ? config.accountModels : provider===officialProvider ? config.officialModels : undefined;
  if (source) {
    const selected=selectedModel(source,model);
    const options=provider===member ? config.accountConfig : config.options;
    if (selected.contextWindow) context.contextWindow=selected.contextWindow;
    else if(options && (provider===member ? options.defaultContextWindow!==1000000 : config.options.explicit || config.options.customWindow))
      context.contextWindow=options.defaultContextWindow;
    // Omit absent fields so a resume compares equal to persisted JSON.
    if (selected.systemPromptUpdate) context.systemPromptUpdate = selected.systemPromptUpdate;
    else delete context.systemPromptUpdate;
  }
  return context;
}

function configuredModel(provider: string, model: string, images: ImageStore, deepSeek: SDKDeepSeekConfig): Model {
  if (provider === 'scripted') return scripted;
  if (provider === member && deepSeek.account) {
    const account = deepSeek.account;
    return new DeepSeekMessages(account.base, model, account, images,
      sdkImagePolicy(deepSeek.accountImages, model), account.options.fileQuotaCleanupBatch);
  }
  if (provider !== 'deepseek-official') throw new Failure('unsupported_provider');
  const {key, failure} = modelAccess(deepSeek.apiKeyEnv);
  return new DeepSeekMessages(process.env.DEEPSEEK_BASE_URL ?? '', model, key,
    images, sdkImagePolicy(deepSeek.catalog, model), deepSeek.options.fileQuotaCleanupBatch || undefined,
    'x-api-key', undefined, deepSeek.official, failure);
}

class SDKRuntime {
  checkpoints?: ProjectionCache;
  readonly mcp: MCPHost;
  private readonly web: WebService;
  private readonly jobs:Jobs;
  readonly hostRequests: SDKHostRequests;
  private readonly approval: SDKApproval;
  private readonly lifetime = new AbortController();
  private route?: Route;
  private plugins?: SDKPlugins;
  private modelHost?: ModelHost;
  private presets?: PresetRegistry;
  private readonly sessions = new Map<string, Session>();
  private readonly opening = new Map<string, Promise<Session>>();
  private readonly commandInstance = randomUUID().slice(0, 8);
  private commandSeq = 0;
  private readonly commands = new Set<Promise<void>>();
  private readonly slash: CommandRegistry;

  constructor(private readonly createApp: (model: Model) => App, private readonly write: Write, compact: boolean,
    private readonly images: ImageStore, private readonly config: SDKRuntimeConfig, private readonly sessionStorage: SDKSessionStorage) {
    this.slash = new CommandRegistry({compact, goal:config.goals.query, plan:config.plan.command,
      permission:config.permissionQuery, feedback:config.feedback, export:config.exportCommand});
    this.jobs=new Jobs(config.commands);
    this.web = new WebService(config.web);
    this.mcp = new MCPHost(process.env.DSH_PROFILE === 'status-only' ? [] : config.mcp ?? [], !config.noMCPResources);
    this.hostRequests = new SDKHostRequests(write);
    this.approval = new SDKApproval(config.approval ?? {}, this.hostRequests);
  }

  async dispatch(request: Request): Promise<void> {
    try {
      const { id, method, params } = request;
      switch (method) {
        case 'initialize':
          await this.initialize(params);
          return result(this.write, id, { serverInfo: { name: 'deepseek-harness-sdk-runtime', version: '0.0.1' } });
        case 'session/prompt':
        case 'session/query':
          await this.admit(request);
          return;
        case 'commands/list':
        case 'commands/execute':
        case 'session-feedback/record':
          await this.hostCommand(request);
          return;
        case 'pluginManager/installBundle':
        case 'pluginManager/inspect':
        case 'pluginManager/waitForInstall':
        case 'pluginManager/cancelInstall':
        case 'pluginManager/progress':
        case 'pluginManager/listPlugins':
        case 'pluginManager/listBundles':
        case 'pluginManager/listVersionExemptions':
        case 'pluginManager/operations':
        case 'pluginManager/removeBundle':
        case 'pluginManager/setPluginEnabled':
        case 'pluginManager/setBundleEnabled':
        case 'pluginManager/setVersionExemption': {
          const host = this.requireRoute().plugins;
          if (!this.config.controller || !host) throw new Failure('unknown DeepSeek Harness SDK runtime method: ' + method);
          return result(this.write, id, await host.request(method, params));
        }
        case 'agentPresets/list':
        case 'agentPresets/read':
        case 'agentPresets/inventory':
        case 'agentPresets/select':
        case 'session/create': {
          const route = this.requireRoute();
          const registry = route.presets;
          if (!this.config.controller || !registry)
            throw new Failure('unknown DeepSeek Harness SDK runtime method: ' + method);
          if (route.modelHost) registry.setDefault(route.modelHost.selectedPreset());
          if (method === 'agentPresets/list') return result(this.write, id, registry.remoteExportList());
          if (method === 'agentPresets/inventory') return result(this.write, id, registry.publicInventory());
          const preset = params.agentPreset;
          if (preset !== undefined && typeof preset !== 'string') throw new Failure('gateway/bad-request');
          if (method === 'agentPresets/read') return result(this.write, id, await registry.readDocument(preset ?? '', true));
          const key = sessionID(params.sessionId, route.sessionStorage);
          if (method === 'session/create') {
            if (this.sessions.has(key) || this.opening.has(key)) throw new Failure('session_already_exists');
            const session = await this.openSession(key, { ...route, initialPreset: preset }, false);
            try { await session.flushBlank(); }
            catch (e) { this.sessions.delete(key); await session.close(); throw e; }
            return result(this.write, id, { sessionId: key });
          }
          const session = this.sessions.get(key);
          if (!session) throw new Failure('session/not-found');
          return result(this.write, id, await session.selectPreset(preset ?? ''));
        }
        case 'settings/describe':
        case 'settings/update':
        case 'settings/replace':
        case 'settings/mutate': {
          const { modelHost } = this.requireRoute();
          if (!this.config.controller || !modelHost)
            throw new Failure('unknown DeepSeek Harness SDK runtime method: ' + method);
          return result(this.write, id, await modelHost.settings.handle(method, params));
        }
        case 'session/selectModel':
        case 'session/initializeDefaultModel':
        case 'session/modelCatalog': {
          const route = this.requireRoute();
          if (!this.config.controller || !route.modelHost)
            throw new Failure('unknown DeepSeek Harness SDK runtime method: ' + method);
          if (method === 'session/initializeDefaultModel') {
            await route.modelHost.initializeDefaultModel();
            return result(this.write, id, null);
          }
          if (method === 'session/modelCatalog') return result(this.write, id, await route.modelHost.choices());
          const session = typeof params.sessionId === 'string' && this.sessions.get(params.sessionId);
          if (!session) throw new Failure('session/not-found');
          return result(this.write, id, await session.selectModel(params));
        }
        case 'models/list': {
          if (!this.config.controller) throw new Failure(`unknown DeepSeek Harness SDK runtime method: ${method}`);
          const route = this.requireRoute();
          const directory = route.provider === member ? route.deepSeek.account
            : route.provider === officialProvider ? route.deepSeek.official : undefined;
          if (!directory || params.provider && params.provider !== route.provider)
            throw new Failure('unsupported_provider');
          const models = await directory.list(this.lifetime.signal).catch(() => { throw new Failure('directory_unavailable'); });
          return result(this.write, id, { models });
        }
        case 'session/fork': {
          if (!this.config.controller) throw new Failure(`unknown DeepSeek Harness SDK runtime method: ${method}`);
          this.requireRoute();
          const { sessionId, atSeq, origin } = params;
          if (typeof sessionId !== 'string' || !sessionId ||
              (atSeq !== undefined && (typeof atSeq !== 'number' || !Number.isSafeInteger(atSeq) || atSeq < 0)) ||
              (origin !== undefined && origin !== 'side') ||
              (params.allowMigration !== undefined && typeof params.allowMigration !== 'boolean') ||
              Object.keys(params).some(key => !['sessionId', 'atSeq', 'allowMigration', 'origin'].includes(key))) {
            throw new Failure('gateway/bad-request');
          }
          const session = this.sessions.get(sessionId);
          if (!session) throw new Failure('session/not-found');
          const physical = await session.committedForkSource();
          const { publishFork } = await import('./sdk-native-fork.js');
          const child = 'session-' + randomUUID();
          await publishFork(this.sessionStorage, physical, sessionId, child, atSeq, origin ?? 'controller');
          return result(this.write, id, { sessionId: child });
        }
        case 'session/wait':
          await this.session(params).wait();
          return result(this.write, id, {});
        case 'session/resume':
          await this.resume(params);
          return result(this.write, id, {});
        case 'session/working-directory/get':
        case 'session/working-directory/set':
          return result(this.write, id, { cwd: await this.workingDirectory(request) });
        default:
          throw new Failure(`unknown DeepSeek Harness SDK runtime method: ${method}`);
      }
    } catch (error) {
      const data = error instanceof SettingsError && error.code === 'settings/conflict' ? { data: error.details } : {};
      await this.write({ jsonrpc: '2.0', id: request.id, error: { code: -32603, message: reason(error), ...data } });
    }
  }

  async stop(admissions: ReadonlySet<Promise<void>>): Promise<void> {
    this.hostRequests.beginShutdown();
    this.lifetime.abort();
    await this.route?.scheduler?.close();
    await Promise.allSettled(admissions);
    await Promise.allSettled(this.commands);
    await this.mcp.close();
    await this.jobs.close();
    const outcomes = await Promise.allSettled([...this.sessions.values()].map(session => session.close()));
    await this.route?.office?.close();
    await this.checkpoints?.close();
    this.presets?.close();
    await this.plugins?.close();
    await this.modelHost?.close();
    await this.config.deepSeek.account?.close();
    await this.config.deepSeek.official?.close();
    await this.approval.drain();
    const failed = outcomes.find(outcome => outcome.status === 'rejected');
    if (failed) throw failed.reason;
  }

  async runOnce(cwd: string, opts: HeadlessOptions, task: string, out: RunOutput) {
    await this.initialize({cwd, provider:'deepseek-official', model:'deepseek-flash'});
    const route = this.requireRoute();
    route.oneShot = true;
    route.systemSections['harness:identity'] = 'You are an AI agent powered by DeepSeek Harness.';
    route.systemSections['deployment:persona-prefix'] = 'You are a coding agent powered by the deepseek-flash model.';
    const session = await this.openSession(sessionID(out.id, route.sessionStorage), route, !!opts.sessionId, opts.permission);
    await session.runOnce(opts, task, out);
  }

  async openACP(a:ACPActivation):Promise<Agent> {
    const {provider,model} = this.config.acp!;
    await this.initialize({cwd:a.cwd,provider,model,approvalRequests:true});
    this.hostRequests.permission=a.permission;
    const route=this.requireRoute();
    const session=await this.openSession(sessionID(a.id,route.sessionStorage),route,a.resume);
    return session.attachACP(a,()=>this.stop(new Set()));
  }

  private async initialize(params: Fields): Promise<void> {
    if (this.config.presetPlan && !this.presets) {
      if (!this.config.controller) throw new Failure('invalid_config');
      this.presets = await this.config.presetPlan.build();
    }
    if (!this.plugins && (this.config.application==='sdk'||this.config.controller && process.env.DSH_LESSON_PLUGINS === '1')) {
      const dir=this.config.application==='sdk'?this.config.profileDir:process.env.DSH_LESSON_PROFILE_DIR;
      if (!dir) throw new Failure('invalid_config');
      const plugins = new SDKPlugins(dir);
      if (process.env.DSH_LESSON_HMR === '1') {
        try { await plugins.manager.enableHotReload({watch:true}); }
        catch { await plugins.close(); throw new Failure('invalid_config'); }
      }
      this.plugins = plugins;
    }
    if (!this.modelHost && this.config.controller && process.env.DSH_LESSON_PROFILE_DIR) {
      this.modelHost = await ModelHost.open(process.env.DSH_LESSON_PROFILE_DIR, this.config.deepSeek, this.lifetime.signal, this.config.presetPlan);
    }
    const override = Object.hasOwn(params, 'reasoningEffort');
    const implicit = !!this.modelHost && !Object.hasOwn(params, 'model') && !Object.hasOwn(params, 'provider');
    if (implicit) params = { ...this.modelHost!.defaults.currentSelection(), ...params };
    const { cwd, provider, model } = params;
    if (typeof cwd !== 'string' || !cwd || cwd.includes('\x00') || typeof model !== 'string' || !model.trim()) {
      throw new Failure('invalid_initialize');
    }
    if (this.route) throw new Failure('already_initialized');
    if (Object.hasOwn(params, 'approvalRequests') && typeof params.approvalRequests !== 'boolean') {
      throw new Failure('initialize approvalRequests must be a boolean');
    }
    if (provider !== 'scripted' && provider !== 'deepseek-official' && provider !== member) throw new Failure('unsupported_provider');
    const { deepSeek, bash } = this.config;
    const disabled = (provider===member ? deepSeek.accountConfig : deepSeek.options)?.thinking === 'disabled';
    const controls = readSDKControls(params, provider, model, disabled);
    if (provider !== 'scripted') await prepareProvider(deepSeek, provider, this.lifetime.signal, model);
    if (this.modelHost) {
      this.modelHost.implicit = implicit;
      this.modelHost.effortOverride = override ? controls.reasoningEffort : undefined;
    }
    const requestContext = routeContext(deepSeek, provider, model);
    const adapter = configuredModel(provider, model, this.images, deepSeek);
    this.route = { plugins: this.plugins, modelHost: this.modelHost, presets: this.presets, app: this.createApp(adapter), provider, model, cwd, signal: this.lifetime.signal,
      sessionStorage: this.sessionStorage, checkpoints: this.checkpoints, mcp: this.mcp, web: this.web, workflow:this.config.workflow, program:this.config.program, delivery: this.config.delivery, titles: this.config.titles, jobs:this.jobs, subagents: this.config.subagents, team: this.config.team,
      tasks: process.env.DSH_PROFILE === 'status-only' ? undefined : this.config.tasks,
      repeat: this.config.repeat,
      timed: this.config.timed,
      search: this.config.search,
      spills: this.config.spills?.enabled ? new SpillStore(this.config.spills) : undefined,
      skills: this.config.skills?.tool && process.env.DSH_PROFILE !== 'status-only' ? new SDKSkills({
        ...this.config.skills,stock:this.config.desktop?{
          home:configuredDshHome()!,items:stock.skills.filter(s=>allowsSkill(this.config.desktop!,s.name))
        }:undefined
      }) : undefined,
      files: new ProjectStore(), instructions: this.config.instructions, fileConfig: this.config.fileConfig, observeFiles: this.config.observeFiles,
      depth: this.config.depth, childProviders: this.config.childProviders ?? [], childLimit: this.config.childLimit ?? 8, childQuery: this.config.childQuery, childControls: this.config.childControls,
      images: this.images, deepSeek, bash, controls, requestContext, systemSections: sdkSystemSections(this.config.goals), application:this.config.application, entries:this.config.entries,
      desktop:this.config.desktop,
      office:this.config.desktop && !this.config.desktop.disabled.has('tool-document')?new OfficeService(configuredDshHome()!,this.config.imageLimits):undefined,
      scheduler:this.config.desktop && !this.config.desktop.disabled.has('schedule')?new ScheduleDriver(new ScheduleStore(join(configuredDshHome()!,'storages')),this.lifetime.signal):undefined,
      pressure: readPressurePolicy(), pruner: readToolPrunePolicy(),
      hostRequests: this.hostRequests, askUser: this.config.askUser, questionTimeout: this.config.questionTimeout,
      approvalRequests: params.approvalRequests === true, approval: this.approval, approvalPolicy: this.config.approval?.policy,
      permissions: this.config.permissions, goals: this.config.goals, plan: this.config.plan,
      answerQuestions: object(params.capabilities) && params.capabilities.userQuestions === true };
  }

  private requireRoute(): Route {
    if (!this.route) throw new Failure('SDK server is not initialized');
    return this.route;
  }

  private async hostCommand(request: Request): Promise<void> {
    const {id, method, params} = request;
    if (!this.config.controller) throw new Failure('unknown DeepSeek Harness SDK runtime method: ' + method);
    const route = this.requireRoute();
    const key = sessionID(params.sessionId, route.sessionStorage);
    if (method === 'session-feedback/record') {
      if (!this.config.feedback) throw new Failure('feedback service is not enabled');
      const session = this.sessions.get(key);
      if (!session) return result(this.write,id,{ok:false,error:{code:'session-not-found',sessionId:key}});
      const {text, category} = params;
      if (text !== undefined && typeof text !== 'string') throw new Failure('feedback text must be a string');
      if (category !== undefined && (typeof category !== 'string' || !feedbackCategories.has(category))) {
        throw new Failure('invalid feedback category');
      }
      await session.recordFeedback(text,category);
      return result(this.write,id,{ok:true,value:{recorded:true}});
    }
    if (method === 'commands/list') {
      await this.getOrOpenSession(key,route);
      return result(this.write,id,this.slash.list(key));
    }
    const {line, attachments = []} = params;
    if (typeof line !== 'string') throw new Failure('command line must be a string');
    if (!Array.isArray(attachments)) throw new Failure('attachments must be an array');
    const command = this.slash.raw(key,line);
    if (!command) return result(this.write,id,null);
    const session = await this.getOrOpenSession(key,route);
    return this.runCommand(request,session,command,attachments,route);
  }

  private async runCommand(request: Request, session: Session, command: ResolvedCommand,
    submitted: readonly unknown[], route: Route): Promise<void> {
    if (route.signal.aborted) throw new Failure('SDK server is shutting down');
    const commandId = 'cmd-' + this.commandInstance + '-' + (++this.commandSeq);
    const { action, args } = command;
    let invoke: Promise<void>;
    if (action === 'goal' || action === 'plan') {
      const hasImages = submitted.length > 0;
      if (hasImages) await session.beginInputCommand(commandId, action, args);
      let attachments: UserMessage['content'] = [];
      let error: string | undefined;
      if (hasImages && !route.signal.aborted) {
        try {
          const blocks = queryInputBlocks(submitted);
          if (blocks.some(b => b.type !== 'image' || !Object.hasOwn(b, 'data'))) throw new Failure('Expected an encoded image.');
          const prepared = await this.images.prepare(promptBlocks(blocks));
          await this.images.publish(prepared.images);
          attachments = prepared.content;
        } catch (failure) { error = reason(failure); }
      }
      if (hasImages && route.signal.aborted) return session.abortInputCommand(commandId);
      invoke = action === 'goal' ? session.executeGoal(request, commandId, args, hasImages, attachments, error)
        : session.executePlan(request, commandId, args, hasImages, attachments, error);
    } else if (action === 'permission') invoke = session.executePermission(request, commandId, args, submitted.length > 0);
    else if (action === 'compact') invoke = session.executeCompact(request, commandId, args, submitted.length > 0);
    else invoke = session.localCommand(request,commandId,command,submitted.length > 0);
    const execution = invoke.catch(error =>
      this.write({ jsonrpc: '2.0', id: request.id, error: { code: -32603, message: reason(error) } }));
    this.commands.add(execution);
    const retire = () => this.commands.delete(execution);
    void execution.then(retire, retire);
  }

  private async admit(request: Request): Promise<void> {
    const { params } = request;
    const query = request.method === 'session/query';
    if (query && (typeof params.sessionId !== 'string' || !params.sessionId ||
        Object.keys(params).some(key => key !== 'sessionId' && key !== 'contentBlocks' && key !== 'timeZone'))) {
      throw new Failure('session/query requires a non-empty sessionId and contentBlocks, with an optional timeZone');
    }
    const requestedZone = params.timeZone;
    if (requestedZone !== undefined && typeof requestedZone !== 'string') {
      throw new Failure(`${request.method} timeZone must be a string`);
    }
    const queryBlocks = query ? queryInputBlocks(params.contentBlocks) : undefined;
    const route = this.requireRoute();
    let id: string;
    try {
      id = sessionID(params.sessionId, route.sessionStorage);
    } catch {
      throw new Failure('invalid_prompt');
    }
    let zone: string | undefined;
    if (requestedZone !== undefined) {
      zone = canonicalTimeZone(requestedZone);
      if (zone === undefined) throw new Failure(`timeZone must be UTC or a valid IANA Area/Location name: ${JSON.stringify(requestedZone)}`);
    }
    const firstText = queryBlocks?.find(block => block.type === 'text');
    const queryText = typeof firstText?.text === 'string' ? firstText.text : undefined;
    const command = queryText === undefined ? undefined : this.slash.query(id,queryText);
    if (command && queryBlocks?.some(block => block !== firstText && (block.type !== 'image' || !Object.hasOwn(block, 'data')))) {
      throw new Failure('Native SDK commands require one text block and optional encoded image blocks');
    }
    if (!command && requestedZone === undefined) {
      const sampled = new Intl.DateTimeFormat().resolvedOptions().timeZone;
      if (sampled !== undefined) zone = canonicalTimeZone(sampled);
    }
    const session = await this.getOrOpenSession(id, route);
    if (route.signal.aborted) throw new Failure('SDK server is shutting down');
    const blocks = promptBlocks(params.contentBlocks);
    if (command) return this.runCommand(request, session, command, queryBlocks!.filter(b=>b.type==='image'),route);
    const prepared = await this.images.prepare(blocks);
    await this.images.publish(prepared.images);
    const source: Extract<UserMessage['source'], { kind: 'user' }> = { kind: 'user' };
    if (zone !== undefined) source.clientTimeZone = zone;
    return session.admit(request, { id: messageID(), role: 'user', content: prepared.content, source });
  }

  private getOrOpenSession(id: string, route: Route): Session | Promise<Session> {
    return this.sessions.get(id) ?? this.opening.get(id) ?? this.openSession(id, route, false);
  }

  private openSession(id: string, route: Route, resume: boolean, permissionMode?: string): Promise<Session> {
    const opening = Session.open(id, route, this.write, resume, permissionMode)
      .then(session => {
        this.sessions.set(id, session);
        route.scheduler?.activate(id, {
          send: text => session.receiveSchedule(text),
          resume: messageId => session.resumeSchedule(messageId),
        }, text => session.scheduleNotice(text));
        return session;
      }).finally(() => this.opening.delete(id));
    this.opening.set(id, opening);
    return opening;
  }

  private session(params: Fields): Session {
    if (typeof params.sessionId !== 'string') throw new Failure('session/wait requires a sessionId string');
    this.requireRoute();
    const session = this.sessions.get(params.sessionId);
    if (!session) throw new Failure(`unknown SDK session: ${params.sessionId}`);
    return session;
  }

  private async workingDirectory({ method, params }: Request): Promise<string> {
    if (typeof params.sessionId !== 'string' || !params.sessionId) {
      throw new Failure('working-directory requests require a non-empty sessionId');
    }
    let path: string | undefined;
    if (method === 'session/working-directory/set') {
      if (typeof params.path !== 'string') throw new Failure('working-directory set requires a path string');
      path = params.path;
    }
    const route = this.requireRoute();
    const id = sessionID(params.sessionId, route.sessionStorage);
    const session = await this.getOrOpenSession(id, route);
    return session.workingDirectory(path);
  }

  private async resume(params: Fields): Promise<void> {
    if (typeof params.sessionId !== 'string' || params.sessionId.length === 0) {
      throw new Failure('session/resume requires a non-empty sessionId string');
    }
    const unknown = Object.keys(params).find(key => key !== 'sessionId' && key !== 'permissionMode');
    if (unknown !== undefined) {
      throw new Failure(`unknown session/resume parameter ${JSON.stringify(unknown)}; expected sessionId and optional permissionMode`);
    }
    const hasMode = Object.hasOwn(params, 'permissionMode');
    if (hasMode && (typeof params.permissionMode !== 'string' || params.permissionMode.length === 0)) {
      throw new Failure('session/resume permissionMode must be a non-empty string');
    }
    const route = this.requireRoute();
    const id = sessionID(params.sessionId, route.sessionStorage);
    if (this.sessions.has(id) || this.opening.has(id)) throw new Failure(`SDK session is already open or opening: ${id}`);
    const mode = typeof params.permissionMode === 'string' ? params.permissionMode : undefined;
    if (mode !== undefined) resolvePreset(route.permissions, mode);
    await this.openSession(id, route, true, mode);
  }
}

export async function activateACP(createApp:(model:Model)=>App,store:string,base:SDKRuntimeConfig,a:ACPActivation) {
  const config = {...base,deepSeek:{...base.deepSeek},mcp:[...base.mcp??[],...a.servers]};
  const home = config.attachmentHome ?? configuredDshHome() ?? filesHome(store);
  const images = new ImageStore(store, config.imageLimits, home, config.attachmentHome === undefined);
  const runtime = new SDKRuntime(createApp,async()=>{},config.compactCommand===true,images,config,resolveNativeSessionStorage(config.sessions));
  try {
    runtime.checkpoints=await openProjectionCache(config.projection);
    await runtime.mcp.start();
    if (!runtime.mcp.requiredReady()) internal('could not start session MCP servers');
    return await runtime.openACP(a);
  } catch(error) {
    await runtime.stop(new Set());
    throw error;
  }
}

export async function runHeadlessRuntime(createApp: (model: Model) => App, store: string, config: SDKRuntimeConfig,
  opts: HeadlessOptions, cwd: string, task: string, out: RunOutput): Promise<void> {
  const write: Write = async frame => {
    if (frame.method === 'session.event' && object(frame.params))
      await out.observe(frame.params.sessionId, frame.params.event as SDKEvent);
  };
  const home = config.attachmentHome ?? configuredDshHome() ?? filesHome(store);
  const images = new ImageStore(store, config.imageLimits, home, config.attachmentHome === undefined);
  const runtime = new SDKRuntime(createApp, write, config.compactCommand === true, images, config, resolveNativeSessionStorage(config.sessions));
  try {
    runtime.checkpoints = await openProjectionCache(config.projection);
    await runtime.mcp.start();
    await runtime.runOnce(cwd,opts,task,out);
  } finally { await runtime.stop(new Set()); }
}

export async function serveSDK(createApp: (model: Model) => App, store: string, config: SDKRuntimeConfig): Promise<void> {
  const configured = process.env.DSH_SDK_COMMANDS ?? '';
  if (configured !== '' && configured !== 'compact') throw new Failure('invalid_config');
  let outputFailed = false;
  const stopReading = () => {
    outputFailed = true;
    process.stdin.destroy();
  };
  const write: Write = frame => new Promise((resolve, reject) => {
    const failed = () => reject(new Failure('rpc_output'));
    if (outputFailed) return failed();
    process.stdout.write(JSON.stringify(frame) + '\n', error => {
      if (error) {
        stopReading();
        failed();
      } else resolve();
    });
  });
  const attachmentHome = config.attachmentHome ?? configuredDshHome() ?? (process.env.DSH_STORE ? undefined : filesHome(store));
  const images = new ImageStore(store, config.imageLimits, attachmentHome, config.attachmentHome === undefined);
  const runtime = new SDKRuntime(createApp, write, config.compactCommand || configured === 'compact', images, config, resolveNativeSessionStorage(config.sessions));
  runtime.checkpoints = await openProjectionCache(config.projection);
  await runtime.mcp.start();
  const admissions = new Set<Promise<void>>();
  const waitRequests = new Set<Promise<void>>();
  const track = (requests: Set<Promise<void>>, handled: Promise<void>) => {
    requests.add(handled);
    const forget = () => requests.delete(handled);
    void handled.then(forget, forget);
  };
  let shutdown: ID | undefined;
  let inputError: unknown;
  process.stdout.on('error', stopReading);
  try {
    try {
      for await (const lines of inputFrameBatches(false, 270 * 1024 * 1024)) {
        const initializations: Request[] = [];
        for (const line of lines) {
          const frame = readSDKFrame(line);
          if (!frame) continue;
          const { id, method, params } = frame;
          if (typeof method !== 'string' || !method) {
            if (typeof id === 'string') runtime.hostRequests.accept(id, frame);
            continue;
          }
          if (typeof id !== 'string' && (typeof id !== 'number' || !Number.isSafeInteger(id))) continue;
          const request = { id, method, params: object(params) ? params : {} };
          if (method === 'shutdown') {
            shutdown = id;
            break;
          }
          if (method === 'initialize') {
            initializations.push(request);
            continue;
          }
          const handled = runtime.dispatch(request);
          if (method === 'session/prompt' || method === 'session/query') track(admissions, handled);
          else if (method === 'session/wait' || method === 'pluginManager/installBundle' || method === 'pluginManager/waitForInstall' || method === 'pluginManager/inspect') track(waitRequests, handled);
          else await handled;
        }
        // The adapter becomes available after handlers already buffered in this read have begun.
        for (const request of initializations) await runtime.dispatch(request);
        if (shutdown !== undefined) break;
      }
    } catch (error) {
      inputError = error;
    }
    let shutdownError: unknown;
    try { await runtime.stop(admissions); }
    catch (error) { shutdownError = error; }
    await Promise.all(waitRequests);
    if (outputFailed) throw new Failure('rpc_output');
    if (inputError) throw inputError;
    if (shutdownError) {
      if (shutdown === undefined) throw shutdownError;
      await write({ jsonrpc: '2.0', id: shutdown, error: { code: -32603, message: reason(shutdownError) } });
    } else if (shutdown !== undefined) await result(write, shutdown, {});
  } finally {
    process.stdin.pause();
    process.stdout.off('error', stopReading);
  }
}
